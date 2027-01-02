package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/config"
	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/locales"
)

func TestReopeningClosedTabs(t *testing.T) {
	// closes closes the tabs of the queries numbers from their menus, in that order.
	closes := func(t *testing.T, w *sideWindow, numbers ...int) {
		t.Helper()
		for _, number := range numbers {
			if err := w.choose(number, locales.TabsClose()); err != nil {
				t.Fatal(err)
			}
		}
	}
	// reopens chooses Reopen Closed Tab in the menu of the tab of the query number.
	reopens := func(t *testing.T, w *sideWindow, number int) {
		t.Helper()
		if err := w.choose(number, locales.TabsReopen()); err != nil {
			t.Fatal(err)
		}
	}
	// key presses the shortcut that reopens a tab.
	key := func(w *sideWindow) {
		w.tester.Key(ui.Cmd|ui.Shift, ui.KeyT)
		w.settle()
	}
	// bar opens the menu of the tab bar, past its last tab.
	bar := func(t *testing.T, w *sideWindow) {
		t.Helper()
		sheet := w.sheet()
		w.tester.RightClickAt(sheet.X+sheet.W-20, sheet.Y+barHeight/2)
		if !slices.Contains(w.tester.Menu(), locales.TabsReopen()) {
			t.Fatalf("the menu of the tab bar has %q", w.tester.Menu())
		}
	}

	t.Run("from the menu of a tab", func(t *testing.T) {
		t.Run("brings back the tab closed last, at its place and in front", func(t *testing.T) {
			w := newSideWindow(t, 3)
			closes(t, w, 2)
			w.shows(">1 [3]")
			reopens(t, w, 1)
			w.shows(">1 [2] 3")
		})
		t.Run("brings back the tab closed before it when chosen again", func(t *testing.T) {
			w := newSideWindow(t, 3)
			closes(t, w, 3, 1)
			reopens(t, w, 2)
			w.shows(">[1] 2")
			reopens(t, w, 2)
			w.shows(">1 2 [3]")
		})
		t.Run("is disabled when no closed tab is left", func(t *testing.T) {
			w := newSideWindow(t, 2)
			closes(t, w, 2)
			reopens(t, w, 1)
			if err := w.choose(1, locales.TabsReopen()); err == nil || !strings.Contains(err.Error(), "disabled") {
				t.Errorf("choosing it gave %v, want it disabled", err)
			}
			w.shows(">1 [2]")
		})
	})

	t.Run("from the menu of the tab bar", func(t *testing.T) {
		t.Run("brings back the tab closed last", func(t *testing.T) {
			w := newSideWindow(t, 2)
			closes(t, w, 1)
			bar(t, w)
			if err := w.tester.ChooseMenuItem(locales.TabsReopen()); err != nil {
				t.Fatal(err)
			}
			w.shows(">[1] 2")
		})
		t.Run("is disabled when no closed tab is left", func(t *testing.T) {
			w := newSideWindow(t, 2)
			bar(t, w)
			if err := w.tester.ChooseMenuItem(locales.TabsReopen()); err == nil || !strings.Contains(err.Error(), "disabled") {
				t.Errorf("choosing it gave %v, want it disabled", err)
			}
		})
		t.Run("brings back the last tab of a space from the menu of the room it left", func(t *testing.T) {
			w := newSideWindow(t, 1)
			closes(t, w, 1)
			if err := w.tester.RightClick(locales.TabsEmpty()); err != nil {
				t.Fatal(err)
			}
			if err := w.tester.ChooseMenuItem(locales.TabsReopen()); err != nil {
				t.Fatal(err)
			}
			w.shows(">[1]")
		})
	})

	t.Run("with the shortcut", func(t *testing.T) {
		t.Run("brings back the tab closed last, then the one closed before it", func(t *testing.T) {
			w := newSideWindow(t, 3)
			closes(t, w, 1, 2)
			key(w)
			w.shows(">[2] 3")
			key(w)
			w.shows(">[1] 2 3")
		})
		t.Run("brings a tab back while the editor of a query is typed in", func(t *testing.T) {
			w := newSideWindow(t, 2)
			closes(t, w, 1)
			// The window has no database to read the names of the completions from.
			w.query(2).pane.Complete = nil
			w.tester.ClickAt(w.spot(0, 0.5, 0.1))
			w.tester.Type("1 + 1")
			if got := w.query(2).pane.editor.Buffer.String(); got != "1 + 1" {
				t.Fatalf("the editor holds %q, and does not have the keyboard", got)
			}
			key(w)
			w.shows(">[1] 2")
		})
		t.Run("does nothing when no closed tab is left", func(t *testing.T) {
			w := newSideWindow(t, 2)
			key(w)
			w.shows(">1 [2]")
		})
		t.Run("opens no new query, as the shortcut without Shift does", func(t *testing.T) {
			w := newSideWindow(t, 2)
			w.a.connections.selected = "shop"
			closes(t, w, 1)
			key(w)
			w.shows(">[1] 2")
		})
	})

	t.Run("brings a query back with its title and its text", func(t *testing.T) {
		w := newSideWindow(t, 2)
		w.query(1).pane.SetText("SELECT 1;\nSELECT 2;")
		closes(t, w, 1)
		key(w)
		if got, want := w.query(1).pane.editor.Buffer.String(), "SELECT 1;\nSELECT 2;"; got != want {
			t.Errorf("got %q want %q", got, want)
		}
	})
	t.Run("numbers the next query after those opened, whatever came back", func(t *testing.T) {
		w := newSideWindow(t, 2)
		closes(t, w, 1)
		key(w)
		w.a.newQuery("shop")
		w.shows(">1 2 [3]")
	})
	t.Run("brings a pinned tab back pinned, among the pinned tabs", func(t *testing.T) {
		w := newSideWindow(t, 3)
		for _, number := range []int{2, 3} {
			if err := w.choose(number, locales.TabsPin()); err != nil {
				t.Fatal(err)
			}
		}
		closes(t, w, 2)
		w.shows(">[3] 1")
		key(w)
		w.shows(">[2] 3 1")
		if !w.query(2).pinned {
			t.Error("the tab came back unpinned")
		}
	})
	t.Run("brings a tab back to the pane it was closed from", func(t *testing.T) {
		w := newSideWindow(t, 3)
		x, y := w.spot(0, 0.9, 0.5)
		w.drag(3, x, y)
		w.shows("1 [2] | >[3]")
		closes(t, w, 1)
		// The focus goes to the other pane, so that the tab is seen to come back to its own.
		w.tester.ClickAt(w.spot(1, 0.5, 0.5))
		w.shows("[2] | >[3]")
		key(w)
		w.shows(">[1] 2 | [3]")
	})
	t.Run("brings a tab back to the pane with the focus when its pane is gone", func(t *testing.T) {
		w := newSideWindow(t, 3)
		x, y := w.spot(0, 0.9, 0.5)
		w.drag(3, x, y)
		closes(t, w, 3)
		w.shows(">1 [2]")
		key(w)
		w.shows(">1 2 [3]")
	})
	t.Run("takes the sidebar to the space of the tab it brings back", func(t *testing.T) {
		w := newSideWindow(t, 1)
		w.a.newQuery("plain")
		w.settle()
		closes(t, w, 2)
		w.a.connections.showSpace("Shop")
		w.settle()
		key(w)
		if got, space := w.a.tabs[w.a.active].title, w.a.connections.space(); got != "Query 2" || space != "" {
			t.Errorf("got %q in front in the space %q, want Query 2 in the space of its connection", got, space)
		}
	})
	t.Run("brings back one at a time the tabs Close Tabs closed together, the last one closed first", func(t *testing.T) {
		w := newSideWindow(t, 3)
		if err := w.tester.Click(locales.SidebarCloseTabs()); err != nil {
			t.Fatal(err)
		}
		w.settle()
		for _, want := range []string{">[3]", ">[2] 3", ">[1] 2 3"} {
			key(w)
			w.shows(want)
		}
	})
	t.Run("remembers the last 20 tabs closed", func(t *testing.T) {
		w := newSideWindow(t, 22)
		if err := w.tester.Click(locales.SidebarCloseTabs()); err != nil {
			t.Fatal(err)
		}
		w.settle()
		for range 22 {
			key(w)
		}
		var got []string
		for _, tb := range w.a.tabs {
			got = append(got, tb.title)
		}
		if len(got) != 20 || slices.Contains(got, "Query 1") || slices.Contains(got, "Query 2") || !slices.Contains(got, "Query 3") {
			t.Errorf("got %d tabs back, %q, want the 20 closed last", len(got), got)
		}
	})

	dir := t.TempDir()
	conf, kept := filepath.Join(dir, "config.toml"), filepath.Join(dir, "tabs.json")
	write := func(t *testing.T, text string) {
		t.Helper()
		if err := os.WriteFile(conf, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const shop, blog = "[connections.shop]\nhost = \"h\"\nspace = \"Shop\"\n", "[connections.blog]\nhost = \"h\"\nspace = \"Shop\"\n"
	// queries holds what the app asked of the database, and shows what it hands to the UI thread.
	queries := new([]string)
	shows := make(chan func(), 8)
	start := func(t *testing.T) *sideWindow {
		t.Helper()
		write(t, shop+blog)
		if err := os.Remove(kept); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		a := New(Options{
			Drivers:    map[string]driver.Driver{"postgres": connDriver{conn: tableConn{rows: 3, queries: queries}}},
			ConfigPath: conf,
			TabsPath:   kept,
			Update:     func(fn func()) { shows <- fn },
		})
		w := &sideWindow{t: t, a: a, tester: ui.NewTester(a.View, sideWidth, sideHeight)}
		w.settle()
		return w
	}
	// read runs what the app hands to the UI thread until the pane of tb shows what it read.
	read := func(t *testing.T, tb *tab) {
		t.Helper()
		for tb.pane.result == nil || tb.pane.busy() {
			select {
			case show := <-shows:
				show()
			case <-time.After(5 * time.Second):
				t.Fatal("the tab showed nothing")
			}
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
	// table opens the table users of shop under a condition, and returns its tab once it has its rows.
	table := func(t *testing.T, w *sideWindow) *tab {
		t.Helper()
		w.a.openRows("shop", "", "public", "users", `"id" = 2`)
		tb := w.a.tabs[w.a.active]
		read(t, tb)
		w.settle()
		return tb
	}
	// front returns the tab in front once the window has shown it.
	front := func(w *sideWindow) *tab {
		w.settle()
		return w.a.tabs[w.a.active]
	}

	t.Run("brings a table back with its condition and the view that was showing", func(t *testing.T) {
		w := start(t)
		table(t, w).view = 1
		w.a.closeTab(w.a.active)
		key(w)
		tb := front(w)
		if got, want := tb.pane.editor.Buffer.String(), `WHERE "id" = 2`; tb.title != "users" || got != want || tb.view != 1 {
			t.Errorf("got %q with the condition %q and the view %d, want users with %q and the view 1", tb.title, got, tb.view, want)
		}
	})
	t.Run("brings a diagram back with its schema", func(t *testing.T) {
		w := start(t)
		w.a.openDiagram("shop", "", "public")
		w.a.closeTab(w.a.active)
		key(w)
		if tb := front(w); tb.diagram == nil || tb.diagram.schema != "public" {
			t.Errorf("got the tab %q, want the diagram of public", tb.title)
		}
	})
	t.Run("connects to no database to bring a table back, and shows Not connected with Connect", func(t *testing.T) {
		w := start(t)
		table(t, w)
		w.a.closeTab(w.a.active)
		asked := len(*queries)
		key(w)
		quiet(t, asked)
		if !w.tester.HasText(locales.TabsAsleep()) || !w.tester.HasText(locales.TabsAsleepConnect()) {
			t.Errorf("the tab of the table shows %q", w.tester.Texts())
		}
	})
	t.Run("connects to no database to bring a diagram back, and shows Not connected with Connect", func(t *testing.T) {
		w := start(t)
		w.a.openDiagram("shop", "", "public")
		w.a.closeTab(w.a.active)
		asked := len(*queries)
		key(w)
		quiet(t, asked)
		if !w.tester.HasText(locales.TabsAsleep()) || !w.tester.HasText(locales.TabsAsleepConnect()) {
			t.Errorf("the tab of the diagram shows %q", w.tester.Texts())
		}
	})
	t.Run("reads a table again once the user connects its tab", func(t *testing.T) {
		w := start(t)
		table(t, w)
		w.a.closeTab(w.a.active)
		asked := len(*queries)
		key(w)
		if err := w.tester.Click(locales.TabsAsleepConnect()); err != nil {
			t.Fatal(err)
		}
		read(t, w.a.tabs[w.a.active])
		if want := `SELECT * FROM "public"."users"` + " WHERE (\"id\" = 2\n) ORDER BY \"id\" LIMIT 100 OFFSET 0"; len(*queries) == asked || (*queries)[len(*queries)-1] != want {
			t.Errorf("asked %q want %q", (*queries)[asked:], want)
		}
	})
	t.Run("reads a table again as it comes back, when its connection is open in the sidebar", func(t *testing.T) {
		w := start(t)
		table(t, w)
		w.a.closeTab(w.a.active)
		asked := len(*queries)
		for _, n := range w.a.connections.nodes {
			if n.conf.Name == "shop" {
				n.browser = &browser{}
			}
		}
		key(w)
		tb := w.a.tabs[w.a.active]
		read(t, tb)
		if tb.asleep || len(*queries) == asked {
			t.Errorf("asked %q, asleep %v", (*queries)[asked:], tb.asleep)
		}
	})
	t.Run("brings a table back without its uncommitted edits, its rows and its sort order", func(t *testing.T) {
		w := start(t)
		tb := table(t, w)
		tb.pane.result.edits = &edits{deleted: map[int]bool{0: true}}
		tb.pane.table.order = []driver.Order{{Column: "id", Descending: true}}
		w.a.closeTab(w.a.active)
		key(w)
		back := front(w)
		if back.pane.result != nil || back.pane.unsaved() || len(back.pane.table.order) != 0 {
			t.Errorf("got the result %v, unsaved %v and the order %v, want none of them", back.pane.result, back.pane.unsaved(), back.pane.table.order)
		}
	})
	t.Run("brings a query back without its results", func(t *testing.T) {
		w := start(t)
		w.a.newQuery("shop")
		w.a.tabs[w.a.active].pane.result = &result{}
		w.a.closeTab(w.a.active)
		key(w)
		if got := front(w).pane.result; got != nil {
			t.Errorf("got the result %v, want none", got)
		}
	})
	t.Run("gives the tab it brings back a session of its own", func(t *testing.T) {
		w := start(t)
		w.a.newQuery("shop")
		was := w.a.tabs[w.a.active].pane
		w.a.closeTab(w.a.active)
		key(w)
		if got := front(w).pane; got == was {
			t.Error("the tab came back with the pane that was closed")
		}
	})
	t.Run("brings back the text of a query whose connection left the config file", func(t *testing.T) {
		w := start(t)
		w.a.newQuery("shop")
		w.a.tabs[w.a.active].pane.SetText("SELECT 3")
		w.a.closeTab(w.a.active)
		write(t, blog)
		w.a.connections.reload()
		key(w)
		if tb := front(w); len(w.a.tabs) != 1 || tb.conn+" "+tb.pane.editor.Buffer.String() != "shop SELECT 3" {
			t.Errorf("got %d tabs, want the query of shop with its text", len(w.a.tabs))
		}
	})
	t.Run("brings a tab of another space back in front of a tab whose connection left the config file", func(t *testing.T) {
		const plain = "[connections.plain]\nhost = \"h\"\n"
		w := start(t)
		write(t, shop+blog+plain)
		w.a.connections.reload()
		w.a.newQuery("plain")
		w.settle()
		w.a.closeTab(w.a.active)
		w.a.newQuery("shop")
		w.settle()
		write(t, blog+plain)
		w.a.connections.reload()
		w.settle()
		key(w)
		if tb, space := front(w), w.a.connections.space(); tb.conn != "plain" || space != "" {
			t.Errorf("got the query of %q in front in the space %q, want that of plain in its space", tb.conn, space)
		}
	})
	t.Run("passes over a table and a diagram whose connection left the config file, for the tab closed before them", func(t *testing.T) {
		w := start(t)
		w.a.newQuery("blog")
		table(t, w)
		w.a.openDiagram("shop", "", "public")
		for range 3 {
			w.a.closeTab(len(w.a.tabs) - 1)
		}
		write(t, blog)
		w.a.connections.reload()
		key(w)
		if tb := front(w); len(w.a.tabs) != 1 || tb.conn+" "+tb.title != "blog Query 1" {
			t.Errorf("got %d tabs with %q in front, want the query of blog alone", len(w.a.tabs), tb.conn+" "+tb.title)
		}
	})
	t.Run("is disabled when the closed tabs left cannot come back", func(t *testing.T) {
		w := start(t)
		w.a.newQuery("blog")
		table(t, w)
		w.a.closeTab(w.a.active)
		write(t, blog)
		w.a.connections.reload()
		w.settle()
		if err := w.choose(1, locales.TabsReopen()); err == nil || !strings.Contains(err.Error(), "disabled") {
			t.Errorf("choosing it gave %v, want it disabled", err)
		}
	})
	t.Run("writes no closed tab to tabs.json, and brings none back after a quit", func(t *testing.T) {
		w := start(t)
		w.a.newQuery("shop")
		w.a.newQuery("shop")
		w.a.tabs[w.a.active].pane.SetText("SELECT 'closed'")
		w.a.closeTab(w.a.active)
		w.a.Close()
		file, err := os.ReadFile(kept)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(file), "closed") {
			t.Errorf("tabs.json holds the closed tab: %s", file)
		}
		tabs, err := config.LoadTabs(kept)
		if err != nil || len(tabs.Tabs) != 1 {
			t.Fatalf("tabs.json holds %d tabs, %v, want the open one", len(tabs.Tabs), err)
		}
		next := New(Options{Drivers: map[string]driver.Driver{"postgres": testDriver{}}, ConfigPath: conf, TabsPath: kept, Update: func(fn func()) { fn() }})
		if next.reopens() {
			t.Error("the next launch has a closed tab to bring back")
		}
		next.reopen()
		if len(next.tabs) != 1 {
			t.Errorf("the next launch has %d tabs, want the open one", len(next.tabs))
		}
	})
}
