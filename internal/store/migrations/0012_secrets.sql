-- A secret (#58). value is sealed by the vault, never the plain value. Like
-- nodes and join tokens, secrets are part of the pool's replicated state.
CREATE TABLE secrets (
	name       TEXT PRIMARY KEY,
	value      BLOB NOT NULL,
	updated_at TEXT NOT NULL
);
