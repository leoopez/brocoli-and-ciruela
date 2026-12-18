# Database architecture

Brocoli & Ciruela links two sides. **Owners** give away pet accessories they no longer use, and **refuges** post what they need. The database records both sides, the location of each, and every agreed donation from proposal to handoff.

- **Engine:** PostgreSQL 14+ with PostGIS 3+ (plus `pgcrypto` and `citext`)
- **Schema:** [`db/migrations/001_init.sql`](../db/migrations/001_init.sql)
- **Sample data:** [`db/seed.sql`](../db/seed.sql)

## Entity-relationship diagram

```mermaid
erDiagram
  users ||--o{ owner_locations : "has"
  users ||--o{ sessions : "logs in with"
  users ||--o{ items : "lists"
  users ||--o{ refuge_members : "belongs to"
  refuges ||--o{ refuge_members : "staffed by"
  refuges ||--o{ needs : "posts"
  categories ||--o{ items : "classifies"
  categories ||--o{ needs : "classifies"
  categories ||--o{ categories : "parent of"
  owner_locations ||--o{ items : "pickup point"
  items ||--o{ item_photos : "has"
  items ||--o{ matches : "offered in"
  refuges ||--o{ matches : "receives"
  needs |o--o{ matches : "fulfilled by"
  matches ||--o{ messages : "thread"
  matches ||--o{ match_events : "history"

  users {
    uuid id PK
    citext email UK
    text display_name
    user_role role
  }
  refuges {
    uuid id PK
    text name
    geography location
    timestamptz verified_at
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
    uuid refuge_id FK
    uuid category_id FK
    int quantity_requested
    int quantity_fulfilled
    need_status status
  }
  matches {
    uuid id PK
    uuid item_id FK
    uuid refuge_id FK
    uuid need_id FK
    match_status status
  }
```

## Tables

| Table | Purpose |
|---|---|
| `users` | Every person with an account. `role` is `owner`, `refuge_staff`, or `admin`. Accounts are soft-deleted with `deleted_at`. |
| `refuges` | Shelters and refuges, each with a geographic point. An admin sets `verified_at` once the refuge is checked, so donors know it is real. |
| `refuge_members` | Many-to-many link between staff users and refuges. One person can help several refuges, and each refuge can have several staff. |
| `owner_locations` | Places an owner can hand items off from, such as home or work. Each owner has at most one default. |
| `categories` | Item types (collars, beds, carriers, and so on). A self-reference allows subcategories later. |
| `items` | An owner's listing. Holds species, size, condition, quantity, and a `location` copied from the pickup point so geo search reads one indexed column. |
| `item_photos` | Ordered object-storage keys for each item. Image bytes are never stored in Postgres. |
| `needs` | A refuge's request. `quantity_fulfilled` counts toward `quantity_requested`, and a check constraint stops it from going over. |
| `matches` | An agreed or proposed donation of one item to one refuge, optionally tied to a need. |
| `messages` | Chat between owner and refuge within a match, so neither side has to share contact details. |
| `match_events` | Append-only log of match status changes. Used for donation history, impact numbers, and disputes. |
| `sessions` | Login sessions. Stores only a SHA-256 hash of each token, so a database leak exposes no usable tokens. Deleting the row logs that session out. |

## Finding matches nearby

Every location is a `geography(Point, 4326)` column with a GiST index. A "nearby" search is `ST_DWithin(a.location, b.location, meters)`, which uses the index and measures real distance on the Earth's surface.

**Available items within 15 km that fit a refuge's open needs:**

```sql
SELECT i.id, i.title, n.title AS need,
       round(ST_Distance(i.location, r.location)) AS distance_m
FROM refuges r
JOIN needs n  ON n.refuge_id = r.id
             AND n.status IN ('open', 'partially_fulfilled')
JOIN items i  ON i.category_id = n.category_id
             AND i.status = 'available'
             AND (n.species = 'any' OR i.species IN (n.species, 'any'))
             AND (n.size IS NULL OR i.size = n.size)
             AND ST_DWithin(i.location, r.location, 15000)
WHERE r.id = $1
ORDER BY n.urgency DESC, distance_m;
```

**Refuges near an owner that need a given category:**

```sql
SELECT r.id, r.name, n.title, n.quantity_requested - n.quantity_fulfilled AS still_needed,
       round(ST_Distance(r.location, $1::geography)) AS distance_m
FROM needs n
JOIN refuges r    ON r.id = n.refuge_id AND r.deleted_at IS NULL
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
- **Item location is denormalized.** Copying the pickup point onto `items` keeps the geo query to a single indexed column. When an owner moves a location, the app updates that owner's open items.
- **Owner privacy.** An owner's exact point is never returned by the API. Clients receive only the distance, or a coarsened point such as `ST_SnapToGrid(location::geometry, 0.01)`, which is about 1 km. The exact address goes only to the matched refuge, through `messages`.
- **Soft delete** applies to `users` and `refuges`, so donation history keeps its references.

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

New migrations go in `db/migrations/` as `NNN_name.sql`, with a `-- migrate:up` and a `-- migrate:down` section. dbmate records what it has applied in the `schema_migrations` table.

Connection string for local apps: `postgres://postgres:pw@localhost:5432/postgres?sslmode=disable`. Set `DB_PORT` to use a port other than 5432.
