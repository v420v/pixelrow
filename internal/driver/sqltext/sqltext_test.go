package sqltext

import (
	"slices"
	"testing"

	"github.com/v420v/pixelrow/internal/driver"
)

func TestStatements(t *testing.T) {
	t.Run("of a query", func(t *testing.T) {
		tests := []struct {
			name string
			// dialect is that of the database the query is for, and the SQL the databases share when not set.
			dialect Dialect
			sql     string
			want    []string
		}{
			{
				name: "are none in an empty query",
			},
			{
				name: "are none in a query of only space",
				sql:  " \n ",
			},
			{
				name: "are none in a query of only semicolons",
				sql:  ";;",
			},
			{
				name: "are none in a query of only a comment",
				sql:  "-- nothing",
			},
			{
				name: "are one for a query without a semicolon",
				sql:  "SELECT 1",
				want: []string{"SELECT 1"},
			},
			{
				name: "leave out the semicolon that ends one",
				sql:  "SELECT 1;",
				want: []string{"SELECT 1"},
			},
			{
				name: "are split at a semicolon",
				sql:  "SELECT 1; SELECT 2",
				want: []string{"SELECT 1", "SELECT 2"},
			},
			{
				name: "leave out the space around them",
				sql:  "  SELECT 1  ;\n\n  SELECT 2  ;  ",
				want: []string{"SELECT 1", "SELECT 2"},
			},
			{
				name: "keep the lines of one of several lines",
				sql:  "SELECT 1\nFROM t;\nSELECT 2",
				want: []string{"SELECT 1\nFROM t", "SELECT 2"},
			},
			{
				name: "are not split at a semicolon in a string",
				sql:  "SELECT ';'; SELECT 2",
				want: []string{"SELECT ';'", "SELECT 2"},
			},
			{
				name: "are not split at a semicolon in a quoted name",
				sql:  `SELECT ";"; SELECT 2`,
				want: []string{`SELECT ";"`, "SELECT 2"},
			},
			{
				name: "are not split at a semicolon in a backquoted name",
				sql:  "SELECT `;`; SELECT 2",
				want: []string{"SELECT `;`", "SELECT 2"},
			},
			{
				name: "are not split at a semicolon in a line comment",
				sql:  "SELECT 1 -- a; b\n; SELECT 2",
				want: []string{"SELECT 1 -- a; b", "SELECT 2"},
			},
			{
				name: "are not split at a semicolon in a block comment",
				sql:  "SELECT /* a; b */ 1; SELECT 2",
				want: []string{"SELECT /* a; b */ 1", "SELECT 2"},
			},
			{
				name: "keep the comment before them",
				sql:  "-- first\nSELECT 1",
				want: []string{"-- first\nSELECT 1"},
			},
			{
				name: "leave out a comment that stands alone between two",
				sql:  "SELECT 1;\n-- next\n;SELECT 2",
				want: []string{"SELECT 1", "SELECT 2"},
			},
			{
				name:    "are not split inside a dollar quoted body of PostgreSQL",
				dialect: PostgreSQL,
				sql:     "DO $$ BEGIN a; b; END $$; SELECT 2",
				want:    []string{"DO $$ BEGIN a; b; END $$", "SELECT 2"},
			},
			{
				name:    "are not split inside a tagged dollar quoted body of PostgreSQL",
				dialect: PostgreSQL,
				sql:     "DO $f$ a; $$ b; $f$; SELECT 2",
				want:    []string{"DO $f$ a; $$ b; $f$", "SELECT 2"},
			},
			{
				name:    "are not split inside a body whose tag has an underscore",
				dialect: PostgreSQL,
				sql:     "SELECT $a_b$x;y$a_b$; SELECT 2",
				want:    []string{"SELECT $a_b$x;y$a_b$", "SELECT 2"},
			},
			{
				name:    "are split after a numbered parameter of PostgreSQL",
				dialect: PostgreSQL,
				sql:     "SELECT $1; SELECT $2",
				want:    []string{"SELECT $1", "SELECT $2"},
			},
			{
				name:    "are split after a dollar in a string of PostgreSQL",
				dialect: PostgreSQL,
				sql:     "SELECT '$'; SELECT 2",
				want:    []string{"SELECT '$'", "SELECT 2"},
			},
			{
				name:    "are split after a dollar that opens nothing",
				dialect: PostgreSQL,
				sql:     "SELECT $; SELECT 2",
				want:    []string{"SELECT $", "SELECT 2"},
			},
			{
				name:    "are split after a dollar in a name",
				dialect: PostgreSQL,
				sql:     "SELECT a$$; SELECT b$$",
				want:    []string{"SELECT a$$", "SELECT b$$"},
			},
			{
				name: "are split at a semicolon between dollars where the database has no dollar quotes",
				sql:  "SELECT $$ a; b $$",
				want: []string{"SELECT $$ a", "b $$"},
			},
			{
				name: "are split after a numbered parameter",
				sql:  "SELECT $1; SELECT $2",
				want: []string{"SELECT $1", "SELECT $2"},
			},
			{
				name: "are not split after a string left open",
				sql:  "SELECT 'a; SELECT 2",
				want: []string{"SELECT 'a; SELECT 2"},
			},
			{
				name: "are not split after a block comment left open",
				sql:  "SELECT 1 /* a; SELECT 2",
				want: []string{"SELECT 1 /* a; SELECT 2"},
			},
			{
				name:    "are not split at a semicolon after a quote that a backslash of MySQL escapes",
				dialect: MySQL,
				sql:     `SELECT 'it\'s; x'; SELECT 2`,
				want:    []string{`SELECT 'it\'s; x'`, "SELECT 2"},
			},
			{
				name:    "are not split at a semicolon after a double quote that a backslash of MySQL escapes",
				dialect: MySQL,
				sql:     `SELECT "a\"; x"; SELECT 2`,
				want:    []string{`SELECT "a\"; x"`, "SELECT 2"},
			},
			{
				name:    "are not split at a semicolon in a dash comment of MySQL that a control character opens",
				dialect: MySQL,
				sql:     "SELECT 1 --\v ; a\n; SELECT 2",
				want:    []string{"SELECT 1 --\v ; a", "SELECT 2"},
			},
			{
				name:    "are split after a string of MySQL that ends in an escaped backslash",
				dialect: MySQL,
				sql:     `SELECT 'a\\'; SELECT 2`,
				want:    []string{`SELECT 'a\\'`, "SELECT 2"},
			},
			{
				name:    "are split after a backslash in a backquoted name of MySQL",
				dialect: MySQL,
				sql:     "SELECT `a\\`; SELECT 2",
				want:    []string{"SELECT `a\\`", "SELECT 2"},
			},
			{
				name: "are split at the quote a backslash comes before where it escapes nothing",
				sql:  `SELECT 'a\'; SELECT 2`,
				want: []string{`SELECT 'a\'`, "SELECT 2"},
			},
			{
				name:    "are not split at a semicolon in a hash comment of MySQL",
				dialect: MySQL,
				sql:     "SELECT 1 # a; b\n; SELECT 2",
				want:    []string{"SELECT 1 # a; b", "SELECT 2"},
			},
			{
				name:    "are not split at a semicolon in a name of SQLite in brackets",
				dialect: SQLite,
				sql:     "SELECT 1 AS [a;b]; SELECT 2",
				want:    []string{"SELECT 1 AS [a;b]", "SELECT 2"},
			},
			{
				name:    "are split after a name of SQLite in brackets that holds a quote",
				dialect: SQLite,
				sql:     "SELECT 1 AS [a'b]; SELECT '2'",
				want:    []string{"SELECT 1 AS [a'b]", "SELECT '2'"},
			},
			{
				name:    "are not split at a semicolon in the parentheses of a parameter of SQLite",
				dialect: SQLite,
				sql:     "SELECT $a(;); SELECT 2",
				want:    []string{"SELECT $a(;)", "SELECT 2"},
			},
			{
				name: "are split at a semicolon in brackets where they quote no name",
				sql:  "SELECT [a;b]",
				want: []string{"SELECT [a", "b]"},
			},
			{
				name: "are split at a semicolon after a hash where it starts no comment",
				sql:  "SELECT 1 # a; b",
				want: []string{"SELECT 1 # a", "b"},
			},
			{
				name:    "are split at a semicolon after two dashes that MySQL reads as minus signs",
				dialect: MySQL,
				sql:     "SELECT 1 --x; SELECT 2",
				want:    []string{"SELECT 1 --x", "SELECT 2"},
			},
			{
				name:    "are not split after a dollar quoted body left open",
				dialect: PostgreSQL,
				sql:     "DO $$ a; b",
				want:    []string{"DO $$ a; b"},
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				var got []string
				for _, s := range tt.dialect.Statements(tt.sql) {
					got = append(got, tt.sql[s.Start:s.End])
				}
				if !slices.Equal(got, tt.want) {
					t.Errorf("Statements(%q) = %q, want %q", tt.sql, got, tt.want)
				}
			})
		}
	})

}

