package app

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"maps"
	"math"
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

const sideWidth, sideHeight = 1000, 600

// sideWindow is the app in a window, with queries open on the connection shop, of the space Shop, each named by its number.
type sideWindow struct {
	t      *testing.T
	a      *App
	tester *ui.Tester
}

// newSideWindow opens queries queries, the last of which is in front.
func newSideWindow(t *testing.T, queries int) *sideWindow {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("[connections.shop]\nhost = \"h\"\nspace = \"Shop\"\n[connections.plain]\nhost = \"h\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	a := New(Options{Drivers: map[string]driver.Driver{"postgres": testDriver{}}, ConfigPath: path, Update: func(fn func()) { fn() }})
	w := &sideWindow{t: t, a: a, tester: ui.NewTester(a.View, sideWidth, sideHeight)}
	for range queries {
		a.newQuery("shop")
	}
	w.settle()
	return w
}

func (w *sideWindow) settle() {
	for range 3 {
		w.tester.Advance(time.Second)
		w.tester.Frame()
	}
}

// sheet returns where the areas lie in the window: beside the sidebar, with the shell around them.
func (w *sideWindow) sheet() ui.Rect {
	left := w.a.sidebarWidth + 1
	return ui.Rect{X: left, Y: shellGap, W: sideWidth - left - shellGap, H: sideHeight - 2*shellGap}
}

// spot returns the point of the window at x, y of what the area leaf shows, counted from the left and from the top, each from 0 to 1.
func (w *sideWindow) spot(leaf int, x, y float32) (float32, float32) {
	w.t.Helper()
	leaves, _ := w.a.layouts[w.a.connections.space()].place(frame{w: 1, h: 1})
	if leaf >= len(leaves) {
		w.t.Fatalf("the window has %d areas, and no area %d", len(leaves), leaf)
	}
	p, sheet := leaves[leaf], w.sheet()
	top := sheet.Y + p.y*sheet.H + barHeight + 1
	return sheet.X + (p.x+x*p.w)*sheet.W, top + y*(p.h*sheet.H-barHeight-1)
}

// hold takes the tab of the query number by its title and holds it over x, y of the window, without letting it go.
func (w *sideWindow) hold(number int, x, y float32) {
	w.t.Helper()
	at, ok := w.tester.Find(fmt.Sprintf("Query %d", number))
	if !ok {
		w.t.Fatalf("no tab of the query %d shows", number)
	}
	fromX, fromY := at.X+at.W/2, at.Y+at.H/2
	w.tester.Press(fromX, fromY)
	w.tester.Move(fromX+8, fromY+8)
	w.tester.Move(x, y)
	w.tester.Frame()
}

// drag takes the tab of the query number by its title and lets it go at x, y of the window.
func (w *sideWindow) drag(number int, x, y float32) {
	w.t.Helper()
	w.hold(number, x, y)
	w.tester.Release(x, y)
	w.settle()
}

// color returns the color of the window at x, y of what the area leaf shows, as spot counts them.
func (w *sideWindow) color(leaf int, x, y float32) color.Color {
	w.t.Helper()
	atX, atY := w.spot(leaf, x, y)
	return w.tester.Image().At(int(atX), int(atY))
}

// choose chooses item in the menu of the tab of the query number.
func (w *sideWindow) choose(number int, item string) error {
	w.t.Helper()
	if err := w.tester.RightClick(fmt.Sprintf("Query %d", number)); err != nil {
		w.t.Fatal(err)
	}
	defer w.settle()
	defer w.tester.CloseMenu()
	return w.tester.ChooseMenuItem(item)
}

// query returns the tab of the query number.
func (w *sideWindow) query(number int) *tab {
	w.t.Helper()
	for _, tb := range w.a.tabs {
		if tb.title == fmt.Sprintf("Query %d", number) {
			return tb
		}
	}
	w.t.Fatalf("no tab of the query %d", number)
	return nil
}

// layout writes the areas of the space in view on a line: the queries of each by their numbers with the one it shows in brackets, > before the area with the focus, | between two areas side by side and / between one above another.
// Two areas inside a half are in parentheses.
func (w *sideWindow) layout() string {
	var write func(r *area, top bool) string
	write = func(r *area, top bool) string {
		if r.first != nil {
			sep := " | "
			if r.down {
				sep = " / "
			}
			text := write(r.first, false) + sep + write(r.second, false)
			if !top {
				text = "(" + text + ")"
			}
			return text
		}
		var tabs []string
		for _, tb := range r.bar {
			number := strings.TrimPrefix(tb.title, "Query ")
			if tb.id == r.front {
				number = "[" + number + "]"
			}
			tabs = append(tabs, number)
		}
		text := strings.Join(tabs, " ")
		if r.id == w.a.focus {
			text = ">" + text
		}
		return text
	}
	return write(w.a.layouts[w.a.connections.space()], true)
}

func (w *sideWindow) shows(want string) {
	w.t.Helper()
	w.settle()
	if got := w.layout(); got != want {
		w.t.Errorf("the areas are %q, want %q", got, want)
	}
}

func TestTabsSideBySide(t *testing.T) {
	t.Run("by dragging a tab", func(t *testing.T) {
		t.Run("shows every tab in one pane until one is dragged out of it", func(t *testing.T) {
			newSideWindow(t, 3).shows(">1 2 [3]")
		})

		tests := []struct {
			name string
			// x and y are where in what the area shows the tab of the third query is let go.
			x, y float32
			want string
		}{
			{name: "opens a pane on the right for a tab let go at the right edge", x: 0.9, y: 0.5, want: "1 [2] | >[3]"},
			{name: "opens a pane on the left for a tab let go at the left edge", x: 0.1, y: 0.5, want: ">[3] | 1 [2]"},
			{name: "opens a pane above for a tab let go at the top edge", x: 0.5, y: 0.1, want: ">[3] / 1 [2]"},
			{name: "opens a pane below for a tab let go at the bottom edge", x: 0.5, y: 0.9, want: "1 [2] / >[3]"},
			{name: "leaves a tab let go in the middle of its own pane where it was", x: 0.5, y: 0.5, want: ">1 2 [3]"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				w := newSideWindow(t, 3)
				x, y := w.spot(0, tt.x, tt.y)
				w.drag(3, x, y)
				w.shows(tt.want)
			})
		}

		t.Run("makes room in a bar beside the tab that a held tab is over", func(t *testing.T) {
			w := newSideWindow(t, 4)
			was, _ := w.tester.Find("Query 2")
			x, y := was.X+was.W/2, was.Y+was.H/2
			w.hold(4, x, y)
			w.settle()
			w.tester.Move(x+1, y)
			w.settle()
			first, _ := w.tester.Find("Query 1")
			now, _ := w.tester.Find("Query 2")
			if now.X-first.X-first.W < was.W/2 {
				t.Errorf("the tabs of the queries 1 and 2 are at %v and %v, want room for a tab between them", first, now)
			}
			w.tester.Release(x+1, y)
			w.settle()
			w.shows(">1 [4] 2 3")
		})
		t.Run("makes room for a held tab on the side it is held over, before it is let go", func(t *testing.T) {
			w := newSideWindow(t, 3)
			x, y := w.spot(0, 0.1, 0.5)
			was, _ := w.tester.Find("Query 1")
			w.hold(3, x, y)
			w.settle()
			now, _ := w.tester.Find("Query 1")
			if now.X-was.X < w.sheet().W/4 {
				t.Errorf("the tab of the query 1 went from %v to %v, want half the room to its left open", was.X, now.X)
			}
			if got, want := w.layout(), ">1 2 [3]"; got != want {
				t.Errorf("the panes are %q before the tab is let go, want %q", got, want)
			}
		})
		t.Run("shows what a held tab shows beside the pointer, and leaves its place in the bar empty", func(t *testing.T) {
			w := newSideWindow(t, 2)
			x, y := w.spot(0, 0.5, 0.5)
			w.hold(2, x, y)
			w.settle()
			if w.tester.HasText("Query 2") {
				t.Errorf("the tab of the held query shows in its bar among %q", w.tester.Texts())
			}
			body, ok := w.tester.Find("Ready")
			if !ok || body.X < x || body.Y < y || body.X-x > heldWidth {
				t.Errorf("what the held query shows is at %v, want beside the pointer at %v, %v", body, x, y)
			}
		})
		t.Run("shows the shell of the window where a held tab would open a pane", func(t *testing.T) {
			w := newSideWindow(t, 2)
			x, y := w.spot(0, 0.9, 0.5)
			// Above the pointer, which what the held tab shows is under.
			leftWas, rightWas := w.color(0, 0.25, 0.3), w.color(0, 0.75, 0.3)
			w.hold(2, x, y)
			w.settle()
			left, right := w.color(0, 0.25, 0.3), w.color(0, 0.75, 0.3)
			w.tester.Release(x, y)
			if left != leftWas || right == rightWas {
				t.Errorf("with a tab over the right edge, the left half went from %v to %v and the right half from %v to %v", leftWas, left, rightWas, right)
			}
		})

		t.Run("opens panes inside a half, so that three tabs show at once", func(t *testing.T) {
			w := newSideWindow(t, 3)
			x, y := w.spot(0, 0.9, 0.5)
			w.drag(3, x, y)
			x, y = w.spot(0, 0.5, 0.9)
			w.drag(2, x, y)
			w.shows("([1] / >[2]) | [3]")
		})

		t.Run("moves a tab let go in the middle of another pane into that pane, and shows it there", func(t *testing.T) {
			w := newSideWindow(t, 3)
			x, y := w.spot(0, 0.9, 0.5)
			w.drag(3, x, y)
			x, y = w.spot(1, 0.5, 0.5)
			w.drag(1, x, y)
			w.shows("[2] | >[1] 3")
		})

		t.Run("puts a tab let go on a tab of another bar in that tab's place", func(t *testing.T) {
			w := newSideWindow(t, 3)
			x, y := w.spot(0, 0.9, 0.5)
			w.drag(3, x, y)
			at, _ := w.tester.Find("Query 1")
			w.drag(3, at.X+at.W/2, at.Y+at.H/2)
			w.shows(">[3] 1 2")
		})

		t.Run("puts a tab let go past the last tab of another bar at its end", func(t *testing.T) {
			w := newSideWindow(t, 3)
			x, y := w.spot(0, 0.9, 0.5)
			w.drag(3, x, y)
			x, _ = w.spot(1, 0.9, 0)
			w.drag(1, x, w.sheet().Y+barHeight/2)
			w.shows("[2] | >3 [1]")
		})

		t.Run("closes a pane whose last tab is dragged away, and gives its room to the pane beside it", func(t *testing.T) {
			w := newSideWindow(t, 2)
			x, y := w.spot(0, 0.9, 0.5)
			w.drag(2, x, y)
			w.shows("[1] | >[2]")
			x, y = w.spot(0, 0.5, 0.5)
			w.drag(2, x, y)
			w.shows(">1 [2]")
		})

		t.Run("shades nothing for a tab alone in its pane held at an edge of that pane, and opens no pane for it", func(t *testing.T) {
			w := newSideWindow(t, 2)
			x, y := w.spot(0, 0.9, 0.5)
			w.drag(2, x, y)
			x, y = w.spot(1, 0.5, 0.9)
			was, panes := w.color(1, 0.2, 0.7), w.a.areas
			w.hold(2, x, y)
			held := w.color(1, 0.2, 0.7)
			w.tester.Release(x, y)
			w.shows("[1] | >[2]")
			if held != was || w.a.areas != panes {
				t.Errorf("the half under the tab went from %v to %v, and %d panes were opened", was, held, w.a.areas-panes)
			}
		})

		t.Run("keeps the tab, its text and its session as it goes to another pane", func(t *testing.T) {
			w := newSideWindow(t, 2)
			tb := w.query(2)
			pane := tb.pane
			pane.SetText("SELECT 2")
			x, y := w.spot(0, 0.9, 0.5)
			w.drag(2, x, y)
			if got := w.query(2); got != tb || got.pane != pane || pane.editor.Buffer.String() != "SELECT 2" {
				t.Errorf("the tab is %p with the pane %p holding %q, want %p with %p holding SELECT 2", got, got.pane, pane.editor.Buffer.String(), tb, pane)
			}
		})

	})

	t.Run("lands a tab by where it is let go in a pane", func(t *testing.T) {
		tests := []struct {
			name string
			x, y float32
			want side
		}{
			{name: "takes the left half within a quarter of the width from the left edge", x: 90, y: 100, want: sideLeft},
			{name: "takes the right half within a quarter of the width from the right edge", x: 310, y: 100, want: sideRight},
			{name: "takes the top half within a quarter of the height from the top edge", x: 200, y: 40, want: sideUp},
			{name: "takes the bottom half within a quarter of the height from the bottom edge", x: 200, y: 160, want: sideDown},
			{name: "joins the tabs of the pane in the middle", x: 200, y: 100, want: sideMiddle},
			{name: "takes the side of the nearer edge in a corner", x: 20, y: 40, want: sideLeft},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := sideAt(tt.x, tt.y, 400, 200); got != tt.want {
					t.Errorf("got the side %d want %d", got, tt.want)
				}
			})
		}
	})

	t.Run("from the menu of a tab", func(t *testing.T) {
		tests := []struct {
			name string
			item string
			want string
		}{
			{name: "moves the tab to a new pane on the right with Split Right", item: locales.TabsSplitRight(), want: "1 [3] | >[2]"},
			{name: "moves the tab to a new pane below with Split Down", item: locales.TabsSplitDown(), want: "1 [3] / >[2]"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				w := newSideWindow(t, 3)
				if err := w.choose(2, tt.item); err != nil {
					t.Fatal(err)
				}
				w.shows(tt.want)
			})
		}
		t.Run("offers no split to a tab that is alone in its pane", func(t *testing.T) {
			w := newSideWindow(t, 1)
			if err := w.tester.RightClick("Query 1"); err != nil {
				t.Fatal(err)
			}
			defer w.tester.CloseMenu()
			if menu := w.tester.Menu(); slices.Contains(menu, locales.TabsSplitRight()) || !slices.Contains(menu, locales.TabsClose()) {
				t.Errorf("the menu of the tab has %q", menu)
			}
		})
	})

	t.Run("with the focus in one pane", func(t *testing.T) {
		// split returns a window of two areas, the first query on the left and the second, with the focus, on the right.
		split := func(t *testing.T) *sideWindow {
			t.Helper()
			w := newSideWindow(t, 2)
			x, y := w.spot(0, 0.9, 0.5)
			w.drag(2, x, y)
			w.shows("[1] | >[2]")
			return w
		}
		t.Run("gives the focus to the pane that is clicked", func(t *testing.T) {
			w := split(t)
			x, y := w.spot(0, 0.5, 0.9)
			w.tester.ClickAt(x, y)
			w.shows(">[1] | [2]")
		})
		t.Run("gives the focus to the pane whose tab is clicked", func(t *testing.T) {
			w := split(t)
			if err := w.tester.Click("Query 1"); err != nil {
				t.Fatal(err)
			}
			w.shows(">[1] | [2]")
		})
		t.Run("opens a new query in the pane with the focus", func(t *testing.T) {
			w := split(t)
			w.a.newQuery("shop")
			w.shows("[1] | >2 [3]")
			x, y := w.spot(0, 0.5, 0.9)
			w.tester.ClickAt(x, y)
			w.a.newQuery("shop")
			w.shows(">1 [4] | 2 [3]")
		})
		t.Run("brings a tab chosen from elsewhere to the front of its own pane, and the focus with it", func(t *testing.T) {
			w := split(t)
			w.a.show(slices.Index(w.a.tabs, w.query(1)))
			w.shows(">[1] | [2]")
		})
		// typed checks that what is typed goes to the query number alone, and to none for 0.
		typed := func(t *testing.T, w *sideWindow, number int) {
			t.Helper()
			// The driver of the window opens no database for completion to read the tables of.
			for _, tb := range w.a.tabs {
				tb.pane.Complete = nil
			}
			w.tester.Type("SELECT 1")
			w.settle()
			for _, tb := range w.a.tabs {
				want := ""
				if tb.title == fmt.Sprintf("Query %d", number) {
					want = "SELECT 1"
				}
				if got := tb.pane.editor.Buffer.String(); got != want {
					t.Errorf("%s holds %q, want %q", tb.title, got, want)
				}
			}
		}
		t.Run("types in the tab brought to the front from elsewhere", func(t *testing.T) {
			w := split(t)
			w.a.show(slices.Index(w.a.tabs, w.query(1)))
			w.settle()
			typed(t, w, 1)
		})
		t.Run("types in the tab that is left when the pane beside it closes", func(t *testing.T) {
			w := split(t)
			w.a.closeTab(slices.Index(w.a.tabs, w.query(2)))
			w.settle()
			typed(t, w, 1)
		})
		t.Run("takes the keyboard from the query beside it for a tab that has no editor, when that tab is brought to the front", func(t *testing.T) {
			w := split(t)
			// A tab kept from the last run shows no editor until the user connects.
			w.query(1).asleep = true
			w.settle()
			w.a.show(slices.Index(w.a.tabs, w.query(1)))
			w.settle()
			typed(t, w, 0)
		})
		t.Run("takes the keyboard from the query beside it for a tab that has no editor, when that tab is clicked", func(t *testing.T) {
			w := split(t)
			w.query(1).asleep = true
			w.settle()
			x, y := w.spot(0, 0.5, 0.9)
			w.tester.ClickAt(x, y)
			w.shows(">[1] | [2]")
			typed(t, w, 0)
		})
		t.Run("leaves the keyboard where the user takes it after a tab came to the front", func(t *testing.T) {
			w := split(t)
			w.a.show(slices.Index(w.a.tabs, w.query(1)))
			w.settle()
			// The search field of the sidebar.
			if err := w.tester.Click(locales.SidebarSearch()); err != nil {
				t.Fatal(err)
			}
			w.settle()
			typed(t, w, 0)
		})
		t.Run("types in a tab let go in another pane", func(t *testing.T) {
			w := split(t)
			w.a.newQuery("shop")
			w.shows("[1] | >2 [3]")
			x, y := w.spot(0, 0.5, 0.5)
			w.drag(3, x, y)
			w.shows(">1 [3] | [2]")
			typed(t, w, 3)
		})
		t.Run("runs on ⌘Enter the query of the pane with the focus, and no other", func(t *testing.T) {
			w := split(t)
			w.query(1).pane.SetText("SELECT 1")
			w.query(2).pane.SetText("SELECT 2")
			// What the queries hand back is left here, so that both stay as running as the shortcut left them.
			held := make(chan func(), 8)
			for _, tb := range w.a.tabs {
				tb.pane.update = func(fn func()) { held <- fn }
				tb.pane.open = func(context.Context) (driver.Conn, error) { return nil, errors.New("no database") }
			}
			w.settle()
			w.tester.Key(ui.Cmd, ui.KeyEnter)
			w.settle()
			if first, second := w.query(1).pane.busy(), w.query(2).pane.busy(); first || !second {
				t.Errorf("the query on the left runs: %v, and the one with the focus: %v", first, second)
			}
		})
		t.Run("shows the tab beside one that is closed in its place, in the same pane", func(t *testing.T) {
			w := split(t)
			w.a.newQuery("shop")
			w.a.newQuery("shop")
			w.shows("[1] | >2 3 [4]")
			w.a.closeTab(slices.Index(w.a.tabs, w.query(4)))
			w.shows("[1] | >2 [3]")
		})
		t.Run("closes a pane with its last tab, and gives the focus to the pane that takes its room", func(t *testing.T) {
			w := newSideWindow(t, 3)
			x, y := w.spot(0, 0.1, 0.5)
			w.drag(3, x, y)
			x, y = w.spot(1, 0.5, 0.9)
			w.drag(2, x, y)
			x, y = w.spot(0, 0.5, 0.9)
			w.tester.ClickAt(x, y)
			w.shows(">[3] | ([1] / [2])")
			w.a.closeTab(slices.Index(w.a.tabs, w.query(3)))
			w.shows(">[1] / [2]")
		})
		t.Run("keeps the focus where it is when a tab of another pane is closed", func(t *testing.T) {
			w := split(t)
			w.a.newQuery("shop")
			x, y := w.spot(0, 0.5, 0.9)
			w.tester.ClickAt(x, y)
			w.shows(">[1] | 2 [3]")
			w.a.closeTab(slices.Index(w.a.tabs, w.query(3)))
			w.shows(">[1] | [2]")
		})
	})

	t.Run("with a line between two panes", func(t *testing.T) {
		// widths returns the widths of the two areas of w, which are side by side.
		widths := func(w *sideWindow) (left, right float32) {
			root := w.a.layouts["Shop"]
			return root.share * w.sheet().W, (1 - root.share) * w.sheet().W
		}
		// pull drags the line between the areas of w by DIPs to the right.
		pull := func(w *sideWindow, by float32) {
			left, _ := widths(w)
			x, y := w.sheet().X+left, w.sheet().Y+w.sheet().H/2
			w.tester.Press(x, y)
			w.tester.Move(x+by, y)
			w.tester.Frame()
			w.tester.Release(x+by, y)
			w.settle()
		}
		split := func(t *testing.T) *sideWindow {
			t.Helper()
			w := newSideWindow(t, 2)
			x, y := w.spot(0, 0.9, 0.5)
			w.drag(2, x, y)
			return w
		}
		t.Run("gives each of two new panes half the room", func(t *testing.T) {
			if left, right := widths(split(t)); left != right {
				t.Errorf("the areas are %v and %v wide", left, right)
			}
		})
		t.Run("shows the shell of the window between two panes", func(t *testing.T) {
			w := split(t)
			left, _ := widths(w)
			x, y := int(w.sheet().X+left), int(w.sheet().Y+w.sheet().H/2)
			img := w.tester.Image()
			// A point of each pane away from its edges, and two of the room between them, either side of its middle.
			pane, other := img.At(x-shellGap*4, y), img.At(x+shellGap*4, y)
			for _, at := range []int{x - shellGap/2 + 1, x + shellGap/2 - 2} {
				if got := img.At(at, y); got == pane || got == other {
					t.Errorf("the window is %v at %d, the color of a pane, want the shell", got, at)
				}
			}
		})
		t.Run("gives the pane on the left what the line is dragged to the right", func(t *testing.T) {
			w := split(t)
			before, _ := widths(w)
			pull(w, 100)
			if after, _ := widths(w); math.Abs(float64(after-before-100)) > 1 {
				t.Errorf("the area on the left went from %v to %v wide, want 100 more", before, after)
			}
		})
		t.Run("leaves a pane the room to be read however far the line is dragged", func(t *testing.T) {
			w := split(t)
			pull(w, 900)
			if _, right := widths(w); math.Abs(float64(right-areaMin)) > 1 {
				t.Errorf("the area on the right is %v wide, want %v", right, float32(areaMin))
			}
			pull(w, -900)
			if left, _ := widths(w); math.Abs(float64(left-areaMin)) > 1 {
				t.Errorf("the area on the left is %v wide, want %v", left, float32(areaMin))
			}
		})
	})

	t.Run("in each space", func(t *testing.T) {
		// elsewhere returns a window whose space Shop has two panes, with a third query open in the space without a name, which is in view.
		elsewhere := func(t *testing.T) *sideWindow {
			t.Helper()
			w := newSideWindow(t, 2)
			x, y := w.spot(0, 0.9, 0.5)
			w.drag(2, x, y)
			w.a.newQuery("plain")
			w.settle()
			return w
		}
		t.Run("shows the tabs of another space in the panes of that space", func(t *testing.T) {
			elsewhere(t).shows(">[3]")
		})
		t.Run("comes back to the panes a space was left with", func(t *testing.T) {
			w := elsewhere(t)
			w.a.connections.showSpace("Shop")
			w.shows("[1] | >[2]")
		})
		t.Run("scrolls the bar of a pane to the tab it shows when its space comes back", func(t *testing.T) {
			w := newSideWindow(t, 14)
			w.a.newQuery("plain")
			w.settle()
			w.a.connections.showSpace("Shop")
			w.settle()
			at, ok := w.tester.Find("Query 14")
			if sheet := w.sheet(); !ok || at.X < sheet.X || at.X+at.W > sheet.X+sheet.W {
				t.Errorf("the tab in front is at %v, found %v, outside the bar at %v", at, ok, sheet)
			}
		})
	})
}

