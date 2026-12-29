# API

A JSON API over HTTP, written in Go. Code lives in:

| Path | Contents |
|---|---|
| `cmd/api` | Entry point: config, database pool, HTTP server, graceful shutdown |
| `internal/config` | Settings from environment variables |
| `internal/httpapi` | Routes, handlers, request validation, middleware |
| `internal/auth` | Password hashing (Argon2id) and session tokens |
| `internal/store` | SQL queries, written by hand with [pgx](https://github.com/jackc/pgx) |
| `internal/photos` | Cleaning uploaded item photos, and keeping them on disk |

## Configuration

| Variable | Default | |
|---|---|---|
| `DATABASE_URL` | none (required) | Postgres connection string |
| `PORT` | `8080` | |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error`. Logs are JSON on stdout. |
| `PHOTO_DIR` | `data/photos` (`/data/photos` in Docker) | Folder for item photos, made if missing. Compose keeps it in the `photos` volume. |

## Conventions

- Collections are wrapped as `{"data": [...]}`, so pagination fields can be added later without breaking clients. An empty result is `[]`, never `null`.
- Errors are `{"error": {"code": "...", "message": "..."}}` with a matching HTTP status. `code` is stable and meant for clients to check. `message` is for people to read.
- Coordinates are `lat` and `lng` in degrees (WGS 84). Distances are whole meters.
- Versioned routes start with `/v1`.
- Request bodies are one JSON object, at most 1 MiB. Unknown fields are rejected with `400 invalid_body`. Photo uploads are the exception: a multipart form, at most 10 MB.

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

### Roles

Every account has one `role`, and the API checks it on every route that needs a token. A token with the wrong role gets `403 forbidden`.

| Role | How it's created | Can |
|---|---|---|
| `member` | `POST /v1/auth/signup` | Donate: pickup locations, items and offers. Make friends with other members, and apply to be a gold member of associations. |
| `association` | `POST /v1/auth/signup/association` | Register one association and edit it. Once staff verify it, members see it, and it can run a shop and approve gold members. |
| `staff` | By hand: `make staff EMAIL=…` | Review associations |

An association moves through these statuses:

| Status | Staff can move it to |
|---|---|
| `pending` | `verified`, `rejected` |
| `rejected` | `verified`. The association's own edit also sends it back to `pending`. |
| `verified` | `suspended` |
| `suspended` | `verified` |

- **pending:** waiting for staff. New associations start here, and a rejected one comes back here when it edits its details.
- **verified:** public. It shows in `GET /v1/associations/nearby`, its needs show in `GET /v1/needs/nearby`, members can offer to them, and its shop shows in `GET /v1/listings/nearby`.
- **rejected:** staff asked for changes; `review_note` says which.
- **suspended:** hidden again by staff, and it can't edit its details or its shop. Its needs stop taking offers.

## Endpoints

### `GET /healthz`
Liveness. Returns `200 {"status":"ok"}` while the process is up.

### `GET /readyz`
Readiness. Returns `200` if the database answers within 2 seconds, `503` if not.

### `POST /v1/auth/signup`

Creates a `member` account.

```json
{"email": "ana@example.com", "password": "at least 8 characters", "display_name": "Ana"}
```

Email is case-insensitive. Password must be 8 to 128 characters, display name 1 to 80. There is no `role` field: sending one is `400 invalid_body`.

Returns `201`:

```json
{
  "user": {"id": "…", "email": "ana@example.com", "display_name": "Ana", "role": "member",
           "email_verified": false, "discoverable": false, "created_at": "…"},
  "token": "bcs_…",
  "expires_at": "2027-01-17T11:24:20Z"
}
```

Errors: `400 invalid_body`, `409 email_taken`.

### `POST /v1/auth/signup/association`
Same body and answers as `POST /v1/auth/signup`, but creates an `association` account. It is step 1 of an association's sign-up; step 2 is `POST /v1/associations`, once the account can search for its address with `GET /v1/geocode`.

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

### `GET /v1/associations/nearby`
Verified associations within a radius of a point, nearest first. Pending, rejected, suspended and deleted ones are left out.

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
  "open_needs": 1
}]}
```

`open_needs` counts needs that are `open` or `partially_fulfilled`. Association locations are public, so exact coordinates are returned. Member and item locations never are (see [database.md](database.md#design-decisions)).

### `GET /v1/needs/nearby`
What verified associations near a point are asking for: most urgent first, then nearest. Closed, fulfilled and expired needs are excluded.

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
  "association_id": "…", "association_name": "Sample Refuge", "distance_m": 2992
}]}
```

The routes below, up to `GET /v1/matches`, need a `member` token, and only ever show or use that member's own locations, items and offers. `GET /v1/geocode` also takes an `association` token.

### `POST /v1/locations`
Adds a place to hand items off from.

```json
{"label": "Home", "lat": 40.441, "lng": -3.6883, "city": "Madrid", "postal_code": "28006", "is_default": true}
```

Only `lat` and `lng` are required; `label` defaults to `Home`. The first location is always the default. A later one with `is_default: true` takes over. Returns `201` with the location. Exact coordinates are returned only here and in `GET /v1/locations`, to the member they belong to.

### `GET /v1/locations`
Your pickup locations, default first.

### `GET /v1/geocode`
Places matching a typed address, for members who don't share their browser's location and for associations registering theirs. Takes `q`, 3 to 200 characters. Saves nothing: send the chosen place to `POST /v1/locations`.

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

Every item comes with `photos`, in the order they were added, the first being its main photo. A new item has none: add them next with `POST /v1/items/{id}/photos`.

```json
"photos": [{"id": "…", "url": "/v1/photos/9f2c…e1.jpg"}]
```

### `POST /v1/items/{id}/photos`
Adds a photo to one of your items, after the ones it has. Send a `multipart/form-data` body with the image in the field `photo`:

```sh
curl -H "Authorization: Bearer $TOKEN" -F photo=@bed.jpg http://localhost:8080/v1/items/$ID/photos
```

- JPEG or PNG, at most 10 MB and 4096 pixels on each side. An item can have up to 5 photos.
- The API decodes the image and saves it again as a JPEG. That drops its metadata, such as the GPS position phones write into photos, which would give away where the member lives. The web app also shrinks photos to 1600 pixels before sending them.

Returns `201` with the photo, `{"id": "…", "url": "/v1/photos/….jpg"}`. Errors: `400 invalid_body` (a bad id, or no `photo` field), `404 item_not_found` (no item of yours has that id), `409 too_many_photos`, `413 photo_too_large`, `422 invalid_photo` (not a JPEG or PNG, or too many pixels), `503 photos_unavailable`.

### `GET /v1/photos/{key}`
A photo, as `image/jpeg`. No token needed. The key is random, so only someone given the URL can see the photo, much as with a shared link. A key always names the same image, so responses can be cached for a year. Errors: `404 photo_not_found`.

### `GET /v1/items`
Your items, newest first, with their photos. Optional `limit`, 1 to 100, default 20.

### `POST /v1/matches`
Offers one of your items to the association behind a need.

```json
{"item_id": "…", "need_id": "…", "quantity": 1}
```

Without `quantity`, it offers as many as the item has and the need still wants. Returns `201` with the match in status `proposed`. The item stays `available` until the association accepts.

| Error | Meaning |
|---|---|
| `404 item_not_found` | No such item, or it isn't yours |
| `404 need_not_found` | No such need |
| `409 item_unavailable` | The item is reserved, donated, withdrawn or past its date |
| `409 need_closed` | The need is fulfilled, closed or expired, or its association is no longer verified |
| `409 already_offered` | The item already has an active offer, so retrying is safe |
| `422 not_compatible` | Category, species or size doesn't fit. An item with no size doesn't fit a need that names one. |
| `422 quantity_too_large` | More than the item has or the need still wants |

### `GET /v1/matches`
Offers you've made, newest first. Optional `limit`, 1 to 100, default 20.

### Friends (needs a `member` token)
Members can be friends with other members. One member asks and the other accepts, and friendship then goes both ways. Friends know each other by display name only: no route shows a friend's email.

A friend, from your side:

```json
{"user_id": "…", "display_name": "Ben", "status": "friends", "since": "2026-12-20T10:00:00Z"}
```

`status` is `friends`, `incoming` (they asked you) or `outgoing` (you asked them). `since` is when you became friends, or when the request was sent.

#### `GET /v1/friends`
Your friends and open requests both ways: incoming first, then friends, then outgoing, each by name.

#### `POST /v1/friends`
Asks the member with this email to be friends: `{"email": "ben@example.com"}`, or a member found in [people nearby](#people-nearby-needs-a-member-token) by id: `{"user_id": "…"}`. Send one or the other. If they had already asked you, you become friends instead. Returns `201` with the friend. Errors: `400 invalid_body`, `404 member_not_found` (no member has that email; association and staff accounts can't be friends; by id, the member isn't discoverable and has no friendship or request with you), `409 already_friends`, `409 already_asked`, `422 cannot_friend_self`.

#### `POST /v1/friends/{userID}/accept`
Accepts their request. Accepting again is fine. Returns `200` with the friend. Errors: `404 friend_not_found`, `409 not_yours_to_accept` (you sent that request).

#### `DELETE /v1/friends/{userID}`
Ends a friendship, declines their request, or withdraws yours. Returns `204`. Errors: `404 friend_not_found`.

### People nearby (needs a `member` token)
Members can choose to be found by other members near them, like a local network. It is off until they turn it on. A discoverable member is found by the default address of their pickup locations; one with no default address isn't found.

#### `PUT /v1/me/discoverable`
Turns it on or off: `{"discoverable": true}`. Returns `200 {"user": {…}}`, the updated user. Errors: `400 invalid_body`.

#### `GET /v1/people/nearby`
Discoverable members within `radius_m` of the point, nearest first, leaving you out. Anyone logged in as a member can search, discoverable or not.

| Param | Required | Default | Notes |
|---|---|---|---|
| `lat` | yes | | -90 to 90 |
| `lng` | yes | | -180 to 180 |
| `q` | no | | part of their display name, case ignored, up to 80 characters |
| `radius_m` | no | 15000 | 1 to 50000 |
| `limit` | no | 20 | 1 to 100 |

```json
{"data": [{"user_id": "…", "display_name": "Ben", "city": "Madrid", "distance_km": 2, "mutual_friends": 1, "status": null}]}
```

Addresses stay private: a member's point is never returned, only their city and `distance_km`, the distance rounded up to the whole kilometre (at least 1). `mutual_friends` counts friends you share. `status` is where you stand with them, as in [Friends](#friends-needs-a-member-token), or `null` when neither has asked. Connect with `POST /v1/friends {"user_id"}`. Errors: `400 invalid_query`.

### Gold members
A gold member follows and backs an association. It isn't one of the accounts that run the association, and it has no payment for now (see [payments.md](payments.md)). A member applies, the association approves or declines, and either side can end it later.

| Status | Means | Next |
|---|---|---|
| `pending` | Waiting for the association | It approves (`active`) or declines; the member can withdraw |
| `active` | A gold member | The association can remove them (`declined`); the member can leave |
| `declined` | Declined or removed | The member can apply again |

Only verified associations take applications, and an association that is no longer verified can't decide. A member's own memberships leave out associations that are no longer public.

#### `GET /v1/gold-memberships` (needs a `member` token)
Your gold memberships and applications, newest first:

```json
{"data": [{"id": "…", "association_id": "…", "association_name": "Patitas Unidas", "status": "active",
           "message": "I volunteer on Saturdays", "applied_at": "…", "decided_at": "…"}]}
