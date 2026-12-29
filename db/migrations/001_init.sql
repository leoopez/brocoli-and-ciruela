-- Brocoli & Ciruela: schema
-- Target: PostgreSQL 14+ with PostGIS 3+
-- See docs/database.md for the design rationale.
-- Applied by dbmate, which runs each section in its own transaction.
--
-- Members give away pet accessories. Associations (shelters and rescues) sign
-- up separately, are public only once platform staff verify them, post what
-- they need and run a shop at symbolic prices. Members can be friends with
-- each other, and back an association as its gold members.

-- migrate:up

-- ---------------------------------------------------------------------------
-- Extensions
-- ---------------------------------------------------------------------------
CREATE EXTENSION IF NOT EXISTS postgis;
CREATE EXTENSION IF NOT EXISTS pgcrypto;  -- gen_random_uuid()
CREATE EXTENSION IF NOT EXISTS citext;    -- case-insensitive email

-- ---------------------------------------------------------------------------
-- Enums
-- ---------------------------------------------------------------------------
-- member: everyone who donates; association: an association's login;
-- staff: platform staff, made by hand (make staff EMAIL=...).
CREATE TYPE user_role           AS ENUM ('member', 'association', 'staff');
CREATE TYPE member_role         AS ENUM ('admin', 'staff');
CREATE TYPE association_status  AS ENUM ('pending', 'verified', 'rejected', 'suspended');
CREATE TYPE item_condition      AS ENUM ('new', 'like_new', 'good', 'fair');
CREATE TYPE pet_species         AS ENUM ('dog', 'cat', 'bird', 'small_mammal', 'reptile', 'fish', 'other', 'any');
CREATE TYPE item_size           AS ENUM ('xs', 's', 'm', 'l', 'xl', 'one_size');
CREATE TYPE listing_status      AS ENUM ('available', 'reserved', 'donated', 'withdrawn');
CREATE TYPE shop_listing_status AS ENUM ('active', 'withdrawn');
CREATE TYPE need_status         AS ENUM ('open', 'partially_fulfilled', 'fulfilled', 'closed');
CREATE TYPE need_urgency        AS ENUM ('low', 'normal', 'high');
CREATE TYPE match_status        AS ENUM ('proposed', 'accepted', 'declined', 'scheduled', 'completed', 'cancelled');
CREATE TYPE handoff_method      AS ENUM ('dropoff', 'pickup');
CREATE TYPE friendship_status   AS ENUM ('pending', 'accepted');
CREATE TYPE gold_membership_status AS ENUM ('pending', 'active', 'declined');

-- ---------------------------------------------------------------------------
-- People and organisations
-- ---------------------------------------------------------------------------
CREATE TABLE users (
  id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  email             citext NOT NULL UNIQUE,
  password_hash     text,
  display_name      text NOT NULL,
  phone             text,
  role              user_role NOT NULL DEFAULT 'member',
  email_verified_at timestamptz,
  -- A member who opts in shows up, by name and rough distance, in other
  -- members' "people nearby" search. Off until they turn it on.
  discoverable      boolean NOT NULL DEFAULT false,
  deleted_at        timestamptz,
  created_at        timestamptz NOT NULL DEFAULT now(),
  updated_at        timestamptz NOT NULL DEFAULT now()
);

-- Login sessions. The client holds a random token; only its SHA-256 hash is
-- stored, so a database leak does not leak usable tokens.
CREATE TABLE sessions (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id    uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  token_hash bytea NOT NULL UNIQUE,
  user_agent text,
  created_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz NOT NULL
);

CREATE TABLE associations (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  name          text NOT NULL,
  legal_name    text,
  tax_id        text,  -- e.g. the RFC in Mexico
  description   text,
  website       text,
  contact_email citext,
  contact_phone text,
  address_line  text,
  city          text,
  region        text,
  postal_code   text,
  country       char(2) NOT NULL,
  location      geography(Point, 4326) NOT NULL,
  -- Public only once staff verify it.
  status        association_status NOT NULL DEFAULT 'pending',
  review_note   text,  -- why staff rejected or suspended it, shown to the association
  reviewed_by   uuid REFERENCES users(id) ON DELETE SET NULL,
  reviewed_at   timestamptz,
  deleted_at    timestamptz,
  created_at    timestamptz NOT NULL DEFAULT now(),
  updated_at    timestamptz NOT NULL DEFAULT now()
);

