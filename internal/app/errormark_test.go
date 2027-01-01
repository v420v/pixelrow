package app

import (
	"context"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/v420v/pixelrow/internal/driver"
)

// typoConn answers as PostgreSQL does to a text with the word FORM in it: with a syntax error at that word, counted in characters from 1.
// A text with NOWHERE in it fails without a place, and any other text runs.
type typoConn struct {
	driver.Conn
	sent *[]string
}

func (c typoConn) Query(_ context.Context, sql string) (driver.Results, error) {
	*c.sent = append(*c.sent, sql)
	if at := strings.Index(sql, "FORM"); at >= 0 {
		return nil, &driver.Error{Message: `syntax error at or near "FORM"`, Position: utf8.RuneCountInString(sql[:at]) + 1}
	}
	if strings.Contains(sql, "NOWHERE") {
		return nil, &driver.Error{Message: "out of memory"}
	}
	return &tableRows{end: 1}, nil
}

func (typoConn) Close() error               { return nil }
func (typoConn) Ping(context.Context) error { return nil }

func TestErrorPlace(t *testing.T) {
	// pane returns a pane with text in its editor, and a function that waits for a run and returns the text marked, "" for none.
	pane := func(t *testing.T, text string) (p *QueryPane, tester *ui.Tester, marked func() string) {
		t.Helper()
		shows := make(chan func(), 8)
		sent := new([]string)
		p = NewQueryPane(testDriver{}, func(context.Context) (driver.Conn, error) { return typoConn{sent: sent}, nil }, func(fn func()) { shows <- fn })
		p.SetText(text)
		tester = ui.NewTester(p.View, 600, 400)
		tester.Frame()
		marked = func() string {
			t.Helper()
			select {
			case show := <-shows:
				show()
			case <-time.After(5 * time.Second):
				t.Fatal("the pane showed nothing")
			}
			tester.Frame()
			return markOf(p)
		}
		return p, tester, marked
	}
	const three = "SELECT 1;\nSELECT * FORM users;\nSELECT 3"

	tests := []struct {
		name string
		text string
		// run starts the run, after the caret or the selection is placed.
		run func(p *QueryPane)
		// want is the text underlined, with the bytes before it in the editor.
		want   string
		before string
	}{
		{
			name:   "underlines the word in the second of three statements, run with the caret in it",
			text:   three,
			run:    func(p *QueryPane) { p.editor.SetSelections(editor.Selection{Anchor: 14, Head: 14}); p.run() },
			want:   "FORM",
			before: "SELECT 1;\nSELECT * ",
		},
		{
			name:   "underlines the same word when every statement is run",
			text:   three,
			run:    func(p *QueryPane) { p.runAll() },
			want:   "FORM",
			before: "SELECT 1;\nSELECT * ",
		},
		{
			name: "underlines the same word when a selection that starts inside the text is run",
			text: three,
			run: func(p *QueryPane) {
				p.editor.SetSelections(editor.Selection{Anchor: len("SELECT 1;\nSELECT "), Head: len(three)})
				p.run()
			},
			want:   "FORM",
			before: "SELECT 1;\nSELECT * ",
		},
		{
			name:   "underlines the right word after Japanese text, whose characters are of several bytes",
			text:   "SELECT 1;\n-- 注文の一覧\nSELECT * FORM 注文;\nSELECT 3",
			run:    func(p *QueryPane) { p.runAll() },
			want:   "FORM",
			before: "SELECT 1;\n-- 注文の一覧\nSELECT * ",
		},
		{
			name: "underlines nothing for an error without a place",
			text: "SELECT NOWHERE",
			run:  func(p *QueryPane) { p.runAll() },
		},
		{
			name: "underlines nothing after a run that succeeds",
			text: "SELECT 1",
			run:  func(p *QueryPane) { p.runAll() },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, _, marked := pane(t, tt.text)
			tt.run(p)
			got := marked()
			if got != tt.want {
				t.Fatalf("underlined %q want %q", got, tt.want)
			}
			if ds := p.editor.Diagnostics(); tt.want != "" && tt.text[:ds[0].Start] != tt.before {
				t.Errorf("underlined it after %q want after %q", tt.text[:ds[0].Start], tt.before)
			}
		})
	}

	t.Run("says what the database said where the word is underlined", func(t *testing.T) {
		p, _, marked := pane(t, three)
		p.runAll()
		marked()
		if ds := p.editor.Diagnostics(); len(ds) != 1 || ds[0].Message != `syntax error at or near "FORM"` || ds[0].Severity != editor.SeverityError {
			t.Errorf("got %+v", ds)
		}
	})
	t.Run("takes the mark away when the text is edited", func(t *testing.T) {
		p, tester, marked := pane(t, three)
		p.runAll()
		if marked() == "" {
			t.Fatal("nothing was underlined to begin with")
		}
		p.editor.Buffer.Set(three + " ")
		tester.Frame()
		if got := markOf(p); got != "" {
			t.Errorf("%q is still underlined", got)
		}
	})
	t.Run("takes the mark away when the next run starts, and leaves none when it succeeds", func(t *testing.T) {
		p, tester, marked := pane(t, three)
		p.runAll()
		if marked() == "" {
			t.Fatal("nothing was underlined to begin with")
		}
		p.editor.SetSelections(editor.Selection{Anchor: 0, Head: 0})
		p.run()
		tester.Frame()
		if got := markOf(p); got != "" {
			t.Errorf("%q is still underlined while the next run is on", got)
		}
		if got := marked(); got != "" {
			t.Errorf("%q is underlined after a run that succeeded", got)
		}
	})
	t.Run("underlines nothing when the text was edited while the run was on", func(t *testing.T) {
		p, _, marked := pane(t, three)
		p.runAll()
		p.editor.Buffer.Set("-- a line above\n" + three)
		if got := marked(); got != "" {
			t.Errorf("%q is underlined in a text that did not run", got)
		}
	})
}

