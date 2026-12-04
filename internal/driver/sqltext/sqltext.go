// Package sqltext answers what the drivers of the databases that speak SQL are asked about the text of a query.
//
// ponytail: but for what a Dialect names, one reading for every database, which takes the quotes and comments of them all and is unsure rather than wrong where they differ.
// Add a field to Dialect when one of them needs a statement read as its database reads it.
package sqltext

import (
	"strings"

	"github.com/v420v/pixelrow/internal/driver"
)

// Dialect is what one database writes that the others do not. Its zero value is the SQL they share.
type Dialect struct {
	// DollarQuotes is set for a database that takes $$…$$ and $tag$…$tag$ as strings, as PostgreSQL does.
	DollarQuotes bool
}

// Reads is Dialect.Reads for the SQL the databases share.
func Reads(sql string) bool { return Dialect{}.Reads(sql) }

// Statements is Dialect.Statements for the SQL the databases share.
func Statements(sql string) []driver.Span { return Dialect{}.Statements(sql) }

// Reads reports whether sql is a single statement that only reads, so that its rows can be read a page at a time.
func (d Dialect) Reads(sql string) bool {
	var code strings.Builder
	ended := false
	for i := 0; i < len(sql); {
		c := sql[i]
		switch {
		case c == '-' && strings.HasPrefix(sql[i:], "--"):
			end := strings.IndexByte(sql[i:], '\n')
			if end < 0 {
				end = len(sql) - i
			}
			i += end
			continue
		// MySQL runs what /*! and /*+ comments hold, so they are read as code.
		case c == '/' && strings.HasPrefix(sql[i:], "/*") && !strings.HasPrefix(sql[i:], "/*!") && !strings.HasPrefix(sql[i:], "/*+"):
			end := strings.Index(sql[i+2:], "*/")
			if end < 0 {
				return false
			}
			i += 2 + end + 2
			code.WriteByte(' ')
			continue
		case d.DollarQuotes && c == '$' && (i == 0 || !isNameByte(sql[i-1])):
			end, quote := dollarQuote(sql, i)
			if ended || quote && end < 0 {
				return false
			}
			if !quote {
				end = i + 1
			}
			i = end
			code.WriteByte(' ')
			continue
		case c == '\'' || c == '"' || c == '`':
			// Backslash escapes are not followed: where they would matter, the scan ends up unsure rather than wrong.
			end := strings.IndexByte(sql[i+1:], c)
			if end < 0 || ended {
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
		for _, w := range words {
			switch w {
			case "insert", "update", "delete", "merge":
				return false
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
// Backslash escapes are not followed, as the two databases disagree on them: where one matters, MySQL gets a statement cut short inside a string, which it refuses rather than runs.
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
		switch {
		case c == '-' && strings.HasPrefix(sql[i:], "--"):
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
		case c == '\'' || c == '"' || c == '`':
			code = true
			n := strings.IndexByte(sql[i+1:], c)
			if n < 0 {
				i = len(sql)
				break
			}
			i += n + 2
		case d.DollarQuotes && c == '$' && (i == 0 || !isNameByte(sql[i-1])):
			code = true
			// $tag$ opens a body that runs to the same tag, semicolons and all.
			end, quote := dollarQuote(sql, i)
			switch {
			case !quote:
				i++
			case end < 0:
				i = len(sql)
			default:
				i = end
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
func isNameByte(c byte) bool {
	return c == '_' || c == '$' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}

// OrderBy returns what a query takes at its end to read its rows in the order of column, which is written as the query names it.
// tail is what the query has after the part that reads every row of its table, and false is reported where it leaves no room for an order.
func OrderBy(tail, column string, descending bool) (string, bool) {
	// A word that only looks like one of these sorts the rows read instead, which breaks nothing.
	tail = strings.ToLower(tail)
	for _, word := range []string{"order by", "limit", "offset", "fetch", "for ", "--", "/*"} {
		if strings.Contains(tail, word) {
			return "", false
		}
	}
	suffix := " ORDER BY " + column
	if descending {
		suffix += " DESC"
	}
	return suffix, true
}
