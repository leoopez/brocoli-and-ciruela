# Brocoli & Ciruela web app

React single-page app for the Go API in the repository root. Built with Vite and TypeScript.

## Run it

```sh
# from the repository root: database and API
make db-reset
make run

# in another terminal
cd web
npm install
npm run dev        # http://localhost:5173
```

In development Vite forwards every `/v1/...` request to the API at `http://localhost:8080`, so the browser sees one origin and no CORS setup is needed. Set `API_PROXY_TARGET` to point it somewhere else.

| Script | |
|---|---|
| `npm run dev` | Dev server with hot reload |
| `npm test` | Vitest, once. `npm run test:watch` to keep it running. |
| `npm run typecheck` | `tsc -b` |
| `npm run lint` | oxlint, warnings fail |
| `npm run build` | Typecheck, then a production build in `dist/` |

## Layout

| Path | Contents |
|---|---|
| `src/api/` | `client.ts` (fetch wrapper, `ApiError`), `endpoints.ts` (one function per API call), `types.ts` (response shapes, in step with `docs/api.md`), `session.ts` (the stored token) |
| `src/auth/` | `AuthProvider` and `useAuth()`, and `RequireAuth`, a route guard that sends anonymous visitors to `/login` |
| `src/pages/` | One component per route. Routes are listed in `src/routes.tsx`. |
| `src/components/` | Shared pieces: layout, form errors |
| `src/lib/` | Helpers: distance formatting, browser location, words for the API's enum values |
| `src/test/` | Test setup, `renderApp()` and `mockApi()` helpers |

## Conventions

- **Server data goes through TanStack Query** (`useQuery`, `useMutation`), not `useEffect` + `useState`. It handles caching, loading and error states.
- **API calls go through `src/api/endpoints.ts`.** Components never call `fetch` directly.
- **Errors:** an `ApiError` carries the API's `code` (for logic) and `message` (for people). `<FormError error={…} />` shows it.
- **Auth:** the session token is kept in `localStorage` so a login survives reloads. Any script on the page can read it, so the app must never render untrusted HTML (no `dangerouslySetInnerHTML` with user content). If the API rejects the token, the client forgets it and the user is logged out, including in other tabs.
- **Tests** render the whole app at a URL with `renderApp('/path')` and fake the API with `mockApi({'POST /v1/auth/login': () => ({status: 200, body: …})})`. An unexpected request fails the test.

## Deploying

`npm run build` produces static files in `dist/`. Serve them so that unknown paths fall back to `index.html`, since routing happens in the browser. The simplest setup serves the app and the API from one origin, with `/v1` going to the API. To call an API on another origin, build with `VITE_API_URL=https://api.example.org`; the API will then need CORS, which it doesn't have yet.
