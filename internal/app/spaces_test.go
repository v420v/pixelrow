package app

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/config"
	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/locales"
)

// nodesOf returns connections written as "name", "name@space" or "name@space/group", in that order.
func nodesOf(specs ...string) []*connNode {
	var nodes []*connNode
	for _, spec := range specs {
		name, space, _ := strings.Cut(spec, "@")
		space, group, _ := strings.Cut(space, "/")
		nodes = append(nodes, &connNode{conf: config.Connection{Name: name, Kind: "postgres", Host: "h", Space: space, Group: group}})
	}
	return nodes
}

func TestSpaces(t *testing.T) {
	t.Run("of the connections", func(t *testing.T) {
		tests := []struct {
			name  string
			nodes []string
			// want is each space as "name: connections".
			want []string
		}{
			{
				name: "leaves one space to say that there are no connections",
				want: []string{": "},
			},
			{
				name:  "puts the connections without a space in one without a name",
				nodes: []string{"a", "b"},
				want:  []string{": a b"},
			},
			{
				name:  "puts the space without a name first, and the others as the file first names them",
				nodes: []string{"a@X", "b", "c@Y", "d@X"},
				want:  []string{": b", "X: a d", "Y: c"},
			},
			{
				name:  "has no space without a name when every connection has one",
				nodes: []string{"a@X", "b@Y"},
				want:  []string{"X: a", "Y: b"},
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				var got []string
				for _, sp := range spacesOf(nodesOf(tt.nodes...)) {
					var names []string
					for _, n := range sp.nodes {
						names = append(names, n.conf.Name)
					}
					got = append(got, sp.name+": "+strings.Join(names, " "))
				}
				if !reflect.DeepEqual(got, tt.want) {
					t.Errorf("got  %q\nwant %q", got, tt.want)
				}
			})
		}
	})

	t.Run("tinting a panel", func(t *testing.T) {
		// The panels of the light theme and of the dark, under colors from the lightest to the darkest.
		bases := []string{"#f1f1f2", "#25272c"}
		colors := []string{"#facc15", "#f97316", "#4a6fe3", "#10b981", "#1e1b4b", "#ffffff", "#000000"}
		t.Run("leaves the panel as light as it was, whatever the color", func(t *testing.T) {
			for _, base := range bases {
				for _, color := range colors {
					want, _, _ := oklch(ui.Hex(base))
					lightness, _, _ := oklch(tint(ui.Hex(base), ui.Hex(color)))
					// A hundredth of the way from black to white is less than the eye tells, and than the bytes of a color keep.
					if d := lightness - want; d > 0.01 || d < -0.01 {
						t.Errorf("%s tinted with %s is %v light, and the panel %v", base, color, lightness, want)
					}
				}
			}
		})
		t.Run("gives the panel a color to tell from a color that has one", func(t *testing.T) {
			for _, base := range bases {
				for _, color := range colors {
					_, chroma, _ := oklch(tint(ui.Hex(base), ui.Hex(color)))
					if _, c, _ := oklch(ui.Hex(color)); c > 0.05 && chroma < 0.015 {
						t.Errorf("%s tinted with %s has no color to tell: chroma %v", base, color, chroma)
					}
				}
			}
		})
		t.Run("leaves the panel as it is under a gray", func(t *testing.T) {
			if got, base := tint(ui.Hex("#25272c"), ui.Hex("#808080")), ui.Hex("#25272c"); got != base {
				t.Errorf("a gray tints the panel to %v", got)
			}
		})
	})

	t.Run("washing a panel in their colors", func(t *testing.T) {
		base, red, blue := ui.Hex("#f1f1f2"), ui.Hex("#ff0000"), ui.Hex("#0000ff")
		tinted := func(c ui.Color) ui.Color { return tint(base, c) }
		tests := []struct {
			name   string
			colors []ui.Color
			// first, middle and last are the stops at the ends and halfway.
			first, middle, last ui.Color
		}{
			{
				name:  "keeps the color of the panel for a space without colors",
				first: base, middle: base, last: base,
			},
			{
				name:   "shows one color the same all along",
				colors: []ui.Color{red},
				first:  tinted(red), middle: tinted(red), last: tinted(red),
			},
			{
				name:   "goes from the first of two colors to the second",
				colors: []ui.Color{red, blue},
				first:  tinted(red), middle: tinted(red.MixOklab(blue, 0.5)), last: tinted(blue),
			},
			{
				name:   "passes through the second of three colors halfway",
				colors: []ui.Color{red, blue, red},
				first:  tinted(red), middle: tinted(blue), last: tinted(red),
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				got := space{colors: tt.colors}.stops(base)
				if got[0] != tt.first || got[washStops/2] != tt.middle || got[washStops-1] != tt.last {
					t.Errorf("got %v, %v, %v\nwant %v, %v, %v", got[0], got[washStops/2], got[washStops-1], tt.first, tt.middle, tt.last)
				}
			})
		}
	})

	t.Run("in the sidebar", func(t *testing.T) {
		const width, height = 260, 400
		s := &connections{
			drivers: map[string]driver.Driver{"postgres": testDriver{}},
			footer:  func(*ui.Context, float32) {},
			// No tabs are behind this sidebar for its broom to close.
			onSweep:  func() {},
			canSweep: func() bool { return false },
		}
		// Enough connections without a space for their page to scroll.
		specs := []string{"shop@Storefront", "posts@Blog"}
		for _, r := range "abcdefghijklmnopqrstuvwxyz" {
			specs = append(specs, "plain-"+string(r))
		}
		s.nodes = nodesOf(specs...)
		s.spaces = spacesOf(s.nodes)
		tester := ui.NewTester(s.view, width, height)
		// settle lets the fingers leave, and then the pager arrive.
		settle := func() {
			for range 2 {
				tester.Advance(time.Second)
				tester.Frame()
			}
		}
		// inView reports whether the text shows within the window, rather than on a page beside it.
		// What is out of view is placed without a size.
		inView := func(text string) bool {
			r, ok := tester.Find(text)
			return ok && r.W > 0 && r.X >= 0 && r.X < width
		}

		// Each case starts from the page and the search the one before it left.
		t.Run("shows the connections without a space on the first page", func(t *testing.T) {
			if !inView("CONNECTIONS") || !inView("plain-a") || inView("shop") {
				t.Fatalf("the first page is not that of the connections without a space: %q", tester.Texts())
			}
		})
		t.Run("scrolls the page, and leaves the pager, under a vertical wheel", func(t *testing.T) {
			// A row far down the page, as one scrolled out of view is no longer placed.
			before, _ := tester.Find("plain-z")
			tester.Wheel(100, 200, 0, 120)
			settle()
			if s.pager.X != 0 {
				t.Errorf("a vertical wheel moved the pager to %v", s.pager.X)
			}
			if r, _ := tester.Find("plain-z"); r.Y >= before.Y {
				t.Errorf("a vertical wheel did not scroll the page: plain-z went from %v to %v", before.Y, r.Y)
			}
		})
		t.Run("shows the page of a space when its dot is clicked", func(t *testing.T) {
			if err := tester.Click("Storefront"); err != nil {
				t.Fatal(err)
			}
			settle()
			if s.shown() != 1 || !inView("STOREFRONT") || !inView("shop") || inView("posts") {
				t.Errorf("the dot of Storefront shows page %d at %v of %v: %q", s.shown(), s.pager.X, s.pager.MaxX, tester.Texts())
			}
		})
		t.Run("follows the fingers, and goes back when they leave having gone nowhere", func(t *testing.T) {
			tester.Scroll(100, 200, 10, 1)
			if want := s.pager.MaxX/2 + 10; s.pager.X != want {
				t.Errorf("the pager is at %v under the fingers, not at %v", s.pager.X, want)
			}
			settle()
			if s.shown() != 1 || s.pager.X != s.pager.MaxX/2 {
				t.Errorf("a swipe that went nowhere shows page %d at %v of %v", s.shown(), s.pager.X, s.pager.MaxX)
			}
		})
		t.Run("goes on to the next space after a short swipe", func(t *testing.T) {
			tester.Scroll(100, 200, swipeStart, 0)
			settle()
			if s.shown() != 2 || s.pager.X != s.pager.MaxX || !inView("BLOG") || !inView("posts") {
				t.Errorf("a swipe shows page %d at %v of %v", s.shown(), s.pager.X, s.pager.MaxX)
			}
		})
		t.Run("goes no further than the next space however long the swipe", func(t *testing.T) {
			tester.Scroll(100, 200, -2*width, 0)
			settle()
			if s.shown() != 1 {
				t.Errorf("a long swipe back shows page %d", s.shown())
			}
		})
		t.Run("goes one space further than where the pager was going for a swipe on its way", func(t *testing.T) {
			tester.Scroll(100, 200, -swipeStart, 0)
			tester.Advance(swipeGap)
			tester.Frame()
			tester.Scroll(100, 200, swipeStart, 0)
			tester.Scroll(100, 200, swipeStart, 0)
			settle()
			if s.shown() != 1 {
				t.Errorf("a swipe back and one on show page %d", s.shown())
			}
		})
		t.Run("leaves the pager where it is when the fingers go up and down", func(t *testing.T) {
			// Also on a page too short to scroll.
			tester.Scroll(100, 200, 3, 40)
			settle()
			if s.shown() != 1 || s.pager.X != s.pager.MaxX/2 {
				t.Errorf("scrolling down moved the pager to %v of %v", s.pager.X, s.pager.MaxX)
			}
		})
		t.Run("searches in the space that shows, and not in the others", func(t *testing.T) {
			s.search = "p"
			settle()
			if s.shown() != 1 || !inView("shop") || inView("posts") || inView("plain-a") {
				t.Errorf("a search in page %d does not show what it found there alone: %q", s.shown(), tester.Texts())
			}
		})
		t.Run("keeps on the page of another space what a search finds there", func(t *testing.T) {
			if _, other := tester.Find("posts"); !other {
				t.Errorf("a search leaves the next space without what it found there: %q", tester.Texts())
			}
			s.search = ""
		})
		t.Run("shows one space without dots after a reload that leaves one", func(t *testing.T) {
			s.nodes = nodesOf("shop@Storefront")
			s.spaces = spacesOf(s.nodes)
			settle()
			if _, dot := tester.Find("Storefront"); s.shown() != 0 || !inView("STOREFRONT") || !inView("shop") || dot {
				t.Errorf("one space shows page %d at %v of %v: %q", s.shown(), s.pager.X, s.pager.MaxX, tester.Texts())
			}
		})
	})
}

