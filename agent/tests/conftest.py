import json

import httpx
import pytest
from langchain_core.messages import AIMessage, BaseMessage

from donation_agent.api_client import ApiClient

NEEDS = [{"id": "n1", "title": "Dog beds for winter", "association_name": "Sample Refuge"}]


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


def answer(text: str = "", *calls: dict, finish: str = "STOP") -> AIMessage:
    """A reply from the model, ending for the reason Gemini gives."""
    return AIMessage(
        content=text, tool_calls=list(calls), response_metadata={"finish_reason": finish}
    )


def tool_call(id: str, name: str, **args: object) -> dict:
    return {"id": id, "name": name, "args": args}


def structured(parsed: object, finish: str = "STOP", error: Exception | None = None) -> dict:
    """What with_structured_output(..., include_raw=True) returns."""
    return {"raw": answer(finish=finish), "parsed": parsed, "parsing_error": error}


class FakeModel:
    """Stands in for a LangChain chat model: replays answers and records requests."""

    def __init__(self, *answers: object):
        self.answers = list(answers)
        self.requests: list[dict] = []
        self.tools: list | None = None
        self.schema: type | None = None

    def bind_tools(self, tools: list) -> "FakeModel":
        self.tools = tools
        return self

    def with_structured_output(self, schema: type, include_raw: bool = False) -> "FakeModel":
        assert include_raw, "the code reads the raw reply to see why it ended"
        self.schema = schema
        return self

    def invoke(self, messages: list[BaseMessage]) -> object:
        # Copy the conversation: the loop keeps appending to the same list.
        self.requests.append({"messages": list(messages), "tools": self.tools})
        return self.answers.pop(0)


def sent_json(request: httpx.Request) -> dict:
    return json.loads(request.content)
