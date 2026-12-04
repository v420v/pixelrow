package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/config"
	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/locales"
)

// usersConn is a session that holds one table, users, of one row, and answers nothing else.
type usersConn struct{ driver.Conn }

func (usersConn) Describe(context.Context, string, string) (*driver.TableInfo, error) {
	return &driver.TableInfo{Columns: []driver.ColumnInfo{{Name: "id", PrimaryKey: true}, {Name: "name"}}}, nil
}

func (usersConn) Query(context.Context, string) (driver.Results, error) {
	return &usersRows{}, nil
}

func (usersConn) Close() error { return nil }

// usersRows is the one result of usersConn, of the one row it holds.
type usersRows struct {
	driver.Results
	// set and row count the calls of NextResultSet and Next.
	set, row int
}

func (r *usersRows) NextResultSet() bool      { r.set++; return r.set == 1 }
func (r *usersRows) Columns() []driver.Column { return columns("id", "name") }
func (r *usersRows) Next() bool               { r.row++; return r.row == 1 }
func (r *usersRows) Row() []driver.Value      { return []driver.Value{text("1"), text("alice")} }
func (r *usersRows) Command() string          { return "SELECT 1" }
func (r *usersRows) Err() error               { return nil }
func (r *usersRows) Close() error             { return nil }

// usersPane returns a pane that has read the rows of users over usersConn, on a connection that is read-only or not.
func usersPane(t *testing.T, readOnly bool) *QueryPane {
	t.Helper()
	const all = `SELECT * FROM "public"."users"`
	ran := make(chan struct{}, 1)
	p := NewQueryPane(
		testDriver{},
		func(context.Context) (driver.Conn, error) { return usersConn{}, nil },
		func(fn func()) { fn(); ran <- struct{}{} },
	)
	p.table = &tableRef{schema: "public", table: "users", sql: all, drv: testDriver{}}
	p.ReadOnly = readOnly
	p.Run(all)
	select {
	case <-ran:
	case <-time.After(5 * time.Second):
		t.Fatal("the rows of users were not read")
	}
	if p.result == nil || p.result.err != nil || len(p.result.rows) != 1 {
		t.Fatalf("the pane read %+v", p.result)
	}
	return p
}

// offersEdit reports whether the menu of the cell showing alice has an item to edit it that can be chosen.
func offersEdit(t *testing.T, p *QueryPane) bool {
	t.Helper()
	tester := ui.NewTester(p.View, 600, 400)
	tester.Frame()
	if err := tester.RightClick("alice"); err != nil {
		t.Fatal(err)
	}
	defer tester.CloseMenu()
	return tester.ChooseMenuItem(locales.EditEdit()) == nil
}

func TestReadOnlyConnection(t *testing.T) {
	// The writable connection is checked beside the read-only one, so that a case does not pass for a reason of its own.
	path := filepath.Join(t.TempDir(), "config.toml")
	conf := "[connections.locked]\nhost = \"h\"\nreadonly = true\n\n[connections.free]\nhost = \"h\"\n"
	if err := os.WriteFile(path, []byte(conf), 0o600); err != nil {
		t.Fatal(err)
	}
	// asked counts the times the user was asked for a SQL file, who cancels each time.
	asked := 0
	a := New(Options{
		Drivers:    map[string]driver.Driver{"postgres": testDriver{}},
		ConfigPath: path,
		Update:     func(fn func()) { fn() },
		ChooseFile: func() (string, error) { asked++; return "", nil },
	})
	tester := ui.NewTester(a.View, 600, 300)
	tester.Frame()

	t.Run("offers no cell of the rows of a table for editing", func(t *testing.T) {
		if free := usersPane(t, false); !free.result.editable(cell{0, 1}) || !offersEdit(t, free) {
			t.Fatal("a cell of a connection that is not read-only cannot be edited either")
		}
		locked := usersPane(t, true)
		if locked.result.editable(cell{0, 1}) {
			t.Error("the cell can be given a value")
		}
		if offersEdit(t, locked) {
			t.Error("the menu of the cell offers to edit it")
		}
	})

	t.Run("offers no SQL file to run in the menu of the connection", func(t *testing.T) {
		choose := func(conn string) error {
			if err := tester.RightClick(conn); err != nil {
				t.Fatal(err)
			}
			defer tester.CloseMenu()
			return tester.ChooseMenuItem(locales.SidebarRunFile())
		}
		asked = 0
		if err := choose("free"); err != nil || asked != 1 {
			t.Fatalf("a connection that is not read-only does not offer it either: %v, asked %d times", err, asked)
		}
		asked = 0
		if err := choose("locked"); err == nil || asked != 0 {
			t.Errorf("the item was chosen: %v, and the user asked for a file %d times", err, asked)
		}
	})

	t.Run("runs no SQL file when asked to", func(t *testing.T) {
		asked = 0
		if a.fileRunner.ask("free", ""); asked != 1 {
			t.Fatalf("a connection that is not read-only is not asked for a file either: asked %d times", asked)
		}
		asked = 0
		a.fileRunner.ask("locked", "")
		if asked != 0 || a.fileRunner.asking {
			t.Errorf("the user was asked for a file %d times, and the dialog shows: %v", asked, a.fileRunner.asking)
		}
	})

	t.Run("offers no SQL file to run in the menu of a schema", func(t *testing.T) {
		// MySQL is a database whose client can be aimed at one schema.
		s := &connections{onRunFile: func(string, string) {}}
		if s.runFileIn(&connNode{conf: config.Connection{Name: "free", Kind: "mysql"}}) == nil {
			t.Fatal("a connection that is not read-only does not offer it either")
		}
		if s.runFileIn(&connNode{conf: config.Connection{Name: "locked", Kind: "mysql", ReadOnly: true}}) != nil {
			t.Error("the schema offers to run a file")
		}
	})
}
