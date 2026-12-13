package app

import (
	"context"
	"strconv"
	"strings"

	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/internal/driver/sqltext"
)

// testDriver writes SQL as PostgreSQL does, and opens nothing.
type testDriver struct {
	// opened, if not nil, is set to the config of each Open.
	opened *driver.Config
}

func (d testDriver) Open(_ context.Context, conf driver.Config) (driver.Conn, error) {
	if d.opened != nil {
		*d.opened = conf
	}
	return nil, nil
}
func (testDriver) QuoteIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}
func (testDriver) QuoteString(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
func (testDriver) Placeholder(n int) string    { return "$" + strconv.Itoa(n) }
func (d testDriver) Select(q driver.Query) (string, bool) {
	term := func(o driver.Order) string {
		if o.Descending {
			return d.QuoteIdent(o.Column) + " DESC"
		}
		return d.QuoteIdent(o.Column)
	}
	return sqltext.Select(d.QuoteIdent(q.Schema)+"."+d.QuoteIdent(q.Table), q, term, d.QuoteIdent), true
}
func (testDriver) InsertDefaults(table string) string {
	return "INSERT INTO " + table + " DEFAULT VALUES"
}
func (testDriver) DefaultPort() int            { return 0 }
func (testDriver) DefaultSchema(string) string { return "public" }

func (testDriver) Statements(text string) []driver.Span {
	return sqltext.PostgreSQL.Statements(text)
}

// keysDriver is the driver of a database that is not one of SQL, which takes no condition, order or page.
type keysDriver struct{ testDriver }

func (keysDriver) Select(q driver.Query) (string, bool) { return "SHOW KEYS " + q.Table, false }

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
