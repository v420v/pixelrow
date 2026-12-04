package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/driver"
)

func TestResultTabs(t *testing.T) {
	p := NewQueryPane(testDriver{}, nil, func(fn func()) { fn() })
	set := func(column, value string) *result {
		r := &result{row: -1, rows: [][]driver.Value{{{Text: value}}}}
		r.setColumns(columns(column))
		return r
	}
	p.results = []*result{set("one", "1")}
	p.result = p.results[0]
	tester := ui.NewTester(p.View, 600, 400)
	tester.Frame()
	// Each case starts from what the one before it left in the pane.
	t.Run("shows one result without a tab to choose it by", func(t *testing.T) {
		if tester.HasText("Result 1") || !tester.HasText("one") {
			t.Fatalf("one result shows %q", tester.Texts())
		}
	})
	t.Run("shows the last of several results, as a run leaves it", func(t *testing.T) {
		p.results = []*result{set("one", "1"), set("two", "2"), {row: -1, command: "UPDATE 3"}}
		p.set, p.result = 2, p.results[2]
		tester.Frame()
		if !tester.HasText("Result 3") || !tester.HasText("UPDATE 3 · 0 ms") || tester.HasText("two") {
			t.Fatalf("the last of three shows %q", tester.Texts())
		}
	})
	t.Run("shows another result when its tab is clicked", func(t *testing.T) {
		if err := tester.Click("Result 2"); err != nil {
			t.Fatal(err)
		}
		tester.Frame()
		if p.result != p.results[1] || !tester.HasText("two") || !tester.HasText("1 row · 0 ms") {
			t.Errorf("the tab of the second shows %q", tester.Texts())
		}
	})
}
