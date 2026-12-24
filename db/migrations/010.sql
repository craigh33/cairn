CREATE TABLE IF NOT EXISTS cairn_retirements (
    id TEXT PRIMARY KEY,
    marker TEXT NOT NULL,
    pending TEXT NOT NULL,
    managed_path TEXT NOT NULL,
    managed_hash TEXT NOT NULL
);
