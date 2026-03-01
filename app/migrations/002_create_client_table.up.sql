-- 002: client table
CREATE TABLE IF NOT EXISTS client (
    url_prefix  VARCHAR PRIMARY KEY,
    active      VARCHAR(1) NOT NULL DEFAULT 'S',
    platform    VARCHAR(1) NOT NULL DEFAULT 'N',
    cut_date    TIMESTAMPTZ
);
