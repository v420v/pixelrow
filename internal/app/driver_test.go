package app

import (
	"context"
	"strconv"
	"strings"

	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/internal/driver/sqltext"
)

// testDriver writes SQL as PostgreSQL does, and opens nothing.
type testDriver struct{}

func (testDriver) Open(context.Context, driver.Config) (driver.Conn, error) { return nil, nil }
func (testDriver) QuoteIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}
func (testDriver) QuoteString(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
func (testDriver) Placeholder(n int) string    { return "$" + strconv.Itoa(n) }
func (d testDriver) SelectAll(schema, table string) string {
	return "SELECT * FROM " + d.QuoteIdent(schema) + "." + d.QuoteIdent(table)
}
func (testDriver) InsertDefaults(table string) string {
	return "INSERT INTO " + table + " DEFAULT VALUES"
}
func (testDriver) DefaultPort() int            { return 0 }
func (testDriver) DefaultSchema(string) string { return "public" }

func (testDriver) Statements(text string) []driver.Span {
	return sqltext.Dialect{DollarQuotes: true, NestedComments: true, EscapeStrings: true}.Statements(text)
}
func (testDriver) Reads(text string) bool {
	return sqltext.Dialect{DollarQuotes: true, NestedComments: true, EscapeStrings: true}.Reads(text)
}
func (d testDriver) OrderBy(tail, column string, descending bool) (string, bool) {
	key := d.QuoteIdent(column)
	if descending {
		key += " DESC"
	}
	return sqltext.OrderBy(tail, key)
}

// keysDriver is the driver of a database that is not one of SQL, whose rows come in no order that can be asked for.
type keysDriver struct{ testDriver }

func (keysDriver) OrderBy(string, string, bool) (string, bool) { return "", false }

// text and null are the values of the tables of cases.
func text(s string) driver.Value { return driver.Value{Text: s} }

var null = driver.Value{Null: true}

// columns returns columns of text with these names.
func columns(names ...string) []driver.Column {
	cols := make([]driver.Column, len(names))
	for i, name := range names {
		cols[i] = driver.Column{Name: name}
	}
	return cols
}
