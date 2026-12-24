CREATE TABLE cairn_revisions (
    stream TEXT NOT NULL,
    id TEXT NOT NULL,
    version BIGINT NOT NULL CHECK (version > 0),
    recorded TEXT NOT NULL,
    reason TEXT NOT NULL,
    payload TEXT NOT NULL,
    PRIMARY KEY (stream, id, version)
);

INSERT INTO cairn_revisions (stream, id, version, recorded, reason, payload)
SELECT '', id, revision, '', 'Upgrade', payload FROM cairn_notes;
