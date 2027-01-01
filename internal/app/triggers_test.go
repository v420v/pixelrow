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

// triggerConn is a database of three schemas, each with a table: shop has triggers, bare has none, and old fails to list them.
// Of the triggers of shop, two on different tables share the name stamp, one has a name that needs quoting, and the user is not shown how orders_audit is created.
type triggerConn struct{ driver.Conn }

func (triggerConn) Ping(context.Context) error { return nil }
func (triggerConn) Close() error               { return nil }
func (triggerConn) Schemas(context.Context) ([]string, error) {
	return []string{"shop", "bare", "old"}, nil
}
func (triggerConn) Roles(context.Context) ([]driver.Role, error) { return nil, nil }
func (triggerConn) Tables(context.Context, string) ([]driver.Table, error) {
	return []driver.Table{{Name: "orders"}}, nil
}
func (triggerConn) Routines(context.Context, string) ([]driver.Routine, error) { return nil, nil }
func (triggerConn) Sequences(_ context.Context, schema string) ([]string, error) {
	if schema == "shop" {
		return []string{"orders_id_seq"}, nil
	}
	return nil, nil
}
func (triggerConn) Triggers(_ context.Context, schema string) ([]driver.Trigger, error) {
	switch schema {
	case "shop":
		return []driver.Trigger{
			{Name: "Keep History", Table: "orders"},
			{Name: "orders_audit", Table: "orders"},
			{Name: "stamp", Table: "orders"},
			{Name: "stamp", Table: "payments"},
		}, nil
	case "old":
		return nil, errors.New("permission denied for table pg_trigger")
	}
	return nil, nil
}

var errUnshown = errors.New("the server does not show this user how the trigger \"orders_audit\" of \"shop\" is created: connect as a user with the TRIGGER privilege on \"orders\"")

func (triggerConn) Trigger(_ context.Context, schema string, t driver.Trigger) (string, error) {
	if t.Name == "orders_audit" {
		return "", errUnshown
	}
	return `CREATE TRIGGER "` + t.Name + `" BEFORE UPDATE ON ` + schema + "." + t.Table + " FOR EACH ROW EXECUTE FUNCTION touch()", nil
}

func TestTriggersInTheSidebar(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("[connections.free]\nhost = \"h\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	shows := make(chan func(), 8)
	a := New(Options{
		Drivers:    map[string]driver.Driver{"postgres": connDriver{conn: triggerConn{}}},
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
	// The schemas, and then the tables and triggers of the first, which opens by itself.
	step(t)
	step(t)

	// Each case starts from the tree and the tabs the one before it left.
	t.Run("finds a trigger by its name in a folder that is closed", func(t *testing.T) {
		a.connections.search = "audit"
		tester.Frame()
		// The search reads the schemas that were not open.
		step(t)
		step(t)
		texts := tester.Texts()
		if !slices.Contains(texts, "orders_audit") || slices.Contains(texts, "orders") || slices.Contains(texts, "Keep History") {
			t.Errorf("the search shows %q", texts)
		}
		a.connections.search = ""
		tester.Frame()
	})
	t.Run("lists the folder of the triggers of a schema after that of its sequences", func(t *testing.T) {
		texts := tester.Texts()
		sequences, triggers := slices.Index(texts, "Sequences"), slices.Index(texts, "Triggers")
		if sequences < 0 || triggers < sequences {
			t.Errorf("the tree shows %q", texts)
		}
	})
	t.Run("keeps the triggers of a schema in a folder, closed until it is clicked", func(t *testing.T) {
		if !tester.HasText("Triggers") || tester.HasText("Keep History") {
			t.Errorf("the tree shows %q", tester.Texts())
		}
		click(t, "Triggers")
		if !tester.HasText("Keep History") {
			t.Errorf("the open folder shows %q", tester.Texts())
		}
	})
	t.Run("tells the triggers of one name apart by the table each is on", func(t *testing.T) {
		if !tester.HasText("stamp on orders") || !tester.HasText("stamp on payments") || tester.HasText("Keep History on orders") {
			t.Errorf("the tree shows %q", tester.Texts())
		}
	})
	t.Run("shows no folder in a schema without triggers", func(t *testing.T) {
		click(t, "shop")
		click(t, "bare")
		if !tester.HasText("orders") || tester.HasText("Triggers") {
			t.Errorf("the tree shows %q", tester.Texts())
		}
		click(t, "bare")
	})
	t.Run("lists the tables of a schema whose triggers cannot be read", func(t *testing.T) {
		click(t, "old")
		if !tester.HasText("orders") {
			t.Errorf("the tree shows %q", tester.Texts())
		}
	})
	t.Run("says in the folder why the triggers of a schema cannot be read", func(t *testing.T) {
		click(t, "Triggers")
		if !tester.HasText("permission denied for table pg_trigger") {
			t.Errorf("the tree shows %q", tester.Texts())
		}
		click(t, "old")
		click(t, "shop")
	})
	t.Run("opens a trigger as a query that holds how it is created", func(t *testing.T) {
		click(t, "stamp on payments")
		step(t)
		tb := a.tabs[a.active]
		want := `CREATE TRIGGER "stamp" BEFORE UPDATE ON shop.payments FOR EACH ROW EXECUTE FUNCTION touch()`
		if got := tb.pane.editor.Buffer.String(); tb.title != "stamp" || got != want {
			t.Errorf("the tab %q holds %q want %q", tb.title, got, want)
		}
	})
	t.Run("opens a trigger in a tab of its own when one of its name on another table is open", func(t *testing.T) {
		click(t, "stamp on orders")
		step(t)
		want := `CREATE TRIGGER "stamp" BEFORE UPDATE ON shop.orders FOR EACH ROW EXECUTE FUNCTION touch()`
		if got := a.tabs[a.active].pane.editor.Buffer.String(); len(a.tabs) != 2 || got != want {
			t.Errorf("got %d tabs, the one in front holding %q want %q", len(a.tabs), got, want)
		}
	})
	t.Run("comes back to the tab of a trigger that is open already", func(t *testing.T) {
		click(t, "stamp on payments")
		if len(a.tabs) != 2 || a.active != 0 {
			t.Errorf("got %d tabs with tab %d in front, want the first of 2", len(a.tabs), a.active)
		}
	})
	t.Run("opens a trigger whose name needs quoting with its own statement", func(t *testing.T) {
		click(t, "Keep History")
		step(t)
		tb := a.tabs[a.active]
		want := `CREATE TRIGGER "Keep History" BEFORE UPDATE ON shop.orders FOR EACH ROW EXECUTE FUNCTION touch()`
		if got := tb.pane.editor.Buffer.String(); tb.title != "Keep History" || got != want {
			t.Errorf("the tab %q holds %q want %q", tb.title, got, want)
		}
	})
	t.Run("says in the tab why a trigger cannot be shown", func(t *testing.T) {
		click(t, "orders_audit")
		step(t)
		if !tester.HasText(errUnshown.Error()) {
			t.Errorf("the tab shows %q", tester.Texts())
		}
	})
}
