# API

A JSON API over HTTP, written in Go. Code lives in:

| Path | Contents |
|---|---|
| `cmd/api` | Entry point: config, database pool, HTTP server, graceful shutdown |
| `internal/config` | Settings from environment variables |
| `internal/httpapi` | Routes, handlers, request validation, middleware |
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

## Endpoints

### `GET /healthz`
Liveness. Returns `200 {"status":"ok"}` while the process is up.

### `GET /readyz`
Readiness. Returns `200` if the database answers within 2 seconds, `503` if not.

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
