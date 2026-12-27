-- The direct line between two Nexus platforms (backend/internal/domain/link):
-- what waits to be sent, and what has already been handled. Works with the
-- previous release, which knows nothing of it.

-- +goose Up
CREATE TABLE platform.link_outbox (
    id uuid DEFAULT gen_random_uuid() PRIMARY KEY,
    seq bigint GENERATED ALWAYS AS IDENTITY,
    peer varchar(40) NOT NULL,
    service varchar(80) NOT NULL,
    body bytea NOT NULL, -- sealed
    sent_at timestamptz DEFAULT now() NOT NULL,
    attempts integer DEFAULT 0 NOT NULL, -- that the peer refused; being away does not count
    next_at timestamptz DEFAULT now() NOT NULL,
    last_error varchar(200) DEFAULT '' NOT NULL
);
CREATE INDEX link_outbox_order ON platform.link_outbox (peer, seq);

CREATE TABLE platform.link_inbox (
    peer varchar(40) NOT NULL,
    id uuid NOT NULL,
    at timestamptz DEFAULT now() NOT NULL,
    PRIMARY KEY (peer, id)
);
CREATE INDEX link_inbox_age ON platform.link_inbox (at);

GRANT SELECT, UPDATE, DELETE ON platform.link_outbox TO gerege_nexus_api;
GRANT SELECT, INSERT, DELETE ON platform.link_inbox TO gerege_nexus_api;

-- A workspace's transaction can add a message, and neither read nor change one.
-- +goose StatementBegin
CREATE FUNCTION registry.link_send(p_peer text, p_service text, p_body bytea) RETURNS void
    LANGUAGE sql SECURITY DEFINER
    SET search_path TO 'pg_catalog', 'pg_temp'
    AS $$ INSERT INTO platform.link_outbox (peer, service, body) VALUES (p_peer, p_service, p_body) $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION registry.link_send(text, text, bytea) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION registry.link_send(text, text, bytea) TO gerege_nexus_api, gerege_nexus_workspace;

-- +goose Down
DROP FUNCTION registry.link_send(text, text, bytea);
DROP TABLE platform.link_inbox, platform.link_outbox;
