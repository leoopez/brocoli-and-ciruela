"""HTTP service behind the web app's chat box: the workflow, one conversation per thread.

A thread is an ADK session of the user who started it.

Start it with `make agent-serve`. The web app sends the owner's session token, and the
agent acts as that owner through the Go API, as the command line does. It needs nothing
else to trust a request: a token the Go API rejects gets nothing done here either.

Errors use the Go API's format, {"error": {"code": ..., "message": ...}}, so the web
app handles both the same way.
"""

import asyncio
import logging
import threading
from collections.abc import Awaitable, Callable

import httpx
from fastapi import FastAPI, Header, Request
from fastapi.exceptions import RequestValidationError
from fastapi.responses import JSONResponse
from google.adk.models.base_llm import BaseLlm
from google.adk.workflow import Workflow
from google.genai.errors import APIError as GoogleAPIError
from pydantic import BaseModel, Field, StrictBool, StrictStr
from starlette.exceptions import HTTPException

from donation_agent import telemetry
from donation_agent.answers import ModelAnswerError
from donation_agent.api_client import ApiClient, ApiError
from donation_agent.config import Settings, load_settings
from donation_agent.describe import describe
from donation_agent.extract import extract
from donation_agent.graph import Conversations, Turn, build_graph
from donation_agent.models import gemini, has_key

log = logging.getLogger("donation_agent.server")

MAX_MESSAGE = 2000


class ServiceError(Exception):
    def __init__(self, status: int, code: str, message: str):
        super().__init__(message)
        self.status, self.code, self.message = status, code, message


class StartBody(BaseModel):
    message: str = Field(min_length=1, max_length=MAX_MESSAGE)


class ReplyBody(BaseModel):
    # Text answers a question; true or false answers the approval. Strict, so that
    # 1 or "yes" is never read as approval.
    reply: StrictBool | StrictStr


def create_app(
    settings: Settings | None = None,
    model: BaseLlm | None = None,
    transport: httpx.BaseTransport | None = None,
) -> FastAPI:
    """`model` and `transport` let tests run without Gemini or the Go API."""
    settings = settings or load_settings()
    telemetry.setup_logging(
        settings.log_level, settings.log_payloads, settings.log_payload_max_bytes
    )
    if model is None:
        if not has_key():
            raise SystemExit("No Gemini API key: set GOOGLE_API_KEY in agent/.env.")
        model = gemini(settings.model)
    conversations = Conversations()  # in memory: they end when the service restarts
    busy: set[str] = set()
    lock = threading.Lock()

    app = FastAPI(title="Donation assistant", docs_url=None, redoc_url=None)
    app.add_middleware(telemetry.TraceMiddleware)

    @app.exception_handler(ServiceError)
    def service_error(_: Request, err: ServiceError) -> JSONResponse:
        return error_response(err.status, err.code, err.message)

    @app.exception_handler(HTTPException)
    def http_error(_: Request, err: HTTPException) -> JSONResponse:
        code = "not_found" if err.status_code == 404 else "http_error"
        return error_response(err.status_code, code, str(err.detail).lower())

    @app.exception_handler(RequestValidationError)
    def invalid_body(_: Request, err: RequestValidationError) -> JSONResponse:
        return error_response(400, "invalid_body", "the request body is not valid")

    def owner_api(authorization: str | None) -> tuple[ApiClient, str]:
        """The Go API, as the user whose token this is, and that user's id."""
        token = (authorization or "").removeprefix("Bearer ").strip()
        if not token:
            raise ServiceError(401, "unauthorized", "a valid session token is required")
        api = ApiClient(settings.api_url, token=token, transport=transport)
        try:
            user = api.me()
        except ApiError as err:
            raise api_failure(err) from err
        telemetry.annotate(
            user={"id": user["id"], "email": user.get("email"), "role": user.get("role")}
        )
        if user.get("role") != "member":
            # Only members donate; associations and staff have no items to list.
            message = "Only member accounts can use the donation assistant."
            raise ServiceError(403, "forbidden", message)
        return api, user["id"]

    def workflow(api: ApiClient) -> Workflow:
        return build_graph(
            lambda message: extract(model, message),
            lambda message, item: describe(model, message, item),
            api,
        )

    def run(thread_id: str | None, work: Callable[[], Awaitable[Turn]]) -> dict:
        """One turn of a conversation. A thread only runs one turn at a time."""
        if thread_id:
            telemetry.annotate(thread_id=thread_id)
            with lock:
                if thread_id in busy:
                    raise ServiceError(
                        409, "busy", "the assistant is still working on your last message"
                    )
                busy.add(thread_id)
        try:
            # A new event loop for each request, in the worker thread FastAPI runs it in.
            return turn(asyncio.run(work()))  # type: ignore[arg-type]
        except ModelAnswerError as err:
            raise ServiceError(
                502, "model_answer", f"The assistant couldn't answer: {err}."
            ) from err
        except GoogleAPIError as err:
            log.warning("model call failed: %s", err)
            raise ServiceError(
                502, "model_unavailable", "The assistant's model is not available."
            ) from err
        except ApiError as err:
            raise api_failure(err) from err
        finally:
            if thread_id:
                with lock:
                    busy.discard(thread_id)

    @app.get("/healthz")
    def healthz() -> dict:
        return {"status": "ok"}

    @app.post("/agent/threads")
    def start(body: StartBody, authorization: str | None = Header(default=None)) -> dict:
        api, user_id = owner_api(authorization)
        return run(None, lambda: conversations.start(workflow(api), user_id, body.message))

    @app.post("/agent/threads/{thread_id}/reply")
    def reply(
        thread_id: str, body: ReplyBody, authorization: str | None = Header(default=None)
    ) -> dict:
        api, user_id = owner_api(authorization)
        # Sessions are per user: someone else's conversation isn't found at all.
        found, _ = asyncio.run(conversations.pause(user_id, thread_id))
        if not found:
            raise ServiceError(404, "thread_not_found", "no such conversation")
        if isinstance(body.reply, str) and not 0 < len(body.reply.strip()) <= MAX_MESSAGE:
            raise ServiceError(
                400, "invalid_body", f"a reply must be 1 to {MAX_MESSAGE} characters"
            )

        async def answer() -> Turn:
            # Checked once the thread is ours, so two replies can't answer the same pause.
            _, pause = await conversations.pause(user_id, thread_id)
            if not waiting_for(pause, body.reply):
                raise ServiceError(409, "not_waiting", "this conversation is not waiting for that")
            kind = pause["kind"]  # type: ignore[index]
            return await conversations.reply(workflow(api), user_id, thread_id, kind, body.reply)

        return run(thread_id, answer)

    return app


