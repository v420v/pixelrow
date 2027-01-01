package app

import (
	"errors"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/locales"
)

// oneTable returns a diagram of a table t with the columns given.
func oneTable(cols ...driver.ColumnInfo) *driver.SchemaDiagram {
	return &driver.SchemaDiagram{Tables: []driver.DiagramTable{{Name: "t", Columns: cols}}}
}

// keyBetween returns a diagram of the tables orders and users with a foreign key from the first to the second, on the columns given.
func keyBetween(refSchema, cols, refCols string) *driver.SchemaDiagram {
	return &driver.SchemaDiagram{
		Tables: []driver.DiagramTable{
			{Name: "orders", Columns: []driver.ColumnInfo{{Name: "id", Type: "int", PrimaryKey: true}, {Name: "user_id", Type: "int"}, {Name: "region", Type: "text"}}},
			{Name: "users", Columns: []driver.ColumnInfo{{Name: "id", Type: "int", PrimaryKey: true}, {Name: "region", Type: "text"}}},
		},
		ForeignKeys: []driver.DiagramForeignKey{{Table: "orders", ForeignKey: driver.ForeignKey{Columns: cols, RefSchema: refSchema, RefTable: "users", RefColumns: refCols}}},
	}
}

func TestDiagramAsMermaid(t *testing.T) {
	tests := []struct {
		name string
		d    *driver.SchemaDiagram
		want string
	}{
		{
			name: "writes each table with the type and the name of its columns, and marks the primary key",
			d:    oneTable(driver.ColumnInfo{Name: "id", Type: "int", PrimaryKey: true}, driver.ColumnInfo{Name: "note", Type: "text"}),
			want: "erDiagram\n    \"t\" {\n        int id PK\n        text note\n    }\n",
		},
		{
			name: "writes a foreign key as many rows to one, named by its columns, and marks them",
			d:    keyBetween("public", "user_id, region", "id, region"),
			want: "erDiagram\n" +
				"    \"orders\" {\n        int id PK\n        int user_id FK\n        text region FK\n    }\n" +
				"    \"users\" {\n        int id PK\n        text region\n    }\n" +
				"    \"orders\" }o--|| \"users\" : \"user_id, region\"\n",
		},
		{
			name: "leaves out a foreign key to a table of another schema, as the diagram draws no line for it",
			d:    keyBetween("other", "user_id", "id"),
			want: "erDiagram\n" +
				"    \"orders\" {\n        int id PK\n        int user_id\n        text region\n    }\n" +
				"    \"users\" {\n        int id PK\n        text region\n    }\n",
		},
		{
			name: "marks a column that is both of the primary key and of a foreign key as both",
			d: &driver.SchemaDiagram{
				Tables:      []driver.DiagramTable{{Name: "t", Columns: []driver.ColumnInfo{{Name: "id", Type: "int", PrimaryKey: true}}}},
				ForeignKeys: []driver.DiagramForeignKey{{Table: "t", ForeignKey: driver.ForeignKey{Columns: "id", RefSchema: "public", RefTable: "t", RefColumns: "id"}}},
			},
			want: "erDiagram\n    \"t\" {\n        int id PK, FK\n    }\n    \"t\" }o--|| \"t\" : \"id\"\n",
		},
		{
			name: "writes what a type or a name holds beyond a word of Mermaid as underscores",
			d: oneTable(
				driver.ColumnInfo{Name: "created at", Type: "timestamp with time zone"},
				driver.ColumnInfo{Name: "price", Type: "numeric(10,2)"},
				driver.ColumnInfo{Name: "tags", Type: "text[]"},
				driver.ColumnInfo{Name: "2fa", Type: "bool"},
				driver.ColumnInfo{Name: "名前", Type: "text"},
			),
			want: "erDiagram\n    \"t\" {\n        timestamp_with_time_zone created_at\n        numeric(10_2) price\n        text[] tags\n        bool _fa\n        text __\n    }\n",
		},
		{
			name: "puts an underscore before a word that starts as the mark of a key, which Mermaid would read as one",
			d:    oneTable(driver.ColumnInfo{Name: "pk", Type: "int"}, driver.ColumnInfo{Name: "fk-id", Type: "uk(1)"}, driver.ColumnInfo{Name: "pkey", Type: "int"}),
			want: "erDiagram\n    \"t\" {\n        int _pk\n        _uk(1) _fk-id\n        int pkey\n    }\n",
		},
		{
			name: "writes a column without a type as of an unknown one",
			d:    oneTable(driver.ColumnInfo{Name: "x"}),
			want: "erDiagram\n    \"t\" {\n        unknown x\n    }\n",
		},
		{
			name: "numbers the names that what it cannot write would make the same",
			d: &driver.SchemaDiagram{Tables: []driver.DiagramTable{
				{Name: `a"b`, Columns: []driver.ColumnInfo{{Name: "名前", Type: "text"}, {Name: "住所", Type: "text"}}},
				{Name: "a_b"},
			}},
			want: "erDiagram\n    \"a_b\" {\n        text __\n        text ___2\n    }\n    \"a_b_2\"\n",
		},
		{
			name: "writes a foreign key the database holds twice once",
			d: func() *driver.SchemaDiagram {
				d := keyBetween("public", "user_id", "id")
				d.ForeignKeys = append(d.ForeignKeys, d.ForeignKeys[0])
				return d
			}(),
			want: "erDiagram\n" +
				"    \"orders\" {\n        int id PK\n        int user_id FK\n        text region\n    }\n" +
				"    \"users\" {\n        int id PK\n        text region\n    }\n" +
				"    \"orders\" }o--|| \"users\" : \"user_id\"\n",
		},
		{
			name: "keeps the name of a table as it is in quotes, but for what Mermaid does not read there",
			d:    &driver.SchemaDiagram{Tables: []driver.DiagramTable{{Name: `Mixed Case "Table" 100%`}, {Name: "注文"}}},
			want: "erDiagram\n    \"Mixed Case _Table_ 100_\"\n    \"注文\"\n",
		},
		{
			name: "writes a table without columns by its name alone",
			d:    oneTable(),
			want: "erDiagram\n    \"t\"\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := mermaidText(tt.d, "public"); got != tt.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, tt.want)
			}
		})
	}
}

