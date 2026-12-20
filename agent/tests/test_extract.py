import pytest
from pydantic import ValidationError

from donation_agent.answers import ModelAnswerError
from donation_agent.extract import extract
from donation_agent.schemas import Extraction

from .conftest import FakeModel, answer


def test_returns_the_parsed_items():
    expected = Extraction(items=[])
    model = FakeModel(answer(parsed_output=expected))
    assert extract(model, "some-model", "two leashes") == expected

    (request,) = model.requests
    assert request["model"] == "some-model"
    assert request["output_format"] is Extraction
    assert "two leashes" in str(request["messages"])


@pytest.mark.parametrize("reason", ["refusal", "max_tokens"])
def test_unusable_answers_raise(reason):
    model = FakeModel(answer(stop_reason=reason, parsed_output=None))
    with pytest.raises(ModelAnswerError):
        extract(model, "some-model", "two leashes")


def test_half_an_answer_raises():
    """The SDK itself raises when an answer is cut off in the middle of the JSON."""
    model = FakeModel()

    def parse(**request):
        Extraction.model_validate_json('{"items": [')

    model.messages.parse = parse
    with pytest.raises(ModelAnswerError) as err:
        extract(model, "some-model", "two leashes")
    assert isinstance(err.value.__cause__, ValidationError)
