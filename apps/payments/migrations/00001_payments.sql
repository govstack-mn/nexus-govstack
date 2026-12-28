-- +goose Up
-- Whoever sends bills: a client of the block, by a number that its bills begin with.
CREATE TABLE billers (
    client_id uuid PRIMARY KEY REFERENCES block_clients,
    code integer GENERATED ALWAYS AS IDENTITY (START WITH 1001 MAXVALUE 9999) UNIQUE
);

CREATE SEQUENCE bill_serial MAXVALUE 999999999;

-- Money is in whole tugriks: no bank here moves less.
CREATE TABLE bills (
    id uuid DEFAULT gen_random_uuid() PRIMARY KEY, -- also the address of its page, so it cannot be guessed
    number text NOT NULL UNIQUE, -- what a person types at their bank
    client_id uuid NOT NULL REFERENCES billers,
    reference text NOT NULL, -- the biller's own
    amount bigint NOT NULL CHECK (amount > 0),
    currency text DEFAULT 'MNT' NOT NULL CHECK (currency = 'MNT'),
    description text NOT NULL,
    return_url text NOT NULL,
    notify_url text NOT NULL,
    state text DEFAULT 'open' NOT NULL CHECK (state IN ('open', 'paid', 'cancelled', 'expired')),
    created_at timestamptz DEFAULT now() NOT NULL,
    expires_at timestamptz,
    closed_at timestamptz,
    notify_at timestamptz, -- when notify_url is called next
    notify_tries integer DEFAULT 0 NOT NULL,
    UNIQUE (client_id, reference),
    CHECK ((state = 'open') = (closed_at IS NULL))
);
CREATE INDEX bills_expiring ON bills (expires_at) WHERE state = 'open' AND expires_at IS NOT NULL;
CREATE INDEX bills_notify ON bills (notify_at) WHERE notify_at IS NOT NULL;

-- A way that somebody began to pay a bill, or paid it.
CREATE TABLE payments (
    id uuid DEFAULT gen_random_uuid() PRIMARY KEY,
    bill_id uuid NOT NULL REFERENCES bills,
    channel text NOT NULL, -- bank, or the provider's name
    bank_id uuid REFERENCES block_clients, -- the bank that said so
    reference text DEFAULT '' NOT NULL, -- the bank's or the provider's own
    -- making: the provider is being asked. surplus: the money came, and was not owed.
    state text NOT NULL CHECK (state IN ('making', 'waiting', 'paid', 'surplus', 'dropped')),
    shown jsonb DEFAULT '{}' NOT NULL, -- the QR code and the links to banks
    withdrawn boolean DEFAULT false NOT NULL, -- the provider was told not to take it any more
    created_at timestamptz DEFAULT now() NOT NULL,
    asked_at timestamptz,
    next_at timestamptz, -- when the provider is asked next
    received_at timestamptz,
    CHECK ((state IN ('paid', 'surplus')) = (received_at IS NOT NULL)),
    CHECK ((channel = 'bank') = (bank_id IS NOT NULL))
);
CREATE INDEX payments_bill ON payments (bill_id);
CREATE UNIQUE INDEX payments_one_way ON payments (bill_id) WHERE state IN ('making', 'waiting') AND bank_id IS NULL;
CREATE UNIQUE INDEX payments_once ON payments (bill_id) WHERE state = 'paid';
CREATE UNIQUE INDEX payments_bank ON payments (bank_id, reference) WHERE bank_id IS NOT NULL;
CREATE INDEX payments_next ON payments (next_at) WHERE next_at IS NOT NULL;
CREATE INDEX payments_received ON payments (received_at, id) WHERE received_at IS NOT NULL;

-- What somebody pressed on the page of the simulated bank. No money is behind it.
CREATE TABLE simulated (payment_id uuid PRIMARY KEY REFERENCES payments);

-- +goose Down
DROP TABLE simulated, payments, bills, billers;
DROP SEQUENCE bill_serial;