func TestDiagramAsDBML(t *testing.T) {
	tests := []struct {
		name string
		d    *driver.SchemaDiagram
		want string
	}{
		{
			name: "writes each table with its columns, and marks the primary key",
			d:    oneTable(driver.ColumnInfo{Name: "id", Type: "int", PrimaryKey: true}, driver.ColumnInfo{Name: "note", Type: "text"}),
			want: "Table \"t\" {\n  \"id\" int [pk]\n  \"note\" text\n}\n",
		},
		{
			name: "writes a primary key of several columns as an index of the table",
			d:    oneTable(driver.ColumnInfo{Name: "a", Type: "int", PrimaryKey: true}, driver.ColumnInfo{Name: "b", Type: "int", PrimaryKey: true}),
			want: "Table \"t\" {\n  \"a\" int\n  \"b\" int\n\n  indexes {\n    (\"a\", \"b\") [pk]\n  }\n}\n",
		},
		{
			name: "writes a foreign key as a reference from its column to the one it points at",
			d:    keyBetween("public", "user_id", "id"),
			want: "Table \"orders\" {\n  \"id\" int [pk]\n  \"user_id\" int\n  \"region\" text\n}\n\n" +
				"Table \"users\" {\n  \"id\" int [pk]\n  \"region\" text\n}\n\n" +
				"Ref: \"orders\".\"user_id\" > \"users\".\"id\"\n",
		},
		{
			name: "writes a foreign key of several columns with its columns in brackets",
			d:    keyBetween("public", "user_id, region", "id, region"),
			want: "Table \"orders\" {\n  \"id\" int [pk]\n  \"user_id\" int\n  \"region\" text\n}\n\n" +
				"Table \"users\" {\n  \"id\" int [pk]\n  \"region\" text\n}\n\n" +
				"Ref: \"orders\".(\"user_id\", \"region\") > \"users\".(\"id\", \"region\")\n",
		},
		{
			name: "leaves out a foreign key to a table of another schema",
			d:    keyBetween("other", "user_id", "id"),
			want: "Table \"orders\" {\n  \"id\" int [pk]\n  \"user_id\" int\n  \"region\" text\n}\n\n" +
				"Table \"users\" {\n  \"id\" int [pk]\n  \"region\" text\n}\n",
		},
		{
			name: "writes a foreign key the database holds twice once, as DBML refuses the second",
			d: func() *driver.SchemaDiagram {
				d := keyBetween("public", "user_id", "id")
				d.ForeignKeys = append(d.ForeignKeys, d.ForeignKeys[0])
				return d
			}(),
			want: "Table \"orders\" {\n  \"id\" int [pk]\n  \"user_id\" int\n  \"region\" text\n}\n\n" +
				"Table \"users\" {\n  \"id\" int [pk]\n  \"region\" text\n}\n\n" +
				"Ref: \"orders\".\"user_id\" > \"users\".\"id\"\n",
		},
		{
			name: "names the table and the columns of a foreign key as the tables spell them, where the key was written in another case",
			d: func() *driver.SchemaDiagram {
				d := keyBetween("public", "User_ID", "ID")
				d.ForeignKeys[0].RefTable = "Users"
				return d
			}(),
			want: "Table \"orders\" {\n  \"id\" int [pk]\n  \"user_id\" int\n  \"region\" text\n}\n\n" +
				"Table \"users\" {\n  \"id\" int [pk]\n  \"region\" text\n}\n\n" +
				"Ref: \"orders\".\"user_id\" > \"users\".\"id\"\n",
		},
		{
			name: "leaves out a foreign key that names a column its table does not have",
			d:    keyBetween("public", "user_id", ""),
			want: "Table \"orders\" {\n  \"id\" int [pk]\n  \"user_id\" int\n  \"region\" text\n}\n\n" +
				"Table \"users\" {\n  \"id\" int [pk]\n  \"region\" text\n}\n",
		},
		{
			name: "leaves out a table without columns, which DBML cannot write",
			d:    &driver.SchemaDiagram{Tables: []driver.DiagramTable{{Name: "empty"}, {Name: "t", Columns: []driver.ColumnInfo{{Name: "id", Type: "int"}}}}},
			want: "Table \"t\" {\n  \"id\" int\n}\n",
		},
		{
			name: "numbers the names that a quote it cannot write would make the same",
			d: &driver.SchemaDiagram{Tables: []driver.DiagramTable{
				{Name: `a"b`, Columns: []driver.ColumnInfo{{Name: `x"y`, Type: "int"}, {Name: "x_y", Type: "int"}}},
				{Name: "a_b", Columns: []driver.ColumnInfo{{Name: "id", Type: "int"}}},
			}},
			want: "Table \"a_b\" {\n  \"x_y\" int\n  \"x_y_2\" int\n}\n\nTable \"a_b_2\" {\n  \"id\" int\n}\n",
		},
		{
			name: "keeps a type with a length as it is, and puts any other that is not one word in quotes",
			d: oneTable(
				driver.ColumnInfo{Name: "a", Type: "varchar(255)"},
				driver.ColumnInfo{Name: "b", Type: "numeric(10,2)"},
				driver.ColumnInfo{Name: "c", Type: "timestamp with time zone"},
				driver.ColumnInfo{Name: "d", Type: "text[]"},
				driver.ColumnInfo{Name: "e", Type: "enum('a','b')"},
				driver.ColumnInfo{Name: "f", Type: ""},
				driver.ColumnInfo{Name: "g", Type: "character varying(255)"},
			),
			want: "Table \"t\" {\n  \"a\" varchar(255)\n  \"b\" numeric(10,2)\n  \"c\" \"timestamp with time zone\"\n  \"d\" \"text[]\"\n  \"e\" \"enum('a','b')\"\n  \"f\" \"unknown\"\n  \"g\" \"character varying(255)\"\n}\n",
		},
		{
			name: "keeps a name as it is in quotes, but for a quote, which DBML cannot write there",
			d:    &driver.SchemaDiagram{Tables: []driver.DiagramTable{{Name: `Mixed "Case" 注文`, Columns: []driver.ColumnInfo{{Name: "created at", Type: "date"}}}}},
			want: "Table \"Mixed _Case_ 注文\" {\n  \"created at\" date\n}\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := dbmlText(tt.d, "public"); got != tt.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, tt.want)
			}
		})
	}
}

