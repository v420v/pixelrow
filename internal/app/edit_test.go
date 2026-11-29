package app

import (
	"slices"
	"testing"

	"github.com/v420v/pixelrow/internal/driver"
)

func TestTableRefSelects(t *testing.T) {
	ref := &tableRef{schema: "public", table: "users", sql: `SELECT * FROM "public"."users"`, drv: testDriver{}}
	tests := []struct {
		name string
		sql  string
		want bool
	}{
		{"the table's own query", `SELECT * FROM "public"."users"`, true},
		{"with a semicolon", `SELECT * FROM "public"."users";`, true},
		{"with space around", "  SELECT * FROM \"public\".\"users\"  \n", true},
		{"with a condition", `SELECT * FROM "public"."users" WHERE id = 1`, true},
		{"with an order on the next line", "SELECT * FROM \"public\".\"users\"\nORDER BY id DESC", true},
		{"with a limit", `SELECT * FROM "public"."users" LIMIT 10`, true},
		{"another table", `SELECT * FROM "public"."orders"`, false},
		{"a table whose name starts the same", `SELECT * FROM "public"."users"_old`, false},
		{"chosen columns", `SELECT id FROM "public"."users"`, false},
		{"a join written with a comma", `SELECT * FROM "public"."users", "public"."orders"`, false},
		{"a union", `SELECT * FROM "public"."users" UNION SELECT * FROM "public"."admins"`, false},
		{"an intersect", `SELECT * FROM "public"."users" INTERSECT SELECT * FROM "public"."admins"`, false},
		{"an except", `SELECT * FROM "public"."users" EXCEPT SELECT * FROM "public"."admins"`, false},
		{"a second statement", `SELECT * FROM "public"."users"; DELETE FROM "public"."users"`, false},
		{"a dollar quoted string", `SELECT * FROM "public"."users" WHERE name = $$a$$`, false},
		{"empty", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ref.selects(tt.sql); got != tt.want {
				t.Errorf("selects(%q) = %v, want %v", tt.sql, got, tt.want)
			}
		})
	}
}

func TestNewEdits(t *testing.T) {
	ref := &tableRef{schema: "public", table: "users", drv: testDriver{}}
	info := func(cols ...driver.ColumnInfo) *driver.TableInfo { return &driver.TableInfo{Columns: cols} }
	id := driver.ColumnInfo{Name: "id", PrimaryKey: true}
	tests := []struct {
		name string
		info *driver.TableInfo
		cols []driver.Column
		// editable is false for a result that gets no edits.
		editable   bool
		wantKey    []int
		wantLocked []bool
	}{
		{"a key and a column", info(id, driver.ColumnInfo{Name: "name"}), columns("id", "name"), true, []int{0}, []bool{false, false}},
		{"a key of two columns", info(driver.ColumnInfo{Name: "a", PrimaryKey: true}, driver.ColumnInfo{Name: "b", PrimaryKey: true}, driver.ColumnInfo{Name: "c"}), columns("a", "b", "c"), true, []int{0, 1}, []bool{false, false, false}},
		{"a key that is not first", info(driver.ColumnInfo{Name: "name"}, id), columns("name", "id"), true, []int{1}, []bool{false, false}},
		{"a binary column", info(id, driver.ColumnInfo{Name: "photo"}), []driver.Column{{Name: "id"}, {Name: "photo", Kind: driver.KindBinary}}, true, []int{0}, []bool{false, true}},
		{"no key", info(driver.ColumnInfo{Name: "a"}, driver.ColumnInfo{Name: "b"}), columns("a", "b"), false, nil, nil},
		{"fewer columns than the table", info(id, driver.ColumnInfo{Name: "name"}), columns("id"), false, nil, nil},
		{"more columns than the table", info(id), columns("id", "extra"), false, nil, nil},
		{"columns under other names", info(id, driver.ColumnInfo{Name: "name"}), columns("id", "title"), false, nil, nil},
		{"columns in another order", info(id, driver.ColumnInfo{Name: "name"}), columns("name", "id"), false, nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEdits(ref, tt.info, tt.cols)
			if (e != nil) != tt.editable {
				t.Fatalf("newEdits gave edits: %v, want %v", e != nil, tt.editable)
			}
			if e == nil {
				return
			}
			if e.table != `"public"."users"` {
				t.Errorf("table = %s", e.table)
			}
			if !slices.Equal(e.key, tt.wantKey) {
				t.Errorf("key = %v, want %v", e.key, tt.wantKey)
			}
			if !slices.Equal(e.locked, tt.wantLocked) {
				t.Errorf("locked = %v, want %v", e.locked, tt.wantLocked)
			}
		})
	}
}

