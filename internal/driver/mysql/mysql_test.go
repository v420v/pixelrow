package mysql

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/go-sql-driver/mysql"

	"github.com/v420v/pixelrow/internal/driver"
)

// selectOf returns the query d reads the rows q asks for with.
func selectOf(d Driver, q driver.Query) string {
	sql, _ := d.Select(q)
	return sql
}

func TestQuoting(t *testing.T) {
	t.Run("of a name", func(t *testing.T) {
		tests := []struct {
			name string
			in   string
			want string
		}{
			{name: "wraps a plain name in backquotes", in: "users", want: "`users`"},
			{name: "keeps upper case and a space", in: "Order Items", want: "`Order Items`"},
			{name: "makes a keyword a name", in: "select", want: "`select`"},
			{name: "doubles a backquote", in: "a`b", want: "`a``b`"},
			{name: "keeps what would end the name and go on inside the name", in: "x`; DROP TABLE t; --", want: "`x``; DROP TABLE t; --`"},
			{name: "leaves quotes of the other kinds as they are", in: `o'k "x"`, want: "`o'k \"x\"`"},
			{name: "keeps a name of another script", in: "名前", want: "`名前`"},
			{name: "writes an empty name as two backquotes", in: "", want: "``"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := (Driver{}).QuoteIdent(tt.in); got != tt.want {
					t.Errorf("got %s, want %s", got, tt.want)
				}
			})
		}
	})

	t.Run("of a string", func(t *testing.T) {
		tests := []struct {
			name string
			in   string
			want string
		}{
			{name: "wraps a plain string in single quotes", in: "JP", want: "'JP'"},
			{name: "doubles a quote", in: "O'Brien", want: "'O''Brien'"},
			{name: "keeps what would end the string and go on inside the string", in: "x' OR '1'='1", want: "'x'' OR ''1''=''1'"},
			{name: "doubles a backslash, which starts an escape", in: `a\b`, want: `'a\\b'`},
			{name: "doubles a backslash before a quote, which would keep the string open", in: `a\'; DROP TABLE t; --`, want: `'a\\''; DROP TABLE t; --'`},
			{name: "doubles a backslash at the end, which would take the closing quote", in: `a\`, want: `'a\\'`},
			{name: "leaves a double quote as it is", in: `a"b`, want: `'a"b'`},
			{name: "writes an empty string as two quotes", in: "", want: "''"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := (Driver{}).QuoteString(tt.in); got != tt.want {
					t.Errorf("got %s, want %s", got, tt.want)
				}
			})
		}
	})
}

func TestStatements(t *testing.T) {
	d := Driver{}
	tests := []struct {
		name string
		got  any
		want any
	}{
		{
			name: "the query of a table reads every row of it",
			got:  selectOf(d, driver.Query{Schema: "blog", Table: "posts"}),
			want: "SELECT * FROM `blog`.`posts`",
		},
		{
			name: "the query of a table quotes the names that need it",
			got:  selectOf(d, driver.Query{Schema: "my db", Table: "a`b"}),
			want: "SELECT * FROM `my db`.`a``b`",
		},
		{
			name: "the first parameter is a question mark",
			got:  d.Placeholder(1),
			want: "?",
		},
		{
			name: "a later parameter is a question mark too",
			got:  d.Placeholder(7),
			want: "?",
		},
		{
			name: "a row of defaults is inserted with no columns and no values",
			got:  d.InsertDefaults("`blog`.`posts`"),
			want: "INSERT INTO `blog`.`posts` () VALUES ()",
		},
		{
			name: "the schema of a table named without one is the database",
			got:  d.DefaultSchema("blog"),
			want: "blog",
		},
		{
			name: "a table named without a schema has none when the connection has no database",
			got:  d.DefaultSchema(""),
			want: "",
		},
		{
			name: "the port is 3306 when the connection sets none",
			got:  d.DefaultPort(),
			want: 3306,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Errorf("got %v, want %v", tt.got, tt.want)
			}
		})
	}
}

func TestDollars(t *testing.T) {
	t.Run("quote nothing, so a semicolon between two of them ends a statement", func(t *testing.T) {
		const sql = "SELECT $$ a; b $$"
		var got []string
		for _, s := range (Driver{}).Statements(sql) {
			got = append(got, sql[s.Start:s.End])
		}
		if want := []string{"SELECT $$ a", "b $$"}; !slices.Equal(got, want) {
			t.Errorf("got %q want %q", got, want)
		}
	})
}

func TestReadingAQuery(t *testing.T) {
	d := Driver{}
	t.Run("in statements", func(t *testing.T) {
		tests := []struct {
			name string
			sql  string
			want []string
		}{
			{
				name: "keeps a quote that a backslash escapes in its string",
				sql:  `SELECT 'it\'s; x'; SELECT 2`,
				want: []string{`SELECT 'it\'s; x'`, "SELECT 2"},
			},
			{
				name: "passes over a comment that starts with a hash",
				sql:  "SELECT 1 # a; b\n; SELECT 2",
				want: []string{"SELECT 1 # a; b", "SELECT 2"},
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				var got []string
				for _, s := range d.Statements(tt.sql) {
					got = append(got, tt.sql[s.Start:s.End])
				}
				if !slices.Equal(got, tt.want) {
					t.Errorf("got %q want %q", got, tt.want)
				}
			})
		}
	})
	t.Run("a page at a time", func(t *testing.T) {
		tests := []struct {
			name string
			sql  string
			// want is set for a query whose rows are read a page at a time.
			want bool
		}{
			{name: "takes a SELECT", sql: "SELECT 1", want: true},
			{name: "refuses a backslash in a string, which may escape its quote", sql: `SELECT '\'' ; DELETE FROM t -- '`},
			{name: "refuses a statement that a hash comment does not hide", sql: "SELECT 1 #'\n; DELETE FROM t #'"},
			{name: "refuses a statement after two dashes with no space, which are minus signs", sql: "SELECT 1 --x; DELETE FROM t"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := d.Reads(tt.sql); got != tt.want {
					t.Errorf("got %v want %v", got, tt.want)
				}
			})
		}
	})
}

