package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/locales"
)

// salesConn is a database of one schema, shop, that holds the table orders, the view active and the materialized view sales, and refreshes none of them.
type salesConn struct{ driver.Conn }

func (salesConn) Ping(context.Context) error                   { return nil }
func (salesConn) Close() error                                 { return nil }
func (salesConn) Schemas(context.Context) ([]string, error)    { return []string{"shop"}, nil }
func (salesConn) Roles(context.Context) ([]driver.Role, error) { return nil, nil }
func (salesConn) Tables(context.Context, string) ([]driver.Table, error) {
	return []driver.Table{
		{Name: "active", Kind: driver.KindView},
		{Name: "orders"},
		{Name: "sales", Kind: driver.KindMaterializedView},
	}, nil
}
func (salesConn) Routines(context.Context, string) ([]driver.Routine, error) { return nil, nil }
func (salesConn) Sequences(context.Context, string) ([]string, error)        { return nil, nil }
func (salesConn) Triggers(context.Context, string) ([]driver.Trigger, error) { return nil, nil }

// refreshingConn is salesConn in a database that refreshes its materialized views.
type refreshingConn struct {
	salesConn
	// asked gets the schema and name of each view a refresh starts on, and ended what each returned.
	asked chan string
	ended chan error
	// release gets what a refresh that runs is to return, which waits for it or for its context to end.
	release chan error
}

func newRefreshingConn() *refreshingConn {
	return &refreshingConn{asked: make(chan string, 1), ended: make(chan error, 8), release: make(chan error)}
}

// A session whose statement was canceled answers nothing more, so the tree gives it up.
func (c *refreshingConn) Ping(ctx context.Context) error { return ctx.Err() }

func (c *refreshingConn) Refresh(ctx context.Context, schema, name string) (err error) {
	c.asked <- schema + "." + name
	select {
	case err = <-c.release:
	case <-ctx.Done():
		err = ctx.Err()
	}
	c.ended <- err
	return err
}

// countingDriver sends to opens each time a session is opened.
type countingDriver struct {
	connDriver
	opens chan struct{}
}

func (d countingDriver) Open(ctx context.Context, conf driver.Config) (driver.Conn, error) {
	d.opens <- struct{}{}
	return d.connDriver.Open(ctx, conf)
}