def waiting_for(pause: dict | None, reply: bool | str) -> bool:
    """Whether the thread is paused for this kind of reply: text for a question, a
    yes or no for the approval. Anything else would resume it with the wrong value."""
    if pause is None:
        return False
    expected = str if pause["kind"] == "question" else bool
    return isinstance(reply, expected)


def turn(result: Turn) -> dict:
    """What the web app shows next."""
    thread_id, state, pause = result.session_id, result.state, result.pause
    if pause:
        if pause["kind"] == "question":
            return {"thread_id": thread_id, "status": "question", "question": pause["text"]}
        proposals = [public_proposal(p) for p in pause["proposals"]]
        return {"thread_id": thread_id, "status": "approval", "proposals": proposals}

    results = [
        {
            "title": p["item"]["title"],
            "listed": p["item_id"] is not None,
            "offered_to": p["need"]["association_name"] if p["offered"] else None,
            "error": p["error"],
        }
        for p in state.get("proposals", [])
        if state.get("approved")
    ]
    return {
        "thread_id": thread_id,
        "status": "done",
        "found_items": bool(state.get("items")),
        "approved": bool(state.get("approved")),
        "skipped": [item["title"] for item in state.get("skipped", [])],
        "results": results,
    }


def public_proposal(proposal: dict) -> dict:
    need = proposal["need"]
    offer = None
    if need:
        offer = {
            "need_title": need["title"],
            "association_name": need["association_name"],
            "distance_m": need["distance_m"],
            "quantity": min(proposal["item"]["quantity"], need["still_needed"]),
        }
    return {"item": proposal["item"], "description": proposal["description"], "offer": offer}


def api_failure(err: ApiError) -> ServiceError:
    if err.code in ("unauthorized", "invalid_credentials"):
        return ServiceError(401, "unauthorized", "a valid session token is required")
    if err.code == "no_location":
        return ServiceError(422, "no_location", "Add a pickup location first, by listing an item.")
    log.warning("Go API call failed: %s", err)
    return ServiceError(502, "api_unavailable", "The assistant couldn't reach the app's API.")


def error_response(status: int, code: str, message: str) -> JSONResponse:
    return JSONResponse({"error": {"code": code, "message": message}}, status_code=status)
