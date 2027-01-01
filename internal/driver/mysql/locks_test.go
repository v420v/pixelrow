package mysql

import (
	"database/sql"
	"reflect"
	"testing"
	"time"

	"github.com/v420v/pixelrow/internal/driver"
)

func TestLockWaits(t *testing.T) {
	t.Run("lists the lock waits of a server", func(t *testing.T) {
		tests := []struct {
			name string
			conn conn
			want bool
		}{
			{name: "MySQL lists its lock waits", conn: conn{id: 1}, want: true},
			{name: "MariaDB lists its lock waits", conn: conn{id: 2, maria: true}, want: true},
			{name: "TiDB lists none", conn: conn{id: 3, tidb: true}},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				_, got := session(&tt.conn, t.Name(), false).(driver.Locks)
				if got != tt.want {
					t.Errorf("got %v want %v", got, tt.want)
				}
			})
		}
	})

	t.Run("reads a wait as the server tells of it", func(t *testing.T) {
		text := func(s string) sql.NullString { return sql.NullString{String: s, Valid: true} }
		seconds := func(n int64) sql.NullInt64 { return sql.NullInt64{Int64: n, Valid: true} }
		const update = "UPDATE posts SET title = '' WHERE id = 7"
		waiting := process{id: 352, user: "ann", db: text("blog"), command: "Query", seconds: seconds(91), state: text("updating"), info: text(update)}
		want := driver.Session{ID: "352", User: "ann", Database: "blog", State: "Query: updating", Busy: true, Elapsed: 91 * time.Second, Query: update}
		idle := process{id: 351, user: "app", db: text("blog"), command: "Sleep", seconds: seconds(120), state: text("")}
		tests := []struct {
			name string
			row  waitRow
			want driver.LockWait
		}{
			{
				name: "gives both sessions, the table, the kind of the lock in two words and how long the wait has lasted",
				row:  waitRow{seconds: seconds(90), table: text("blog.posts"), kind: text("RECORD"), mode: text("X,REC_NOT_GAP"), waiting: waiting, blocking: idle},
				want: driver.LockWait{
					Waiting:  want,
					Blocking: driver.Session{ID: "351", User: "app", Database: "blog", State: "Sleep"},
					Timed:    true, Waited: 90 * time.Second, Table: "blog.posts", Kind: "RECORD X,REC_NOT_GAP",
				},
			},
			{
				name: "gives the statement a blocking session runs",
				row: waitRow{
					seconds: seconds(3), table: text("blog.posts"), kind: text("metadata"), mode: text("EXCLUSIVE"), waiting: waiting,
					blocking: process{id: 353, user: "batch", db: text("blog"), command: "Query", seconds: seconds(40), state: text("User sleep"), info: text("SELECT SLEEP(60) FROM posts")},
				},
				want: driver.LockWait{
					Waiting:  want,
					Blocking: driver.Session{ID: "353", User: "batch", Database: "blog", State: "Query: User sleep", Busy: true, Elapsed: 40 * time.Second, Query: "SELECT SLEEP(60) FROM posts"},
					Timed:    true, Waited: 3 * time.Second, Table: "blog.posts", Kind: "metadata EXCLUSIVE",
				},
			},
			{
				name: "gives no time for a wait the server does not time",
				row:  waitRow{table: text("blog.posts"), kind: text("RECORD"), mode: text("X"), waiting: waiting, blocking: idle},
				want: driver.LockWait{
					Waiting:  want,
					Blocking: driver.Session{ID: "351", User: "app", Database: "blog", State: "Sleep"},
					Table:    "blog.posts", Kind: "RECORD X",
				},
			},
			{
				name: "gives the kind of a lock the server says one word of as that word",
				row:  waitRow{seconds: seconds(1), table: text("blog.posts"), kind: text("TABLE"), waiting: waiting, blocking: idle},
				want: driver.LockWait{
					Waiting:  want,
					Blocking: driver.Session{ID: "351", User: "app", Database: "blog", State: "Sleep"},
					Timed:    true, Waited: time.Second, Table: "blog.posts", Kind: "TABLE",
				},
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := tt.row.wait(); !reflect.DeepEqual(got, tt.want) {
					t.Errorf("got %+v want %+v", got, tt.want)
				}
			})
		}
	})

	t.Run("lists a pair of sessions once", func(t *testing.T) {
		wait := func(waiting, blocking, kind string) driver.LockWait {
			return driver.LockWait{Waiting: driver.Session{ID: waiting}, Blocking: driver.Session{ID: blocking}, Kind: kind}
		}
		tests := []struct {
			name  string
			waits []driver.LockWait
			want  []driver.LockWait
		}{
			{
				name:  "keeps the first wait of a pair the server lists for each lock in the way",
				waits: []driver.LockWait{wait("2", "1", "RECORD X"), wait("2", "1", "RECORD S")},
				want:  []driver.LockWait{wait("2", "1", "RECORD X")},
			},
			{
				name:  "keeps a session that waits for two others as two waits",
				waits: []driver.LockWait{wait("3", "1", "metadata EXCLUSIVE"), wait("3", "2", "metadata EXCLUSIVE")},
				want:  []driver.LockWait{wait("3", "1", "metadata EXCLUSIVE"), wait("3", "2", "metadata EXCLUSIVE")},
			},
			{
				name:  "keeps two sessions that wait for the same one as two waits",
				waits: []driver.LockWait{wait("2", "1", "RECORD X"), wait("3", "1", "RECORD X")},
				want:  []driver.LockWait{wait("2", "1", "RECORD X"), wait("3", "1", "RECORD X")},
			},
			{name: "lists nothing where nothing waits"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := pairs(tt.waits); !reflect.DeepEqual(got, tt.want) {
					t.Errorf("got %+v want %+v", got, tt.want)
				}
			})
		}
	})
}