```

#### `POST /v1/associations/{id}/gold-membership` (needs a `member` token)
Applies to a verified association, with an optional `message` of up to 500 characters: `{"message": "I volunteer on Saturdays"}`. Returns `201` with the membership, `pending`. Errors: `400 invalid_body`, `404 association_not_found` (missing or not verified), `409 already_applied`, `409 already_gold`.

#### `DELETE /v1/associations/{id}/gold-membership` (needs a `member` token)
Withdraws a pending application, or stops being a gold member. Returns `204`. A declined application stays on record, so the association's decision isn't lost. Errors: `404 gold_membership_not_found`.

### Associations (needs an `association` token)

#### `POST /v1/associations`
Registers the account's association, in status `pending`. An account has at most one.

```json
{
  "name": "Patitas Unidas", "legal_name": "Patitas Unidas A.C.", "tax_id": "PUA123456AB1",
  "description": "…", "website": "https://patitas.example",
  "contact_email": "hola@patitas.example", "contact_phone": "55 1234 5678",
  "address_line": "Calle Colima 100, Roma Norte", "city": "Ciudad de México", "region": "CDMX",
  "postal_code": "06700", "country": "MX", "lat": 19.419, "lng": -99.162
}
```

Only `name`, `lat` and `lng` are required. `country` is a two-letter code and defaults to `MX`; `tax_id` (the RFC in Mexico) is stored in capitals; `website` must be `http` or `https`. Returns `201` with the association:

```json
{
  "id": "…", "name": "Patitas Unidas", "…": "the fields above",
  "status": "pending", "review_note": null, "reviewed_at": null, "created_at": "…",
  "account_email": "lucia@example.com", "account_name": "Lucía"
}
```

Errors: `400 invalid_body`, `409 association_exists`.

#### `GET /v1/associations/mine`
The account's association, with its `status` and staff's `review_note`. `404 no_association` until it is registered.

#### `PUT /v1/associations/mine`
Replaces the details, with the same body as `POST /v1/associations`. A `rejected` association goes back to `pending` for another review; a `verified` one stays verified. Errors: `404 no_association`, `409 suspended`.

#### `GET /v1/associations/mine/gold-members`
The members who applied to be your gold members. Pending applications come first, oldest first, then the rest, newest first. Optional `status` (`pending`, `active` or `declined`) and `limit`, 1 to 100, default 20. Each shows the member by name, with no contact details, and with how many donations they have handed over to you:

```json
{"data": [{"id": "…", "user_id": "…", "display_name": "Ana", "status": "pending", "message": "I walk dogs there",
           "donations": 3, "member_since": "…", "applied_at": "…", "decided_at": null}]}
