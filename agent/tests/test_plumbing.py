"""The API client, the tools and the scoring."""

import json

import httpx
import pytest

from donation_agent.api_client import ApiClient, ApiError
from donation_agent.evals import FIELDS, differences, load_examples
from donation_agent.schemas import ExtractedItem
from donation_agent.tools import TOOLS, run_tool

from .conftest import NEEDS, sent_json


def test_search_needs_uses_the_saved_location(api, api_calls):
    text, failed = run_tool(api, "search_needs", {"category": "beds", "size": "m"})
    assert (json.loads(text), failed) == (NEEDS, False)
    query = dict(api_calls[-1].url.params)
    assert query == {
        "lat": "40.441", "lng": "-3.6883", "limit": "10", "category": "beds", "size": "m",
    }  # fmt: skip
    assert api_calls[-1].headers["Authorization"] == "Bearer bcs_test"


def test_tool_failures_are_returned(api):
    assert run_tool(api, "nope", {}) == ("unknown tool: nope", True)
    assert run_tool(api, "search_needs", {"lat": 1}) == ("unknown arguments: lat", True)


def test_every_tool_is_implemented(api):
    assert all(not run_tool(api, tool["function"]["name"], {})[1] for tool in TOOLS)


def test_api_errors_keep_their_code(api, api_calls):
    with pytest.raises(ApiError) as err:
        api.propose_match("i1", "n1")
    assert (err.value.status, err.value.code) == (404, "not_found")
    assert sent_json(api_calls[-1]) == {"item_id": "i1", "need_id": "n1"}


def test_unreachable_api():
    def refuse(request):
        raise httpx.ConnectError("refused")

    with pytest.raises(ApiError) as err:
        ApiClient("http://api.test", transport=httpx.MockTransport(refuse)).ready()
    assert err.value.code == "unreachable"


def test_examples_are_valid():
    for example in load_examples():
        for item in example["items"]:
            assert set(item) == set(FIELDS)
            ExtractedItem(title="x", **item)


def test_differences():
    bed = dict(category="beds", species="dog", size="m", condition=None, quantity=1)
    toy = dict(category="toys", species=None, size=None, condition=None, quantity=2)
    assert differences([bed, toy], [toy, bed]) == []
    assert differences([bed], []) == ["expected 1 items, got 0"]
    assert differences([bed], [bed | {"size": "l"}]) == ["beds.size: expected 'm', got 'l'"]
