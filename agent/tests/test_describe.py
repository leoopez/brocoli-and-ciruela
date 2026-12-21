import pytest

from donation_agent.answers import ModelAnswerError
from donation_agent.describe import describe

from .conftest import FakeModel, answer


def test_returns_the_text():
    model = FakeModel(answer(" A washable bed. "))
    assert describe(model, "my bed", {"title": "Dog bed"}) == "A washable bed."
    assert "my bed" in str(model.requests) and "Dog bed" in str(model.requests)


@pytest.mark.parametrize("bad", [answer(""), answer("A w", finish="MAX_TOKENS")])
def test_unusable_answers_raise(bad):
    with pytest.raises(ModelAnswerError):
        describe(FakeModel(bad), "my bed", {})
