package postgres

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/v420v/pixelrow/internal/driver"
)

// opened holds the backends of the sessions this package has open.
var opened driver.Opened

// errReadOnly is what a read-only session answers when asked to stop another.
// The server would do it: a signal to a backend writes nothing, so a transaction that only reads may send one.
var errReadOnly = errors.New("a read-only connection stops no session: take readonly off to cancel a query or terminate a session")

// watcher is a session of PostgreSQL itself, which lists the sessions of its server and stops them.
type watcher struct {
	*conn
	// server is the address of the server, and id the backend of this session there, as opened keeps them.
	server, id string
	readOnly   bool
}

var _ driver.Activity = (*watcher)(nil)

// session returns c as what Open gives, a session of the backend id of server.
// CockroachDB lists and stops its sessions with statements of its own, so a session of it is no driver.Activity.
func session(c *conn, server, id string, readOnly bool) driver.Conn {
	if c.cockroach {
		return c
	}
	opened.Add(server, id)
	return &watcher{conn: c, server: server, id: id, readOnly: readOnly}
}

func (w *watcher) Close() error {
	opened.Remove(w.server, w.id)
	return w.conn.Close()
}

// The backends that serve no client, as the one that writes the log, are no sessions and are left out.
// The server keeps what kind a backend of another user is from a user without the privilege to see it, and says who it serves: such a backend is listed.
func (w *watcher) Sessions(ctx context.Context) ([]driver.Session, error) {
	rows, err := w.read(ctx, `
		SELECT pid, usename, datname, state,
			CASE WHEN state = 'active' THEN (extract(epoch FROM clock_timestamp() - query_start) * 1000)::bigint END,
			query
		FROM pg_stat_activity
		WHERE backend_type = 'client backend' OR backend_type IS NULL AND usename IS NOT NULL
		ORDER BY pid`)
	if err != nil {
		return nil, err
	}
	sessions := make([]driver.Session, len(rows))
	for i, r := range rows {
		sessions[i] = sessionOf(r)
		sessions[i].Own = opened.Has(w.server, sessions[i].ID)
	}
	return sessions, nil
}

// sessionOf reads a row of Sessions, whose fifth column is how long the statement has run in milliseconds, and NULL for a session that runs none.
func sessionOf(row [][]byte) driver.Session {
	s := driver.Session{ID: string(row[0]), User: string(row[1]), Database: string(row[2]), State: string(row[3]), Query: string(row[5])}
	if row[4] != nil {
		s.Busy = true
		// A clock that went back gives a statement that started after now.
		ms, _ := strconv.ParseInt(string(row[4]), 10, 64)
		s.Elapsed = time.Duration(max(ms, 0)) * time.Millisecond
	}
	return s
}

func (w *watcher) CancelQuery(ctx context.Context, id string) error {
	return w.signal(ctx, "pg_cancel_backend", id)
}

func (w *watcher) TerminateSession(ctx context.Context, id string) error {
	return w.signal(ctx, "pg_terminate_backend", id)
}

// signal calls the function of the server named function, which takes a backend and reports whether it was there to signal.
func (w *watcher) signal(ctx context.Context, function, id string) error {
	if w.readOnly {
		return errReadOnly
	}
	rows, err := w.read(ctx, "SELECT "+function+"($1::int)", id)
	if err != nil {
		return err
	}
	if len(rows) != 1 || string(rows[0][0]) != "t" {
		return fmt.Errorf("session %s is no longer on the server: reload the list to see those that are", id)
	}
	return nil
}
