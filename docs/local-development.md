# Running the app locally

The app has three parts:

| Part | Runs in | Address |
|---|---|---|
| Database (Postgres + PostGIS) | Docker | `localhost:5432` |
| API (Go) | Docker, or your terminal | http://localhost:8080 |
| Web app (React) | Your terminal | http://localhost:5173 |

The web app forwards every `/v1/...` request to the API, so the browser only ever talks to `localhost:5173`.

## Requirements

- **Docker** with Compose
- **Node 22+**
- **Go**, only to run the API outside Docker or to run its tests. Any version works: an older Go downloads the one this project needs (1.26) automatically.

## First run

From the repository root:

```sh
make db-reset      # start the database, apply migrations, load sample data
make api-up        # build and start the API in Docker
make web-install   # install the web app's dependencies
make web-dev       # start the web app
```

Open http://localhost:5173. `make web-dev` keeps running in that terminal; everything else runs in the background.

To check that the API is up: `curl localhost:8080/readyz` should return `{"status":"ready"}`.

## Every day after that

```sh
make api-up        # starts the database too, if it isn't running
make web-dev
```

Don't run `make db-reset` again unless you want a clean database: it deletes all data.

## Trying the app

- **Sign up** for a new account. The sample users have no password, so you can't log in as them.
- **"Use my location"** searches 15 km around you. The only sample refuge is in Madrid, so elsewhere you'll see no results. To add a refuge near you, put your own coordinates in this command (longitude first) and your two-letter country code in place of `ES`:

  ```sh
  docker compose exec db psql -U postgres -c \
    "INSERT INTO refuges (name, city, country, location, verified_at)
     VALUES ('Test Refuge', 'My city', 'ES', ST_SetSRID(ST_MakePoint(<lng>, <lat>), 4326)::geography, now());"
  ```

## Working on the code

**Frontend:** edit files in `web/src`. The browser updates on save.

**Backend:** the Docker API doesn't see code changes until it's rebuilt. Either:

- run `make api-up` again after each change, or
- for frequent changes, run the API in a terminal instead, which restarts in a second or two:

  ```sh
  make api-down   # free port 8080
  make run        # Ctrl-C and run again after each change
  ```

**Database schema:** add a new file in `db/migrations/` (see [database.md](database.md#running-locally)), then `make migrate`.

`make api-logs` follows the Docker API's logs. Ctrl-C stops following them; the API keeps running.

## Tests

```sh
make test       # API unit tests, no database needed
make test-db    # all API tests against a fresh database (deletes local data)
make web-test   # web app: typecheck, lint and tests
make agent-test # donation agent: lint and tests, no model needed
```

## Donation agent

The LangGraph donation assistant in `agent/` is separate and optional. [agent/README.md](../agent/README.md) has its setup and commands.

## Stopping

| Command | Effect |
|---|---|
| Ctrl-C in the `make web-dev` terminal | Stops the web app |
| `make api-down` | Stops the API; the database keeps running |
| `docker compose stop` | Stops the database too; data is kept |
| `make db-down` | Stops the database and **deletes its data** |

## Troubleshooting

**"port is already allocated" or "address already in use"**: something else is using the port. Common causes:

- A database container from before Compose, such as one named `bc-db`. Remove it with `docker rm -f bc-db` (this deletes its data).
- The Docker API and `make run` both running. Stop one of them.

To use other ports instead:

```sh
DB_PORT=5433 make db-up                # database on 5433
API_PORT=8081 make api-up              # Docker API on 8081
PORT=8081 make run                     # terminal API on 8081
API_PROXY_TARGET=http://localhost:8081 make web-dev   # point the web app at it
```

With `DB_PORT` set, pass the same value to the other `make` commands that use the database, such as `make run` and `make test-db`.

**`make migrate` fails with "already exists"**: the database was set up by hand, outside dbmate, so dbmate doesn't know the tables exist. Start over with `make db-reset`.

**The web app shows "Request failed (502)"**: the web app is running but the API isn't, so the proxy has nowhere to send requests. Start the API with `make api-up` or `make run`. If you moved the API to another port, start the web app with a matching `API_PROXY_TARGET` (see above).
