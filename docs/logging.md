# Logging and tracing

Every service logs one JSON object per line, and one trace id ties together everything a
single click in the web app causes: the Go API request, or the assistant's request with
its graph steps, model calls and the Go API calls it makes.

## How a trace travels

```
web app ──traceparent──▶ agent (span per request, node, model call, Go API call)
   │                       │
   │                       └──traceparent──▶ Go API (span per request)
   └──────traceparent────────────────────▶ Go API
```

- The web app starts a trace for each request and sends it in the W3C `traceparent`
  header ([web/src/api/client.ts](../web/src/api/client.ts)). An `ApiError` keeps its
  `traceId`.
- The agent and the Go API continue the caller's trace, or start one when there is no
  valid header, and answer with an `X-Trace-Id` header.
- The agent sends its current span on to the Go API, so the Go API's `parent_span_id` is
  the agent's `go_api` span.

To follow one request across services, filter on its trace id:

```sh
docker compose --profile app logs api agent | grep 4bf92f3577b34da6a3ce929d0e0e4736
```

## What is logged

Each line has `trace_id`, `span_id` and, under a caller, `parent_span_id`. Once the
request's session token is checked, it also has `user` (`id`, `email`, `role`), and in
the agent `thread_id`.

| Service | `msg` | Fields |
| --- | --- | --- |
| Go API | `request` | method, path, query, status, duration_ms, response_bytes, client (remote_addr, forwarded_for, user_agent), request_body, response_body |
| agent | `request` | the same, for `/agent/...` |
| agent | `span`, `span: go_api` | method, path, params, request_body, http_status, response_body |
| agent | `span`, `span: model.extract` / `model.describe` | model, input, output, finish_reason, usage |
| agent | `span`, `span: node.<name>` | output: the state changes the graph step returned |

Spans also have `status` (`ok`, `error`, or `interrupted` for a graph step that paused to
ask the owner) and `duration_ms`. Calls the agent makes to the Go API show `user_agent:
donation-agent/…` in the Go API's logs.

## Secrets and size

Payloads are logged with secrets removed: the value of any field whose name contains
`password`, `token`, `secret`, `authorization`, `api_key`, `apikey` or `cookie` becomes
`[REDACTED]`, as does any session token (`bcs_…`) inside a string. A body that is not
JSON, or over 64 KiB, is replaced by a placeholder, since it can't be checked for
secrets. The rest is cut to `LOG_PAYLOAD_MAX_BYTES`.

Address search (`GET /v1/geocode`) is never logged with its query or payloads: they are
someone's home address.

Payloads still hold personal data the owner typed, such as chat messages and pickup
coordinates, and the user's email is on every line. Keep logs where only the team can
read them, or set `LOG_PAYLOADS=false`.

## Settings

Both services read these environment variables (the agent also from `agent/.env`):

| Variable | Default | |
| --- | --- | --- |
| `LOG_LEVEL` | `info` | |
| `LOG_PAYLOADS` | `true` | log request, response, model and graph payloads |
| `LOG_PAYLOAD_MAX_BYTES` | `4096` | per payload, after secrets are removed |