func TestEditsStatements(t *testing.T) {
	rows := [][]driver.Value{
		{text("1"), text("Ann"), text("ann@example.com")},
		{text("2"), text("Bob"), null},
		{text("3"), text("Cy"), text("cy@example.com")},
	}
	set := func(v driver.Value) *driver.Value { return &v }
	tests := []struct {
		name string
		key  []int
		// The edits, as the grid records them.
		cells    map[cell]driver.Value
		deleted  map[int]bool
		inserted [][]*driver.Value
		want     []statement
	}{
		{name: "nothing", key: []int{0}},
		{
			name:  "one cell",
			key:   []int{0},
			cells: map[cell]driver.Value{{1, 1}: text("Rob")},
			want:  []statement{{`UPDATE "public"."users" SET "name" = $1 WHERE "id" = $2`, []driver.Value{text("Rob"), text("2")}}},
		},
		{
			name:  "two cells of a row, in the order of the columns",
			key:   []int{0},
			cells: map[cell]driver.Value{{0, 2}: text("a@b.c"), {0, 1}: text("Anna")},
			want:  []statement{{`UPDATE "public"."users" SET "name" = $1, "email" = $2 WHERE "id" = $3`, []driver.Value{text("Anna"), text("a@b.c"), text("1")}}},
		},
		{
			name:  "cells of two rows, in the order of the rows",
			key:   []int{0},
			cells: map[cell]driver.Value{{2, 1}: text("Cyd"), {0, 1}: text("Anna")},
			want: []statement{
				{`UPDATE "public"."users" SET "name" = $1 WHERE "id" = $2`, []driver.Value{text("Anna"), text("1")}},
				{`UPDATE "public"."users" SET "name" = $1 WHERE "id" = $2`, []driver.Value{text("Cyd"), text("3")}},
			},
		},
		{
			name:  "a cell set to NULL",
			key:   []int{0},
			cells: map[cell]driver.Value{{0, 2}: null},
			want:  []statement{{`UPDATE "public"."users" SET "email" = $1 WHERE "id" = $2`, []driver.Value{null, text("1")}}},
		},
		{
			name:  "the key itself, found by the value it was read with",
			key:   []int{0},
			cells: map[cell]driver.Value{{1, 0}: text("20")},
			want:  []statement{{`UPDATE "public"."users" SET "id" = $1 WHERE "id" = $2`, []driver.Value{text("20"), text("2")}}},
		},
		{
			name:  "a key of two columns",
			key:   []int{0, 1},
			cells: map[cell]driver.Value{{0, 2}: text("a@b.c")},
			want:  []statement{{`UPDATE "public"."users" SET "email" = $1 WHERE "id" = $2 AND "name" = $3`, []driver.Value{text("a@b.c"), text("1"), text("Ann")}}},
		},
		{
			name:    "a deleted row",
			key:     []int{0},
			deleted: map[int]bool{1: true},
			want:    []statement{{`DELETE FROM "public"."users" WHERE "id" = $1`, []driver.Value{text("2")}}},
		},
		{
			name:    "deleted rows, in the order of the rows",
			key:     []int{0},
			deleted: map[int]bool{2: true, 0: true},
			want: []statement{
				{`DELETE FROM "public"."users" WHERE "id" = $1`, []driver.Value{text("1")}},
				{`DELETE FROM "public"."users" WHERE "id" = $1`, []driver.Value{text("3")}},
			},
		},
		{
			name:    "a cell of a deleted row is not updated",
			key:     []int{0},
			cells:   map[cell]driver.Value{{1, 1}: text("Rob")},
			deleted: map[int]bool{1: true},
			want:    []statement{{`DELETE FROM "public"."users" WHERE "id" = $1`, []driver.Value{text("2")}}},
		},
		{
			name:     "a new row with some values",
			key:      []int{0},
			inserted: [][]*driver.Value{{nil, set(text("Di")), set(null)}},
			want:     []statement{{`INSERT INTO "public"."users" ("name", "email") VALUES ($1, $2)`, []driver.Value{text("Di"), null}}},
		},
		{
			name:     "a new row of defaults alone",
			key:      []int{0},
			inserted: [][]*driver.Value{{nil, nil, nil}},
			want:     []statement{{`INSERT INTO "public"."users" DEFAULT VALUES`, nil}},
		},
		{
			name: "new rows, the first added first",
			key:  []int{0},
			// The newest row is the first of inserted.
			inserted: [][]*driver.Value{{nil, set(text("second")), nil}, {nil, set(text("first")), nil}},
			want: []statement{
				{`INSERT INTO "public"."users" ("name") VALUES ($1)`, []driver.Value{text("first")}},
				{`INSERT INTO "public"."users" ("name") VALUES ($1)`, []driver.Value{text("second")}},
			},
		},
		{
			name:     "deletes, then updates, then inserts",
			key:      []int{0},
			cells:    map[cell]driver.Value{{0, 1}: text("Anna")},
			deleted:  map[int]bool{2: true},
			inserted: [][]*driver.Value{{nil, set(text("Di")), nil}},
			want: []statement{
				{`DELETE FROM "public"."users" WHERE "id" = $1`, []driver.Value{text("3")}},
				{`UPDATE "public"."users" SET "name" = $1 WHERE "id" = $2`, []driver.Value{text("Anna"), text("1")}},
				{`INSERT INTO "public"."users" ("name") VALUES ($1)`, []driver.Value{text("Di")}},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := &edits{table: `"public"."users"`, columns: []string{"id", "name", "email"}, key: tt.key, cells: tt.cells, deleted: tt.deleted, inserted: tt.inserted}
			got := e.statements(testDriver{}, rows)
			if len(got) != len(tt.want) {
				t.Fatalf("got %d statements, want %d: %v", len(got), len(tt.want), got)
			}
			for i, want := range tt.want {
				if got[i].sql != want.sql {
					t.Errorf("statement %d:\n got %s\nwant %s", i, got[i].sql, want.sql)
				}
				if !slices.Equal(got[i].args, want.args) {
					t.Errorf("statement %d: args %v, want %v", i, got[i].args, want.args)
				}
			}
		})
	}
}