-- Links an association account to the association it manages.
CREATE TABLE association_members (
  association_id uuid NOT NULL REFERENCES associations(id) ON DELETE CASCADE,
  user_id        uuid NOT NULL REFERENCES users(id)        ON DELETE CASCADE,
  member_role    member_role NOT NULL DEFAULT 'staff',
  created_at     timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (association_id, user_id)
);

-- Places a member hands items off from.
CREATE TABLE owner_locations (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id     uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  label       text NOT NULL DEFAULT 'Home',
  location    geography(Point, 4326) NOT NULL,
  city        text,
  postal_code text,
  is_default  boolean NOT NULL DEFAULT false,
  created_at  timestamptz NOT NULL DEFAULT now(),
  updated_at  timestamptz NOT NULL DEFAULT now()
);

-- ---------------------------------------------------------------------------
-- Catalogue
-- ---------------------------------------------------------------------------
CREATE TABLE categories (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  slug       text NOT NULL UNIQUE,
  name       text NOT NULL,
  parent_id  uuid REFERENCES categories(id) ON DELETE RESTRICT,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

-- ---------------------------------------------------------------------------
-- Supply: items members give away
-- ---------------------------------------------------------------------------
CREATE TABLE items (
  id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  owner_id           uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  pickup_location_id uuid REFERENCES owner_locations(id) ON DELETE SET NULL,
  category_id        uuid NOT NULL REFERENCES categories(id),
  title              text NOT NULL,
  description        text,
  species            pet_species NOT NULL DEFAULT 'any',
  size               item_size,
  condition          item_condition NOT NULL,
  quantity           integer NOT NULL DEFAULT 1 CHECK (quantity > 0),
  status             listing_status NOT NULL DEFAULT 'available',
  -- Copied from the pickup location so geo search hits a single indexed column.
  location           geography(Point, 4326) NOT NULL,
  available_until    timestamptz,
  donated_at         timestamptz,
  created_at         timestamptz NOT NULL DEFAULT now(),
  updated_at         timestamptz NOT NULL DEFAULT now(),
  CHECK ((status = 'donated') = (donated_at IS NOT NULL))
);

CREATE TABLE item_photos (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  item_id     uuid NOT NULL REFERENCES items(id) ON DELETE CASCADE,
  storage_key text NOT NULL,
  position    smallint NOT NULL DEFAULT 0,
  created_at  timestamptz NOT NULL DEFAULT now(),
  UNIQUE (item_id, position)
);

-- ---------------------------------------------------------------------------
-- Demand: what associations need
-- ---------------------------------------------------------------------------
CREATE TABLE needs (
  id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  association_id     uuid NOT NULL REFERENCES associations(id) ON DELETE CASCADE,
  created_by         uuid REFERENCES users(id) ON DELETE SET NULL,
  category_id        uuid NOT NULL REFERENCES categories(id),
  title              text NOT NULL,
  description        text,
  species            pet_species NOT NULL DEFAULT 'any',
  size               item_size,  -- NULL = any size
  quantity_requested integer NOT NULL CHECK (quantity_requested > 0),
  quantity_fulfilled integer NOT NULL DEFAULT 0
                     CHECK (quantity_fulfilled >= 0 AND quantity_fulfilled <= quantity_requested),
  urgency            need_urgency NOT NULL DEFAULT 'normal',
  status             need_status NOT NULL DEFAULT 'open',
  expires_at         timestamptz,
  created_at         timestamptz NOT NULL DEFAULT now(),
  updated_at         timestamptz NOT NULL DEFAULT now()
);

-- ---------------------------------------------------------------------------
-- Matching: an agreed donation of an item to an association
-- ---------------------------------------------------------------------------
CREATE TABLE matches (
  id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  item_id        uuid NOT NULL REFERENCES items(id) ON DELETE CASCADE,
  association_id uuid NOT NULL REFERENCES associations(id) ON DELETE CASCADE,
  need_id        uuid REFERENCES needs(id) ON DELETE SET NULL,  -- NULL = unrequested item
  initiated_by   uuid REFERENCES users(id) ON DELETE SET NULL,
  quantity       integer NOT NULL DEFAULT 1 CHECK (quantity > 0),
  status         match_status NOT NULL DEFAULT 'proposed',
  handoff_method handoff_method,
  scheduled_for  timestamptz,
  completed_at   timestamptz,
  cancel_reason  text,
  created_at     timestamptz NOT NULL DEFAULT now(),
  updated_at     timestamptz NOT NULL DEFAULT now(),
  CHECK ((status = 'completed') = (completed_at IS NOT NULL))
);

CREATE TABLE messages (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  match_id   uuid NOT NULL REFERENCES matches(id) ON DELETE CASCADE,
  sender_id  uuid REFERENCES users(id) ON DELETE SET NULL,
  body       text NOT NULL CHECK (length(body) > 0),
  read_at    timestamptz,
  created_at timestamptz NOT NULL DEFAULT now()
);

-- Append-only audit of match status transitions.
CREATE TABLE match_events (
  id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  match_id    uuid NOT NULL REFERENCES matches(id) ON DELETE CASCADE,
  from_status match_status,
  to_status   match_status NOT NULL,
  actor_id    uuid REFERENCES users(id) ON DELETE SET NULL,
  note        text,
  created_at  timestamptz NOT NULL DEFAULT now()
);

-- ---------------------------------------------------------------------------
-- Shop: items an association offers to members at a very low price, which
-- works like a donation to it. Paying in the app is not built yet
-- (docs/payments.md).
-- ---------------------------------------------------------------------------
CREATE TABLE listings (
  id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  association_id uuid NOT NULL REFERENCES associations(id) ON DELETE CASCADE,
  created_by     uuid REFERENCES users(id) ON DELETE SET NULL,
  category_id    uuid NOT NULL REFERENCES categories(id),
  title          text NOT NULL,
  description    text,
  species        pet_species NOT NULL DEFAULT 'any',
  size           item_size,
  condition      item_condition NOT NULL,
  -- In stock. At 0 the listing is sold out and hidden from members.
  quantity       integer NOT NULL CHECK (quantity >= 0),
  -- A symbolic price in the currency's smallest unit (centavos). 0 is free.
  price_cents    integer NOT NULL CHECK (price_cents >= 0 AND price_cents <= 100000),
  currency       char(3) NOT NULL DEFAULT 'MXN',
  status         shop_listing_status NOT NULL DEFAULT 'active',
  created_at     timestamptz NOT NULL DEFAULT now(),
  updated_at     timestamptz NOT NULL DEFAULT now()
);

-- ---------------------------------------------------------------------------
-- Social: friends, and gold members who back an association
-- ---------------------------------------------------------------------------
-- One row per pair of members. requester_id asked; the other accepts by
-- setting the status, or declines by deleting the row.
CREATE TABLE friendships (
  requester_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  addressee_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  status       friendship_status NOT NULL DEFAULT 'pending',
  created_at   timestamptz NOT NULL DEFAULT now(),
  accepted_at  timestamptz,
  PRIMARY KEY (requester_id, addressee_id),
  CHECK (requester_id <> addressee_id),
  CHECK ((status = 'accepted') = (accepted_at IS NOT NULL))
);

-- A gold member follows and backs an association; it is not one of the
-- accounts that run it (association_members). A member applies; the
-- association approves (active) or declines. Leaving or withdrawing an
-- application deletes the row.
CREATE TABLE gold_memberships (
  id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id        uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  association_id uuid NOT NULL REFERENCES associations(id) ON DELETE CASCADE,
  status         gold_membership_status NOT NULL DEFAULT 'pending',
  message        text,  -- from the member to the association, with the application
  applied_at     timestamptz NOT NULL DEFAULT now(),
  decided_at     timestamptz,
  decided_by     uuid REFERENCES users(id) ON DELETE SET NULL,
  created_at     timestamptz NOT NULL DEFAULT now(),
  updated_at     timestamptz NOT NULL DEFAULT now(),
  UNIQUE (user_id, association_id),
  CHECK ((status = 'pending') = (decided_at IS NULL))
);

-- ---------------------------------------------------------------------------
-- Indexes
-- ---------------------------------------------------------------------------
CREATE INDEX associations_location_gist    ON associations    USING gist (location);
CREATE INDEX items_location_gist           ON items           USING gist (location);
CREATE INDEX owner_locations_location_gist ON owner_locations USING gist (location);

-- At most one default location per member.
CREATE UNIQUE INDEX owner_locations_one_default ON owner_locations (user_id) WHERE is_default;
-- An association account manages one association.
CREATE UNIQUE INDEX association_members_one_per_user ON association_members (user_id);
-- An item can only be in one live negotiation at a time.
CREATE UNIQUE INDEX matches_one_active_per_item
  ON matches (item_id) WHERE status IN ('proposed', 'accepted', 'scheduled');
-- Whoever asked, a pair has one row: B can't ask A while A's request to B is open.
CREATE UNIQUE INDEX friendships_pair
  ON friendships (LEAST(requester_id, addressee_id), GREATEST(requester_id, addressee_id));

CREATE INDEX sessions_user_id             ON sessions (user_id);
CREATE INDEX associations_pending         ON associations (created_at) WHERE status = 'pending';
CREATE INDEX association_members_user     ON association_members (user_id);
CREATE INDEX categories_parent_id         ON categories (parent_id);
CREATE INDEX items_available_by_category  ON items (category_id) WHERE status = 'available';
CREATE INDEX items_owner_id               ON items (owner_id);
CREATE INDEX needs_open_by_category       ON needs (category_id) WHERE status IN ('open', 'partially_fulfilled');
CREATE INDEX needs_association_id         ON needs (association_id);
CREATE INDEX matches_association_id       ON matches (association_id);
CREATE INDEX matches_need_id              ON matches (need_id);
CREATE INDEX messages_match_id            ON messages (match_id, created_at);
CREATE INDEX match_events_match_id        ON match_events (match_id, created_at);
CREATE INDEX listings_association_id      ON listings (association_id, created_at);
CREATE INDEX listings_in_stock_by_category ON listings (category_id) WHERE status = 'active' AND quantity > 0;
CREATE INDEX friendships_addressee        ON friendships (addressee_id);
CREATE INDEX gold_memberships_association ON gold_memberships (association_id, status, applied_at);

-- ---------------------------------------------------------------------------
-- updated_at triggers
-- ---------------------------------------------------------------------------
CREATE OR REPLACE FUNCTION set_updated_at() RETURNS trigger AS $$
BEGIN
  NEW.updated_at := now();
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER users_set_updated_at           BEFORE UPDATE ON users           FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER associations_set_updated_at    BEFORE UPDATE ON associations    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER owner_locations_set_updated_at BEFORE UPDATE ON owner_locations FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER categories_set_updated_at      BEFORE UPDATE ON categories      FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER items_set_updated_at           BEFORE UPDATE ON items           FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER needs_set_updated_at           BEFORE UPDATE ON needs           FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER matches_set_updated_at         BEFORE UPDATE ON matches         FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER listings_set_updated_at        BEFORE UPDATE ON listings        FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER gold_memberships_set_updated_at BEFORE UPDATE ON gold_memberships FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- migrate:down
DROP TABLE IF EXISTS gold_memberships, friendships, listings, match_events, messages, matches, needs, item_photos, items,
  categories, owner_locations, association_members, associations, sessions, users;
DROP FUNCTION IF EXISTS set_updated_at();
DROP TYPE IF EXISTS gold_membership_status, friendship_status, handoff_method, match_status, need_urgency, need_status, shop_listing_status,
  listing_status, item_size, pet_species, item_condition, association_status, member_role, user_role;
-- Extensions are left installed: other schemas may depend on them.