```

#### `POST /v1/associations/mine/gold-members/{id}/decision`
Approves or declines an application, or removes a gold member: `{"status": "active"}` or `{"status": "declined"}`. Returns `200` with the gold member. Errors: `400 invalid_body`, `403 not_verified`, `404 gold_membership_not_found`, `409 invalid_transition` (for example, approving a declined one: the member applies again instead).

### Shop

Verified associations offer donated items to members at a very low price, which works as a donation to them. Prices are in centavos (`price_cents`), from 0 (free) to 100000 (1,000 MXN). Paying in the app isn't built yet: see [payments.md](payments.md).

#### `GET /v1/listings/nearby`
In-stock items from verified associations near a point, nearest first, then newest. No token needed. Takes `lat`, `lng`, `radius_m` and `limit` as for `GET /v1/associations/nearby`, plus optional `category` (a slug) and `species` (`any` keeps all; items for `any` animal always match).

```json
{"data": [{
  "id": "…", "category": "collars", "title": "Collar de cuero para perro mediano", "description": "…",
  "species": "dog", "size": "m", "condition": "like_new", "quantity": 3,
  "price_cents": 4000, "currency": "MXN",
  "association_id": "…", "association_name": "Refugio Huellitas Roma", "distance_m": 385
}]}
```

Withdrawn and sold-out items (`quantity` 0) are left out, as are the shops of associations that aren't verified.

#### `POST /v1/listings` (needs an `association` token)
Adds an item to the association's shop. The association must be verified, or the answer is `403 not_verified`.

```json
{"category": "collars", "title": "Collar de cuero", "description": "…", "species": "dog", "size": "m",
 "condition": "like_new", "quantity": 3, "price_cents": 4000}
