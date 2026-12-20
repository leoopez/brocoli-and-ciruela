import json

import pytest

from donation_agent.answers import ModelAnswerError
from donation_agent.loop import StepLimitError, run_loop

from .conftest import NEEDS, FakeModel, answer, text, tool_use


def test_answers_without_tools(api, api_calls):
    model = FakeModel(answer(text("Hello!")))
    assert run_loop(model, "some-model", api, "hi") == "Hello!"
    assert len(model.requests) == 1 and api_calls == []
    assert {tool["name"] for tool in model.requests[0]["tools"]} >= {"search_needs"}


def test_runs_every_tool_and_sends_results_together(api):
    calls = answer(
        text("Let me look."),
        tool_use("t1", "search_needs", category="beds"),
        tool_use("t2", "nope"),
        stop_reason="tool_use",
    )
    model = FakeModel(calls, answer(text("Sample Refuge needs beds.")))
    result = run_loop(model, "some-model", api, "I have a dog bed")
    assert result == "Sample Refuge needs beds."

    first, second = model.requests
    assert second["messages"][: len(first["messages"])] == first["messages"]
    assistant, results = second["messages"][len(first["messages"]) :]
    assert assistant == {"role": "assistant", "content": calls.content}
    assert results["role"] == "user"
    found, failed = results["content"]
    assert (found["type"], found["tool_use_id"]) == ("tool_result", "t1")
    assert json.loads(found["content"]) == NEEDS and not found.get("is_error")
    assert (failed["tool_use_id"], failed["is_error"]) == ("t2", True)


def test_stops_at_the_step_limit(api):
    def ask(n):
        return answer(tool_use(f"t{n}", "list_categories"), stop_reason="tool_use")

    model = FakeModel(*[ask(n) for n in range(5)])
    with pytest.raises(StepLimitError):
        run_loop(model, "some-model", api, "hi", max_steps=3)
    assert len(model.requests) == 3


@pytest.mark.parametrize("reason", ["refusal", "max_tokens"])
def test_unusable_answers_raise(api, reason):
    model = FakeModel(answer(text("Sample Ref"), stop_reason=reason))
    with pytest.raises(ModelAnswerError):
        run_loop(model, "some-model", api, "hi")
