package app

import (
	"testing"

	"github.com/v420v/pixelrow/internal/driver"
)

func TestLayout(t *testing.T) {
	tests := []struct {
		name          string
		text          string
		kind          driver.ColumnKind
		want          string
		wantFormatted bool
	}{
		{"an object of a JSON column", `{"a":[1,2],"b":null}`, driver.KindJSON, "{\n  \"a\": [\n    1,\n    2\n  ],\n  \"b\": null\n}", true},
		{"an object in a column of text", `{"a":1}`, driver.KindText, "{\n  \"a\": 1\n}", true},
		{"an array in a column of text", `[1,2]`, driver.KindText, "[\n  1,\n  2\n]", true},
		{"an object with space around", "  {\"a\":1}\n", driver.KindText, "{\n  \"a\": 1\n}", true},
		{"an empty object is as it was", `{}`, driver.KindJSON, `{}`, false},
		{"a number of a JSON column is as it was", `12`, driver.KindJSON, `12`, false},
		{"a number in a column of text", `12`, driver.KindText, `12`, false},
		{"a word in a column of text", `true`, driver.KindText, `true`, false},
		{"what only starts as an object", `{not json`, driver.KindText, `{not json`, false},
		{"what is not JSON in a JSON column", `{a: 1}`, driver.KindJSON, `{a: 1}`, false},
		{"a text of several lines", "plain\ntext", driver.KindText, "plain\ntext", false},
		{"a number past what a float holds keeps its digits", `{"n":123456789012345678901234567890}`, driver.KindJSON, "{\n  \"n\": 123456789012345678901234567890\n}", true},
		{"empty", "", driver.KindJSON, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, formatted := layout(driver.Value{Text: tt.text}, tt.kind)
			if got != tt.want || formatted != tt.wantFormatted {
				t.Errorf("layout(%q) = %q, %v, want %q, %v", tt.text, got, formatted, tt.want, tt.wantFormatted)
			}
		})
	}
}

func TestSize(t *testing.T) {
	tests := []struct {
		name      string
		v         driver.Value
		formatted bool
		want      string
	}{
		{"NULL", null, false, "No value"},
		{"empty", text(""), false, "0 characters"},
		{"one character", text("a"), false, "1 character"},
		{"characters, not bytes", text("日本語"), false, "3 characters"},
		{"thousands", text(string(make([]byte, 1234))), false, "1,234 characters"},
		{"two lines", text("a\nb"), false, "3 characters · 2 lines"},
		{"a line that ends", text("a\n"), false, "2 characters · 2 lines"},
		{"laid out", text(`{"a":1}`), true, "7 characters · Formatted"},
		{"lines and laid out", text("[1,\n2]"), true, "6 characters · 2 lines · Formatted"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := size(tt.v, tt.formatted); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestInspected(t *testing.T) {
	tests := []struct {
		name   string
		cursor string
		row    int
		want   cell
		ok     bool
	}{
		{"a cell", "1", 0, cell{0, 1}, true},
		{"the last cell", "1", 1, cell{1, 1}, true},
		{"no row", "1", -1, cell{}, false},
		{"a row past the rows", "0", 2, cell{}, false},
		{"no column", "", 0, cell{}, false},
		{"a column past the columns", "2", 0, cell{}, false},
		{"what is no column", "name", 0, cell{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &result{cols: columns("id", "name"), rows: [][]driver.Value{{text("1"), text("a")}, {text("2"), text("b")}}, row: tt.row}
			r.table.Cells.Cursor = tt.cursor
			if got, ok := r.inspected(); got != tt.want || ok != tt.ok {
				t.Errorf("got %v, %v, want %v, %v", got, ok, tt.want, tt.ok)
			}
		})
	}
}
