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

// sequenceConn is a database of three schemas, each with a table: shop has sequences, bare has none, and old fails to list them.
// Of the sequences of shop, the user is not shown how invoice_numbers is created.
type sequenceConn struct{ driver.Conn }

func (sequenceConn) Ping(context.Context) error { return nil }
func (sequenceConn) Close() error               { return nil }
func (sequenceConn) Schemas(context.Context) ([]string, error) {
	return []string{"shop", "bare", "old"}, nil
}
func (sequenceConn) Roles(context.Context) ([]driver.Role, error) { return nil, nil }
func (sequenceConn) Tables(context.Context, string) ([]driver.Table, error) {
	return []driver.Table{{Name: "orders"}}, nil
}
func (sequenceConn) Routines(context.Context, string) ([]driver.Routine, error) { return nil, nil }
func (sequenceConn) Sequences(_ context.Context, schema string) ([]string, error) {
	switch schema {
	case "shop":
		return []string{"invoice_numbers", "orders_id_seq"}, nil
	case "old":
		return nil, errors.New("permission denied for table pg_class")
	}
	return nil, nil
}

func (sequenceConn) Triggers(context.Context, string) ([]driver.Trigger, error) { return nil, nil }

var errUnread = errors.New("the server does not show this user how the sequence \"invoice_numbers\" of \"shop\" is created: connect as a user who may read it")

func (sequenceConn) Sequence(_ context.Context, schema, name string) (string, error) {
	if name == "invoice_numbers" {
		return "", errUnread
	}
	return "CREATE SEQUENCE " + schema + "." + name + ";\nSELECT setval('" + schema + "." + name + "', 5000, true);", nil
}

func TestSequencesInTheSidebar(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("[connections.free]\nhost = \"h\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	shows := make(chan func(), 8)
	a := New(Options{
		Drivers:    map[string]driver.Driver{"postgres": connDriver{conn: sequenceConn{}}},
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
	// The schemas, and then the tables and sequences of the first, which opens by itself.
	step(t)
	step(t)

	// Each case starts from the tree and the tabs the one before it left.
	t.Run("finds a sequence by its name in a folder that is closed", func(t *testing.T) {
		a.connections.search = "invoice"
		tester.Frame()
		// The search reads the schemas that were not open.
		step(t)
		step(t)
		texts := tester.Texts()
		if !slices.Contains(texts, "invoice_numbers") || slices.Contains(texts, "orders") || slices.Contains(texts, "orders_id_seq") {
			t.Errorf("the search shows %q", texts)
		}
		a.connections.search = ""
		tester.Frame()
	})
	t.Run("keeps the sequences of a schema in a folder, closed until it is clicked", func(t *testing.T) {
		if !tester.HasText("Sequences") || tester.HasText("orders_id_seq") {
			t.Errorf("the tree shows %q", tester.Texts())
		}
		click(t, "Sequences")
		if !tester.HasText("orders_id_seq") {
			t.Errorf("the open folder shows %q", tester.Texts())
		}
	})
	t.Run("shows no folder in a schema without sequences", func(t *testing.T) {
		click(t, "shop")
		click(t, "bare")
		if !tester.HasText("orders") || tester.HasText("Sequences") {
			t.Errorf("the tree shows %q", tester.Texts())
		}
		click(t, "bare")
	})
	t.Run("lists the tables of a schema whose sequences cannot be read, and says why in the folder", func(t *testing.T) {
		click(t, "old")
		click(t, "Sequences")
		if !tester.HasText("orders") || !tester.HasText("permission denied for table pg_class") {
			t.Errorf("the tree shows %q", tester.Texts())
		}
		click(t, "old")
		click(t, "shop")
	})
	t.Run("opens a sequence as a query that holds how it is created and where it stands", func(t *testing.T) {
		click(t, "orders_id_seq")
		step(t)
		tb := a.tabs[a.active]
		want := "CREATE SEQUENCE shop.orders_id_seq;\nSELECT setval('shop.orders_id_seq', 5000, true);"
		if got := tb.pane.editor.Buffer.String(); tb.title != "orders_id_seq" || got != want {
			t.Errorf("the tab %q holds %q want %q", tb.title, got, want)
		}
	})
	t.Run("comes back to the tab of a sequence that is open already", func(t *testing.T) {
		a.newQuery("free")
		tester.Frame()
		click(t, "orders_id_seq")
		if len(a.tabs) != 2 || a.active != 0 {
			t.Errorf("got %d tabs with tab %d in front, want the first of 2", len(a.tabs), a.active)
		}
	})
	t.Run("says in the tab why a sequence cannot be shown", func(t *testing.T) {
		click(t, "invoice_numbers")
		step(t)
		if !tester.HasText(errUnread.Error()) {
			t.Errorf("the tab shows %q", tester.Texts())
		}
	})
}

// dumpingConn is a database whose program dumps a sequence by name, as a table.
type dumpingConn struct{ sequenceConn }

func (dumpingConn) Dumped(context.Context, string) ([]driver.Table, error) {
	return []driver.Table{{Name: "invoice_numbers"}, {Name: "orders"}}, nil
}

func TestTablesOfADump(t *testing.T) {
	for _, c := range []struct {
		name string
		conn driver.Conn
		want []driver.Table
	}{
		{
			name: "chooses from the tables of the schema",
			conn: sequenceConn{},
			want: []driver.Table{{Name: "orders"}},
		},
		{
			name: "chooses from the sequences too, where the database dumps one by name",
			conn: dumpingConn{},
			want: []driver.Table{{Name: "invoice_numbers"}, {Name: "orders"}},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := dumped(t.Context(), c.conn, "shop")
			if err != nil || !slices.Equal(got, c.want) {
				t.Errorf("got %v, %v want %v", got, err, c.want)
			}
		})
	}
}
