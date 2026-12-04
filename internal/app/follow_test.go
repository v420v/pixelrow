package app

import (
	"slices"
	"testing"

	"github.com/v420v/pixelrow/internal/driver"
)

func TestFollowingForeignKeys(t *testing.T) {
	t.Run("in a result", func(t *testing.T) {
		customer := driver.ForeignKey{Columns: "customer_id", RefSchema: "public", RefTable: "customers", RefColumns: "id"}
		revision := driver.ForeignKey{Columns: "note_id, revision", RefSchema: "main", RefTable: "revisions", RefColumns: "note_id, number"}
		type want struct {
			table string
			cols  []int
			refs  []string
		}
		toRevisions := want{table: "revisions", cols: []int{1, 2}, refs: []string{"note_id", "number"}}
		tests := []struct {
			name string
			keys []driver.ForeignKey
			cols []driver.Column
			// want is the link of each column that has one.
			want map[int]want
		}{
			{
				name: "links no column of a table without keys",
				cols: columns("id", "name"),
			},
			{
				name: "links the column of a key of one column",
				keys: []driver.ForeignKey{customer},
				cols: columns("id", "customer_id"),
				want: map[int]want{1: {table: "customers", cols: []int{1}, refs: []string{"id"}}},
			},
			{
				name: "links both columns of a key of two columns",
				keys: []driver.ForeignKey{revision},
				cols: columns("id", "note_id", "revision"),
				want: map[int]want{1: toRevisions, 2: toRevisions},
			},
			{
				name: "links the columns of each of two keys",
				keys: []driver.ForeignKey{customer, revision},
				cols: columns("customer_id", "note_id", "revision"),
				want: map[int]want{
					0: {table: "customers", cols: []int{0}, refs: []string{"id"}},
					1: toRevisions,
					2: toRevisions,
				},
			},
			{
				name: "links a column of two keys by the first",
				keys: []driver.ForeignKey{customer, {Columns: "customer_id", RefTable: "people", RefColumns: "id"}},
				cols: columns("customer_id"),
				want: map[int]want{0: {table: "customers", cols: []int{0}, refs: []string{"id"}}},
			},
			{
				name: "links no column of a key whose column the result lacks",
				keys: []driver.ForeignKey{customer},
				cols: columns("id", "name"),
			},
			{
				name: "links no column of a key of two columns of which the result lacks one",
				keys: []driver.ForeignKey{revision},
				cols: columns("id", "note_id"),
			},
			{
				name: "links no column that the result has twice",
				keys: []driver.ForeignKey{customer},
				cols: columns("customer_id", "customer_id"),
			},
			{
				name: "links no column of a key that names more columns than it points at",
				keys: []driver.ForeignKey{{Columns: "a, b", RefTable: "t", RefColumns: "x"}},
				cols: columns("a", "b"),
			},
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
	})

	t.Run("from a cell", func(t *testing.T) {
		number := driver.Column{Name: "n", Kind: driver.KindNumber}
		word := driver.Column{Name: "s"}
		one := &link{schema: "public", table: "customers", cols: []int{0}, refs: []string{"id"}}
		both := &link{schema: "main", table: "revisions", cols: []int{0, 1}, refs: []string{"note_id", "number"}}
		set := func(v driver.Value) *driver.Value { return &v }
		tests := []struct {
			name string
			// cols are the columns of the result, and one of numbers when not set.
			cols []driver.Column
			row  []driver.Value
			// link is the key of the columns, and one when not set.
			link *link
			// noKey is set for a result whose columns are of no key.
			noKey bool
			// cells and inserted are the edits of the result: a cell changed, and rows added.
			cells    map[cell]driver.Value
			inserted [][]*driver.Value
			at       cell
			// wantCond is "" where the cell points at nothing.
			wantCond string
		}{
			{
				name:     "finds the row by a number as it is written",
				row:      []driver.Value{text("52")},
				wantCond: `"id" = 52`,
			},
			{
				name:     "finds the row by a negative number with a fraction as it is written",
				row:      []driver.Value{text("-1.50")},
				wantCond: `"id" = -1.50`,
			},
			{
				name:     "finds the row by a text in quotes",
				cols:     []driver.Column{word},
				row:      []driver.Value{text("JP")},
				wantCond: `"id" = 'JP'`,
			},
			{
				name:     "doubles a quote within a text",
				cols:     []driver.Column{word},
				row:      []driver.Value{text("O'Brien")},
				wantCond: `"id" = 'O''Brien'`,
			},
			{
				name:     "keeps within its quotes a text that ends the string and goes on",
				cols:     []driver.Column{word},
				row:      []driver.Value{text("x' OR '1'='1")},
				wantCond: `"id" = 'x'' OR ''1''=''1'`,
			},
			{
				name:     "quotes digits in a column of text",
				cols:     []driver.Column{word},
				row:      []driver.Value{text("007")},
				wantCond: `"id" = '007'`,
			},
			{
				name:     "quotes a number that is not written plainly",
				row:      []driver.Value{text("1e5")},
				wantCond: `"id" = '1e5'`,
			},
			{
				name:     "quotes what is no number in a column of numbers",
				row:      []driver.Value{text("1; DROP TABLE t")},
				wantCond: `"id" = '1; DROP TABLE t'`,
			},
			{
				name:     "finds the row by an empty text",
				cols:     []driver.Column{word},
				row:      []driver.Value{text("")},
				wantCond: `"id" = ''`,
			},
			{
				name: "points at nothing from NULL",
				row:  []driver.Value{null},
			},
			{
				name:  "points at nothing from a column of no key",
				row:   []driver.Value{text("1")},
				noKey: true,
			},
			{
				name:     "finds the row by both columns of a key of two",
				cols:     []driver.Column{number, number},
				row:      []driver.Value{text("16"), text("1")},
				link:     both,
				wantCond: `"note_id" = 16 AND "number" = 1`,
			},
			{
				name:     "finds the same row from the second column of a key of two",
				cols:     []driver.Column{number, number},
				row:      []driver.Value{text("16"), text("1")},
				link:     both,
				at:       cell{0, 1},
				wantCond: `"note_id" = 16 AND "number" = 1`,
			},
			{
				name: "points at nothing when a column of a key of two is NULL",
				cols: []driver.Column{number, number},
				row:  []driver.Value{text("16"), null},
				link: both,
			},
			{
				name:     "finds the row by the value of an edit not yet committed",
				row:      []driver.Value{text("52")},
				cells:    map[cell]driver.Value{{0, 0}: text("53")},
				wantCond: `"id" = 53`,
			},
			{
				name:     "finds the row by the value given to a new row",
				row:      []driver.Value{text("52")},
				inserted: [][]*driver.Value{{set(text("7"))}},
				wantCond: `"id" = 7`,
			},
			{
				name:     "points at nothing from a new row left to its default",
				row:      []driver.Value{text("52")},
				inserted: [][]*driver.Value{{nil}},
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				p := &QueryPane{table: &tableRef{drv: testDriver{}}, follow: func(string, string, string) {}}
				cols := tt.cols
				if cols == nil {
					cols = []driver.Column{number}
				}
				r := &result{cols: cols, rows: [][]driver.Value{tt.row}, links: map[int]*link{}}
				link := tt.link
				if link == nil && !tt.noKey {
					link = one
				}
				if link != nil {
					for _, col := range link.cols {
						r.links[col] = link
					}
				}
				if tt.cells != nil || tt.inserted != nil {
					cells := tt.cells
					if cells == nil {
						cells = map[cell]driver.Value{}
					}
					r.edits = &edits{cells: cells, inserted: tt.inserted}
				}
				got, ok := p.target(r, tt.at)
				if ok != (tt.wantCond != "") {
					t.Fatalf("target found: %v, want %v (%+v)", ok, tt.wantCond != "", got)
				}
				if !ok {
					return
				}
				if got.cond != tt.wantCond {
					t.Errorf("cond = %s, want %s", got.cond, tt.wantCond)
				}
				if got.schema != link.schema || got.table != link.table {
					t.Errorf("points at %s.%s, want %s.%s", got.schema, got.table, link.schema, link.table)
				}
			})
		}
	})

	t.Run("from a pane that cannot open a table", func(t *testing.T) {
		r := &result{cols: columns("id"), rows: [][]driver.Value{{text("1")}}, links: map[int]*link{0: {table: "t", cols: []int{0}, refs: []string{"id"}}}}
		tests := []struct {
			name string
			pane *QueryPane
		}{
			{
				name: "points at nothing when the pane shows no table",
				pane: &QueryPane{follow: func(string, string, string) {}},
			},
			{
				name: "points at nothing when the pane has nothing that opens a table",
				pane: &QueryPane{table: &tableRef{drv: testDriver{}}},
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if _, ok := tt.pane.target(r, cell{0, 0}); ok {
					t.Error("target found")
				}
			})
		}
	})
}
