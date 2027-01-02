package app

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/config"
	"github.com/v420v/pixelrow/internal/driver"
)

func TestRestoringTabs(t *testing.T) {
	dir := t.TempDir()
	conf, kept := filepath.Join(dir, "config.toml"), filepath.Join(dir, "tabs.json")
	write := func(t *testing.T, path, text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const shop, blog = "[connections.shop]\nhost = \"h\"\nspace = \"Shop\"\n", "[connections.blog]\nhost = \"h\"\nspace = \"Blog\"\n"
	write(t, conf, shop+blog)
	// queries holds what every run of the app asked of the database, and shows what they hand to the UI thread.
	queries := new([]string)
	shows := make(chan func(), 8)
	start := func() *App {
		return New(Options{
			Drivers:    map[string]driver.Driver{"postgres": connDriver{conn: tableConn{rows: 3, queries: queries}}},
			ConfigPath: conf,
			TabsPath:   kept,
			Update:     func(fn func()) { shows <- fn },
		})
	}
	wait := func(t *testing.T) {
		t.Helper()
		select {
		case show := <-shows:
			show()
		case <-time.After(5 * time.Second):
			t.Fatal("the tab showed nothing")
		}
	}
	// read runs what the app hands to the UI thread until the pane of tb shows what it read.
	read := func(t *testing.T, tb *tab) {
		t.Helper()
		for tb.pane.result == nil || tb.pane.busy() {
			wait(t)
		}
	}
	// quiet fails when the app asked anything of a database, or is about to show what one said.
	quiet := func(t *testing.T, asked int) {
		t.Helper()
		select {
		case <-shows:
			t.Error("the app connected on its own")
		case <-time.After(100 * time.Millisecond):
		}
		if len(*queries) != asked {
			t.Errorf("the app asked %q on its own", (*queries)[asked:])
		}
	}
	titles := func(a *App) []string {
		var got []string
		for _, tb := range a.tabs {
			got = append(got, tb.conn+" "+tb.title)
		}
		return got
	}

	first := start()
	first.newQuery("blog")
	first.tabs[0].pane.SetText("SELECT 1;\nSELECT 2;")
	first.openRows("shop", "", "public", "users", `"id" = 2`)
	wait(t)
	first.tabs[1].view = 1
	first.openDiagram("shop", "", "public")
	first.newQuery("shop")
	first.tabs[3].pane.SetText("SELECT 3")
	first.newQuery("blog")
	// In Blog the first query is in front, and in Shop, which shows, the table.
	first.show(0)
	first.show(1)
	first.Close()
	asked := len(*queries)

	a := start()
	tester := ui.NewTester(a.View, 900, 500)
	tester.Frame()

	t.Run("opens the tabs of the last run again, in their order", func(t *testing.T) {
		want := []string{"blog Query 1", "shop users", "shop public", "shop Query 2", "blog Query 3"}
		if got := titles(a); !slices.Equal(got, want) {
			t.Errorf("got %q want %q", got, want)
		}
	})
	t.Run("puts back the text of a query", func(t *testing.T) {
		if got, want := a.tabs[0].pane.editor.Buffer.String(), "SELECT 1;\nSELECT 2;"; got != want {
			t.Errorf("got %q want %q", got, want)
		}
	})
	t.Run("puts back the condition of a table", func(t *testing.T) {
		if got, want := a.tabs[1].pane.editor.Buffer.String(), `WHERE "id" = 2`; got != want {
			t.Errorf("got %q want %q", got, want)
		}
	})
	t.Run("puts back the view of a table that showed", func(t *testing.T) {
		if got := a.tabs[1].view; got != 1 {
			t.Errorf("got view %d want 1", got)
		}
	})
	t.Run("shows the tab that was in front, in its space", func(t *testing.T) {
		if got, space := a.tabs[a.active].title, a.connections.space(); got != "users" || space != "Shop" {
			t.Errorf("got %q in front in %q, want users in Shop", got, space)
		}
	})
	t.Run("comes back in another space to the tab that was in front in it", func(t *testing.T) {
		if got, want := a.front["Blog"], a.tabs[0].id; got != want {
			t.Errorf("got tab %d in front of Blog, want %d, the first query", got, want)
		}
	})
	t.Run("numbers the next query after those of the last run", func(t *testing.T) {
		a.newQuery("blog")
		if got := a.tabs[len(a.tabs)-1].title; got != "Query 4" {
			t.Errorf("got %q want Query 4", got)
		}
		a.closeTab(len(a.tabs) - 1)
		a.show(1)
	})
	t.Run("connects to no database to show the tabs of the last run", func(t *testing.T) {
		tester.Frame()
		quiet(t, asked)
		if !tester.HasText("Not connected") {
			t.Errorf("the tab of a table shows %q", tester.Texts())
		}
	})
	t.Run("connects to no database to show the diagram of the last run", func(t *testing.T) {
		a.show(2)
		tester.Frame()
		quiet(t, asked)
		if !tester.HasText("Not connected") {
			t.Errorf("the tab of a diagram shows %q", tester.Texts())
		}
		a.show(1)
		tester.Frame()
	})
	t.Run("reads a table again once the user connects its tab", func(t *testing.T) {
		if err := tester.Click("Connect"); err != nil {
			t.Fatal(err)
		}
		read(t, a.tabs[1])
		if want := `SELECT * FROM "public"."users"` + " WHERE (\"id\" = 2\n) ORDER BY \"id\" LIMIT 100 OFFSET 0"; len(*queries) == asked || (*queries)[len(*queries)-1] != want {
			t.Errorf("asked %q want %q", (*queries)[asked:], want)
		}
	})
	t.Run("leaves the other tabs of the connection waiting, each for its turn in front", func(t *testing.T) {
		if !a.tabs[2].asleep {
			t.Error("the diagram connected with the table")
		}
	})
	a.Close()

	t.Run("reads a table again once the user opens it from the sidebar", func(t *testing.T) {
		a := start()
		before := len(*queries)
		a.openTable("shop", "public", "users")
		read(t, a.tabs[1])
		if a.tabs[1].asleep || len(*queries) == before || len(a.tabs) != 5 {
			t.Errorf("asked %q in %d tabs, asleep %v", (*queries)[before:], len(a.tabs), a.tabs[1].asleep)
		}
	})
	t.Run("reads a table again as it comes to the front, once the user has its connection open", func(t *testing.T) {
		a := start()
		tester := ui.NewTester(a.View, 900, 500)
		before := len(*queries)
		for _, n := range a.connections.nodes {
			if n.conf.Name == "shop" {
				n.browser = &browser{}
			}
		}
		tester.Frame()
		read(t, a.tabs[1])
		if a.tabs[1].asleep || len(*queries) == before {
			t.Errorf("asked %q, asleep %v", (*queries)[before:], a.tabs[1].asleep)
		}
	})
	t.Run("leaves the tabs as they were kept when it quits with a config file that cannot be read", func(t *testing.T) {
		write(t, conf, "[connections.shop")
		start().Close()
		write(t, conf, shop+blog)
		want := []string{"blog Query 1", "shop users", "shop public", "shop Query 2", "blog Query 3"}
		if got := titles(start()); !slices.Equal(got, want) {
			t.Errorf("got %q want %q", got, want)
		}
	})
	t.Run("keeps for the next run the tabs it could not open, when the config file reads again before it quits", func(t *testing.T) {
		write(t, conf, "[connections.shop")
		a := start()
		write(t, conf, shop+blog)
		a.connections.reload()
		a.Close()
		want := []string{"blog Query 1", "shop Query 2", "blog Query 3", "shop users", "shop public"}
		if got := titles(start()); !slices.Equal(got, want) {
			t.Errorf("got %q want %q", got, want)
		}
	})
	t.Run("keeps the text of a query whose connection is gone", func(t *testing.T) {
		write(t, conf, blog)
		a := start()
		if got, want := a.tabs[1].conn+" "+a.tabs[1].pane.editor.Buffer.String(), "shop SELECT 3"; got != want {
			t.Errorf("got %q want %q", got, want)
		}
	})
	t.Run("drops the tables and diagrams of a connection that is gone", func(t *testing.T) {
		want := []string{"blog Query 1", "shop Query 2", "blog Query 3"}
		if got := titles(start()); !slices.Equal(got, want) {
			t.Errorf("got %q want %q", got, want)
		}
	})
	t.Run("shows the first tab when the one that was in front is gone, with those before it", func(t *testing.T) {
		gone := config.Tabs{Tabs: []config.Tab{
			{Connection: "shop", Title: "users", Schema: "public", Table: "users"},
			{Connection: "blog", Title: "Query 1"},
			{Connection: "blog", Title: "Query 2"},
		}}
		if err := config.SaveTabs(kept, gone); err != nil {
			t.Fatal(err)
		}
		a := start()
		if got, want := titles(a), []string{"blog Query 1", "blog Query 2"}; !slices.Equal(got, want) || a.active != 0 {
			t.Errorf("got %q with tab %d in front, want %q with the first", got, a.active, want)
		}
	})
	t.Run("starts without tabs when their file cannot be read", func(t *testing.T) {
		write(t, kept, "not what the app wrote")
		if a := start(); len(a.tabs) != 0 {
			t.Errorf("got %q want no tabs", titles(a))
		}
	})
	const forget = "restore_tabs = false\n"
	// keeps leaves the file of the tabs of a run that keeps them, for the case to act on.
	keeps := func(t *testing.T) {
		t.Helper()
		write(t, conf, shop+blog)
		a := start()
		a.newQuery("blog")
		a.Close()
		if _, err := os.Stat(kept); err != nil {
			t.Fatalf("the tabs were not kept: %v", err)
		}
	}
	gone := func(t *testing.T) {
		t.Helper()
		if _, err := os.Stat(kept); !os.IsNotExist(err) {
			t.Errorf("the file of the tabs is there: %v", err)
		}
	}
	t.Run("opens no tabs, and removes their file, with restore_tabs = false", func(t *testing.T) {
		keeps(t)
		write(t, conf, forget+shop+blog)
		if a := start(); len(a.tabs) != 0 {
			t.Errorf("got %q want no tabs", titles(a))
		}
		gone(t)
	})
	t.Run("writes no tabs as it quits with restore_tabs = false", func(t *testing.T) {
		write(t, conf, forget+shop+blog)
		a := start()
		a.newQuery("blog")
		a.Close()
		gone(t)
	})
	t.Run("removes the tabs it kept as it quits, when restore_tabs became false while it ran", func(t *testing.T) {
		keeps(t)
		a := start()
		write(t, conf, forget+shop+blog)
		a.Close()
		gone(t)
	})
	t.Run("keeps the tabs through a config file that names a language the app does not speak", func(t *testing.T) {
		keeps(t)
		write(t, conf, "language = \"xx\"\n"+shop+blog)
		a := start()
		a.Close()
		write(t, conf, shop+blog)
		if got, want := titles(start()), []string{"blog Query 1"}; !slices.Equal(got, want) {
			t.Errorf("got %q want %q", got, want)
		}
	})
	t.Run("keeps no tabs when it is given no file for them", func(t *testing.T) {
		write(t, conf, shop+blog)
		if err := os.Remove(kept); err != nil {
			t.Fatal(err)
		}
		a := New(Options{Drivers: map[string]driver.Driver{"postgres": testDriver{}}, ConfigPath: conf, Update: func(fn func()) { fn() }})
		a.newQuery("blog")
		a.Close()
		if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
			t.Errorf("the folder holds %d files, %v, want the config file alone", len(entries), err)
		}
	})
}
