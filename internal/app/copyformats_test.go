package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/locales"
)

func TestCopyingAsMarkdown(t *testing.T) {
	cols := []driver.Column{{Name: "id", Kind: driver.KindNumber}, {Name: "note"}}
	tests := []struct {
		name string
		cols []driver.Column
		rows [][]driver.Value
		want string
	}{
		{
			name: "writes a table under a line of the names of the columns",
			rows: [][]driver.Value{{text("1"), text("first")}, {text("2"), text("second")}},
			want: "| id | note |\n| --- | --- |\n| 1 | first |\n| 2 | second |\n",
		},
		{
			name: "writes NULL as the word, and an empty text as an empty cell",
			rows: [][]driver.Value{{text("1"), null}, {text("2"), text("")}},
			want: "| id | note |\n| --- | --- |\n| 1 | NULL |\n| 2 | |\n",
		},
		{
			name: "escapes a bar, which would end the cell",
			rows: [][]driver.Value{{text("1"), text("a|b")}},
			want: "| id | note |\n| --- | --- |\n| 1 | a\\|b |\n",
		},
		{
			name: "writes a line break as a break of HTML, which keeps the row on its line",
			rows: [][]driver.Value{{text("1"), text("a\nb\r\nc")}},
			want: "| id | note |\n| --- | --- |\n| 1 | a<br>b<br>c |\n",
		},
		{
			name: "escapes a bar in the name of a column",
			cols: []driver.Column{{Name: "a|b"}},
			rows: [][]driver.Value{{text("1")}},
			want: "| a\\|b |\n| --- |\n| 1 |\n",
		},
		{
			name: "writes the names alone for a result without rows",
			want: "| id | note |\n| --- | --- |\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := cols
			if tt.cols != nil {
				c = tt.cols
			}
			if got := written(formatMarkdown, true, c, tt.rows); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCopyingAsInsert(t *testing.T) {
	// users builds the rows of a table of SQL, as the pane reads them.
	users := func() *result {
		return &result{
			cols: []driver.Column{
				{Name: "id", Kind: driver.KindNumber},
				{Name: "name"},
				{Name: "active", Kind: driver.KindBool},
				{Name: "score", Kind: driver.KindNumber},
				{Name: "photo", Kind: driver.KindBinary},
			},
			rows: [][]driver.Value{
				{text("1"), text("Ann"), text("t"), text("-2.5"), text("ffd8")},
				{text("2"), text("O'Neil"), text("false"), text("NaN"), null},
				{text("3"), null, null, null, null},
				{text("4"), text(""), text("1"), text("1e3"), null},
			},
			into: &into{drv: testDriver{}, table: `"public"."users"`},
		}
	}
	const head = `INSERT INTO "public"."users" `

	tests := []struct {
		name string
		rows []int
		cols []int
		want string
	}{
		{
			name: "writes a statement for the row, with a number and a boolean bare and a text in quotes",
			rows: []int{0}, cols: []int{0, 1, 2, 3},
			want: head + `("id", "name", "active", "score") VALUES (1, 'Ann', TRUE, -2.5);`,
		},
		{
			name: "writes a statement for each row, on a line of its own",
			rows: []int{0, 2}, cols: []int{0, 1},
			want: head + `("id", "name") VALUES (1, 'Ann');` + "\n" + head + `("id", "name") VALUES (3, NULL);`,
		},
		{
			name: "escapes a quote in a text as the database does",
			rows: []int{1}, cols: []int{1},
			want: head + `("name") VALUES ('O''Neil');`,
		},
		{
			name: "writes NULL as NULL, whatever the column",
			rows: []int{2}, cols: []int{1, 2, 3},
			want: head + `("name", "active", "score") VALUES (NULL, NULL, NULL);`,
		},
		{
			name: "writes an empty text as an empty text, not as NULL",
			rows: []int{3}, cols: []int{1},
			want: head + `("name") VALUES ('');`,
		},
		{
			name: "writes a number that is not one of SQL in quotes, for the database to read",
			rows: []int{1}, cols: []int{3},
			want: head + `("score") VALUES ('NaN');`,
		},
		{
			name: "writes a number with an exponent bare",
			rows: []int{3}, cols: []int{3},
			want: head + `("score") VALUES (1e3);`,
		},
		{
			name: "writes a boolean the database gave as a word as that word of SQL",
			rows: []int{1}, cols: []int{2},
			want: head + `("active") VALUES (FALSE);`,
		},
		{
			name: "writes a boolean the database gave as a number in quotes, for the database to read",
			rows: []int{3}, cols: []int{2},
			want: head + `("active") VALUES ('1');`,
		},
		{
			name: "names the columns chosen alone, in the order given",
			rows: []int{0}, cols: []int{1, 0},
			want: head + `("name", "id") VALUES ('Ann', 1);`,
		},
		{
			name: "copies nothing of a binary column, whose text no database takes back",
			rows: []int{0}, cols: []int{0, 4},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := users().clip(tt.rows, tt.cols, formatInsert, false); got != tt.want {
				t.Errorf("got  %q\nwant %q", got, tt.want)
			}
		})
	}

	t.Run("copies a value as it was edited and not yet committed", func(t *testing.T) {
		r := users()
		r.edits = &edits{cells: map[cell]driver.Value{{0, 1}: text("Anna")}, deleted: map[int]bool{}}
		if got, want := r.clip([]int{0}, []int{1}, formatInsert, false), head+`("name") VALUES ('Anna');`; got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})

	t.Run("leaves out the columns a new row leaves to the database, as committing the row does", func(t *testing.T) {
		r := users()
		name := text("Di")
		r.edits = &edits{cells: map[cell]driver.Value{}, deleted: map[int]bool{}, inserted: [][]*driver.Value{{nil, &name, nil, nil, nil}}}
		// The new row shows first, and the rows read after it.
		want := head + `("name") VALUES ('Di');` + "\n" + head + `("id", "name", "active") VALUES (1, 'Ann', TRUE);`
		if got := r.clip([]int{0, 1}, []int{0, 1, 2}, formatInsert, false); got != want {
			t.Errorf("got  %q\nwant %q", got, want)
		}
	})
	t.Run("writes the statement of a row of defaults alone when a new row gives none of the columns chosen", func(t *testing.T) {
		r := users()
		name := text("Di")
		r.edits = &edits{cells: map[cell]driver.Value{}, deleted: map[int]bool{}, inserted: [][]*driver.Value{{nil, &name, nil, nil, nil}}}
		want := testDriver{}.InsertDefaults(`"public"."users"`) + ";"
		if got := r.clip([]int{0}, []int{0, 2}, formatInsert, false); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})

	t.Run("is offered for", func(t *testing.T) {
		query := users()
		query.into = nil
		tests := []struct {
			name string
			r    *result
			cols []int
			want bool
		}{
			{name: "the columns of a table of SQL", r: users(), cols: []int{0, 1, 2, 3}, want: true},
			{name: "no block that holds a binary column", r: users(), cols: []int{1, 4}},
			{name: "no result of a query, which names no table to insert into", r: query, cols: []int{0, 1}},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := tt.r.inserts(tt.cols); got != tt.want {
					t.Errorf("got %v, want %v", got, tt.want)
				}
			})
		}
	})

	// chooses reports whether item can be chosen in the menu of the cell that shows alice.
	chooses := func(t *testing.T, p *QueryPane, item string) bool {
		t.Helper()
		tester := ui.NewTester(p.View, 600, 400)
		tester.Frame()
		if err := tester.RightClick("alice"); err != nil {
			t.Fatal(err)
		}
		defer tester.CloseMenu()
		return tester.ChooseMenuItem(item) == nil
	}
	t.Run("is in the menu of a cell of a table, also on a read-only connection, as it writes nothing", func(t *testing.T) {
		for _, readOnly := range []bool{false, true} {
			if !chooses(t, usersPane(t, readOnly), locales.CopyAsInsert()) {
				t.Errorf("read-only %v: the item cannot be chosen", readOnly)
			}
		}
	})
	t.Run("names no table for rows that are no table of SQL, as the keys of Redis are not", func(t *testing.T) {
		p, _, wait := tablePane(t, keysDriver{}, 3)
		p.Reload()
		wait()
		if p.result.into != nil {
			t.Error("the rows name a table to insert into")
		}
	})
	t.Run("offers Markdown beside it", func(t *testing.T) {
		if !chooses(t, usersPane(t, false), locales.CopyAsMarkdown()) {
			t.Error("the item cannot be chosen")
		}
	})
}

func TestExportFormats(t *testing.T) {
	tests := []struct {
		name   string
		format format
		want   string
	}{
		{name: "names a file of tabs .tsv", format: formatTSV, want: "tsv"},
		{name: "names a file of Markdown .md", format: formatMarkdown, want: "md"},
		{name: "names a file of INSERT statements .sql", format: formatInsert, want: "sql"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.format.extension(); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}

	t.Run("writes a file of INSERT statements with a line feed after the last", func(t *testing.T) {
		r := &result{into: &into{drv: testDriver{}, table: `"public"."users"`}}
		var out strings.Builder
		w := r.rowWriter(&out, formatInsert, true)
		w.begin(columns("id"))
		w.row([]driver.Value{text("a")})
		w.row([]driver.Value{text("b")})
		w.end()
		want := `INSERT INTO "public"."users" ("id") VALUES ('a');` + "\n" + `INSERT INTO "public"."users" ("id") VALUES ('b');` + "\n"
		if got := out.String(); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})
}
