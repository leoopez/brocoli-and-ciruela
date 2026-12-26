"""Command line for the donation agent: `uv run donation-agent --help`."""

import argparse
import sys
import uuid
from functools import partial

from google.genai.errors import APIError as GoogleAPIError
from langchain_core.language_models import BaseChatModel
from langchain_google_genai.chat_models import ChatGoogleGenerativeAIError
from langgraph.checkpoint.memory import InMemorySaver
from langgraph.types import Command

from donation_agent import evals
from donation_agent.answers import ModelAnswerError
from donation_agent.api_client import ApiClient, ApiError
from donation_agent.config import Settings, load_settings
from donation_agent.describe import describe
from donation_agent.extract import extract
from donation_agent.graph import build_graph
from donation_agent.loop import StepLimitError, run_loop
from donation_agent.models import chat_model


def setup(settings: Settings) -> None:
    """Create the development account and its pickup location. Safe to repeat."""
    api = ApiClient(settings.api_url)
    try:
        api.signup(settings.dev_email, settings.dev_password, "Agent development")
        print(f"created account {settings.dev_email}")
    except ApiError as err:
        if err.code != "email_taken":
            raise
        api.login(settings.dev_email, settings.dev_password)
        print(f"account {settings.dev_email} already exists")
    if api.locations():
        print("pickup location already exists")
    else:
        # About 3 km from the sample association in db/seed.sql.
        api.create_location(label="Home", city="Madrid", lat=40.441, lng=-3.6883)
        print("created a pickup location in Madrid")


def login(settings: Settings) -> ApiClient:
    api = ApiClient(settings.api_url)
    api.login(settings.dev_email, settings.dev_password)
    return api


def check(settings: Settings, model: BaseChatModel) -> None:
    """Check each thing the agent depends on. Makes one tiny model call."""
    ApiClient(settings.api_url).ready()
    print(f"ok  Go API at {settings.api_url}")
    login(settings)
    print(f"ok  development account {settings.dev_email}")
    usage = model.invoke("Reply with the word ready.").usage_metadata or {}
    tokens = f"{usage.get('input_tokens', '?')} tokens in, {usage.get('output_tokens', '?')} out"
    print(f"ok  {settings.model} ({tokens})")


def donate(model: BaseChatModel, settings: Settings, message: str) -> None:
    """Run the graph, with the terminal standing in for the app."""
    graph = build_graph(
        partial(extract, model),
        partial(describe, model),
        login(settings),
        InMemorySaver(),
    )
    config = {"configurable": {"thread_id": str(uuid.uuid4())}}
    result = graph.invoke({"message": message}, config)
    while "__interrupt__" in result:
        try:
            answer = reply(result["__interrupt__"][0].value)
        except (EOFError, KeyboardInterrupt):
            # Nothing is listed before the approval, which is the last pause.
            sys.exit("\ncancelled, nothing was listed")
        result = graph.invoke(Command(resume=answer), config)
    print(summary(result))


def reply(pause: dict) -> str | bool:
    if pause["kind"] == "question":
        print(pause["text"])
        return input("> ")
    for proposal in pause["proposals"]:
        item, need = proposal["item"], proposal["need"]
        facts = [item["category"], item["species"], item["size"], item["condition"]]
        print(f"\n{item['quantity']} x {item['title']} ({', '.join(f for f in facts if f)})")
        print(f"  {proposal['description']}")
        if need:
            count = min(item["quantity"], need["still_needed"])
            km = need["distance_m"] / 1000
            print(f"  Offer {count} to {need['association_name']}, {km:.1f} km: {need['title']}")
        else:
            print("  No association nearby is asking for this. It will only be listed.")
    return input("\nList these items and send the offers? [y/N] ").strip().lower() in ("y", "yes")


def summary(state: dict) -> str:
    if not state["items"]:
        return "found nothing to donate in that message"
    lines = [f"skipped {i['title']}: its condition is unknown" for i in state.get("skipped", [])]
    if "proposals" not in state:
        return "nothing was listed: the condition of the items is unknown"
    if not state["approved"]:
        return "\n".join([*lines, "not approved, nothing was listed"])
    for proposal in state["proposals"]:
        line = proposal["item"]["title"] + ": "
        line += "listed" if proposal["item_id"] else "not listed"
        if proposal["offered"]:
            line += f", offered to {proposal['need']['association_name']}"
        if proposal["error"]:
            line += f" ({proposal['error']})"
        lines.append(line)
    return "\n".join(lines)


def run(args: argparse.Namespace) -> int:
    settings = load_settings()
    if args.command == "setup":
        setup(settings)
        return 0

    model = chat_model(settings.model)
    extract_message = partial(extract, model)
    if args.command == "check":
        check(settings, model)
    elif args.command == "extract":
        print(extract_message(args.message).model_dump_json(indent=2))
    elif args.command == "loop":
        print(run_loop(model, login(settings), args.message))
    elif args.command == "graph":
        donate(model, settings, args.message)
    elif args.command == "eval":
        return 0 if evals.run(extract_message) else 1
    return 0


def main() -> None:
    parser = argparse.ArgumentParser(prog="donation-agent")
    commands = parser.add_subparsers(dest="command", required=True)
    commands.add_parser("setup", help="create the development account and pickup location")
    commands.add_parser("check", help="check the API, the account and the model")
    commands.add_parser("eval", help="score extract() on evals/examples.jsonl")
    for name, text in [
        ("extract", "turn a message into items"),
        ("loop", "answer a question about what associations need"),
        ("graph", "list items and offer them to associations, asking before any change"),
    ]:
        commands.add_parser(name, help=text).add_argument("message")

    try:
        sys.exit(run(parser.parse_args()))
    except ApiError as err:
        hint = ""
        if err.code == "unreachable":
            hint = "\nStart the API with `make api-up` in the repository root."
        elif err.code in ("invalid_credentials", "no_location"):
            hint = "\nCreate the development account and its location with `make agent-setup`."
        sys.exit(f"Go API: {err}{hint}")
    except (StepLimitError, ModelAnswerError) as err:
        sys.exit(f"stopped: {err}")
    except ValueError as err:
        # What the Gemini model raises when it is created without a key.
        if "API key required" not in str(err):
            raise
        sys.exit("no Gemini API key set up yet. See 'Model access' in agent/README.md.")
    except (ChatGoogleGenerativeAIError, GoogleAPIError) as err:
        hint = ""
        if "API key" in str(err) or "PERMISSION_DENIED" in str(err):
            hint = "\nSee 'Model access' in agent/README.md."
        sys.exit(f"model call failed: {err}{hint}")
