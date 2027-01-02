-- Projects: the folders a member keeps their conversations with the assistant
-- in (backend/internal/domain/chat). Works with the previous release, which
-- knows nothing of them.

-- +goose Up
CREATE TABLE workspace.projects (
    id uuid DEFAULT gen_random_uuid() PRIMARY KEY,
    workspace_id uuid NOT NULL,
    user_id uuid NOT NULL,
    name varchar(80) NOT NULL,
    created_at timestamptz DEFAULT now() NOT NULL,
    CONSTRAINT projects_owner_key UNIQUE (id, workspace_id, user_id),
    CONSTRAINT projects_member_fk FOREIGN KEY (workspace_id, user_id)
        REFERENCES workspace.members (workspace_id, user_id) ON DELETE CASCADE
);
COMMENT ON TABLE workspace.projects IS 'The folders a member keeps their conversations in, in one workspace. Nobody else sees them.';
CREATE INDEX idx_projects_owner ON workspace.projects (workspace_id, user_id, name);

ALTER TABLE workspace.projects ENABLE ROW LEVEL SECURITY;
ALTER TABLE workspace.projects FORCE ROW LEVEL SECURITY;
CREATE POLICY owner_isolation ON workspace.projects TO gerege_nexus_workspace
    USING (workspace_id = NULLIF(current_setting('app.current_workspace', true), '')::uuid
       AND user_id = NULLIF(current_setting('app.current_user', true), '')::uuid)
    WITH CHECK (workspace_id = NULLIF(current_setting('app.current_workspace', true), '')::uuid
       AND user_id = NULLIF(current_setting('app.current_user', true), '')::uuid);
CREATE POLICY platform_path ON workspace.projects TO gerege_nexus_api USING (true) WITH CHECK (true);
GRANT SELECT, INSERT, UPDATE, DELETE ON workspace.projects TO gerege_nexus_api;
GRANT SELECT, INSERT, DELETE, UPDATE (name) ON workspace.projects TO gerege_nexus_workspace;

-- A conversation is in one project of its own author, or in none. It outlives the project.
ALTER TABLE workspace.conversations ADD COLUMN project_id uuid;
ALTER TABLE workspace.conversations ADD CONSTRAINT conversations_project_fk
    FOREIGN KEY (project_id, workspace_id, user_id)
    REFERENCES workspace.projects (id, workspace_id, user_id) ON DELETE SET NULL (project_id);
CREATE INDEX idx_conversations_project ON workspace.conversations (project_id, workspace_id, user_id) WHERE project_id IS NOT NULL;
GRANT UPDATE (project_id) ON workspace.conversations TO gerege_nexus_workspace;

-- +goose Down
ALTER TABLE workspace.conversations DROP COLUMN project_id;
DROP TABLE workspace.projects;
