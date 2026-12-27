-- +goose Up

-- What is due is looked for by subscription, so that one that has much waiting,
-- or whose receiver is slow, does not hold up the others.
DROP INDEX block_deliveries_due;
CREATE INDEX block_deliveries_due ON block_deliveries (subscription_id, next_at) WHERE delivered_at IS NULL AND failed_at IS NULL;

-- +goose Down
DROP INDEX block_deliveries_due;
CREATE INDEX block_deliveries_due ON block_deliveries (next_at) WHERE delivered_at IS NULL AND failed_at IS NULL;
