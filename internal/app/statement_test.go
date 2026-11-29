package app

import (
	"slices"
	"testing"
)

func TestStreamable(t *testing.T) {
	tests := []struct {
		name string
		sql  string
		want bool
	}{
		{"select", "SELECT 1", true},
		{"lower case with semicolon", "select 1;", true},
		{"space around", " \n SELECT 1 ; \n", true},
		{"table", "TABLE customers", true},
		{"values", "VALUES (1), (2)", true},
		{"show", "SHOW KEYS user:*", true},
		{"with that reads", "WITH x AS (SELECT 1) SELECT * FROM x", true},
		{"with that deletes", "WITH d AS (DELETE FROM t RETURNING *) SELECT * FROM d", false},
		{"with that inserts", "WITH i AS (INSERT INTO t VALUES (1) RETURNING *) SELECT * FROM i", false},
		{"with that updates", "with u as (update t set a = 1 returning *) select * from u", false},
		{"with that merges", "WITH m AS (MERGE INTO t USING s ON true WHEN MATCHED THEN DO NOTHING) SELECT 1", false},
		{"with a name that only starts as a writing word", "WITH updates AS (SELECT 1) SELECT * FROM updates", true},
		{"with a writing word in a string", "WITH x AS (SELECT 'delete') SELECT * FROM x", true},
		{"insert", "INSERT INTO t VALUES (1)", false},
		{"update", "UPDATE t SET a = 1", false},
		{"delete", "DELETE FROM t", false},
		{"explain", "EXPLAIN SELECT 1", false},
		{"two statements", "SELECT 1; SELECT 2", false},
		{"a write after a read", "SELECT 1; DELETE FROM t", false},
		{"semicolon in a string", "SELECT 'a;b'", true},
		{"semicolon in a quoted name", `SELECT "a;b" FROM t`, true},
		{"semicolon in a backquoted name", "SELECT `a;b` FROM t", true},
		{"string after the end", "SELECT 1; 'x'", false},
		{"line comment before", "-- first\nSELECT 1", true},
		{"line comment after the end", "SELECT 1; -- done", true},
		{"line comment hiding a statement", "SELECT 1 -- ; DELETE FROM t", true},
		{"block comment before", "/* note */ SELECT 1", true},
		{"block comment hiding a statement", "SELECT 1 /* ; DELETE FROM t */", true},
		{"block comment left open", "SELECT 1 /* open", false},
		{"comment that MySQL runs", "/*! INSERT INTO t VALUES (1) */ SELECT 1", false},
		{"hint that MySQL reads", "/*+ MAX_EXECUTION_TIME(1) */ SELECT 1", false},
		{"string left open", "SELECT 'open", false},
		{"dollar quoted string", "SELECT $$a$$", false},
		{"tagged dollar quoted string", "SELECT $body$a$body$", false},
		{"numbered parameter", "SELECT $1", true},
		{"empty", "", false},
		{"only space", " \n\t", false},
		{"only a comment", "-- nothing", false},
		{"only a semicolon", ";", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := streamable(tt.sql); got != tt.want {
				t.Errorf("streamable(%q) = %v, want %v", tt.sql, got, tt.want)
			}
		})
	}
}

func TestHasDollarQuote(t *testing.T) {
	tests := []struct {
		name string
		sql  string
		want bool
	}{
		{"none", "SELECT 1", false},
		{"empty tag", "SELECT $$a$$", true},
		{"tag", "DO $body$ BEGIN END $body$", true},
		{"tag with an underscore", "SELECT $a_b$x$a_b$", true},
		{"numbered parameter", "SELECT $1, $2", false},
		{"a dollar alone", "SELECT '$'", false},
		{"a dollar at the end", "SELECT $", false},
		{"empty", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := hasDollarQuote(tt.sql); got != tt.want {
				t.Errorf("hasDollarQuote(%q) = %v, want %v", tt.sql, got, tt.want)
			}
		})
	}
}

func TestStatements(t *testing.T) {
	tests := []struct {
		name string
		sql  string
		want []string
	}{
		{"empty", "", nil},
		{"only space", " \n ", nil},
		{"only semicolons", ";;", nil},
		{"only a comment", "-- nothing", nil},
		{"one", "SELECT 1", []string{"SELECT 1"}},
		{"one with a semicolon", "SELECT 1;", []string{"SELECT 1"}},
		{"two", "SELECT 1; SELECT 2", []string{"SELECT 1", "SELECT 2"}},
		{"space around", "  SELECT 1  ;\n\n  SELECT 2  ;  ", []string{"SELECT 1", "SELECT 2"}},
		{"several lines", "SELECT 1\nFROM t;\nSELECT 2", []string{"SELECT 1\nFROM t", "SELECT 2"}},
		{"semicolon in a string", "SELECT ';'; SELECT 2", []string{"SELECT ';'", "SELECT 2"}},
		{"semicolon in a quoted name", `SELECT ";"; SELECT 2`, []string{`SELECT ";"`, "SELECT 2"}},
		{"semicolon in a backquoted name", "SELECT `;`; SELECT 2", []string{"SELECT `;`", "SELECT 2"}},
		{"semicolon in a line comment", "SELECT 1 -- a; b\n; SELECT 2", []string{"SELECT 1 -- a; b", "SELECT 2"}},
		{"semicolon in a block comment", "SELECT /* a; b */ 1; SELECT 2", []string{"SELECT /* a; b */ 1", "SELECT 2"}},
		{"comment before a statement", "-- first\nSELECT 1", []string{"-- first\nSELECT 1"}},
		{"comment between statements", "SELECT 1;\n-- next\n;SELECT 2", []string{"SELECT 1", "SELECT 2"}},
		{"dollar quoted body", "DO $$ BEGIN a; b; END $$; SELECT 2", []string{"DO $$ BEGIN a; b; END $$", "SELECT 2"}},
		{"tagged dollar quoted body", "DO $f$ a; $$ b; $f$; SELECT 2", []string{"DO $f$ a; $$ b; $f$", "SELECT 2"}},
		{"numbered parameters", "SELECT $1; SELECT $2", []string{"SELECT $1", "SELECT $2"}},
		{"string left open", "SELECT 'a; SELECT 2", []string{"SELECT 'a; SELECT 2"}},
		{"block comment left open", "SELECT 1 /* a; SELECT 2", []string{"SELECT 1 /* a; SELECT 2"}},
		{"dollar quoted body left open", "DO $$ a; b", []string{"DO $$ a; b"}},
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
}

func TestStatementAt(t *testing.T) {
	const two = "SELECT 1;\nSELECT 2;"
	const apart = "SELECT 1;\n\n\nSELECT 2"
	const line = "SELECT 1; SELECT 2"
	tests := []struct {
		name  string
		sql   string
		caret int
		want  string
		none  bool
	}{
		{"at the start", two, 0, "SELECT 1", false},
		{"inside the first", two, 4, "SELECT 1", false},
		{"before its semicolon", two, 8, "SELECT 1", false},
		{"after its semicolon, on its line", two, 9, "SELECT 1", false},
		{"at the start of the next line", two, 10, "SELECT 2", false},
		{"inside the second", two, 14, "SELECT 2", false},
		{"after the last semicolon", two, len(two), "SELECT 2", false},
		{"on an empty line between", apart, 10, "SELECT 2", false},
		{"between two on one line", line, 9, "SELECT 1", false},
		{"at the second on one line", line, 10, "SELECT 2", false},
		{"one statement, caret past it", "SELECT 1  ", 10, "SELECT 1", false},
		{"no statement", "  ", 1, "", true},
		{"only a comment", "-- nothing", 3, "", true},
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
}
