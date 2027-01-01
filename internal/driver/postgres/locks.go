package postgres

import (
	"context"
	"strconv"
	"time"

	"github.com/v420v/pixelrow/internal/driver"
)

var _ driver.Locks = (*watcher)(nil)

// lockWaits lists the locks that are waited for, each with the backends pg_blocking_pids names for it.
// waitstart came with PostgreSQL 14: read from the row as JSON, it is NULL on a server without the column, where naming it would fail.
// A statement that waits for the transaction of another to end holds the lock of the row it is at, which is where the table of such a wait comes from.
// A table is named in the database of the session alone, as the catalog of another is not to be read from here.
// The backend 0 stands for a transaction that was prepared and has no session.
const lockWaits = `
	SELECT DISTINCT ON (w.pid, p.pid)
		w.pid, w.usename, w.state, w.query,
		(extract(epoch FROM clock_timestamp() - (to_jsonb(l)->>'waitstart')::timestamptz) * 1000)::bigint,
		n.nspname || '.' || c.relname,
		l.locktype || ' ' || l.mode,
		p.pid, b.usename, CASE WHEN p.pid = 0 THEN 'prepared transaction' ELSE b.state END, b.query
	FROM pg_locks l
	JOIN pg_stat_activity w ON w.pid = l.pid
	CROSS JOIN LATERAL unnest(pg_blocking_pids(l.pid)) AS p(pid)
	LEFT JOIN pg_stat_activity b ON b.pid = p.pid
	LEFT JOIN pg_locks t ON l.relation IS NULL AND t.pid = l.pid AND t.granted AND t.locktype = 'tuple'
	LEFT JOIN pg_class c ON c.oid = coalesce(l.relation, t.relation)
		AND coalesce(l.database, t.database) = (SELECT oid FROM pg_database WHERE datname = current_database())
	LEFT JOIN pg_namespace n ON n.oid = c.relnamespace
	WHERE NOT l.granted
	ORDER BY w.pid, p.pid`

func (w *watcher) LockWaits(ctx context.Context) ([]driver.LockWait, error) {
	rows, err := w.read(ctx, lockWaits)
	if err != nil {
		return nil, err
	}
	waits := make([]driver.LockWait, len(rows))
	for i, r := range rows {
		waits[i] = waitOf(r)
		waits[i].Waiting.Own = opened.Has(w.server, waits[i].Waiting.ID)
		waits[i].Blocking.Own = opened.Has(w.server, waits[i].Blocking.ID)
	}
	return waits, nil
}

// waitOf reads a row of lockWaits, whose fifth column is how long the wait has lasted in milliseconds, and NULL where the server does not say.
func waitOf(row [][]byte) driver.LockWait {
	state := string(row[9])
	wait := driver.LockWait{
		Waiting:  driver.Session{ID: string(row[0]), User: string(row[1]), State: string(row[2]), Busy: true, Query: string(row[3])},
		Table:    string(row[5]),
		Kind:     string(row[6]),
		Blocking: driver.Session{ID: string(row[7]), User: string(row[8]), State: state, Busy: state == "active", Query: string(row[10])},
	}
	if row[4] != nil {
		wait.Timed = true
		// A clock that went back gives a wait that started after now.
		ms, _ := strconv.ParseInt(string(row[4]), 10, 64)
		wait.Waited = time.Duration(max(ms, 0)) * time.Millisecond
	}
	return wait
}
