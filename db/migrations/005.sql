CREATE TABLE IF NOT EXISTS cairn_handoffs (
    binding TEXT PRIMARY KEY,
    revision BIGINT NOT NULL CHECK (revision > 0),
    summary TEXT NOT NULL
);
