package app

import (
	"slices"
	"testing"

	"github.com/v420v/pixelrow/internal/driver"
)

func TestEditing(t *testing.T) {
	t.Run("of the rows a query reads", func(t *testing.T) {
		ref := &tableRef{schema: "public", table: "users", sql: `SELECT * FROM "public"."users"`, drv: testDriver{}}
		tests := []struct {
			name string
			sql  string
			// want is set where the rows of the query are rows of the table, and of nothing else.
			want bool
		}{
			{name: "allows the query of the table itself", sql: `SELECT * FROM "public"."users"`, want: true},
			{name: "allows a query that ends in a semicolon", sql: `SELECT * FROM "public"."users";`, want: true},
			{name: "allows a query with space around it", sql: "  SELECT * FROM \"public\".\"users\"  \n", want: true},
			{name: "allows a query with a condition", sql: `SELECT * FROM "public"."users" WHERE id = 1`, want: true},
			{name: "allows a query with an order on the next line", sql: "SELECT * FROM \"public\".\"users\"\nORDER BY id DESC", want: true},
			{name: "allows a query with a limit", sql: `SELECT * FROM "public"."users" LIMIT 10`, want: true},
			{name: "refuses a query of another table", sql: `SELECT * FROM "public"."orders"`},
			{name: "refuses a query of a table whose name starts the same", sql: `SELECT * FROM "public"."users"_old`},
			{name: "refuses a query of chosen columns", sql: `SELECT id FROM "public"."users"`},
			{name: "refuses a join written with a comma", sql: `SELECT * FROM "public"."users", "public"."orders"`},
			{name: "refuses a union", sql: `SELECT * FROM "public"."users" UNION SELECT * FROM "public"."admins"`},
			{name: "refuses an intersect", sql: `SELECT * FROM "public"."users" INTERSECT SELECT * FROM "public"."admins"`},
			{name: "refuses an except", sql: `SELECT * FROM "public"."users" EXCEPT SELECT * FROM "public"."admins"`},
			{name: "refuses a query followed by a second statement", sql: `SELECT * FROM "public"."users"; DELETE FROM "public"."users"`},
			{name: "takes a query with a dollar quoted string in its condition", sql: `SELECT * FROM "public"."users" WHERE name = $$a$$`, want: true},
			{name: "refuses a query with a dollar quoted string left open", sql: `SELECT * FROM "public"."users" WHERE name = $$a`},
			{name: "refuses an empty query"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := ref.selects(tt.sql); got != tt.want {
					t.Errorf("selects(%q) = %v, want %v", tt.sql, got, tt.want)
				}
			})
		}
	})

	t.Run("of a result", func(t *testing.T) {
		ref := &tableRef{schema: "public", table: "users", drv: testDriver{}}
		info := func(cols ...driver.ColumnInfo) *driver.TableInfo { return &driver.TableInfo{Columns: cols} }
		id := driver.ColumnInfo{Name: "id", PrimaryKey: true}
		tests := []struct {
			name string
			info *driver.TableInfo
			cols []driver.Column
			// wantKey is nil for a result that gets no edits.
			wantKey []int
			// wantLocked are the columns that cannot be edited.
			wantLocked []int
		}{
			{
				name:    "finds the rows by the key of the table",
				info:    info(id, driver.ColumnInfo{Name: "name"}),
				cols:    columns("id", "name"),
				wantKey: []int{0},
			},
			{
				name:    "finds the rows by both columns of a key of two",
				info:    info(driver.ColumnInfo{Name: "a", PrimaryKey: true}, driver.ColumnInfo{Name: "b", PrimaryKey: true}, driver.ColumnInfo{Name: "c"}),
				cols:    columns("a", "b", "c"),
				wantKey: []int{0, 1},
			},
			{
				name:    "finds the rows by a key that is not the first column",
				info:    info(driver.ColumnInfo{Name: "name"}, id),
				cols:    columns("name", "id"),
				wantKey: []int{1},
			},
			{
				name:       "locks a binary column",
				info:       info(id, driver.ColumnInfo{Name: "photo"}),
				cols:       []driver.Column{{Name: "id"}, {Name: "photo", Kind: driver.KindBinary}},
				wantKey:    []int{0},
				wantLocked: []int{1},
			},
			{
				name: "refuses a table without a key",
				info: info(driver.ColumnInfo{Name: "a"}, driver.ColumnInfo{Name: "b"}),
				cols: columns("a", "b"),
			},
			{
				name: "refuses a result with fewer columns than the table",
				info: info(id, driver.ColumnInfo{Name: "name"}),
				cols: columns("id"),
			},
			{
				name: "refuses a result with more columns than the table",
				info: info(id),
				cols: columns("id", "extra"),
			},
			{
				name: "refuses a result with columns under other names",
				info: info(id, driver.ColumnInfo{Name: "name"}),
				cols: columns("id", "title"),
			},
			{
				name: "refuses a result with columns in another order",
				info: info(id, driver.ColumnInfo{Name: "name"}),
				cols: columns("name", "id"),
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				e := newEdits(ref, tt.info, tt.cols)
				if (e != nil) != (tt.wantKey != nil) {
					t.Fatalf("newEdits gave edits: %v, want %v", e != nil, tt.wantKey != nil)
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
				wantLocked := make([]bool, len(tt.cols))
				for _, col := range tt.wantLocked {
					wantLocked[col] = true
				}
				if !slices.Equal(e.locked, wantLocked) {
					t.Errorf("locked = %v, want %v", e.locked, wantLocked)
				}
			})
		}
	})

	t.Run("of a cell", func(t *testing.T) {
		set := func(v driver.Value) *driver.Value { return &v }
		tests := []struct {
			name string
			at   cell
			v    driver.Value
			// deleted, locked and inserted are the state before: no row deleted, no column locked and no new row when not set.
			deleted  map[int]bool
			locked   []bool
			inserted [][]*driver.Value
			// wantCells are the edits of the rows read after, and none when not set.
			wantCells map[cell]driver.Value
			// wantNew is what the first new row holds after, and is not checked when not set.
			wantNew []*driver.Value
		}{
			{
				name:      "records a new value",
				at:        cell{0, 1},
				v:         text("Anna"),
				wantCells: map[cell]driver.Value{{0, 1}: text("Anna")},
			},
			{
				name: "records no edit for the value that was read",
				at:   cell{0, 1},
				v:    text("Ann"),
			},
			{
				name:      "records NULL over a value",
				at:        cell{0, 1},
				v:         null,
				wantCells: map[cell]driver.Value{{0, 1}: null},
			},
			{
				name:      "records an empty text over NULL",
				at:        cell{1, 1},
				v:         text(""),
				wantCells: map[cell]driver.Value{{1, 1}: text("")},
			},
			{
				name:   "leaves a locked column as it is",
				at:     cell{0, 1},
				v:      text("x"),
				locked: []bool{false, true},
			},
			{
				name:    "leaves a deleted row as it is",
				at:      cell{0, 1},
				v:       text("x"),
				deleted: map[int]bool{0: true},
			},
			{
				name: "ignores a cell past the rows",
				at:   cell{9, 1},
				v:    text("x"),
			},
			{
				name: "ignores a cell past the columns",
				at:   cell{0, 9},
				v:    text("x"),
			},
			{
				name:     "puts the value of a new row in that row",
				at:       cell{0, 1},
				v:        text("Di"),
				inserted: [][]*driver.Value{{nil, nil}},
				wantNew:  []*driver.Value{nil, set(text("Di"))},
			},
			{
				name:      "records the edit of a row below a new row at the place the row was read",
				at:        cell{1, 1},
				v:         text("Anna"),
				inserted:  [][]*driver.Value{{nil, nil}},
				wantCells: map[cell]driver.Value{{0, 1}: text("Anna")},
				wantNew:   []*driver.Value{nil, nil},
			},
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
	})

	t.Run("when committed", func(t *testing.T) {
		rows := [][]driver.Value{
			{text("1"), text("Ann"), text("ann@example.com")},
			{text("2"), text("Bob"), null},
			{text("3"), text("Cy"), text("cy@example.com")},
		}
		set := func(v driver.Value) *driver.Value { return &v }
		tests := []struct {
			name string
			// key are the columns of the key, and the first alone when not set.
			key []int
			// cells, deleted and inserted are the edits, as the grid records them.
			cells    map[cell]driver.Value
			deleted  map[int]bool
			inserted [][]*driver.Value
			want     []statement
		}{
			{name: "writes nothing when nothing is edited"},
			{
				name:  "updates one cell in the row of its key",
				cells: map[cell]driver.Value{{1, 1}: text("Rob")},
				want: []statement{
					{sql: `UPDATE "public"."users" SET "name" = $1 WHERE "id" = $2`, args: []driver.Value{text("Rob"), text("2")}},
				},
			},
			{
				name:  "updates two cells of a row at once, in the order of the columns",
				cells: map[cell]driver.Value{{0, 2}: text("a@b.c"), {0, 1}: text("Anna")},
				want: []statement{
					{sql: `UPDATE "public"."users" SET "name" = $1, "email" = $2 WHERE "id" = $3`, args: []driver.Value{text("Anna"), text("a@b.c"), text("1")}},
				},
			},
			{
				name:  "updates cells of two rows in the order of the rows",
				cells: map[cell]driver.Value{{2, 1}: text("Cyd"), {0, 1}: text("Anna")},
				want: []statement{
					{sql: `UPDATE "public"."users" SET "name" = $1 WHERE "id" = $2`, args: []driver.Value{text("Anna"), text("1")}},
					{sql: `UPDATE "public"."users" SET "name" = $1 WHERE "id" = $2`, args: []driver.Value{text("Cyd"), text("3")}},
				},
			},
			{
				name:  "updates a cell to NULL",
				cells: map[cell]driver.Value{{0, 2}: null},
				want: []statement{
					{sql: `UPDATE "public"."users" SET "email" = $1 WHERE "id" = $2`, args: []driver.Value{null, text("1")}},
				},
			},
			{
				name:  "updates the key itself in the row found by the value it was read with",
				cells: map[cell]driver.Value{{1, 0}: text("20")},
				want: []statement{
					{sql: `UPDATE "public"."users" SET "id" = $1 WHERE "id" = $2`, args: []driver.Value{text("20"), text("2")}},
				},
			},
			{
				name:  "finds the row by both columns of a key of two",
				key:   []int{0, 1},
				cells: map[cell]driver.Value{{0, 2}: text("a@b.c")},
				want: []statement{
					{sql: `UPDATE "public"."users" SET "email" = $1 WHERE "id" = $2 AND "name" = $3`, args: []driver.Value{text("a@b.c"), text("1"), text("Ann")}},
				},
			},
			{
				name:    "deletes a row by its key",
				deleted: map[int]bool{1: true},
				want: []statement{
					{sql: `DELETE FROM "public"."users" WHERE "id" = $1`, args: []driver.Value{text("2")}},
				},
			},
			{
				name:    "deletes rows in the order of the rows",
				deleted: map[int]bool{2: true, 0: true},
				want: []statement{
					{sql: `DELETE FROM "public"."users" WHERE "id" = $1`, args: []driver.Value{text("1")}},
					{sql: `DELETE FROM "public"."users" WHERE "id" = $1`, args: []driver.Value{text("3")}},
				},
			},
			{
				name:    "does not update a cell of a deleted row",
				cells:   map[cell]driver.Value{{1, 1}: text("Rob")},
				deleted: map[int]bool{1: true},
				want: []statement{
					{sql: `DELETE FROM "public"."users" WHERE "id" = $1`, args: []driver.Value{text("2")}},
				},
			},
			{
				name:     "inserts a new row with the values it was given alone",
				inserted: [][]*driver.Value{{nil, set(text("Di")), set(null)}},
				want: []statement{
					{sql: `INSERT INTO "public"."users" ("name", "email") VALUES ($1, $2)`, args: []driver.Value{text("Di"), null}},
				},
			},
			{
				name:     "inserts a new row of defaults alone",
				inserted: [][]*driver.Value{{nil, nil, nil}},
				want: []statement{
					{sql: `INSERT INTO "public"."users" DEFAULT VALUES`},
				},
			},
			{
				name: "inserts new rows in the order they were added",
				// The newest row is the first of inserted.
				inserted: [][]*driver.Value{{nil, set(text("second")), nil}, {nil, set(text("first")), nil}},
				want: []statement{
					{sql: `INSERT INTO "public"."users" ("name") VALUES ($1)`, args: []driver.Value{text("first")}},
					{sql: `INSERT INTO "public"."users" ("name") VALUES ($1)`, args: []driver.Value{text("second")}},
				},
			},
			{
				name:     "deletes, then updates, then inserts",
				cells:    map[cell]driver.Value{{0, 1}: text("Anna")},
				deleted:  map[int]bool{2: true},
				inserted: [][]*driver.Value{{nil, set(text("Di")), nil}},
				want: []statement{
					{sql: `DELETE FROM "public"."users" WHERE "id" = $1`, args: []driver.Value{text("3")}},
					{sql: `UPDATE "public"."users" SET "name" = $1 WHERE "id" = $2`, args: []driver.Value{text("Anna"), text("1")}},
					{sql: `INSERT INTO "public"."users" ("name") VALUES ($1)`, args: []driver.Value{text("Di")}},
				},
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				key := tt.key
				if key == nil {
					key = []int{0}
				}
				e := &edits{table: `"public"."users"`, columns: []string{"id", "name", "email"}, key: key, cells: tt.cells, deleted: tt.deleted, inserted: tt.inserted}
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

		t.Run("quotes the names of the table and of its columns", func(t *testing.T) {
			e := &edits{table: `"s"."a ""b"""`, columns: []string{`i"d`, "na me"}, key: []int{0}, cells: map[cell]driver.Value{{0, 1}: text("x")}}
			got := e.statements(testDriver{}, [][]driver.Value{{text("1"), text("y")}})
			want := `UPDATE "s"."a ""b""" SET "na me" = $1 WHERE "i""d" = $2`
			if len(got) != 1 || got[0].sql != want {
				t.Errorf("got %v, want %s", got, want)
			}
		})
	})
}
