package artwork

import (
	"context"
	"database/sql"
	"time"
)

// Querier is satisfied by *sql.DB and *sql.Tx.
type Querier interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

// EnsureRow inserts (or finds) an artwork origin and returns its id.
// kind: source (OpenList path) | remote (URL) | frame (video path).
func EnsureRow(ctx context.Context, q Querier, typ, kind, locator, crop string, sourceID int64) (int64, error) {
	key := locator
	if crop != "" {
		key += "#crop=" + crop
	}
	var id int64
	err := q.QueryRowContext(ctx, "SELECT id FROM artwork WHERE origin_kind=? AND origin_locator=?", kind, key).Scan(&id)
	if err == nil {
		return id, nil
	}
	if err != sql.ErrNoRows {
		return 0, err
	}
	var src any
	if kind != "remote" && sourceID != 0 {
		src = sourceID
	}
	res, err := q.ExecContext(ctx, "INSERT INTO artwork(type, origin_kind, source_id, origin_locator, crop, status, updated_at) VALUES(?,?,?,?,?,'pending',?)",
		typ, kind, src, key, crop, time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}
