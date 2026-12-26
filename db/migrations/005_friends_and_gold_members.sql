-- Members can be friends with other members, and support an association as
-- its gold members. A gold member follows and backs an association; it is
-- not one of the accounts that run it (association_members).
-- See docs/database.md.

-- migrate:up

-- One row per pair of members. requester_id asked; the other accepts by
-- setting the status, or declines by deleting the row.
CREATE TYPE friendship_status AS ENUM ('pending', 'accepted');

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

-- Whoever asked, a pair has one row: B can't ask A while A's request to B is open.
CREATE UNIQUE INDEX friendships_pair
  ON friendships (LEAST(requester_id, addressee_id), GREATEST(requester_id, addressee_id));
CREATE INDEX friendships_addressee ON friendships (addressee_id);

-- A member applies; the association approves (active) or declines. Leaving or
-- withdrawing an application deletes the row.
CREATE TYPE gold_membership_status AS ENUM ('pending', 'active', 'declined');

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

CREATE INDEX gold_memberships_association ON gold_memberships (association_id, status, applied_at);

CREATE TRIGGER gold_memberships_set_updated_at BEFORE UPDATE ON gold_memberships
  FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- migrate:down
DROP TABLE IF EXISTS gold_memberships;
DROP TYPE IF EXISTS gold_membership_status;
DROP TABLE IF EXISTS friendships;
DROP TYPE IF EXISTS friendship_status;