func TestSidebarWithoutConfig(t *testing.T) {
	t.Run("shows why a config file with a password that anyone can read was refused", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "config.toml")
		if err := os.WriteFile(path, []byte("[connections.a]\nhost = \"h\"\npassword = \"p\"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		a := New(Options{Drivers: map[string]driver.Driver{"postgres": testDriver{}}, ConfigPath: path, Update: func(fn func()) { fn() }})
		tester := ui.NewTester(a.View, 600, 300)
		tester.Frame()
		if !tester.HasText("The config file could not be read") || !tester.HasText("No query open") {
			t.Errorf("the window shows %q", tester.Texts())
		}
	})
}

func TestTitleBar(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("[connections.a]\nhost = \"h\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	a := New(Options{Drivers: map[string]driver.Driver{"postgres": testDriver{}}, ConfigPath: path, Update: func(fn func()) { fn() }})
	tester := ui.NewTester(a.View, 600, 300)
	a.newQuery("a")
	tester.Frame()
	heading, _ := tester.Find("CONNECTIONS")
	tab, _ := tester.Find("Query 1")
	// A window whose title bar the app draws.
	tester.SetTitleBar(ui.TitleBar{Height: 28, Left: 78, Bottom: 20})
	tester.Frame()
	t.Run("starts the sidebar below the window's buttons, in line with the bottom of the bar of the tabs", func(t *testing.T) {
		if below, _ := tester.Find("CONNECTIONS"); below.Y != heading.Y || below.Y < shellGap+barHeight {
			t.Errorf("the heading of the sidebar is at %v, and without a title bar to draw at %v, want both below %v", below.Y, heading.Y, shellGap+barHeight)
		}
	})
	t.Run("starts the tabs at the top of the window, beside its buttons, while the sidebar is under them", func(t *testing.T) {
		if beside, _ := tester.Find("Query 1"); beside.Y != tab.Y {
			t.Errorf("the tab is at %v want %v, where it is without a title bar to draw", beside.Y, tab.Y)
		}
	})
	t.Run("starts the tabs after the window's buttons and the button that hides the sidebar when the sidebar is narrower than they are", func(t *testing.T) {
		a.sidebarWidth = 60
		defer func() { a.sidebarWidth = 260 }()
		tester.Frame()
		button, _ := tester.Find(locales.SidebarHide())
		if after, _ := tester.Find("Query 1"); after.Y != tab.Y || button.X < 78 || after.X < button.X+button.W {
			t.Errorf("the tab is at %v, %v and the button at %v, want the tab at the height %v, after the button, and the button after buttons 78 wide", after.X, after.Y, button.X, tab.Y)
		}
	})
	t.Run("starts the tabs below the buttons of a window that has them on the right", func(t *testing.T) {
		tester.SetTitleBar(ui.TitleBar{Height: 28, Right: 138, Bottom: 28})
		tester.Frame()
		if below, _ := tester.Find("Query 1"); below.Y != tab.Y-shellGap+28 {
			t.Errorf("the tab is at %v want %v, below a title bar of 28", below.Y, tab.Y-shellGap+28)
		}
	})
}
