"""The donation assistant as a LangGraph graph. agent/README.md has a diagram.

It pauses twice with interrupt(): to ask for missing details and to get the owner's
approval. A paused node runs again from its first line when the graph resumes, so
the nodes that pause do nothing else, and the nodes that change data never pause.
"""

from collections.abc import Callable
from typing import Any, TypedDict

from langgraph.checkpoint.base import BaseCheckpointSaver
from langgraph.errors import GraphBubbleUp
from langgraph.graph import END, START, StateGraph
from langgraph.graph.state import CompiledStateGraph
from langgraph.types import interrupt

from donation_agent import telemetry
from donation_agent.api_client import ApiClient, ApiError
from donation_agent.schemas import Extraction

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
    """Shared by all nodes and saved at each step. A node returns only its changes.

    Everything is plain data, so any checkpointer can save it.
    """

    message: str
    asked: bool
    items: list[dict]
    skipped: list[dict]  # no condition, which a listing needs
    proposals: list[Proposal]
    approved: bool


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


def traced(name: str, node: Callable[[State], State]) -> Callable[[Any], State]:
    """The node in a span of its own, logged with the state changes it returns. A node
    that pauses with interrupt() ends its span as interrupted."""

    def run(state):  # no annotation: LangGraph would read it as the node's input schema
        with telemetry.span(f"node.{name}", expected=(GraphBubbleUp,)) as attrs:
            update = node(state)
            attrs["output"] = telemetry.payload(update)
            return update

    return run


def build_graph(
    extract: Callable[[str], Extraction],
    describe: Callable[[str, dict], str],
    api: ApiClient,
    checkpointer: BaseCheckpointSaver,
) -> CompiledStateGraph:
    """The model calls are passed in so tests can run the graph without a model.

    The graph pauses with {"kind": "question", "text": ...}, to resume with the
    owner's answer, or {"kind": "approval", "proposals": [...]}, to resume with True
    or False.
    """

    def extract_items(state: State) -> State:
        return {"items": [item.model_dump() for item in extract(state["message"]).items]}

    def after_extract(state: State) -> str:
        if not state.get("asked") and question_for(state["items"]):
            return "ask_missing"
        if any(item["condition"] for item in state["items"]):
            return "find_needs"
        return END

    def ask_missing(state: State) -> State:
        question = question_for(state["items"])
        answer = interrupt({"kind": "question", "text": question})
        message = (
            f"{state['message']}\n\nThe app asked:\n{question}\n\nThe owner answered:\n{answer}"
        )
        return {"message": message, "asked": True}

    def find_needs(state: State) -> State:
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

    def draft(state: State) -> State:
        return {
            "proposals": [
                {**proposal, "description": describe(state["message"], proposal["item"])}
                for proposal in state["proposals"]
            ]
        }

    def approve(state: State) -> State:
        answer = interrupt({"kind": "approval", "proposals": state["proposals"]})
        return {"approved": answer is True}

    def next_to_create(state: State) -> int | None:
        for i, proposal in enumerate(state["proposals"]):
            if proposal["item_id"] is None and proposal["error"] is None:
                return i
        return None

    def create_item(state: State) -> State:
        """Lists one item per run, so each new id is saved before the next request.

        Creating an item is not safe to repeat, so a failure is recorded, not retried.
        """
        i = next_to_create(state)
        proposals = list(state["proposals"])
        fields = {k: v for k, v in proposals[i]["item"].items() if v is not None}
        try:
            item = api.create_item(**fields, description=proposals[i]["description"])
            proposals[i] = {**proposals[i], "item_id": item["id"]}
        except ApiError as err:
            proposals[i] = {**proposals[i], "error": str(err)}
        return {"proposals": proposals}

    def offer(state: State) -> State:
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

    graph = StateGraph(State)
    graph.add_node("extract", traced("extract", extract_items))
    graph.add_node("ask_missing", traced("ask_missing", ask_missing))
    graph.add_node("find_needs", traced("find_needs", find_needs))
    graph.add_node("draft", traced("draft", draft))
    graph.add_node("approve", traced("approve", approve))
    graph.add_node("create_item", traced("create_item", create_item))
    graph.add_node("offer", traced("offer", offer))

    graph.add_edge(START, "extract")
    graph.add_conditional_edges("extract", after_extract, ["ask_missing", "find_needs", END])
    graph.add_edge("ask_missing", "extract")
    graph.add_edge("find_needs", "draft")
    graph.add_edge("draft", "approve")
    graph.add_conditional_edges(
        "approve", lambda state: "create_item" if state["approved"] else END, ["create_item", END]
    )
    graph.add_conditional_edges(
        "create_item",
        lambda state: "offer" if next_to_create(state) is None else "create_item",
        ["create_item", "offer"],
    )
    graph.add_edge("offer", END)
    return graph.compile(checkpointer=checkpointer)
