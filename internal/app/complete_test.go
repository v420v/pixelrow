package app

import (
	"slices"
	"strings"
	"testing"
)

func TestCompletion(t *testing.T) {
	t.Run("reading the text of a query", func(t *testing.T) {
		tests := []struct {
			name string
			sql  string
			// want writes each token as its text, in quotes when it was quoted.
			want []string
		}{
			{
				name: "takes words and punctuation as tokens",
				sql:  "SELECT a, b FROM t;",
				want: []string{"SELECT", "a", ",", "b", "FROM", "t", ";"},
			},
			{
				name: "takes a dotted name as its parts and the dot",
				sql:  "s.t",
				want: []string{"s", ".", "t"},
			},
			{
				name: "takes a quoted name as one name",
				sql:  `SELECT "My Col" FROM t`,
				want: []string{"SELECT", `"My Col"`, "FROM", "t"},
			},
			{
				name: "takes a backquoted name as one name",
				sql:  "SELECT `a b`",
				want: []string{"SELECT", `"a b"`},
			},
			{
				name: "passes over a string",
				sql:  "SELECT 'a, b' FROM t",
				want: []string{"SELECT", "FROM", "t"},
			},
			{
				name: "passes over a line comment",
				sql:  "SELECT a -- b, c\nFROM t",
				want: []string{"SELECT", "a", "FROM", "t"},
			},
			{
				name: "passes over a block comment",
				sql:  "SELECT /* a, b */ c",
				want: []string{"SELECT", "c"},
			},
			{
				name: "takes a name of another script as a name",
				sql:  "SELECT 名前 FROM t",
				want: []string{"SELECT", "名前", "FROM", "t"},
			},
			{
				name: "stops at a string left open",
				sql:  "SELECT a FROM 'open",
				want: []string{"SELECT", "a", "FROM"},
			},
			{
				name: "stops at a comment left open",
				sql:  "SELECT a /* open",
				want: []string{"SELECT", "a"},
			},
			{
				name: "finds no token in an empty query",
			},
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
	})

	t.Run("at the caret", func(t *testing.T) {
		tests := []struct {
			name string
			// sql holds a | where the caret is.
			sql string
			// wantPrefix is what is typed of the name at the caret, and "" when nothing is.
			wantPrefix string
			// wantQualifier is the names before the dots that lead to the caret.
			wantQualifier []string
			// wantTables is set where tables are offered, not columns.
			wantTables bool
			// wantRefs is the tables the statement of the caret names.
			wantRefs []sqlRef
		}{
			{
				name:       "offers tables after FROM",
				sql:        "SELECT * FROM |",
				wantTables: true,
			},
			{
				name:       "does not count a table being typed among those of the statement",
				sql:        "SELECT * FROM us|",
				wantPrefix: "us",
				wantTables: true,
			},
			{
				name:       "offers tables after JOIN",
				sql:        "SELECT * FROM users u JOIN |",
				wantTables: true,
				wantRefs:   []sqlRef{{table: "users", alias: "u"}},
			},
			{
				name:       "offers tables after INTO",
				sql:        "INSERT INTO |",
				wantTables: true,
			},
			{
				name:       "offers tables after UPDATE",
				sql:        "UPDATE |",
				wantTables: true,
			},
			{
				name:       "offers tables after a comma of FROM",
				sql:        "SELECT * FROM a, |",
				wantTables: true,
				wantRefs:   []sqlRef{{table: "a"}},
			},
			{
				name:     "offers columns after a comma of SELECT",
				sql:      "SELECT a, | FROM t",
				wantRefs: []sqlRef{{table: "t"}},
			},
			{
				name:     "offers the columns of the tables that follow the caret",
				sql:      "SELECT | FROM users u",
				wantRefs: []sqlRef{{table: "users", alias: "u"}},
			},
			{
				name:       "completes a column being typed",
				sql:        "SELECT na| FROM users",
				wantPrefix: "na",
				wantRefs:   []sqlRef{{table: "users"}},
			},
			{
				name:          "offers the columns of an alias after its dot",
				sql:           "SELECT u.| FROM users u",
				wantQualifier: []string{"u"},
				wantRefs:      []sqlRef{{table: "users", alias: "u"}},
			},
			{
				name:          "completes a column of an alias being typed",
				sql:           "SELECT u.na| FROM users AS u",
				wantPrefix:    "na",
				wantQualifier: []string{"u"},
				wantRefs:      []sqlRef{{table: "users", alias: "u"}},
			},
			{
				name:          "takes a schema before the dot as what the name is in",
				sql:           "SELECT * FROM public.|",
				wantQualifier: []string{"public"},
			},
			{
				name:          "takes a schema and a table before the dot as what the name is in",
				sql:           "SELECT s.t.| FROM s.t",
				wantQualifier: []string{"s", "t"},
				wantRefs:      []sqlRef{{schema: "s", table: "t"}},
			},
			{
				name:     "knows a table by its schema and its alias",
				sql:      "SELECT * FROM s.t x WHERE |",
				wantRefs: []sqlRef{{schema: "s", table: "t", alias: "x"}},
			},
			{
				name:     "takes no keyword for an alias",
				sql:      "SELECT * FROM users WHERE |",
				wantRefs: []sqlRef{{table: "users"}},
			},
			{
				name:     "knows a quoted table by the name in the quotes",
				sql:      `SELECT * FROM "My Table" t WHERE |`,
				wantRefs: []sqlRef{{table: "My Table", alias: "t"}},
			},
			{
				name:     "knows every table of FROM and of a JOIN",
				sql:      "SELECT | FROM a x, b JOIN c ON true",
				wantRefs: []sqlRef{{table: "a", alias: "x"}, {table: "b"}, {table: "c"}},
			},
			{
				name:     "knows only the tables of the second statement when the caret is in it",
				sql:      "SELECT * FROM users; SELECT | FROM orders",
				wantRefs: []sqlRef{{table: "orders"}},
			},
			{
				name:     "knows only the tables of the first statement when the caret is in it",
				sql:      "SELECT | FROM users; SELECT * FROM orders",
				wantRefs: []sqlRef{{table: "users"}},
			},
			{
				name: "knows no table in an empty query",
				sql:  "|",
			},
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
	})

	t.Run("writing the name it puts in the query", func(t *testing.T) {
		cat := &catalog{drv: testDriver{}}
		tests := []struct {
			name string
			in   string
			want string
		}{
			{name: "writes a plain name bare", in: "users", want: "users"},
			{name: "writes a name with a digit and an underscore bare", in: "order_items2", want: "order_items2"},
			{name: "quotes a name with upper case", in: "Users", want: `"Users"`},
			{name: "quotes a keyword", in: "select", want: `"select"`},
			{name: "quotes a name that starts with a digit", in: "2fa", want: `"2fa"`},
			{name: "quotes a name with a space", in: "my table", want: `"my table"`},
			{name: "doubles a quote inside a name", in: `a"b`, want: `"a""b"`},
			{name: "quotes a name of another script", in: "名前", want: `"名前"`},
			{name: "quotes an empty name", want: `""`},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := cat.ident(tt.in); got != tt.want {
					t.Errorf("ident(%q) = %s, want %s", tt.in, got, tt.want)
				}
			})
		}
	})
}
