-- +goose Up

-- Some applications are of two people: whoever sells and whoever buys. The
-- applicant invites the other by a link, and each has turns of their own.
ALTER TABLE tasks ADD COLUMN party text DEFAULT '' NOT NULL; -- whose turn it is; empty is the office's
CREATE INDEX tasks_turns ON tasks (due_at) WHERE state = 'open' AND party <> '';

CREATE TABLE invitations (
    code bytea PRIMARY KEY, -- a hash of what is in the link
    application_id uuid NOT NULL REFERENCES applications ON DELETE CASCADE,
    party text NOT NULL,
    UNIQUE (application_id, party)
);

-- A paper that somebody is asked to sign on their phone, at the E-Signature block.
CREATE TABLE signings (
    id uuid DEFAULT gen_random_uuid() PRIMARY KEY,
    task_id uuid NOT NULL REFERENCES tasks ON DELETE CASCADE,
    state text DEFAULT 'asking' NOT NULL CHECK (state IN ('asking', 'waiting', 'signed', 'refused')),
    reference text DEFAULT '' NOT NULL, -- that block's id of it
    code text DEFAULT '' NOT NULL, -- which the phone shows too
    why text DEFAULT '' NOT NULL,
    attempts integer DEFAULT 0 NOT NULL,
    next_at timestamptz DEFAULT now(),
    created_at timestamptz DEFAULT now() NOT NULL
);
CREATE UNIQUE INDEX signings_once ON signings (task_id) WHERE state IN ('asking', 'waiting');
CREATE INDEX signings_next ON signings (next_at) WHERE next_at IS NOT NULL;

-- +goose Down
DROP TABLE signings, invitations;
ALTER TABLE tasks DROP COLUMN party;
