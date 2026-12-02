package app

import (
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

func TestSpacesView(t *testing.T) {
	const width, height = 260, 400
	s := &connections{
		loaded:  true,
		drivers: map[string]driver.Driver{"postgres": testDriver{}},
		footer:  func(*ui.Context) {},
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