func TestRestoringPanes(t *testing.T) {
	dir := t.TempDir()
	conf, kept := filepath.Join(dir, "config.toml"), filepath.Join(dir, "tabs.json")
	if err := os.WriteFile(conf, []byte("[connections.shop]\nhost = \"h\"\nspace = \"Shop\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// queries holds what every run of the app asked of the database.
	queries := new([]string)
	start := func(t *testing.T) *sideWindow {
		t.Helper()
		a := New(Options{
			Drivers:    map[string]driver.Driver{"postgres": connDriver{conn: tableConn{rows: 3, queries: queries}}},
			ConfigPath: conf,
			TabsPath:   kept,
			Update:     func(fn func()) { fn() },
		})
		w := &sideWindow{t: t, a: a, tester: ui.NewTester(a.View, sideWidth, sideHeight)}
		w.settle()
		return w
	}
	query := func(number, area int, top bool) config.Tab {
		return config.Tab{Connection: "shop", Title: fmt.Sprintf("Query %d", number), Area: area, Top: top}
	}
	save := func(t *testing.T, tabs config.Tabs) {
		t.Helper()
		if err := config.SaveTabs(kept, tabs); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("comes back with the panes of the last run, their tabs, the tab each showed and the focus", func(t *testing.T) {
		first := start(t)
		for range 3 {
			first.a.newQuery("shop")
		}
		first.settle()
		x, y := first.spot(0, 0.9, 0.5)
		first.drag(3, x, y)
		first.shows("1 [2] | >[3]")
		first.a.Close()
		start(t).shows("1 [2] | >[3]")
	})
	t.Run("comes back with the line between two panes where it was dragged to", func(t *testing.T) {
		first := start(t)
		first.a.layouts["Shop"].share = 0.3
		first.a.Close()
		if got := start(t).a.layouts["Shop"].share; got != 0.3 {
			t.Errorf("the area on the left has %v of the room, want 0.3", got)
		}
	})
	t.Run("numbers a new pane after those of the last run", func(t *testing.T) {
		w := start(t)
		x, y := w.spot(0, 0.5, 0.9)
		w.drag(2, x, y)
		w.shows("([1] / >[2]) | [3]")
	})

	tests := []struct {
		name string
		tabs config.Tabs
		want string
	}{
		{
			name: "shows in one pane the tabs of a file that says nothing of panes",
			tabs: config.Tabs{Tabs: []config.Tab{query(1, 0, false), query(2, 0, false)}, Front: 1},
			want: ">1 [2]",
		},
		{
			name: "shows in one pane the tabs of a layout that lacks a half",
			tabs: config.Tabs{
				Tabs:  []config.Tab{query(1, 1, true), query(2, 2, true)},
				Front: 1,
				Areas: map[string]*config.Area{"Shop": {First: &config.Area{ID: 1}, Share: 0.5}},
			},
			want: ">1 [2]",
		},
		{
			name: "shows in one pane the tabs of a layout that names a pane twice",
			tabs: config.Tabs{
				Tabs:  []config.Tab{query(1, 1, true), query(2, 1, true)},
				Front: 1,
				Areas: map[string]*config.Area{"Shop": {First: &config.Area{ID: 1}, Second: &config.Area{ID: 1}, Share: 0.5}},
			},
			want: ">1 [2]",
		},
		{
			name: "closes a pane of the file that no tab came back to",
			tabs: config.Tabs{
				Tabs:  []config.Tab{query(1, 1, true), query(2, 1, false)},
				Areas: map[string]*config.Area{"Shop": {First: &config.Area{ID: 1}, Second: &config.Area{ID: 2}, Share: 0.5}},
			},
			want: ">[1] 2",
		},
		{
			name: "puts a tab of a pane the layout does not have with the tab in front",
			tabs: config.Tabs{
				Tabs:  []config.Tab{query(1, 1, true), query(2, 2, true), query(3, 9, false)},
				Front: 1,
				Areas: map[string]*config.Area{"Shop": {First: &config.Area{ID: 1}, Second: &config.Area{ID: 2}, Share: 0.5}},
			},
			want: "[1] | >[2] 3",
		},
		{
			name: "gives each pane half the room when the file gives one of them none",
			tabs: config.Tabs{
				Tabs:  []config.Tab{query(1, 1, true), query(2, 2, true)},
				Areas: map[string]*config.Area{"Shop": {First: &config.Area{ID: 1}, Second: &config.Area{ID: 2}, Share: 1}},
			},
			want: ">[1] | [2]",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			save(t, tt.tabs)
			w := start(t)
			w.shows(tt.want)
			if root := w.a.layouts["Shop"]; root.first != nil && root.share != 0.5 {
				t.Errorf("the first area has %v of the room, want half", root.share)
			}
		})
	}

	t.Run("keeps no layout for panes that no tab is left in, as those of a space that left the config file", func(t *testing.T) {
		halves := func(first, second int) *config.Area {
			return &config.Area{First: &config.Area{ID: first}, Second: &config.Area{ID: second}, Share: 0.5}
		}
		save(t, config.Tabs{
			Tabs:  []config.Tab{query(1, 1, true), query(2, 2, true)},
			Areas: map[string]*config.Area{"Shop": halves(1, 2), "Gone": halves(5, 6)},
		})
		start(t).a.Close()
		got, err := config.LoadTabs(kept)
		if err != nil {
			t.Fatal(err)
		}
		if got.Areas["Shop"] == nil || len(got.Areas) != 1 {
			t.Errorf("the file keeps the layouts of %q, want that of Shop alone", slices.Collect(maps.Keys(got.Areas)))
		}
	})

	t.Run("reads nothing for the tables two panes show until the user connects", func(t *testing.T) {
		table := func(name string, area int) config.Tab {
			return config.Tab{Connection: "shop", Title: name, Schema: "public", Table: name, Area: area, Top: true}
		}
		save(t, config.Tabs{
			Tabs:  []config.Tab{table("orders", 1), table("users", 2)},
			Areas: map[string]*config.Area{"Shop": {First: &config.Area{ID: 1}, Second: &config.Area{ID: 2}, Share: 0.5}},
		})
		asked := len(*queries)
		w := start(t)
		asleep := 0
		for _, text := range w.tester.Texts() {
			if text == locales.TabsAsleep() {
				asleep++
			}
		}
		if asleep != 2 || len(*queries) != asked {
			t.Errorf("%d areas say that they are not connected, and the app asked %q", asleep, (*queries)[asked:])
		}
	})
}
