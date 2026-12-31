-- +goose Up
-- Whether each door is open. What doors there are is in GATE_DOORS.
CREATE TABLE doors (
    host text PRIMARY KEY,
    open boolean NOT NULL,
    note text DEFAULT '' NOT NULL,
    changed_by text DEFAULT '' NOT NULL,
    changed_at timestamptz
);

-- +goose Down
DROP TABLE doors;
