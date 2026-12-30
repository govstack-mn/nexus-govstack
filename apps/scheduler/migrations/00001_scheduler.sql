-- +goose Up

-- An organization that hosts events. What people see on the booking page is in
-- the same row: key, name_en, address and open.
CREATE TABLE entities (
    id uuid DEFAULT uuidv7() PRIMARY KEY,
    client text NOT NULL, -- whose it is: 'client:…', or 'admin'
    key text UNIQUE,      -- of an office that takes bookings, in its address
    name text NOT NULL,
    name_en text DEFAULT '' NOT NULL,
    category text NOT NULL,
    phone text DEFAULT '' NOT NULL,
    email text DEFAULT '' NOT NULL,
    website text DEFAULT '' NOT NULL,
    address text DEFAULT '' NOT NULL,
    address_en text DEFAULT '' NOT NULL,
    open boolean DEFAULT false NOT NULL,
    created_at timestamptz DEFAULT now() NOT NULL,
    deleted_at timestamptz
);
CREATE UNIQUE INDEX entities_name ON entities (client, lower(name)) WHERE deleted_at IS NULL;

-- A resource or a subscriber: one id in every event. The contact is sealed, and
-- found by the fingerprints of its parts. Deleting empties it.
CREATE TABLE participants (
    id uuid DEFAULT uuidv7() PRIMARY KEY,
    client text NOT NULL,
    kind text NOT NULL CHECK (kind IN ('resource', 'subscriber')),
    key text, -- of an office's window
    category text NOT NULL,
    contact bytea NOT NULL,
    name_print bytea,
    phone_print bytea,
    email_print bytea,
    person_print bytea UNIQUE, -- of someone who signed in on the booking page
    polls boolean DEFAULT false NOT NULL,
    created_at timestamptz DEFAULT now() NOT NULL,
    deleted_at timestamptz
);
CREATE INDEX participants_client ON participants (client, kind, id) WHERE deleted_at IS NULL;

-- Which resource works for which entity, and when: [{"day":1,"from":540,"to":780}],
-- the day from Monday = 1 and the minutes from midnight.
CREATE TABLE affiliations (
    id uuid DEFAULT uuidv7() PRIMARY KEY,
    entity_id uuid NOT NULL REFERENCES entities,
    resource_id uuid NOT NULL REFERENCES participants,
    category text NOT NULL,
    hours jsonb NOT NULL,
    created_at timestamptz DEFAULT now() NOT NULL,
    deleted_at timestamptz
);
CREATE UNIQUE INDEX affiliations_once ON affiliations (entity_id, resource_id) WHERE deleted_at IS NULL;
CREATE INDEX affiliations_resource ON affiliations (resource_id) WHERE deleted_at IS NULL;

CREATE TABLE closures (
    entity_id uuid NOT NULL REFERENCES entities,
    day date NOT NULL,
    reason text DEFAULT '' NOT NULL,
    PRIMARY KEY (entity_id, day)
);

-- What people can book at an office.
CREATE TABLE services (
    id uuid DEFAULT uuidv7() PRIMARY KEY,
    entity_id uuid NOT NULL REFERENCES entities,
    key text NOT NULL,
    data jsonb NOT NULL, -- the service in manage.go
    position integer NOT NULL,
    enabled boolean DEFAULT true NOT NULL,
    UNIQUE (entity_id, key)
);

CREATE TABLE events (
    id uuid DEFAULT uuidv7() PRIMARY KEY,
    entity_id uuid NOT NULL REFERENCES entities,
    service_id uuid REFERENCES services, -- of a booking
    code text UNIQUE,                    -- of a booking, for the window
    name text NOT NULL,
    description text DEFAULT '' NOT NULL,
    category text NOT NULL,
    starts_at timestamptz NOT NULL,
    ends_at timestamptz NOT NULL,
    deadline timestamptz, -- whoever has not come by then did not come
    subscriber_limit integer CHECK (subscriber_limit > 0),
    terms text DEFAULT '' NOT NULL,
    venue jsonb DEFAULT '{}' NOT NULL,
    created_at timestamptz DEFAULT now() NOT NULL,
    cancelled_at timestamptz,
    CHECK (ends_at > starts_at)
);
CREATE INDEX events_entity ON events (entity_id, starts_at);

