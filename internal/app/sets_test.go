package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/driver"
)

func TestResultTabs(t *testing.T) {
	p := NewQueryPane(nil, func(fn func()) { fn() })
	set := func(column, value string) *result {
		r := &result{row: -1, rows: [][]driver.Value{{{Text: value}}}}
		r.setColumns(columns(column))
		return r
	}
	// One result has no tab to choose it by.
	p.results = []*result{set("one", "1")}
	p.result = p.results[0]
	tt := ui.NewTester(p.View, 600, 400)
	tt.Frame()
	if tt.HasText("Result 1") || !tt.HasText("one") {
		t.Fatalf("one result shows %q", tt.Texts())
	}

	// Of several the last shows, as a run leaves it, and a tab shows another.
	p.results = []*result{set("one", "1"), set("two", "2"), {row: -1, command: "UPDATE 3"}}
	p.set, p.result = 2, p.results[2]
	tt.Frame()
	if !tt.HasText("Result 3") || !tt.HasText("UPDATE 3 · 0 ms") || tt.HasText("two") {
		t.Fatalf("the last of three shows %q", tt.Texts())
	}
	if err := tt.Click("Result 2"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if p.result != p.results[1] || !tt.HasText("two") || !tt.HasText("1 row · 0 ms") {
		t.Errorf("the tab of the second shows %q", tt.Texts())
	}
}
