-- 003: credential table
CREATE TABLE IF NOT EXISTS credential (
    name             VARCHAR NOT NULL,
    client_prefix    VARCHAR NOT NULL,
    username         VARCHAR,
    password         TEXT,   -- AES-256-GCM encrypted
    type             VARCHAR NOT NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_modified    TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_modified_by VARCHAR,
    PRIMARY KEY (name, client_prefix)
);
