-- +goose Up
-- A client is a system with a key, or a subsystem of another organization that
-- the Information Mediator (X-Road) vouches for: INSTANCE/CLASS/MEMBER/SUBSYSTEM.
ALTER TABLE block_clients ADD COLUMN member text DEFAULT '' NOT NULL, ALTER COLUMN key_hash DROP NOT NULL,
    ADD CONSTRAINT block_clients_one_proof CHECK ((member = '') = (key_hash IS NOT NULL));
CREATE UNIQUE INDEX block_clients_member ON block_clients (member) WHERE member <> '' AND revoked_at IS NULL;

-- +goose Down
DELETE FROM block_subscriptions WHERE client_id IN (SELECT id FROM block_clients WHERE member <> '');
DELETE FROM block_clients WHERE member <> '';
DROP INDEX block_clients_member;
ALTER TABLE block_clients DROP CONSTRAINT block_clients_one_proof, ALTER COLUMN key_hash SET NOT NULL, DROP COLUMN member;
