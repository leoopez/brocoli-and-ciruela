import json
from collections.abc import AsyncGenerator

import httpx
import pytest
from google.adk.models.base_llm import BaseLlm
from google.adk.models.llm_request import LlmRequest
from google.adk.models.llm_response import LlmResponse
from google.genai import types
from pydantic import BaseModel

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


def answer(text: str = "", *calls: types.FunctionCall, finish: str = "STOP") -> LlmResponse:
    """A reply from the model, ending for the reason Gemini gives."""
    parts = ([types.Part(text=text)] if text else []) + [types.Part(function_call=c) for c in calls]
    return LlmResponse(
        content=types.Content(role="model", parts=parts), finish_reason=types.FinishReason(finish)
    )


def tool_call(id: str, name: str, **args: object) -> types.FunctionCall:
    return types.FunctionCall(id=id, name=name, args=args)


def structured(parsed: BaseModel | None, finish: str = "STOP", text: str = "") -> LlmResponse:
    """A reply to an agent with an output schema: the answer as JSON."""
    return answer(parsed.model_dump_json() if parsed else text, finish=finish)


class FakeModel(BaseLlm):
    """Stands in for Gemini: replays answers and records each request ADK sends."""

    model: str = "fake-model"
    answers: list[LlmResponse] = []
    requests: list[LlmRequest] = []

    def __init__(self, *answers: LlmResponse):
        super().__init__(answers=list(answers), requests=[])

    async def generate_content_async(
        self, llm_request: LlmRequest, stream: bool = False
    ) -> AsyncGenerator[LlmResponse, None]:
        self.requests.append(llm_request.model_copy(deep=True))
        yield self.answers.pop(0)


def texts(request: LlmRequest) -> list[str]:
    """The text of every part the request sends, in order."""
    return [part.text for content in request.contents for part in content.parts if part.text]


def sent_json(request: httpx.Request) -> dict:
    return json.loads(request.content)
