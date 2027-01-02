package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/internal/tools"
)

// notifying is an app whose notifications, clock and place among the apps are the test's.
type notifying struct {
	t *testing.T
	a *App
	// updates holds what the app hands back to the thread of its views, which the test runs.
	updates chan func()
	// now is written by the work as it runs, before it hands its end back.
	now   time.Time
	front bool
	sent  []Notification
}

// notifyApp returns an app on the connection a, and on b of the space Work, whose config file starts with the lines of head.
func notifyApp(t *testing.T, head string) *notifying {
	t.Helper()
	return notifyAppAt(t, head, time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC))
}

// notifyAppAt is notifyApp for an app started at start.
func notifyAppAt(t *testing.T, head string, start time.Time) *notifying {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	text := head + "[connections.a]\nhost = \"h\"\n\n[connections.b]\nhost = \"h\"\nspace = \"Work\"\n"
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "seed.sql")
	if err := os.WriteFile(file, []byte("SELECT 1;\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	n := &notifying{t: t, updates: make(chan func(), 16), now: start}
	n.a = New(Options{
		Drivers:    map[string]driver.Driver{"postgres": testDriver{}},
		ConfigPath: path,
		Update:     func(fn func()) { n.updates <- fn },
		SaveFile:   func(string) (string, error) { return filepath.Join(dir, "users.sql"), nil },
		ChooseFile: func() (string, error) { return file, nil },
		Notify:     func(sent Notification) { n.sent = append(n.sent, sent) },
		InFront:    func() bool { return n.front },
		Now:        func() time.Time { return n.now },
	})
	return n
}

// settle runs what the app hands back until busy says the work has ended.
func (n *notifying) settle(busy func() bool) {
	n.t.Helper()
	for busy() {
		select {
		case fn := <-n.updates:
			fn()
		case <-time.After(5 * time.Second):
			n.t.Fatal("the work did not end")
		}
	}
}

// said is what was sent, without the IDs.
func (n *notifying) said() []Notification {
	var out []Notification
	for _, sent := range n.sent {
		out = append(out, Notification{Title: sent.Title, Body: sent.Body})
	}
	return out
}

// outcome is how a piece of work of a case goes.
type outcome struct {
	// took is how long the work runs for, by the clock of the test.
	took time.Duration
	err  error
	// canceled is set for work the user cancels while it runs.
	canceled bool
}

// work stands for the database or the program: it takes o.took, then ends as o says, or waits to be canceled.
func (n *notifying) work(ctx context.Context, o outcome) error {
	n.now = n.now.Add(o.took)
	if o.canceled {
		<-ctx.Done()
		return ctx.Err()
	}
	return o.err
}

// slowConn is a session on the table of tableConn whose every query goes as run says.
type slowConn struct {
	tableConn
	run func(ctx context.Context) error
}

func (c slowConn) Query(ctx context.Context, sql string) (driver.Results, error) {
	if err := c.run(ctx); err != nil {
		return nil, err
	}
	return c.tableConn.Query(ctx, sql)
}

// connect gives the pane a session whose queries go as o says.
func (n *notifying) connect(p *QueryPane, o outcome) {
	p.open = func(context.Context) (driver.Conn, error) {
		return slowConn{
			tableConn: tableConn{rows: 250, queries: new([]string)},
			run:       func(ctx context.Context) error { return n.work(ctx, o) },
		}, nil
	}
}

// query runs a query by hand in a new tab on conn, and returns once it has ended.
func (n *notifying) query(conn string, o outcome) {
	n.t.Helper()
	n.a.newQuery(conn)
	p := n.a.tabs[len(n.a.tabs)-1].pane
	n.connect(p, o)
	p.SetText("SELECT pg_sleep(42)")
	p.runAll()
	if o.canceled {
		p.cancelRun()
	}
	n.settle(p.busy)
}

// job returns once the dump or the SQL file that start started has ended.
func (n *notifying) job(start func(), o outcome) {
	n.t.Helper()
	start()
	if n.a.jobs.running == nil {
		n.t.Fatal("nothing was started")
	}
	if o.canceled {
		n.a.jobs.running.cancel()
	}
	n.settle(func() bool { return n.a.jobs.running != nil })
}

// dump dumps the table users of the connection a.
func (n *notifying) dump(o outcome) {
	n.t.Helper()
	d := n.a.dumper
	d.run = func(_ *tools.Dumper, ctx context.Context, _, _ string, _ tools.DumpOptions, _ *atomic.Int64) (int64, error) {
		return 0, n.work(ctx, o)
	}
	d.ask("a", "", "public", "users")
	// Any file that exists stands for the program, which the fake run never starts.
	d.form.program = n.a.connections.path
	n.job(d.start, o)
}

// runFile runs a SQL file on the connection a.
func (n *notifying) runFile(o outcome) {
	n.t.Helper()
	r := n.a.fileRunner
	r.run = func(_ *tools.Client, ctx context.Context, _, _ string, _ tools.RunOptions, _ *atomic.Int64) error {
		return n.work(ctx, o)
	}
	r.ask("a", "")
	// Any file that exists stands for the program, which the fake run never starts.
	r.form.program = n.a.connections.path
	n.job(r.start, o)
}

func TestNotifications(t *testing.T) {
	refused := &driver.Error{Message: `relation "orders" does not exist`}
	duplicate := &driver.Error{
		Message: `duplicate key value violates unique constraint "users_email_key"`,
		Detail:  "Key (email)=(alice@example.com) already exists.",
		Hint:    "Use another email.",
	}
	broken := errors.New("connection to server at \"h\" failed\nIs the server running?")

	t.Run("of work that ended", func(t *testing.T) {
		tests := []struct {
			name string
			// config is the lines of the config file above its connections.
			config string
			// front is set for an app that is the one in front as the work ends.
			front bool
			// do runs the work, which goes as the outcome says.
			do func(n *notifying, o outcome)
			outcome
			// want is what the system is asked to show, by title and body.
			want []Notification
		}{
			{
				name:    "says under the name of the connection how long a query took that ran for ten seconds or more",
				do:      func(n *notifying, o outcome) { n.query("a", o) },
				outcome: outcome{took: 42 * time.Second},
				want:    []Notification{{Title: "a", Body: "Query finished in 42 s"}},
			},
			{
				name:    "says nothing of a query that ended while the app was in front",
				front:   true,
				do:      func(n *notifying, o outcome) { n.query("a", o) },
				outcome: outcome{took: 42 * time.Second},
			},
			{
				name:    "says nothing of a query that ended before ten seconds",
				do:      func(n *notifying, o outcome) { n.query("a", o) },
				outcome: outcome{took: 9 * time.Second},
			},
			{
				name:    "says that a query failed, with the first line of its error",
				do:      func(n *notifying, o outcome) { n.query("a", o) },
				outcome: outcome{took: 12 * time.Second, err: refused},
				want:    []Notification{{Title: "a", Body: `Query failed: relation "orders" does not exist`}},
			},
			{
				name:    "leaves the detail and the hint of an error out of what it says of a query that failed",
				do:      func(n *notifying, o outcome) { n.query("a", o) },
				outcome: outcome{took: 12 * time.Second, err: duplicate},
				want:    []Notification{{Title: "a", Body: `Query failed: duplicate key value violates unique constraint "users_email_key"`}},
			},
			{
				name: "says nothing of a query whose tab was closed before it ended",
				do: func(n *notifying, o outcome) {
					n.a.newQuery("a")
					p := n.a.tabs[0].pane
					n.connect(p, o)
					p.SetText("SELECT pg_sleep(42)")
					p.runAll()
					n.a.closeTab(0)
					n.settle(p.busy)
				},
				outcome: outcome{took: 42 * time.Second},
			},
			{
				name:    "says nothing of a query the user canceled",
				do:      func(n *notifying, o outcome) { n.query("a", o) },
				outcome: outcome{took: 42 * time.Second, canceled: true},
			},
			{
				name:    "says nothing of a query when notify_after is 0",
				config:  "notify_after = 0\n",
				do:      func(n *notifying, o outcome) { n.query("a", o) },
				outcome: outcome{took: 42 * time.Second},
			},
			{
				name:    "says that a query ended that ran for the seconds of notify_after",
				config:  "notify_after = 3\n",
				do:      func(n *notifying, o outcome) { n.query("a", o) },
				outcome: outcome{took: 3 * time.Second},
				want:    []Notification{{Title: "a", Body: "Query finished in 3 s"}},
			},
			{
				name:    "says nothing of a query that ended before the seconds of notify_after",
				config:  "notify_after = 3\n",
				do:      func(n *notifying, o outcome) { n.query("a", o) },
				outcome: outcome{took: 2 * time.Second},
			},
			{
				name: "says nothing of a table that was slow to open",
				do: func(n *notifying, o outcome) {
					tb := n.a.tableTab("a", "", "public", "users", "", testDriver{})
					n.connect(tb.pane, o)
					tb.pane.Reload()
					n.settle(tb.pane.busy)
				},
				outcome: outcome{took: 42 * time.Second},
			},
			{
				name: "says nothing of the next rows of a table that were slow to read",
				do: func(n *notifying, o outcome) {
					tb := n.a.tableTab("a", "", "public", "users", "", testDriver{})
					n.connect(tb.pane, o)
					tb.pane.Reload()
					n.settle(tb.pane.busy)
					tb.pane.loadMore()
					n.settle(tb.pane.busy)
					if got := len(tb.pane.result.rows); got != 2*tablePage {
						n.t.Fatalf("the table shows %d rows, so its next rows were not read", got)
					}
				},
				outcome: outcome{took: 42 * time.Second},
			},
			{
				name:    "says the name of the file of a dump that ran for ten seconds or more",
				do:      (*notifying).dump,
				outcome: outcome{took: 42 * time.Second},
				want:    []Notification{{Title: "a", Body: "Dump finished: users.sql"}},
			},
			{
				name:    "says that a dump failed, with the first line of its error",
				do:      (*notifying).dump,
				outcome: outcome{took: 42 * time.Second, err: broken},
				want:    []Notification{{Title: "a", Body: `Dump failed: connection to server at "h" failed`}},
			},
			{
				name:    "says nothing of a dump that ended before ten seconds",
				do:      (*notifying).dump,
				outcome: outcome{took: 9 * time.Second},
			},
			{
				name:    "says nothing of a dump the user canceled",
				do:      (*notifying).dump,
				outcome: outcome{took: 42 * time.Second, canceled: true},
			},
			{
				name:    "says that a SQL file ended that ran for ten seconds or more",
				do:      (*notifying).runFile,
				outcome: outcome{took: 42 * time.Second},
				want:    []Notification{{Title: "a", Body: "SQL file finished"}},
			},
			{
				name:    "says that a SQL file failed, with the first line of its error",
				do:      (*notifying).runFile,
				outcome: outcome{took: 42 * time.Second, err: broken},
				want:    []Notification{{Title: "a", Body: `SQL file failed: connection to server at "h" failed`}},
			},
			{
				name:    "says nothing of a SQL file that ended while the app was in front",
				front:   true,
				do:      (*notifying).runFile,
				outcome: outcome{took: 42 * time.Second},
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				n := notifyApp(t, tt.config)
				n.front = tt.front
				tt.do(n, tt.outcome)
				if got := n.said(); !slices.Equal(got, tt.want) {
					t.Errorf("got %+v, want %+v", got, tt.want)
				}
			})
		}
	})

	t.Run("that the user clicks", func(t *testing.T) {
		t.Run("brings the tab of its query to the front, from another space too", func(t *testing.T) {
			n := notifyApp(t, "")
			tester := ui.NewTester(n.a.View, 900, 500)
			settle := func() {
				for range 2 {
					tester.Advance(time.Second)
					tester.Frame()
				}
			}
			n.query("a", outcome{took: 42 * time.Second})
			n.a.newQuery("b")
			settle()
			if got := n.a.connections.space(); got != "Work" || len(n.sent) != 1 {
				t.Fatalf("the space in view is %q, and %d notifications were sent", got, len(n.sent))
			}
			n.a.Notified(n.sent[0].ID)
			settle()
			if space, front := n.a.connections.space(), n.a.tabs[n.a.active].title; space != "" || front != "Query 1" {
				t.Errorf("got the space %q and the tab %q, want the space of a and Query 1", space, front)
			}
		})
		t.Run("leaves the tabs as they are when it is of a run of the app before this one", func(t *testing.T) {
			before := notifyApp(t, "")
			before.query("a", outcome{took: 42 * time.Second})
			n := notifyAppAt(t, "", before.now.Add(time.Hour))
			n.a.newQuery("a")
			n.a.newQuery("a")
			n.a.Notified(before.sent[0].ID)
			if front := n.a.tabs[n.a.active].title; front != "Query 2" {
				t.Errorf("the tab in front is %q, want Query 2 as before", front)
			}
		})
	})

	t.Run("reports a negative notify_after as it does any mistake of the config file", func(t *testing.T) {
		n := notifyApp(t, "notify_after = -1\n")
		tester := ui.NewTester(n.a.View, 600, 300)
		tester.Frame()
		if !tester.HasText("The config file could not be read") || !slices.ContainsFunc(tester.Texts(), func(text string) bool {
			return strings.Contains(text, "notify_after has an invalid number of seconds -1")
		}) {
			t.Errorf("the window shows %q", tester.Texts())
		}
	})
}
