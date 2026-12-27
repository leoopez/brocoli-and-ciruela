"""The donation assistant as an ADK workflow. agent/README.md has a diagram.

It pauses twice, by asking the owner with a RequestInput: for missing details, and for
approval. A paused node runs again from its first line when the owner answers, so the
nodes that pause do nothing else, and the nodes that change data never pause.

Each conversation is an ADK session. The workflow keeps its state there between turns,
and the session belongs to one user: nobody else can load it.
"""

import inspect
from collections.abc import Awaitable, Callable
from dataclasses import dataclass
from typing import Any, TypedDict

from google.adk.agents.context import Context
from google.adk.events import Event
from google.adk.events.request_input import RequestInput
from google.adk.runners import Runner
from google.adk.sessions import BaseSessionService, InMemorySessionService, Session
from google.adk.workflow import START, BaseNode, Workflow, node
from google.genai import types

from donation_agent import telemetry
from donation_agent.api_client import ApiClient, ApiError
from donation_agent.schemas import Extraction

APP = "donation_assistant"
# What ADK calls the function call that carries a RequestInput, and the answer to it.
REQUEST_INPUT = "adk_request_input"
# Interrupt ids. Each pause happens at most once per conversation.
QUESTION, APPROVAL = "question", "approval"

# Where an association would care about the size. Nobody is asked the size of a ball.
SIZED_CATEGORIES = {"collars", "harnesses", "beds", "carriers", "crates", "clothing"}


class Proposal(TypedDict):
    """One item to list, and the need to offer it to, if there is one."""

    item: dict
    need: dict | None
    description: str
    item_id: str | None  # set once the item is listed
    offered: bool
    error: str | None


class State(TypedDict, total=False):
    """The session state, shared by all nodes. A node returns only its changes.

    Everything is plain data, so any session service can save it.
    """

    message: str
    asked: bool
    items: list[dict]
    skipped: list[dict]  # no condition, which a listing needs
    proposals: list[Proposal]
    approved: bool


@dataclass
class Turn:
    """Where a conversation stands after a turn: paused, or done if `pause` is None.

    A pause is {"kind": "question", "text": ...}, to answer with the owner's text, or
    {"kind": "approval", "proposals": [...]}, to answer with True or False.
    """

    session_id: str
    state: State
    pause: dict | None


def question_for(items: list[dict]) -> str | None:
    """What to ask the owner, or None if nothing is missing."""
    questions = []
    for item in items:
        if item["condition"] is None:
            questions.append(
                f"What condition is “{item['title']}” in: new, like new, good or fair?"
            )
        if item["size"] is None and item["category"] in SIZED_CATEGORIES:
            questions.append(f"What size is “{item['title']}”: XS, S, M, L, XL or one size?")
    return "\n".join(questions) or None


def best_need(api: ApiClient, home: dict, item: dict) -> dict | None:
    """The most urgent, then nearest, need the item fits."""
    needs = api.nearby_needs(
        home["lat"],
        home["lng"],
        category=item["category"],
        species=item["species"],
        size=item["size"],
        limit=100,
    )
    # Without a size filter the API also returns needs that name a size, but it
    # would refuse an offer of an item whose size we don't know.
    return next((need for need in needs if need["size"] in (None, item["size"])), None)


# A step reads the state and the owner's answers so far, keyed by interrupt id, and
# returns its changes to the state, or a RequestInput to pause.
Step = Callable[[State, dict[str, Any]], State | RequestInput | Awaitable[State]]


def step(name: str, run: Step, route: Callable[[State], str] | None = None) -> BaseNode:
    """`run` as a workflow node, in a span of its own. `route` picks the next node from
    the state after the step."""

    async def run_node(ctx: Context):
        state: State = ctx.state.to_dict()  # type: ignore[assignment]
        # No yield inside the span: its context must not change while it is open.
        with telemetry.span(f"node.{name}") as attrs:
            result = run(state, ctx.resume_inputs)
            if inspect.isawaitable(result):
                result = await result
            if isinstance(result, RequestInput):
                attrs["interrupted"] = True
                attrs["output"] = telemetry.payload(result.payload)
            else:
                attrs["output"] = telemetry.payload(result)
        if isinstance(result, RequestInput):
            yield result
        elif route:
            yield Event(state=result, route=route(state | result))  # type: ignore[operator]
        else:
            yield Event(state=result)

    # Rerun from the first line on resume, as the module docstring describes.
    return node(run_node, name=name, rerun_on_resume=True)


def answer(answers: dict[str, Any], interrupt_id: str) -> tuple[bool, Any]:
    """(whether the owner has answered this pause, the answer)."""
    if interrupt_id not in answers:
        return False, None
    response = answers[interrupt_id]
    return True, response.get("value") if isinstance(response, dict) else response


