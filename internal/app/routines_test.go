package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/driver"
)

// routineConn is a database of three schemas, each with a table: shop has functions and procedures, bare has none, and old fails to list them.
// Of the routines of shop, two functions share a name, as do a function and a procedure, and the procedure forget_events is not shown how it is created.
type routineConn struct{ driver.Conn }

func (routineConn) Ping(context.Context) error { return nil }
func (routineConn) Close() error               { return nil }
func (routineConn) Schemas(context.Context) ([]string, error) {
	return []string{"shop", "bare", "old"}, nil
}
func (routineConn) Roles(context.Context) ([]driver.Role, error) { return nil, nil }
func (routineConn) Tables(context.Context, string) ([]driver.Table, error) {
	return []driver.Table{{Name: "orders"}}, nil
}
func (routineConn) Routines(_ context.Context, schema string) ([]driver.Routine, error) {
	switch schema {
	case "shop":
		return []driver.Routine{
			{Name: "discounted", Args: "price numeric"},
			{Name: "discounted", Args: "price numeric, percent numeric"},
			{Name: "forget_events", Kind: driver.KindProcedure},
			{Name: "total"},
			{Name: "total", Kind: driver.KindProcedure},
		}, nil
	case "old":
		return nil, errors.New("column p.prokind does not exist")
	}
	return nil, nil
}

func (routineConn) Sequences(context.Context, string) ([]string, error) { return nil, nil }

func (routineConn) Triggers(context.Context, string) ([]driver.Trigger, error) { return nil, nil }

var errHidden = errors.New("the server does not show this user how shop.forget_events is created")

func (routineConn) Definition(_ context.Context, schema string, r driver.Routine) (string, error) {
	if r.Name == "forget_events" {
		return "", errHidden
	}
	if r.Kind == driver.KindProcedure {
		return "CREATE PROCEDURE " + schema + "." + r.Name, nil
	}
	return "CREATE FUNCTION " + schema + "." + r.Name + "(" + r.Args + ")", nil
}

func TestRoutinesInTheSidebar(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("[connections.free]\nhost = \"h\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	shows := make(chan func(), 8)
	a := New(Options{
		Drivers:    map[string]driver.Driver{"postgres": connDriver{conn: routineConn{}}},
		ConfigPath: path,
		Update:     func(fn func()) { shows <- fn },
	})
	tester := ui.NewTester(a.View, 900, 600)
	// step shows what the app read off the UI thread, and builds the window with it.
	step := func(t *testing.T) {
		t.Helper()
		select {
		case show := <-shows:
			show()
		case <-time.After(5 * time.Second):
			t.Fatal("the app read nothing")
		}
		tester.Frame()
	}
	click := func(t *testing.T, label string) {
		t.Helper()
		if err := tester.Click(label); err != nil {
			t.Fatal(err)
		}
		tester.Frame()
	}
	tester.Frame()
	click(t, "free")
	// The schemas, and then the tables and routines of the first, which opens by itself.
	step(t)
	step(t)

	// Each case starts from the tree and the tabs the one before it left.
	t.Run("finds a procedure by its name in a folder that is closed", func(t *testing.T) {
		a.connections.search = "forget"
		tester.Frame()
		// The search reads the schemas that were not open.
		step(t)
		step(t)
		texts := tester.Texts()
		if !slices.Contains(texts, "forget_events") || slices.Contains(texts, "orders") || slices.Contains(texts, "total") {
			t.Errorf("the search shows %q", texts)
		}
		a.connections.search = ""
		tester.Frame()
	})
	t.Run("keeps the functions and procedures of a schema in a folder, closed until it is clicked", func(t *testing.T) {
		if !tester.HasText("Routines") || tester.HasText("forget_events") {
			t.Errorf("the tree shows %q", tester.Texts())
		}
		click(t, "Routines")
		if !tester.HasText("forget_events") {
			t.Errorf("the open folder shows %q", tester.Texts())
		}
	})
	t.Run("tells the functions of one name apart by their arguments", func(t *testing.T) {
		if !tester.HasText("(price numeric)") || !tester.HasText("(price numeric, percent numeric)") {
			t.Errorf("the tree shows %q", tester.Texts())
		}
	})
	t.Run("shows no folder in a schema without functions or procedures", func(t *testing.T) {
		click(t, "shop")
		click(t, "bare")
		if !tester.HasText("orders") || tester.HasText("Routines") {
			t.Errorf("the tree shows %q", tester.Texts())
		}
		click(t, "bare")
	})
	t.Run("lists the tables of a schema whose functions cannot be read, and says why in the folder", func(t *testing.T) {
		click(t, "old")
		click(t, "Routines")
		if !tester.HasText("orders") || !tester.HasText("column p.prokind does not exist") {
			t.Errorf("the tree shows %q", tester.Texts())
		}
		click(t, "old")
		click(t, "shop")
	})
	t.Run("opens a function as a query that holds how it is created", func(t *testing.T) {
		click(t, "discounted(price numeric, percent numeric)")
		step(t)
		tb := a.tabs[a.active]
		if got, want := tb.pane.editor.Buffer.String(), "CREATE FUNCTION shop.discounted(price numeric, percent numeric)"; tb.title != "discounted" || got != want {
			t.Errorf("the tab %q holds %q want %q", tb.title, got, want)
		}
	})
	t.Run("comes back to the tab of a function that is open already", func(t *testing.T) {
		click(t, "discounted(price numeric)")
		step(t)
		click(t, "discounted(price numeric, percent numeric)")
		if len(a.tabs) != 2 || a.active != 0 {
			t.Errorf("got %d tabs with tab %d in front, want the first of 2", len(a.tabs), a.active)
		}
	})
	t.Run("opens a procedure in a tab of its own when a function of its name is open", func(t *testing.T) {
		for _, kind := range []driver.RoutineKind{driver.KindFunction, driver.KindProcedure} {
			r := driver.Routine{Name: "total", Kind: kind}
			a.openRoutine("free", "", "shop", r, func(done func(ddl string, err error)) {
				done(routineConn{}.Definition(t.Context(), "shop", r))
			})
		}
		if got := a.tabs[a.active].pane.editor.Buffer.String(); len(a.tabs) != 4 || got != "CREATE PROCEDURE shop.total" {
			t.Errorf("got %d tabs, the one in front holding %q", len(a.tabs), got)
		}
	})
	t.Run("says in the tab why a procedure cannot be shown", func(t *testing.T) {
		click(t, "forget_events")
		step(t)
		if !tester.HasText(errHidden.Error()) {
			t.Errorf("the tab shows %q", tester.Texts())
		}
	})
	t.Run("tries again in a new tab when the procedure that could not be shown is clicked again", func(t *testing.T) {
		click(t, "forget_events")
		step(t)
		if len(a.tabs) != 6 {
			t.Errorf("got %d tabs want 6", len(a.tabs))
		}
	})
	t.Run("keeps what was typed in the tab while the function was read", func(t *testing.T) {
		a.closeTab(0)
		click(t, "discounted(price numeric, percent numeric)")
		a.tabs[a.active].pane.SetText("SELECT 1")
		step(t)
		if got := a.tabs[a.active].pane.editor.Buffer.String(); got != "SELECT 1" {
			t.Errorf("the tab holds %q want what was typed", got)
		}
	})
}
