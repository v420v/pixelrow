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

func TestSortRows(t *testing.T) {
	tests := []struct {
		name       string
		kind       driver.ColumnKind
		descending bool
		rows, want []string
	}{
		{"text by its letters", driver.KindText, false, []string{"b", "a", "c"}, []string{"a", "b", "c"}},
		{"numbers written as text by their letters", driver.KindText, false, []string{"10", "9"}, []string{"10", "9"}},
		{"numbers by what they are worth", driver.KindNumber, false, []string{"10", "9", "-1.5"}, []string{"-1.5", "9", "10"}},
		{"down", driver.KindNumber, true, []string{"9", "10", "-1.5"}, []string{"10", "9", "-1.5"}},
		{"NULL after every value", driver.KindText, false, []string{"NULL", "b", "", "a"}, []string{"", "a", "b", "NULL"}},
		{"NULL first going down", driver.KindNumber, true, []string{"1", "NULL", "2"}, []string{"NULL", "2", "1"}},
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
}

func TestSortRowsKeepsEdits(t *testing.T) {
	r := &result{cols: columns("v"), rows: valuesOf("c", "a", "b")}
	r.edits = &edits{
		columns: []string{"v"},
		cells:   map[cell]driver.Value{{0, 0}: {Text: "edited"}},
		deleted: map[int]bool{1: true},
	}
	r.chosen.Add(2)
	r.sortRows(0, false)
	// The row of c went from first to last, and that of a from second to first.
	if _, ok := r.edits.cells[cell{2, 0}]; !ok || len(r.edits.cells) != 1 {
		t.Errorf("the edit of c is at %v", r.edits.cells)
	}
	if !r.edits.deleted[0] || len(r.edits.deleted) != 1 {
		t.Errorf("the row deleted is %v", r.edits.deleted)
	}
	if r.chosen.Len() != 0 {
		t.Error("a row is still chosen by the place it had")
	}
}

func TestOrdered(t *testing.T) {
	const all = `SELECT * FROM "public"."users"`
	ref := &tableRef{schema: "public", table: "users", sql: all, drv: testDriver{}}
	open := &result{stopped: true}
	tests := []struct {
		name string
		// before is what the pane put at the end of its last query.
		before     string
		table      *tableRef
		sql        string
		read       bool
		edits      int
		descending bool
		// want is "" where the rows read are sorted instead.
		want string
	}{
		{"rows of the table with more to read", "", ref, all, false, 0, false, all + ` ORDER BY "name"`},
		{"down", "", ref, all + ";", false, 0, true, all + ` ORDER BY "name" DESC`},
		{"after a condition", "", ref, all + " WHERE id > 1", false, 0, false, all + ` WHERE id > 1 ORDER BY "name"`},
		{"in place of the order asked for before", ` ORDER BY "id" DESC`, ref, all + ` ORDER BY "id" DESC`, false, 0, false, all + ` ORDER BY "name"`},
		{"rows all read", "", ref, all, true, 0, false, ""},
		{"rows with edits, which another query would lose", "", ref, all, false, 1, false, ""},
		{"a query of no table", "", nil, "SELECT 1", false, 0, false, ""},
		{"a query of another table", "", ref, `SELECT * FROM "public"."orders"`, false, 0, false, ""},
		{"an order of the user's", "", ref, all + " ORDER BY id", false, 0, false, ""},
		{"a limit", "", ref, all + " LIMIT 5000", false, 0, false, ""},
		{"a comment at the end", "", ref, all + " -- every user", false, 0, false, ""},
		{"a command that is not SQL's", "", &tableRef{sql: "SHOW KEYS users IN 0", drv: testDriver{}}, "SHOW KEYS users IN 0", false, 0, false, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &QueryPane{table: tt.table, sorted: sorted{suffix: tt.before}}
			r := &result{sql: tt.sql, cols: columns("id", "name"), stopped: open.stopped && !tt.read, sort: ui.SortOrder{Column: "1", Descending: tt.descending}}
			if tt.edits > 0 {
				r.edits = &edits{deleted: map[int]bool{0: true}}
			}
			got, ok := p.ordered(r, 1)
			if got.sql != tt.want || ok != (tt.want != "") {
				t.Errorf("got %q, %v\nwant %q", got.sql, ok, tt.want)
			}
		})
	}
}

func TestSortByHeader(t *testing.T) {
	p := NewQueryPane(nil, func(fn func()) { fn() })
	r := &result{row: -1, rows: [][]driver.Value{{{Text: "2"}, {Text: "bob"}}, {{Text: "1"}, {Text: "carol"}}, {{Text: "3"}, {Text: "alice"}}}}
	r.setColumns([]driver.Column{{Name: "id", Kind: driver.KindNumber}, {Name: "name"}})
	p.result = r
	tt := ui.NewTester(p.View, 600, 400)
	tt.Frame()
	first := func() string { return r.rows[0][1].Text }
	for _, step := range []struct{ header, want string }{{"name", "alice"}, {"name", "carol"}, {"id", "carol"}, {"id", "alice"}} {
		if err := tt.Click(step.header); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if first() != step.want {
			t.Errorf("after a click on %s the first row is %s, not %s", step.header, first(), step.want)
		}
	}
}
