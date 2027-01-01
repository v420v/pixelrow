package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/locales"
)

func TestHidingTheSidebar(t *testing.T) {
	// click clicks the button that hides the sidebar, or shows it again, and lets the sidebar come to rest.
	click := func(t *testing.T, w *sideWindow, label string) {
		t.Helper()
		if err := w.tester.Click(label); err != nil {
			t.Fatal(err)
		}
		w.settle()
	}
	// hidden returns a window of one query whose sidebar is hidden.
	hidden := func(t *testing.T) *sideWindow {
		t.Helper()
		w := newSideWindow(t, 1)
		click(t, w, locales.SidebarHide())
		return w
	}
	// search returns where the search field of the sidebar is, and whether any of it is in the window.
	search := func(w *sideWindow) (ui.Rect, bool) {
		at, ok := w.tester.Find(locales.SidebarSearch())
		return at, ok && at.X+at.W > 0
	}

	t.Run("hides the sidebar when its button is clicked", func(t *testing.T) {
		if _, shows := search(hidden(t)); shows {
			t.Error("the sidebar still shows")
		}
	})
	t.Run("gives the tabs the room of the hidden sidebar", func(t *testing.T) {
		w := hidden(t)
		at, ok := w.tester.Find(w.query(1).title)
		if !ok || at.X >= w.a.sidebarWidth {
			t.Errorf("the tab is at %v, found: %v, want it left of where the sidebar ended, at %v", at.X, ok, w.a.sidebarWidth)
		}
	})
	t.Run("shows the sidebar again when its button is clicked", func(t *testing.T) {
		w := newSideWindow(t, 1)
		rest, _ := search(w)
		click(t, w, locales.SidebarHide())
		click(t, w, locales.SidebarShow())
		if at, shows := search(w); !shows || at != rest {
			t.Errorf("the search field of the sidebar is at %v, in the window: %v, want it back at %v", at, shows, rest)
		}
	})
	t.Run("slides the sidebar in from the window's left edge as it shows", func(t *testing.T) {
		w := newSideWindow(t, 1)
		rest, _ := search(w)
		click(t, w, locales.SidebarHide())
		if err := w.tester.Click(locales.SidebarShow()); err != nil {
			t.Fatal(err)
		}
		w.tester.Advance(sidebarGlide / 4)
		w.tester.Frame()
		// What is past the window's edge is not found, so the field is told by where it ends.
		if at, shows := search(w); !shows || at.X+at.W >= rest.X+rest.W {
			t.Errorf("on its way the search field of the sidebar is at %v, in the window: %v, want it to end left of where it rests, at %v", at, shows, rest)
		}
	})
	t.Run("keeps the button that hides the sidebar where it is as the sidebar hides", func(t *testing.T) {
		w := newSideWindow(t, 1)
		// A window with its buttons on the left, as on macOS.
		w.tester.SetTitleBar(ui.TitleBar{Height: 52, Left: 73, Bottom: 33})
		w.settle()
		before, _ := w.tester.Find(locales.SidebarHide())
		click(t, w, locales.SidebarHide())
		if after, ok := w.tester.Find(locales.SidebarShow()); !ok || after != before || before.X < 73 {
			t.Errorf("the button is at %v, found: %v, and was at %v, want both the same, after the window's buttons", after, ok, before)
		}
	})
	t.Run("starts the tabs after the button that shows the sidebar again", func(t *testing.T) {
		w := hidden(t)
		button, _ := w.tester.Find(locales.SidebarShow())
		if at, _ := w.tester.Find(w.query(1).title); at.X < button.X+button.W {
			t.Errorf("the tab is at %v, want it after the button, which ends at %v", at.X, button.X+button.W)
		}
	})
	t.Run("keeps the space in view, and its tabs, as the sidebar hides and shows", func(t *testing.T) {
		// The query is of the space Shop, which comes after that of the connections without a space.
		w := newSideWindow(t, 1)
		click(t, w, locales.SidebarHide())
		click(t, w, locales.SidebarShow())
		if got := w.a.connections.space(); got != "Shop" || !w.tester.HasText("Query 1") {
			t.Errorf("the space in view is %q, want Shop, and the window shows %q", got, w.tester.Texts())
		}
	})
	t.Run("keeps where the tree is scrolled to as the sidebar hides and shows", func(t *testing.T) {
		var conf strings.Builder
		for i := range 60 {
			fmt.Fprintf(&conf, "[connections.c%d]\nhost = \"h\"\n", i)
		}
		path := filepath.Join(t.TempDir(), "config.toml")
		if err := os.WriteFile(path, []byte(conf.String()), 0o600); err != nil {
			t.Fatal(err)
		}
		a := New(Options{Drivers: map[string]driver.Driver{"postgres": testDriver{}}, ConfigPath: path, Update: func(fn func()) { fn() }})
		w := &sideWindow{t: t, a: a, tester: ui.NewTester(a.View, sideWidth, sideHeight)}
		w.settle()
		a.connections.scroll("").Y = 120
		w.settle()
		click(t, w, locales.SidebarHide())
		click(t, w, locales.SidebarShow())
		if got := a.connections.scroll("").Y; got != 120 {
			t.Errorf("the tree is scrolled to %v, want 120, where it was", got)
		}
	})
}
