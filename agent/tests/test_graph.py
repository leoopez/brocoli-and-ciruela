"""The workflow with fake model calls and a fake API that keeps what it is sent."""

import asyncio

import pytest

from donation_agent.api_client import ApiError
from donation_agent.graph import Conversations, Turn, build_graph
from donation_agent.schemas import ExtractedItem, Extraction


def item(**changes) -> ExtractedItem:
    bed = dict(
        category="beds", title="Dog bed", species="dog", size="m", condition="good", quantity=1
    )
    return ExtractedItem(**bed | changes)


def need(**changes) -> dict:
    need = {"id": "n1", "title": "Beds", "size": None, "association_name": "Sample Refuge"}
    return need | changes


class FakeApi:
    def __init__(self, *needs: dict):
        self.needs = list(needs)
        self.created: list[dict] = []
        self.offers: list[tuple[str, str]] = []
        self.create_errors: dict[str, ApiError] = {}  # by title
        self.offer_error: ApiError | None = None

    def home(self):
        return {"lat": 1.0, "lng": 2.0}

    def nearby_needs(self, lat, lng, **filters):
        return self.needs

    def create_item(self, **fields):
        if fields["title"] in self.create_errors:
            raise self.create_errors[fields["title"]]
        self.created.append(fields)
        return {"id": f"i{len(self.created)}"}

    def propose_match(self, item_id, need_id):
        if self.offer_error:
            raise self.offer_error
        self.offers.append((item_id, need_id))


class Chat:
    """One conversation with the workflow, as the server runs it."""

    def __init__(self, api, extractions):
        answers, self.messages = list(extractions), []

        async def extract(message):
            self.messages.append(message)
            return Extraction(items=answers.pop(0))

        async def describe(message, item):
            return "A bed."

        self.workflow = build_graph(extract, describe, api)
        self.conversations = Conversations()
        self.turn = asyncio.run(self.conversations.start(self.workflow, "u", "my message"))

    def reply(self, value) -> Turn:
        kind = self.turn.pause["kind"]
        self.turn = asyncio.run(
            self.conversations.reply(self.workflow, "u", self.turn.session_id, kind, value)
        )
        return self.turn


def start(api, *extractions: list[ExtractedItem]):
    """Run until the first pause. Each extraction answers one extract call."""
    chat = Chat(api, extractions)
    return chat, chat.turn, chat.messages


def pause(turn: Turn) -> dict:
    assert turn.pause is not None
    return turn.pause


def test_lists_and_offers_after_approval():
    api = FakeApi(need())
    graph, result, _ = start(api, [item(), item(title="Toy", category="toys", size=None)])
    assert pause(result)["kind"] == "approval"
    assert api.created == [] and api.offers == []

    result = graph.reply(True)
    assert [fields["title"] for fields in api.created] == ["Dog bed", "Toy"]
    assert api.created[0]["description"] == "A bed."
    assert "size" not in api.created[1]  # unknown, so not sent
    assert api.offers == [("i1", "n1"), ("i2", "n1")]
    assert all(p["offered"] and not p["error"] for p in result.state["proposals"])


@pytest.mark.parametrize("answer", [False, "yes", "no", 1])
def test_changes_nothing_unless_the_answer_is_true(answer):
    api = FakeApi(need())
    graph, _, _ = start(api, [item()])
    assert graph.reply(answer).state["approved"] is False
    assert api.created == [] and api.offers == []


def test_asks_once_for_missing_details():
    api = FakeApi(need())
    unclear = item(size=None, condition=None)
    graph, result, messages = start(api, [unclear], [item(size=None)])
    question = pause(result)
    assert question["kind"] == "question"
    assert "condition" in question["text"] and "size" in question["text"]

    # The size is still unknown, but the owner isn't asked again.
    result = graph.reply("good, no idea about size")
    assert pause(result)["kind"] == "approval"
    assert messages[1].startswith("my message") and "no idea about size" in messages[1]


def test_skips_items_without_a_condition():
    api = FakeApi(need())
    unclear = item(title="Mystery bed", condition=None)
    graph, _, _ = start(api, [item(), unclear], [item(), unclear])
    result = graph.reply("don't know")
    assert [p["item"]["title"] for p in pause(result)["proposals"]] == ["Dog bed"]
    assert [i["title"] for i in result.state["skipped"]] == ["Mystery bed"]


def test_ends_when_there_is_nothing_to_list():
    _, result, _ = start(FakeApi(), [])
    assert result.pause is None and "proposals" not in result.state

    graph, _, _ = start(FakeApi(), [item(condition=None)], [item(condition=None)])
    result = graph.reply("don't know")
    assert result.pause is None and "proposals" not in result.state


def test_unknown_size_does_not_go_to_a_need_that_names_one():
    api = FakeApi(need(id="large", size="l"), need(id="any size"))
    _, result, _ = start(api, [item(category="toys", size=None)])
    assert pause(result)["proposals"][0]["need"]["id"] == "any size"


def test_lists_without_an_offer_when_nobody_needs_it():
    api = FakeApi()
    graph, _, _ = start(api, [item()])
    result = graph.reply(True)
    assert len(api.created) == 1 and api.offers == []
    assert result.state["proposals"][0]["offered"] is False


def test_one_failed_item_does_not_stop_the_others():
    api = FakeApi(need())
    api.create_errors["Dog bed"] = ApiError(0, "unreachable", "timed out")
    graph, _, _ = start(api, [item(), item(title="Second bed")])
    first, second = graph.reply(True).state["proposals"]
    assert "timed out" in first["error"] and not first["offered"]
    assert second["offered"] and api.offers == [("i1", "n1")]


@pytest.mark.parametrize("code, offered", [("already_offered", True), ("need_closed", False)])
def test_refused_offers(code, offered):
    api = FakeApi(need())
    api.offer_error = ApiError(409, code, "refused")
    graph, _, _ = start(api, [item()])
    (proposal,) = graph.reply(True).state["proposals"]
    assert proposal["item_id"] == "i1"
    assert proposal["offered"] is offered and bool(proposal["error"]) is not offered