func TestWords(t *testing.T) {
	tests := []struct {
		name    string
		dialect Dialect
		sql     string
		want    []string
	}{
		{
			name: "gives the words of a statement in upper case",
			sql:  "select id from Trips",
			want: []string{"SELECT", "ID", "FROM", "TRIPS"},
		},
		{
			name: "gives each parenthesis as a word of its own",
			sql:  "WITH a AS (SELECT 1) SELECT * FROM a",
			want: []string{"WITH", "A", "AS", "(", "SELECT", "1", ")", "SELECT", "FROM", "A"},
		},
		{
			name: "leaves out what a string holds",
			sql:  "SELECT 'DELETE (x', \"UPDATE\"",
			want: []string{"SELECT"},
		},
		{
			name: "leaves out a quoted name",
			sql:  "SELECT `delete` FROM t",
			want: []string{"SELECT", "FROM", "T"},
		},
		{
			name: "leaves out a comment to the end of the line",
			sql:  "SELECT 1 -- DELETE\nFROM t",
			want: []string{"SELECT", "1", "FROM", "T"},
		},
		{
			name: "leaves out a comment between its marks",
			sql:  "SELECT /* DELETE */ 1",
			want: []string{"SELECT", "1"},
		},
		{
			name:    "leaves out a comment that starts with a hash where the dialect has them",
			dialect: MySQL,
			sql:     "# DELETE\nSELECT 1",
			want:    []string{"SELECT", "1"},
		},
		{
			name:    "follows a backslash in a string where the dialect has them",
			dialect: MySQL,
			sql:     `SELECT 'it\'s DELETE' FROM t`,
			want:    []string{"SELECT", "FROM", "T"},
		},
		{
			name:    "leaves out what a dollar-quoted string holds",
			dialect: PostgreSQL,
			sql:     "SELECT $$ DELETE $$ FROM t",
			want:    []string{"SELECT", "FROM", "T"},
		},
		{
			name: "splits the name of a variable at its dots and signs",
			sql:  "SET @@global.sql_mode = ''",
			want: []string{"SET", "GLOBAL", "SQL_MODE"},
		},
		{
			name: "gives no word of a text without one",
			sql:  " ; -- nothing",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.dialect.Words(tt.sql); !slices.Equal(got, tt.want) {
				t.Errorf("Words(%q) = %q, want %q", tt.sql, got, tt.want)
			}
		})
	}
}

