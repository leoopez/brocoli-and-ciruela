"""Command line for the donation agent: `uv run donation-agent --help`."""

import argparse
import asyncio
import logging
import sys
from functools import partial

from google.adk.agents import LlmAgent
from google.adk.models.base_llm import BaseLlm
from google.genai.errors import APIError as GoogleAPIError

from donation_agent import evals
from donation_agent.answers import ModelAnswerError, last_reply, run_agent
from donation_agent.api_client import ApiClient, ApiError
from donation_agent.config import Settings, load_settings
from donation_agent.describe import describe
from donation_agent.extract import extract
from donation_agent.graph import Conversations, build_graph
from donation_agent.loop import StepLimitError, run_loop
from donation_agent.models import gemini, has_key

NO_KEY = "no Gemini API key set up yet. See 'Model access' in agent/README.md."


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


def check(settings: Settings, model: BaseLlm) -> None:
    """Check each thing the agent depends on. Makes one tiny model call."""
    ApiClient(settings.api_url).ready()
    print(f"ok  Go API at {settings.api_url}")
    login(settings)
    print(f"ok  development account {settings.dev_email}")
    agent = LlmAgent(name="check", model=model)
    usage = last_reply(asyncio.run(run_agent(agent, "Reply with the word ready."))).usage_metadata
    tokens_in = usage.prompt_token_count if usage else "?"
    tokens_out = usage.candidates_token_count if usage else "?"
    print(f"ok  {settings.model} ({tokens_in} tokens in, {tokens_out} out)")


def donate(model: BaseLlm, settings: Settings, message: str) -> None:
    """Run the workflow, with the terminal standing in for the app."""
    workflow = build_graph(partial(extract, model), partial(describe, model), login(settings))
    conversations = Conversations()
    turn = asyncio.run(conversations.start(workflow, "cli", message))
    while turn.pause:
        try:
            answer = reply(turn.pause)
        except (EOFError, KeyboardInterrupt):
            # Nothing is listed before the approval, which is the last pause.
            sys.exit("\ncancelled, nothing was listed")
        turn = asyncio.run(
            conversations.reply(workflow, "cli", turn.session_id, turn.pause["kind"], answer)
        )
    print(summary(turn.state))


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

    if not has_key():
        sys.exit(NO_KEY)
    model = gemini(settings.model)

    def extract_message(message: str):
        return asyncio.run(extract(model, message))

    if args.command == "check":
        check(settings, model)
    elif args.command == "extract":
        print(extract_message(args.message).model_dump_json(indent=2))
    elif args.command == "loop":
        print(asyncio.run(run_loop(model, login(settings), args.message)))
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

    # ADK logs a failed node with its whole traceback. The errors below say what failed.
    logging.getLogger("google_adk").setLevel(logging.CRITICAL)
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
        # What the Gemini client raises at its first call without a key.
        if "No API key" not in str(err):
            raise
        sys.exit(NO_KEY)
    except GoogleAPIError as err:
        hint = ""
        if "API key" in str(err) or "PERMISSION_DENIED" in str(err):
            hint = "\nSee 'Model access' in agent/README.md."
        sys.exit(f"model call failed: {err}{hint}")
