// Package sqltext answers what the drivers of the databases that speak SQL are asked about the text of a query.
//
// ponytail: but for what a Dialect names, one reading for every database, which takes the quotes and comments of them all and is unsure rather than wrong where they differ.
// Add a field to Dialect when one of them needs a statement read as its database reads it.
package sqltext

import (
	"strconv"
	"strings"

	"github.com/v420v/pixelrow/internal/driver"
)

// Dialect is what one database writes that the others do not. Its zero value is the SQL they share.
type Dialect struct {
	// DollarQuotes is set for a database that takes $$…$$ and $tag$…$tag$ as strings, as PostgreSQL does.
	DollarQuotes bool
	// NestedComments is set for a database whose block comments hold others, as PostgreSQL's do, so that the first */ may not end one.
	NestedComments bool
	// EscapeStrings is set for a database where a backslash escapes a quote in a string written E'…', as in PostgreSQL.
	EscapeStrings bool
	// BackslashEscapes is set for a database where a backslash escapes the next character of any string, as in MySQL unless its mode says otherwise.
	BackslashEscapes bool
	// HashComments is set for a database where # starts a comment that runs to the end of the line, as in MySQL.
	HashComments bool
	// SpacedDashComments is set for a database where -- starts a comment only before a space or the end of a line, as in MySQL, and is two minus signs elsewhere.
	SpacedDashComments bool
	// ExecutableComments is set for a database that may run what a comment opened with /*!, /*+ or /*M! holds, as MySQL and MariaDB do, each by its version.
	ExecutableComments bool
	// BracketNames is set for a database that takes [name] as a quoted name, as SQLite does.
	BracketNames bool
	// ParenParameters is set for a database whose parameters may end in parentheses that hold anything but a space, as $name(…) does in SQLite.
	ParenParameters bool
}

// PostgreSQL, MySQL and SQLite are the dialects of those databases, and of the ones that write SQL as they do.
var (
	PostgreSQL = Dialect{DollarQuotes: true, NestedComments: true, EscapeStrings: true}
	MySQL      = Dialect{BackslashEscapes: true, HashComments: true, SpacedDashComments: true, ExecutableComments: true}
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

// Reads reports whether sql is a single statement that only reads, so that its rows can be read a page at a time.
func (d Dialect) Reads(sql string) bool {
	var code strings.Builder
	ended := false
	for i := 0; i < len(sql); {
		c := sql[i]
		closer, quoted := d.quote(c)
		switch {
		case d.lineComment(sql, i):
			end := strings.IndexByte(sql[i:], '\n')
			if end < 0 {
				end = len(sql) - i
			}
			i += end
			continue
		case c == '/' && strings.HasPrefix(sql[i:], "/*"):
			// Whether the server runs what such a comment holds depends on its version, so the scan is unsure of it.
			if d.ExecutableComments && (strings.HasPrefix(sql[i:], "/*!") || strings.HasPrefix(sql[i:], "/*+") || strings.HasPrefix(sql[i:], "/*M!")) {
				return false
			}
			end := strings.Index(sql[i+2:], "*/")
			// ponytail: a comment inside a comment is not followed to its end, and leaves the scan unsure. Count them to read such a query a page at a time.
			if end < 0 || d.NestedComments && strings.Contains(sql[i+2:i+2+end], "/*") {
				return false
			}
			i += 2 + end + 2
			code.WriteByte(' ')
			continue
		case d.DollarQuotes && c == '$' && (i == 0 || !isNameByte(sql[i-1])):
			next, quote := dollarQuote(sql, i)
			if ended || quote && next < 0 {
				return false
			}
			if !quote {
				next = i + 1
			}
			i = next
			code.WriteByte(' ')
			continue
		// What such parentheses hold is not followed, and leaves the scan unsure.
		case d.ParenParameters && parenParameter(sql, i) > 0:
			return false
		case quoted:
			end := strings.IndexByte(sql[i+1:], closer)
			if end < 0 || ended {
				return false
			}
			// The quote found may be one a backslash escapes, with the string going on after it.
			// Whether it does is a mode of the server in MySQL, so the escape is not followed here either.
			escapes := d.BackslashEscapes && (c == '\'' || c == '"') || d.EscapeStrings && c == '\'' && escapeString(sql, i)
			if escapes && strings.IndexByte(sql[i+1:i+1+end], '\\') >= 0 {
				return false
			}
			i += 1 + end + 1
			code.WriteByte(' ')
			continue
		case c == ';':
			ended = true
		case ended && !isSpace(c):
			return false
		default:
			code.WriteByte(lower(c))
		}
		i++
	}

	words := strings.FieldsFunc(code.String(), func(r rune) bool { return r < 'a' || r > 'z' })
	if len(words) == 0 {
		return false
	}
	switch words[0] {
	case "select", "table", "values", "show":
		return true
	case "with":
		// A WITH query can hold statements that write.
		for i, w := range words {
			switch w {
			case "insert", "update", "delete", "merge":
				return false
			// REPLACE writes as INSERT does, and without INTO is the function of that name.
			case "replace":
				if i+1 < len(words) && words[i+1] == "into" {
					return false
				}
			}
		}
		return true
	}
	return false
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

// escapeString reports whether the quote at i opens a string written E'…'.
func escapeString(sql string, i int) bool {
	return i > 0 && lower(sql[i-1]) == 'e' && (i == 1 || !isNameByte(sql[i-2]))
}

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }

func lower(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + 'a' - 'A'
	}
	return c
}

