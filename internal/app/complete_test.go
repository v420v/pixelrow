package app

import (
	"slices"
	"strings"
	"testing"
)

func TestTokenize(t *testing.T) {
	tests := []struct {
		name string
		sql  string
		// want writes each token as its text, in quotes when it was quoted.
		want []string
	}{
		{"words and punctuation", "SELECT a, b FROM t;", []string{"SELECT", "a", ",", "b", "FROM", "t", ";"}},
		{"a dotted name", "s.t", []string{"s", ".", "t"}},
		{"a quoted name", `SELECT "My Col" FROM t`, []string{"SELECT", `"My Col"`, "FROM", "t"}},
		{"a backquoted name", "SELECT `a b`", []string{"SELECT", `"a b"`}},
		{"a string is passed over", "SELECT 'a, b' FROM t", []string{"SELECT", "FROM", "t"}},
		{"a line comment is passed over", "SELECT a -- b, c\nFROM t", []string{"SELECT", "a", "FROM", "t"}},
		{"a block comment is passed over", "SELECT /* a, b */ c", []string{"SELECT", "c"}},
		{"a name of another script", "SELECT 名前 FROM t", []string{"SELECT", "名前", "FROM", "t"}},
		{"a string left open ends the tokens", "SELECT a FROM 'open", []string{"SELECT", "a", "FROM"}},
		{"a comment left open ends the tokens", "SELECT a /* open", []string{"SELECT", "a"}},
		{"empty", "", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for _, tok := range tokenize(tt.sql) {
				text := tok.text
				if tok.quoted {
					text = `"` + text + `"`
				}
				if tt.sql[tok.start:tok.end] == "" {
					t.Errorf("token %q is nowhere in the text", tok.text)
				}
				got = append(got, text)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("tokenize(%q) = %q, want %q", tt.sql, got, tt.want)
			}
		})
	}
}

func TestAnalyze(t *testing.T) {
	tests := []struct {
		name string
		// sql holds a | where the caret is.
		sql           string
		wantPrefix    string
		wantQualifier []string
		wantTables    bool
		wantRefs      []sqlRef
	}{
		{name: "after FROM", sql: "SELECT * FROM |", wantTables: true},
		{name: "a table being typed is not yet one of the statement", sql: "SELECT * FROM us|", wantPrefix: "us", wantTables: true},
		{name: "after JOIN", sql: "SELECT * FROM users u JOIN |", wantTables: true, wantRefs: []sqlRef{{table: "users", alias: "u"}}},
		{name: "after INTO", sql: "INSERT INTO |", wantTables: true},
		{name: "after UPDATE", sql: "UPDATE |", wantTables: true},
		{name: "after a comma of FROM", sql: "SELECT * FROM a, |", wantTables: true, wantRefs: []sqlRef{{table: "a"}}},
		{name: "after a comma of SELECT", sql: "SELECT a, | FROM t", wantRefs: []sqlRef{{table: "t"}}},
		{name: "a column, with the tables that follow", sql: "SELECT | FROM users u", wantRefs: []sqlRef{{table: "users", alias: "u"}}},
		{name: "a column being typed", sql: "SELECT na| FROM users", wantPrefix: "na", wantRefs: []sqlRef{{table: "users"}}},
		{name: "after an alias and a dot", sql: "SELECT u.| FROM users u", wantQualifier: []string{"u"}, wantRefs: []sqlRef{{table: "users", alias: "u"}}},
		{name: "a column of an alias being typed", sql: "SELECT u.na| FROM users AS u", wantPrefix: "na", wantQualifier: []string{"u"}, wantRefs: []sqlRef{{table: "users", alias: "u"}}},
		{name: "after a schema and a dot", sql: "SELECT * FROM public.|", wantQualifier: []string{"public"}},
		{name: "after a schema, a table and a dot", sql: "SELECT s.t.| FROM s.t", wantQualifier: []string{"s", "t"}, wantRefs: []sqlRef{{schema: "s", table: "t"}}},
		{name: "a table with its schema and an alias", sql: "SELECT * FROM s.t x WHERE |", wantRefs: []sqlRef{{schema: "s", table: "t", alias: "x"}}},
		{name: "a keyword is no alias", sql: "SELECT * FROM users WHERE |", wantRefs: []sqlRef{{table: "users"}}},
		{name: "a quoted table", sql: `SELECT * FROM "My Table" t WHERE |`, wantRefs: []sqlRef{{table: "My Table", alias: "t"}}},
		{name: "several tables of FROM and a JOIN", sql: "SELECT | FROM a x, b JOIN c ON true", wantRefs: []sqlRef{{table: "a", alias: "x"}, {table: "b"}, {table: "c"}}},
		{name: "only the statement of the caret, the second", sql: "SELECT * FROM users; SELECT | FROM orders", wantRefs: []sqlRef{{table: "orders"}}},
		{name: "only the statement of the caret, the first", sql: "SELECT | FROM users; SELECT * FROM orders", wantRefs: []sqlRef{{table: "users"}}},
		{name: "empty", sql: "|"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			offset := strings.IndexByte(tt.sql, '|')
			sql := tt.sql[:offset] + tt.sql[offset+1:]
			got := analyze(sql, offset)
			if got.prefix != tt.wantPrefix || got.start != offset-len(tt.wantPrefix) {
				t.Errorf("prefix = %q from %d, want %q from %d", got.prefix, got.start, tt.wantPrefix, offset-len(tt.wantPrefix))
			}
			if !slices.Equal(got.qualifier, tt.wantQualifier) {
				t.Errorf("qualifier = %q, want %q", got.qualifier, tt.wantQualifier)
			}
			if got.tables != tt.wantTables {
				t.Errorf("tables = %v, want %v", got.tables, tt.wantTables)
			}
			if !slices.Equal(got.refs, tt.wantRefs) {
				t.Errorf("refs = %+v, want %+v", got.refs, tt.wantRefs)
			}
		})
	}
}

func TestCatalogIdent(t *testing.T) {
	cat := &catalog{drv: testDriver{}}
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"a plain name", "users", "users"},
		{"with a digit and an underscore", "order_items2", "order_items2"},
		{"upper case", "Users", `"Users"`},
		{"a keyword", "select", `"select"`},
		{"starting with a digit", "2fa", `"2fa"`},
		{"with a space", "my table", `"my table"`},
		{"with a quote", `a"b`, `"a""b"`},
		{"of another script", "名前", `"名前"`},
		{"empty", "", `""`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := cat.ident(tt.in); got != tt.want {
				t.Errorf("ident(%q) = %s, want %s", tt.in, got, tt.want)
			}
		})
	}
}