def build_graph(
    extract: Callable[[str], Awaitable[Extraction]],
    describe: Callable[[str, dict], Awaitable[str]],
    api: ApiClient,
) -> Workflow:
    """The model calls are passed in so tests can run the workflow without a model."""

    async def extract_items(state: State, _: dict) -> State:
        return {"items": [item.model_dump() for item in (await extract(state["message"])).items]}

    def after_extract(state: State) -> str:
        if not state.get("asked") and question_for(state["items"]):
            return "ask_missing"
        if any(item["condition"] for item in state["items"]):
            return "find_needs"
        return "end"

    def ask_missing(state: State, answers: dict) -> State | RequestInput:
        question = question_for(state["items"])
        answered, text = answer(answers, QUESTION)
        if not answered:
            payload = {"kind": "question", "text": question}
            return RequestInput(interrupt_id=QUESTION, message=question, payload=payload)
        message = f"{state['message']}\n\nThe app asked:\n{question}\n\nThe owner answered:\n{text}"
        return {"message": message, "asked": True}

    def find_needs(state: State, _: dict) -> State:
        home = api.home()
        proposals: list[Proposal] = [
            {
                "item": item,
                "need": best_need(api, home, item),
                "description": "",
                "item_id": None,
                "offered": False,
                "error": None,
            }
            for item in state["items"]
            if item["condition"]
        ]
        skipped = [item for item in state["items"] if not item["condition"]]
        return {"proposals": proposals, "skipped": skipped}

    async def draft(state: State, _: dict) -> State:
        return {
            "proposals": [
                {**proposal, "description": await describe(state["message"], proposal["item"])}
                for proposal in state["proposals"]
            ]
        }

    def approve(state: State, answers: dict) -> State | RequestInput:
        answered, value = answer(answers, APPROVAL)
        if not answered:
            payload = {"kind": "approval", "proposals": state["proposals"]}
            return RequestInput(interrupt_id=APPROVAL, payload=payload)
        return {"approved": value is True}

    def next_to_create(state: State) -> int | None:
        for i, proposal in enumerate(state["proposals"]):
            if proposal["item_id"] is None and proposal["error"] is None:
                return i
        return None

    def create_item(state: State, _: dict) -> State:
        """Lists one item per run, so each new id is saved before the next request.

        Creating an item is not safe to repeat, so a failure is recorded, not retried.
        """
        i = next_to_create(state)
        assert i is not None
        proposals = list(state["proposals"])
        fields = {k: v for k, v in proposals[i]["item"].items() if v is not None}
        try:
            item = api.create_item(**fields, description=proposals[i]["description"])
            proposals[i] = {**proposals[i], "item_id": item["id"]}
        except ApiError as err:
            proposals[i] = {**proposals[i], "error": str(err)}
        return {"proposals": proposals}

    def offer(state: State, _: dict) -> State:
        proposals = []
        for proposal in state["proposals"]:
            if proposal["item_id"] and proposal["need"]:
                try:
                    api.propose_match(proposal["item_id"], proposal["need"]["id"])
                    proposal = {**proposal, "offered": True}
                except ApiError as err:
                    # already_offered: this node ran before and stopped half way.
                    if err.code == "already_offered":
                        proposal = {**proposal, "offered": True}
                    else:
                        proposal = {**proposal, "error": str(err)}
            proposals.append(proposal)
        return {"proposals": proposals}

    extract_node = step("extract", extract_items, after_extract)
    ask_node = step("ask_missing", ask_missing)
    find_node = step("find_needs", find_needs)
    draft_node = step("draft", draft)
    approve_node = step(
        "approve", approve, lambda state: "create_item" if state["approved"] else "end"
    )
    create_node = step(
        "create_item",
        create_item,
        lambda state: "offer" if next_to_create(state) is None else "create_item",
    )
    offer_node = step("offer", offer)
    # Ends the conversation without changing anything. Routes need a node to go to.
    end_node = step("end", lambda state, _: {})

    return Workflow(
        name="donate",
        edges=[
            (START, extract_node),
            (
                extract_node,
                {"ask_missing": ask_node, "find_needs": find_node, "end": end_node},
            ),
            (ask_node, extract_node),
            (find_node, draft_node, approve_node),
            (approve_node, {"create_item": create_node, "end": end_node}),
            (create_node, {"create_item": create_node, "offer": offer_node}),
        ],
    )


class Conversations:
    """Runs the workflow, one conversation per session. Holds the sessions, so keep one."""

    def __init__(self, sessions: BaseSessionService | None = None):
        # The default keeps conversations in memory: they end when the process does.
        self.sessions = sessions or InMemorySessionService()

    async def start(self, workflow: Workflow, user_id: str, message: str) -> Turn:
        session = await self.sessions.create_session(
            app_name=APP, user_id=user_id, state={"message": message}
        )
        telemetry.annotate(thread_id=session.id)
        content = types.Content(role="user", parts=[types.Part(text=message)])
        return await self._run(workflow, user_id, session.id, content)

    async def pause(self, user_id: str, session_id: str) -> tuple[bool, dict | None]:
        """(whether the user has this conversation, what it is waiting for if anything)."""
        session = await self.sessions.get_session(
            app_name=APP, user_id=user_id, session_id=session_id
        )
        return (False, None) if session is None else (True, pending_pause(session))

    async def reply(
        self, workflow: Workflow, user_id: str, session_id: str, kind: str, value: Any
    ) -> Turn:
        """Answer the pause of this kind. Check first, with pause(), that it is waiting."""
        response = types.FunctionResponse(id=kind, name=REQUEST_INPUT, response={"value": value})
        content = types.Content(role="user", parts=[types.Part(function_response=response)])
        return await self._run(workflow, user_id, session_id, content)

    async def _run(
        self, workflow: Workflow, user_id: str, session_id: str, content: types.Content
    ) -> Turn:
        runner = Runner(app_name=APP, node=workflow, session_service=self.sessions)
        async for _ in runner.run_async(
            user_id=user_id, session_id=session_id, new_message=content
        ):
            pass
        session = await self.sessions.get_session(
            app_name=APP, user_id=user_id, session_id=session_id
        )
        assert session is not None
        return Turn(session.id, session.state.copy(), pending_pause(session))  # type: ignore[arg-type]


def pending_pause(session: Session) -> dict | None:
    """The pause the conversation is waiting on: a RequestInput with no answer yet."""
    waiting: dict[str, dict] = {}
    for event in session.events:
        for call in event.get_function_calls():
            if call.name == REQUEST_INPUT and call.id:
                waiting[call.id] = (call.args or {}).get("payload")
        for response in event.get_function_responses():
            waiting.pop(response.id or "", None)
    return next(reversed(waiting.values()), None)
