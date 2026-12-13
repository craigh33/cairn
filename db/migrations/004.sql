CREATE TABLE IF NOT EXISTS cairn_note_baselines (
    checkout TEXT NOT NULL,
    id TEXT NOT NULL,
    digest TEXT NOT NULL,
    PRIMARY KEY (checkout, id)
);
