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
)

// nodesOf returns connections written as "name" or "name@space", in that order.
func nodesOf(specs ...string) []*connNode {
	var nodes []*connNode
	for _, spec := range specs {
		name, space, _ := strings.Cut(spec, "@")
		nodes = append(nodes, &connNode{conf: config.Connection{Name: name, Kind: "postgres", Host: "h", Space: space}})
	}
	return nodes
}

func TestSpacesOf(t *testing.T) {
	tests := []struct {
		name  string
		nodes []string
		// want is each space as "name: connections".
		want []string
	}{
		{"no connections leave one space to show that", nil, []string{": "}},
		{"connections without a space", []string{"a", "b"}, []string{": a b"}},
		{
			"the one without a name comes first, and the others as the file first names them",
			[]string{"a@X", "b", "c@Y", "d@X"},
			[]string{": b", "X: a d", "Y: c"},
		},
		{"no space without a name when every connection has one", []string{"a@X", "b@Y"}, []string{"X: a", "Y: b"}},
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
}

func TestSidebarWithoutConfig(t *testing.T) {
	// A file that anyone can read is refused, which leaves the sidebar nothing but the reason to show.
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("[connections.a]\nhost = \"h\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := New(Options{Drivers: map[string]driver.Driver{"postgres": testDriver{}}, ConfigPath: path, Update: func(fn func()) { fn() }})
	tt := ui.NewTester(a.View, 600, 300)
	tt.Frame()
	if !tt.HasText("The config file could not be read") || !tt.HasText("No query open") {
		t.Errorf("the window shows %q", tt.Texts())
	}
}

func TestTitleStrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("[connections.a]\nhost = \"h\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	a := New(Options{Drivers: map[string]driver.Driver{"postgres": testDriver{}}, ConfigPath: path, Update: func(fn func()) { fn() }})
	tt := ui.NewTester(a.View, 600, 300)
	a.newQuery("a")
	tt.Frame()
	heading, _ := tt.Find("CONNECTIONS")
	tab, _ := tt.Find("Query 1")
	// In a window whose title bar the app draws, both panels start below the window's buttons.
	tt.SetTitleBar(ui.TitleBar{Height: 28, Left: 78, Bottom: 20})
	tt.Frame()
	if below, _ := tt.Find("CONNECTIONS"); below.Y != heading.Y+28 {
		t.Errorf("the heading of the sidebar is at %v, and without a title bar to draw at %v", below.Y, heading.Y)
	}
	if below, _ := tt.Find("Query 1"); below.Y != tab.Y+28 {
		t.Errorf("the tab is at %v, and without a title bar to draw at %v", below.Y, tab.Y)
	}
}

func TestTint(t *testing.T) {
	// The panels of the light theme and of the dark, under colors from the lightest to the darkest.
	for _, base := range []string{"#f1f1f2", "#25272c"} {
		for _, color := range []string{"#facc15", "#f97316", "#4a6fe3", "#10b981", "#1e1b4b", "#ffffff", "#000000"} {
			got := tint(ui.Hex(base), ui.Hex(color))
			want, _, _ := oklch(ui.Hex(base))
			lightness, chroma, _ := oklch(got)
			// A hundredth of the way from black to white is less than the eye tells, and than the bytes of a color keep.
			if d := lightness - want; d > 0.01 || d < -0.01 {
				t.Errorf("%s tinted with %s is %v light, and the panel %v", base, color, lightness, want)
			}
			if _, c, _ := oklch(ui.Hex(color)); c > 0.05 && chroma < 0.015 {
				t.Errorf("%s tinted with %s has no color to tell: chroma %v", base, color, chroma)
			}
		}
	}
	if got, base := tint(ui.Hex("#25272c"), ui.Hex("#808080")), ui.Hex("#25272c"); got != base {
		t.Errorf("a gray tints the panel to %v", got)
	}
}

func TestSpaceStops(t *testing.T) {
	base, red, blue := ui.Hex("#f1f1f2"), ui.Hex("#ff0000"), ui.Hex("#0000ff")
	tinted := func(c ui.Color) ui.Color { return tint(base, c) }
	tests := []struct {
		name   string
		colors []ui.Color
		// first, middle and last are the stops at the ends and halfway.
		first, middle, last ui.Color
	}{
		{"a space without colors keeps the panel's", nil, base, base, base},
		{"one color is the same all along", []ui.Color{red}, tinted(red), tinted(red), tinted(red)},
		{"two colors go from one to the other", []ui.Color{red, blue}, tinted(red), tinted(red.MixOklab(blue, 0.5)), tinted(blue)},
		{"three colors pass through the second halfway", []ui.Color{red, blue, red}, tinted(red), tinted(blue), tinted(red)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := space{colors: tt.colors}.stops(base)
			if got[0] != tt.first || got[washStops/2] != tt.middle || got[washStops-1] != tt.last {
				t.Errorf("got %v, %v, %v\nwant %v, %v, %v", got[0], got[washStops/2], got[washStops-1], tt.first, tt.middle, tt.last)
			}
		})
	}
}

func TestSpacesView(t *testing.T) {
	const width, height = 260, 400
	s := &connections{
		loaded:  true,
		drivers: map[string]driver.Driver{"postgres": testDriver{}},
		footer:  func(*ui.Context) {},
		// No tabs are behind this sidebar for its broom to close.
		onSweep:  func() {},
		canSweep: func() bool { return false },
	}
	// Enough connections without a space for their page to scroll.
	specs := []string{"shop@Acme", "posts@Blog"}
	for _, r := range "abcdefghijklmnopqrstuvwxyz" {
		specs = append(specs, "plain-"+string(r))
	}
	s.nodes = nodesOf(specs...)
	s.spaces = spacesOf(s.nodes)
	tt := ui.NewTester(s.view, width, height)
	// settle lets the fingers leave, and then the pager arrive.
	settle := func() {
		for range 2 {
			tt.Advance(time.Second)
			tt.Frame()
		}
	}
	// inView reports whether the text shows within the window, rather than on a page beside it.
	// What is out of view is placed without a size.
	inView := func(text string) bool {
		r, ok := tt.Find(text)
		return ok && r.W > 0 && r.X >= 0 && r.X < width
	}

	if !inView("CONNECTIONS") || !inView("plain-a") || inView("shop") {
		t.Fatalf("the first page is not that of the connections without a space: %q", tt.Texts())
	}

	// A row far down the page, as one scrolled out of view is no longer placed.
	before, _ := tt.Find("plain-z")
	tt.Wheel(100, 200, 0, 120)
	settle()
	if s.pager.X != 0 {
		t.Errorf("a vertical wheel moved the pager to %v", s.pager.X)
	}
	if r, _ := tt.Find("plain-z"); r.Y >= before.Y {
		t.Errorf("a vertical wheel did not scroll the page: plain-z went from %v to %v", before.Y, r.Y)
	}

	if err := tt.Click("Acme"); err != nil {
		t.Fatal(err)
	}
	settle()
	if s.shown() != 1 || !inView("ACME") || !inView("shop") || inView("posts") {
		t.Errorf("the dot of Acme shows page %d at %v of %v: %q", s.shown(), s.pager.X, s.pager.MaxX, tt.Texts())
	}

	// The pager follows the fingers, and goes back when they leave having gone nowhere.
	tt.Scroll(100, 200, 10, 1)
	if want := s.pager.MaxX/2 + 10; s.pager.X != want {
		t.Errorf("the pager is at %v under the fingers, not at %v", s.pager.X, want)
	}
	settle()
	if s.shown() != 1 || s.pager.X != s.pager.MaxX/2 {
		t.Errorf("a swipe that went nowhere shows page %d at %v of %v", s.shown(), s.pager.X, s.pager.MaxX)
	}
	// A short way is enough to go on once they leave, and no further than the next space however far they went.
	tt.Scroll(100, 200, swipeStart, 0)
	settle()
	if s.shown() != 2 || s.pager.X != s.pager.MaxX || !inView("BLOG") || !inView("posts") {
		t.Errorf("a swipe shows page %d at %v of %v", s.shown(), s.pager.X, s.pager.MaxX)
	}
	tt.Scroll(100, 200, -2*width, 0)
	settle()
	if s.shown() != 1 {
		t.Errorf("a long swipe back shows page %d", s.shown())
	}
	// A swipe while the pager is on its way goes one space further than where it was going.
	tt.Scroll(100, 200, -swipeStart, 0)
	tt.Advance(swipeGap)
	tt.Frame()
	tt.Scroll(100, 200, swipeStart, 0)
	tt.Scroll(100, 200, swipeStart, 0)
	settle()
	if s.shown() != 1 {
		t.Errorf("a swipe back and one on show page %d", s.shown())
	}
	// Up and down is the page's, also on a page too short to scroll.
	tt.Scroll(100, 200, 3, 40)
	settle()
	if s.shown() != 1 || s.pager.X != s.pager.MaxX/2 {
		t.Errorf("scrolling down moved the pager to %v of %v", s.pager.X, s.pager.MaxX)
	}

	// A search looks in the space that shows, and not in the others.
	s.search = "p"
	settle()
	if s.shown() != 1 || !inView("shop") || inView("posts") || inView("plain-a") {
		t.Errorf("a search in page %d does not show what it found there alone: %q", s.shown(), tt.Texts())
	}
	if _, other := tt.Find("posts"); !other {
		t.Errorf("a search leaves the next space without what it found there: %q", tt.Texts())
	}
	s.search = ""

	// A reload that leaves one space leaves no page to be on but its own, and no dots.
	s.nodes = nodesOf("shop@Acme")
	s.spaces = spacesOf(s.nodes)
	settle()
	if _, dot := tt.Find("Acme"); s.shown() != 0 || !inView("ACME") || !inView("shop") || dot {
		t.Errorf("one space shows page %d at %v of %v: %q", s.shown(), s.pager.X, s.pager.MaxX, tt.Texts())
	}
}
