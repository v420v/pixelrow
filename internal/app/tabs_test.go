package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/driver"
)

func TestTabsOfSpaces(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	write := func(t *testing.T, text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const plain, shop, blog = "[connections.plain]\nhost = \"h\"\n", "[connections.shop]\nhost = \"h\"\nspace = \"Shop\"\n", "[connections.blog]\nhost = \"h\"\nspace = \"Blog\"\n"
	write(t, plain+shop+blog)
	a := New(Options{Drivers: map[string]driver.Driver{"postgres": testDriver{}}, ConfigPath: path, Update: func(fn func()) { fn() }})
	tester := ui.NewTester(a.View, 900, 500)
	settle := func() {
		for range 2 {
			tester.Advance(time.Second)
			tester.Frame()
		}
	}
	// shows checks the space in view, the tab in front and which of the queries have a tab in the bar.
	shows := func(t *testing.T, space, front string, queries ...string) {
		t.Helper()
		settle()
		if got := a.connections.space(); got != space {
			t.Fatalf("the space in view is %q, not %q", got, space)
		}
		if got := a.tabs[a.active].title; got != front {
			t.Errorf("in %q the tab in front is %q, not %q", space, got, front)
		}
		for _, title := range []string{"Query 1", "Query 2", "Query 3", "Query 4"} {
			want := false
			for _, q := range queries {
				want = want || q == title
			}
			if _, got := tester.Find(title); got != want {
				t.Errorf("in %q the bar shows %q: %v, want %v", space, title, got, want)
			}
		}
	}

	// Each case starts from the tabs and the space the one before it left.
	t.Run("shows a tab in the space of its connection", func(t *testing.T) {
		a.newQuery("plain")
		shows(t, "", "Query 1", "Query 1")
	})
	t.Run("takes the sidebar to the space of the connection a tab is opened on", func(t *testing.T) {
		a.newQuery("shop")
		shows(t, "Shop", "Query 2", "Query 2")
		a.newQuery("shop")
		shows(t, "Shop", "Query 3", "Query 2", "Query 3")
	})
	t.Run("brings to the front the tab clicked in the bar", func(t *testing.T) {
		if err := tester.Click("Query 2"); err != nil {
			t.Fatal(err)
		}
		shows(t, "Shop", "Query 2", "Query 2", "Query 3")
	})
	t.Run("comes back in each space to the tab that was in front in it", func(t *testing.T) {
		a.connections.showSpace("")
		shows(t, "", "Query 1", "Query 1")
		a.connections.showSpace("Shop")
		shows(t, "Shop", "Query 2", "Query 2", "Query 3")
	})
	t.Run("says that a space without tabs has no query open, and leaves the others their tabs", func(t *testing.T) {
		a.connections.showSpace("Blog")
		settle()
		if !tester.HasText("No query open") || len(a.tabs) != 3 {
			t.Errorf("a space without tabs shows %q with %d tabs kept", tester.Texts(), len(a.tabs))
		}
	})
	t.Run("takes the sidebar to the space of a new tab during a search too", func(t *testing.T) {
		a.connections.search = "plain"
		tester.Frame()
		a.newQuery("blog")
		a.connections.search = ""
		shows(t, "Blog", "Query 4", "Query 4")
	})
	t.Run("leaves the next tab of the same space in front when the one in front is closed", func(t *testing.T) {
		a.connections.showSpace("Shop")
		shows(t, "Shop", "Query 2", "Query 2", "Query 3")
		a.closeTab(a.active)
		shows(t, "Shop", "Query 3", "Query 3")
	})
	t.Run("shows in every space a tab whose connection left the config file", func(t *testing.T) {
		write(t, plain+shop)
		a.connections.reload()
		shows(t, "Shop", "Query 3", "Query 3", "Query 4")
		a.connections.showSpace("")
		shows(t, "", "Query 1", "Query 1", "Query 4")
	})
	t.Run("keeps a tab with edits not yet committed when the broom closes the others", func(t *testing.T) {
		a.connections.showSpace("Shop")
		shows(t, "Shop", "Query 3", "Query 3", "Query 4")
		a.tabs[a.active].pane.result = &result{edits: &edits{deleted: map[int]bool{0: true}}}
		if err := tester.Click("Close Tabs"); err != nil {
			t.Fatal(err)
		}
		shows(t, "Shop", "Query 3", "Query 3")
	})
	t.Run("closes with the broom the tabs the space in view shows, and leaves those of the others", func(t *testing.T) {
		a.tabs[a.active].pane.result = nil
		if err := tester.Click("Close Tabs"); err != nil {
			t.Fatal(err)
		}
		settle()
		if !tester.HasText("No query open") || len(a.tabs) != 1 || a.tabs[0].title != "Query 1" {
			t.Errorf("sweeping Shop leaves %d tabs: %q", len(a.tabs), tester.Texts())
		}
	})
}
