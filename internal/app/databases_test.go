package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/config"
	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/internal/tools"
	"github.com/v420v/pixelrow/locales"
)

// server is a server of several databases, as one of PostgreSQL is: a session reads the database it was opened on, and lists the others.
// Each database has one schema, named after it, which holds the table orders and a table of the database's own name.
type server struct {
	// mu guards the fields, which the sessions write off the UI thread.
	mu sync.Mutex
	// databases are sorted by name, and refuses holds why a session on one of them cannot be opened.
	databases []string
	refuses   map[string]error
	// opens holds the config of each session opened, closed the database of each one closed, and asked what each was asked, as "database: question".
	opens  []driver.Config
	closed []string
	asked  []string
}

func newServer(databases ...string) *server { return &server{databases: databases} }

// opened returns the databases sessions were opened on, each once, sorted.
func (s *server) opened() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var names []string
	for _, cfg := range s.opens {
		if !slices.Contains(names, cfg.Database) {
			names = append(names, cfg.Database)
		}
	}
	slices.Sort(names)
	return names
}

func (s *server) heard(question string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Contains(s.asked, question)
}

func (s *server) note(database, question string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.asked = append(s.asked, database+": "+question)
}

// serverDriver opens the sessions of server, and has a password file that keeps a password of its own for each database.
type serverDriver struct {
	testDriver
	server *server
}

func (d serverDriver) Open(_ context.Context, cfg driver.Config) (driver.Conn, error) {
	s := d.server
	s.mu.Lock()
	defer s.mu.Unlock()
	s.opens = append(s.opens, cfg)
	if err := s.refuses[cfg.Database]; err != nil {
		return nil, err
	}
	return &serverConn{server: s, database: cfg.Database}, nil
}

func (serverDriver) FilePassword(cfg driver.Config, _ string) (string, string, error) {
	return "the password of " + cfg.Database, passwordFile, nil
}

type serverConn struct {
	driver.Conn
	server   *server
	database string
}

func (c *serverConn) Ping(context.Context) error { return nil }

func (c *serverConn) Close() error {
	c.server.mu.Lock()
	defer c.server.mu.Unlock()
	c.server.closed = append(c.server.closed, c.database)
	return nil
}

func (c *serverConn) OtherDatabases(context.Context) ([]string, error) {
	c.server.mu.Lock()
	defer c.server.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(c.server.databases), func(name string) bool { return name == c.database }), nil
}

func (c *serverConn) Schemas(context.Context) ([]string, error) {
	c.server.note(c.database, "schemas")
	return []string{"in_" + c.database}, nil
}

func (c *serverConn) Tables(context.Context, string) ([]driver.Table, error) {
	return []driver.Table{{Name: c.database + "_only"}, {Name: "orders"}}, nil
}
func (*serverConn) Routines(context.Context, string) ([]driver.Routine, error) { return nil, nil }
func (*serverConn) Sequences(context.Context, string) ([]string, error)        { return nil, nil }
func (*serverConn) Triggers(context.Context, string) ([]driver.Trigger, error) { return nil, nil }
func (*serverConn) Roles(context.Context) ([]driver.Role, error)               { return nil, nil }

func (c *serverConn) Describe(_ context.Context, schema, table string) (*driver.TableInfo, error) {
	c.server.note(c.database, "describe "+schema+"."+table)
	return &driver.TableInfo{Columns: []driver.ColumnInfo{{Name: "kept_in", PrimaryKey: true}}}, nil
}

func (c *serverConn) References(_ context.Context, schema, table string) ([]driver.Reference, error) {
	c.server.note(c.database, "references "+schema+"."+table)
	return nil, nil
}

func (c *serverConn) Diagram(_ context.Context, schema string) (*driver.SchemaDiagram, error) {
	c.server.note(c.database, "diagram "+schema)
	return &driver.SchemaDiagram{}, nil
}

func (c *serverConn) Catalog(_ context.Context, schema string) ([]driver.CatalogTable, error) {
	c.server.note(c.database, "catalog "+schema)
	return nil, nil
}

// Query answers whatever it is asked with one row, which holds the name of the database of the session.
func (c *serverConn) Query(_ context.Context, sql string) (driver.Results, error) {
	c.server.note(c.database, sql)
	return &serverRows{database: c.database}, nil
}

