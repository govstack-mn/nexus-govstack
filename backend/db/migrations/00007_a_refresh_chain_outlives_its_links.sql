-- A refresh token lives as long as it says.
--
-- Rotation makes each refresh token the child of the one it replaced, and the
-- sweep deletes a replaced one: with ON DELETE CASCADE that took the live token
-- too, a day after its rotation. Works with the previous release.

-- +goose Up
ALTER TABLE workspace.oauth2_tokens
    DROP CONSTRAINT oauth2_tokens_parent_id_fkey,
    ADD CONSTRAINT oauth2_tokens_parent_id_fkey FOREIGN KEY (parent_id) REFERENCES workspace.oauth2_tokens(id) ON DELETE SET NULL;

-- +goose Down
ALTER TABLE workspace.oauth2_tokens
    DROP CONSTRAINT oauth2_tokens_parent_id_fkey,
    ADD CONSTRAINT oauth2_tokens_parent_id_fkey FOREIGN KEY (parent_id) REFERENCES workspace.oauth2_tokens(id) ON DELETE CASCADE;
