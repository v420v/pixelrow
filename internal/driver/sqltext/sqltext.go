// Package sqltext writes and reads the text of a query for the drivers of the databases that speak SQL.
//
// The text of the user is read only to tell its statements apart, so that the one at the caret can be run alone.
// Nothing is decided by what a statement does: reading one wrong moves where it is cut, and never makes the app run it again.
// But for what a Dialect names, one reading for every database. Add a field to Dialect when a statement of one of them is cut in the wrong place.
package sqltext

import (
	"slices"
	"strconv"
	"strings"

	"github.com/v420v/pixelrow/internal/driver"
)

// Dialect is what one database writes that the others do not. Its zero value is the SQL they share.
type Dialect struct {
	// DollarQuotes is set for a database that takes $$…$$ and $tag$…$tag$ as strings, as PostgreSQL does.
	DollarQuotes bool
	// BackslashEscapes is set for a database where a backslash escapes the next character of any string, as in MySQL unless its mode says otherwise.
	BackslashEscapes bool
	// HashComments is set for a database where # starts a comment that runs to the end of the line, as in MySQL.
	HashComments bool
	// SpacedDashComments is set for a database where -- starts a comment only before a space or the end of a line, as in MySQL, and is two minus signs elsewhere.
	SpacedDashComments bool
	// BracketNames is set for a database that takes [name] as a quoted name, as SQLite does.
	BracketNames bool
	// ParenParameters is set for a database whose parameters may end in parentheses that hold anything but a space, as $name(…) does in SQLite.
	ParenParameters bool
}

// PostgreSQL, MySQL and SQLite are the dialects of those databases, and of the ones that write SQL as they do.
var (
	PostgreSQL = Dialect{DollarQuotes: true}
	MySQL      = Dialect{BackslashEscapes: true, HashComments: true, SpacedDashComments: true}
	SQLite     = Dialect{BracketNames: true, ParenParameters: true}
)

// quote returns the character that closes the string or quoted name c opens, and false when c opens none.
func (d Dialect) quote(c byte) (byte, bool) {
	switch {
	case c == '\'' || c == '"' || c == '`':
		return c, true
	case c == '[' && d.BracketNames:
		return ']', true
	}
	return 0, false
}

// lineComment reports whether a comment that runs to the end of the line starts at i.
func (d Dialect) lineComment(sql string, i int) bool {
	if sql[i] == '#' {
		return d.HashComments
	}
	if !strings.HasPrefix(sql[i:], "--") {
		return false
	}
	// MySQL takes any control character for the space, not only those of isSpace.
	return !d.SpacedDashComments || i+2 == len(sql) || sql[i+2] <= ' ' || sql[i+2] == 0x7f
}

// closing returns how far after the quote at i the closer that ends it is, or -1 when it is left open.
// Escapes are followed where the dialect has them for every string, which the quoted names are not.
func (d Dialect) closing(sql string, i int, closer byte) int {
	if !d.BackslashEscapes || sql[i] != '\'' && sql[i] != '"' {
		return strings.IndexByte(sql[i+1:], closer)
	}
	for j := i + 1; j < len(sql); j++ {
		switch sql[j] {
		case '\\':
			j++
		case closer:
			return j - i - 1
		}
	}
	return -1
}

// dollarQuote reports whether a dollar-quoted string opens at the dollar at i, and returns where it ends, just past its closing tag, or -1 when it is left open.
// A tag starts with no digit, which is what tells $tag$ from a parameter such as $1.
func dollarQuote(sql string, i int) (end int, quote bool) {
	j := i + 1
	for j < len(sql) && isNameByte(sql[j]) && sql[j] != '$' {
		j++
	}
	if j >= len(sql) || sql[j] != '$' || j > i+1 && sql[i+1] >= '0' && sql[i+1] <= '9' {
		return 0, false
	}
	tag := sql[i : j+1]
	n := strings.Index(sql[j+1:], tag)
	if n < 0 {
		return -1, true
	}
	return j + 1 + n + len(tag), true
}

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }

// skip returns where what opens at i ends when it is a comment, a string, a quoted name or a parameter with parentheses, and i when it is none of them.
// What is left open runs to the end of sql. code is set for all of them but a comment, which is no part of a statement.
func (d Dialect) skip(sql string, i int) (next int, code bool) {
	c := sql[i]
	closer, quoted := d.quote(c)
	switch {
	case d.lineComment(sql, i):
		n := strings.IndexByte(sql[i:], '\n')
		if n < 0 {
			return len(sql), false
		}
		return i + n, false
	case c == '/' && strings.HasPrefix(sql[i:], "/*"):
		n := strings.Index(sql[i+2:], "*/")
		if n < 0 {
			return len(sql), false
		}
		return i + n + 4, false
	case d.ParenParameters && parenParameter(sql, i) > 0:
		return parenParameter(sql, i), true
	case quoted:
		n := d.closing(sql, i, closer)
		if n < 0 {
			return len(sql), true
		}
		return i + n + 2, true
	case d.DollarQuotes && c == '$' && (i == 0 || !isNameByte(sql[i-1])):
		// $tag$ opens a body that runs to the same tag, semicolons and all.
		next, quote := dollarQuote(sql, i)
		switch {
		case !quote:
			return i, false
		case next < 0:
			return len(sql), true
		}
		return next, true
	}
	return i, false
}

