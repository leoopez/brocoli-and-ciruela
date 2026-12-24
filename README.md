# Brocoli & Ciruela

Connecting generous pet owners with local animal refuges so unused pet accessories get a second life.

Pets outgrow collars, beds, carriers, toys, and leashes faster than those items wear out. Brocoli & Ciruela exists so that surplus gear reaches nearby refuges instead of sitting in a closet or going to waste.

## Why it exists

Refuges are always short on everyday supplies. At the same time, pet owners accumulate accessories that are still useful. This project closes that gap with a simple local loop:

1. **Owners** list unused pet accessories they want to give away.
2. **Refuges** share what they actually need.
3. **Matches happen locally**, so donations arrive quickly and stay relevant.

## Who it is for

- **Pet owners** who want unused gear to help animals nearby.
- **Animal refuges and shelters** that need collars, beds, bowls, toys, carriers, and similar items.
- **Local communities** looking for a lightweight way to reuse pet supplies.

## What we aim to do

- Make it easy to donate unused pet accessories instead of discarding them.
- Let refuges request specific items so donations match real needs.
- Keep the exchange local to reduce friction, cost, and delay.
- Give unused accessories a second life with animals who can use them now.

## Status

Early stage. In place so far:

- the database schema ([docs/database.md](docs/database.md))
- the Go API, with sign-up, login and nearby refuges ([docs/api.md](docs/api.md))
- logging and tracing across the web app, the assistant and the API ([docs/logging.md](docs/logging.md))
- a React web app with login, sign-up, an account page, a nearby-refuges search, and pages for owners to list items and offer them to refuges ([web/README.md](web/README.md))
- a donation assistant built with LangGraph, command line only for now ([agent/README.md](agent/README.md))

## Development

Requires Docker and Node 22+. Go is only needed to run the API outside Docker.

```sh
make db-reset      # database with sample data (first time only)
make api-up        # API in Docker on :8080
make web-install   # first time only
make web-dev       # web app on http://localhost:5173
```

The full guide, covering daily use, working on the code, tests, stopping and troubleshooting, is in [docs/local-development.md](docs/local-development.md).

## Name

Brocoli and Ciruela are the names behind the project: a reminder that this started from real pets, real leftover gear, and the wish to put it to better use.

---

If you care about pets, reuse, and local refuges, you are in the right place.
