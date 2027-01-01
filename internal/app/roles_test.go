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

// roleConn is a server of one schema with a table, a user that connects from anywhere and a role.
type roleConn struct {
	driver.Conn
	// fails is why the server lists no roles, or nil when it lists them.
	fails error
}

func (roleConn) Ping(context.Context) error                { return nil }
func (roleConn) Close() error                              { return nil }
func (roleConn) Schemas(context.Context) ([]string, error) { return []string{"shop"}, nil }
func (roleConn) Tables(context.Context, string) ([]driver.Table, error) {
	return []driver.Table{{Name: "orders"}}, nil
}
func (roleConn) Routines(context.Context, string) ([]driver.Routine, error) { return nil, nil }
func (roleConn) Sequences(context.Context, string) ([]string, error)        { return nil, nil }
func (roleConn) Triggers(context.Context, string) ([]driver.Trigger, error) { return nil, nil }
func (c roleConn) Roles(context.Context) ([]driver.Role, error) {
	if c.fails != nil {
		return nil, c.fails
	}
	return []driver.Role{{Name: "app", Host: "%"}, {Name: "reader"}}, nil
}

var errNoGrants = errors.New("there is no such grant defined for user reader")

func (roleConn) Grants(_ context.Context, r driver.Role) (string, error) {
	if r.Name == "reader" {
		return "", errNoGrants
	}
	return "GRANT SELECT ON shop.* TO " + r.Name + "@" + r.Host + ";\n", nil
}

func TestRolesInTheSidebar(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("[connections.free]\nhost = \"h\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// opened is the app with the connection open on conn, its first schema read, and what builds its window with what it reads next.
	opened := func(t *testing.T, conn driver.Conn) (a *App, tester *ui.Tester, step func(t *testing.T)) {
		t.Helper()
		shows := make(chan func(), 8)
		a = New(Options{
			Drivers:    map[string]driver.Driver{"postgres": connDriver{conn: conn}},
			ConfigPath: path,
			Update:     func(fn func()) { shows <- fn },
		})
		tester = ui.NewTester(a.View, 900, 600)
		step = func(t *testing.T) {
			t.Helper()
			select {
			case show := <-shows:
				show()
			case <-time.After(5 * time.Second):
				t.Fatal("the app read nothing")
			}
			tester.Frame()
		}
		tester.Frame()
		if err := tester.Click("free"); err != nil {
			t.Fatal(err)
		}
		tester.Frame()
		// The schemas and the roles, and then the tables of the first schema, which opens by itself.
		step(t)
		step(t)
		return a, tester, step
	}
	a, tester, step := opened(t, roleConn{})
	click := func(t *testing.T, label string) {
		t.Helper()
		if err := tester.Click(label); err != nil {
			t.Fatal(err)
		}
		tester.Frame()
	}

	// Each case starts from the tree and the tabs the one before it left.
	t.Run("keeps the roles of a server in a folder after its schemas, closed until it is clicked", func(t *testing.T) {
		texts := tester.Texts()
		if schema, folder := slices.Index(texts, "shop"), slices.Index(texts, "Roles"); schema < 0 || folder < schema || slices.Contains(texts, "reader") {
			t.Errorf("the tree shows %q", texts)
		}
	})
	t.Run("finds a role by its name in the folder that is closed", func(t *testing.T) {
		a.connections.search = "read"
		tester.Frame()
		tester.Frame()
		texts := tester.Texts()
		if !slices.Contains(texts, "reader") || slices.Contains(texts, "app") || slices.Contains(texts, "orders") {
			t.Errorf("the search shows %q", texts)
		}
		a.connections.search = ""
		tester.Frame()
	})
	t.Run("shows where a user connects from beside its name", func(t *testing.T) {
		click(t, "Roles")
		if !tester.HasText("app") || !tester.HasText("@%") {
			t.Errorf("the open folder shows %q", tester.Texts())
		}
	})
	t.Run("opens a role as a query that holds what it may do", func(t *testing.T) {
		click(t, "app@%")
		step(t)
		tb := a.tabs[a.active]
		if got, want := tb.pane.editor.Buffer.String(), "GRANT SELECT ON shop.* TO app@%;\n"; tb.title != "app@%" || got != want {
			t.Errorf("the tab %q holds %q want %q", tb.title, got, want)
		}
	})
	t.Run("comes back to the tab of a role that is open already", func(t *testing.T) {
		a.newQuery("free")
		click(t, "app@%")
		if len(a.tabs) != 2 || a.active != 0 {
			t.Errorf("got %d tabs with tab %d in front, want the first of 2", len(a.tabs), a.active)
		}
	})
	t.Run("says in the tab why what a role may do cannot be shown", func(t *testing.T) {
		click(t, "reader")
		step(t)
		if !tester.HasText(errNoGrants.Error()) {
			t.Errorf("the tab shows %q", tester.Texts())
		}
	})
	t.Run("tries again in a new tab when the role that could not be shown is clicked again", func(t *testing.T) {
		click(t, "reader")
		step(t)
		if len(a.tabs) != 4 {
			t.Errorf("got %d tabs want 4", len(a.tabs))
		}
	})
	t.Run("lists the schemas of a server whose roles cannot be read, and says why in the folder", func(t *testing.T) {
		_, tester, _ := opened(t, roleConn{fails: errors.New("permission denied for table pg_authid")})
		if err := tester.Click("Roles"); err != nil {
			t.Fatal(err)
		}
		tester.Frame()
		if !tester.HasText("orders") || !tester.HasText("permission denied for table pg_authid") {
			t.Errorf("the tree shows %q", tester.Texts())
		}
	})
	t.Run("shows no folder for a server without roles", func(t *testing.T) {
		_, tester, _ := opened(t, routineConn{})
		if !tester.HasText("orders") || tester.HasText("Roles") {
			t.Errorf("the tree shows %q", tester.Texts())
		}
	})
}
