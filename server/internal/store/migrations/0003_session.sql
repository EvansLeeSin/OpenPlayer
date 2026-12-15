-- App/browser sessions created by logging in with the OpenList account.
CREATE TABLE session (
  token_hash TEXT PRIMARY KEY,      -- sha256 of the bearer token
  device     TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  last_used  TEXT NOT NULL
);
