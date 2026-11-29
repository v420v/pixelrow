package app

import (
	"slices"
	"testing"

	"github.com/v420v/pixelrow/internal/driver"
)

func TestNewLinks(t *testing.T) {
	customer := driver.ForeignKey{Columns: "customer_id", RefSchema: "public", RefTable: "customers", RefColumns: "id"}
	revision := driver.ForeignKey{Columns: "note_id, revision", RefSchema: "main", RefTable: "revisions", RefColumns: "note_id, number"}
	type want struct {
		table string
		cols  []int
		refs  []string
	}
	tests := []struct {
		name string
		keys []driver.ForeignKey
		cols []driver.Column
		// want is the link of each column that has one.
		want map[int]want
	}{
		{"no keys", nil, columns("id", "name"), map[int]want{}},
		{"a key of one column", []driver.ForeignKey{customer}, columns("id", "customer_id"), map[int]want{1: {"customers", []int{1}, []string{"id"}}}},
		{"a key of two columns", []driver.ForeignKey{revision}, columns("id", "note_id", "revision"), map[int]want{
			1: {"revisions", []int{1, 2}, []string{"note_id", "number"}},
			2: {"revisions", []int{1, 2}, []string{"note_id", "number"}},
		}},
		{"two keys", []driver.ForeignKey{customer, revision}, columns("customer_id", "note_id", "revision"), map[int]want{
			0: {"customers", []int{0}, []string{"id"}},
			1: {"revisions", []int{1, 2}, []string{"note_id", "number"}},
			2: {"revisions", []int{1, 2}, []string{"note_id", "number"}},
		}},
		{"a column of two keys gets the first", []driver.ForeignKey{customer, {Columns: "customer_id", RefTable: "people", RefColumns: "id"}}, columns("customer_id"), map[int]want{0: {"customers", []int{0}, []string{"id"}}}},
		{"a key whose column the result lacks", []driver.ForeignKey{customer}, columns("id", "name"), map[int]want{}},
		{"a key of two columns of which the result lacks one", []driver.ForeignKey{revision}, columns("id", "note_id"), map[int]want{}},
		{"a column the result has twice", []driver.ForeignKey{customer}, columns("customer_id", "customer_id"), map[int]want{}},
		{"a key that names more columns than it points at", []driver.ForeignKey{{Columns: "a, b", RefTable: "t", RefColumns: "x"}}, columns("a", "b"), map[int]want{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := newLinks(&driver.TableInfo{ForeignKeys: tt.keys}, tt.cols)
			if len(got) != len(tt.want) {
				t.Fatalf("got links for %d columns, want %d", len(got), len(tt.want))
			}
			for col, want := range tt.want {
				l := got[col]
				if l == nil {
					t.Errorf("column %d has no link", col)
					continue
				}
				if l.table != want.table || !slices.Equal(l.cols, want.cols) || !slices.Equal(l.refs, want.refs) {
					t.Errorf("column %d: %s %v %v, want %s %v %v", col, l.table, l.cols, l.refs, want.table, want.cols, want.refs)
				}
			}
		})
	}
}