func TestEditsStatementsQuotesNames(t *testing.T) {
	e := &edits{table: `"s"."a ""b"""`, columns: []string{`i"d`, "na me"}, key: []int{0}, cells: map[cell]driver.Value{{0, 1}: text("x")}}
	got := e.statements(testDriver{}, [][]driver.Value{{text("1"), text("y")}})
	want := `UPDATE "s"."a ""b""" SET "na me" = $1 WHERE "i""d" = $2`
	if len(got) != 1 || got[0].sql != want {
		t.Errorf("got %v, want %s", got, want)
	}
}

func TestSetCell(t *testing.T) {
	set := func(v driver.Value) *driver.Value { return &v }
	tests := []struct {
		name string
		at   cell
		v    driver.Value
		// The state before, and what the cells and the first new row hold after.
		deleted   map[int]bool
		locked    []bool
		inserted  [][]*driver.Value
		wantCells map[cell]driver.Value
		wantNew   []*driver.Value
	}{
		{name: "a new value", at: cell{0, 1}, v: text("Anna"), wantCells: map[cell]driver.Value{{0, 1}: text("Anna")}},
		{name: "the value read is no edit", at: cell{0, 1}, v: text("Ann"), wantCells: map[cell]driver.Value{}},
		{name: "NULL over a value", at: cell{0, 1}, v: null, wantCells: map[cell]driver.Value{{0, 1}: null}},
		{name: "an empty text over NULL", at: cell{1, 1}, v: text(""), wantCells: map[cell]driver.Value{{1, 1}: text("")}},
		{name: "a locked column", at: cell{0, 1}, v: text("x"), locked: []bool{false, true}, wantCells: map[cell]driver.Value{}},
		{name: "a deleted row", at: cell{0, 1}, v: text("x"), deleted: map[int]bool{0: true}, wantCells: map[cell]driver.Value{}},
		{name: "past the rows", at: cell{9, 1}, v: text("x"), wantCells: map[cell]driver.Value{}},
		{name: "past the columns", at: cell{0, 9}, v: text("x"), wantCells: map[cell]driver.Value{}},
		{name: "a new row", at: cell{0, 1}, v: text("Di"), inserted: [][]*driver.Value{{nil, nil}}, wantCells: map[cell]driver.Value{}, wantNew: []*driver.Value{nil, set(text("Di"))}},
		{name: "a row read, below a new row", at: cell{1, 1}, v: text("Anna"), inserted: [][]*driver.Value{{nil, nil}}, wantCells: map[cell]driver.Value{{0, 1}: text("Anna")}, wantNew: []*driver.Value{nil, nil}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			locked := tt.locked
			if locked == nil {
				locked = []bool{false, false}
			}
			deleted := tt.deleted
			if deleted == nil {
				deleted = map[int]bool{}
			}
			r := &result{
				rows:  [][]driver.Value{{text("1"), text("Ann")}, {text("2"), null}},
				edits: &edits{columns: []string{"id", "name"}, key: []int{0}, locked: locked, cells: map[cell]driver.Value{}, deleted: deleted, inserted: tt.inserted},
			}
			r.setCell(tt.at, tt.v)
			if len(r.edits.cells) != len(tt.wantCells) {
				t.Errorf("cells = %v, want %v", r.edits.cells, tt.wantCells)
			}
			for at, want := range tt.wantCells {
				if got, ok := r.edits.cells[at]; !ok || got != want {
					t.Errorf("cell %v = %v (set: %v), want %v", at, got, ok, want)
				}
			}
			if tt.wantNew != nil {
				for col, want := range tt.wantNew {
					got := r.edits.inserted[0][col]
					if (got == nil) != (want == nil) || got != nil && *got != *want {
						t.Errorf("new row, column %d = %v, want %v", col, got, want)
					}
				}
			}
		})
	}
}