func TestExportingADiagram(t *testing.T) {
	// diagram returns the diagram of d, as read, and the window it shows in.
	diagram := func(d *driver.SchemaDiagram) (*erDiagram, *ui.Tester) {
		e := &erDiagram{schema: "public", started: true, found: -1, source: d}
		if d != nil {
			e.model = newERModel(d, "public", false)
		}
		tester := ui.NewTester(e.view, 900, 500)
		tester.Frame()
		return e, tester
	}
	tests := []struct {
		name string
		item string
		want string
	}{
		{name: "copies the diagram as Mermaid from the menu of its export button", item: locales.DiagramCopyMermaid(), want: mermaidText(diagramOf([]string{"a", "b"}, "a>b"), "public")},
		{name: "copies the diagram as DBML from the menu of its export button", item: locales.DiagramCopyDBML(), want: dbmlText(diagramOf([]string{"a", "b"}, "a>b"), "public")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, tester := diagram(diagramOf([]string{"a", "b"}, "a>b"))
			if err := tester.Click(locales.DiagramExport()); err != nil {
				t.Fatal(err)
			}
			if err := tester.ChooseMenuItem(tt.item); err != nil {
				t.Fatal(err)
			}
			if got := tester.Clipboard(); got != tt.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, tt.want)
			}
		})
	}
	t.Run("copies every column, also while the diagram shows the keys alone", func(t *testing.T) {
		_, tester := diagram(diagramOf([]string{"a"}))
		if err := tester.Click(locales.DiagramExport()); err != nil {
			t.Fatal(err)
		}
		if err := tester.ChooseMenuItem(locales.DiagramCopyDBML()); err != nil {
			t.Fatal(err)
		}
		if got, want := tester.Clipboard(), "Table \"a\" {\n  \"id\" int [pk]\n  \"note\" text\n}\n"; got != want {
			t.Errorf("got:\n%s\nwant:\n%s", got, want)
		}
	})
	t.Run("offers nothing to export after a reload failed, as the tab no longer shows what was read", func(t *testing.T) {
		e, tester := diagram(diagramOf([]string{"a"}))
		e.err = errors.New("connection refused")
		tester.Frame()
		tester.Click(locales.DiagramExport())
		if err := tester.ChooseMenuItem(locales.DiagramCopyMermaid()); err == nil {
			t.Error("the menu opened")
		}
	})
	for _, tt := range []struct {
		name string
		d    *driver.SchemaDiagram
	}{
		{name: "offers nothing to export of a schema without tables", d: &driver.SchemaDiagram{}},
		{name: "offers nothing to export before the diagram is read", d: nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, tester := diagram(tt.d)
			tester.Click(locales.DiagramExport())
			if err := tester.ChooseMenuItem(locales.DiagramCopyMermaid()); err == nil {
				t.Error("the menu opened")
			}
		})
	}
}
