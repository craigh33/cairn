CREATE TABLE IF NOT EXISTS cairn_index (
    checkout TEXT NOT NULL,
    id TEXT NOT NULL,
    metadata TEXT NOT NULL,
    digest TEXT NOT NULL,
    PRIMARY KEY (checkout, id)
);
