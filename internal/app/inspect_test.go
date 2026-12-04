package app

import (
	"cmp"
	"testing"

	"github.com/v420v/pixelrow/internal/driver"
)

func TestInspector(t *testing.T) {
	t.Run("showing a value", func(t *testing.T) {
		tests := []struct {
			name string
			text string
			// kind is that of the column of the value, and text when not set.
			kind driver.ColumnKind
			// want is what the panel shows, and the text as it was when not set.
			want string
			// wantFormatted is set where the value is laid out.
			wantFormatted bool
		}{
			{
				name:          "lays out an object of a JSON column over several lines",
				text:          `{"a":[1,2],"b":null}`,
				kind:          driver.KindJSON,
				want:          "{\n  \"a\": [\n    1,\n    2\n  ],\n  \"b\": null\n}",
				wantFormatted: true,
			},
			{
				name:          "lays out an object in a column of text",
				text:          `{"a":1}`,
				want:          "{\n  \"a\": 1\n}",
				wantFormatted: true,
			},
			{
				name:          "lays out an array in a column of text",
				text:          `[1,2]`,
				want:          "[\n  1,\n  2\n]",
				wantFormatted: true,
			},
			{
				name:          "lays out an object with space around it",
				text:          "  {\"a\":1}\n",
				want:          "{\n  \"a\": 1\n}",
				wantFormatted: true,
			},
			{
				name: "leaves an empty object as it was",
				text: `{}`,
				kind: driver.KindJSON,
			},
			{
				name: "leaves a number of a JSON column as it was",
				text: `12`,
				kind: driver.KindJSON,
			},
			{
				name: "leaves a number in a column of text as it was",
				text: `12`,
			},
			{
				name: "leaves a word in a column of text as it was",
				text: `true`,
			},
			{
				name: "leaves what only starts as an object as it was",
				text: `{not json`,
			},
			{
				name: "leaves what is not JSON in a JSON column as it was",
				text: `{a: 1}`,
				kind: driver.KindJSON,
			},
			{
				name: "leaves a text of several lines as it was",
				text: "plain\ntext",
			},
			{
				name:          "keeps the digits of a number past what a float holds",
				text:          `{"n":123456789012345678901234567890}`,
				kind:          driver.KindJSON,
				want:          "{\n  \"n\": 123456789012345678901234567890\n}",
				wantFormatted: true,
			},
			{
				name: "leaves an empty value empty",
				kind: driver.KindJSON,
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				want := cmp.Or(tt.want, tt.text)
				got, formatted := layout(driver.Value{Text: tt.text}, tt.kind)
				if got != want || formatted != tt.wantFormatted {
					t.Errorf("layout(%q) = %q, %v, want %q, %v", tt.text, got, formatted, want, tt.wantFormatted)
				}
			})
		}
	})

	t.Run("measuring a value", func(t *testing.T) {
		tests := []struct {
			name string
			v    driver.Value
			// formatted is set for a value the panel shows laid out.
			formatted bool
			want      string
		}{
			{name: "says No value of NULL", v: null, want: "No value"},
			{name: "counts no characters in an empty value", v: text(""), want: "0 characters"},
			{name: "says character of one", v: text("a"), want: "1 character"},
			{name: "counts characters, not bytes", v: text("日本語"), want: "3 characters"},
			{name: "sets the thousands apart", v: text(string(make([]byte, 1234))), want: "1,234 characters"},
			{name: "counts the lines of a value of more than one", v: text("a\nb"), want: "3 characters · 2 lines"},
			{name: "counts the line a final line break starts", v: text("a\n"), want: "2 characters · 2 lines"},
			{name: "says Formatted of a value laid out", v: text(`{"a":1}`), formatted: true, want: "7 characters · Formatted"},
			{name: "counts the lines before it says Formatted", v: text("[1,\n2]"), formatted: true, want: "6 characters · 2 lines · Formatted"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := size(tt.v, tt.formatted); got != tt.want {
					t.Errorf("got %q, want %q", got, tt.want)
				}
			})
		}
	})

	t.Run("choosing the cell it shows", func(t *testing.T) {
		tests := []struct {
			name string
			// cursor is the column the keys are on, as the table names it, and "" for none.
			cursor string
			// row is the row chosen, the first when not set, and -1 for none.
			row  int
			want cell
			// ok is set where there is a cell to show.
			ok bool
		}{
			{name: "takes the cell the keys are on", cursor: "1", want: cell{0, 1}, ok: true},
			{name: "takes the last cell when the keys are on it", cursor: "1", row: 1, want: cell{1, 1}, ok: true},
			{name: "takes none when no row is chosen", cursor: "1", row: -1},
			{name: "takes none in a row past the rows", cursor: "0", row: 2},
			{name: "takes none when the keys are on no column"},
			{name: "takes none in a column past the columns", cursor: "2"},
			{name: "takes none for what is no column", cursor: "name"},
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
	})
}
