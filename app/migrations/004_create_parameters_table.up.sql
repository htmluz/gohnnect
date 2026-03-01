-- 004: parameters table (plural — matches Go repository queries)
CREATE TABLE IF NOT EXISTS parameters (
    name             VARCHAR NOT NULL,
    client_prefix    VARCHAR NOT NULL,
    value            TEXT,   -- AES-256-GCM encrypted
    description      VARCHAR,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_modified    TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_modified_by VARCHAR,
    PRIMARY KEY (name, client_prefix)
);
