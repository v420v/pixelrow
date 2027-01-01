package app

import (
	"reflect"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/locales"
)

func TestDuplicatingRows(t *testing.T) {
	// users builds the rows of a table of an id that is its key, a name, an email and a photo that cannot be edited.
	users := func() *result {
		return &result{
			cols: columns("id", "name", "email", "photo"),
			rows: [][]driver.Value{
				{text("1"), text("Ann"), text("ann@example.com"), text("ffd8")},
				{text("2"), text("Bob"), null, null},
				{text("3"), text(""), text("cy@example.com"), null},
			},
			edits: &edits{
				table:   `"public"."users"`,
				columns: []string{"id", "name", "email", "photo"},
				key:     []int{0},
				locked:  []bool{false, false, false, true},
				cells:   map[cell]driver.Value{},
				deleted: map[int]bool{},
			},
		}
	}
	set := func(v driver.Value) *driver.Value { return &v }
	insert := func(names string, args ...driver.Value) statement {
		return statement{sql: `INSERT INTO "public"."users" (` + names + `) VALUES ($1, $2)`, args: args}
	}

	tests := []struct {
		name string
		// edit changes the rows before they are duplicated.
		edit func(r *result)
		// chosen are the rows chosen, and clicked the row whose menu was opened, both by their place among the rows shown.
		chosen  []int
		clicked int
		// want is what a commit writes for the new rows, and nothing else is to be written.
		want []statement
	}{
		{
			name:    "copies the values of the row, and leaves its key and what cannot be given a value to their defaults",
			clicked: 0,
			want:    []statement{insert(`"name", "email"`, text("Ann"), text("ann@example.com"))},
		},
		{
			name:    "copies NULL as NULL",
			clicked: 1,
			want:    []statement{insert(`"name", "email"`, text("Bob"), null)},
		},
		{
			name:    "copies an empty text as an empty text",
			clicked: 2,
			want:    []statement{insert(`"name", "email"`, text(""), text("cy@example.com"))},
		},
		{
			name:    "copies each of the rows chosen, and writes them in the order of the rows",
			chosen:  []int{2, 0},
			clicked: 2,
			want: []statement{
				insert(`"name", "email"`, text("Ann"), text("ann@example.com")),
				insert(`"name", "email"`, text(""), text("cy@example.com")),
			},
		},
		{
			name:    "copies the row clicked alone when it is not one of those chosen",
			chosen:  []int{0, 2},
			clicked: 1,
			want:    []statement{insert(`"name", "email"`, text("Bob"), null)},
		},
		{
			name:    "copies a value as it was edited, not as it was read",
			edit:    func(r *result) { r.edits.cells[cell{0, 1}] = text("Anna") },
			clicked: 0,
			want: []statement{
				{sql: `UPDATE "public"."users" SET "name" = $1 WHERE "id" = $2`, args: []driver.Value{text("Anna"), text("1")}},
				insert(`"name", "email"`, text("Anna"), text("ann@example.com")),
			},
		},
		{
			name: "leaves a binary value out of the copy where its column takes values, as its text is not its bytes",
			edit: func(r *result) {
				r.rows[0][2] = driver.Value{Text: "0xc0ffee", Binary: true}
			},
			clicked: 0,
			want:    []statement{{sql: `INSERT INTO "public"."users" ("name") VALUES ($1)`, args: []driver.Value{text("Ann")}}},
		},
		{
			name: "copies the other values of a column that holds a binary value in another row",
			edit: func(r *result) {
				r.rows[0][2] = driver.Value{Text: "0xc0ffee", Binary: true}
			},
			clicked: 2,
			want:    []statement{insert(`"name", "email"`, text(""), text("cy@example.com"))},
		},
		{
			name: "copies a new row not yet committed, without the key typed into it",
			edit: func(r *result) {
				r.edits.inserted = [][]*driver.Value{{set(text("9")), set(text("Di")), nil, nil}}
			},
			clicked: 0,
			want: []statement{
				{sql: `INSERT INTO "public"."users" ("id", "name") VALUES ($1, $2)`, args: []driver.Value{text("9"), text("Di")}},
				{sql: `INSERT INTO "public"."users" ("name") VALUES ($1)`, args: []driver.Value{text("Di")}},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := users()
			if tt.edit != nil {
				tt.edit(r)
			}
			for _, row := range tt.chosen {
				r.chosen.Add(row)
			}
			r.duplicateRows(tt.clicked)
			if got := r.edits.statements(testDriver{}, r.rows); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %+v\nwant %+v", got, tt.want)
			}
			if r.chosen.Len() != 0 {
				t.Error("a row is still chosen by the place it had before the new rows")
			}
		})
	}

	t.Run("takes no edit of a binary value, and takes one of the value under it in the same column", func(t *testing.T) {
		r := users()
		r.rows[0][2] = driver.Value{Text: "0xc0ffee", Binary: true}
		if r.editable(cell{0, 2}) {
			t.Error("the binary value can be edited")
		}
		if !r.editable(cell{2, 2}) {
			t.Error("the text under it cannot be edited")
		}
	})

	t.Run("sets a binary value to NULL, which needs none of its bytes", func(t *testing.T) {
		r := users()
		r.rows[0][2] = driver.Value{Text: "0xc0ffee", Binary: true}
		r.setCell(cell{0, 2}, null)
		want := []statement{{sql: `UPDATE "public"."users" SET "email" = $1 WHERE "id" = $2`, args: []driver.Value{null, text("1")}}}
		if got := r.edits.statements(testDriver{}, r.rows); !reflect.DeepEqual(got, want) {
			t.Errorf("got %+v\nwant %+v", got, want)
		}
	})

	t.Run("shows the new rows above the rows read, and drops them when the edits are discarded", func(t *testing.T) {
		r := users()
		r.chosen.Add(0)
		r.chosen.Add(1)
		r.duplicateRows(0)
		if r.shown() != 5 || r.edits.count() != 2 {
			t.Errorf("shows %d rows with %d changes, want 5 and 2", r.shown(), r.edits.count())
		}
		r.edits.reset()
		if r.shown() != 3 || r.edits.count() != 0 {
			t.Errorf("shows %d rows with %d changes after discarding, want 3 and 0", r.shown(), r.edits.count())
		}
	})

	t.Run("is in the menu of a row that can be edited, and not where rows cannot be", func(t *testing.T) {
		offers := func(p *QueryPane) bool {
			t.Helper()
			tester := ui.NewTester(p.View, 600, 400)
			tester.Frame()
			if err := tester.RightClick("alice"); err != nil {
				t.Fatal(err)
			}
			defer tester.CloseMenu()
			return tester.ChooseMenuItem(locales.EditDuplicateRow()) == nil
		}
		if free := usersPane(t, false); !offers(free) {
			t.Error("a row of a connection that is not read-only has no item to duplicate it")
		} else if free.result.edits.count() != 1 {
			t.Errorf("choosing the item left %d changes, want the one new row", free.result.edits.count())
		}
		if offers(usersPane(t, true)) {
			t.Error("a row of a read-only connection can be duplicated")
		}
	})
}
