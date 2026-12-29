# Database architecture

Brocoli & Ciruela links two sides. **Members** give away pet accessories they no longer use, and **associations** (animal shelters and rescues) post what they need. An association signs up separately and is public only once platform staff verify it. The database records both sides, the location of each, and every agreed donation from proposal to handoff.

- **Engine:** PostgreSQL 14+ with PostGIS 3+ (plus `pgcrypto` and `citext`)
- **Schema:** [`db/migrations/001_init.sql`](../db/migrations/001_init.sql), applied by dbmate. It builds the whole schema in one step (see [Changing the schema](#changing-the-schema)).
- **Sample data:** [`db/seed.sql`](../db/seed.sql)

## Entity-relationship diagram

```mermaid
erDiagram
  users ||--o{ owner_locations : "has"
  users ||--o{ sessions : "logs in with"
  users ||--o{ items : "lists"
  users ||--o| association_members : "manages"
  users ||--o{ friendships : "asks"
  users ||--o{ friendships : "is asked"
  users ||--o{ gold_memberships : "backs as gold member"
  associations ||--o{ gold_memberships : "backed by"
  associations ||--o{ association_members : "managed by"
  associations ||--o{ needs : "posts"
  associations ||--o{ listings : "sells"
  categories ||--o{ listings : "classifies"
  categories ||--o{ items : "classifies"
  categories ||--o{ needs : "classifies"
  categories ||--o{ categories : "parent of"
  owner_locations ||--o{ items : "pickup point"
  items ||--o{ item_photos : "has"
  items ||--o{ matches : "offered in"
  associations ||--o{ matches : "receives"
  needs |o--o{ matches : "fulfilled by"
  matches ||--o{ messages : "thread"
  matches ||--o{ match_events : "history"

  users {
    uuid id PK
    citext email UK
    text display_name
    user_role role
    boolean discoverable
  }
  associations {
    uuid id PK
    text name
    geography location
    association_status status
    timestamptz reviewed_at
  }
  owner_locations {
    uuid id PK
    uuid user_id FK
    geography location
    bool is_default
  }
  items {
    uuid id PK
    uuid owner_id FK
    uuid category_id FK
    pet_species species
    item_condition condition
    listing_status status
    geography location
  }
  needs {
    uuid id PK
    uuid association_id FK
    uuid category_id FK
    int quantity_requested
    int quantity_fulfilled
    need_status status
  }
  matches {
    uuid id PK
    uuid item_id FK
    uuid association_id FK
    uuid need_id FK
    match_status status
  }
  friendships {
    uuid requester_id PK
    uuid addressee_id PK
    friendship_status status
  }
  gold_memberships {
    uuid id PK
    uuid user_id FK
    uuid association_id FK
    gold_membership_status status
  }
  listings {
    uuid id PK
    uuid association_id FK
    uuid category_id FK
    int quantity
    int price_cents
    shop_listing_status status
  }
```

## Tables

| Table | Purpose |
|---|---|
| `users` | Every account. `role` is `member` (everyone who donates), `association` (an association's login) or `staff` (platform staff, made by hand). Accounts are soft-deleted with `deleted_at`. A member with `discoverable` on shows up in other members' people-nearby search, by the default `owner_locations` point; it is off by default. |
| `associations` | Shelters and rescues, each with a geographic point, legal name and tax id (RFC). `status` is `pending` until staff review it, then `verified`, `rejected` or `suspended`; only `verified` ones are public. `review_note`, `reviewed_by` and `reviewed_at` record the last review. |
| `association_members` | Links an association account to the association it manages. A unique index allows one association per account; an association could have several accounts later. |
| `owner_locations` | Places a member can hand items off from, such as home or work. Each member has at most one default. |
| `categories` | Item types (collars, beds, carriers, and so on). A self-reference allows subcategories later. |
| `items` | A member's listing. Holds species, size, condition, quantity, and a `location` copied from the pickup point so geo search reads one indexed column. |
| `item_photos` | Ordered storage keys for each item's photos, up to 5, at `position` 0 upwards. Image bytes are never stored in Postgres: the API keeps the files in `PHOTO_DIR` (see [api.md](api.md#post-v1itemsidphotos)). |
| `needs` | An association's request. `quantity_fulfilled` counts toward `quantity_requested`, and a check constraint stops it from going over. |
| `matches` | An agreed or proposed donation of one item to one association, optionally tied to a need. |
| `listings` | An item in an association's shop, offered to members at a symbolic price: `price_cents` from 0 (free) to 100000 (1,000 MXN), in `currency` (MXN). `status` is `active` or `withdrawn`; at `quantity` 0 it is sold out. Members see only active, in-stock listings of verified associations. It has no location of its own: it is at its association's. |
| `messages` | Chat between member and association within a match, so neither side has to share contact details. |
| `match_events` | Append-only log of match status changes. Used for donation history, impact numbers, and disputes. |
| `friendships` | Two members who are friends, or one who asked the other. One row per pair, whoever asked: a unique index on the pair, in either order, enforces it. `status` is `pending` until the other member accepts (`accepted`, with `accepted_at`). Declining or unfriending deletes the row. |
| `gold_memberships` | A member who follows and backs an association, as distinct from `association_members`, the accounts that run it. One row per member and association. `status` is `pending` until the association decides (`active` or `declined`, with `decided_at` and `decided_by`). Applying again after a decline sets it back to `pending`. Leaving deletes the row, except a declined one, which is kept. |
| `sessions` | Login sessions. Stores only a SHA-256 hash of each token, so a database leak exposes no usable tokens. Deleting the row logs that session out. |

## Finding matches nearby

Every location is a `geography(Point, 4326)` column with a GiST index. A "nearby" search is `ST_DWithin(a.location, b.location, meters)`, which uses the index and measures real distance on the Earth's surface.

**Available items within 15 km that fit an association's open needs:**

```sql
SELECT i.id, i.title, n.title AS need,
       round(ST_Distance(i.location, r.location)) AS distance_m
FROM associations r
JOIN needs n  ON n.association_id = r.id
             AND n.status IN ('open', 'partially_fulfilled')
JOIN items i  ON i.category_id = n.category_id
             AND i.status = 'available'
             AND (n.species = 'any' OR i.species IN (n.species, 'any'))
             AND (n.size IS NULL OR i.size = n.size)
             AND ST_DWithin(i.location, r.location, 15000)
WHERE r.id = $1
ORDER BY n.urgency DESC, distance_m;
```

**Verified associations near a member that need a given category:**

```sql
SELECT r.id, r.name, n.title, n.quantity_requested - n.quantity_fulfilled AS still_needed,
       round(ST_Distance(r.location, $1::geography)) AS distance_m
FROM needs n
JOIN associations r ON r.id = n.association_id AND r.status = 'verified' AND r.deleted_at IS NULL
JOIN categories c ON c.id = n.category_id
WHERE c.slug = $2
  AND n.status IN ('open', 'partially_fulfilled')
  AND ST_DWithin(r.location, $1::geography, 15000)
ORDER BY distance_m;
```

Suggested matches are computed by queries like these and are not stored. A `matches` row is written only once someone acts on a suggestion, by proposing or accepting a donation.

## Donation lifecycle

```mermaid
stateDiagram-v2
  [*] --> proposed
  proposed --> accepted
  proposed --> declined
  accepted --> scheduled
  accepted --> cancelled
  scheduled --> completed
  scheduled --> cancelled
  declined --> [*]
  cancelled --> [*]
  completed --> [*]
```

The application performs each transition in one transaction, together with these side effects:

| Match transition | Side effects |
|---|---|
| any | Insert a `match_events` row. |
| → `accepted` | `items.status = 'reserved'` |
| → `completed` | Set `matches.completed_at`. Set `items.status = 'donated'` and `items.donated_at`. Add `matches.quantity` to `needs.quantity_fulfilled`, and set the need's status to `partially_fulfilled` or `fulfilled`. |
| → `declined` / `cancelled` | `items.status = 'available'` again. |

The database enforces these invariants:

- **One live match per item:** a partial unique index on `matches(item_id)` covers `proposed`, `accepted`, and `scheduled`.
- **No over-fulfilment:** `needs.quantity_fulfilled` can never exceed `quantity_requested`.
- **Matching timestamps:** `donated_at` is set if and only if the item is `donated`, and `completed_at` is set if and only if the match is `completed`.

## Design decisions

- **PostGIS over separate lat/lng columns.** Local matching is the core feature, and `ST_DWithin` with a GiST index is both correct and fast.
- **UUID primary keys.** IDs appear in URLs and can't be enumerated. `match_events` uses a `bigint` identity instead, because it is internal and append-heavy.
- **Enums for statuses.** The value sets are small and stable. Adding a value later is `ALTER TYPE ... ADD VALUE`.
- **Item location is denormalized.** Copying the pickup point onto `items` keeps the geo query to a single indexed column. When a member moves a location, the app updates that member's open items.
- **Member privacy.** A member's exact point is never returned by the API. Clients receive only the distance, or a coarsened point such as `ST_SnapToGrid(location::geometry, 0.01)`, which is about 1 km. The exact address goes only to the matched association, through `messages`.
- **Verified associations only.** Every public query filters on `status = 'verified'`, so a pending, rejected or suspended association is invisible to members and its needs take no offers, without deleting anything.
- **Soft delete** applies to `users` and `associations`, so donation history keeps its references.

## Out of scope for v1

- Ratings and reviews
- Notification storage, which belongs in a queue or provider
- Bundling several items into one match (`items.quantity` covers the common case)
- Row-level security policies, which will be added once the auth model is chosen

## Running locally

Migrations are applied with [dbmate](https://github.com/amacneil/dbmate), run through Docker Compose, so nothing needs installing besides Docker:

```sh
make db-reset   # fresh Postgres + PostGIS, migrate, load db/seed.sql
make migrate    # apply pending migrations
make rollback   # undo the latest one
```

### Changing the schema

**Until launch**, the app has no data worth keeping, so the schema lives in a single file. Change [`001_init.sql`](../db/migrations/001_init.sql) directly (both its `-- migrate:up` and `-- migrate:down` sections), then rebuild your database with `make db-reset`. `make migrate` won't pick up the change: dbmate has already recorded `001` as applied.

**Once the app is live**, never edit a migration that has run in production. Add a new file instead:

1. Create `db/migrations/NNN_name.sql`, numbering on from the highest file (the first is `002_…`).
2. Write a `-- migrate:up` section with the change, and a `-- migrate:down` section that undoes it exactly.
3. Run `make migrate`, then `make rollback` and `make migrate` again, to check that both directions work.
4. If the change renames or drops something the running app still uses, split it across releases: add the new thing, deploy the code that uses it, then remove the old thing in a later migration.

dbmate records what it has applied in the `schema_migrations` table.

The migrations written before launch (sessions, the move from refuges to associations, the shop, friends and gold members) were merged into `001_init.sql` in December 2026. A database created before then has versions `002` to `005` recorded but no matching files; dbmate thinks it is up to date and the schema is the same, but rebuild it with `make db-reset` to match a fresh one exactly.

Connection string for local apps: `postgres://postgres:pw@localhost:5432/postgres?sslmode=disable`. Set `DB_PORT` to use a port other than 5432.
