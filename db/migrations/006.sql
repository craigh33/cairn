CREATE TABLE IF NOT EXISTS cairn_preferences (
    binding TEXT PRIMARY KEY,
    revision BIGINT NOT NULL CHECK (revision > 0),
    payload TEXT NOT NULL
);
