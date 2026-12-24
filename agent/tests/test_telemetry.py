"""Traces and logs: one trace id across services, user and payloads in the logs."""

import json
import logging

import pytest

from donation_agent import telemetry
from donation_agent.schemas import Extraction

from .conftest import answer, structured
from .test_server import GoApi, as_ana, bed, client

CALLER = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
TRACE_ID = "4bf92f3577b34da6a3ce929d0e0e4736"


class Lines(logging.Handler):
    """Formats each record as it is logged, while its trace is still current."""

    def __init__(self):
        super().__init__()
        self.setFormatter(telemetry.JsonFormatter())
        self.lines: list[dict] = []

    def emit(self, record: logging.LogRecord) -> None:
        self.lines.append(json.loads(self.format(record)))

    def named(self, msg: str, **match) -> list[dict]:
        return [
            line
            for line in self.lines
            if line["msg"] == msg and all(line.get(k) == v for k, v in match.items())
        ]


@pytest.fixture
def logs():
    handler = Lines()
    logger = logging.getLogger("donation_agent")
    logger.addHandler(handler)
    yield handler
    logger.removeHandler(handler)


def test_traceparent_continues_the_callers_trace():
    span = telemetry.from_traceparent(CALLER)
    assert (span.trace_id, span.parent_id) == (TRACE_ID, "00f067aa0ba902b7")
    child = span.child()
    assert (child.trace_id, child.parent_id) == (TRACE_ID, span.span_id)
    assert telemetry.from_traceparent(child.traceparent()).parent_id == child.span_id


@pytest.mark.parametrize(
    "header",
    [None, "", "nope", CALLER.upper(), "00-" + "0" * 32 + "-00f067aa0ba902b7-01", CALLER[:-3]],
)
def test_bad_traceparent_starts_a_new_trace(header):
    span = telemetry.from_traceparent(header)
    assert span.parent_id is None and span.trace_id != TRACE_ID and len(span.trace_id) == 32


def test_payload_removes_secrets_and_is_cut_to_size(monkeypatch):
    body = {
        "email": "a@b.co",
        "password": "hunter22",
        "user": {"Token": "bcs_x"},
        "note": "my token is bcs_abc-DEF_1, ok",
        "items": [{"api_key": "k", "title": "Bed"}],
    }
    assert telemetry.payload(body) == {
        "email": "a@b.co",
        "password": "[REDACTED]",
        "user": {"Token": "[REDACTED]"},
        "note": "my token is [REDACTED], ok",
        "items": [{"api_key": "[REDACTED]", "title": "Bed"}],
    }
    monkeypatch.setattr(telemetry.options, "max_bytes", 10)
    assert telemetry.payload({"a": "0123456789"}) == '{"a": "012…[9 more bytes]'
    monkeypatch.setattr(telemetry.options, "payloads", False)
    assert telemetry.payload(body) is None


def test_one_trace_from_the_web_app_to_the_go_api(logs):
    go_api = GoApi()
    chat = client(go_api, structured(Extraction(items=[bed()])), answer("A washable bed."))

    res = chat.post(
        "/agent/threads",
        json={"message": "a dog bed, my password is hunter22"},
        headers=as_ana() | {"traceparent": CALLER},
    )

    assert res.json()["status"] == "approval"
    assert res.headers["x-trace-id"] == TRACE_ID
    # The Go API is sent the trace, under a span of the agent's own.
    for request in go_api.requests:
        span = telemetry.from_traceparent(request.headers["traceparent"])
        assert span.trace_id == TRACE_ID and span.parent_id != "00f067aa0ba902b7"
        assert request.headers["user-agent"].startswith("donation-agent/")

    (request,) = logs.named("request")
    assert request["trace_id"] == TRACE_ID and request["parent_span_id"] == "00f067aa0ba902b7"
    assert request["user"]["id"] == "u1"
    assert request["thread_id"] == res.json()["thread_id"]
    assert request["status"] == 200
    assert request["request_body"] == {"message": "a dog bed, my password is hunter22"}
    assert request["response_body"]["status"] == "approval"

    # Every span is in the trace and carries the user.
    spans = logs.named("span")
    assert {line["trace_id"] for line in spans} == {TRACE_ID}
    # All but the first, the GET /v1/me that finds out who the user is.
    assert spans[0]["path"] == "/v1/me" and "user" not in spans[0]
    assert {line["user"]["id"] for line in spans[1:]} == {"u1"}
    names = [line["span"] for line in spans]
    assert names[:2] == ["go_api", "model.extract"]  # GET /v1/me, then the model
    assert {"node.extract", "node.find_needs", "node.draft", "model.describe"} <= set(names)

    (extract,) = logs.named("span", span="model.extract")
    assert extract["input"] == "a dog bed, my password is hunter22"
    assert extract["output"]["items"][0]["title"] == "Dog bed"
    assert extract["finish_reason"] == "STOP"
    (approve,) = logs.named("span", span="node.approve")
    assert approve["status"] == "interrupted"
    needs = logs.named("span", span="go_api", path="/v1/needs/nearby")
    assert needs[0]["http_status"] == 200 and needs[0]["response_body"]["data"]


def test_tokens_are_never_logged(logs):
    chat = client(GoApi(), structured(Extraction(items=[])))
    chat.post("/agent/threads", json={"message": "hi"}, headers=as_ana())
    chat.post("/agent/threads", json={"message": "hi"}, headers=as_ana("bcs_expired"))
    assert logs.lines
    assert "bcs_" not in json.dumps(logs.lines)


def test_go_api_error_answers_are_not_failed_spans(logs):
    chat = client(GoApi())
    res = chat.post("/agent/threads", json={"message": "hi"}, headers=as_ana("bcs_expired"))
    assert res.status_code == 401
    (me,) = logs.named("span", span="go_api")
    assert (me["status"], me["http_status"], me["level"]) == ("ok", 401, "INFO")
    assert logs.named("request")[0]["status"] == 401
