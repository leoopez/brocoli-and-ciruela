import asyncio

import pytest

from donation_agent.answers import ModelAnswerError
from donation_agent.describe import describe

from .conftest import FakeModel, answer, texts


def test_returns_the_text():
    model = FakeModel(answer(" A washable bed. "))
    assert asyncio.run(describe(model, "my bed", {"title": "Dog bed"})) == "A washable bed."
    (sent,) = texts(model.requests[0])
    assert "my bed" in sent and "Dog bed" in sent


@pytest.mark.parametrize("bad", [answer(""), answer("A w", finish="MAX_TOKENS")])
def test_unusable_answers_raise(bad):
    with pytest.raises(ModelAnswerError):
        asyncio.run(describe(FakeModel(bad), "my bed", {}))
