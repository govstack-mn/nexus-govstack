-- +goose Up

-- What the block signs with. The private half is sealed.
CREATE TABLE keys (
    id text PRIMARY KEY, -- the thumbprint, in the kid of what it signed
    public jsonb NOT NULL,
    private bytea NOT NULL,
    created_at timestamptz DEFAULT now() NOT NULL,
    retired_at timestamptz -- it signs nothing new, and what it signed can still be checked
);

-- A kind of credential, and the organization that stands behind it.
CREATE TABLE types (
    key text PRIMARY KEY,
    client text NOT NULL, -- the system that may issue it, '' for nobody but the administrators
    name text NOT NULL,
    name_en text DEFAULT '' NOT NULL,
    organization text NOT NULL,
    organization_en text DEFAULT '' NOT NULL,
    claims jsonb NOT NULL,
    valid_days int NOT NULL,
    sign_in boolean DEFAULT false NOT NULL, -- people get it themselves, from what the sign-in says of them
    open boolean DEFAULT true NOT NULL,
    created_at timestamptz DEFAULT now() NOT NULL
);

-- One credential for one person: waiting to be fetched, and then what is known of it.
CREATE TABLE offers (
    id uuid DEFAULT uuidv7() PRIMARY KEY,
    type text NOT NULL REFERENCES types (key),
    client text NOT NULL,
    subject bytea,          -- a fingerprint of who signed in, so that they can take it back
    code bytea NOT NULL,
    pin bytea,              -- a fingerprint of what the person has to type
    tries int DEFAULT 0 NOT NULL,
    claims bytea,           -- sealed, and gone once the credential is fetched or the offer is over
    token bytea,
    token_until timestamptz,
    created_at timestamptz DEFAULT now() NOT NULL,
    expires_at timestamptz NOT NULL,
    fetched_at timestamptz,
    revoked_at timestamptz
);
CREATE UNIQUE INDEX offers_code ON offers (code);
CREATE UNIQUE INDEX offers_token ON offers (token) WHERE token IS NOT NULL;
CREATE INDEX offers_subject ON offers (subject) WHERE subject IS NOT NULL;

CREATE TABLE nonces (
    nonce bytea PRIMARY KEY,
    expires_at timestamptz NOT NULL
);

-- Each copy of a credential has a place of its own in a list of what is revoked.
CREATE TABLE copies (
    list int NOT NULL,
    place int NOT NULL,
    offer_id uuid NOT NULL REFERENCES offers (id) ON DELETE CASCADE,
    expires_at timestamptz NOT NULL,
    revoked boolean DEFAULT false NOT NULL,
    PRIMARY KEY (list, place)
);
CREATE INDEX copies_offer ON copies (offer_id);

-- Who may ask people for something, and for what at the most.
CREATE TABLE verifiers (
    key text PRIMARY KEY,
    client text NOT NULL,
    name text NOT NULL,
    name_en text DEFAULT '' NOT NULL,
    allowed jsonb NOT NULL, -- {type: [claim]}
    demo boolean DEFAULT false NOT NULL, -- anybody may try it on the block's page
    open boolean DEFAULT true NOT NULL,
    created_at timestamptz DEFAULT now() NOT NULL
);

CREATE TABLE requests (
    id uuid DEFAULT uuidv7() PRIMARY KEY,
    verifier text NOT NULL REFERENCES verifiers (key),
    purpose text NOT NULL,
    purpose_en text DEFAULT '' NOT NULL,
    query jsonb NOT NULL,
    nonce text NOT NULL,
    state bytea NOT NULL,
    secret bytea,      -- of the page that tries it
    return_to text DEFAULT '' NOT NULL,
    status text DEFAULT 'waiting' NOT NULL CHECK (status IN ('waiting', 'shown', 'refused', 'failed')),
    why text DEFAULT '' NOT NULL,
    result bytea,      -- sealed, for an hour
    created_at timestamptz DEFAULT now() NOT NULL,
    expires_at timestamptz NOT NULL,
    answered_at timestamptz
);
CREATE INDEX requests_age ON requests (created_at);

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
DROP TABLE sessions, logins, requests, verifiers, copies, nonces, offers, types, keys;