CREATE TABLE appointments (
    id uuid DEFAULT uuidv7() PRIMARY KEY,
    event_id uuid NOT NULL REFERENCES events,
    participant_id uuid NOT NULL REFERENCES participants,
    entity_id uuid NOT NULL REFERENCES entities, -- the participant's
    exclusive boolean NOT NULL,
    attendance text DEFAULT '' NOT NULL CHECK (attendance IN ('', 'attended', 'no-show')),
    attendance_at timestamptz,
    polled_at timestamptz,
    created_at timestamptz DEFAULT now() NOT NULL,
    cancelled_at timestamptz,
    cancelled_by text DEFAULT '' NOT NULL
);
CREATE UNIQUE INDEX appointments_once ON appointments (event_id, participant_id) WHERE cancelled_at IS NULL;
CREATE INDEX appointments_participant ON appointments (participant_id) WHERE cancelled_at IS NULL;

CREATE TABLE messages (
    id uuid DEFAULT uuidv7() PRIMARY KEY,
    entity_id uuid NOT NULL REFERENCES entities,
    category text NOT NULL,
    body text NOT NULL,
    created_at timestamptz DEFAULT now() NOT NULL,
    deleted_at timestamptz
);

-- One moment, one message, one event.
CREATE TABLE alert_schedules (
    id uuid DEFAULT uuidv7() PRIMARY KEY,
    event_id uuid NOT NULL REFERENCES events,
    message_id uuid NOT NULL REFERENCES messages,
    target text NOT NULL CHECK (target IN ('subscriber', 'resource', 'both')),
    at timestamptz NOT NULL,
    fired_at timestamptz,
    deleted_at timestamptz
);
CREATE INDEX alert_schedules_due ON alert_schedules (at) WHERE fired_at IS NULL AND deleted_at IS NULL;
CREATE INDEX alert_schedules_event ON alert_schedules (event_id);

-- What goes out to somebody. The content is sealed and dropped once it is sent.
CREATE TABLE alerts (
    id uuid DEFAULT uuidv7() PRIMARY KEY,
    entity_id uuid REFERENCES entities,
    event_id uuid REFERENCES events,
    appointment_id uuid REFERENCES appointments,
    participant_id uuid REFERENCES participants,
    kind text NOT NULL,
    token bytea UNIQUE NOT NULL, -- only its hash
    content bytea,
    state text DEFAULT 'waiting' NOT NULL CHECK (state IN ('waiting', 'sent', 'failed', 'cancelled')),
    channel text DEFAULT '' NOT NULL,
    attempts integer DEFAULT 0 NOT NULL,
    due_at timestamptz DEFAULT now() NOT NULL,
    next_at timestamptz DEFAULT now() NOT NULL, -- moves on with every attempt
    problem text DEFAULT '' NOT NULL,
    created_at timestamptz DEFAULT now() NOT NULL,
    done_at timestamptz,
    acknowledged_at timestamptz
);
CREATE INDEX alerts_due ON alerts (next_at) WHERE state = 'waiting';
CREATE INDEX alerts_event ON alerts (event_id);

CREATE TABLE logs (
    id uuid DEFAULT uuidv7() PRIMARY KEY,
    at timestamptz DEFAULT now() NOT NULL,
    role text NOT NULL,
    logger text NOT NULL,
    entity_id uuid REFERENCES entities, -- none: of the block itself
    category text NOT NULL,
    data text NOT NULL
);
CREATE INDEX logs_entity ON logs (entity_id, at DESC);
CREATE INDEX logs_category ON logs (category, at DESC);
-- +goose StatementBegin
CREATE FUNCTION logs_stay() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'what was logged stays as it is';
END $$;
-- +goose StatementEnd
CREATE TRIGGER logs_stay BEFORE UPDATE ON logs FOR EACH ROW EXECUTE FUNCTION logs_stay();

CREATE TABLE settings (
    one boolean DEFAULT true PRIMARY KEY CHECK (one),
    data jsonb NOT NULL,
    alarmed_at timestamptz
);

-- Of the booking page, where people sign in.
CREATE TABLE logins (
    state bytea PRIMARY KEY,
    secret bytea NOT NULL,
    expires_at timestamptz NOT NULL
);
CREATE TABLE sessions (
    id bytea PRIMARY KEY,
    claims bytea NOT NULL,
    expires_at timestamptz NOT NULL
);

-- +goose Down
DROP TABLE sessions, logins, settings, logs, alerts, alert_schedules, messages, appointments, events, services, closures, affiliations, participants, entities;
DROP FUNCTION logs_stay;
