# API

A JSON API over HTTP, written in Go. Code lives in:

| Path | Contents |
|---|---|
| `cmd/api` | Entry point: config, database pool, HTTP server, graceful shutdown |
| `internal/config` | Settings from environment variables |
| `internal/httpapi` | Routes, handlers, request validation, middleware |
| `internal/auth` | Password hashing (Argon2id) and session tokens |
| `internal/store` | SQL queries, written by hand with [pgx](https://github.com/jackc/pgx) |

## Configuration

| Variable | Default | |
|---|---|---|
| `DATABASE_URL` | none (required) | Postgres connection string |
| `PORT` | `8080` | |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error`. Logs are JSON on stdout. |

## Conventions

- Collections are wrapped as `{"data": [...]}`, so pagination fields can be added later without breaking clients. An empty result is `[]`, never `null`.
- Errors are `{"error": {"code": "...", "message": "..."}}` with a matching HTTP status. `code` is stable and meant for clients to check. `message` is for people to read.
- Coordinates are `lat` and `lng` in degrees (WGS 84). Distances are whole meters.
- Versioned routes start with `/v1`.
- Request bodies are one JSON object, at most 1 MiB. Unknown fields are rejected with `400 invalid_body`.

## Authentication

Sign up or log in to get a session token, then send it on every request that needs a user:

```
Authorization: Bearer bcs_…
```

- Tokens last 30 days. Logging in again issues a new token and leaves other sessions alone, so one person can stay logged in on several devices.
- The server stores only a SHA-256 hash of each token. A lost token can't be recovered, only replaced by logging in again.
- Passwords are hashed with Argon2id (19 MiB, 2 iterations, OWASP settings).
- A missing, unknown or expired token gets `401 unauthorized` with a `WWW-Authenticate: Bearer` header.
- Login gives the same `401 invalid_credentials` for an unknown email, a wrong password or an account with no password, and takes about the same time in each case. Sign-up does reveal that an email is registered (`409 email_taken`).

## Endpoints

### `GET /healthz`
Liveness. Returns `200 {"status":"ok"}` while the process is up.

### `GET /readyz`
Readiness. Returns `200` if the database answers within 2 seconds, `503` if not.

### `POST /v1/auth/signup`

```json
{"email": "ana@example.com", "password": "at least 8 characters", "display_name": "Ana", "role": "owner"}
```

`role` is `owner` (the default) or `refuge_staff`. Admin accounts can't be created through the API. Email is case-insensitive. Password must be 8 to 128 characters, display name 1 to 80.

Returns `201`:

```json
{
  "user": {"id": "…", "email": "ana@example.com", "display_name": "Ana", "role": "owner",
           "email_verified": false, "created_at": "…"},
  "token": "bcs_…",
  "expires_at": "2027-01-17T11:24:20Z"
}
```

Errors: `400 invalid_body`, `409 email_taken`.

### `POST /v1/auth/login`

```json
{"email": "ana@example.com", "password": "…"}
```

Returns `200` with the same body as sign-up. Errors: `400 invalid_body`, `401 invalid_credentials`.

### `POST /v1/auth/logout` (needs a token)
Ends the session the token belongs to. Returns `204`.

### `GET /v1/me` (needs a token)
Returns `200 {"user": {…}}` for the logged-in user.

### `GET /v1/categories`
All item categories, sorted by name.

```json
{"data": [{"id": "…", "slug": "beds", "name": "Beds", "parent_id": null}]}
```

### `GET /v1/refuges/nearby`
Refuges within a radius of a point, nearest first. Soft-deleted refuges are excluded.

| Query | Required | Range | Default |
|---|---|---|---|
| `lat` | yes | -90 to 90 | |
| `lng` | yes | -180 to 180 | |
| `radius_m` | no | 1 to 50000 | 15000 |
| `limit` | no | 1 to 100 | 20 |

```json
{"data": [{
  "id": "…", "name": "Sample Refuge", "city": "Madrid", "country": "ES",
  "lat": 40.4168, "lng": -3.7038, "distance_m": 2992,
  "verified": true, "open_needs": 1
}]}
```

`open_needs` counts needs that are `open` or `partially_fulfilled`. Refuge locations are public, so exact coordinates are returned. Owner and item locations never are (see [database.md](database.md#design-decisions)).

### `GET /v1/needs/nearby`
What refuges near a point are asking for: most urgent first, then nearest. Closed, fulfilled and expired needs are excluded.

Takes `lat`, `lng`, `radius_m` and `limit` as above, plus optional filters that describe the item on offer:

| Query | Keeps needs that |
|---|---|
| `category` | are in this category (a slug from `/v1/categories`) |
| `species` | accept this species. `any` keeps all. |
| `size` | accept this size, or any size |

```json
{"data": [{
  "id": "…", "title": "Dog beds for winter", "description": null,
  "category": "beds", "species": "dog", "size": null, "urgency": "high", "still_needed": 5,
  "refuge_id": "…", "refuge_name": "Sample Refuge", "refuge_verified": true, "distance_m": 2992
}]}
```

The routes below all need a token, and only ever show or use the logged-in user's own locations, items and offers.

### `POST /v1/locations`
Adds a place to hand items off from.

```json
{"label": "Home", "lat": 40.441, "lng": -3.6883, "city": "Madrid", "postal_code": "28006", "is_default": true}
```

Only `lat` and `lng` are required; `label` defaults to `Home`. The first location is always the default. A later one with `is_default: true` takes over. Returns `201` with the location. Exact coordinates are returned only here and in `GET /v1/locations`, to their owner.

### `GET /v1/locations`
Your pickup locations, default first.

### `GET /v1/geocode`
Places matching a typed address, for owners who don't share their browser's location. Takes `q`, 3 to 200 characters. Saves nothing: send the chosen place to `POST /v1/locations`.

```json
{"data": [{"name": "Calle de Serrano 1, Madrid, España", "city": "Madrid", "postal_code": "28001", "lat": 40.421, "lng": -3.688}]}
```

Up to 5 places, best first, with coordinates rounded to about 100 m. An address nothing matches returns an empty list. The lookup uses OpenStreetMap's Nominatim (`GEOCODER_URL`, `GEOCODER_USER_AGENT`), at most one request a second for the whole API, so a busy moment can make it slower. Errors: `400 invalid_body`, `502 geocoder_unavailable` when Nominatim can't answer.

### `POST /v1/items`
Lists an item to give away.

```json
{"category": "beds", "title": "Medium dog bed", "description": "Washable cover", "species": "dog",
 "size": "m", "condition": "good", "quantity": 1, "pickup_location_id": "…"}
```

| Field | Required | Values |
|---|---|---|
| `category` | yes | a slug from `/v1/categories` |
| `title` | yes | 1 to 120 characters |
| `condition` | yes | `new`, `like_new`, `good`, `fair` |
| `description` | no | up to 2000 characters |
| `species` | no, `any` | `dog`, `cat`, `bird`, `small_mammal`, `reptile`, `fish`, `other`, `any` |
| `size` | no | `xs`, `s`, `m`, `l`, `xl`, `one_size` |
| `quantity` | no, 1 | 1 to 1000 |
| `pickup_location_id` | no | one of your locations; your default if left out |

Returns `201` with the item. Errors: `400 invalid_body`, `422 category_not_found`, `422 location_not_found` (also when you have no location yet). Sending the same request twice creates two items.

### `GET /v1/items`
Your items, newest first. Optional `limit`, 1 to 100, default 20.

### `POST /v1/matches`
Offers one of your items to the refuge behind a need.

```json
{"item_id": "…", "need_id": "…", "quantity": 1}
```

Without `quantity`, it offers as many as the item has and the need still wants. Returns `201` with the match in status `proposed`. The item stays `available` until the refuge accepts.

| Error | Meaning |
|---|---|
| `404 item_not_found` | No such item, or it isn't yours |
| `404 need_not_found` | No such need |
| `409 item_unavailable` | The item is reserved, donated, withdrawn or past its date |
| `409 need_closed` | The need is fulfilled, closed or expired |
| `409 already_offered` | The item already has an active offer, so retrying is safe |
| `422 not_compatible` | Category, species or size doesn't fit. An item with no size doesn't fit a need that names one. |
| `422 quantity_too_large` | More than the item has or the need still wants |

### `GET /v1/matches`
Offers you've made, newest first. Optional `limit`, 1 to 100, default 20.
