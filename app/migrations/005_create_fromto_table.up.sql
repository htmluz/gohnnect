-- 005: from-to lookup table
CREATE TABLE IF NOT EXISTS fromto (
    collection       VARCHAR NOT NULL,   -- always stored UPPERCASE
    from_value       VARCHAR NOT NULL,   -- base64 in HTTP layer only
    to_value         TEXT,
    client_prefix    VARCHAR NOT NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_modified    TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_modified_by VARCHAR,
    PRIMARY KEY (collection, from_value, client_prefix)
);
