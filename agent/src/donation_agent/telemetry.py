"""Logs with tracing: one trace id from the web app, through the agent, to the Go API.

Traces use the W3C Trace Context header, `traceparent`, as the Go API does. Each HTTP
request to the agent starts a span that continues the caller's trace, and the work
inside it gets spans of its own: workflow nodes, model calls and Go API calls. The Go API
call sends its span on, so the Go API's log lines carry the same trace id.

Every log line is one JSON object with the trace, the span, and whatever the request
recorded with `annotate`, such as the user and the conversation. Payloads are logged
with passwords, tokens and other secrets removed, cut to a maximum size, or not at all
with LOG_PAYLOADS=false.
"""

import json
import logging
import re
import secrets
import sys
import time
from collections.abc import Iterator
from contextlib import contextmanager
from contextvars import ContextVar
from dataclasses import dataclass
from datetime import UTC, datetime
from typing import Any

HEADER = "traceparent"
TRACE_ID_HEADER = "x-trace-id"
REDACTED = "[REDACTED]"
CAPTURE_LIMIT = 64 * 1024  # bodies over this are not logged, as in the Go API

log = logging.getLogger("donation_agent.trace")

_SECRET_KEYS = ("password", "token", "secret", "authorization", "api_key", "apikey", "cookie")
_SESSION_TOKEN = re.compile(r"bcs_[A-Za-z0-9_-]+")
_TRACEPARENT = re.compile(r"00-([0-9a-f]{32})-([0-9a-f]{16})-[0-9a-f]{2}")


@dataclass(frozen=True)
class Span:
    trace_id: str
    span_id: str
    parent_id: str | None = None

    def traceparent(self) -> str:
        return f"00-{self.trace_id}-{self.span_id}-01"

    def child(self) -> "Span":
        return Span(self.trace_id, secrets.token_hex(8), self.span_id)


def new_trace() -> Span:
    return Span(secrets.token_hex(16), secrets.token_hex(8))


def from_traceparent(header: str | None) -> Span:
    """A span under the caller's, or a new trace if the header is missing or malformed."""
    match = _TRACEPARENT.fullmatch((header or "").strip())
    if not match or set(match[1]) == {"0"} or set(match[2]) == {"0"}:
        return new_trace()
    return Span(match[1], secrets.token_hex(8), match[2])


_span: ContextVar[Span | None] = ContextVar("span", default=None)
# Shared by the whole request, so fields recorded deep inside it, in another thread
# even, reach its last log line too.
_fields: ContextVar[dict[str, Any] | None] = ContextVar("fields", default=None)


def current_span() -> Span | None:
    return _span.get()


def annotate(**fields: Any) -> None:
    """Adds fields, such as the user, to every later log line of this request."""
    scope = _fields.get()
    if scope is not None:
        scope.update(fields)


@dataclass
class _Options:
    payloads: bool = True
    max_bytes: int = 4096


options = _Options()


def redact(value: Any) -> Any:
    """A copy of a JSON-like value without its secrets."""
    if isinstance(value, dict):
        return {k: REDACTED if is_secret_key(str(k)) else redact(v) for k, v in value.items()}
    if isinstance(value, list | tuple):
        return [redact(v) for v in value]
    if isinstance(value, str):
        return _SESSION_TOKEN.sub(REDACTED, value)
    return value


def is_secret_key(key: str) -> bool:
    key = key.lower()
    return any(s in key for s in _SECRET_KEYS)


def payload(value: Any) -> Any:
    """A value as it should appear in the logs: secrets removed, cut to the maximum
    size. None when payloads are not logged, so the field is left out."""
    if not options.payloads or value is None:
        return None
    value = redact(value)
    encoded = json.dumps(value, ensure_ascii=False, default=str)
    if len(encoded.encode()) <= options.max_bytes:
        return value
    cut = encoded.encode()[: options.max_bytes].decode(errors="ignore")
    return f"{cut}…[{len(encoded.encode()) - len(cut.encode())} more bytes]"


def body_payload(body: bytes, truncated: bool) -> Any:
    """`payload` for a raw HTTP body."""
    if not options.payloads or (not body.strip() and not truncated):
        return None
    if truncated:
        return f"[omitted: body over {CAPTURE_LIMIT} bytes]"
    try:
        return payload(json.loads(body))
    except ValueError:
        return f"[omitted: {len(body)} bytes, not JSON]"


def model_name(model: Any) -> str:
    return getattr(model, "model", None) or type(model).__name__


def model_reply(reply: Any) -> dict[str, Any]:
    """What to log about a model's reply (an ADK LlmResponse), besides its content."""
    if reply is None:
        return {}
    reason = reply.error_code or reply.finish_reason
    usage = reply.usage_metadata
    return {
        "finish_reason": getattr(reason, "name", reason),
        "usage": usage.model_dump(mode="json", exclude_none=True) if usage else None,
    }