type serverRows struct {
	driver.Results
	database string
	// set and row count the calls of NextResultSet and Next.
	set, row int
}

func (r *serverRows) NextResultSet() bool      { r.set++; return r.set == 1 }
func (r *serverRows) Columns() []driver.Column { return columns("kept_in") }
func (r *serverRows) Next() bool               { r.row++; return r.row == 1 }
func (r *serverRows) Row() []driver.Value      { return []driver.Value{text(r.database)} }
func (r *serverRows) Command() string          { return "SELECT 1" }
func (r *serverRows) RowsAffected() int64      { return 0 }
func (r *serverRows) Err() error               { return nil }
func (r *serverRows) Close() error             { return nil }

// serverConf has a connection to the database shop of a server, and one to the same database that takes no writes.
const serverConf = `[connections.main]
host = "h"
database = "shop"

[connections.locked]
host = "h"
database = "shop"
readonly = true
`

// serverWindow is the window of an app whose connections are those of serverConf, or of the config it was started with.
type serverWindow struct {
	a      *App
	tester *ui.Tester
	server *server
	shows  chan func()
}

// start starts an app on conf and the tabs kept in the file at tabs, which is "" for none, with the connections of kind postgres on s.
func (s *server) start(t *testing.T, conf, tabs string, drivers map[string]driver.Driver) *serverWindow {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte(conf), 0o600); err != nil {
		t.Fatal(err)
	}
	if drivers == nil {
		drivers = map[string]driver.Driver{"postgres": serverDriver{server: s}}
	}
	w := &serverWindow{server: s, shows: make(chan func(), 64)}
	w.a = New(Options{
		Drivers:    drivers,
		ConfigPath: path,
		TabsPath:   tabs,
		Update:     func(fn func()) { w.shows <- fn },
		ChooseFile: func() (string, error) { return path, nil },
		SaveFile:   func(name string) (string, error) { return filepath.Join(filepath.Dir(path), name), nil },
	})
	w.tester = ui.NewTester(w.a.View, 900, 700)
	w.tester.Frame()
	return w
}

// until shows what the app reads off the UI thread, until done says that the window has what the case waits for.
func (w *serverWindow) until(t *testing.T, what string, done func() bool) {
	t.Helper()
	for !done() {
		select {
		case show := <-w.shows:
			show()
		case <-time.After(5 * time.Second):
			t.Fatalf("the window never got to %s: it shows %q", what, w.tester.Texts())
		}
		w.tester.Frame()
	}
}

// quiet fails when the app is about to show something it read, which it was not asked to read.
func (w *serverWindow) quiet(t *testing.T) {
	t.Helper()
	select {
	case <-w.shows:
		t.Error("the app read something on its own")
	case <-time.After(100 * time.Millisecond):
	}
}

func (w *serverWindow) has(text string) bool { return slices.Contains(w.tester.Texts(), text) }

func (w *serverWindow) click(t *testing.T, label string) {
	t.Helper()
	if err := w.tester.Click(label); err != nil {
		t.Fatal(err)
	}
	w.tester.Frame()
}

// choose chooses item in the menu of the row of the tree that shows label.
func (w *serverWindow) choose(t *testing.T, label, item string) {
	t.Helper()
	menuOf(t, w.tester, label)
	if err := w.tester.ChooseMenuItem(item); err != nil {
		t.Fatal(err)
	}
	w.tester.Frame()
}

// connect opens the connection named name in the tree, and waits for the tables of its schema.
func (w *serverWindow) connect(t *testing.T, name string) {
	t.Helper()
	w.click(t, name)
	w.until(t, "the tables of shop", func() bool { return w.has("shop_only") })
}

// unfold opens the folder of the other databases, and the database named name in it, and waits for its tables.
func (w *serverWindow) unfold(t *testing.T, name string) {
	t.Helper()
	w.click(t, locales.SidebarOtherDatabases())
	w.click(t, name)
	w.until(t, "the tables of "+name, func() bool { return w.has(name + "_only") })
}

// connected starts an app on serverConf with main open in the tree.
func (s *server) connected(t *testing.T) *serverWindow {
	t.Helper()
	w := s.start(t, serverConf, "", nil)
	w.connect(t, "main")
	return w
}

