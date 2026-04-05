-- Run once against your Postgres (Neon SQL editor, psql, etc.)
CREATE TABLE IF NOT EXISTS collect_events (
    id          bigserial PRIMARY KEY,
    created_at  timestamptz NOT NULL DEFAULT now(),
    domain      text        NOT NULL,
    url         text        NOT NULL DEFAULT '',
    referrer    text        NOT NULL DEFAULT '',
    user_agent  text        NOT NULL DEFAULT '',
    browser     text        NOT NULL DEFAULT '',
    os          text        NOT NULL DEFAULT '',
    client_ip   text        NOT NULL DEFAULT '',
    event_type  text        NOT NULL DEFAULT 'pageview'
);

CREATE INDEX IF NOT EXISTS collect_events_domain_created_at_idx
    ON collect_events (domain, created_at DESC);
