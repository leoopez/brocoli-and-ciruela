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
- a React web app with login, sign-up, an account page and a nearby-refuges search ([web/README.md](web/README.md))

## Development

Requires Docker, Go 1.26+ (an older Go downloads 1.26 automatically) and Node 22+.

```sh
make db-reset   # start Postgres + PostGIS, migrate, load sample data
make run        # API on http://localhost:8080
make test-db    # all tests against a fresh seeded database (resets local data)

make web-install
make web-dev    # web app on http://localhost:5173, calling the API above
make web-test
```

Copy `.env.example` to `.env` for the settings the API reads.

## Name

Brocoli and Ciruela are the names behind the project: a reminder that this started from real pets, real leftover gear, and the wish to put it to better use.

---

If you care about pets, reuse, and local refuges, you are in the right place.
