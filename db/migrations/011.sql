CREATE TABLE IF NOT EXISTS cairn_threads (
    project TEXT NOT NULL,
    id TEXT NOT NULL,
    checkout TEXT NOT NULL,
    revision BIGINT NOT NULL CHECK (revision > 0),
    payload TEXT NOT NULL,
    PRIMARY KEY (project, id)
);
