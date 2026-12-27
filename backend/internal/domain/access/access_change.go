package access

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/govstack-mn/nexus-govstack/backend/internal/domain/audit"
	"github.com/jackc/pgx/v5"
)

// collectStrings reads a single-text-column result into a slice.
//
// The before-state snapshots that feed the access-change audit trail used to
// discard the query error, discard each scan error, and append the zero value
// regardless — so a failed read was recorded as "this role had no permissions
// beforehand", which is precisely the claim an audit trail must never invent.
// It takes the transaction so the snapshot runs inside the same one as the
// write it describes.
func collectStrings(ctx context.Context, tx pgx.Tx, sql string, args ...any) ([]string, error) {
	rows, err := tx.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// writeAccessChange writes the row in access_change_events, inside the
// transaction that made the change.
//
// It used to run after the commit with its error discarded, so a change to who
// may do what could land with no record of it — the one thing this table is
// for. In the same transaction, a change that cannot be recorded is a change
// that does not happen.
//
// The general audit row goes in the same transaction, for the same reason, and
// it is the last statement before every caller's commit: audit.RecordTx takes
// the workspace's chain lock, and taken last it is held for the commit only.
func writeAccessChange(ctx context.Context, q pgx.Tx, workspaceID, actor, action, resource, resourceID string, before, after any) error {
	beforeJSON, err := json.Marshal(before)
	if err != nil {
		return fmt.Errorf("encode the before state: %w", err)
	}
	afterJSON, err := json.Marshal(after)
	if err != nil {
		return fmt.Errorf("encode the after state: %w", err)
	}
	if _, err := q.Exec(ctx, `INSERT INTO workspace.access_change_events(workspace_id,actor_user_id,action,resource_type,resource_id,before_state,after_state) VALUES($1,$2,$3,$4,$5,$6,$7)`, workspaceID, actor, action, resource, resourceID, beforeJSON, afterJSON); err != nil {
		return fmt.Errorf("record the access change %s: %w", action, err)
	}
	return audit.RecordTx(ctx, q, workspaceID, actor, "access."+action, resource, map[string]any{"resource_id": resourceID})
}

// inAccessChange runs one write and its change record in a transaction.
func (h *Handlers) inAccessChange(r *http.Request, write func(pgx.Tx) error) error {
	tx, err := h.db.Begin(r.Context())
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer func() { _ = tx.Rollback(r.Context()) }()
	if err := write(tx); err != nil {
		return err
	}
	return tx.Commit(r.Context())
}
