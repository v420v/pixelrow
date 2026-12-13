package app

import (
	"reflect"
	"slices"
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
				r.sortRows([]sortKey{{col: 0, descending: tt.descending}})
				if want := valuesOf(tt.want...); !reflect.DeepEqual(r.rows, want) {
					t.Errorf("got  %v\nwant %v", r.rows, want)
				}
			})
		}
	})

	t.Run("of the rows read, by several columns", func(t *testing.T) {
		tests := []struct {
			name string
			keys []sortKey
			// want is the names of the rows, in their order.
			want []string
		}{
			{
				name: "sorts by the second column where the first is equal",
				keys: []sortKey{{col: 0}, {col: 1}},
				want: []string{"bob", "dave", "alice", "carol"},
			},
			{
				name: "sorts each column in its own direction",
				keys: []sortKey{{col: 0}, {col: 1, descending: true}},
				want: []string{"dave", "bob", "carol", "alice"},
			},
			{
				name: "sorts by the first column before the second",
				keys: []sortKey{{col: 1}, {col: 0, descending: true}},
				want: []string{"alice", "bob", "carol", "dave"},
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				r := &result{cols: columns("country", "name"), rows: [][]driver.Value{
					{{Text: "JP"}, {Text: "carol"}}, {{Text: "DE"}, {Text: "dave"}}, {{Text: "JP"}, {Text: "alice"}}, {{Text: "DE"}, {Text: "bob"}},
				}}
				r.sortRows(tt.keys)
				var got []string
				for _, row := range r.rows {
					got = append(got, row[1].Text)
				}
				if !slices.Equal(got, tt.want) {
					t.Errorf("got %v, want %v", got, tt.want)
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
		r.sortRows([]sortKey{{col: 0}})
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

	t.Run("of a table with an edit not yet committed", func(t *testing.T) {
		p, queries, wait := tablePane(t, testDriver{}, 250)
		tester := ui.NewTester(p.View, 600, 400)
		p.Reload()
		wait()
		tester.Frame()
		// The database sorts the rows descending on the second click, and a Shift-click on a header that is takes it out of the order.
		for range 2 {
			if err := tester.Click("name"); err != nil {
				t.Fatal(err)
			}
			wait()
			tester.Frame()
		}
		p.result.edits.deleted = map[int]bool{0: true}
		if err := tester.ClickWith(ui.Shift, "name"); err != nil {
			t.Fatal(err)
		}
		tester.Frame()
		t.Run("reads no page after rows that are no longer in the order of the database", func(t *testing.T) {
			asked := len(*queries)
			p.loadMore()
			if len(p.result.sort) != 0 || len(*queries) != asked || p.result.more {
				t.Errorf("with %d headers in the order, asked %q, more %v", len(p.result.sort), (*queries)[asked:], p.result.more)
			}
		})
	})

	t.Run("by a click on a second header with a key held", func(t *testing.T) {
		p := NewQueryPane(testDriver{}, nil, func(fn func()) { fn() })
		r := &result{row: -1, rows: [][]driver.Value{
			{{Text: "JP"}, {Text: "carol"}}, {{Text: "DE"}, {Text: "dave"}}, {{Text: "JP"}, {Text: "alice"}}, {{Text: "DE"}, {Text: "bob"}},
		}}
		r.setColumns(columns("country", "name"))
		p.result = r
		tester := ui.NewTester(p.View, 600, 400)
		tester.Frame()
		// Each step starts from where the one before it left the rows.
		steps := []struct {
			name   string
			mods   ui.Modifiers
			header string
			// want is the names of the rows after the click, and columns how many headers show an order.
			want    []string
			columns int
		}{
			{name: "sorts by one column on a plain click", header: "country", want: []string{"dave", "bob", "carol", "alice"}, columns: 1},
			{name: "sorts by a second column, where the first is equal, on a Shift-click", mods: ui.Shift, header: "name", want: []string{"bob", "dave", "alice", "carol"}, columns: 2},
			{name: "sorts the second column descending on its second Shift-click", mods: ui.Shift, header: "name", want: []string{"dave", "bob", "carol", "alice"}, columns: 2},
			{name: "sorts by the first column alone again on the third Shift-click of the second", mods: ui.Shift, header: "name", want: []string{"dave", "bob", "carol", "alice"}, columns: 1},
			{name: "sorts by a second column on a Cmd-click as on a Shift-click", mods: ui.Cmd, header: "name", want: []string{"bob", "dave", "alice", "carol"}, columns: 2},
			{name: "sorts by one column alone again on a plain click", header: "name", want: []string{"alice", "bob", "carol", "dave"}, columns: 1},
			{name: "sorts the only column descending on a Shift-click of it", mods: ui.Shift, header: "name", want: []string{"dave", "carol", "bob", "alice"}, columns: 1},
			{name: "leaves the rows as they are once no header is in the order", mods: ui.Shift, header: "name", want: []string{"dave", "carol", "bob", "alice"}},
		}
		for _, tt := range steps {
			t.Run(tt.name, func(t *testing.T) {
				if err := tester.ClickWith(tt.mods, tt.header); err != nil {
					t.Fatal(err)
				}
				tester.Frame()
				var got []string
				for _, row := range r.rows {
					got = append(got, row[1].Text)
				}
				if !slices.Equal(got, tt.want) || len(r.sort) != tt.columns {
					t.Errorf("got %v with %d headers in the order, want %v with %d", got, len(r.sort), tt.want, tt.columns)
				}
			})
		}
	})
}
