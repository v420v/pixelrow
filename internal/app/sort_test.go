package app

import (
	"reflect"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/driver"
)

// valuesOf returns a row per text, of that one value, and of NULL for "NULL".
func valuesOf(texts ...string) [][]driver.Value {
	var rows [][]driver.Value
	for _, text := range texts {
		rows = append(rows, []driver.Value{{Text: text, Null: text == "NULL"}})
	}
	return rows
}

func TestSorting(t *testing.T) {
	t.Run("of the rows read", func(t *testing.T) {
		tests := []struct {
			name string
			// kind is that of the column sorted by, and text when not set.
			kind       driver.ColumnKind
			descending bool
			rows, want []string
		}{
			{
				name: "sorts text by its letters",
				kind: driver.KindText,
				rows: []string{"b", "a", "c"},
				want: []string{"a", "b", "c"},
			},
			{
				name: "sorts numbers written as text by their letters",
				kind: driver.KindText,
				rows: []string{"10", "9"},
				want: []string{"10", "9"},
			},
			{
				name: "sorts numbers by what they are worth",
				kind: driver.KindNumber,
				rows: []string{"10", "9", "-1.5"},
				want: []string{"-1.5", "9", "10"},
			},
			{
				name:       "sorts from the largest value when descending",
				kind:       driver.KindNumber,
				descending: true,
				rows:       []string{"9", "10", "-1.5"},
				want:       []string{"10", "9", "-1.5"},
			},
			{
				name: "sorts NULL after every value",
				rows: []string{"NULL", "b", "", "a"},
				want: []string{"", "a", "b", "NULL"},
			},
			{
				name:       "sorts NULL before every value when descending",
				kind:       driver.KindNumber,
				descending: true,
				rows:       []string{"1", "NULL", "2"},
				want:       []string{"NULL", "2", "1"},
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				r := &result{cols: []driver.Column{{Name: "v", Kind: tt.kind}}, rows: valuesOf(tt.rows...)}
				r.sortRows(0, tt.descending)
				if want := valuesOf(tt.want...); !reflect.DeepEqual(r.rows, want) {
					t.Errorf("got  %v\nwant %v", r.rows, want)
				}
			})
		}
	})

	t.Run("of rows with edits", func(t *testing.T) {
		r := &result{cols: columns("v"), rows: valuesOf("c", "a", "b")}
		r.edits = &edits{
			columns: []string{"v"},
			cells:   map[cell]driver.Value{{0, 0}: {Text: "edited"}},
			deleted: map[int]bool{1: true},
		}
		r.chosen.Add(2)
		r.sortRows(0, false)
		// The row of c went from first to last, and that of a from second to first.
		t.Run("keeps an edit on the row it was made to", func(t *testing.T) {
			if _, ok := r.edits.cells[cell{2, 0}]; !ok || len(r.edits.cells) != 1 {
				t.Errorf("the edit of c is at %v", r.edits.cells)
			}
		})
		t.Run("keeps a deleted row deleted", func(t *testing.T) {
			if !r.edits.deleted[0] || len(r.edits.deleted) != 1 {
				t.Errorf("the row deleted is %v", r.edits.deleted)
			}
		})
		t.Run("chooses no row by the place it had before", func(t *testing.T) {
			if r.chosen.Len() != 0 {
				t.Error("a row is still chosen by the place it had")
			}
		})
	})

	t.Run("by a click on a header", func(t *testing.T) {
		p := NewQueryPane(testDriver{}, nil, func(fn func()) { fn() })
		r := &result{row: -1, rows: [][]driver.Value{{{Text: "2"}, {Text: "bob"}}, {{Text: "1"}, {Text: "carol"}}, {{Text: "3"}, {Text: "alice"}}}}
		r.setColumns([]driver.Column{{Name: "id", Kind: driver.KindNumber}, {Name: "name"}})
		p.result = r
		tester := ui.NewTester(p.View, 600, 400)
		tester.Frame()
		// Each step starts from where the one before it left the rows.
		steps := []struct {
			name   string
			header string
			// want is the name in the first row after the click.
			want string
		}{
			{name: "sorts ascending on the first click", header: "name", want: "alice"},
			{name: "sorts descending on the second click", header: "name", want: "carol"},
			{name: "sorts by another column ascending when its header is clicked", header: "id", want: "carol"},
			{name: "sorts that column descending on its second click", header: "id", want: "alice"},
		}
		for _, tt := range steps {
			t.Run(tt.name, func(t *testing.T) {
				if err := tester.Click(tt.header); err != nil {
					t.Fatal(err)
				}
				tester.Frame()
				if got := r.rows[0][1].Text; got != tt.want {
					t.Errorf("after a click on %s the first row is %s, not %s", tt.header, got, tt.want)
				}
			})
		}
	})
}
