-- 006: sequences table (plural — matches Go repository queries)
CREATE TABLE IF NOT EXISTS sequences (
    identifier       VARCHAR NOT NULL,
    client_prefix    VARCHAR NOT NULL,
    value            BIGINT NOT NULL DEFAULT 0,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_modified    TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_modified_by VARCHAR,
    PRIMARY KEY (identifier, client_prefix)
);
