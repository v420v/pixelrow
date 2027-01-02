package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/internal/tools"
	"github.com/v420v/pixelrow/locales"
)

// tasking is an app on the connections a and b whose dumps, SQL files and exports run until the test lets each of them end.
type tasking struct {
	t      *testing.T
	a      *App
	tester *ui.Tester
	// updates holds what the app hands back to the thread of its views, which the test runs.
	updates chan func()
	dir     string
	// save is the name of the file that the dialog to save answers with, and asked how many times it did.
	save  string
	asked int
	// file is the SQL file that the dialog to open answers with.
	file string
	now  time.Time
	sent []Notification

	// mu guards gates, which the tasks read off the thread of the test.
	mu    sync.Mutex
	gates map[string]chan error
}

func taskApp(t *testing.T) *tasking {
	t.Helper()
	// A connection without a password reads the password files of the home folder.
	t.Setenv("HOME", t.TempDir())
	n := &tasking{t: t, updates: make(chan func(), 256), dir: t.TempDir(), gates: map[string]chan error{}, now: time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)}
	path := filepath.Join(n.dir, "config.toml")
	if err := os.WriteFile(path, []byte("[connections.a]\nhost = \"h\"\n\n[connections.b]\nhost = \"h\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	n.a = New(Options{
		Drivers:    map[string]driver.Driver{"postgres": testDriver{}},
		ConfigPath: path,
		Update:     func(fn func()) { n.updates <- fn },
		SaveFile: func(string) (string, error) {
			n.asked++
			return filepath.Join(n.dir, n.save), nil
		},
		ChooseFile: func() (string, error) { return n.file, nil },
		Notify:     func(sent Notification) { n.sent = append(n.sent, sent) },
		InFront:    func() bool { return false },
		Now:        func() time.Time { return n.now },
	})
	n.a.dumper.run = func(_ *tools.Dumper, ctx context.Context, _, path string, _ tools.DumpOptions, _ *atomic.Int64) (int64, error) {
		return 0, n.wait(ctx, filepath.Base(path))
	}
	n.a.fileRunner.run = func(_ *tools.Client, ctx context.Context, _, path string, _ tools.RunOptions, _ *atomic.Int64) error {
		return n.wait(ctx, filepath.Base(path))
	}
	n.tester = ui.NewTester(n.a.View, 900, 600)
	n.tester.Frame()
	t.Cleanup(func() {
		for _, row := range n.a.jobs.rows {
			if row.outcome == nil {
				row.cancel()
			}
		}
		n.settle(n.a.jobs.busy)
	})
	return n
}

// gate is what the task that works on the file named name waits on.
func (n *tasking) gate(name string) chan error {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.gates[name] == nil {
		n.gates[name] = make(chan error, 1)
	}
	return n.gates[name]
}

