import asyncio

import pytest
from google.adk.models.llm_response import LlmResponse

from donation_agent.answers import ModelAnswerError
from donation_agent.loop import StepLimitError, run_loop

from .conftest import NEEDS, FakeModel, answer, tool_call


def ask(model, api, message, **kwargs):
    return asyncio.run(run_loop(model, api, message, **kwargs))


def test_answers_without_tools(api, api_calls):
    model = FakeModel(answer("Hello!"))
    assert ask(model, api, "hi") == "Hello!"
    assert len(model.requests) == 1 and api_calls == []
    (request,) = model.requests
    names = {d.name for tool in request.config.tools for d in tool.function_declarations}
    assert names == {"list_categories", "search_needs"}
    assert "search_needs" in request.config.system_instruction


def test_runs_every_tool_and_sends_each_result(api):
    calls = answer(
        "Let me look.", tool_call("t1", "search_needs", category="beds"), tool_call("t2", "nope")
    )
    model = FakeModel(calls, answer("Sample Refuge needs beds."))
    assert ask(model, api, "I have a dog bed") == "Sample Refuge needs beds."

    first, second = model.requests
    assert second.contents[: len(first.contents)] == first.contents
    reply, results = second.contents[len(first.contents) :]
    assert reply.parts == calls.content.parts  # unchanged, with anything Gemini attached
    found, failed = (part.function_response for part in results.parts)
    assert (found.id, found.response) == ("t1", {"needs": NEEDS})
    assert failed.id == "t2" and "no tool with that name" in failed.response["error"]


def test_stops_at_the_step_limit(api):
    model = FakeModel(*[answer("", tool_call(f"t{n}", "list_categories")) for n in range(5)])
    with pytest.raises(StepLimitError):
        ask(model, api, "hi", max_steps=3)
    assert len(model.requests) == 3


@pytest.mark.parametrize(
    "bad",
    [
        answer("Sample Ref", finish="SAFETY"),
        answer("Sample Ref", finish="MAX_TOKENS"),
        LlmResponse(error_code="PROHIBITED_CONTENT"),  # the question itself was blocked
    ],
)
def test_unusable_answers_raise(api, bad):
    with pytest.raises(ModelAnswerError):
        ask(FakeModel(bad), api, "hi")
