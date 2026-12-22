CREATE TABLE IF NOT EXISTS cairn_identity (id TEXT PRIMARY KEY);

CREATE TABLE IF NOT EXISTS cairn_modules (
    library TEXT NOT NULL,
    binding TEXT NOT NULL,
    module TEXT NOT NULL,
    version BIGINT NOT NULL,
    snapshot TEXT NOT NULL,
    PRIMARY KEY (library, binding, module)
);
