package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/v420v/pixelrow/internal/driver"
)

// opened holds the threads of the sessions this package has open.
var opened driver.Opened

// errReadOnly is what a read-only session answers when asked to stop another.
// The server would do it: KILL writes nothing, so a transaction that only reads may run it.
var errReadOnly = errors.New("a read-only connection stops no session: take readonly off to cancel a query or terminate a session")

// watcher is a session of MySQL or MariaDB, which lists the sessions of its server and stops them.
type watcher struct {
	*conn
	// server is the address of the server, as opened keeps the thread of this session by.
	server   string
	readOnly bool
}

var _ driver.Activity = (*watcher)(nil)

// session returns c as what Open gives, a session of server.
// TiDB lists the sessions of one of its servers alone in PROCESSLIST, and stops those of another with a statement of its own, so a session of it is no driver.Activity.
func session(c *conn, server string, readOnly bool) driver.Conn {
	if c.tidb {
		return c
	}
	opened.Add(server, strconv.FormatInt(c.id, 10))
	return &watcher{conn: c, server: server, readOnly: readOnly}
}

func (w *watcher) Close() error {
	opened.Remove(w.server, strconv.FormatInt(w.id, 10))
	return w.conn.Close()
}

func (w *watcher) Sessions(ctx context.Context) ([]driver.Session, error) {
	rows, err := w.sc.QueryContext(ctx, "SELECT ID, USER, DB, COMMAND, TIME, STATE, INFO FROM information_schema.PROCESSLIST ORDER BY ID")
	if err != nil {
		return nil, wrapErr(ctx, err)
	}
	defer rows.Close()
	var sessions []driver.Session
	for rows.Next() {
		var p process
		if err := rows.Scan(&p.id, &p.user, &p.db, &p.command, &p.seconds, &p.state, &p.info); err != nil {
			return nil, err
		}
		s := p.session()
		s.Own = opened.Has(w.server, s.ID)
		sessions = append(sessions, s)
	}
	return sessions, wrapErr(ctx, rows.Err())
}

// process is a row of PROCESSLIST.
type process struct {
	id          int64
	user        string
	db          sql.NullString
	command     string
	seconds     sql.NullInt64
	state, info sql.NullString
}

func (p process) session() driver.Session {
	s := driver.Session{ID: strconv.FormatInt(p.id, 10), User: p.user, Database: p.db.String, State: p.command, Query: p.info.String}
	// The command says that a statement runs, and the state what the statement is at.
	if p.state.String != "" {
		s.State += ": " + p.state.String
	}
	// The time of a thread without a statement is how long it has waited for one, or run at all, as the event scheduler has.
	if p.info.Valid {
		s.Busy = true
		s.Elapsed = time.Duration(max(p.seconds.Int64, 0)) * time.Second
	}
	return s
}

func (w *watcher) CancelQuery(ctx context.Context, id string) error {
	return w.stop(ctx, "KILL QUERY ?", id)
}

func (w *watcher) TerminateSession(ctx context.Context, id string) error {
	return w.stop(ctx, "KILL CONNECTION ?", id)
}

// The id goes as a number, as the server reads the number a text starts with and would stop the thread of it.
func (w *watcher) stop(ctx context.Context, statement, id string) error {
	if w.readOnly {
		return errReadOnly
	}
	thread, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		return fmt.Errorf("session %q is not one of the list: reload the list and choose one of it", id)
	}
	_, err = w.sc.ExecContext(ctx, statement, thread)
	return wrapErr(ctx, err)
}