// markOf returns the text the editor of p underlines, "" for none.
func markOf(p *QueryPane) string {
	ds := p.editor.Diagnostics()
	if len(ds) == 0 {
		return ""
	}
	return p.editor.Buffer.Slice(ds[0].Start, ds[0].End)
}

func TestErrorWord(t *testing.T) {
	tests := []struct {
		name     string
		sql      string
		position int
		want     string
		none     bool
	}{
		{name: "marks the word that starts at the place", sql: "SELECT * FORM users", position: 10, want: "FORM"},
		{name: "marks a name with digits and underscores whole", sql: "SELECT no_such_2 FROM t", position: 8, want: "no_such_2"},
		{name: "marks one character where no word starts", sql: "SELECT 1 + ) FROM t", position: 12, want: ")"},
		{name: "counts characters, not bytes, up to the place", sql: "SELECT '日本語', nope", position: 15, want: "nope"},
		{name: "marks a word of characters of several bytes whole", sql: "SELECT 列 FROM t", position: 8, want: "列"},
		{name: "marks the last word for an error at the end of the text", sql: "SELECT * FROM", position: 14, want: "FROM"},
		{name: "marks the last word before the spaces that end the text", sql: "SELECT * FROM \n", position: 16, want: "FROM"},
		{name: "marks the last character where the text ends with no word", sql: "SELECT (", position: 9, want: "("},
		{name: "marks nothing for an error without a place", sql: "SELECT 1", position: 0, none: true},
		{name: "marks nothing in a text of spaces alone", sql: "  ", position: 1, none: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			start, end, ok := errorSpan(tt.sql, tt.position)
			if ok == tt.none || (ok && tt.sql[start:end] != tt.want) {
				t.Errorf("got %q, marked %v, want %q", tt.sql[start:end], ok, tt.want)
			}
		})
	}
}
