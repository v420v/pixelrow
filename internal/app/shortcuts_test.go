package app

import (
	"cmp"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/config"
	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/locales"
)

// threeSpaces is a config file of the spaces Shop, Blog and Logs, in that order, with a connection each named as its space in lower case.
const threeSpaces = "[connections.shop]\nhost = \"h\"\nspace = \"Shop\"\n[connections.blog]\nhost = \"h\"\nspace = \"Blog\"\n[connections.logs]\nhost = \"h\"\nspace = \"Logs\"\n"

// keysWindow is the app in a window on the config file at path, which holds config.
// What the app hands back from another goroutine waits in updates, for the test to run on its own.
type keysWindow struct {
	*sideWindow
	path    string
	updates chan func()
}

func newKeysWindow(t *testing.T, config string) *keysWindow {
	t.Helper()
	w := &keysWindow{path: filepath.Join(t.TempDir(), "config.toml"), updates: make(chan func(), 8)}
	if err := os.WriteFile(w.path, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	a := New(Options{Drivers: map[string]driver.Driver{"postgres": testDriver{}}, ConfigPath: w.path, Update: func(fn func()) { w.updates <- fn }})
	w.sideWindow = &sideWindow{t: t, a: a, tester: ui.NewTester(a.View, sideWidth, sideHeight)}
	w.settle()
	return w
}

func (w *keysWindow) write(config string) {
	w.t.Helper()
	if err := os.WriteFile(w.path, []byte(config), 0o600); err != nil {
		w.t.Fatal(err)
	}
}

// press presses a key and lets the window come to rest.
func (w *sideWindow) press(mods ui.Modifiers, key ui.Key) {
	w.tester.Key(mods, key)
	w.settle()
}

// typeIn types text into what has the keyboard.
// The driver of the window opens no database for completion to read the tables of.
func (w *sideWindow) typeIn(text string) {
	for _, tb := range w.a.tabs {
		tb.pane.Complete = nil
	}
	w.tester.Type(text)
	w.settle()
}

// inEditor fails the test unless the keyboard is in the editor of a query, which is where the rule under test presses its keys.
func (w *sideWindow) inEditor() {
	w.t.Helper()
	if !w.tester.Focused("SQL") {
		w.t.Fatal("the keyboard is not in the editor of a query")
	}
}

func TestKeyboardShortcuts(t *testing.T) {
	// split returns a window with the first query in a pane at the top, and the other three in one below it, which has the focus.
	// One above the other, so that the three tabs fit the window with the wider letters of another system.
	split := func(t *testing.T) *sideWindow {
		w := newSideWindow(t, 4)
		x, y := w.spot(0, 0.5, 0.1)
		w.drag(1, x, y)
		// In the editor, which takes the keyboard.
		x, y = w.spot(1, 0.5, 0.2)
		w.tester.ClickAt(x, y)
		w.shows("[1] / >2 3 [4]")
		return w
	}
	show := func(w *sideWindow, number int) {
		w.a.show(slices.Index(w.a.tabs, w.query(number)))
		w.settle()
	}

	t.Run("closing a tab", func(t *testing.T) {
		tests := []struct {
			name string
			// front is the query in front when the key is pressed, of the four that split opens.
			front int
		}{
			{name: "⌘W closes the last tab of a pane as a click on its close button does", front: 4},
			{name: "⌘W closes a tab between two others as a click on its close button does", front: 3},
			{name: "⌘W closes the first tab of a pane as a click on its close button does", front: 2},
			{name: "⌘W closes a tab alone in its pane, and the pane with it, as a click on its close button does", front: 1},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				keyed, clicked := split(t), split(t)
				show(keyed, tt.front)
				show(clicked, tt.front)
				keyed.press(ui.Cmd, ui.KeyW)
				if err := clicked.tester.Click(locales.TabsCloseNamed("shop", clicked.query(tt.front).title)); err != nil {
					t.Fatal(err)
				}
				clicked.settle()
				if len(keyed.a.tabs) != 3 {
					t.Fatalf("⌘W left %d tabs of 4", len(keyed.a.tabs))
				}
				if got, want := keyed.layout(), clicked.layout(); got != want {
					t.Errorf("⌘W leaves the panes as %q, and the close button as %q", got, want)
				}
			})
		}
		t.Run("⌘W closes the tab while the keyboard is in the editor", func(t *testing.T) {
			w := newSideWindow(t, 2)
			w.inEditor()
			w.press(ui.Cmd, ui.KeyW)
			w.shows(">[1]")
		})
		t.Run("⌘W leaves a pinned tab open", func(t *testing.T) {
			w := newSideWindow(t, 2)
			w.a.pin(w.query(2).id, true)
			w.shows(">[2] 1")
			w.press(ui.Cmd, ui.KeyW)
			if len(w.a.tabs) != 2 {
				t.Errorf("⌘W left %d tabs of 2", len(w.a.tabs))
			}
		})
		t.Run("⌘W does nothing when no tab is open", func(t *testing.T) {
			w := newSideWindow(t, 0)
			w.press(ui.Cmd, ui.KeyW)
			if !w.tester.HasText(locales.TabsEmpty()) {
				t.Errorf("the window shows %q", w.tester.Texts())
			}
		})
		t.Run("⌘W leaves the tabs of a space that is not in view open", func(t *testing.T) {
			w := newKeysWindow(t, threeSpaces)
			w.a.newQuery("shop")
			w.settle()
			w.a.connections.show(1)
			w.settle()
			w.press(ui.Cmd, ui.KeyW)
			if len(w.a.tabs) != 1 {
				t.Errorf("⌘W closed a tab of the space Shop from the space %q", w.a.connections.space())
			}
		})
	})

	t.Run("going from tab to tab", func(t *testing.T) {
		// chord is the keys of one way to go to the next tab and to the previous.
		type chord struct {
			name               string
			nextMods, backMods ui.Modifiers
			next, back         ui.Key
		}
		chords := []chord{
			{name: "⌘⇧] and ⌘⇧[", nextMods: ui.Cmd | ui.Shift, next: ui.KeyBracketRight, backMods: ui.Cmd | ui.Shift, back: ui.KeyBracketLeft},
			{name: "Ctrl+Tab and Ctrl+Shift+Tab", nextMods: ui.Ctrl, next: ui.KeyTab, backMods: ui.Ctrl | ui.Shift, back: ui.KeyTab},
		}
		tests := []struct {
			name string
			// keys are pressed one after another, 1 for the next tab and -1 for the previous.
			keys []int
			want string
		}{
			{name: "shows the previous tab of the pane with the focus", keys: []int{-1}, want: "[1] / >2 [3] 4"},
			{name: "goes around from the last tab of the pane to its first, and not to another pane", keys: []int{1}, want: "[1] / >[2] 3 4"},
			{name: "goes around from the first tab of the pane to its last, and not to another pane", keys: []int{1, -1}, want: "[1] / >2 3 [4]"},
			{name: "shows the next tab of the pane with the focus", keys: []int{-1, -1, 1}, want: "[1] / >2 [3] 4"},
		}
		for _, ch := range chords {
			t.Run("with "+ch.name, func(t *testing.T) {
				for _, tt := range tests {
					t.Run(tt.name, func(t *testing.T) {
						w := split(t)
						w.inEditor()
						for _, n := range tt.keys {
							if n > 0 {
								w.press(ch.nextMods, ch.next)
							} else {
								w.press(ch.backMods, ch.back)
							}
						}
						w.shows(tt.want)
					})
				}
			})
		}
		t.Run("leaves a tab alone in its pane in front", func(t *testing.T) {
			w := split(t)
			x, y := w.spot(0, 0.5, 0.5)
			w.tester.ClickAt(x, y)
			w.shows(">[1] / 2 3 [4]")
			w.press(ui.Ctrl, ui.KeyTab)
			w.shows(">[1] / 2 3 [4]")
		})
		t.Run("types in the tab that came to the front", func(t *testing.T) {
			w := newSideWindow(t, 3)
			w.press(ui.Ctrl|ui.Shift, ui.KeyTab)
			w.shows(">1 [2] 3")
			w.typeIn("x")
			for number := 1; number <= 3; number++ {
				want := map[bool]string{true: "x", false: ""}[number == 2]
				if got := w.query(number).pane.editor.Buffer.String(); got != want {
					t.Errorf("the query %d holds %q, want %q", number, got, want)
				}
			}
		})
	})

	t.Run("going from space to space", func(t *testing.T) {
		tests := []struct {
			name string
			// keys are pressed one after another, 1 for ⌘⌥→ and -1 for ⌘⌥←, from the space Shop, the first of three.
			keys []int
			want string
		}{
			{name: "⌘⌥→ moves to the next space", keys: []int{1}, want: "Blog"},
			{name: "⌘⌥→ moves one space at a time", keys: []int{1, 1}, want: "Logs"},
			{name: "⌘⌥→ stops at the last space", keys: []int{1, 1, 1}, want: "Logs"},
			{name: "⌘⌥← moves to the previous space", keys: []int{1, 1, -1}, want: "Blog"},
			{name: "⌘⌥← stops at the first space", keys: []int{-1}, want: "Shop"},
		}
		step := func(w *keysWindow, n int) {
			key := ui.KeyRight
			if n < 0 {
				key = ui.KeyLeft
			}
			w.press(ui.Cmd|ui.Alt, key)
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				w := newKeysWindow(t, threeSpaces)
				for _, n := range tt.keys {
					step(w, n)
				}
				if got := w.a.connections.space(); got != tt.want {
					t.Errorf("the space in view is %q, want %q", got, tt.want)
				}
			})
		}
		t.Run("moves a space further for each key pressed before the sidebar arrives", func(t *testing.T) {
			w := newKeysWindow(t, threeSpaces)
			w.tester.Key(ui.Cmd|ui.Alt, ui.KeyRight)
			w.tester.Frame()
			w.tester.Key(ui.Cmd|ui.Alt, ui.KeyRight)
			w.settle()
			if got := w.a.connections.space(); got != "Logs" {
				t.Errorf("the space in view is %q, want Logs", got)
			}
		})
		t.Run("shows the tabs of the space moved to, as after a swipe", func(t *testing.T) {
			w := newKeysWindow(t, threeSpaces)
			w.a.newQuery("blog")
			w.a.newQuery("shop")
			w.settle()
			if !w.tester.HasText("Query 2") || w.tester.HasText("Query 1") {
				t.Fatalf("the space Shop shows %q", w.tester.Texts())
			}
			step(w, 1)
			if !w.tester.HasText("Query 1") || w.tester.HasText("Query 2") {
				t.Errorf("the space Blog shows %q", w.tester.Texts())
			}
			step(w, 1)
			if !w.tester.HasText(locales.TabsEmpty()) {
				t.Errorf("the space Logs, which has no tab, shows %q", w.tester.Texts())
			}
		})
		t.Run("moves while the keyboard is in the editor, and leaves the caret where it is", func(t *testing.T) {
			w := newKeysWindow(t, threeSpaces)
			w.a.newQuery("shop")
			w.settle()
			w.inEditor()
			w.typeIn("ab")
			step(w, 1)
			if got := w.a.connections.space(); got != "Blog" {
				t.Errorf("the space in view is %q, want Blog", got)
			}
			step(w, -1)
			w.typeIn("c")
			if got := w.query(1).pane.editor.Buffer.String(); got != "abc" {
				t.Errorf("the editor holds %q, want what was typed at the caret: abc", got)
			}
		})
		t.Run("moves while the sidebar is hidden, and shows the space moved to when the sidebar comes back", func(t *testing.T) {
			w := newKeysWindow(t, threeSpaces)
			w.a.newQuery("blog")
			w.a.connections.show(0)
			w.settle()
			w.a.connections.toggle()
			w.settle()
			step(w, 1)
			if got := w.a.connections.space(); got != "Blog" || !w.tester.HasText("Query 1") {
				t.Errorf("the space in view is %q, and the window shows %q", got, w.tester.Texts())
			}
			w.a.connections.toggle()
			w.settle()
			if r, ok := w.tester.Find("BLOG"); !ok || r.W <= 0 || r.X < 0 || r.X >= w.a.sidebarWidth {
				t.Errorf("the sidebar that came back does not show the space Blog: %q", w.tester.Texts())
			}
		})
		t.Run("leaves ⌘⌥→ to the search field of the sidebar while the keyboard is in it", func(t *testing.T) {
			w := newKeysWindow(t, threeSpaces)
			w.press(ui.Cmd|ui.Shift, ui.KeyF)
			step(w, 1)
			if got := w.a.connections.space(); got != "Shop" {
				t.Errorf("the space in view is %q, want Shop still", got)
			}
		})
		t.Run("moves to a space that a reload added while the sidebar was hidden, and stays there when the sidebar comes back", func(t *testing.T) {
			w := newKeysWindow(t, "[connections.shop]\nhost = \"h\"\nspace = \"Shop\"\n")
			w.a.connections.toggle()
			w.settle()
			w.write(threeSpaces)
			w.tester.Key(ui.Cmd|ui.Shift, ui.KeyR)
			(<-w.updates)()
			w.settle()
			step(w, 1)
			step(w, 1)
			if got := w.a.connections.space(); got != "Logs" {
				t.Fatalf("the space in view is %q, want Logs", got)
			}
			w.a.connections.toggle()
			w.settle()
			if got := w.a.connections.space(); got != "Logs" {
				t.Errorf("the space in view is %q once the sidebar is back, want Logs", got)
			}
			if r, ok := w.tester.Find("LOGS"); !ok || r.W <= 0 || r.X < 0 || r.X >= w.a.sidebarWidth {
				t.Errorf("the sidebar that came back does not show the space Logs: %q", w.tester.Texts())
			}
		})
		t.Run("does nothing with one space", func(t *testing.T) {
			w := newKeysWindow(t, "[connections.shop]\nhost = \"h\"\nspace = \"Shop\"\n")
			step(w, 1)
			step(w, -1)
			if got := w.a.connections.space(); got != "Shop" || w.a.connections.pager.Scrolling() {
				t.Errorf("the space in view is %q, and the sidebar is sliding: %v", got, w.a.connections.pager.Scrolling())
			}
		})
	})

	t.Run("searching the sidebar", func(t *testing.T) {
		searching := func(t *testing.T, w *sideWindow) {
			t.Helper()
			if !w.tester.Focused(locales.SidebarSearch()) {
				t.Fatal("the keyboard is not in the search field")
			}
			w.typeIn("sh")
			if got := w.a.connections.search; got != "sh" {
				t.Errorf("the search field holds %q, want what was typed: sh", got)
			}
		}
		t.Run("⌘⇧F puts the keyboard in the search field", func(t *testing.T) {
			w := newSideWindow(t, 0)
			w.press(ui.Cmd|ui.Shift, ui.KeyF)
			searching(t, w)
		})
		t.Run("⌘⇧F takes the keyboard from the editor, which keeps its text", func(t *testing.T) {
			w := newSideWindow(t, 1)
			w.inEditor()
			w.press(ui.Cmd|ui.Shift, ui.KeyF)
			searching(t, w)
			if got := w.query(1).pane.editor.Buffer.String(); got != "" {
				t.Errorf("the editor holds %q", got)
			}
		})
		t.Run("⌘⇧F shows a hidden sidebar first", func(t *testing.T) {
			w := newSideWindow(t, 1)
			w.a.connections.toggle()
			w.settle()
			if w.tester.HasText("SHOP") {
				t.Fatalf("the hidden sidebar shows in %q", w.tester.Texts())
			}
			w.press(ui.Cmd|ui.Shift, ui.KeyF)
			if w.a.connections.hidden || !w.tester.HasText("SHOP") {
				t.Fatalf("the sidebar is hidden: %v, and the window shows %q", w.a.connections.hidden, w.tester.Texts())
			}
			searching(t, w)
		})
	})

	t.Run("searching the sidebar as it slides", func(t *testing.T) {
		t.Run("⌘⇧F puts the keyboard in the search field of a sidebar already on its way in", func(t *testing.T) {
			w := newSideWindow(t, 1)
			w.a.connections.toggle()
			w.settle()
			w.a.connections.toggle()
			w.tester.Advance(sidebarGlide / 4)
			w.tester.Frame()
			w.press(ui.Cmd|ui.Shift, ui.KeyF)
			if !w.tester.Focused(locales.SidebarSearch()) {
				t.Error("the keyboard is not in the search field")
			}
		})
		t.Run("leaves the keyboard to the editor when the sidebar is hidden again before it arrives, and shown later", func(t *testing.T) {
			w := newSideWindow(t, 1)
			w.a.connections.toggle()
			w.settle()
			w.tester.Key(ui.Cmd|ui.Shift, ui.KeyF)
			w.tester.Advance(sidebarGlide / 4)
			w.tester.Frame()
			w.a.connections.toggle()
			w.settle()
			w.a.connections.toggle()
			w.settle()
			w.inEditor()
		})
	})

	t.Run("reloading the config file", func(t *testing.T) {
		added := threeSpaces + "[connections.added]\nhost = \"h\"\nspace = \"Shop\"\n"
		tests := []struct {
			name   string
			config string
		}{
			{name: "⌘⇧R shows a connection added to the file, as Reload does", config: added},
			{name: "⌘⇧R says what is wrong with the file, as Reload does", config: "[connections.shop]\nhost = \n"},
			{name: "⌘⇧R says which connection of the file is wrong, as Reload does", config: "[connections.shop]\nkind = \"nothing\"\n"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				keyed, clicked := newKeysWindow(t, threeSpaces), newKeysWindow(t, threeSpaces)
				keyed.write(tt.config)
				clicked.write(tt.config)
				keyed.tester.Key(ui.Cmd|ui.Shift, ui.KeyR)
				if err := clicked.tester.Click(locales.SidebarReload()); err != nil {
					t.Fatal(err)
				}
				for _, w := range []*keysWindow{keyed, clicked} {
					(<-w.updates)()
					w.settle()
				}
				// The file of each window is in a folder of its own, which an error names.
				got, want := keyed.a.connections.loadErr, clicked.a.connections.loadErr
				if (got == nil) != (want == nil) {
					t.Fatalf("⌘⇧R fails with %v, and Reload with %v", got, want)
				}
				if got == nil && !keyed.tester.HasText("added") {
					t.Errorf("the sidebar does not show the connection added: %q", keyed.tester.Texts())
				}
				if got != nil && !keyed.tester.HasText(locales.SidebarConfigReadFailed(got.Error())) {
					t.Errorf("the sidebar does not say %q: %q", got, keyed.tester.Texts())
				}
				if got, want := len(keyed.tester.Texts()), len(clicked.tester.Texts()); got != want {
					t.Errorf("the window shows %d texts after ⌘⇧R, and %d after Reload", got, want)
				}
			})
		}
	})

	t.Run("opening the history", func(t *testing.T) {
		t.Run("⌘⇧Y opens History in a query, and closes it again", func(t *testing.T) {
			w := newSideWindow(t, 1)
			w.inEditor()
			w.press(ui.Cmd|ui.Shift, ui.KeyY)
			if !w.query(1).pane.historyOpen || !w.tester.HasText(locales.HistoryEmpty()) {
				t.Fatalf("the history is open: %v, and the window shows %q", w.query(1).pane.historyOpen, w.tester.Texts())
			}
			w.press(ui.Cmd|ui.Shift, ui.KeyY)
			if w.query(1).pane.historyOpen || w.tester.HasText(locales.HistoryEmpty()) {
				t.Errorf("the history is open: %v, and the window shows %q", w.query(1).pane.historyOpen, w.tester.Texts())
			}
		})
		t.Run("⌘⇧Y opens History in the query of the pane with the focus, and no other", func(t *testing.T) {
			w := split(t)
			w.press(ui.Cmd|ui.Shift, ui.KeyY)
			if first, fourth := w.query(1).pane.historyOpen, w.query(4).pane.historyOpen; first || !fourth {
				t.Errorf("the history is open on the left: %v, and in the pane with the focus: %v", first, fourth)
			}
		})
		t.Run("⌘⇧Y does nothing on a table", func(t *testing.T) {
			w := newSideWindow(t, 0)
			tb := w.a.tableTab("shop", "", "public", "orders", "", testDriver{})
			w.settle()
			w.press(ui.Cmd|ui.Shift, ui.KeyY)
			if tb.pane.historyOpen {
				t.Error("the history of a table is open")
			}
		})
		t.Run("⌘⇧Y does nothing on a diagram", func(t *testing.T) {
			w := newSideWindow(t, 0)
			tb := w.a.diagramTab("shop", "", "public")
			// The diagram reads its tables as it shows, and what it hands back is left here.
			held := make(chan func(), 8)
			tb.diagram.update = func(fn func()) { held <- fn }
			tb.diagram.dial = func(context.Context) (driver.Conn, error) { return nil, errors.New("no database") }
			w.settle()
			w.press(ui.Cmd|ui.Shift, ui.KeyY)
			if tb.pane.historyOpen {
				t.Error("the history of a diagram is open")
			}
		})
	})

	t.Run("changing the keys in the config file", func(t *testing.T) {
		added := threeSpaces + "[connections.added]\nhost = \"h\"\nspace = \"Shop\"\n"
		// keyed returns a window on a file with the lines of keys in its [keys] table, with two queries of shop open, the second in front with the keyboard.
		keyed := func(t *testing.T, keys string) *keysWindow {
			t.Helper()
			w := newKeysWindow(t, threeSpaces+"[keys]\n"+keys)
			if err := w.a.connections.loadErr; err != nil {
				t.Fatal(err)
			}
			for range 2 {
				w.a.newQuery("shop")
			}
			for _, tb := range w.a.tabs {
				// A database that cannot be reached ends a run with an error, which is all these rules need of one.
				tb.pane.open = func(context.Context) (driver.Conn, error) { return nil, errors.New("no database") }
			}
			w.settle()
			w.inEditor()
			return w
		}
		front := func(w *keysWindow) *tab { return w.a.tabs[w.a.active] }
		// ran returns the query the tab in front ran last, and "" when it ran none to its end.
		ran := func(w *keysWindow) string {
			if h := front(w).pane.history; len(h.entries) > 0 {
				return h.entries[0].sql
			}
			return ""
		}

		t.Run("run = \"cmd+r\" makes ⌘R run the statement, and ⌘Enter run nothing, with the keyboard in the editor", func(t *testing.T) {
			w := keyed(t, "run = \"cmd+r\"\n")
			w.typeIn("SELECT 1")
			w.inEditor()
			w.press(ui.Cmd, ui.KeyEnter)
			if front(w).pane.running {
				t.Fatal("⌘Enter runs the statement")
			}
			w.chord("cmd+r")
			if got := w.handed() && ran(w) == "SELECT 1"; !got {
				t.Errorf("⌘R ran %q, want SELECT 1", ran(w))
			}
		})

		t.Run("every action takes another key", func(t *testing.T) {
			tests := []struct {
				name string
				// keys is the line of the [keys] table, and press the key it gives the action.
				keys, press string
				// before readies the window for the action, and did tells whether it was done.
				before func(w *keysWindow)
				did    func(w *keysWindow) bool
				// hands is set for an action that ends on another goroutine, which did is asked of once it has.
				hands bool
			}{
				{
					name: "new_query opens a query on the selected connection",
					keys: `new_query = "cmd+alt+n"`, press: "cmd+alt+n",
					before: func(w *keysWindow) { w.a.connections.selected = "shop" },
					did:    func(w *keysWindow) bool { return len(w.a.tabs) == 3 },
				},
				{
					name: "reopen_tab reopens the tab closed last",
					keys: `reopen_tab = "cmd+alt+z"`, press: "cmd+alt+z",
					before: func(w *keysWindow) { w.a.closeTab(w.a.active) },
					did:    func(w *keysWindow) bool { return len(w.a.tabs) == 2 },
				},
				{
					name: "close_tab closes the tab",
					keys: `close_tab = "cmd+alt+w"`, press: "cmd+alt+w",
					did: func(w *keysWindow) bool { return len(w.a.tabs) == 1 },
				},
				{
					name: "next_tab goes to the next tab",
					keys: `next_tab = "cmd+alt+]"`, press: "cmd+alt+]",
					did: func(w *keysWindow) bool { return front(w) == w.query(1) },
				},
				{
					name: "previous_tab goes to the previous tab",
					keys: `previous_tab = "cmd+alt+["`, press: "cmd+alt+[",
					did: func(w *keysWindow) bool { return front(w) == w.query(1) },
				},
				{
					name: "next_space goes to the next space",
					keys: `next_space = "cmd+alt+l"`, press: "cmd+alt+l",
					did: func(w *keysWindow) bool { return w.a.connections.space() == "Blog" },
				},
				{
					name: "previous_space goes to the previous space",
					keys: `previous_space = "cmd+alt+j"`, press: "cmd+alt+j",
					before: func(w *keysWindow) { w.a.connections.show(1) },
					did:    func(w *keysWindow) bool { return w.a.connections.space() == "Shop" },
				},
				{
					name: "search puts the keyboard in the search field of the sidebar",
					keys: `search = "cmd+alt+s"`, press: "cmd+alt+s",
					did: func(w *keysWindow) bool { return w.tester.Focused(locales.SidebarSearch()) },
				},
				{
					name: "reload reads the config file again",
					keys: `reload = "f5"`, press: "f5",
					before: func(w *keysWindow) { w.write(added + "[keys]\nreload = \"f5\"\n") },
					did:    func(w *keysWindow) bool { return w.tester.HasText("added") },
					hands:  true,
				},
				{
					name: "run runs the statement the caret is in",
					keys: `run = "cmd+r"`, press: "cmd+r",
					before: func(w *keysWindow) { w.typeIn("SELECT 1; SELECT 2") },
					did:    func(w *keysWindow) bool { return ran(w) == "SELECT 2" },
					hands:  true,
				},
				{
					name: "run_all runs every statement",
					keys: `run_all = "cmd+alt+r"`, press: "cmd+alt+r",
					before: func(w *keysWindow) { w.typeIn("SELECT 1; SELECT 2") },
					did:    func(w *keysWindow) bool { return ran(w) == "SELECT 1; SELECT 2" },
					hands:  true,
				},
				{
					name: "commit commits the edits",
					keys: `commit = "cmd+alt+s"`, press: "cmd+alt+s",
					before: func(w *keysWindow) { w.events().setCell(cell{0, colNote}, text("other")) },
					did:    func(w *keysWindow) bool { return front(w).pane.running },
				},
				{
					name: "history opens History",
					keys: `history = "cmd+alt+y"`, press: "cmd+alt+y",
					did: func(w *keysWindow) bool { return front(w).pane.historyOpen },
				},
			}
			if len(tests) != len(actions) {
				t.Errorf("%d actions have a case that presses another key, of %d", len(tests), len(actions))
			}
			for _, tt := range tests {
				t.Run(tt.name, func(t *testing.T) {
					w := keyed(t, tt.keys+"\n")
					if tt.before != nil {
						tt.before(w)
						w.settle()
					}
					if tt.did(w) {
						t.Fatal("the action is done before the key is pressed")
					}
					w.chord(tt.press)
					if tt.hands && !w.handed() {
						t.Fatalf("%s started nothing", tt.press)
					}
					if !tt.did(w) {
						t.Errorf("%s did not do it: the window shows %q", tt.press, w.tester.Texts())
					}
				})
			}
		})

		t.Run("run = \"cmd+r\" makes ⌘R read the rows of a table again", func(t *testing.T) {
			w := keyed(t, "run = \"cmd+r\"\n")
			w.events()
			w.chord("cmd+r")
			if !front(w).pane.running {
				t.Error("⌘R reads no rows")
			}
		})

		t.Run("an action with an array is done by each of its keys, and no longer by the ones it had", func(t *testing.T) {
			for _, key := range []string{"cmd+alt+]", "f6"} {
				w := keyed(t, "next_tab = [\"cmd+alt+]\", \"f6\"]\n")
				w.chord(key)
				if front(w) != w.query(1) {
					t.Errorf("%s left the query 2 in front", key)
				}
			}
			for _, key := range []string{"cmd+shift+]", "ctrl+tab"} {
				w := keyed(t, "next_tab = [\"cmd+alt+]\", \"f6\"]\n")
				w.chord(key)
				if front(w) != w.query(2) {
					t.Errorf("%s still goes to the next tab", key)
				}
			}
		})

		t.Run("an action with an empty array is done by no key", func(t *testing.T) {
			w := keyed(t, "history = []\n")
			w.chord("cmd+shift+y")
			if front(w).pane.historyOpen {
				t.Error("⌘⇧Y opens History")
			}
		})

		t.Run("an action the table does not name keeps its key", func(t *testing.T) {
			w := keyed(t, "run = \"cmd+r\"\n")
			w.chord("cmd+shift+y")
			if !front(w).pane.historyOpen {
				t.Error("⌘⇧Y does not open History")
			}
		})

		t.Run("a file without the table leaves every action the keys it has by itself", func(t *testing.T) {
			w := newKeysWindow(t, threeSpaces)
			if got, want := w.a.connections.keys.of, defaultKeymap().of; !reflect.DeepEqual(got, want) {
				t.Errorf("got the keys %v, want %v", got, want)
			}
		})

		t.Run("history = \"cmd+d\" takes ⌘D from the editor, which has it back once history has another key and the file is read again", func(t *testing.T) {
			w := keyed(t, "history = \"cmd+d\"\n")
			p := front(w).pane
			w.typeIn("ab")
			w.chord("cmd+d")
			if !p.historyOpen {
				t.Fatal("⌘D does not open History")
			}
			w.chord("cmd+d")
			w.inEditor()
			w.typeIn("c")
			if got := p.editor.Buffer.String(); got != "abc" {
				t.Fatalf("the editor holds %q, want abc: ⌘D selected a word in it", got)
			}
			w.write(threeSpaces + "[keys]\nhistory = \"cmd+alt+y\"\n")
			w.chord("cmd+shift+r")
			if !w.handed() {
				t.Fatal("the file was not read again")
			}
			w.chord("cmd+d")
			if p.historyOpen {
				t.Fatal("⌘D still opens History")
			}
			w.typeIn("x")
			if got := p.editor.Buffer.String(); got != "x" {
				t.Errorf("the editor holds %q, want x in place of the word ⌘D selected", got)
			}
		})

		t.Run("a key of an action runs no command of the editor in a tab that does not have the action", func(t *testing.T) {
			w := keyed(t, "history = \"cmd+d\"\n")
			w.events()
			if err := w.tester.Click(locales.TableFilter()); err != nil {
				t.Fatal(err)
			}
			w.settle()
			p := front(w).pane
			w.typeIn("ab")
			w.chord("cmd+d")
			w.typeIn("c")
			if got := p.editor.Buffer.String(); got != "abc" || p.historyOpen {
				t.Errorf("the field of the condition holds %q, and History is open: %v, want abc and no History: ⌘D selected a word", got, p.historyOpen)
			}
		})

		t.Run("a key the file gives an action works after Reload in a tab that was already open", func(t *testing.T) {
			w := keyed(t, "")
			w.typeIn("SELECT 1")
			w.chord("cmd+r")
			if front(w).pane.running {
				t.Fatal("⌘R runs the statement before the file gives it to run")
			}
			w.write(threeSpaces + "[keys]\nrun = \"cmd+r\"\n")
			if err := w.tester.Click(locales.SidebarReload()); err != nil {
				t.Fatal(err)
			}
			if !w.handed() {
				t.Fatal("the file was not read again")
			}
			// The click left the keyboard on the button.
			x, y := w.spot(0, 0.5, 0.2)
			w.tester.ClickAt(x, y)
			w.inEditor()
			w.chord("cmd+r")
			if got := w.handed() && ran(w) == "SELECT 1"; !got {
				t.Errorf("⌘R ran %q, want SELECT 1", ran(w))
			}
		})

		t.Run("a file with an error in its keys changes no key, and the sidebar says what is wrong", func(t *testing.T) {
			tests := []struct {
				name string
				keys string
				want string
			}{
				{name: "for an action the table does not have", keys: "histry = \"cmd+y\"\n", want: `unknown action "histry": [keys] takes new_query, reopen_tab, close_tab, next_tab, previous_tab, next_space, previous_space, search, reload, run, run_all, commit, history`},
				{name: "for a key every text field uses", keys: "history = \"cmd+c\"\n", want: `action "history" cannot have the key "cmd+c", which every text field uses: write another key`},
				{name: "for the default key of another action", keys: "history = \"cmd+w\"\n", want: `the key "cmd+w" of "history" is the default key of "close_tab": give "close_tab" another key too, or [] for none`},
			}
			for _, tt := range tests {
				t.Run(tt.name, func(t *testing.T) {
					w := keyed(t, "history = \"cmd+d\"\n")
					w.write(added + "[keys]\nrun = \"cmd+r\"\n" + tt.keys)
					w.chord("cmd+shift+r")
					if !w.handed() {
						t.Fatal("the file was not read again")
					}
					if !w.tester.HasText(locales.SidebarConfigReadFailed(tt.want)) {
						t.Errorf("the sidebar does not say %q: %q", tt.want, w.tester.Texts())
					}
					if w.tester.HasText("added") {
						t.Error("the sidebar shows a connection of the file with the error")
					}
					w.chord("cmd+r")
					if front(w).pane.running {
						t.Error("⌘R runs the statement, as the file with the error has it")
					}
					w.chord("cmd+d")
					if !front(w).pane.historyOpen {
						t.Error("⌘D no longer opens History")
					}
				})
			}
		})

		t.Run("Reopen Closed Tab shows the key in effect", func(t *testing.T) {
			tests := []struct {
				name string
				keys string
				// want is the key the item shows, written as the file writes one, or "" for none.
				want string
			}{
				{name: "shows ⌘⇧T without a key in the file", want: "cmd+shift+t"},
				{name: "shows the key the file gives reopen_tab", keys: "reopen_tab = \"cmd+alt+z\"\n", want: "cmd+alt+z"},
				{name: "shows the first key of several", keys: "reopen_tab = [\"f7\", \"cmd+alt+z\"]\n", want: "f7"},
				{name: "shows no key when reopen_tab has none", keys: "reopen_tab = []\n"},
			}
			for _, tt := range tests {
				t.Run(tt.name, func(t *testing.T) {
					w := keyed(t, tt.keys)
					got, has := w.a.connections.keys.first("reopen_tab")
					if !has {
						if tt.want != "" {
							t.Errorf("the item shows no key, want %s", tt.want)
						}
						return
					}
					mods, key, err := ParseKey(cmp.Or(tt.want, "f1"))
					if err != nil {
						t.Fatal(err)
					}
					if tt.want == "" || got != (shortcut{mods: mods, key: key}) {
						t.Errorf("the item shows %+v, want %q", got, tt.want)
					}
					if err := w.choose(1, locales.TabsReopen()); err == nil || !strings.Contains(err.Error(), "disabled") {
						t.Errorf("choosing the item with no tab closed gave %v, want it disabled", err)
					}
				})
			}
		})

		t.Run("the keys the actions have by themselves", func(t *testing.T) {
			known := make([]config.Action, len(actions))
			for i, act := range actions {
				known[i] = config.Action{Name: act.name, Keys: act.keys}
			}
			t.Run("are keys the config file takes on macOS", func(t *testing.T) {
				if _, err := config.CheckKeys(nil, known, true); err != nil {
					t.Error(err)
				}
			})
			t.Run("are keys the config file takes on Windows and Linux", func(t *testing.T) {
				if _, err := config.CheckKeys(nil, known, false); err != nil {
					t.Error(err)
				}
			})
			t.Run("are each of the window or of a tab", func(t *testing.T) {
				for _, act := range actions {
					if (act.window == nil) == (act.pane == nil) {
						t.Errorf("the action %q is of the window: %v, and of a tab: %v", act.name, act.window != nil, act.pane != nil)
					}
				}
			})
			t.Run("name every key the config file can write", func(t *testing.T) {
				for _, name := range config.KeyNames() {
					if _, _, err := ParseKey("cmd+" + name); err != nil {
						t.Error(err)
					}
				}
			})
		})
	})
}

// handed runs what the app handed back from another goroutine, and tells whether it handed anything back.
func (w *keysWindow) handed() bool {
	select {
	case fn := <-w.updates:
		fn()
		w.settle()
		return true
	case <-time.After(2 * time.Second):
		return false
	}
}

// chord presses a key written as the config file writes one.
func (w *keysWindow) chord(text string) {
	w.t.Helper()
	mods, key, err := ParseKey(text)
	if err != nil {
		w.t.Fatal(err)
	}
	w.press(mods, key)
}

// events opens the tab of a table that has read the row of typesConn, and returns what it shows.
func (w *keysWindow) events() *result {
	w.t.Helper()
	tb := w.a.tableTab("shop", "", "public", "events", "", testDriver{})
	tb.pane.open = func(context.Context) (driver.Conn, error) { return typesConn{written: new([]statement)}, nil }
	tb.pane.Reload()
	if !w.handed() || tb.pane.result == nil || tb.pane.result.edits == nil {
		w.t.Fatalf("the table read %+v", tb.pane.result)
	}
	return tb.pane.result
}
