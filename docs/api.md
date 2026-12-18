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
