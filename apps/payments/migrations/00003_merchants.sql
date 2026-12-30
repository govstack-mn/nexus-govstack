-- +goose Up
-- An organisation that people pay, as the Bank of Mongolia's QR code names it.
-- A biller, which is a system, sends bills for one or more of them.
CREATE SEQUENCE merchant_serial MAXVALUE 999999999999;
CREATE TABLE merchants (
    id uuid DEFAULT gen_random_uuid() PRIMARY KEY,
    number text NOT NULL UNIQUE, -- as long as a bill's, and begins with 0: no bill does
    client_id uuid NOT NULL REFERENCES billers,
    register text NOT NULL, -- of the state registry of legal entities
    name text NOT NULL,
    latin_name text NOT NULL,
    category text NOT NULL,
    city text NOT NULL,
    account text DEFAULT '' NOT NULL, -- '' is the biller's
    contact text NOT NULL,
    state text DEFAULT 'pending' NOT NULL CHECK (state IN ('pending', 'active', 'refused', 'suspended')),
    reason text DEFAULT '' NOT NULL,
    applied_by text NOT NULL,
    applied_at timestamptz DEFAULT now() NOT NULL,
    decided_by text DEFAULT '' NOT NULL,
    decided_at timestamptz,
    CHECK ((state = 'pending') = (decided_at IS NULL))
);
-- The same place is not registered twice.
CREATE UNIQUE INDEX merchants_once ON merchants (client_id, register, latin_name, category, city) WHERE state <> 'refused';

ALTER TABLE bills ADD COLUMN merchant_id uuid REFERENCES merchants;
CREATE INDEX bills_merchant ON bills (merchant_id) WHERE merchant_id IS NOT NULL;

-- +goose Down
ALTER TABLE bills DROP COLUMN merchant_id;
DROP TABLE merchants;
DROP SEQUENCE merchant_serial;
