-- The assistant's catalogue of services is now a few that people know
-- (backend/internal/domain/me/connector_catalog.go). A connector to one that
-- left it can no longer be seen or removed by its person, so it goes, with its
-- tokens. A person's own connectors (catalog IS NULL) stay. Works with the
-- previous release, where the person can connect again.

-- +goose Up
DELETE FROM registry.user_connectors
 WHERE catalog IN ('browser', 'computer-use', 'macos-apps', 'canva', 'figma', 'linear', 'atlassian', 'notion',
                   'deepwiki', 'cloudflare-docs', 'sentry', 'vercel', 'stripe', 'intercom');

-- +goose Down
SELECT 1;