// Statements returns where each statement of sql is, without the semicolon that ends it or the space around it.
//
// A semicolon ends a statement only outside strings, quoted names, comments and the dollar-quoted bodies of a database that has them.
// A backslash escapes a quote only where the dialect says it does for every string.
// ponytail: the modes of a MySQL server that turn its escapes off are not known here, and under them a statement after such a quote is not told apart.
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
		c := sql[i]
		closer, quoted := d.quote(c)
		switch {
		case d.lineComment(sql, i):
			n := strings.IndexByte(sql[i:], '\n')
			if n < 0 {
				n = len(sql) - i
			}
			i += n
		case c == '/' && strings.HasPrefix(sql[i:], "/*"):
			n := strings.Index(sql[i+2:], "*/")
			if n < 0 {
				i = len(sql)
				break
			}
			i += n + 4
		case d.ParenParameters && parenParameter(sql, i) > 0:
			code = true
			i = parenParameter(sql, i)
		case quoted:
			code = true
			n := d.closing(sql, i, closer)
			if n < 0 {
				i = len(sql)
				break
			}
			i += n + 2
		case d.DollarQuotes && c == '$' && (i == 0 || !isNameByte(sql[i-1])):
			code = true
			// $tag$ opens a body that runs to the same tag, semicolons and all.
			next, quote := dollarQuote(sql, i)
			switch {
			case !quote:
				i++
			case next < 0:
				i = len(sql)
			default:
				i = next
			}
		case c == ';':
			end(i)
			i++
		default:
			code = code || !isSpace(c)
			i++
		}
	}
	end(len(sql))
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

// isNameByte reports whether c can be part of a name written without quotes. Bytes of other scripts count, as names in them need no quotes.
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

func isNameByte(c byte) bool {
	return c == '_' || c == '$' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}

// Select writes the query of q over from, the table as the database names it.
// order is what sorts by q.Order as the database writes it, or "" when q has none, and quote how it writes a name.
func Select(from string, q driver.Query, order string, quote func(string) string) string {
	sql := "SELECT * FROM " + from
	if strings.TrimSpace(q.Where) != "" {
		// The line ends a comment the condition may end in, which would take the parenthesis with it.
		sql += " WHERE (" + q.Where + "\n)"
	}
	var keys []string
	if order != "" {
		keys = append(keys, order)
	}
	for _, key := range q.Keys {
		if key != q.Order {
			keys = append(keys, quote(key))
		}
	}
	if len(keys) > 0 {
		sql += " ORDER BY " + strings.Join(keys, ", ")
	}
	if q.Limit > 0 {
		// ponytail: an offset costs the database every row before it. Read on from the last key instead when deep pages are slow.
		sql += " LIMIT " + strconv.Itoa(q.Limit) + " OFFSET " + strconv.Itoa(q.Offset)
	}
	return sql
}
