package app

import (
	"slices"
	"testing"
)

func TestReadingAPageAtATime(t *testing.T) {
	tests := []struct {
		name string
		sql  string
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
		{name: "refuses a comment that MySQL runs", sql: "/*! INSERT INTO t VALUES (1) */ SELECT 1"},
		{name: "refuses a hint that MySQL reads", sql: "/*+ MAX_EXECUTION_TIME(1) */ SELECT 1"},
		{name: "refuses a string left open", sql: "SELECT 'open"},
		{name: "refuses a dollar quoted string", sql: "SELECT $$a$$"},
		{name: "refuses a tagged dollar quoted string", sql: "SELECT $body$a$body$"},
		{name: "takes a statement with a numbered parameter", sql: "SELECT $1", want: true},
		{name: "refuses an empty query"},
		{name: "refuses a query of only space", sql: " \n\t"},
		{name: "refuses a query of only a comment", sql: "-- nothing"},
		{name: "refuses a query of only a semicolon", sql: ";"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := streamable(tt.sql); got != tt.want {
				t.Errorf("streamable(%q) = %v, want %v", tt.sql, got, tt.want)
			}
		})
	}
}

func TestStatements(t *testing.T) {
	t.Run("of a query", func(t *testing.T) {
		tests := []struct {
			name string
			sql  string
			want []string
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
				name: "are not split inside a dollar quoted body",
				sql:  "DO $$ BEGIN a; b; END $$; SELECT 2",
				want: []string{"DO $$ BEGIN a; b; END $$", "SELECT 2"},
			},
			{
				name: "are not split inside a tagged dollar quoted body",
				sql:  "DO $f$ a; $$ b; $f$; SELECT 2",
				want: []string{"DO $f$ a; $$ b; $f$", "SELECT 2"},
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
				name: "are not split after a dollar quoted body left open",
				sql:  "DO $$ a; b",
				want: []string{"DO $$ a; b"},
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				var got []string
				for _, s := range statements(tt.sql) {
					got = append(got, tt.sql[s.start:s.end])
				}
				if !slices.Equal(got, tt.want) {
					t.Errorf("statements(%q) = %q, want %q", tt.sql, got, tt.want)
				}
			})
		}
	})

	t.Run("the one at the caret", func(t *testing.T) {
		const two = "SELECT 1;\nSELECT 2;"
		const apart = "SELECT 1;\n\n\nSELECT 2"
		const line = "SELECT 1; SELECT 2"
		tests := []struct {
			name string
			sql  string
			// caret is where the caret is in sql, and its start when not set.
			caret int
			want  string
			// none is set where the caret is in no statement.
			none bool
		}{
			{name: "is the first when the caret is at the start", sql: two, want: "SELECT 1"},
			{name: "is the first when the caret is inside it", sql: two, caret: 4, want: "SELECT 1"},
			{name: "is the first when the caret is before its semicolon", sql: two, caret: 8, want: "SELECT 1"},
			{name: "is the first when the caret is after its semicolon on its line", sql: two, caret: 9, want: "SELECT 1"},
			{name: "is the second when the caret is at the start of the next line", sql: two, caret: 10, want: "SELECT 2"},
			{name: "is the second when the caret is inside it", sql: two, caret: 14, want: "SELECT 2"},
			{name: "is the last when the caret is after the last semicolon", sql: two, caret: len(two), want: "SELECT 2"},
			{name: "is the one after when the caret is on an empty line between two", sql: apart, caret: 10, want: "SELECT 2"},
			{name: "is the one before when the caret is between two on one line", sql: line, caret: 9, want: "SELECT 1"},
			{name: "is the second when the caret is at its start on one line", sql: line, caret: 10, want: "SELECT 2"},
			{name: "is the only one when the caret is past it", sql: "SELECT 1  ", caret: 10, want: "SELECT 1"},
			{name: "is none in a query of only space", sql: "  ", caret: 1, none: true},
			{name: "is none in a query of only a comment", sql: "-- nothing", caret: 3, none: true},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				s, ok := statementAt(tt.sql, tt.caret)
				if ok == tt.none {
					t.Fatalf("statementAt(%q, %d) found a statement: %v, want %v", tt.sql, tt.caret, ok, !tt.none)
				}
				if got := tt.sql[s.start:s.end]; got != tt.want {
					t.Errorf("statementAt(%q, %d) = %q, want %q", tt.sql, tt.caret, got, tt.want)
				}
			})
		}
	})

	t.Run("a dollar quoted string", func(t *testing.T) {
		tests := []struct {
			name string
			sql  string
			// want is set where the query may hold a dollar quoted string.
			want bool
		}{
			{name: "is not seen in a plain query", sql: "SELECT 1"},
			{name: "is seen with an empty tag", sql: "SELECT $$a$$", want: true},
			{name: "is seen with a tag", sql: "DO $body$ BEGIN END $body$", want: true},
			{name: "is seen with a tag that has an underscore", sql: "SELECT $a_b$x$a_b$", want: true},
			{name: "is not seen in numbered parameters", sql: "SELECT $1, $2"},
			{name: "is not seen in a dollar alone", sql: "SELECT '$'"},
			{name: "is not seen in a dollar at the end", sql: "SELECT $"},
			{name: "is not seen in an empty query"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := hasDollarQuote(tt.sql); got != tt.want {
					t.Errorf("hasDollarQuote(%q) = %v, want %v", tt.sql, got, tt.want)
				}
			})
		}
	})
}
