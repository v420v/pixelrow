package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestFindAndReplace(t *testing.T) {
	const text = "SELECT id, name FROM customers;\nSELECT id FROM orders;\nSELECT name FROM products"
	// opened returns a window on a query with text in its editor, which has the focus.
	opened := func(t *testing.T) (*QueryPane, *ui.Tester) {
		t.Helper()
		p := NewQueryPane(testDriver{}, nil, func(fn func()) { fn() })
		p.SetText(text)
		tester := ui.NewTester(p.View, 900, 500)
		tester.Frame()
		if err := tester.Click("SQL"); err != nil {
			t.Fatal(err)
		}
		tester.Frame()
		return p, tester
	}

	// replacing opens the bar with its replacement by the key of the platform the test runs on.
	// Cmd+Option+F is the key on macOS alone, where Cmd is not Ctrl, and Ctrl+H the key elsewhere.
	replacing := func(tester *ui.Tester) {
		if ui.Cmd == ui.Super {
			tester.Key(ui.Cmd|ui.Alt, ui.KeyF)
			return
		}
		tester.Key(ui.Ctrl, ui.KeyH)
	}

	// replacement puts the focus in the field of the replacement, which is left of the button that replaces every match.
	// The field shares its label with two buttons of the bar, so it is clicked by its place.
	replacement := func(t *testing.T, tester *ui.Tester) {
		t.Helper()
		all, ok := tester.Find("Replace All")
		if !ok {
			t.Fatalf("the bar has no replacement: %q", tester.Texts())
		}
		query, ok := tester.Find("1 of 2")
		if !ok {
			t.Fatalf("the bar counts no match: %q", tester.Texts())
		}
		tester.ClickAt(query.X-findField/2, all.Y+all.H/2)
		tester.Frame()
	}

	t.Run("keeps the text as it is when the bar is clicked beside its fields and a key is typed", func(t *testing.T) {
		p, tester := opened(t)
		replacing(tester)
		tester.Type("name")
		tester.Frame()
		bar, ok := tester.Find("Find")
		if !ok {
			t.Fatalf("there is no bar: %q", tester.Texts())
		}
		tester.ClickAt(bar.X+3, bar.Y+3)
		tester.Frame()
		tester.ClickAt(bar.X+bar.W/2, bar.Y+bar.H/2)
		tester.Frame()
		all, _ := tester.Find("Replace All")
		tester.ClickAt(all.X+all.W+24, all.Y+all.H/2)
		tester.Frame()
		tester.Type("x")
		tester.Frame()
		if got := p.editor.Buffer.String(); got != text {
			t.Errorf("got %q want %q", got, text)
		}
	})
	t.Run("says Invalid for a regular expression that is not one", func(t *testing.T) {
		_, tester := opened(t)
		tester.Key(ui.Cmd, ui.KeyF)
		tester.Type("(")
		tester.Frame()
		if err := tester.Click("Use Regular Expression"); err != nil {
			t.Fatal(err)
		}
		tester.Frame()
		if !tester.HasText("Invalid") {
			t.Errorf("the bar does not say that the expression is invalid: %q", tester.Texts())
		}
	})
	t.Run("leaves out the count in a narrow editor, and keeps the fields", func(t *testing.T) {
		p := NewQueryPane(testDriver{}, nil, func(fn func()) { fn() })
		p.SetText(text)
		tester := ui.NewTester(p.View, 420, 500)
		tester.Frame()
		if err := tester.Click("SQL"); err != nil {
			t.Fatal(err)
		}
		tester.Frame()
		tester.Key(ui.Cmd, ui.KeyF)
		tester.Type("name")
		tester.Frame()
		tester.Frame()
		if tester.HasText("1 of 2") {
			t.Errorf("the bar counts the matches in an editor of 420 points: %q", tester.Texts())
		}
		if _, ok := tester.Find("Close"); !ok {
			t.Errorf("the bar has no button to close it: %q", tester.Texts())
		}
	})
	t.Run("opens no bar in the filter field of a table", func(t *testing.T) {
		p := NewQueryPane(testDriver{}, nil, func(fn func()) { fn() })
		p.SetTable(&tableRef{schema: "public", table: "users", drv: testDriver{}, paged: true}, "")
		tester := ui.NewTester(p.View, 900, 500)
		tester.Frame()
		if err := tester.Click("WHERE age > 20"); err != nil {
			t.Fatal(err)
		}
		tester.Frame()
		tester.Type("name")
		for _, mods := range []ui.Modifiers{ui.Cmd, ui.Cmd | ui.Alt} {
			for _, key := range []ui.Key{ui.KeyF, ui.KeyL, ui.KeyH} {
				tester.Key(mods, key)
				tester.Frame()
			}
		}
		if _, ok := tester.Find("Match Case"); ok {
			t.Errorf("the filter field opened a find bar: %q", tester.Texts())
		}
	})
	t.Run("opens the bar with Cmd+F, and counts the matches of what is typed", func(t *testing.T) {
		_, tester := opened(t)
		tester.Key(ui.Cmd, ui.KeyF)
		tester.Type("name")
		tester.Frame()
		if !tester.HasText("1 of 2") {
			t.Fatalf("the bar does not count 2 matches: %q", tester.Texts())
		}
	})
	t.Run("goes to the next match with Enter, and back to the first after the last", func(t *testing.T) {
		p, tester := opened(t)
		tester.Key(ui.Cmd, ui.KeyF)
		tester.Type("name")
		tester.Key(0, ui.KeyEnter)
		tester.Frame()
		if !tester.HasText("2 of 2") {
			t.Fatalf("Enter did not go to the second match: %q", tester.Texts())
		}
		if sel := p.editor.Selection(); p.editor.Buffer.Slice(sel.Start(), sel.End()) != "name" || sel.Start() < len("SELECT id, name FROM customers;") {
			t.Errorf("the second match is not selected: %d to %d", sel.Start(), sel.End())
		}
		tester.Key(0, ui.KeyEnter)
		tester.Frame()
		if !tester.HasText("1 of 2") {
			t.Errorf("Enter on the last match did not go to the first: %q", tester.Texts())
		}
	})
	t.Run("closes the bar with Escape", func(t *testing.T) {
		_, tester := opened(t)
		tester.Key(ui.Cmd, ui.KeyF)
		tester.Type("name")
		tester.Frame()
		tester.Key(0, ui.KeyEscape)
		tester.Frame()
		if tester.HasText("1 of 2") {
			t.Errorf("the bar is still there: %q", tester.Texts())
		}
	})
	t.Run("replaces every match with Replace All, and one undo brings the text back", func(t *testing.T) {
		p, tester := opened(t)
		replacing(tester)
		tester.Type("name")
		tester.Frame()
		replacement(t, tester)
		tester.Type("email")
		tester.Frame()
		if err := tester.Click("Replace All"); err != nil {
			t.Fatal(err)
		}
		tester.Frame()
		const want = "SELECT id, email FROM customers;\nSELECT id FROM orders;\nSELECT email FROM products"
		if got := p.editor.Buffer.String(); got != want {
			t.Fatalf("got %q want %q", got, want)
		}
		// The button left the focus in the field, so Escape closes the bar and the next key is the editor's.
		tester.Key(0, ui.KeyEscape)
		tester.Frame()
		if tester.HasText("Replace All") {
			t.Fatalf("Escape after the click did not close the bar: %q", tester.Texts())
		}
		tester.Key(ui.Cmd, ui.KeyZ)
		tester.Frame()
		if got := p.editor.Buffer.String(); got != text {
			t.Errorf("after one undo got %q want %q", got, text)
		}
	})
	t.Run("replaces the match selected alone with Replace", func(t *testing.T) {
		p, tester := opened(t)
		replacing(tester)
		tester.Type("name")
		tester.Frame()
		replacement(t, tester)
		tester.Type("email")
		tester.Key(0, ui.KeyEnter)
		tester.Frame()
		const want = "SELECT id, email FROM customers;\nSELECT id FROM orders;\nSELECT name FROM products"
		if got := p.editor.Buffer.String(); got != want {
			t.Errorf("got %q want %q", got, want)
		}
	})
}
