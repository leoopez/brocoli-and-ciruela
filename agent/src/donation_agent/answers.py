"""Running an agent once, and the checks shared by every model call."""

from google.adk.agents import LlmAgent, RunConfig
from google.adk.events import Event
from google.adk.models.llm_response import LlmResponse
from google.adk.runners import InMemoryRunner
from google.genai import types

# Gemini's reasons for blocking an answer.
BLOCKED = {"SAFETY", "PROHIBITED_CONTENT", "BLOCKLIST", "SPII", "RECITATION", "LANGUAGE"}


class ModelAnswerError(Exception):
    """The model replied, but not with something we can use."""


async def run_agent(agent: LlmAgent, message: str, config: RunConfig | None = None) -> list[Event]:
    """Every event of one run of `agent` on `message`, in a session of its own that is
    thrown away afterwards. Exceptions, such as a failed model call, are raised."""
    runner = InMemoryRunner(agent=agent, app_name=agent.name)
    session = await runner.session_service.create_session(app_name=agent.name, user_id="agent")
    content = types.Content(role="user", parts=[types.Part(text=message)])
    return [
        event
        async for event in runner.run_async(
            user_id="agent",
            session_id=session.id,
            new_message=content,
            run_config=config or RunConfig(),
        )
    ]


def model_replies(events: list[Event]) -> list[Event]:
    """The events that are the model's replies, leaving out tool results and the like."""
    return [e for e in events if e.error_code or (e.content and e.content.role == "model")]


def check_complete(reply: LlmResponse) -> None:
    """Raise unless the model finished its answer. Gemini reports STOP after tool calls too."""
    reason = reason_name(reply.error_code or reply.finish_reason)
    if reason in BLOCKED:
        raise ModelAnswerError(f"the model's answer was blocked ({reason})")
    if reason != "STOP":
        raise ModelAnswerError(f"the model's answer was cut short ({reason})")


def last_reply(events: list[Event]) -> Event:
    """The model's final reply, once every reply in the run has been checked."""
    replies = model_replies(events)
    if not replies:
        raise ModelAnswerError("the model did not answer")
    for reply in replies:
        check_complete(reply)
    return replies[-1]


def text_of(reply: LlmResponse) -> str:
    """The reply's text, without the model's thoughts."""
    parts = reply.content.parts if reply.content and reply.content.parts else []
    return "".join(part.text for part in parts if part.text and not part.thought)


def reason_name(reason: object) -> str | None:
    """A finish or block reason as Gemini spells it, such as "STOP"."""
    return getattr(reason, "name", reason) if reason is not None else None  # type: ignore[return-value]