// shown returns the tab in front once its pane shows what it read.
func (w *serverWindow) shown(t *testing.T) *tab {
	t.Helper()
	tb := w.a.tabs[w.a.active]
	w.until(t, "the rows of "+tb.title, func() bool { return tb.pane.result != nil && !tb.pane.busy() })
	return tb
}

// keptIn is the one value of the one row a pane read, which is the name of the database that answered.
func keptIn(tb *tab) string {
	r := tb.pane.result
	if r == nil || len(r.rows) != 1 {
		return ""
	}
	return r.rows[0][0].Text
}

func TestOtherDatabases(t *testing.T) {
	folder := locales.SidebarOtherDatabases()

	t.Run("in the tree", func(t *testing.T) {
		t.Run("lists the other databases of a server in a folder after its schemas, which is folded", func(t *testing.T) {
			w := newServer("archive", "reports", "shop").connected(t)
			texts := w.tester.Texts()
			if schema, at := slices.Index(texts, "in_shop"), slices.Index(texts, folder); schema < 0 || at < schema || w.has("archive") {
				t.Errorf("the tree shows %q", texts)
			}
		})
		t.Run("shows in the folder the databases of the server by name, without the connection's own", func(t *testing.T) {
			w := newServer("archive", "reports", "shop").connected(t)
			w.click(t, folder)
			texts := w.tester.Texts()
			// A row of the tree is there as its label and as its text.
			var got []string
			for _, text := range texts[slices.Index(texts, folder)+1:] {
				if slices.Contains(w.server.databases, text) {
					got = append(got, text)
				}
			}
			if want := []string{"archive", "reports"}; !slices.Equal(slices.Compact(got), want) {
				t.Errorf("the folder shows the databases %q, want %q", got, want)
			}
		})
		t.Run("connects to no other database as the tree of a connection is read", func(t *testing.T) {
			w := newServer("archive", "shop").connected(t)
			w.click(t, folder)
			w.quiet(t)
			if got, want := w.server.opened(), []string{"shop"}; !slices.Equal(got, want) {
				t.Errorf("sessions were opened on %q, want %q", got, want)
			}
		})
		t.Run("finds another database by its name without connecting to it", func(t *testing.T) {
			w := newServer("archive", "reports", "shop").connected(t)
			w.a.connections.search = "arch"
			w.tester.Frame()
			w.tester.Frame()
			w.quiet(t)
			if !w.has("archive") || w.has("reports") {
				t.Errorf("the search shows %q", w.tester.Texts())
			}
			if got, want := w.server.opened(), []string{"shop"}; !slices.Equal(got, want) {
				t.Errorf("sessions were opened on %q, want %q", got, want)
			}
		})
		t.Run("lists the schemas and the tables of a database once the user opens it", func(t *testing.T) {
			w := newServer("archive", "shop").connected(t)
			w.unfold(t, "archive")
			if !w.has("in_archive") || !w.has("archive_only") {
				t.Errorf("the tree shows %q", w.tester.Texts())
			}
		})
		t.Run("finds a table of a database that is open", func(t *testing.T) {
			w := newServer("archive", "shop").connected(t)
			w.unfold(t, "archive")
			w.a.connections.search = "archive_on"
			w.tester.Frame()
			w.tester.Frame()
			if !w.has("archive_only") || w.has("shop_only") {
				t.Errorf("the search shows %q", w.tester.Texts())
			}
		})
		t.Run("says under a database why it refused the session, and keeps the schemas of the connection", func(t *testing.T) {
			s := newServer("archive", "shop")
			s.refuses = map[string]error{"archive": &driver.Error{Message: `permission denied for database "archive"`}}
			w := s.connected(t)
			w.click(t, folder)
			w.click(t, "archive")
			w.until(t, "the error of archive", func() bool { return w.tester.HasText("permission denied") })
			if !w.has("in_shop") || !w.has("shop_only") {
				t.Errorf("the tree shows %q", w.tester.Texts())
			}
		})
		t.Run("shows no folder for a server with no other database", func(t *testing.T) {
			w := newServer("shop").connected(t)
			if w.has(folder) {
				t.Errorf("the tree shows %q", w.tester.Texts())
			}
		})
		t.Run("shows no folder for a database whose session reads all there is, as one of MySQL does", func(t *testing.T) {
			tester, _ := salesTree(t, "", salesConn{})
			if !tester.HasText("orders") || tester.HasText(folder) {
				t.Errorf("the tree shows %q", tester.Texts())
			}
		})
		t.Run("closes the sessions of the other databases when the connection is disconnected", func(t *testing.T) {
			w := newServer("archive", "shop").connected(t)
			w.unfold(t, "archive")
			w.choose(t, "main", locales.SidebarDisconnect())
			closed := func() bool {
				w.server.mu.Lock()
				defer w.server.mu.Unlock()
				return slices.Contains(w.server.closed, "archive") && slices.Contains(w.server.closed, "shop")
			}
			for deadline := time.Now().Add(5 * time.Second); !closed(); time.Sleep(time.Millisecond) {
				if time.Now().After(deadline) {
					t.Fatalf("the sessions closed are those of %q", w.server.closed)
				}
			}
		})
		t.Run("reads the names of the databases again when the connection is refreshed", func(t *testing.T) {
			w := newServer("archive", "shop").connected(t)
			w.click(t, folder)
			w.server.mu.Lock()
			w.server.databases = []string{"archive", "shop", "staging"}
			w.server.mu.Unlock()
			w.choose(t, "main", locales.SidebarRefresh())
			w.until(t, "the database made since", func() bool { return w.has("staging") })
		})
		t.Run("reads the schemas of a database again when it is refreshed from its menu", func(t *testing.T) {
			w := newServer("archive", "shop").connected(t)
			w.unfold(t, "archive")
			asked := func() int {
				w.server.mu.Lock()
				defer w.server.mu.Unlock()
				return len(slices.DeleteFunc(slices.Clone(w.server.asked), func(q string) bool { return q != "archive: schemas" }))
			}
			before := asked()
			w.choose(t, "archive", locales.SidebarRefresh())
			w.until(t, "the schemas of archive read again", func() bool { return asked() > before })
		})
		t.Run("selects a table of one name in two databases where it was clicked alone", func(t *testing.T) {
			w := newServer("archive", "shop").connected(t)
			w.unfold(t, "archive")
			// The schema of shop is folded, which leaves the orders of archive as the one to click.
			w.click(t, "in_shop")
			w.click(t, "orders")
			if got, want := w.a.connections.selectedTable, "main\x00\x00\x00archive\x00in_archive\x00orders"; got != want {
				t.Errorf("the tree selects %q, want %q", got, want)
			}
		})
	})

	t.Run("in the tabs", func(t *testing.T) {
		// both opens the orders of shop, and then those of archive, from the tree.
		both := func(t *testing.T) (w *serverWindow, shop, archive *tab) {
			t.Helper()
			w = newServer("archive", "shop").connected(t)
			w.click(t, "orders")
			shop = w.shown(t)
			w.unfold(t, "archive")
			w.click(t, "in_shop")
			w.click(t, "orders")
			return w, shop, w.shown(t)
		}
		t.Run("shows the rows of a table of another database, read on a session of that database", func(t *testing.T) {
			_, _, archive := both(t)
			if got := keptIn(archive); got != "archive" {
				t.Errorf("the rows are those of %q, want those of archive", got)
			}
		})
		t.Run("opens a table of one name in the connection's database and in another in two tabs, each with its own rows", func(t *testing.T) {
			w, shop, archive := both(t)
			if len(w.a.tabs) != 2 || keptIn(shop) != "shop" || keptIn(archive) != "archive" {
				t.Errorf("got %d tabs, with the rows of %q and of %q", len(w.a.tabs), keptIn(shop), keptIn(archive))
			}
		})
		t.Run("comes back to the tab a table of another database has already", func(t *testing.T) {
			w, _, archive := both(t)
			w.click(t, "orders")
			if len(w.a.tabs) != 2 || w.a.tabs[w.a.active] != archive {
				t.Errorf("got %d tabs, and the one in front is on %q", len(w.a.tabs), w.a.tabs[w.a.active].database)
			}
		})
		t.Run("names the database of each tab in the address of its toolbar", func(t *testing.T) {
			w, shop, archive := both(t)
			w.tester.Frame()
			if shop.pane.Address != "h/shop" || archive.pane.Address != "h/archive" {
				t.Errorf("the toolbars say %q and %q", shop.pane.Address, archive.pane.Address)
			}
			if !w.tester.HasText("h/archive") {
				t.Errorf("the window shows %q", w.tester.Texts())
			}
		})
		t.Run("runs the statements of a query opened from the menu of a database on that database", func(t *testing.T) {
			w := newServer("archive", "shop").connected(t)
			w.click(t, folder)
			w.choose(t, "archive", locales.SidebarNewQuery())
			tb := w.a.tabs[w.a.active]
			tb.pane.SetText("SELECT current_database()")
			tb.pane.run()
			w.shown(t)
			if got := keptIn(tb); got != "archive" || !w.server.heard("archive: SELECT current_database()") {
				t.Errorf("the statement ran on %q: the server was asked %q", got, w.server.asked)
			}
		})
		t.Run("reads from the database of the tab", func(t *testing.T) {
			tests := []struct {
				name string
				// read reads what the view of a tab on archive shows, as the view does off the UI thread.
				read func(a *App, tb *tab)
				want string
			}{
				{
					name: "the structure of its table",
					read: func(_ *App, tb *tab) { tb.structure.describe() },
					want: "archive: describe in_archive.orders",
				},
				{
					name: "the relations of its table",
					read: func(_ *App, tb *tab) { tb.relations.read() },
					want: "archive: references in_archive.orders",
				},
				{
					name: "the tables its editor completes",
					read: func(a *App, tb *tab) { a.catalog(tb.conn, tb.database).read("in_archive") },
					want: "archive: catalog in_archive",
				},
				{
					name: "the diagram of a schema, opened from the menu of the schema",
					read: func(a *App, _ *tab) { a.tabs[a.active].diagram.read() },
					want: "archive: diagram in_archive",
				},
			}
			for _, tt := range tests {
				t.Run(tt.name, func(t *testing.T) {
					w, _, archive := both(t)
					w.choose(t, "in_archive", locales.SidebarDiagram())
					tt.read(w.a, archive)
					if !w.server.heard(tt.want) || w.server.heard(strings.Replace(tt.want, "archive: ", "shop: ", 1)) {
						t.Errorf("the server was asked %q, want %q", w.server.asked, tt.want)
					}
				})
			}
		})
		t.Run("keeps one history of queries for the connection, whichever database a tab is on", func(t *testing.T) {
			w := newServer("archive", "shop").connected(t)
			w.a.queryOn("main", "")
			w.a.queryOn("main", "archive")
			if w.a.tabs[0].pane.history != w.a.tabs[1].pane.history {
				t.Error("the two tabs keep a history each")
			}
		})
		t.Run("closes the session of a tab on another database when the connection is disconnected", func(t *testing.T) {
			w, _, archive := both(t)
			w.choose(t, "main", locales.SidebarDisconnect())
			if archive.pane.conn != nil {
				t.Error("the tab still has its session")
			}
		})
	})

	t.Run("on a read-only connection", func(t *testing.T) {
		t.Run("opens the sessions of another database read-only, in the tree and in a tab", func(t *testing.T) {
			w := newServer("archive", "shop").start(t, serverConf, "", nil)
			w.connect(t, "locked")
			w.unfold(t, "archive")
			w.click(t, "in_shop")
			w.click(t, "orders")
			tb := w.shown(t)
			w.server.mu.Lock()
			defer w.server.mu.Unlock()
			n := 0
			for _, cfg := range w.server.opens {
				if cfg.Database != "archive" {
					continue
				}
				n++
				if !cfg.ReadOnly {
					t.Errorf("a session on archive was opened to write: %+v", cfg)
				}
			}
			if n < 2 || !tb.pane.ReadOnly {
				t.Errorf("%d sessions were opened on archive, want that of the tree and that of the tab, and the pane is read-only: %v", n, tb.pane.ReadOnly)
			}
		})
		t.Run("runs no SQL file on another database", func(t *testing.T) {
			w := newServer("archive", "shop").start(t, serverConf, "", nil)
			w.connect(t, "locked")
			w.click(t, folder)
			menuOf(t, w.tester, "archive")
			if w.tester.ChooseMenuItem(locales.SidebarRunFile()) == nil {
				t.Error("the menu of the database runs a file")
			}
			w.tester.CloseMenu()
			// The program would write whatever the sessions of the app refuse.
			w.a.fileRunner.ask("locked", "archive")
			if w.a.fileRunner.asking {
				t.Error("the app asks how to run a file on a connection that takes no writes")
			}
		})
	})

	t.Run("through an SSH tunnel", func(t *testing.T) {
		const tunneled = "[connections.main]\nhost = \"db.internal\"\ndatabase = \"shop\"\nssh = \"bastion.example.com\"\n"
		// opened is an app whose tunnels are made here in place of ssh, with how many were opened and how many of them closed.
		opened := func(t *testing.T) (w *serverWindow, opens, closes *atomic.Int64) {
			t.Helper()
			w = newServer("archive", "shop").start(t, tunneled, "", nil)
			opens, closes = new(atomic.Int64), new(atomic.Int64)
			w.a.connections.tunnel = func(context.Context, config.Connection) (passage, int, error) {
				opens.Add(1)
				return fakePassage{closes: closes}, 6000, nil
			}
			return w, opens, closes
		}
		t.Run("opens the session of another database through the tunnel of the connection", func(t *testing.T) {
			w, _, _ := opened(t)
			if _, err := w.a.connections.dial(t.Context(), "main", "archive"); err != nil {
				t.Fatal(err)
			}
			got := w.server.opens[0]
			if got.Host != "127.0.0.1" || got.Port != 6000 || got.Database != "archive" || got.ServerName != "db.internal" {
				t.Errorf("the session was opened with %+v", got)
			}
		})
		t.Run("leaves the tunnel open, with the sessions through it, when a session on another database opens", func(t *testing.T) {
			w, opens, closes := opened(t)
			// The password file of the server keeps another password for each database, which the tunnel is not asked with.
			for _, database := range []string{"", "archive", "", "reports"} {
				if _, err := w.a.connections.dial(t.Context(), "main", database); err != nil {
					t.Fatal(err)
				}
			}
			if opens.Load() != 1 || closes.Load() != 0 {
				t.Errorf("the tunnel was opened %d times and closed %d times, want once and never", opens.Load(), closes.Load())
			}
		})
		t.Run("gives each session the password its file keeps for the database of the session", func(t *testing.T) {
			w, _, _ := opened(t)
			if _, err := w.a.connections.dial(t.Context(), "main", "archive"); err != nil {
				t.Fatal(err)
			}
			if got, want := w.server.opens[0].Password, "the password of archive"; got != want {
				t.Errorf("got the password %q, want %q", got, want)
			}
		})
		t.Run("starts the program of a dump of another database at the end of the same tunnel", func(t *testing.T) {
			w, opens, _ := opened(t)
			if _, err := w.a.connections.dial(t.Context(), "main", ""); err != nil {
				t.Fatal(err)
			}
			conf, _ := w.a.connections.conf("main")
			o := target(conf, "archive")
			if err := w.a.connections.reach(t.Context(), conf, &o); err != nil {
				t.Fatal(err)
			}
			if o.Host != "127.0.0.1" || o.Port != 6000 || o.Database != "archive" || opens.Load() != 1 {
				t.Errorf("the program is aimed at %+v, through %d tunnels", o, opens.Load())
			}
		})
	})

	t.Run("in the programs", func(t *testing.T) {
		// dumpedFrom opens the dialog of a dump from the menu of the row that shows label under archive, starts it, and returns what the program was given.
		dumpedFrom := func(t *testing.T, label, item string) tools.DumpOptions {
			t.Helper()
			w := newServer("archive", "shop").connected(t)
			w.unfold(t, "archive")
			var got tools.DumpOptions
			w.a.dumper.run = func(_ *tools.Dumper, _ context.Context, _, _ string, o tools.DumpOptions, _ *atomic.Int64) (int64, error) {
				got = o
				return 0, nil
			}
			w.choose(t, label, item)
			f := w.a.dumper.form
			if f == nil {
				t.Fatal("no dialog asks how to dump")
			}
			w.until(t, "the tables to choose from", func() bool { return !f.loading })
			// Any file that exists stands for the program, which the fake run never starts.
			f.program = w.a.connections.path
			w.a.dumper.start()
			w.until(t, "the end of the dump", func() bool { return w.a.jobs.running == nil })
			return got
		}
		t.Run("dumps a table of another database from that database", func(t *testing.T) {
			got := dumpedFrom(t, "archive_only", locales.SidebarDumpTable())
			if got.Database != "archive" || got.Schema != "in_archive" || !slices.Equal(got.Tables, []string{"archive_only"}) {
				t.Errorf("the program was given %+v", got)
			}
		})
		t.Run("dumps a schema of another database from that database", func(t *testing.T) {
			got := dumpedFrom(t, "in_archive", locales.SidebarDumpSchema())
			if got.Database != "archive" || got.Schema != "in_archive" || got.Tables != nil {
				t.Errorf("the program was given %+v", got)
			}
		})
		t.Run("runs a SQL file chosen from the menu of a database on that database", func(t *testing.T) {
			w := newServer("archive", "shop").connected(t)
			w.click(t, folder)
			chosen(t, w.a, "fix.sql", "SELECT 1;\n")
			_, options := ranWith(w.a)
			w.choose(t, "archive", locales.SidebarRunFile())
			if !w.a.fileRunner.asking {
				t.Fatal("no dialog asks how to run the file")
			}
			w.a.fileRunner.form.program = w.a.connections.path
			w.a.fileRunner.start()
			w.until(t, "the end of the file", func() bool { return w.a.jobs.running == nil })
			if options.Database != "archive" {
				t.Errorf("the file ran on %q, want archive", options.Database)
			}
		})
	})

	t.Run("from one run to the next", func(t *testing.T) {
		kept := filepath.Join(t.TempDir(), "tabs.json")
		s := newServer("archive", "shop")
		first := s.start(t, serverConf, kept, nil)
		first.a.newQuery("main")
		first.a.queryOn("main", "archive")
		first.a.tabs[1].pane.SetText("SELECT 1")
		first.a.openRows("main", "archive", "in_archive", "orders", "")
		first.shown(t)
		first.a.Close()
		asked := len(s.opens)

		t.Run("keeps the database of a tab on another database, and none for a tab on the connection's own", func(t *testing.T) {
			tabs, err := config.LoadTabs(kept)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, k := range tabs.Tabs {
				got = append(got, k.Database)
			}
			if want := []string{"", "archive", "archive"}; !slices.Equal(got, want) {
				t.Errorf("the file keeps the databases %q, want %q", got, want)
			}
			data, err := os.ReadFile(kept)
			if err != nil {
				t.Fatal(err)
			}
			if n := strings.Count(string(data), `"database"`); n != 2 {
				t.Errorf("the file names a database %d times, want 2: %s", n, data)
			}
		})

		second := s.start(t, serverConf, kept, nil)
		t.Run("brings a tab back on the database it was on", func(t *testing.T) {
			var got []string
			for _, tb := range second.a.tabs {
				got = append(got, tb.database+" "+tb.title)
			}
			if want := []string{" Query 1", "archive Query 2", "archive orders"}; !slices.Equal(got, want) {
				t.Errorf("got the tabs %q, want %q", got, want)
			}
		})
		t.Run("reads nothing for a tab that came back until its connection is connected", func(t *testing.T) {
			second.tester.Frame()
			second.quiet(t)
			if len(s.opens) != asked {
				t.Errorf("the app opened sessions on its own: %+v", s.opens[asked:])
			}
		})
		t.Run("reads the rows of a tab that came back from its database once the user connects", func(t *testing.T) {
			tb := second.a.tabs[2]
			second.a.wake(tb)
			second.until(t, "the rows of orders", func() bool { return tb.pane.result != nil && !tb.pane.busy() })
			if got := keptIn(tb); got != "archive" {
				t.Errorf("the rows are those of %q, want those of archive", got)
			}
		})
	})
}

// fakePassage is a tunnel that no ssh opened, which counts how often it is closed.
type fakePassage struct{ closes *atomic.Int64 }

func (fakePassage) Alive() bool { return true }
func (p fakePassage) Close()    { p.closes.Add(1) }
