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

func TestDiagram(t *testing.T) {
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
		{
			name: "draws nothing of a schema with no tables",
			d:    &driver.SchemaDiagram{},
		},
		{
			name:       "shows only the key of a table alone",
			d:          diagramOf([]string{"a"}),
			wantShown:  []string{"id"},
			wantHidden: 1,
		},
		{
			name:      "shows every column when asked for all of them",
			d:         diagramOf([]string{"a"}),
			all:       true,
			wantShown: []string{"id", "note"},
		},
		{
			name:       "shows both ends of a foreign key",
			d:          diagramOf([]string{"a", "b"}, "a>b"),
			wantEdges:  1,
			wantShown:  []string{"id", "b_id"},
			wantHidden: 1,
		},
		{
			name:       "draws two lines for two keys between the same tables",
			d:          diagramOf([]string{"a", "b"}, "a>b", "a>b"),
			wantEdges:  2,
			wantShown:  []string{"id", "b_id", "b_id"},
			wantHidden: 1,
		},
		{
			name:         "draws no line for a key to its own table",
			d:            diagramOf([]string{"a"}, "a>a"),
			wantSelfRefs: 1,
			wantShown:    []string{"id", "a_id"},
			wantHidden:   1,
		},
		{
			name:         "draws no line for a key to a table that is not there",
			d:            diagramOf([]string{"a"}, "a>gone"),
			wantExternal: 1,
			wantShown:    []string{"id", "gone_id"},
			wantHidden:   1,
		},
		{
			name:       "passes over a key of a table that is not there",
			d:          diagramOf([]string{"a"}, "gone>a"),
			wantShown:  []string{"id"},
			wantHidden: 1,
		},
		{
			name: "draws no line for a key into another schema",
			d: func() *driver.SchemaDiagram {
				d := diagramOf([]string{"a", "b"}, "a>b")
				d.ForeignKeys[0].RefSchema = "other"
				return d
			}(),
			wantExternal: 1,
			wantShown:    []string{"id", "b_id"},
			wantHidden:   1,
		},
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

func TestDiagramLayout(t *testing.T) {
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
	// Each shape of schema is held to every rule of the layout.
	shapes := []struct {
		name string
		d    *driver.SchemaDiagram
		// cyclic is set where the keys go round, so that not every table can sit to the left of what it refers to.
		cyclic bool
	}{
		{name: "of no tables", d: &driver.SchemaDiagram{}},
		{name: "of one table", d: diagramOf(names(1))},
		{name: "of tables with no keys", d: diagramOf(names(40))},
		{name: "of a chain", d: diagramOf(names(5), chain(5)...)},
		{name: "of a star", d: diagramOf(names(8), star(8)...)},
		{name: "of a star of more tables than a column holds", d: diagramOf(names(120), star(120)...)},
		{name: "of two groups and tables alone", d: diagramOf(names(9), "t000>t001", "t001>t002", "t003>t004")},
		{name: "of a diamond", d: diagramOf(names(4), "t000>t001", "t000>t002", "t001>t003", "t002>t003")},
		{name: "of a cycle", d: diagramOf(names(3), "t000>t001", "t001>t002", "t002>t000"), cyclic: true},
		{name: "of two tables that refer to each other", d: diagramOf(names(2), "t000>t001", "t001>t000"), cyclic: true},
		{name: "of a long chain", d: diagramOf(names(300), chain(300)...)},
	}
	for _, tt := range shapes {
		t.Run(tt.name, func(t *testing.T) {
			m := newERModel(tt.d, "public", false)
			t.Run("keeps every table inside the plane", func(t *testing.T) {
				for _, a := range m.tables {
					if a.x < erMargin || a.y < erMargin || a.x+erWidth > m.width-erMargin+0.5 || a.y+a.h > m.height-erMargin+0.5 {
						t.Errorf("%s at %v,%v is outside the plane of %v by %v", a.name, a.x, a.y, m.width, m.height)
					}
				}
			})
			t.Run("lets no two tables overlap", func(t *testing.T) {
				for i, a := range m.tables {
					for _, b := range m.tables[i+1:] {
						if a.x < b.x+erWidth && b.x < a.x+erWidth && a.y < b.y+b.h && b.y < a.y+a.h {
							t.Errorf("%s at %v,%v and %s at %v,%v overlap", a.name, a.x, a.y, b.name, b.x, b.y)
						}
					}
				}
			})
			if !tt.cyclic {
				t.Run("puts a table to the left of what it refers to", func(t *testing.T) {
					for _, e := range m.edges {
						if from, to := m.tables[e.from], m.tables[e.to]; from.x >= to.x {
							t.Errorf("%s at x %v is not to the left of %s at x %v, which it refers to", from.name, from.x, to.name, to.x)
						}
					}
				})
			}
			t.Run("puts every table where it was the time before", func(t *testing.T) {
				again := newERModel(tt.d, "public", false)
				for i, a := range m.tables {
					if b := again.tables[i]; a.x != b.x || a.y != b.y {
						t.Errorf("%s is at %v,%v and then at %v,%v", a.name, a.x, a.y, b.x, b.y)
					}
				}
			})
		})
	}
}
