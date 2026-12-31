-- Developers, and the work they hand to an AI assistant
-- (backend/internal/domain/develop). Works with the previous release, which
-- knows nothing of it.

-- +goose Up
ALTER TABLE registry.users ADD COLUMN is_developer boolean DEFAULT false NOT NULL;
GRANT SELECT (is_developer) ON registry.users TO gerege_nexus_workspace;

CREATE TABLE platform.develop_tasks (
    id uuid DEFAULT gen_random_uuid() PRIMARY KEY,
    number bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
    project varchar(40) NOT NULL,
    title varchar(200) NOT NULL,
    goal varchar(20000) NOT NULL,
    priority varchar(10) DEFAULT 'medium' NOT NULL CHECK (priority IN ('high', 'medium', 'low')),
    source varchar(100) DEFAULT '' NOT NULL, -- the assistant's name; empty when a person wrote it here
    created_by uuid REFERENCES registry.users(id) ON DELETE SET NULL,
    status varchar(20) DEFAULT 'open' NOT NULL
        CHECK (status IN ('open', 'checking', 'queued', 'deploying', 'landing', 'done', 'cancelled')),
    branch varchar(100) DEFAULT '' NOT NULL,
    head_sha varchar(40) DEFAULT '' NOT NULL,
    before_sha varchar(40) DEFAULT '' NOT NULL, -- what ran before this was deployed
    pr_number integer DEFAULT 0 NOT NULL,
    summary varchar(8000) DEFAULT '' NOT NULL,
    created_at timestamptz DEFAULT now() NOT NULL,
    changed_at timestamptz DEFAULT now() NOT NULL,
    finished_at timestamptz,
    told_event bigint DEFAULT 0 NOT NULL -- the last event the Telegram chat was told of
);
CREATE INDEX develop_tasks_status ON platform.develop_tasks (status, number);
CREATE INDEX develop_tasks_created_by ON platform.develop_tasks (created_by);
-- One at a time reaches a system.
CREATE UNIQUE INDEX develop_tasks_one_deploy ON platform.develop_tasks (project) WHERE status IN ('queued', 'deploying', 'landing');

CREATE TABLE platform.develop_events (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    task_id uuid NOT NULL REFERENCES platform.develop_tasks(id) ON DELETE CASCADE,
    at timestamptz DEFAULT now() NOT NULL,
    kind varchar(30) NOT NULL,
    actor uuid REFERENCES registry.users(id) ON DELETE SET NULL, -- nobody: the platform itself
    detail varchar(8000) DEFAULT '' NOT NULL
);
CREATE INDEX develop_events_task ON platform.develop_events (task_id, id);
CREATE INDEX develop_events_actor ON platform.develop_events (actor);

-- The record is added to, not rewritten: an event has no UPDATE and no DELETE.
GRANT SELECT, INSERT, UPDATE ON platform.develop_tasks TO gerege_nexus_api;
GRANT SELECT, INSERT ON platform.develop_events TO gerege_nexus_api;

-- +goose Down
DROP TABLE platform.develop_events, platform.develop_tasks;
ALTER TABLE registry.users DROP COLUMN is_developer;
