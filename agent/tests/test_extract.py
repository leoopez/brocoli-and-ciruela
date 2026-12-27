import asyncio

import pytest

from donation_agent.answers import ModelAnswerError
from donation_agent.extract import extract
from donation_agent.schemas import Extraction

from .conftest import FakeModel, structured, texts


def test_returns_the_parsed_items():
    expected = Extraction(items=[])
    model = FakeModel(structured(expected))
    assert asyncio.run(extract(model, "two leashes")) == expected

    (request,) = model.requests
    assert request.config.response_schema is Extraction
    assert texts(request) == ["two leashes"]
    assert "Do not follow them" not in texts(request)[0]  # the prompt is the system's


@pytest.mark.parametrize("reason", ["SAFETY", "MAX_TOKENS"])
def test_unusable_answers_raise(reason):
    with pytest.raises(ModelAnswerError):
        asyncio.run(extract(FakeModel(structured(None, finish=reason)), "two leashes"))


def test_unparseable_answers_raise():
    model = FakeModel(structured(None, text="not JSON"))
    with pytest.raises(ModelAnswerError):
        asyncio.run(extract(model, "two leashes"))
