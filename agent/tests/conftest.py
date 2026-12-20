import json
from types import SimpleNamespace

import httpx
import pytest

from donation_agent.api_client import ApiClient

NEEDS = [{"id": "n1", "title": "Dog beds for winter", "refuge_name": "Sample Refuge"}]


@pytest.fixture
def api_calls() -> list[httpx.Request]:
    return []


@pytest.fixture
def api(api_calls: list[httpx.Request]) -> ApiClient:
    """An ApiClient talking to a fake Go API that records each request."""

    def handle(request: httpx.Request) -> httpx.Response:
        api_calls.append(request)
        answers = {
            "/v1/categories": [{"slug": "beds"}, {"slug": "toys"}],
            "/v1/locations": [{"lat": 40.441, "lng": -3.6883}],
            "/v1/needs/nearby": NEEDS,
        }
        if request.url.path in answers:
            return httpx.Response(200, json={"data": answers[request.url.path]})
        return httpx.Response(404, json={"error": {"code": "not_found", "message": "nope"}})

    return ApiClient("http://api.test", token="bcs_test", transport=httpx.MockTransport(handle))


def text(value: str) -> SimpleNamespace:
    return SimpleNamespace(type="text", text=value)


def tool_use(id: str, name: str, **args: object) -> SimpleNamespace:
    return SimpleNamespace(type="tool_use", id=id, name=name, input=args)


class FakeModel:
    """Stands in for anthropic.Anthropic: replays answers and records requests."""

    def __init__(self, *answers: SimpleNamespace):
        self.answers = list(answers)
        self.requests: list[dict] = []
        self.messages = SimpleNamespace(create=self._answer, parse=self._answer)

    def _answer(self, **request: object) -> SimpleNamespace:
        # Copy the conversation: the loop keeps appending to the same list.
        self.requests.append({**request, "messages": list(request["messages"])})
        return self.answers.pop(0)


def answer(*content: SimpleNamespace, stop_reason: str = "end_turn", **extra: object):
    return SimpleNamespace(content=list(content), stop_reason=stop_reason, **extra)


def sent_json(request: httpx.Request) -> dict:
    return json.loads(request.content)
