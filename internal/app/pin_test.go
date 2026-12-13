package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/locales"
)

func TestPinnedTabs(t *testing.T) {
	// pinned returns a window of n queries with those of numbers pinned from their menus, in that order.
	pinned := func(t *testing.T, n int, numbers ...int) *sideWindow {
		t.Helper()
		w := newSideWindow(t, n)
		for _, number := range numbers {
			if err := w.choose(number, locales.TabsPin()); err != nil {
				t.Fatal(err)
			}
		}
		return w
	}
	// closes reports whether the tab of the query number has the button that closes it.
	closes := func(w *sideWindow, number int) bool {
		tb := w.query(number)
		_, ok := w.tester.Find(locales.TabsCloseNamed(tb.conn, tb.title))
		return ok
	}

	t.Run("from the menu of a tab", func(t *testing.T) {
		t.Run("puts a pinned tab before the tabs that are not pinned", func(t *testing.T) {
			pinned(t, 3, 3).shows(">[3] 1 2")
		})
		t.Run("puts a pinned tab after the tabs pinned before it", func(t *testing.T) {
			pinned(t, 4, 3, 4).shows(">3 [4] 1 2")
		})
		t.Run("shows a pin on a pinned tab in place of the button that closes it", func(t *testing.T) {
			w := pinned(t, 2, 1)
			tb := w.query(1)
			if _, pin := w.tester.Find(locales.TabsUnpinNamed(tb.conn, tb.title)); closes(w, 1) || !pin {
				t.Errorf("the pinned tab has its pin: %v, and the button that closes it: %v, want the pin alone", pin, closes(w, 1))
			}
			if !closes(w, 2) {
				t.Error("the tab that is not pinned has no button that closes it")
			}
		})
		t.Run("puts a tab that is unpinned before the tabs that are not pinned, as one of them", func(t *testing.T) {
			w := pinned(t, 3, 2, 3)
			if err := w.choose(2, locales.TabsUnpin()); err != nil {
				t.Fatal(err)
			}
			w.shows(">[3] 2 1")
			if !closes(w, 2) {
				t.Error("the tab that was unpinned has no button that closes it")
			}
		})
		t.Run("unpins a tab whose pin is clicked", func(t *testing.T) {
			w := pinned(t, 2, 2)
			tb := w.query(2)
			if err := w.tester.Click(locales.TabsUnpinNamed(tb.conn, tb.title)); err != nil {
				t.Fatal(err)
			}
			w.settle()
			if tb.pinned {
				t.Error("the tab is still pinned")
			}
		})
		t.Run("closes a pinned tab from its menu", func(t *testing.T) {
			w := pinned(t, 2, 1)
			if err := w.choose(1, locales.TabsClose()); err != nil {
				t.Fatal(err)
			}
			w.shows(">[2]")
		})
	})

	t.Run("in the order of the tabs", func(t *testing.T) {
		t.Run("keeps a tab that is not pinned after the pinned tabs when it is let go on one", func(t *testing.T) {
			w := pinned(t, 3, 3)
			at, _ := w.tester.Find("Query 3")
			w.drag(2, at.X+at.W/2, at.Y+at.H/2)
			w.shows(">[3] 1 2")
		})
		t.Run("keeps the pinned tabs in their order when one is let go on a tab that is not pinned", func(t *testing.T) {
			w := pinned(t, 4, 1, 2)
			at, _ := w.tester.Find("Query 3")
			w.drag(1, at.X+at.W/2, at.Y+at.H/2)
			w.shows(">1 2 3 [4]")
		})
		t.Run("moves a pinned tab among the pinned tabs", func(t *testing.T) {
			w := pinned(t, 3, 1, 2)
			at, _ := w.tester.Find("Query 1")
			w.drag(2, at.X+at.W/2, at.Y+at.H/2)
			w.shows(">2 1 [3]")
		})
	})

	t.Run("leaves the pinned tabs open when Close Tabs closes the tabs of the space", func(t *testing.T) {
		w := pinned(t, 3, 2)
		if err := w.tester.Click(locales.SidebarCloseTabs()); err != nil {
			t.Fatal(err)
		}
		w.settle()
		w.shows(">[2]")
	})
	t.Run("has nothing for Close Tabs to close in a space whose tabs are all pinned", func(t *testing.T) {
		w := pinned(t, 2, 1, 2)
		if w.a.connections.canSweep() {
			t.Error("Close Tabs has tabs to close, want none")
		}
	})
	t.Run("comes to another pane when it is let go on a tab there that is not pinned", func(t *testing.T) {
		w := pinned(t, 3, 1)
		x, y := w.spot(0, 0.9, 0.5)
		w.drag(3, x, y)
		at, _ := w.tester.Find("Query 3")
		w.drag(1, at.X+at.W/2, at.Y+at.H/2)
		if w.query(1).area != w.query(3).area || !w.query(1).pinned {
			t.Errorf("the pinned tab is in the area %d, pinned: %v, want the area %d of the tab it was let go on", w.query(1).area, w.query(1).pinned, w.query(3).area)
		}
	})

	t.Run("comes back pinned at the next launch", func(t *testing.T) {
		dir := t.TempDir()
		conf, kept := filepath.Join(dir, "config.toml"), filepath.Join(dir, "tabs.json")
		if err := os.WriteFile(conf, []byte("[connections.shop]\nhost = \"h\"\nspace = \"Shop\"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		start := func() *sideWindow {
			a := New(Options{Drivers: map[string]driver.Driver{"postgres": testDriver{}}, ConfigPath: conf, TabsPath: kept, Update: func(fn func()) { fn() }})
			w := &sideWindow{t: t, a: a, tester: ui.NewTester(a.View, sideWidth, sideHeight)}
			w.settle()
			return w
		}
		first := start()
		for range 3 {
			first.a.newQuery("shop")
		}
		first.settle()
		if err := first.choose(3, locales.TabsPin()); err != nil {
			t.Fatal(err)
		}
		first.a.Close()
		second := start()
		second.shows(">[3] 1 2")
		if !second.query(3).pinned || second.query(1).pinned {
			t.Errorf("the query 3 came back pinned: %v, and the query 1: %v, want the query 3 alone", second.query(3).pinned, second.query(1).pinned)
		}
	})
}
