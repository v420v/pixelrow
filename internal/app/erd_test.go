package app

import (
	"fmt"
	"slices"
	"testing"

	"github.com/v420v/pixelrow/internal/driver"
)

// diagramOf returns a diagram of tables named by names, each with a key id and one column for every table it refers to.
// refs writes the foreign keys as "from>to".
func diagramOf(names []string, refs ...string) *driver.SchemaDiagram {
	d := &driver.SchemaDiagram{}
	cols := map[string][]driver.ColumnInfo{}
	for _, ref := range refs {
		var from, to string
		for i := range ref {
			if ref[i] == '>' {
				from, to = ref[:i], ref[i+1:]
			}
		}
		cols[from] = append(cols[from], driver.ColumnInfo{Name: to + "_id", Type: "int"})
		d.ForeignKeys = append(d.ForeignKeys, driver.DiagramForeignKey{Table: from, ForeignKey: driver.ForeignKey{Columns: to + "_id", RefSchema: "public", RefTable: to, RefColumns: "id"}})
	}
	for _, name := range names {
		table := driver.DiagramTable{Name: name, Columns: []driver.ColumnInfo{{Name: "id", Type: "int", PrimaryKey: true}, {Name: "note", Type: "text"}}}
		table.Columns = append(table.Columns, cols[name]...)
		d.Tables = append(d.Tables, table)
	}
	return d
}

func TestNewERModel(t *testing.T) {
	tests := []struct {
		name string
		d    *driver.SchemaDiagram
		// all draws every column, not the keys alone.
		all          bool
		wantEdges    int
		wantExternal int
		wantSelfRefs int
		// wantShown is the columns the first table draws, by name.
		wantShown []string
		// wantHidden is how many it leaves out.
		wantHidden int
	}{
		{name: "no tables", d: &driver.SchemaDiagram{}},
		{name: "a table alone shows its key", d: diagramOf([]string{"a"}), wantShown: []string{"id"}, wantHidden: 1},
		{name: "a table alone, with every column", d: diagramOf([]string{"a"}), all: true, wantShown: []string{"id", "note"}},
		{name: "a foreign key shows both of its ends", d: diagramOf([]string{"a", "b"}, "a>b"), wantEdges: 1, wantShown: []string{"id", "b_id"}, wantHidden: 1},
		{name: "two keys between the same tables are two lines", d: diagramOf([]string{"a", "b"}, "a>b", "a>b"), wantEdges: 2, wantShown: []string{"id", "b_id", "b_id"}, wantHidden: 1},
		{name: "a key to its own table gets no line", d: diagramOf([]string{"a"}, "a>a"), wantSelfRefs: 1, wantShown: []string{"id", "a_id"}, wantHidden: 1},
		{name: "a key to a table that is not there gets no line", d: diagramOf([]string{"a"}, "a>gone"), wantExternal: 1, wantShown: []string{"id", "gone_id"}, wantHidden: 1},
		{name: "a key of a table that is not there is passed over", d: diagramOf([]string{"a"}, "gone>a"), wantShown: []string{"id"}, wantHidden: 1},
		{name: "a key into another schema gets no line", d: func() *driver.SchemaDiagram {
			d := diagramOf([]string{"a", "b"}, "a>b")
			d.ForeignKeys[0].RefSchema = "other"
			return d
		}(), wantExternal: 1, wantShown: []string{"id", "b_id"}, wantHidden: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newERModel(tt.d, "public", tt.all)
			if len(m.edges) != tt.wantEdges || m.external != tt.wantExternal || m.selfRefs != tt.wantSelfRefs {
				t.Errorf("edges %d, external %d, own %d, want %d, %d, %d", len(m.edges), m.external, m.selfRefs, tt.wantEdges, tt.wantExternal, tt.wantSelfRefs)
			}
			if len(m.tables) == 0 {
				return
			}
			first := m.tables[0]
			var shown []string
			for _, col := range first.shown {
				shown = append(shown, first.cols[col].name)
			}
			if !slices.Equal(shown, tt.wantShown) || first.hidden() != tt.wantHidden {
				t.Errorf("shows %v and hides %d, want %v and %d", shown, first.hidden(), tt.wantShown, tt.wantHidden)
			}
			rows := len(first.shown)
			if first.hidden() > 0 {
				rows++
			}
			if want := float32(erHeader + rows*erRow + erFoot); first.h != want {
				t.Errorf("height %v, want %v", first.h, want)
			}
		})
	}
}

func TestERLayout(t *testing.T) {
	names := func(n int) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = fmt.Sprintf("t%03d", i)
		}
		return out
	}
	chain := func(n int) []string {
		var refs []string
		for i := 0; i < n-1; i++ {
			refs = append(refs, fmt.Sprintf("t%03d>t%03d", i, i+1))
		}
		return refs
	}
	star := func(n int) []string {
		var refs []string
		for i := 1; i < n; i++ {
			refs = append(refs, fmt.Sprintf("t%03d>t000", i))
		}
		return refs
	}
	tests := []struct {
		name string
		d    *driver.SchemaDiagram
		// cyclic is set where the keys go round, so that not every table can sit to the left of what it refers to.
		cyclic bool
	}{
		{"no tables", &driver.SchemaDiagram{}, false},
		{"one table", diagramOf(names(1)), false},
		{"tables with no keys", diagramOf(names(40)), false},
		{"a chain", diagramOf(names(5), chain(5)...), false},
		{"a star", diagramOf(names(8), star(8)...), false},
		{"a star of more tables than a column holds", diagramOf(names(120), star(120)...), false},
		{"two groups and tables alone", diagramOf(names(9), "t000>t001", "t001>t002", "t003>t004"), false},
		{"a diamond", diagramOf(names(4), "t000>t001", "t000>t002", "t001>t003", "t002>t003"), false},
		{"a cycle", diagramOf(names(3), "t000>t001", "t001>t002", "t002>t000"), true},
		{"two tables that refer to each other", diagramOf(names(2), "t000>t001", "t001>t000"), true},
		{"a long chain", diagramOf(names(300), chain(300)...), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newERModel(tt.d, "public", false)
			for i, a := range m.tables {
				if a.x < erMargin || a.y < erMargin || a.x+erWidth > m.width-erMargin+0.5 || a.y+a.h > m.height-erMargin+0.5 {
					t.Errorf("%s at %v,%v is outside the plane of %v by %v", a.name, a.x, a.y, m.width, m.height)
				}
				for _, b := range m.tables[i+1:] {
					if a.x < b.x+erWidth && b.x < a.x+erWidth && a.y < b.y+b.h && b.y < a.y+a.h {
						t.Errorf("%s at %v,%v and %s at %v,%v overlap", a.name, a.x, a.y, b.name, b.x, b.y)
					}
				}
			}
			if !tt.cyclic {
				for _, e := range m.edges {
					if from, to := m.tables[e.from], m.tables[e.to]; from.x >= to.x {
						t.Errorf("%s at x %v is not to the left of %s at x %v, which it refers to", from.name, from.x, to.name, to.x)
					}
				}
			}
			again := newERModel(tt.d, "public", false)
			for i, a := range m.tables {
				if b := again.tables[i]; a.x != b.x || a.y != b.y {
					t.Errorf("%s is at %v,%v and then at %v,%v", a.name, a.x, a.y, b.x, b.y)
				}
			}
		})
	}
}
