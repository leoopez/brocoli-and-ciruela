# Donation agent

An assistant that turns "I have a medium dog bed and two old leashes" into listings, finds nearby refuges that need them, and offers them once the owner approves. It runs from the command line; the web app does not use it yet.

## Run it locally

You need Docker, [uv](https://docs.astral.sh/uv/) (it installs Python for you) and model access. From the repository root:

```sh
make db-reset        # first time only: it deletes existing local data
make api-up          # Go API on :8080; rebuilds it if the code changed
make agent-install   # creates agent/.venv
make agent-setup     # creates a development account with a pickup location in Madrid
make agent-check     # checks the API, the account and the model
```

### Model access

The agent calls Claude. Usage is billed to a Claude Console account, which is separate from a claude.ai plan. Pick one:

- **Sign in with the browser:** install the [`ant` CLI](https://github.com/anthropics/anthropic-cli), then run `ant auth login`. There is no key to store. If you also use Claude Code and it warns that its own login is ending, run `/login` there first; otherwise it can switch to this sign-in and bill your Console account.
- **Use an API key:** `cp agent/.env.example agent/.env`, then set `ANTHROPIC_API_KEY` in it. Git ignores that file.

The default model is `claude-opus-5-5`. Set `MODEL` in `.env` to change it. Consider setting a spending limit in the Console.

## Commands

Run these in `agent/`:

| Command | Does | Paid calls |
|---|---|---|
| `uv run donation-agent graph "a medium dog bed, good condition"` | The whole assistant. Asks before it lists or offers anything | yes |
| `uv run donation-agent loop "who needs a dog bed?"` | Answers a question about what refuges need | yes |
| `uv run donation-agent extract "two old leashes"` | Shows the items found in one message | yes |
| `uv run donation-agent eval` | Scores `extract` on every example | yes |
| `uv run pytest` | All tests | no |

## How it works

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

`loop` is separate: there the model itself decides when to search. The graph uses fixed steps because it changes data.

## Files

| Path in `src/donation_agent/` | Contents |
|---|---|
| `graph.py` | The LangGraph graph |
| `extract.py`, `describe.py` | The two model calls the graph makes |
| `loop.py`, `tools.py` | The tool-calling loop and its read-only tools |
| `answers.py` | Checks shared by all model calls |
| `schemas.py` | What an extracted item looks like |
| `api_client.py` | Client for the Go API |
| `cli.py`, `config.py`, `evals.py` | Commands, settings, scoring |

`evals/examples.jsonl` holds the messages `eval` uses and the items each should give. Run it after changing a prompt or `MODEL`.

## Limits

- **State lives in memory.** Closing the command in the middle loses the conversation. A web version needs a checkpointer that saves to a database.
- **A lost answer can hide a listing.** If the API creates an item but its answer never arrives, the assistant reports an error although the item exists. It doesn't retry, because that could list the item twice. Fixing this needs a change in the Go API.
- **Offers stay `proposed`.** Refuges can't accept them in the app yet.

## Design rules

- The agent calls the Go API with the owner's token and never touches the database. It can't do more than the owner can.
- The model's tools only read. Code creates items and offers, after the owner approves.
- An interrupted node runs again from its first line, so nodes that pause never change data.
- Refuges' texts and owners' messages are data. Instructions inside them must not change what the agent may do, which is why the rules above are enforced in code and not in a prompt.
- The model never sees the owner's coordinates.
