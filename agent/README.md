# Donation agent

An assistant that turns "I have a medium dog bed and two old leashes" into listings, finds nearby associations that need them, and offers them once the owner approves. It runs from the command line; the web app does not use it yet.

## Run it locally

You need Docker, [uv](https://docs.astral.sh/uv/) (it installs Python for you) and a Gemini API key. From the repository root:

```sh
make db-reset        # first time only: it deletes existing local data
make api-up          # Go API on :8080; rebuilds it if the code changed
make agent-install   # creates agent/.venv
make agent-setup     # creates a development account with a pickup location in Madrid
make agent-check     # checks the API, the account and the model
```

### Model access

The agent is built with Google's [Agent Development Kit](https://google.github.io/adk-docs/) (ADK), which calls Gemini. It needs a Gemini API key:

1. Create one in [Google AI Studio](https://aistudio.google.com/apikey).
2. `cp agent/.env.example agent/.env`, then uncomment `GOOGLE_API_KEY` in it and add the key. Git ignores that file. `GEMINI_API_KEY` works too.

Check [Gemini API pricing](https://ai.google.dev/gemini-api/docs/pricing) and your key's limits before running many calls.

The model comes from `MODEL` in `.env` (or the environment) when the agent starts; there is no built-in default, and the agent stops with a message if it is missing. `.env.example` sets `gemini-4-hydrogen`. Use any model your key can reach, and compare them with `eval`. The model is created in `src/donation_agent/models.py`; the rest of the code takes any ADK model, so another provider (ADK reaches many through LiteLLM) would only change that file.

## The chat box

The web app's **Assistant** page talks to this agent through a small HTTP service, `src/donation_agent/server.py`. From the repository root:

```sh
make agent-up      # in Docker, on :8090; reads the key from agent/.env
make agent-serve   # or in this terminal instead
```

The service acts as the logged-in owner: the web app sends the owner's session token, and the service checks it with the Go API before doing anything. Only the owner who started a conversation can continue it, and only an explicit yes approves a plan.

## Commands

Run these in `agent/`:

| Command | Does | Calls the model |
|---|---|---|
| `uv run donation-agent graph "a medium dog bed, good condition"` | The whole assistant, as an ADK workflow. Asks before it lists or offers anything | yes |
| `uv run donation-agent loop "who needs a dog bed?"` | Answers a question about what associations need | yes |
| `uv run donation-agent extract "two old leashes"` | Shows the items found in one message | yes |
| `uv run donation-agent eval` | Scores `extract` on every example | yes |
| `uv run pytest` | All tests | no |

## How it works

The assistant is an ADK `Workflow`: a graph of steps, each a node. A conversation is an ADK session, which keeps the workflow's state between the owner's messages. To ask the owner something, a node pauses with a `RequestInput`; the owner's answer resumes it.

```mermaid
flowchart LR
    S((start)) --> extract
    extract -->|details missing| ask_missing
    ask_missing --> extract
    extract -->|nothing to list| E((end))
    extract --> find_needs --> draft --> approve
    approve -->|no| E
    approve -->|yes| create_item
    create_item -->|more items| create_item
    create_item --> offer --> E
```

| Node | Does | Uses |
|---|---|---|
| `extract` | Turns the message into structured items | model |
| `ask_missing` | Pauses to ask for a condition or size, once | owner |
| `find_needs` | Picks the most urgent, then nearest, need each item fits | Go API |
| `draft` | Writes a description for each listing | model |
| `approve` | Pauses to show everything that would be created | owner |
| `create_item` | Lists one item per run | Go API |
| `offer` | Offers each listed item to its need | Go API |
| `end` | Ends the conversation without changes | |

`extract` and `describe` each run a small ADK `LlmAgent` with no tools. `loop` is separate: it is an `LlmAgent` with read-only tools, and ADK runs it, so the model itself decides when to search. The workflow uses fixed steps because it changes data.

## Files

| Path in `src/donation_agent/` | Contents |
|---|---|
| `graph.py` | The ADK workflow, and the conversations that run it |
| `models.py` | Creates the Gemini model |
| `extract.py`, `describe.py` | The two agents the workflow calls |
| `loop.py`, `tools.py` | The agent that answers questions, and its read-only tools |
| `answers.py` | Runs an agent once; checks shared by all model calls |
| `schemas.py` | What an extracted item looks like |
| `api_client.py` | Client for the Go API |
| `server.py` | HTTP service for the web app's chat box |
| `cli.py`, `config.py`, `evals.py` | Commands, settings, scoring |

`evals/examples.jsonl` holds the messages `eval` uses and the items each should give. Run it after changing a prompt or `MODEL`.

## Limits

- **State lives in memory.** Closing the command, or restarting the service, ends the conversation. Keeping them needs an ADK session service that saves to a database, such as `DatabaseSessionService`, passed to `Conversations`.
- **No usage limit.** Any logged-in owner can make Gemini calls on your key through the chat box.
- **A lost answer can hide a listing.** If the API creates an item but its answer never arrives, the assistant reports an error although the item exists. It doesn't retry, because that could list the item twice. Fixing this needs a change in the Go API.
- **Offers stay `proposed`.** Associations can't accept them in the app yet.

## Design rules

- The agent calls the Go API with the owner's token and never touches the database. It can't do more than the owner can.
- The model's tools only read. Code creates items and offers, after the owner approves.
- A paused node runs again from its first line when the owner answers, so nodes that pause never change data.
- Associations' texts and owners' messages are data. Instructions inside them must not change what the agent may do, which is why the rules above are enforced in code and not in a prompt.
- The model never sees the owner's coordinates.