// salesTree is the window of an app that has one connection, free, open over conn with the tables of its schema read.
// conf is what the config file says of the connection after its host, and step shows what the app read next off the UI thread.
func salesTree(t *testing.T, conf string, conn driver.Conn) (tester *ui.Tester, step func(t *testing.T)) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("[connections.free]\nhost = \"h\"\n"+conf), 0o600); err != nil {
		t.Fatal(err)
	}
	shows := make(chan func(), 8)
	a := New(Options{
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
	// The schemas, and then the tables of the first, which opens by itself.
	step(t)
	step(t)
	return tester, step
}

// menuOf opens the menu of the row of the tree that shows name, and returns its items.
func menuOf(t *testing.T, tester *ui.Tester, name string) []string {
	t.Helper()
	if err := tester.RightClick(name); err != nil {
		t.Fatal(err)
	}
	return tester.Menu()
}

// refreshSales chooses the item that refreshes sales, and waits for the database to be asked.
func refreshSales(t *testing.T, tester *ui.Tester, conn *refreshingConn) string {
	t.Helper()
	menuOf(t, tester, "sales")
	if err := tester.ChooseMenuItem(locales.SidebarRefreshMaterializedView()); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	select {
	case asked := <-conn.asked:
		return asked
	case <-time.After(5 * time.Second):
		t.Fatal("the database was not asked to refresh")
		return ""
	}
}

func TestRefreshingAMaterializedView(t *testing.T) {
	item := locales.SidebarRefreshMaterializedView()

	t.Run("offers to refresh a materialized view in its menu", func(t *testing.T) {
		tester, _ := salesTree(t, "", newRefreshingConn())
		if menu := menuOf(t, tester, "sales"); !slices.Contains(menu, item) {
			t.Errorf("the menu holds %q", menu)
		}
	})
	t.Run("does not offer to refresh a table", func(t *testing.T) {
		tester, _ := salesTree(t, "", newRefreshingConn())
		if menu := menuOf(t, tester, "orders"); slices.Contains(menu, item) {
			t.Errorf("the menu holds %q", menu)
		}
	})
	t.Run("does not offer to refresh a view that is not materialized", func(t *testing.T) {
		tester, _ := salesTree(t, "", newRefreshingConn())
		if menu := menuOf(t, tester, "active"); slices.Contains(menu, item) {
			t.Errorf("the menu holds %q", menu)
		}
	})
	t.Run("does not offer to refresh in a database that refreshes no view", func(t *testing.T) {
		tester, _ := salesTree(t, "", salesConn{})
		if menu := menuOf(t, tester, "sales"); slices.Contains(menu, item) {
			t.Errorf("the menu holds %q", menu)
		}
	})
	t.Run("shows the item disabled on a read-only connection", func(t *testing.T) {
		tester, _ := salesTree(t, "readonly = true\n", newRefreshingConn())
		if menu := menuOf(t, tester, "sales"); !slices.Contains(menu, item) {
			t.Fatalf("the menu holds %q", menu)
		}
		if tester.ChooseMenuItem(item) == nil {
			t.Error("the item was chosen")
		}
	})
	t.Run("asks the database to refresh the view of the schema it is in", func(t *testing.T) {
		conn := newRefreshingConn()
		tester, _ := salesTree(t, "", conn)
		if got := refreshSales(t, tester, conn); got != "shop.sales" {
			t.Errorf("got %q want %q", got, "shop.sales")
		}
		conn.release <- nil
	})
	t.Run("shows the view as busy until the database has refreshed it", func(t *testing.T) {
		conn := newRefreshingConn()
		tester, step := salesTree(t, "", conn)
		refreshSales(t, tester, conn)
		busy := locales.SidebarRefreshing("sales")
		if _, ok := tester.Find(busy); !ok {
			t.Errorf("the row of the view does not say it is busy: the tree shows %q", tester.Texts())
		}
		conn.release <- nil
		step(t)
		if _, ok := tester.Find(busy); ok {
			t.Error("the row of the view still says it is busy")
		}
	})
	t.Run("shows the item disabled while the view is being refreshed", func(t *testing.T) {
		conn := newRefreshingConn()
		tester, _ := salesTree(t, "", conn)
		refreshSales(t, tester, conn)
		if menu := menuOf(t, tester, "sales"); !slices.Contains(menu, item) {
			t.Fatalf("the menu holds %q", menu)
		}
		if tester.ChooseMenuItem(item) == nil {
			t.Error("the item was chosen")
		}
		conn.release <- nil
	})
	t.Run("says under the view what the database reported when the refresh fails", func(t *testing.T) {
		conn := newRefreshingConn()
		tester, step := salesTree(t, "", conn)
		refreshSales(t, tester, conn)
		conn.release <- &driver.Error{Message: `relation "orders" does not exist`}
		step(t)
		if !tester.HasText(`relation "orders" does not exist`) {
			t.Errorf("the tree shows %q", tester.Texts())
		}
	})
	t.Run("keeps the tree as it was when the refresh fails", func(t *testing.T) {
		conn := newRefreshingConn()
		tester, step := salesTree(t, "", conn)
		refreshSales(t, tester, conn)
		conn.release <- &driver.Error{Message: `relation "orders" does not exist`}
		step(t)
		texts := tester.Texts()
		for _, name := range []string{"shop", "active", "orders", "sales"} {
			if !slices.Contains(texts, name) {
				t.Errorf("the tree shows %q, without %q", texts, name)
			}
		}
	})
	t.Run("keeps the error when the tree is read again", func(t *testing.T) {
		conn := newRefreshingConn()
		tester, step := salesTree(t, "", conn)
		refreshSales(t, tester, conn)
		conn.release <- &driver.Error{Message: `relation "orders" does not exist`}
		step(t)
		menuOf(t, tester, "free")
		if err := tester.ChooseMenuItem(locales.SidebarRefresh()); err != nil {
			t.Fatal(err)
		}
		tester.Frame()
		// The schemas, and then the tables of the one that is open.
		step(t)
		step(t)
		if !tester.HasText(`relation "orders" does not exist`) {
			t.Errorf("the tree shows %q", tester.Texts())
		}
	})
	t.Run("takes the error away once the view is refreshed", func(t *testing.T) {
		conn := newRefreshingConn()
		tester, step := salesTree(t, "", conn)
		refreshSales(t, tester, conn)
		conn.release <- &driver.Error{Message: `relation "orders" does not exist`}
		step(t)
		refreshSales(t, tester, conn)
		conn.release <- nil
		step(t)
		if tester.HasText(`relation "orders" does not exist`) {
			t.Errorf("the tree shows %q", tester.Texts())
		}
	})
	t.Run("does not connect again for what waited behind a refresh when the connection is disconnected", func(t *testing.T) {
		conn := newRefreshingConn()
		path := filepath.Join(t.TempDir(), "config.toml")
		if err := os.WriteFile(path, []byte("[connections.free]\nhost = \"h\"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		shows := make(chan func(), 8)
		opens := make(chan struct{}, 8)
		a := New(Options{
			Drivers:    map[string]driver.Driver{"postgres": countingDriver{connDriver{conn: conn}, opens}},
			ConfigPath: path,
			Update:     func(fn func()) { shows <- fn },
		})
		tester := ui.NewTester(a.View, 900, 600)
		tester.Frame()
		if err := tester.Click("free"); err != nil {
			t.Fatal(err)
		}
		tester.Frame()
		for range 2 {
			(<-shows)()
			tester.Frame()
		}
		refreshSales(t, tester, conn)
		// The tree is read again, which waits for the refresh.
		menuOf(t, tester, "free")
		if err := tester.ChooseMenuItem(locales.SidebarRefresh()); err != nil {
			t.Fatal(err)
		}
		tester.Frame()
		menuOf(t, tester, "free")
		if err := tester.ChooseMenuItem(locales.SidebarDisconnect()); err != nil {
			t.Fatal(err)
		}
		tester.Frame()
		// The refresh and the reading that waited behind it both end.
		for range 2 {
			select {
			case <-shows:
			case <-time.After(5 * time.Second):
				t.Fatal("what ran in the tree did not end")
			}
		}
		if got := len(opens); got != 1 {
			t.Errorf("the connection was opened %d times, want 1", got)
		}
	})
	t.Run("stops a refresh that runs when the connection is disconnected", func(t *testing.T) {
		conn := newRefreshingConn()
		tester, _ := salesTree(t, "", conn)
		refreshSales(t, tester, conn)
		menuOf(t, tester, "free")
		if err := tester.ChooseMenuItem(locales.SidebarDisconnect()); err != nil {
			t.Fatal(err)
		}
		tester.Frame()
		select {
		case err := <-conn.ended:
			if err != context.Canceled {
				t.Errorf("the refresh ended with %v want %v", err, context.Canceled)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("the refresh still runs")
		}
	})
}
