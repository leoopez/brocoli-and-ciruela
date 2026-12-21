import pytest

from donation_agent.answers import ModelAnswerError
from donation_agent.extract import extract
from donation_agent.schemas import Extraction

from .conftest import FakeModel, structured


def test_returns_the_parsed_items():
    expected = Extraction(items=[])
    model = FakeModel(structured(expected))
    assert extract(model, "two leashes") == expected

    assert model.schema is Extraction
    (request,) = model.requests
    assert request["messages"][-1].content == "two leashes"


@pytest.mark.parametrize("reason", ["SAFETY", "MAX_TOKENS"])
def test_unusable_answers_raise(reason):
    with pytest.raises(ModelAnswerError):
        extract(FakeModel(structured(None, finish=reason)), "two leashes")


def test_unparseable_answers_raise():
    model = FakeModel(structured(None, error=ValueError("not JSON")))
    with pytest.raises(ModelAnswerError):
        extract(model, "two leashes")