func TestTarget(t *testing.T) {
	number := driver.Column{Name: "n", Kind: driver.KindNumber}
	word := driver.Column{Name: "s"}
	one := &link{schema: "public", table: "customers", cols: []int{0}, refs: []string{"id"}}
	both := &link{schema: "main", table: "revisions", cols: []int{0, 1}, refs: []string{"note_id", "number"}}
	set := func(v driver.Value) *driver.Value { return &v }
	tests := []struct {
		name string
		cols []driver.Column
		row  []driver.Value
		link *link
		// edits, when set, are those of the result: a cell changed, and rows added.
		cells    map[cell]driver.Value
		inserted [][]*driver.Value
		at       cell
		wantCond string
		// none is set where the cell points at nothing.
		none bool
	}{
		{name: "a number", cols: []driver.Column{number}, row: []driver.Value{text("52")}, link: one, wantCond: `"id" = 52`},
		{name: "a negative number with a fraction", cols: []driver.Column{number}, row: []driver.Value{text("-1.50")}, link: one, wantCond: `"id" = -1.50`},
		{name: "a text", cols: []driver.Column{word}, row: []driver.Value{text("JP")}, link: one, wantCond: `"id" = 'JP'`},
		{name: "a text with a quote", cols: []driver.Column{word}, row: []driver.Value{text("O'Brien")}, link: one, wantCond: `"id" = 'O''Brien'`},
		{name: "a text that ends the string and goes on", cols: []driver.Column{word}, row: []driver.Value{text("x' OR '1'='1")}, link: one, wantCond: `"id" = 'x'' OR ''1''=''1'`},
		{name: "digits in a column of text", cols: []driver.Column{word}, row: []driver.Value{text("007")}, link: one, wantCond: `"id" = '007'`},
		{name: "a number that is not written plainly", cols: []driver.Column{number}, row: []driver.Value{text("1e5")}, link: one, wantCond: `"id" = '1e5'`},
		{name: "a number column holding what is no number", cols: []driver.Column{number}, row: []driver.Value{text("1; DROP TABLE t")}, link: one, wantCond: `"id" = '1; DROP TABLE t'`},
		{name: "an empty text", cols: []driver.Column{word}, row: []driver.Value{text("")}, link: one, wantCond: `"id" = ''`},
		{name: "NULL", cols: []driver.Column{number}, row: []driver.Value{null}, link: one, none: true},
		{name: "a column of no key", cols: []driver.Column{number}, row: []driver.Value{text("1")}, link: nil, none: true},
		{name: "two columns", cols: []driver.Column{number, number}, row: []driver.Value{text("16"), text("1")}, link: both, wantCond: `"note_id" = 16 AND "number" = 1`},
		{name: "two columns, from the second", cols: []driver.Column{number, number}, row: []driver.Value{text("16"), text("1")}, link: both, at: cell{0, 1}, wantCond: `"note_id" = 16 AND "number" = 1`},
		{name: "two columns with a NULL", cols: []driver.Column{number, number}, row: []driver.Value{text("16"), null}, link: both, none: true},
		{name: "the value of an edit not yet committed", cols: []driver.Column{number}, row: []driver.Value{text("52")}, link: one, cells: map[cell]driver.Value{{0, 0}: text("53")}, wantCond: `"id" = 53`},
		{name: "a new row with a value", cols: []driver.Column{number}, row: []driver.Value{text("52")}, link: one, cells: map[cell]driver.Value{}, inserted: [][]*driver.Value{{set(text("7"))}}, wantCond: `"id" = 7`},
		{name: "a new row left to its default", cols: []driver.Column{number}, row: []driver.Value{text("52")}, link: one, cells: map[cell]driver.Value{}, inserted: [][]*driver.Value{{nil}}, none: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &QueryPane{table: &tableRef{drv: testDriver{}}, follow: func(string, string, string) {}}
			r := &result{cols: tt.cols, rows: [][]driver.Value{tt.row}, links: map[int]*link{}}
			if tt.link != nil {
				for _, col := range tt.link.cols {
					r.links[col] = tt.link
				}
			}
			if tt.cells != nil {
				r.edits = &edits{cells: tt.cells, inserted: tt.inserted}
			}
			got, ok := p.target(r, tt.at)
			if ok == tt.none {
				t.Fatalf("target found: %v, want %v (%+v)", ok, !tt.none, got)
			}
			if tt.none {
				return
			}
			if got.cond != tt.wantCond {
				t.Errorf("cond = %s, want %s", got.cond, tt.wantCond)
			}
			if got.schema != tt.link.schema || got.table != tt.link.table {
				t.Errorf("points at %s.%s, want %s.%s", got.schema, got.table, tt.link.schema, tt.link.table)
			}
		})
	}
}

func TestTargetNeedsATableAndAWayToOpen(t *testing.T) {
	r := &result{cols: columns("id"), rows: [][]driver.Value{{text("1")}}, links: map[int]*link{0: {table: "t", cols: []int{0}, refs: []string{"id"}}}}
	tests := []struct {
		name string
		pane *QueryPane
	}{
		{"a pane of no table", &QueryPane{follow: func(string, string, string) {}}},
		{"a pane with nothing that opens", &QueryPane{table: &tableRef{drv: testDriver{}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, ok := tt.pane.target(r, cell{0, 0}); ok {
				t.Error("target found")
			}
		})
	}
}
