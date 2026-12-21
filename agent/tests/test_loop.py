import json

import pytest
from langchain_core.messages import ToolMessage

from donation_agent.answers import ModelAnswerError
from donation_agent.loop import StepLimitError, run_loop

from .conftest import NEEDS, FakeModel, answer, tool_call


def test_answers_without_tools(api, api_calls):
    model = FakeModel(answer("Hello!"))
    assert run_loop(model, api, "hi") == "Hello!"
    assert len(model.requests) == 1 and api_calls == []
    assert {tool["function"]["name"] for tool in model.tools} >= {"search_needs"}


def test_runs_every_tool_and_sends_each_result(api):
    calls = answer(
        "Let me look.", tool_call("t1", "search_needs", category="beds"), tool_call("t2", "nope")
    )
    model = FakeModel(calls, answer("Sample Refuge needs beds."))
    assert run_loop(model, api, "I have a dog bed") == "Sample Refuge needs beds."

    first, second = model.requests
    assert second["messages"][: len(first["messages"])] == first["messages"]
    reply, found, failed = second["messages"][len(first["messages"]) :]
    assert reply is calls  # unchanged, with anything Gemini attached to it
    assert isinstance(found, ToolMessage) and isinstance(failed, ToolMessage)
    assert (found.tool_call_id, found.status) == ("t1", "success")
    assert json.loads(found.content) == NEEDS
    assert (failed.tool_call_id, failed.status) == ("t2", "error")


def test_stops_at_the_step_limit(api):
    model = FakeModel(*[answer("", tool_call(f"t{n}", "list_categories")) for n in range(5)])
    with pytest.raises(StepLimitError):
        run_loop(model, api, "hi", max_steps=3)
    assert len(model.requests) == 3


@pytest.mark.parametrize("reason", ["SAFETY", "MAX_TOKENS"])
def test_unusable_answers_raise(api, reason):
    model = FakeModel(answer("Sample Ref", finish=reason))
    with pytest.raises(ModelAnswerError):
        run_loop(model, api, "hi")
