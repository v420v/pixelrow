package redis

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/v420v/pixelrow/internal/driver"
)

const (
	// previewBytes is how much of a string is shown, and previewItems how many members of anything that holds some.
	previewBytes = 2048
	previewItems = 20
	// scanCount is how many keys the server is asked to look at for one page. It may find fewer that match, or none.
	scanCount = "500"
)

// keyScan reads the keys that match a pattern a page at a time, each with its type, how long it has left, how much it
// holds and the start of its value. The server is never asked for all the keys at once, which would hold it up.
type keyScan struct {
	c       *conn
	pattern string
	cursor  string
	done    bool
}

func (s *keyScan) more(ctx context.Context) ([][]driver.Value, error) {
	reply, err := s.c.do(ctx, "SCAN", s.cursor, "MATCH", s.pattern, "COUNT", scanCount)
	if err != nil {
		return nil, err
	}
	page, _ := reply.([]any)
	if len(page) != 2 {
		return nil, errors.New("SCAN answered with something other than a cursor and keys")
	}
	s.cursor = text(page[0]).Text
	s.done = s.cursor == "0"
	found, _ := page[1].([]any)
	if len(found) == 0 {
		return nil, nil
	}
	keys := make([]string, len(found))
	for i, key := range found {
		name, _ := key.([]byte)
		keys[i] = string(name)
	}

	var ask [][]string
	for _, key := range keys {
		ask = append(ask, []string{"TYPE", key}, []string{"TTL", key})
	}
	about, err := s.c.pipeline(ctx, ask)
	if err != nil {
		return nil, err
	}
	ask = ask[:0]
	for i, key := range keys {
		length, preview := inspect(text(about[2*i]).Text, key)
		ask = append(ask, length, preview)
	}
	held, err := s.c.pipeline(ctx, ask)
	if err != nil {
		return nil, err
	}

	var rows [][]driver.Value
	for i, key := range keys {
		kind := text(about[2*i]).Text
		// A key can be gone between being found and being asked about.
		if kind == "none" {
			continue
		}
		row := []driver.Value{{Text: plain([]byte(key))}, {Text: kind}, {Null: true}, {Null: true}, {Null: true}}
		// -1 says the key does not expire.
		if ttl, ok := about[2*i+1].(int64); ok && ttl >= 0 {
			row[2] = driver.Value{Text: strconv.FormatInt(ttl, 10)}
		}
		if n, ok := held[2*i].(int64); ok {
			row[3] = driver.Value{Text: strconv.FormatInt(n, 10)}
			if _, failed := held[2*i+1].(*serverError); !failed {
				row[4] = driver.Value{Text: preview(kind, n, held[2*i+1])}
			}
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// inspect returns the commands that ask how much a key of a type holds, and for the start of it.
// A type this program does not know, as a module's is, is asked for its type again: a cheap question whose answer is not used.
func inspect(kind, key string) (length, preview []string) {
	items := strconv.Itoa(previewItems - 1)
	switch kind {
	case "string":
		return []string{"STRLEN", key}, []string{"GETRANGE", key, "0", strconv.Itoa(previewBytes - 1)}
	case "hash":
		return []string{"HLEN", key}, []string{"HSCAN", key, "0", "COUNT", strconv.Itoa(previewItems)}
	case "list":
		return []string{"LLEN", key}, []string{"LRANGE", key, "0", items}
	case "set":
		return []string{"SCARD", key}, []string{"SSCAN", key, "0", "COUNT", strconv.Itoa(previewItems)}
	case "zset":
		return []string{"ZCARD", key}, []string{"ZRANGE", key, "0", items, "WITHSCORES"}
	case "stream":
		return []string{"XLEN", key}, []string{"XREVRANGE", key, "+", "-", "COUNT", "5"}
	}
	return []string{"TYPE", key}, []string{"TYPE", key}
}

// preview writes the start of a value: a string as it is, and anything else as JSON, ending in how much more there is.
func preview(kind string, length int64, reply any) string {
	if kind == "string" {
		value, _ := reply.([]byte)
		s := plain(value)
		if length > int64(len(value)) {
			s += fmt.Sprintf("… (%d bytes more)", length-int64(len(value)))
		}
		return s
	}
	list, _ := reply.([]any)
	// HSCAN and SSCAN answer with where to go on from before what they found.
	if inner, ok := scanned(map[string]string{"hash": "hscan", "set": "sscan"}[kind], list); ok {
		list = inner
	}
	var b strings.Builder
	shown := int64(0)
	more := func(open bool) {
		if length <= shown {
			return
		}
		if open {
			b.WriteString(", ")
		}
		rest := fmt.Sprintf("%d more", length-shown)
		if kind == "list" || kind == "set" {
			writeString(&b, "… "+rest)
		} else {
			b.WriteString(`"…": `)
			writeString(&b, rest)
		}
	}
	switch kind {
	case "list", "set":
		if len(list) > previewItems {
			list = list[:previewItems]
		}
		b.WriteByte('[')
		for i, item := range list {
			if i > 0 {
				b.WriteString(", ")
			}
			writeString(&b, text(item).Text)
		}
		shown = int64(len(list))
		more(len(list) > 0)
		b.WriteByte(']')
	case "hash", "zset":
		// Fields come with their values, and members with their scores: as pairs, or one after the other in a server
		// that speaks the older protocol.
		var fields pairs
		for i := 0; i < len(list); i++ {
			if tuple, ok := list[i].([]any); ok && len(tuple) == 2 {
				fields = append(fields, pair{tuple[0], tuple[1]})
			} else if i+1 < len(list) {
				fields = append(fields, pair{list[i], list[i+1]})
				i++
			}
		}
		if len(fields) > previewItems {
			fields = fields[:previewItems]
		}
		b.WriteByte('{')
		for i, f := range fields {
			if i > 0 {
				b.WriteString(", ")
			}
			writeString(&b, text(f.key).Text)
			b.WriteString(": ")
			if kind == "zset" {
				b.WriteString(text(f.value).Text)
			} else {
				writeString(&b, text(f.value).Text)
			}
		}
		shown = int64(len(fields))
		more(len(fields) > 0)
		b.WriteByte('}')
	case "stream":
		// The newest entries, each an id and its fields.
		b.WriteByte('{')
		for i, item := range list {
			entry, _ := item.([]any)
			if len(entry) != 2 {
				continue
			}
			if i > 0 {
				b.WriteString(", ")
			}
			writeString(&b, text(entry[0]).Text)
			b.WriteString(": {")
			fields, _ := entry[1].([]any)
			for j := 0; j+1 < len(fields); j += 2 {
				if j > 0 {
					b.WriteString(", ")
				}
				writeString(&b, text(fields[j]).Text)
				b.WriteString(": ")
				writeString(&b, text(fields[j+1]).Text)
			}
			b.WriteByte('}')
		}
		shown = int64(len(list))
		more(len(list) > 0)
		b.WriteByte('}')
	}
	return b.String()
}