func TestQueryOfATable(t *testing.T) {
	quote := func(name string) string { return `"` + name + `"` }
	term := func(o driver.Order) string {
		if o.Descending {
			return quote(o.Column) + " DESC"
		}
		return quote(o.Column)
	}
	tests := []struct {
		name string
		q    driver.Query
		want string
	}{
		{
			name: "reads every row when nothing more is asked",
			want: "SELECT * FROM t",
		},
		{
			name: "reads the rows a condition holds for, kept apart in parentheses",
			q:    driver.Query{Where: "id > 1 OR name = 'a'"},
			want: "SELECT * FROM t WHERE (id > 1 OR name = 'a'\n)",
		},
		{
			name: "ends a comment at the end of a condition before its parenthesis",
			q:    driver.Query{Where: "id > 1 -- old"},
			want: "SELECT * FROM t WHERE (id > 1 -- old\n)",
		},
		{
			name: "reads every row under a condition of only space",
			q:    driver.Query{Where: "  "},
			want: "SELECT * FROM t",
		},
		{
			name: "sorts by the keys of the table, so that pages follow one another",
			q:    driver.Query{Keys: []string{"a", "b"}},
			want: `SELECT * FROM t ORDER BY "a", "b"`,
		},
		{
			name: "sorts by the column asked for first, and by the keys where it is equal",
			q:    driver.Query{Order: []driver.Order{{Column: "name", Descending: true}}, Keys: []string{"id"}},
			want: `SELECT * FROM t ORDER BY "name" DESC, "id"`,
		},
		{
			name: "sorts by a key once when it is the column asked for",
			q:    driver.Query{Order: []driver.Order{{Column: "id"}}, Keys: []string{"id"}},
			want: `SELECT * FROM t ORDER BY "id"`,
		},
		{
			name: "sorts by the columns asked for in their order, then by the keys",
			q:    driver.Query{Order: []driver.Order{{Column: "country"}, {Column: "name", Descending: true}}, Keys: []string{"id"}},
			want: `SELECT * FROM t ORDER BY "country", "name" DESC, "id"`,
		},
		{
			name: "sorts by a key once when it is the second column asked for",
			q:    driver.Query{Order: []driver.Order{{Column: "name"}, {Column: "b"}}, Keys: []string{"a", "b"}},
			want: `SELECT * FROM t ORDER BY "name", "b", "a"`,
		},
		{
			name: "reads a page of rows after those passed over",
			q:    driver.Query{Limit: 100, Offset: 200},
			want: "SELECT * FROM t LIMIT 100 OFFSET 200",
		},
		{
			name: "puts the condition, the order and the page in the order SQL takes them",
			q:    driver.Query{Where: "id > 1", Order: []driver.Order{{Column: "name"}}, Keys: []string{"id"}, Limit: 100},
			want: "SELECT * FROM t WHERE (id > 1\n) ORDER BY \"name\", \"id\" LIMIT 100 OFFSET 0",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Select("t", tt.q, term, quote); got != tt.want {
				t.Errorf("got %q want %q", got, tt.want)
			}
		})
	}
}
