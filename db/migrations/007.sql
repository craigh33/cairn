CREATE TABLE IF NOT EXISTS cairn_memory_history (
    channel TEXT NOT NULL,
    checkout TEXT NOT NULL,
    id TEXT NOT NULL,
    version BIGINT NOT NULL,
    deleted BIGINT NOT NULL DEFAULT 0,
    accepted TEXT NOT NULL,
    payload TEXT NOT NULL,
    PRIMARY KEY (channel, checkout, id)
);
