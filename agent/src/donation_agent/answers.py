"""Checks shared by every model call."""

from langchain_core.messages import AIMessage

# Gemini's reasons for blocking an answer.
BLOCKED = {"SAFETY", "PROHIBITED_CONTENT", "BLOCKLIST", "SPII", "RECITATION", "LANGUAGE"}


class ModelAnswerError(Exception):
    """The model replied, but not with something we can use."""


def check_complete(message: AIMessage) -> None:
    """Raise unless the model finished its answer. Gemini reports STOP after tool calls too."""
    reason = message.response_metadata.get("finish_reason")
    if reason in BLOCKED:
        raise ModelAnswerError(f"the model's answer was blocked ({reason})")
    if reason != "STOP":
        raise ModelAnswerError(f"the model's answer was cut short ({reason})")
