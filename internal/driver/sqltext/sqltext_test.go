package sqltext

import (
	"slices"
	"testing"

	"github.com/v420v/pixelrow/internal/driver"
)

func TestReadingAPageAtATime(t *testing.T) {
	tests := []struct {
		name string
		// dialect is that of the database the query is for, and the SQL the databases share when not set.
		dialect Dialect
		sql     string
		// want is set for a query whose rows are read a page at a time, and not for one that is refused.
		want bool
	}{
		{name: "takes a SELECT", sql: "SELECT 1", want: true},
		{name: "takes a statement in lower case that ends in a semicolon", sql: "select 1;", want: true},
		{name: "takes a statement with space around it", sql: " \n SELECT 1 ; \n", want: true},
		{name: "takes a TABLE statement", sql: "TABLE customers", want: true},
		{name: "takes a VALUES statement", sql: "VALUES (1), (2)", want: true},
		{name: "takes a SHOW command", sql: "SHOW KEYS user:*", want: true},
		{name: "takes a WITH that only reads", sql: "WITH x AS (SELECT 1) SELECT * FROM x", want: true},
		{name: "refuses a WITH that deletes", sql: "WITH d AS (DELETE FROM t RETURNING *) SELECT * FROM d"},
		{name: "refuses a WITH that inserts", sql: "WITH i AS (INSERT INTO t VALUES (1) RETURNING *) SELECT * FROM i"},
		{name: "refuses a WITH that updates", sql: "with u as (update t set a = 1 returning *) select * from u"},
		{name: "refuses a WITH that merges", sql: "WITH m AS (MERGE INTO t USING s ON true WHEN MATCHED THEN DO NOTHING) SELECT 1"},
		{name: "takes a WITH whose name only starts as a writing word", sql: "WITH updates AS (SELECT 1) SELECT * FROM updates", want: true},
		{name: "takes a WITH that has a writing word in a string", sql: "WITH x AS (SELECT 'delete') SELECT * FROM x", want: true},
		{name: "refuses an INSERT", sql: "INSERT INTO t VALUES (1)"},
		{name: "refuses an UPDATE", sql: "UPDATE t SET a = 1"},
		{name: "refuses a DELETE", sql: "DELETE FROM t"},
		{name: "refuses an EXPLAIN", sql: "EXPLAIN SELECT 1"},
		{name: "refuses two statements", sql: "SELECT 1; SELECT 2"},
		{name: "refuses a write after a read", sql: "SELECT 1; DELETE FROM t"},
		{name: "takes a statement with a semicolon in a string", sql: "SELECT 'a;b'", want: true},
		{name: "takes a statement with a semicolon in a quoted name", sql: `SELECT "a;b" FROM t`, want: true},
		{name: "takes a statement with a semicolon in a backquoted name", sql: "SELECT `a;b` FROM t", want: true},
		{name: "refuses a string after the end of the statement", sql: "SELECT 1; 'x'"},
		{name: "takes a statement with a line comment before it", sql: "-- first\nSELECT 1", want: true},
		{name: "takes a statement with a line comment after its end", sql: "SELECT 1; -- done", want: true},
		{name: "takes a statement whose line comment hides another", sql: "SELECT 1 -- ; DELETE FROM t", want: true},
		{name: "takes a statement with a block comment before it", sql: "/* note */ SELECT 1", want: true},
		{name: "takes a statement whose block comment hides another", sql: "SELECT 1 /* ; DELETE FROM t */", want: true},
		{name: "refuses a block comment left open", sql: "SELECT 1 /* open"},
		{name: "refuses a comment that MySQL runs", dialect: MySQL, sql: "/*! INSERT INTO t VALUES (1) */ SELECT 1"},
		{name: "refuses a hint that MySQL reads", dialect: MySQL, sql: "/*+ MAX_EXECUTION_TIME(1) */ SELECT 1"},
		{name: "refuses a comment that MariaDB runs", dialect: MySQL, sql: "SELECT 1 /*M!; DELETE FROM t */"},
		{name: "refuses a comment that an older MySQL does not run, which may hide a quote", dialect: MySQL, sql: "SELECT 1 /*!99999 ' */; DELETE FROM t -- '"},
		{name: "refuses a statement after a hint of MySQL that holds a quote", dialect: MySQL, sql: "SELECT 1 /*+ ' */; DELETE FROM t -- '"},
		{name: "takes a hint as the comment it is where the database runs none", sql: "/*+ SeqScan(t) */ SELECT 1", want: true},
		{name: "refuses a statement after a comment with a quote where the database runs none", sql: "SELECT 1 /*+ ' */; DELETE FROM t -- '"},
		{name: "refuses a string left open", sql: "SELECT 'open"},
		{name: "takes a dollar quoted string of PostgreSQL", dialect: PostgreSQL, sql: "SELECT $$a$$", want: true},
		{name: "takes a tagged dollar quoted string of PostgreSQL", dialect: PostgreSQL, sql: "SELECT $body$a$body$", want: true},
		{name: "takes a semicolon in a dollar quoted string of PostgreSQL", dialect: PostgreSQL, sql: "SELECT $$a;b$$", want: true},
		{name: "takes a writing word in a dollar quoted string of PostgreSQL", dialect: PostgreSQL, sql: "WITH x AS (SELECT $$delete$$) SELECT * FROM x", want: true},
		{name: "refuses a dollar quoted string left open", dialect: PostgreSQL, sql: "SELECT $$a"},
		{name: "refuses a statement after a dollar quoted string", dialect: PostgreSQL, sql: "SELECT $$a$$; DELETE FROM t"},
		{name: "refuses a dollar quoted string after the end of the statement", dialect: PostgreSQL, sql: "SELECT 1; $$a$$"},
		{name: "refuses a block of code in a dollar quoted body", dialect: PostgreSQL, sql: "DO $$ BEGIN DELETE FROM t; END $$"},
		{name: "refuses what a tag that starts with a digit seems to quote", dialect: PostgreSQL, sql: "SELECT $1$; DELETE FROM t; SELECT $1$"},
		{name: "takes a numbered parameter of PostgreSQL", dialect: PostgreSQL, sql: "SELECT $1", want: true},
		{name: "refuses a statement after a name that ends in dollars", dialect: PostgreSQL, sql: "SELECT a$$; DELETE FROM t; SELECT b$$"},
		{name: "refuses a comment in a comment of PostgreSQL, which may hide where it ends", dialect: PostgreSQL, sql: "SELECT 1 /* /* */ $$ */ ; DELETE FROM t --$$"},
		{name: "refuses a comment in a comment of PostgreSQL before a string", dialect: PostgreSQL, sql: "SELECT 1 /* /* */ ' */ ; DELETE FROM t --'"},
		{name: "takes a comment in a comment where the first end is the end", sql: "SELECT 1 /* /* */", want: true},
		{name: "refuses a backslash in a string of PostgreSQL written with E, which may escape its quote", dialect: PostgreSQL, sql: `SELECT E'\'' ; DELETE FROM t --'`},
		{name: "refuses a backslash in such a string before a dollar quoted string", dialect: PostgreSQL, sql: `SELECT E'\'$$' ; DELETE FROM t --$$`},
		{name: "takes a backslash in a plain string of PostgreSQL", dialect: PostgreSQL, sql: `SELECT * FROM t WHERE name ~ '\d+'`, want: true},
		{name: "takes a string of PostgreSQL written with E that has no backslash", dialect: PostgreSQL, sql: "SELECT E'a'", want: true},
		{name: "takes a backslash in a string after a name that ends in e", dialect: PostgreSQL, sql: `SELECT name'\d'`, want: true},
		{name: "takes two dollars as code where the database has no dollar quotes", sql: "SELECT $$a$$", want: true},
		{name: "refuses a statement after a name of SQLite in brackets that holds a quote", dialect: SQLite, sql: "SELECT 1 AS [a'b]; DELETE FROM t; --'"},
		{name: "takes a name of SQLite in brackets that holds a semicolon", dialect: SQLite, sql: "SELECT 1 AS [a;b]", want: true},
		{name: "refuses a name of SQLite in brackets left open", dialect: SQLite, sql: "SELECT 1 AS [a"},
		{name: "takes a quote in brackets as a quote where they quote no name", dialect: PostgreSQL, sql: "SELECT a[']; DELETE FROM t; --']", want: true},
		{name: "takes a name of SQLite in brackets that is a word that writes", dialect: SQLite, sql: "WITH [delete] AS (SELECT 1) SELECT * FROM [delete]", want: true},
		{name: "refuses a parameter of SQLite with parentheses, which may hold a bracket", dialect: SQLite, sql: "SELECT $a([); DELETE FROM t; --]"},
		{name: "refuses a parameter of SQLite with parentheses, which may hold a quote", dialect: SQLite, sql: "SELECT @a('); DELETE FROM t; --')"},
		{name: "takes a parameter of SQLite with no parentheses", dialect: SQLite, sql: "SELECT * FROM t WHERE id = :id", want: true},
		{name: "takes a call of a function of SQLite whose name holds a dollar", dialect: SQLite, sql: "SELECT a$b('x')", want: true},
		{name: "refuses a WITH query that replaces rows", sql: "WITH x AS (SELECT 2) REPLACE INTO t SELECT * FROM x"},
		{name: "takes a WITH query that calls the function replace", sql: "WITH x AS (SELECT 'a') SELECT replace(a, 'a', 'b') FROM x", want: true},
		{name: "refuses a backslash in a string of MySQL, which may escape its quote", dialect: MySQL, sql: `SELECT '\'' ; DELETE FROM t -- '`},
		{name: "refuses a backslash in a double quoted string of MySQL", dialect: MySQL, sql: `SELECT "\"" ; DELETE FROM t -- "`},
		{name: "refuses a backslash in a string of MySQL that escapes nothing", dialect: MySQL, sql: `SELECT * FROM t WHERE name LIKE '50\%'`},
		{name: "takes a backslash in a backquoted name of MySQL", dialect: MySQL, sql: "SELECT `a\\b` FROM t", want: true},
		{name: "takes a string of MySQL with no backslash", dialect: MySQL, sql: "SELECT 'it''s'", want: true},
		{name: "takes a backslash in a string where it escapes nothing", sql: `SELECT * FROM t WHERE name LIKE '50\%'`, want: true},
		{name: "refuses a statement that a hash comment of MySQL does not hide", dialect: MySQL, sql: "SELECT 1 #'\n; DELETE FROM t #'"},
		{name: "takes a statement whose hash comment of MySQL hides another", dialect: MySQL, sql: "SELECT 1 # ; DELETE FROM t", want: true},
		{name: "takes a statement with a hash comment of MySQL before it", dialect: MySQL, sql: "# first\nSELECT 1", want: true},
		{name: "refuses a statement after a hash where it starts no comment", sql: "SELECT 1 # ; DELETE FROM t"},
		{name: "refuses a statement after two dashes that MySQL reads as minus signs", dialect: MySQL, sql: "SELECT 1 --x; DELETE FROM t"},
		{name: "takes a string after two dashes that MySQL reads as minus signs", dialect: MySQL, sql: "SELECT 1 --'\n; DELETE FROM t --'", want: true},
		{name: "takes a statement whose dash comment of MySQL hides another", dialect: MySQL, sql: "SELECT 1 -- ; DELETE FROM t", want: true},
		{name: "takes a statement that ends in two dashes of MySQL", dialect: MySQL, sql: "SELECT 1 --", want: true},
		{name: "refuses a statement after a dash comment of MySQL that a control character opens", dialect: MySQL, sql: "SELECT 1 --\v'\n; DELETE FROM t --\v'"},
		{name: "refuses a statement after a dash comment of MySQL that a tab opens", dialect: MySQL, sql: "SELECT 1 --\t'\n; DELETE FROM t --\t'"},
		{name: "takes a statement whose dash comment has no space where none is needed", sql: "SELECT 1 --x; DELETE FROM t", want: true},
		{name: "takes a statement with a numbered parameter", sql: "SELECT $1", want: true},
		{name: "takes dollars in a string where the database has no dollar quotes", sql: "SELECT '$a$'", want: true},
		{name: "refuses a statement after two dollars where the database has no dollar quotes", sql: "SELECT $$; DELETE FROM t; SELECT $$"},
		{name: "refuses an empty query"},
		{name: "refuses a query of only space", sql: " \n\t"},
		{name: "refuses a query of only a comment", sql: "-- nothing"},
		{name: "refuses a query of only a semicolon", sql: ";"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.dialect.Reads(tt.sql); got != tt.want {
				t.Errorf("Reads(%q) = %v, want %v", tt.sql, got, tt.want)
			}
		})
	}
}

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