@contextmanager
def span(
    name: str, expected: tuple[type[BaseException], ...] = (), **attrs: Any
) -> Iterator[dict[str, Any]]:
    """A span under the current one, logged when it ends with its duration and status.

    Yields a dict: what the block puts in it is logged with the span. An exception in
    `expected` ends the span as "interrupted", not as an error, and so does a block that
    sets attrs["interrupted"] to True.
    """
    parent = _span.get()
    current = parent.child() if parent else new_trace()
    token = _span.set(current)
    start = time.perf_counter()
    status, level = "ok", logging.INFO
    try:
        yield attrs
    except expected:
        status = "interrupted"
        raise
    except BaseException as err:
        status, level = "error", logging.ERROR
        attrs["error"] = f"{type(err).__name__}: {err}"
        raise
    finally:
        if attrs.pop("interrupted", False) and status == "ok":
            status = "interrupted"
        attrs |= {"span": name, "status": status, "duration_ms": _ms_since(start)}
        log.log(level, "span", extra={"fields": attrs})
        _span.reset(token)


def _ms_since(start: float) -> int:
    return round((time.perf_counter() - start) * 1000)


class JsonFormatter(logging.Formatter):
    """One JSON object per line, with the trace and the request's fields.

    Pass fields to log with extra={"fields": {...}}; those that are None are left out.
    """

    def format(self, record: logging.LogRecord) -> str:
        entry: dict[str, Any] = {
            "time": datetime.fromtimestamp(record.created, UTC).isoformat(),
            "level": record.levelname,
            "logger": record.name,
            "msg": record.getMessage(),
        }
        current = _span.get()
        if current:
            entry["trace_id"] = current.trace_id
            entry["span_id"] = current.span_id
            if current.parent_id:
                entry["parent_span_id"] = current.parent_id
        entry |= _fields.get() or {}
        entry |= {k: v for k, v in getattr(record, "fields", {}).items() if v is not None}
        if record.exc_info:
            entry["exc"] = self.formatException(record.exc_info)
        return json.dumps(entry, ensure_ascii=False, default=str)


def setup_logging(level: str = "INFO", payloads: bool = True, max_bytes: int = 4096) -> None:
    """Logs the agent's lines as JSON on stdout. Safe to call more than once."""
    options.payloads, options.max_bytes = payloads, max_bytes
    logger = logging.getLogger("donation_agent")
    logger.setLevel(level.upper())
    if not any(isinstance(h.formatter, JsonFormatter) for h in logger.handlers):
        handler = logging.StreamHandler(sys.stdout)
        handler.setFormatter(JsonFormatter())
        logger.addHandler(handler)


class _Capture:
    def __init__(self) -> None:
        self.data = bytearray()
        self.truncated = False

    def write(self, chunk: bytes) -> None:
        room = CAPTURE_LIMIT - len(self.data)
        self.truncated |= len(chunk) > room
        self.data += chunk[: max(room, 0)]


class TraceMiddleware:
    """ASGI middleware: each HTTP request gets a span continuing the caller's trace,
    and a log line when it ends, with the client, the user and the payloads."""

    def __init__(self, app: Any):
        self.app = app
        self.log = logging.getLogger("donation_agent.http")

    async def __call__(self, scope: dict, receive: Any, send: Any) -> None:
        if scope["type"] != "http":
            await self.app(scope, receive, send)
            return
        headers = {k.decode("latin-1"): v.decode("latin-1") for k, v in scope["headers"]}
        current = from_traceparent(headers.get(HEADER))
        span_token, fields_token = _span.set(current), _fields.set({})
        request_body, response_body = _Capture(), _Capture()
        result = {"status": 500, "bytes": 0}
        start = time.perf_counter()

        async def receive_logged() -> dict:
            message = await receive()
            if message["type"] == "http.request":
                request_body.write(message.get("body", b""))
            return message

        async def send_logged(message: dict) -> None:
            if message["type"] == "http.response.start":
                result["status"] = message["status"]
                message = {
                    **message,
                    "headers": [
                        *message.get("headers", []),
                        (TRACE_ID_HEADER.encode(), current.trace_id.encode()),
                    ],
                }
            elif message["type"] == "http.response.body":
                body = message.get("body", b"")
                result["bytes"] += len(body)
                response_body.write(body)
            await send(message)

        try:
            await self.app(scope, receive_logged, send_logged)
        finally:
            client = scope.get("client")
            fields = {
                "method": scope["method"],
                "path": scope["path"],
                "query": scope.get("query_string", b"").decode("latin-1") or None,
                "status": result["status"],
                "duration_ms": _ms_since(start),
                "response_bytes": result["bytes"],
                "client": {
                    "remote_addr": f"{client[0]}:{client[1]}" if client else None,
                    "forwarded_for": headers.get("x-forwarded-for"),
                    "user_agent": headers.get("user-agent"),
                },
                "request_body": body_payload(bytes(request_body.data), request_body.truncated),
                "response_body": body_payload(bytes(response_body.data), response_body.truncated),
            }
            level = logging.ERROR if result["status"] >= 500 else logging.INFO
            self.log.log(level, "request", extra={"fields": fields})
            _span.reset(span_token)
            _fields.reset(fields_token)