// wait stands for the program or the database: it runs until the test ends it, or until it is canceled.
func (n *tasking) wait(ctx context.Context, name string) error {
	select {
	case err := <-n.gate(name):
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// end lets the task on the file named name end with err, and returns once the app knows of it.
func (n *tasking) end(name string, err error) {
	n.t.Helper()
	before := n.running()
	n.gate(name) <- err
	n.settle(func() bool { return n.running() == before })
	n.tester.Frame()
}

// settle runs what the app hands back for as long as waiting says there is more to come.
func (n *tasking) settle(waiting func() bool) {
	n.t.Helper()
	for waiting() {
		select {
		case fn := <-n.updates:
			fn()
		case <-time.After(5 * time.Second):
			n.t.Fatal("the task did not end")
		}
	}
}

func (n *tasking) running() int {
	count := 0
	for _, row := range n.a.jobs.rows {
		if row.outcome == nil {
			count++
		}
	}
	return count
}

// dump asks for a dump of table of the connection a into the file named file, and reports whether it started.
func (n *tasking) dump(table, file string) bool {
	n.t.Helper()
	d := n.a.dumper
	n.save = file
	d.ask("a", "", "public", table)
	// Any file that exists stands for the program, which the fake run never starts.
	d.form.program = n.a.connections.path
	d.start()
	n.tester.Frame()
	return !d.asking
}

// runFile runs a SQL file named name on the connection conn.
func (n *tasking) runFile(conn, name string) {
	n.t.Helper()
	n.file = filepath.Join(n.dir, name)
	if err := os.WriteFile(n.file, []byte("SELECT 1;\n"), 0o600); err != nil {
		n.t.Fatal(err)
	}
	r := n.a.fileRunner
	r.ask(conn, "")
	if !r.asking {
		n.t.Fatal("the dialog of the SQL file does not show")
	}
	r.form.program = n.a.connections.path
	r.start()
	n.tester.Frame()
}

// table opens the table users of the connection a in a tab, with more rows than its first page.
func (n *tasking) table() *QueryPane {
	n.t.Helper()
	tb := n.a.tableTab("a", "", "public", "users", "", testDriver{})
	tb.pane.open = func(context.Context) (driver.Conn, error) {
		return tableConn{rows: 250, queries: new([]string)}, nil
	}
	tb.pane.Reload()
	n.settle(tb.pane.busy)
	n.tester.Frame()
	return tb.pane
}

// export makes the rows of p take as long to read as the test says, and exports them to the file named file through the menu of Export.
func (n *tasking) export(p *QueryPane, file string) {
	n.t.Helper()
	p.open = func(context.Context) (driver.Conn, error) {
		return slowConn{
			tableConn: tableConn{rows: 250, queries: new([]string)},
			run:       func(ctx context.Context) error { return n.wait(ctx, file) },
		}, nil
	}
	n.save = file
	if info, ok := n.tester.Access(locales.ExportExport()); !ok || info.Disabled {
		n.t.Fatalf("Export is there: %v, and disabled: %v", ok, info.Disabled)
	}
	if err := n.tester.Click(locales.ExportExport()); err != nil {
		n.t.Fatal(err)
	}
	if err := n.tester.ChooseMenuItem(locales.ExportAsCSV()); err != nil {
		n.t.Fatal(err)
	}
	// The dialog to save opens after the frame of the menu.
	asked := n.asked
	n.settle(func() bool { return n.asked == asked })
	n.tester.Frame()
}

// buttons returns where the buttons labeled label are in the window, from the top.
func (n *tasking) buttons(label string) []ui.Rect {
	var out []ui.Rect
	for _, info := range n.tester.AccessAll() {
		if info.Name == label && info.Role == ui.RoleButton && info.Bounds.H > 0 {
			out = append(out, info.Bounds)
		}
	}
	slices.SortFunc(out, func(a, b ui.Rect) int { return int(a.Y - b.Y) })
	return out
}

// press clicks the button labeled label of the row at, counted from the top among the rows that have one.
func (n *tasking) press(label string, at int) {
	n.t.Helper()
	all := n.buttons(label)
	if at >= len(all) {
		n.t.Fatalf("the window has %d buttons %q, and no %d", len(all), label, at+1)
	}
	n.tester.ClickAt(all[at].X+all[at].W/2, all[at].Y+all[at].H/2)
	n.tester.Frame()
}

// rows returns what the foot of the sidebar says, a row after another.
func (n *tasking) rows() []string {
	var out []string
	for _, row := range n.a.jobs.rows {
		text := ""
		if row.outcome != nil {
			text = row.outcome.text
		} else {
			progress, _ := row.progress()
			text = row.label + " · " + progress
		}
		if !shows(n.tester, text) {
			n.t.Errorf("the window does not show the row %q among %q", text, n.tester.Texts())
		}
		out = append(out, text)
	}
	return out
}

func (n *tasking) want(rows ...string) {
	n.t.Helper()
	if got := n.rows(); !slices.Equal(got, rows) {
		n.t.Errorf("the foot of the sidebar shows\n     %q\nwant %q", got, rows)
	}
}

func TestTasks(t *testing.T) {
	const (
		dumping   = "Dumping public.users · 0 B"
		running   = "Running seed.sql · 0 B of 10 B"
		exporting = "Exporting to users.csv · 0 rows"
	)

	t.Run("started one after another", func(t *testing.T) {
		n := taskApp(t)
		p := n.table()
		t.Run("run at the same time, each in a row with its progress and its own Cancel", func(t *testing.T) {
			n.dump("users", "users.sql")
			n.runFile("a", "seed.sql")
			n.export(p, "users.csv")
			n.want(dumping, running, exporting)
			if got := len(n.buttons(locales.CommonCancel())); got != 3 {
				t.Errorf("the window has %d buttons Cancel, want one for each task", got)
			}
		})
		t.Run("end alone when their Cancel is clicked, and leave the others running", func(t *testing.T) {
			n.press(locales.CommonCancel(), 1)
			n.settle(func() bool { return n.running() == 3 })
			n.tester.Frame()
			n.want(dumping, "Run of seed.sql canceled. What already ran is not undone.", exporting)
		})
		t.Run("go on to their own outcomes after another was canceled", func(t *testing.T) {
			n.end("users.csv", nil)
			n.end("users.sql", nil)
			n.want("Dumped public.users to users.sql · 0 B", "Run of seed.sql canceled. What already ran is not undone.", "Exported 250 rows to users.csv")
		})
	})

	t.Run("that ended", func(t *testing.T) {
		n := taskApp(t)
		const failed = "Dumping public.users failed: pg_dump: error: connection to server failed"
		whole := "pg_dump: error: connection to server failed\nIs the server running?"
		n.dump("users", "users.sql")
		n.dump("orders", "orders.sql")
		t.Run("keep a row each for what came of them", func(t *testing.T) {
			n.end("orders.sql", nil)
			n.end("users.sql", errors.New(whole))
			n.want(failed, "Dumped public.orders to orders.sql · 0 B")
		})
		t.Run("show the first line of an error, and the whole of it as the tooltip", func(t *testing.T) {
			if info, ok := n.tester.Access(failed); !ok || info.Description != whole {
				t.Errorf("the row of the dump that failed is there: %v, with the tooltip %q, want %q", ok, info.Description, whole)
			}
		})
		t.Run("are dismissed one at a time", func(t *testing.T) {
			n.press(locales.JobDismiss(), 0)
			n.want("Dumped public.orders to orders.sql · 0 B")
			n.press(locales.JobDismiss(), 0)
			n.want()
			if n.tester.HasText("Dumped") {
				t.Errorf("the window still shows an outcome among %q", n.tester.Texts())
			}
		})
	})

	t.Run("leave a message of the connection form or of the import where it is as they start and end", func(t *testing.T) {
		n := taskApp(t)
		imported := locales.ImportDone(2)
		n.a.jobs.tell(imported, imported, false)
		n.dump("users", "users.sql")
		n.want(imported, dumping)
		n.end("users.sql", nil)
		n.want(imported, "Dumped public.users to users.sql · 0 B")
	})

	t.Run("that write a file", func(t *testing.T) {
		n := taskApp(t)
		p := n.table()
		refused := locales.JobWritesFile("users.sql")
		n.dump("users", "users.sql")
		t.Run("keep the dialog of a second dump to that file open, which says why it does not start", func(t *testing.T) {
			if n.dump("orders", "users.sql") {
				t.Error("the dialog closed")
			}
			if !shows(n.tester, refused) {
				t.Errorf("the dialog does not say %q among %q", refused, n.tester.Texts())
			}
			n.want(dumping)
		})
		t.Run("start a dump to another file from the same dialog", func(t *testing.T) {
			n.save = "orders.sql"
			n.a.dumper.start()
			n.tester.Frame()
			if n.a.dumper.asking {
				t.Error("the dialog is still open")
			}
			n.want(dumping, "Dumping public.orders · 0 B")
		})
		t.Run("report an export to that file as a row that failed", func(t *testing.T) {
			n.export(p, "users.sql")
			n.want(dumping, "Dumping public.orders · 0 B", refused)
			if last := n.a.jobs.rows[2].outcome; !last.failed {
				t.Error("the row of the export is not one that failed")
			}
		})
		t.Run("let a dump and an export to that file start once the first has ended", func(t *testing.T) {
			n.end("users.sql", nil)
			if !n.dump("orders", "users.sql") {
				t.Fatalf("the dialog stays open, and says %q", n.a.dumper.form.err)
			}
			n.end("users.sql", nil)
			n.export(p, "users.sql")
			if got := n.running(); got != 2 {
				t.Errorf("%d tasks run, want the dump of orders.sql and the export", got)
			}
			if got := n.rows(); got[len(got)-1] != "Exporting to users.sql · 0 rows" {
				t.Errorf("the last row is %q, want the export to users.sql", got[len(got)-1])
			}
		})
	})

	t.Run("while a dump runs", func(t *testing.T) {
		n := taskApp(t)
		p := n.table()
		n.dump("users", "users.sql")
		t.Run("leave Export enabled, which exports", func(t *testing.T) {
			n.export(p, "users.csv")
			n.want(dumping, exporting)
		})
		t.Run("let the dialog of a second dump start it", func(t *testing.T) {
			if !n.dump("orders", "orders.sql") {
				t.Errorf("the dialog stays open, and says %q", n.a.dumper.form.err)
			}
		})
		t.Run("let the dialog of a SQL file run it", func(t *testing.T) {
			n.runFile("a", "seed.sql")
			if r := n.a.fileRunner; r.asking {
				t.Errorf("the dialog stays open, and says %q", r.form.err)
			}
			n.want(dumping, exporting, "Dumping public.orders · 0 B", running)
		})
	})

	t.Run("of more rows than fit scroll in a third of the sidebar, which keeps the connections in view", func(t *testing.T) {
		n := taskApp(t)
		var side, foot ui.Rect
		n.a.connections.footer = func(c *ui.Context, height float32) {
			side, foot = n.a.connections.box.Bounds(c), n.a.jobs.scroll.Bounds(c)
			n.a.jobs.view(c, height)
		}
		for _, table := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l"} {
			n.dump("table_"+table, table+".sql")
		}
		n.tester.Frame()
		if side.H == 0 || foot.H == 0 || foot.H > side.H/3 {
			t.Errorf("the rows take %v of a sidebar of %v, want a third at most", foot.H, side.H)
		}
		if n.a.jobs.scroll.MaxY <= 0 {
			t.Error("the rows do not scroll")
		}
		within := 0
		for _, r := range n.buttons(locales.CommonCancel()) {
			if r.Y >= foot.Y && r.Y+r.H <= foot.Y+foot.H {
				within++
			}
		}
		if within == 0 || within >= 12 {
			t.Errorf("%d of the 12 rows are in view, want some of them", within)
		}
		for _, conn := range []string{"a", "b"} {
			if r, ok := n.tester.Find(conn); !ok || r.Y+r.H > foot.Y {
				t.Errorf("the connection %s is shown: %v, at %v, want it above the rows, which start at %v", conn, ok, r.Y, foot.Y)
			}
		}
		// The row that started last is the one in view.
		if r, ok := n.tester.Find("Dumping public.table_l · 0 B"); !ok || r.Y < foot.Y || r.Y+r.H > foot.Y+foot.H {
			t.Errorf("the last row is shown: %v, at %v, want it within the rows at %v", ok, r.Y, foot)
		}
	})

	t.Run("that took longer than notify_after send a notification each", func(t *testing.T) {
		n := taskApp(t)
		n.dump("users", "users.sql")
		n.dump("orders", "orders.sql")
		n.now = n.now.Add(42 * time.Second)
		n.end("orders.sql", nil)
		n.end("users.sql", errors.New("pg_dump: error: connection to server failed"))
		var got []Notification
		for _, sent := range n.sent {
			got = append(got, Notification{Title: sent.Title, Body: sent.Body})
		}
		want := []Notification{
			{Title: "a", Body: "Dump finished: orders.sql"},
			{Title: "a", Body: "Dump failed: pg_dump: error: connection to server failed"},
		}
		if !slices.Equal(got, want) {
			t.Errorf("got %+v, want %+v", got, want)
		}
	})

	t.Run("of a SQL file reload the tree of its connection alone as it ends", func(t *testing.T) {
		n := taskApp(t)
		loads := map[string]*atomic.Int32{}
		for _, node := range n.a.connections.nodes {
			count := new(atomic.Int32)
			loads[node.conf.Name] = count
			// A tree that cannot connect still asks to, which is what is counted.
			node.browser = &browser{update: n.a.update, open: func(context.Context) (driver.Conn, error) {
				count.Add(1)
				return nil, errors.New("no server")
			}}
		}
		n.dump("users", "users.sql")
		n.runFile("b", "seed.sql")
		n.end("seed.sql", nil)
		n.settle(func() bool { return n.a.connections.nodes[1].browser.loading })
		n.end("users.sql", nil)
		if a, b := loads["a"].Load(), loads["b"].Load(); a != 0 || b != 1 {
			t.Errorf("the tree of a was read %d times and that of b %d times, want 0 and 1", a, b)
		}
		if got := n.rows(); !slices.ContainsFunc(got, func(row string) bool { return strings.HasPrefix(row, "Ran seed.sql on b") }) {
			t.Errorf("the rows are %q, want the SQL file to have run on b", got)
		}
	})
}