func TestQueryOfATable(t *testing.T) {
	quote := func(name string) string { return `"` + name + `"` }
	tests := []struct {
		name string
		q    driver.Query
		// order is what sorts by the column of q, as the database writes it.
		order string
		want  string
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
			name:  "sorts by the column asked for first, and by the keys where it is equal",
			q:     driver.Query{Order: "name", Keys: []string{"id"}},
			order: `"name" DESC`,
			want:  `SELECT * FROM t ORDER BY "name" DESC, "id"`,
		},
		{
			name:  "sorts by a key once when it is the column asked for",
			q:     driver.Query{Order: "id", Keys: []string{"id"}},
			order: `"id"`,
			want:  `SELECT * FROM t ORDER BY "id"`,
		},
		{
			name: "reads a page of rows after those passed over",
			q:    driver.Query{Limit: 100, Offset: 200},
			want: "SELECT * FROM t LIMIT 100 OFFSET 200",
		},
		{
			name:  "puts the condition, the order and the page in the order SQL takes them",
			q:     driver.Query{Where: "id > 1", Order: "name", Keys: []string{"id"}, Limit: 100},
			order: `"name"`,
			want:  "SELECT * FROM t WHERE (id > 1\n) ORDER BY \"name\", \"id\" LIMIT 100 OFFSET 0",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Select("t", tt.q, tt.order, quote); got != tt.want {
				t.Errorf("got %q want %q", got, tt.want)
			}
		})
	}
}
