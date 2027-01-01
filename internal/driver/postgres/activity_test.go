package postgres

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/v420v/pixelrow/internal/driver"
)

func TestSessions(t *testing.T) {
	t.Run("lists and stops the sessions of a server", func(t *testing.T) {
		tests := []struct {
			name      string
			cockroach bool
			want      bool
		}{
			{name: "PostgreSQL lists its sessions and stops them", want: true},
			{name: "CockroachDB does neither", cockroach: true},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				_, got := session(&conn{cockroach: tt.cockroach}, t.Name(), "1", false).(driver.Activity)
				if got != tt.want {
					t.Errorf("got %v want %v", got, tt.want)
				}
			})
		}
	})

	t.Run("reads a session as the server tells of it", func(t *testing.T) {
		row := func(cells ...string) [][]byte {
			out := make([][]byte, len(cells))
			for i, c := range cells {
				// "NULL" stands for a column without a value.
				if c != "NULL" {
					out[i] = []byte(c)
				}
			}
			return out
		}
		tests := []struct {
			name string
			row  [][]byte
			want driver.Session
		}{
			{
				name: "gives how long the statement of an active session has run",
				row:  row("4211", "ann", "shop", "active", "90500", "SELECT pg_sleep(600)"),
				want: driver.Session{ID: "4211", User: "ann", Database: "shop", State: "active", Busy: true, Elapsed: 90500 * time.Millisecond, Query: "SELECT pg_sleep(600)"},
			},
			{
				name: "gives no time for a session that waits, and keeps the statement it ran last",
				row:  row("4212", "app", "shop", "idle", "NULL", "COMMIT"),
				want: driver.Session{ID: "4212", User: "app", Database: "shop", State: "idle", Query: "COMMIT"},
			},
			{
				name: "gives no state for a session the server keeps it of from a user without the privilege, and what the server says in place of its statement",
				row:  row("4213", "ann", "shop", "NULL", "NULL", "<insufficient privilege>"),
				want: driver.Session{ID: "4213", User: "ann", Database: "shop", Query: "<insufficient privilege>"},
			},
			{
				name: "gives no time at all to a statement that a clock set back started after now",
				row:  row("4214", "ann", "shop", "active", "-12", "SELECT 1"),
				want: driver.Session{ID: "4214", User: "ann", Database: "shop", State: "active", Busy: true, Query: "SELECT 1"},
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := sessionOf(tt.row); !reflect.DeepEqual(got, tt.want) {
					t.Errorf("got %+v want %+v", got, tt.want)
				}
			})
		}
	})

	// The session has no server behind it, so a case passes only when the server is not asked.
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
				if err := tt.stop(context.Background(), "4211"); !errors.Is(err, driver.ErrReadOnly) {
					t.Errorf("got %v want %v", err, driver.ErrReadOnly)
				}
			})
		}
	})
}