// Statements returns where each statement of sql is, without the semicolon that ends it or the space around it.
//
// A semicolon ends a statement only outside strings, quoted names, comments and the dollar-quoted bodies of a database that has them.
// A backslash escapes a quote only where the dialect says it does for every string.
// The modes of a MySQL server that turn its escapes off are not known here, and under them a statement after such a quote is not told apart.
func (d Dialect) Statements(sql string) []driver.Span {
	var out []driver.Span
	start, code := 0, false
	end := func(at int) {
		// What holds only space or comments is no statement.
		if code {
			out = append(out, trim(sql, driver.Span{Start: start, End: at}))
		}
		start, code = at+1, false
	}
	for i := 0; i < len(sql); {
		if next, skipped := d.skip(sql, i); next > i {
			code = code || skipped
			i = next
			continue
		}
		if sql[i] == ';' {
			end(i)
		} else {
			code = code || !isSpace(sql[i])
		}
		i++
	}
	end(len(sql))
	return out
}

// Words returns the words of sql, in upper case, and its parentheses, in the order they are written.
// What a string, a quoted name or a comment holds is left out, so that each word is one the database reads as a word of the statement.
func (d Dialect) Words(sql string) []string {
	var out []string
	for i := 0; i < len(sql); {
		if next, _ := d.skip(sql, i); next > i {
			i = next
			continue
		}
		switch c := sql[i]; {
		case c == '(' || c == ')':
			out = append(out, string(c))
			i++
		case isNameByte(c):
			j := i
			for j < len(sql) && isNameByte(sql[j]) {
				j++
			}
			out = append(out, strings.ToUpper(sql[i:j]))
			i = j
		default:
			i++
		}
	}
	return out
}

func trim(sql string, s driver.Span) driver.Span {
	for s.Start < s.End && isSpace(sql[s.Start]) {
		s.Start++
	}
	for s.End > s.Start && isSpace(sql[s.End-1]) {
		s.End--
	}
	return s
}

// parenParameter returns where the parameter at i ends when it is one with parentheses, and 0 when it is not.
// The parentheses run to the first ) or space, quotes, brackets and semicolons included.
func parenParameter(sql string, i int) int {
	switch sql[i] {
	case '$':
		// A dollar inside a name starts no parameter.
		if i > 0 && isNameByte(sql[i-1]) {
			return 0
		}
	case '@', ':', '#':
	default:
		return 0
	}
	named := false
	for j := i + 1; j < len(sql); j++ {
		switch {
		case isNameByte(sql[j]):
			named = true
		case sql[j] == ':' && strings.HasPrefix(sql[j:], "::"):
			j++
		case sql[j] == '(' && named:
			for j++; j < len(sql) && sql[j] > ' ' && sql[j] != ')'; j++ {
			}
			if j < len(sql) && sql[j] == ')' {
				j++
			}
			return j
		default:
			return 0
		}
	}
	return 0
}

// isNameByte reports whether c can be part of a name written without quotes. Bytes of other scripts count, as names in them need no quotes.
func isNameByte(c byte) bool {
	return c == '_' || c == '$' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}

// Select writes the query of q over from, the table as the database names it.
// term is how the database writes sorting by one column of q.Order, and quote how it writes a name.
func Select(from string, q driver.Query, term func(driver.Order) string, quote func(string) string) string {
	sql := "SELECT * FROM " + from
	if strings.TrimSpace(q.Where) != "" {
		// The line ends a comment the condition may end in, which would take the parenthesis with it.
		sql += " WHERE (" + q.Where + "\n)"
	}
	var keys []string
	for _, o := range q.Order {
		keys = append(keys, term(o))
	}
	for _, key := range q.Keys {
		if !slices.ContainsFunc(q.Order, func(o driver.Order) bool { return o.Column == key }) {
			keys = append(keys, quote(key))
		}
	}
	if len(keys) > 0 {
		sql += " ORDER BY " + strings.Join(keys, ", ")
	}
	if q.Limit > 0 {
		// An offset costs the database every row before it. Read on from the last key instead when deep pages are slow.
		sql += " LIMIT " + strconv.Itoa(q.Limit) + " OFFSET " + strconv.Itoa(q.Offset)
	}
	return sql
}