```

`category`, `title`, `condition` and `price_cents` are required. `species` defaults to `any`, `quantity` to 1 (at least 1). Returns `201` with the listing, which adds `status` (`active`), `currency`, `created_at` and `updated_at`. Errors: `400 invalid_body`, `403 not_verified`, `422 category_not_found`.

#### `GET /v1/listings/mine` (needs an `association` token)
The association's whole shop, newest first, including withdrawn and sold-out items. It works whatever the association's status. Optional `limit`, 1 to 100, default 20.

#### `PUT /v1/listings/{id}` (needs an `association` token)
Replaces a listing, with the same body as `POST /v1/listings` plus an optional `status`, `active` or `withdrawn` (left out: unchanged). `quantity` can be 0, which marks it sold out. Errors: `400 invalid_body`, `403 not_verified`, `404 listing_not_found` (no such listing in this association's shop), `422 category_not_found`.

### Staff (needs a `staff` token)

#### `GET /v1/staff/associations`
Associations for review, oldest first, so the longest-waiting come first. Optional `status` (`pending`, `verified`, `rejected` or `suspended`; all when left out) and `limit`, 1 to 100, default 20.

#### `POST /v1/staff/associations/{id}/review`

```json
{"status": "rejected", "note": "Falta el RFC de la asociación."}
```

`status` is `verified`, `rejected` or `suspended`. `note` is shown to the association, up to 500 characters, and is required unless verifying. The allowed moves are in [Roles](#roles). Returns `200` with the association. Errors: `404 association_not_found`, `409 invalid_transition`.
