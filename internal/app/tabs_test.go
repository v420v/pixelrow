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
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const plain, shop, blog = "[connections.plain]\nhost = \"h\"\n", "[connections.shop]\nhost = \"h\"\nspace = \"Shop\"\n", "[connections.blog]\nhost = \"h\"\nspace = \"Blog\"\n"
	write(plain + shop + blog)
	a := New(Options{Drivers: map[string]driver.Driver{"postgres": testDriver{}}, ConfigPath: path, Update: func(fn func()) { fn() }})
	tt := ui.NewTester(a.View, 900, 500)
	settle := func() {
		t.Helper()
		for range 2 {
			tt.Advance(time.Second)
			tt.Frame()
		}
	}
	// shows checks the space in view, the tab in front and which of the queries have a tab in the bar.
	shows := func(space, front string, queries ...string) {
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
			if _, got := tt.Find(title); got != want {
				t.Errorf("in %q the bar shows %q: %v, want %v", space, title, got, want)
			}
		}
	}

	a.newQuery("plain")
	shows("", "Query 1", "Query 1")

	// A tab opened on a connection of another space takes the sidebar there.
	a.newQuery("shop")
	shows("Shop", "Query 2", "Query 2")
	a.newQuery("shop")
	shows("Shop", "Query 3", "Query 2", "Query 3")

	// The bar chooses among the tabs it shows.
	if err := tt.Click("Query 2"); err != nil {
		t.Fatal(err)
	}
	shows("Shop", "Query 2", "Query 2", "Query 3")

	// Each space comes back to the tab that was in front in it.
	a.connections.showSpace("")
	shows("", "Query 1", "Query 1")
	a.connections.showSpace("Shop")
	shows("Shop", "Query 2", "Query 2", "Query 3")

	// A space without tabs says so, and leaves the others their tabs.
	a.connections.showSpace("Blog")
	settle()
	if !tt.HasText("No query open") || len(a.tabs) != 3 {
		t.Errorf("a space without tabs shows %q with %d tabs kept", tt.Texts(), len(a.tabs))
	}

	// A tab opened on a connection of another space takes the sidebar there during a search too.
	a.connections.search = "plain"
	tt.Frame()
	a.newQuery("blog")
	a.connections.search = ""
	shows("Blog", "Query 4", "Query 4")

	// Closing the tab in front leaves the next of the same space in front.
	a.connections.showSpace("Shop")
	shows("Shop", "Query 2", "Query 2", "Query 3")
	a.closeTab(a.active)
	shows("Shop", "Query 3", "Query 3")

	// A tab whose connection left the config file shows in every space.
	write(plain + shop)
	a.connections.reload()
	shows("Shop", "Query 3", "Query 3", "Query 4")
	a.connections.showSpace("")
	shows("", "Query 1", "Query 1", "Query 4")

	// The broom closes the tabs the space in view shows, and leaves those of the others.
	a.connections.showSpace("Shop")
	shows("Shop", "Query 3", "Query 3", "Query 4")
	// But for a tab with edits not yet committed.
	a.tabs[a.active].pane.result = &result{edits: &edits{deleted: map[int]bool{0: true}}}
	if err := tt.Click("Close Tabs"); err != nil {
		t.Fatal(err)
	}
	shows("Shop", "Query 3", "Query 3")
	a.tabs[a.active].pane.result = nil
	if err := tt.Click("Close Tabs"); err != nil {
		t.Fatal(err)
	}
	settle()
	if !tt.HasText("No query open") || len(a.tabs) != 1 || a.tabs[0].title != "Query 1" {
		t.Errorf("sweeping Shop leaves %d tabs: %q", len(a.tabs), tt.Texts())
	}
}
