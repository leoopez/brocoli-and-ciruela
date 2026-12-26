"""The chat box's service, with a fake Go API and a fake model."""

import httpx
import pytest
from fastapi.testclient import TestClient

from donation_agent.config import Settings
from donation_agent.schemas import ExtractedItem, Extraction
from donation_agent.server import create_app

from .conftest import FakeModel, answer, sent_json, structured

SETTINGS = Settings(model="m", api_url="http://api.test", dev_email="", dev_password="")
NEED = {
    "id": "n1", "title": "Dog beds", "size": None, "still_needed": 5,
    "association_name": "Sample Refuge", "distance_m": 2992,
}  # fmt: skip
USERS = {"bcs_ana": "u1", "bcs_ben": "u2", "bcs_assoc": "u3"}
ROLES = {"bcs_assoc": "association"}  # everyone else is a member


def bed(**changes) -> ExtractedItem:
    fields = dict(
        category="beds", title="Dog bed", species="dog", size="m", condition="good", quantity=2
    )
    return ExtractedItem(**fields | changes)


class GoApi:
    """A fake Go API that knows two users and records what it is sent."""

    def __init__(self):
        self.requests: list[httpx.Request] = []

    def __call__(self, request: httpx.Request) -> httpx.Response:
        self.requests.append(request)
        token = request.headers.get("Authorization", "").removeprefix("Bearer ")
        if token not in USERS:
            error = {"code": "unauthorized", "message": "a valid session token is required"}
            return httpx.Response(401, json={"error": error})
        answers = {
            ("GET", "/v1/me"): {"user": {"id": USERS[token], "role": ROLES.get(token, "member")}},
            ("GET", "/v1/locations"): {"data": [{"lat": 40.4, "lng": -3.7}]},
            ("GET", "/v1/needs/nearby"): {"data": [NEED]},
            ("POST", "/v1/items"): {"id": "i1"},
            ("POST", "/v1/matches"): {"id": "m1"},
        }
        return httpx.Response(200, json=answers[(request.method, request.url.path)])

    def sent(self, method: str, path: str) -> list[httpx.Request]:
        return [r for r in self.requests if (r.method, r.url.path) == (method, path)]


@pytest.fixture
def go_api() -> GoApi:
    return GoApi()


def client(go_api: GoApi, *answers) -> TestClient:
    app = create_app(SETTINGS, FakeModel(*answers), httpx.MockTransport(go_api))
    return TestClient(app)


def as_ana(token: str = "bcs_ana") -> dict:
    return {"Authorization": f"Bearer {token}"}


def test_asks_then_lists_and_offers_after_approval(go_api):
    unclear = bed(condition=None)
    chat = client(
        go_api, structured(Extraction(items=[unclear])), structured(Extraction(items=[bed()])),
        answer("A washable bed."),
    )  # fmt: skip

    start = chat.post("/agent/threads", json={"message": "a dog bed"}, headers=as_ana())
    assert start.status_code == 200
    thread = start.json()["thread_id"]
    assert start.json() == {
        "thread_id": thread, "status": "question",
        "question": "What condition is “Dog bed” in: new, like new, good or fair?",
    }  # fmt: skip

    url = f"/agent/threads/{thread}/reply"
    approval = chat.post(url, json={"reply": "good"}, headers=as_ana()).json()
    assert approval["status"] == "approval"
    (proposal,) = approval["proposals"]
    assert proposal["description"] == "A washable bed."
    assert proposal["offer"] == {
        "need_title": "Dog beds", "association_name": "Sample Refuge",
        "distance_m": 2992, "quantity": 2,
    }  # fmt: skip
    assert go_api.sent("POST", "/v1/items") == []

    done = chat.post(url, json={"reply": True}, headers=as_ana()).json()
    assert done["status"] == "done" and done["approved"]
    assert done["results"] == [
        {"title": "Dog bed", "listed": True, "offered_to": "Sample Refuge", "error": None}
    ]
    assert sent_json(go_api.sent("POST", "/v1/matches")[0]) == {"item_id": "i1", "need_id": "n1"}
    # Every call to the Go API is made as the owner.
    assert {r.headers["Authorization"] for r in go_api.requests} == {"Bearer bcs_ana"}


