package mysql

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/v420v/pixelrow/internal/driver"
)

var _ driver.Locks = (*watcher)(nil)

// The statements come from PROCESSLIST, as the views of sys cut the ones they give short.
const (
	// waitColumns follows how long the wait has lasted in seconds, the table, and the two words of the kind of the lock: the rows of PROCESSLIST of the session that waits and of the one that blocks it.
	waitColumns = `
		wp.ID, wp.USER, wp.DB, wp.COMMAND, wp.TIME, wp.STATE, wp.INFO,
		bp.ID, bp.USER, bp.DB, bp.COMMAND, bp.TIME, bp.STATE, bp.INFO`
	waitSessions = `
		JOIN information_schema.PROCESSLIST wp ON wp.ID = w.waiting_pid
		JOIN information_schema.PROCESSLIST bp ON bp.ID = w.blocking_pid`
	// rowWaits lists the waits for a lock of InnoDB, on a row or on a table.
	// MariaDB has the name of the table in locked_table alone, quoted.
	// The two words of the kind are joined here and not by the server: MariaDB cuts short what CONCAT makes of its columns, which are of an ENUM.
	rowWaits = "SELECT w.wait_age_secs, REPLACE(w.locked_table, '`', ''), w.locked_type, w.waiting_lock_mode," + waitColumns + `
		FROM sys.innodb_lock_waits w` + waitSessions + `
		ORDER BY wp.ID, bp.ID`
	// metadataWaits lists the waits for a metadata lock, as an ALTER TABLE behind an open transaction.
	// The view gives the session that waits as one that blocks itself, for the lock it holds while it waits for a stronger one.
	metadataWaits = "SELECT w.waiting_query_secs, CONCAT(w.object_schema, '.', w.object_name), 'metadata', w.waiting_lock_type," + waitColumns + `
		FROM sys.schema_table_lock_waits w` + waitSessions + `
		WHERE w.waiting_pid <> w.blocking_pid
		ORDER BY wp.ID, bp.ID`
)

// MariaDB lists no wait for a metadata lock: its view of them reads performance_schema, which it leaves off.
func (w *watcher) LockWaits(ctx context.Context) ([]driver.LockWait, error) {
	waits, err := w.waits(ctx, rowWaits)
	if err != nil {
		return nil, err
	}
	if !w.maria {
		metadata, err := w.waits(ctx, metadataWaits)
		if err != nil {
			return nil, err
		}
		waits = append(waits, metadata...)
	}
	return pairs(waits), nil
}

func (w *watcher) waits(ctx context.Context, query string) ([]driver.LockWait, error) {
	rows, err := w.sc.QueryContext(ctx, query)
	if err != nil {
		return nil, wrapErr(ctx, err)
	}
	defer rows.Close()
	var waits []driver.LockWait
	for rows.Next() {
		var r waitRow
		wp, bp := &r.waiting, &r.blocking
		if err := rows.Scan(&r.seconds, &r.table, &r.kind, &r.mode,
			&wp.id, &wp.user, &wp.db, &wp.command, &wp.seconds, &wp.state, &wp.info,
			&bp.id, &bp.user, &bp.db, &bp.command, &bp.seconds, &bp.state, &bp.info); err != nil {
			return nil, err
		}
		wait := r.wait()
		wait.Waiting.Own = opened.Has(w.server, wait.Waiting.ID)
		wait.Blocking.Own = opened.Has(w.server, wait.Blocking.ID)
		waits = append(waits, wait)
	}
	return waits, wrapErr(ctx, rows.Err())
}

// waitRow is a row of rowWaits or of metadataWaits.
type waitRow struct {
	seconds           sql.NullInt64
	table, kind, mode sql.NullString
	waiting, blocking process
}

func (r waitRow) wait() driver.LockWait {
	return driver.LockWait{
		Waiting:  r.waiting.session(),
		Blocking: r.blocking.session(),
		Timed:    r.seconds.Valid,
		Waited:   time.Duration(max(r.seconds.Int64, 0)) * time.Second,
		Table:    r.table.String,
		Kind:     strings.TrimSpace(r.kind.String + " " + r.mode.String),
	}
}

// pairs keeps the first wait of each pair of sessions.
// A server lists a pair once for each lock of the blocking session that is in the way.
func pairs(waits []driver.LockWait) []driver.LockWait {
	type pair struct{ waiting, blocking string }
	seen := map[pair]bool{}
	var out []driver.LockWait
	for _, w := range waits {
		p := pair{w.Waiting.ID, w.Blocking.ID}
		if !seen[p] {
			seen[p] = true
			out = append(out, w)
		}
	}
	return out
}
