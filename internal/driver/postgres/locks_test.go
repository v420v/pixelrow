package postgres

import (
	"reflect"
	"testing"
	"time"

	"github.com/v420v/pixelrow/internal/driver"
)

func TestLockWaits(t *testing.T) {
	t.Run("lists the lock waits of a server", func(t *testing.T) {
		tests := []struct {
			name      string
			cockroach bool
			want      bool
		}{
			{name: "PostgreSQL lists its lock waits", want: true},
			{name: "CockroachDB lists none", cockroach: true},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				_, got := session(&conn{cockroach: tt.cockroach}, t.Name(), "1", false).(driver.Locks)
				if got != tt.want {
					t.Errorf("got %v want %v", got, tt.want)
				}
			})
		}
	})

	t.Run("reads a wait as the server tells of it", func(t *testing.T) {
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
		const update = "UPDATE orders SET total = 0 WHERE id = 7"
		waiting := driver.Session{ID: "4212", User: "ann", State: "active", Busy: true, Query: update}
		tests := []struct {
			name string
			row  [][]byte
			want driver.LockWait
		}{
			{
				name: "gives both sessions, the table, the kind of the lock and how long the wait has lasted",
				row:  row("4212", "ann", "active", update, "90500", "public.orders", "transactionid ShareLock", "4211", "app", "active", "VACUUM FULL orders"),
				want: driver.LockWait{
					Waiting:  waiting,
					Blocking: driver.Session{ID: "4211", User: "app", State: "active", Busy: true, Query: "VACUUM FULL orders"},
					Timed:    true, Waited: 90500 * time.Millisecond, Table: "public.orders", Kind: "transactionid ShareLock",
				},
			},
			{
				name: "gives a blocking session that is idle in a transaction as one that runs nothing, with the statement it ran last",
				row:  row("4212", "ann", "active", update, "1000", "public.orders", "transactionid ShareLock", "4211", "app", "idle in transaction", "SELECT 1"),
				want: driver.LockWait{
					Waiting:  waiting,
					Blocking: driver.Session{ID: "4211", User: "app", State: "idle in transaction", Query: "SELECT 1"},
					Timed:    true, Waited: time.Second, Table: "public.orders", Kind: "transactionid ShareLock",
				},
			},
			{
				name: "gives no time for a wait on a server older than 14, which does not say when it started",
				row:  row("4212", "ann", "active", update, "NULL", "public.orders", "relation AccessExclusiveLock", "4211", "app", "active", "VACUUM FULL orders"),
				want: driver.LockWait{
					Waiting:  waiting,
					Blocking: driver.Session{ID: "4211", User: "app", State: "active", Busy: true, Query: "VACUUM FULL orders"},
					Table:    "public.orders", Kind: "relation AccessExclusiveLock",
				},
			},
			{
				name: "gives a wait that a clock set back started after now as one that has just begun",
				row:  row("4212", "ann", "active", update, "-12", "public.orders", "tuple ExclusiveLock", "4211", "app", "active", "SELECT 1"),
				want: driver.LockWait{
					Waiting:  waiting,
					Blocking: driver.Session{ID: "4211", User: "app", State: "active", Busy: true, Query: "SELECT 1"},
					Timed:    true, Table: "public.orders", Kind: "tuple ExclusiveLock",
				},
			},
			{
				name: "gives no table for a lock on one of another database, or on none",
				row:  row("4212", "ann", "active", update, "1000", "NULL", "advisory ExclusiveLock", "4211", "app", "idle", "SELECT pg_advisory_lock(1)"),
				want: driver.LockWait{
					Waiting:  waiting,
					Blocking: driver.Session{ID: "4211", User: "app", State: "idle", Query: "SELECT pg_advisory_lock(1)"},
					Timed:    true, Waited: time.Second, Kind: "advisory ExclusiveLock",
				},
			},
			{
				name: "gives a prepared transaction that blocks as the session 0, which has no user and no statement",
				row:  row("4212", "ann", "active", update, "1000", "public.orders", "transactionid ShareLock", "0", "NULL", "prepared transaction", "NULL"),
				want: driver.LockWait{
					Waiting:  waiting,
					Blocking: driver.Session{ID: "0", State: "prepared transaction"},
					Timed:    true, Waited: time.Second, Table: "public.orders", Kind: "transactionid ShareLock",
				},
			},
			{
				name: "gives no state for a blocking session the server keeps it of from a user without the privilege, and what the server says in place of its statement",
				row:  row("4212", "ann", "active", update, "1000", "public.orders", "transactionid ShareLock", "4211", "app", "NULL", "<insufficient privilege>"),
				want: driver.LockWait{
					Waiting:  waiting,
					Blocking: driver.Session{ID: "4211", User: "app", Query: "<insufficient privilege>"},
					Timed:    true, Waited: time.Second, Table: "public.orders", Kind: "transactionid ShareLock",
				},
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := waitOf(tt.row); !reflect.DeepEqual(got, tt.want) {
					t.Errorf("got %+v want %+v", got, tt.want)
				}
			})
		}
	})
}