def test_declining_changes_nothing(go_api):
    chat = client(go_api, structured(Extraction(items=[bed()])), answer("A bed."))
    thread = chat.post("/agent/threads", json={"message": "bed"}, headers=as_ana()).json()
    done = chat.post(
        f"/agent/threads/{thread['thread_id']}/reply", json={"reply": False}, headers=as_ana()
    ).json()
    assert (done["status"], done["approved"], done["results"]) == ("done", False, [])
    assert go_api.sent("POST", "/v1/items") == []


def test_nothing_to_donate(go_api):
    chat = client(go_api, structured(Extraction(items=[])))
    done = chat.post("/agent/threads", json={"message": "hi"}, headers=as_ana()).json()
    assert (done["status"], done["found_items"]) == ("done", False)


@pytest.mark.parametrize("headers", [{}, as_ana("bcs_expired")])
def test_needs_a_valid_session(go_api, headers):
    response = client(go_api).post("/agent/threads", json={"message": "bed"}, headers=headers)
    assert response.status_code == 401
    assert response.json()["error"]["code"] == "unauthorized"


def test_only_members_can_use_it(go_api):
    response = client(go_api).post(
        "/agent/threads", json={"message": "bed"}, headers=as_ana("bcs_assoc")
    )
    assert response.status_code == 403
    assert response.json()["error"]["code"] == "forbidden"
    assert go_api.sent("GET", "/v1/needs/nearby") == []


def test_other_users_cannot_continue_a_conversation(go_api):
    chat = client(go_api, structured(Extraction(items=[bed()])), answer("A bed."))
    thread = chat.post("/agent/threads", json={"message": "bed"}, headers=as_ana()).json()
    url = f"/agent/threads/{thread['thread_id']}/reply"
    response = chat.post(url, json={"reply": True}, headers=as_ana("bcs_ben"))
    assert response.status_code == 404
    assert go_api.sent("POST", "/v1/items") == []


@pytest.mark.parametrize("reply", ["yes", 1, None])
def test_approval_needs_true_or_false(go_api, reply):
    chat = client(go_api, structured(Extraction(items=[bed()])), answer("A bed."))
    thread = chat.post("/agent/threads", json={"message": "bed"}, headers=as_ana()).json()
    url = f"/agent/threads/{thread['thread_id']}/reply"
    response = chat.post(url, json={"reply": reply}, headers=as_ana())
    assert response.status_code in (400, 409)
    assert go_api.sent("POST", "/v1/items") == []
    # Still waiting: a real answer works afterwards.
    assert chat.post(url, json={"reply": True}, headers=as_ana()).json()["approved"]


def test_finished_conversations_take_no_replies(go_api):
    chat = client(go_api, structured(Extraction(items=[])))
    thread = chat.post("/agent/threads", json={"message": "hi"}, headers=as_ana()).json()
    url = f"/agent/threads/{thread['thread_id']}/reply"
    assert chat.post(url, json={"reply": "more"}, headers=as_ana()).status_code == 409


def test_model_failures_are_reported(go_api):
    chat = client(go_api, structured(None, finish="SAFETY"))
    response = chat.post("/agent/threads", json={"message": "bed"}, headers=as_ana())
    assert response.status_code == 502
    assert response.json()["error"]["code"] == "model_answer"


@pytest.mark.parametrize("body", [{}, {"message": ""}, {"message": "x" * 2001}])
def test_rejects_bad_messages(go_api, body):
    response = client(go_api).post("/agent/threads", json=body, headers=as_ana())
    assert (response.status_code, response.json()["error"]["code"]) == (400, "invalid_body")


def test_health_check(go_api):
    assert client(go_api).get("/healthz").json() == {"status": "ok"}


def test_unknown_paths_use_the_error_format(go_api):
    response = client(go_api).get("/agent/nope")
    assert (response.status_code, response.json()["error"]["code"]) == (404, "not_found")
