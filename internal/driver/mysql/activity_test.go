package mysql

import (
	"context"
	"database/sql"
	"reflect"
	"testing"
	"time"

	"github.com/v420v/pixelrow/internal/driver"
)

func TestSessions(t *testing.T) {
	t.Run("lists and stops the sessions of a server", func(t *testing.T) {
		tests := []struct {
			name string
			conn conn
			want bool
		}{
			{name: "MySQL lists its sessions and stops them", conn: conn{id: 1}, want: true},
			{name: "MariaDB lists its sessions and stops them", conn: conn{id: 2, maria: true}, want: true},
			{name: "TiDB does neither", conn: conn{id: 3, tidb: true}},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				_, got := session(&tt.conn, t.Name(), false).(driver.Activity)
				if got != tt.want {
					t.Errorf("got %v want %v", got, tt.want)
				}
			})
		}
	})

	t.Run("reads a session as the server tells of it", func(t *testing.T) {
		text := func(s string) sql.NullString { return sql.NullString{String: s, Valid: true} }
		seconds := func(n int64) sql.NullInt64 { return sql.NullInt64{Int64: n, Valid: true} }
		tests := []struct {
			name string
			row  process
			want driver.Session
		}{
			{
				name: "gives how long the statement of a session has run, and what the statement is at after its command",
				row:  process{id: 351, user: "root", db: text("blog"), command: "Query", seconds: seconds(90), state: text("User sleep"), info: text("SELECT SLEEP(600)")},
				want: driver.Session{ID: "351", User: "root", Database: "blog", State: "Query: User sleep", Busy: true, Elapsed: 90 * time.Second, Query: "SELECT SLEEP(600)"},
			},
			{
				name: "gives no time for a session that waits, whose time is how long it has waited",
				row:  process{id: 352, user: "app", db: text("blog"), command: "Sleep", seconds: seconds(1200), state: text("")},
				want: driver.Session{ID: "352", User: "app", Database: "blog", State: "Sleep"},
			},
			{
				name: "gives no time for the event scheduler, which runs no statement",
				row:  process{id: 5, user: "event_scheduler", command: "Daemon", seconds: seconds(86400), state: text("Waiting on empty queue")},
				want: driver.Session{ID: "5", User: "event_scheduler", State: "Daemon: Waiting on empty queue"},
			},
			{
				name: "gives no time at all to a statement whose time the server counts below zero",
				row:  process{id: 353, user: "root", command: "Query", seconds: seconds(-3), info: text("SELECT 1")},
				want: driver.Session{ID: "353", User: "root", State: "Query", Busy: true, Query: "SELECT 1"},
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := tt.row.session(); !reflect.DeepEqual(got, tt.want) {
					t.Errorf("got %+v want %+v", got, tt.want)
				}
			})
		}
	})

	// The sessions have no server behind them, so a case passes only when the server is not asked.
	t.Run("stops no session from a read-only connection", func(t *testing.T) {
		w := &watcher{conn: &conn{}, readOnly: true}
		tests := []struct {
			name string
			stop func(ctx context.Context, id string) error
		}{
			{name: "refuses to cancel a query, and says to take readonly off", stop: w.CancelQuery},
			{name: "refuses to terminate a session, and says to take readonly off", stop: w.TerminateSession},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				err := tt.stop(context.Background(), "351")
				if want := "a read-only connection stops no session: take readonly off to cancel a query or terminate a session"; err == nil || err.Error() != want {
					t.Errorf("got %v want %q", err, want)
				}
			})
		}
	})

	t.Run("sends the id of a session as a number", func(t *testing.T) {
		w := &watcher{conn: &conn{}}
		tests := []struct {
			name string
			id   string
			want string
		}{
			{
				name: "refuses an id that is more than a number, which the server would read the start of",
				id:   "351; DROP TABLE posts",
				want: `session "351; DROP TABLE posts" is not one of the list: reload the list and choose one of it`,
			},
			{
				name: "refuses an id that is no number",
				id:   "",
				want: `session "" is not one of the list: reload the list and choose one of it`,
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				for _, stop := range []func(context.Context, string) error{w.CancelQuery, w.TerminateSession} {
					if err := stop(context.Background(), tt.id); err == nil || err.Error() != tt.want {
						t.Errorf("got %v want %q", err, tt.want)
					}
				}
			})
		}
	})
}
