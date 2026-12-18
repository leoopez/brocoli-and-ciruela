-- Login sessions. The client holds a random token; only its SHA-256 hash is
-- stored, so a database leak does not leak usable tokens.

-- migrate:up
CREATE TABLE sessions (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id    uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  token_hash bytea NOT NULL UNIQUE,
  user_agent text,
  created_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz NOT NULL
);

CREATE INDEX sessions_user_id ON sessions (user_id);

-- migrate:down
DROP TABLE IF EXISTS sessions;
