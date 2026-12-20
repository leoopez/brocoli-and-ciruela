"""Checks shared by every model call."""

from typing import Any


class ModelAnswerError(Exception):
    """The model replied, but not with something we can use."""


def check_complete(response: Any) -> None:
    """Raise unless the model finished its answer or is asking for tools."""
    if response.stop_reason == "refusal":
        raise ModelAnswerError("the model declined to answer")
    if response.stop_reason not in ("end_turn", "stop_sequence", "tool_use"):
        raise ModelAnswerError(f"the model's answer was cut short ({response.stop_reason})")


def text_of(response: Any) -> str:
    return "".join(block.text for block in response.content if block.type == "text").strip()