func TestColumnKinds(t *testing.T) {
	tests := []struct {
		name string
		// typ is the name the server gives the type of the column.
		typ string
		// want is text when not set.
		want driver.ColumnKind
	}{
		{name: "INT is a number", typ: "INT", want: driver.KindNumber},
		{name: "TINYINT is a number", typ: "TINYINT", want: driver.KindNumber},
		{name: "BIGINT is a number", typ: "BIGINT", want: driver.KindNumber},
		{name: "UNSIGNED BIGINT is a number", typ: "UNSIGNED BIGINT", want: driver.KindNumber},
		{name: "UNSIGNED INT is a number", typ: "UNSIGNED INT", want: driver.KindNumber},
		{name: "DECIMAL is a number", typ: "DECIMAL", want: driver.KindNumber},
		{name: "FLOAT is a number", typ: "FLOAT", want: driver.KindNumber},
		{name: "DOUBLE is a number", typ: "DOUBLE", want: driver.KindNumber},
		{name: "YEAR is a number", typ: "YEAR", want: driver.KindNumber},
		{name: "DATE is a time", typ: "DATE", want: driver.KindTime},
		{name: "DATETIME is a time", typ: "DATETIME", want: driver.KindTime},
		{name: "TIMESTAMP is a time", typ: "TIMESTAMP", want: driver.KindTime},
		{name: "TIME is a time", typ: "TIME", want: driver.KindTime},
		{name: "BLOB is binary", typ: "BLOB", want: driver.KindBinary},
		{name: "LONGBLOB is binary", typ: "LONGBLOB", want: driver.KindBinary},
		{name: "BINARY is binary", typ: "BINARY", want: driver.KindBinary},
		{name: "VARBINARY is binary", typ: "VARBINARY", want: driver.KindBinary},
		{name: "BIT is binary", typ: "BIT", want: driver.KindBinary},
		{name: "GEOMETRY is binary", typ: "GEOMETRY", want: driver.KindBinary},
		{name: "JSON is a document", typ: "JSON", want: driver.KindJSON},
		{name: "VARCHAR is text", typ: "VARCHAR"},
		{name: "CHAR is text", typ: "CHAR"},
		{name: "TEXT is text", typ: "TEXT"},
		{name: "ENUM is text", typ: "ENUM"},
		{name: "SET is text", typ: "SET"},
		{name: "a type with no name is text", typ: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := kindOf(tt.typ); got != tt.want {
				t.Errorf("got %d, want %d", got, tt.want)
			}
		})
	}
}

func TestErrors(t *testing.T) {
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	plain := errors.New("connection reset")
	server := &mysql.MySQLError{Number: 1146, Message: "Table 'blog.x' doesn't exist"}
	isCancel := func(err error) bool { return errors.Is(err, context.Canceled) }
	tests := []struct {
		name string
		// canceled is set when the query was canceled before the error came.
		canceled bool
		err      error
		// want is checked by what the caller can tell of the error.
		want func(err error) bool
	}{
		{
			name: "reports no error where there is none",
			want: func(err error) bool { return err == nil },
		},
		{
			name: "passes on an error of the connection as it is",
			err:  plain,
			want: func(err error) bool { return err == plain },
		},
		{
			name: "keeps the number of an error of the server and what it says",
			err:  server,
			want: func(err error) bool {
				de, ok := errors.AsType[*driver.Error](err)
				return ok && *de == driver.Error{Code: "1146", Message: "Table 'blog.x' doesn't exist"}
			},
		},
		{
			name:     "reports an error after a cancel as the cancel",
			canceled: true,
			err:      plain,
			want:     isCancel,
		},
		{
			name:     "reports an error of the server after a cancel as the cancel",
			canceled: true,
			err:      server,
			want:     isCancel,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			if tt.canceled {
				ctx = canceled
			}
			if got := wrapErr(ctx, tt.err); !tt.want(got) {
				t.Errorf("got %#v", got)
			}
		})
	}
}

func TestOrdering(t *testing.T) {
	tests := []struct {
		name       string
		descending bool
		want       string
	}{
		{
			name: "puts NULL after every value, which MySQL sorts before them",
			want: " ORDER BY `na``me` IS NULL, `na``me`",
		},
		{
			name:       "puts NULL before every value when descending",
			descending: true,
			want:       " ORDER BY `na``me` IS NOT NULL, `na``me` DESC",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := selectOf(Driver{}, driver.Query{Schema: "s", Table: "t", Order: "na`me", Descending: tt.descending})
			if want := "SELECT * FROM `s`.`t`" + tt.want; got != want {
				t.Errorf("got %q want %q", got, want)
			}
		})
	}
}
