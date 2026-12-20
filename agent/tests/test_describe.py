import pytest

from donation_agent.answers import ModelAnswerError
from donation_agent.describe import describe

from .conftest import FakeModel, answer, text


def test_returns_the_text():
    model = FakeModel(answer(text(" A washable bed. ")))
    assert describe(model, "some-model", "my bed", {"title": "Dog bed"}) == "A washable bed."
    assert "my bed" in str(model.requests) and "Dog bed" in str(model.requests)


@pytest.mark.parametrize("bad", [answer(text("")), answer(text("A w"), stop_reason="max_tokens")])
def test_unusable_answers_raise(bad):
    with pytest.raises(ModelAnswerError):
        describe(FakeModel(bad), "some-model", "my bed", {})
