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

- **You start logged in.** `make web-dev` logs the browser in as a development member,
  `dev@example.com` (password `dev-password`), signing it up the first time, with a default
  address in Mexico City and 8 mock items listed. Most fit a nearby demo association's need, so
  "Offer to an association" can be tried at once. The items are listed again whenever the user has
  none. It needs the API running first. If the API isn't up, the app starts
  logged out. Logging out, or in as someone else, lasts until the next `make web-dev`.
  `DEV_LOGIN=off make web-dev` turns it off; `DEV_USER_EMAIL` and `DEV_USER_PASSWORD` pick
  another user.
- **Sign up** for a new account to try sign-up itself. The sample users have no password, so
  you can't log in as them.
- **"Use my location"** searches 15 km around you, and shows only verified associations. Outside Mexico City and Madrid you'll see none. To add one near you, put your own coordinates in this command (longitude first) and your two-letter country code in place of `ES`:

  ```sh
  docker compose exec db psql -U postgres -c \
    "INSERT INTO associations (name, city, country, location, status)
     VALUES ('Test Association', 'My city', 'ES', ST_SetSRID(ST_MakePoint(<lng>, <lat>), 4326)::geography, 'verified');"
  ```

## Trying associations and staff review

An association signs up through its own process, and staff verify it before members can
see it.

1. **Register an association.** Log out, open
   [localhost:5173/associations/signup](http://localhost:5173/associations/signup), create
   the account, then fill in the association's details and address. It shows "Waiting for
   review", and members can't see it yet.
2. **Make a staff account.** Sign up a normal account, or use one you have, then promote it:

   ```sh
   make staff EMAIL=you@example.com
   ```

   Log in as it again; the header now shows **Review associations**.
3. **Review it.** Verify the association, or ask for changes with a note. The association
   sees the note on its page, and editing its details sends it back for review. Once verified,
   it appears in members' searches.

The demo data adds two pending associations, Albergue Patas Felices and Refugio Bigotes
Azcapotzalco, so the review queue has something in it straight away.

4. **Run its shop.** Once verified, the association's page shows **Your shop**: add an item
   with a price in pesos (0 gives it away), then edit its stock or withdraw it. Members see
   it on the home page, under **From associations' shops**, after searching near the
   association. The **Buy** button stays disabled until payments are built
   ([payments.md](payments.md)).

The three verified demo associations already have a few items in their shops, so searching
from Roma Norte shows some straight away.

## Demo data in Mexico City

Each time the API starts, `make api-up` or `make run`, it makes sure Mexico City has
100 made-up members. They're spread across 20 neighbourhoods, each with a home address and
1 to 4 items listed. Five demo associations, with needs, are added too: three verified, and
two pending review. It only adds what is
missing, so a restart never duplicates anything. The API logs `demo data ready` with what
it added.

- **See it:** after you log in, open the home page, and give the browser a Mexico City
  location (in Chrome: DevTools → More tools → Sensors → Location, for example
  19.419, -99.162). Or save a Mexico City default address on the Account page.
- **More or fewer members:** `DEMO_USERS=300 make run`, or `DEMO_USERS=300 make api-up`.
  Raising the number adds only the new members. Lowering it removes nobody.
- **Off:** `DEMO_USERS=0`. It's off by default outside `make run` and Docker Compose, so
  production never gets demo data.
- **Remove it:** `make db-reset`, or delete the users whose email starts with
  `demo-mexico-city-` (their locations and items go with them).

Demo members have no password, so nobody can log in as them. The data lives in
[internal/demo](../internal/demo), where another city can be added to `Areas` and picked
with `DEMO_AREA`.

## Working on the code

**Frontend:** edit files in `web/src`. The browser updates on save.

**Backend:** the Docker API doesn't see code changes until it's rebuilt. Either:

- run `make api-up` again after each change, or
- for frequent changes, run the API in a terminal instead, which restarts in a second or two:

  ```sh
  make api-down   # free port 8080
  make run        # Ctrl-C and run again after each change
  ```

**Database schema:** until launch, edit `db/migrations/001_init.sql` and run `make db-reset`. After launch, add a new migration file instead (see [database.md](database.md#changing-the-schema)).

**Item photos** are files: the Docker API keeps them in the `photos` volume, and `make run` in `data/photos`, which git ignores. `make db-down` and `make db-reset` delete the volume along with the database, so photo files and their rows stay in step. `make run` doesn't use the volume, so photos uploaded through it don't show in the Docker API, and the other way round.

`make api-logs` follows the Docker API's logs. Ctrl-C stops following them; the API keeps running.

## Tests

```sh
make test       # API unit tests, no database needed
make test-db    # all API tests against a fresh database (deletes local data)
make web-test   # web app: typecheck, lint and tests
make agent-test # donation agent: lint and tests, no model needed
```

## Donation assistant (optional)

The web app's **Assistant** page is a chat box for the donation agent in `agent/`. It needs a Gemini API key: copy `agent/.env.example` to `agent/.env` and set `GOOGLE_API_KEY` (see [agent/README.md](../agent/README.md#model-access)).

Run the assistant in Docker, next to the API:

```sh
make agent-up      # builds and starts it on :8090, and the API if needed
make agent-logs    # follow its logs
make agent-down    # stop it
```

Or in a terminal, which is quicker while changing its code: `make agent-down`, then `make agent-serve`. Restart it after each change.

The web app forwards `/agent/...` to port 8090, like `/v1/...` to the API. Without the assistant running, the rest of the app works and the Assistant page says it isn't available. Conversations live in memory, so restarting the assistant ends them.

## Stopping

| Command | Effect |
|---|---|
| Ctrl-C in the `make web-dev` terminal | Stops the web app |
| `make agent-down` | Stops the assistant |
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

**The API fails on a column or table after you pull**: someone changed `001_init.sql`, which `make migrate` won't reapply. Run `make db-reset` (it deletes local data), then restart the API.

**The web app shows "Request failed (502)"**: the web app is running but the API isn't, so the proxy has nowhere to send requests. Start the API with `make api-up` or `make run`. If you moved the API to another port, start the web app with a matching `API_PROXY_TARGET` (see above).
