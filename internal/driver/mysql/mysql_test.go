package mysql

import (
	"context"
	"errors"
	"testing"

	"github.com/go-sql-driver/mysql"

	"github.com/v420v/pixelrow/internal/driver"
)

func TestQuoteIdent(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"plain", "users", "`users`"},
		{"upper case and a space", "Order Items", "`Order Items`"},
		{"a keyword", "select", "`select`"},
		{"a backquote", "a`b", "`a``b`"},
		{"what would end the name and go on", "x`; DROP TABLE t; --", "`x``; DROP TABLE t; --`"},
		{"quotes of the other kinds are as they are", `o'k "x"`, "`o'k \"x\"`"},
		{"of another script", "名前", "`名前`"},
		{"empty", "", "``"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := (Driver{}).QuoteIdent(tt.in); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestQuoteString(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"plain", "JP", "'JP'"},
		{"a quote", "O'Brien", "'O''Brien'"},
		{"what would end the string and go on", "x' OR '1'='1", "'x'' OR ''1''=''1'"},
		{"a backslash, which starts an escape", `a\b`, `'a\\b'`},
		{"a backslash before a quote, which would keep the string open", `a\'; DROP TABLE t; --`, `'a\\''; DROP TABLE t; --'`},
		{"a backslash at the end, which would take the closing quote", `a\`, `'a\\'`},
		{"a double quote is as it is", `a"b`, `'a"b'`},
		{"empty", "", "''"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := (Driver{}).QuoteString(tt.in); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestSelectAll(t *testing.T) {
	tests := []struct {
		name          string
		schema, table string
		want          string
	}{
		{"plain", "blog", "posts", "SELECT * FROM `blog`.`posts`"},
		{"names that need quotes", "my db", "a`b", "SELECT * FROM `my db`.`a``b`"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := (Driver{}).SelectAll(tt.schema, tt.table); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestStatementParts(t *testing.T) {
	d := Driver{}
	tests := []struct {
		name string
		got  any
		want any
	}{
		{"the first parameter", d.Placeholder(1), "?"},
		{"a later parameter", d.Placeholder(7), "?"},
		{"a row of defaults", d.InsertDefaults("`blog`.`posts`"), "INSERT INTO `blog`.`posts` () VALUES ()"},
		{"the schema of a table named without one is the database", d.DefaultSchema("blog"), "blog"},
		{"no database, no schema", d.DefaultSchema(""), ""},
		{"the port", d.DefaultPort(), 3306},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Errorf("got %v, want %v", tt.got, tt.want)
			}
		})
	}
}

func TestKindOf(t *testing.T) {
	tests := []struct {
		name string
		want driver.ColumnKind
	}{
		{"INT", driver.KindNumber},
		{"TINYINT", driver.KindNumber},
		{"BIGINT", driver.KindNumber},
		{"UNSIGNED BIGINT", driver.KindNumber},
		{"UNSIGNED INT", driver.KindNumber},
		{"DECIMAL", driver.KindNumber},
		{"FLOAT", driver.KindNumber},
		{"DOUBLE", driver.KindNumber},
		{"YEAR", driver.KindNumber},
		{"DATE", driver.KindTime},
		{"DATETIME", driver.KindTime},
		{"TIMESTAMP", driver.KindTime},
		{"TIME", driver.KindTime},
		{"BLOB", driver.KindBinary},
		{"LONGBLOB", driver.KindBinary},
		{"BINARY", driver.KindBinary},
		{"VARBINARY", driver.KindBinary},
		{"BIT", driver.KindBinary},
		{"GEOMETRY", driver.KindBinary},
		{"JSON", driver.KindJSON},
		{"VARCHAR", driver.KindText},
		{"CHAR", driver.KindText},
		{"TEXT", driver.KindText},
		{"ENUM", driver.KindText},
		{"SET", driver.KindText},
		{"", driver.KindText},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := kindOf(tt.name); got != tt.want {
				t.Errorf("got %d, want %d", got, tt.want)
			}
		})
	}
}

func TestWrapErr(t *testing.T) {
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	plain := errors.New("connection reset")
	server := &mysql.MySQLError{Number: 1146, Message: "Table 'blog.x' doesn't exist"}
	tests := []struct {
		name string
		ctx  context.Context
		err  error
		// want is checked by what the caller can tell of the error.
		want func(err error) bool
	}{
		{"no error", context.Background(), nil, func(err error) bool { return err == nil }},
		{"an error of the connection is as it is", context.Background(), plain, func(err error) bool { return err == plain }},
		{"an error of the server keeps its number and what it says", context.Background(), server, func(err error) bool {
			de, ok := errors.AsType[*driver.Error](err)
			return ok && *de == driver.Error{Code: "1146", Message: "Table 'blog.x' doesn't exist"}
		}},
		{"an error after a cancel is the cancel", canceled, plain, func(err error) bool { return errors.Is(err, context.Canceled) }},
		{"an error of the server after a cancel is the cancel", canceled, server, func(err error) bool { return errors.Is(err, context.Canceled) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := wrapErr(tt.ctx, tt.err); !tt.want(got) {
				t.Errorf("got %#v", got)
			}
		})
	}
}
