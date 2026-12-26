-- Every person is now an equal member who donates items, and the
-- organisations that receive them are associations. An association signs up
-- through its own process and stays pending until platform staff verify it.
-- See docs/database.md.

-- migrate:up

-- Roles: owner -> member, refuge_staff -> association, admin -> staff.
ALTER TYPE user_role RENAME VALUE 'owner' TO 'member';
ALTER TYPE user_role RENAME VALUE 'refuge_staff' TO 'association';
ALTER TYPE user_role RENAME VALUE 'admin' TO 'staff';
ALTER TABLE users ALTER COLUMN role SET DEFAULT 'member';

-- Refuges become associations.
ALTER TABLE refuges RENAME TO associations;
ALTER TABLE refuge_members RENAME TO association_members;
ALTER TABLE association_members RENAME COLUMN refuge_id TO association_id;
ALTER TABLE needs RENAME COLUMN refuge_id TO association_id;
ALTER TABLE matches RENAME COLUMN refuge_id TO association_id;

ALTER INDEX refuges_location_gist RENAME TO associations_location_gist;
ALTER INDEX refuge_members_user   RENAME TO association_members_user;
ALTER INDEX needs_refuge_id       RENAME TO needs_association_id;
ALTER INDEX matches_refuge_id     RENAME TO matches_association_id;
ALTER TRIGGER refuges_set_updated_at ON associations RENAME TO associations_set_updated_at;

-- Verification: an association is public only once staff verify it.
CREATE TYPE association_status AS ENUM ('pending', 'verified', 'rejected', 'suspended');

ALTER TABLE associations
  ADD COLUMN status      association_status NOT NULL DEFAULT 'pending',
  ADD COLUMN legal_name  text,
  ADD COLUMN tax_id      text,  -- e.g. the RFC in Mexico
  ADD COLUMN review_note text,  -- why staff rejected or suspended it, shown to the association
  ADD COLUMN reviewed_by uuid REFERENCES users(id) ON DELETE SET NULL,
  ADD COLUMN reviewed_at timestamptz;

UPDATE associations
SET status = 'verified', reviewed_at = verified_at
WHERE verified_at IS NOT NULL;

ALTER TABLE associations DROP COLUMN verified_at;

-- An association account manages one association.
CREATE UNIQUE INDEX association_members_one_per_user ON association_members (user_id);

CREATE INDEX associations_pending ON associations (created_at) WHERE status = 'pending';

-- migrate:down
DROP INDEX IF EXISTS associations_pending;
DROP INDEX IF EXISTS association_members_one_per_user;

ALTER TABLE associations ADD COLUMN verified_at timestamptz;
UPDATE associations SET verified_at = coalesce(reviewed_at, now()) WHERE status = 'verified';
ALTER TABLE associations
  DROP COLUMN status,
  DROP COLUMN legal_name,
  DROP COLUMN tax_id,
  DROP COLUMN review_note,
  DROP COLUMN reviewed_by,
  DROP COLUMN reviewed_at;
DROP TYPE association_status;

ALTER TRIGGER associations_set_updated_at ON associations RENAME TO refuges_set_updated_at;
ALTER INDEX matches_association_id     RENAME TO matches_refuge_id;
ALTER INDEX needs_association_id       RENAME TO needs_refuge_id;
ALTER INDEX association_members_user   RENAME TO refuge_members_user;
ALTER INDEX associations_location_gist RENAME TO refuges_location_gist;

ALTER TABLE matches RENAME COLUMN association_id TO refuge_id;
ALTER TABLE needs RENAME COLUMN association_id TO refuge_id;
ALTER TABLE association_members RENAME COLUMN association_id TO refuge_id;
ALTER TABLE association_members RENAME TO refuge_members;
ALTER TABLE associations RENAME TO refuges;

ALTER TYPE user_role RENAME VALUE 'staff' TO 'admin';
ALTER TYPE user_role RENAME VALUE 'association' TO 'refuge_staff';
ALTER TYPE user_role RENAME VALUE 'member' TO 'owner';
ALTER TABLE users ALTER COLUMN role SET DEFAULT 'owner';
