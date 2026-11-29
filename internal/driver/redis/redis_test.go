package redis

import (
	"bufio"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/v420v/pixelrow/internal/driver"
)

func TestWords(t *testing.T) {
	tests := []struct {
		name string
		line string
		want []string
		// wantErr is what the error says, and "" for none.
		wantErr string
	}{
		{"words", "SET user:1 Ann", []string{"SET", "user:1", "Ann"}, ""},
		{"spaces and tabs between and around", "  GET \t user:1  ", []string{"GET", "user:1"}, ""},
		{"a value in double quotes", `SET greeting "hello world"`, []string{"SET", "greeting", "hello world"}, ""},
		{"a value in single quotes", `SET greeting 'hello world'`, []string{"SET", "greeting", "hello world"}, ""},
		{"an empty value", `SET k ""`, []string{"SET", "k", ""}, ""},
		{"escapes in double quotes", `SET k "a\nb\tc\rd\\e\"f"`, []string{"SET", "k", "a\nb\tc\rd\\e\"f"}, ""},
		{"a byte by its hex digits", `SET k "\x00\xff\x41"`, []string{"SET", "k", "\x00\xffA"}, ""},
		{"a bell and a backspace", `SET k "\a\b"`, []string{"SET", "k", "\a\b"}, ""},
		{"an escape that is none stands for its letter", `SET k "\q"`, []string{"SET", "k", "q"}, ""},
		{"single quotes hold no escape but their own", `SET k 'a\nb\'c'`, []string{"SET", "k", `a\nb'c`}, ""},
		{"a quote of the other kind inside", `SET k "it's" 'say "hi"'`, []string{"SET", "k", "it's", `say "hi"`}, ""},
		{"a quote inside a bare word is part of it", `SET k a"b`, []string{"SET", "k", `a"b`}, ""},
		{"a semicolon in a value", `SET k "a;b"`, []string{"SET", "k", "a;b"}, ""},
		{"empty", "", nil, ""},
		{"only spaces", "   ", nil, ""},
		{"a quote left open", `SET k "open`, nil, "a quote is not closed"},
		{"a single quote left open", `SET k 'open`, nil, "a quote is not closed"},
		{"a word right after a closing quote", `SET k "a"b`, nil, "a closing quote must be followed by a space"},
		{"hex digits that are none", `SET k "\xzz"`, nil, `\x must be followed by two hex digits`},
		{"one hex digit", `SET k "\x4"`, nil, `\x must be followed by two hex digits`},
		{"hex digits cut short by the end of the line", `SET k "\x4`, nil, "a quote is not closed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := words(tt.line)
			if tt.wantErr != "" {
				if err == nil || err.Error() != tt.wantErr {
					t.Errorf("err = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil || !slices.Equal(got, tt.want) {
				t.Errorf("got %q, %v, want %q", got, err, tt.want)
			}
		})
	}
}

func TestParse(t *testing.T) {
	keys := func(pattern string, db int) *showKeys { return &showKeys{pattern: pattern, db: db} }
	tests := []struct {
		name     string
		query    string
		want     [][]string
		wantShow []*showKeys
		// wantErr is a part of what the error says, and "" for none.
		wantErr string
	}{
		{"one command", "GET user:1", [][]string{{"GET", "user:1"}}, []*showKeys{nil}, ""},
		{"a command to a line", "GET a\nGET b\n", [][]string{{"GET", "a"}, {"GET", "b"}}, []*showKeys{nil, nil}, ""},
		{"a semicolon ends a command", "GET a;\nGET b ;", [][]string{{"GET", "a"}, {"GET", "b"}}, []*showKeys{nil, nil}, ""},
		{"a semicolon in quotes is the value", `SET k "a;"`, [][]string{{"SET", "k", "a;"}}, []*showKeys{nil}, ""},
		{"empty lines and comments are passed over", "\n# a note\n-- another\n  \nPING\n", [][]string{{"PING"}}, []*showKeys{nil}, ""},
		{"lines of Windows", "GET a\r\nGET b\r\n", [][]string{{"GET", "a"}, {"GET", "b"}}, []*showKeys{nil, nil}, ""},
		{"nothing", "", nil, nil, ""},
		{"every key", "SHOW KEYS", [][]string{{"SHOW", "KEYS"}}, []*showKeys{keys("*", -1)}, ""},
		{"keys of a pattern", "show keys user:*", [][]string{{"show", "keys", "user:*"}}, []*showKeys{keys("user:*", -1)}, ""},
		{"keys of a pattern in quotes", `SHOW KEYS "my key:*"`, [][]string{{"SHOW", "KEYS", "my key:*"}}, []*showKeys{keys("my key:*", -1)}, ""},
		{"keys of a database", "SHOW KEYS IN 2", [][]string{{"SHOW", "KEYS", "IN", "2"}}, []*showKeys{keys("*", 2)}, ""},
		{"keys of a pattern in a database", "SHOW KEYS user:* IN 3", [][]string{{"SHOW", "KEYS", "user:*", "IN", "3"}}, []*showKeys{keys("user:*", 3)}, ""},
		{"a database by its name", "SHOW KEYS * in DB1", [][]string{{"SHOW", "KEYS", "*", "in", "DB1"}}, []*showKeys{keys("*", 1)}, ""},
		{"beside other commands", "PING\nSHOW KEYS a*\nGET a", [][]string{{"PING"}, {"SHOW", "KEYS", "a*"}, {"GET", "a"}}, []*showKeys{nil, keys("a*", -1), nil}, ""},
		{"a command that only starts as it", "SHOW", [][]string{{"SHOW"}}, []*showKeys{nil}, ""},
		{"a database that is no number", "SHOW KEYS * IN main", nil, nil, `"main" is not the number of a database`},
		{"a database below zero", "SHOW KEYS * IN -1", nil, nil, `"-1" is not the number of a database`},
		{"a database left out", "SHOW KEYS * IN", nil, nil, "write it as SHOW KEYS [pattern] [IN database]"},
		{"too many words", "SHOW KEYS a b", nil, nil, "write it as SHOW KEYS [pattern] [IN database]"},
		{"a quote left open, with its line", "PING\nSET k \"open", nil, nil, `SET k "open: a quote is not closed`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, show, err := parse(tt.query)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Errorf("err = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %q, %v, want %q", got, err, tt.want)
			}
			if !reflect.DeepEqual(show, tt.wantShow) {
				t.Errorf("show keys differ for %q", tt.query)
			}
		})
	}
}

// What QuoteIdent writes is read back by words as the one word it was.
func TestQuoteIdent(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"plain", "user:*", `"user:*"`},
		{"a space", "my key", `"my key"`},
		{"a quote", `a"b`, `"a\"b"`},
		{"a backslash", `a\b`, `"a\\b"`},
		{"lines", "a\nb\rc", `"a\nb\rc"`},
		{"a single quote is as it is", "it's", `"it's"`},
		{"a semicolon at the end", "a;", `"a;"`},
		{"empty", "", `""`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := (Driver{}).QuoteIdent(tt.in)
			if got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
			if back, err := words(got); err != nil || len(back) != 1 || back[0] != tt.in {
				t.Errorf("read back as %q, %v", back, err)
			}
			if (Driver{}).QuoteString(tt.in) != got {
				t.Errorf("QuoteString differs")
			}
		})
	}
}

func TestSelectAll(t *testing.T) {
	tests := []struct {
		name          string
		schema, table string
		want          string
		// The query is read back as these keys.
		wantPattern string
		wantDB      int
	}{
		{"every key", "db0", "*", `SHOW KEYS "*" IN 0`, "*", 0},
		{"the keys of a start", "db3", "user:*", `SHOW KEYS "user:*" IN 3`, "user:*", 3},
		{"a start with a space and a quote", "db1", `my "k":*`, `SHOW KEYS "my \"k\":*" IN 1`, `my "k":*`, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := (Driver{}).SelectAll(tt.schema, tt.table)
			if got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
			_, show, err := parse(got)
			if err != nil || len(show) != 1 || show[0] == nil || show[0].pattern != tt.wantPattern || show[0].db != tt.wantDB {
				t.Errorf("read back as %+v, %v", show, err)
			}
		})
	}
}

func TestDefaults(t *testing.T) {
	d := Driver{}
	tests := []struct {
		name string
		got  any
		want any
	}{
		{"the port", d.DefaultPort(), 6379},
		{"the database when none is named", d.DefaultSchema(""), "db0"},
		{"the database named", d.DefaultSchema("3"), "db3"},
		{"no row of defaults", d.InsertDefaults("x"), ""},
		{"no parameters", d.Placeholder(1), ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Errorf("got %v, want %v", tt.got, tt.want)
			}
		})
	}
}

func TestDBNumber(t *testing.T) {
	tests := []struct {
		schema string
		want   int
		ok     bool
	}{
		{"db0", 0, true}, {"db15", 15, true}, {"db", 0, false}, {"0", 0, false}, {"db-1", 0, false}, {"dbx", 0, false}, {"DB1", 0, false}, {"", 0, false}, {"main", 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.schema, func(t *testing.T) {
			got, err := dbNumber(tt.schema)
			if got != tt.want || (err == nil) != tt.ok {
				t.Errorf("got %d, %v, want %d, ok %v", got, err, tt.want, tt.ok)
			}
			if err != nil && !strings.Contains(err.Error(), "which are named db0, db1") {
				t.Errorf("the error does not say how they are named: %v", err)
			}
		})
	}
}

func TestGlobEscape(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"plain", "user:1", "user:1"},
		{"a star", "a*b", `a\*b`},
		{"a question mark", "a?b", `a\?b`},
		{"brackets", "a[1]", `a\[1\]`},
		{"a backslash", `a\b`, `a\\b`},
		{"every one of them", `\*?[]`, `\\\*\?\[\]`},
		{"empty", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := globEscape(tt.in); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestText(t *testing.T) {
	tests := []struct {
		name  string
		reply any
		want  driver.Value
	}{
		{"nothing", nil, driver.Value{Null: true}},
		{"a string", []byte("hello"), driver.Value{Text: "hello"}},
		{"an empty string", []byte(""), driver.Value{Text: ""}},
		{"a string of several lines", []byte("a\nb\tc"), driver.Value{Text: "a\nb\tc"}},
		{"bytes that are no text", []byte{0xff, 0x00, 0x10}, driver.Value{Text: "0xff0010"}},
		{"text with a control character", []byte("a\x01b"), driver.Value{Text: "0x610162"}},
		{"a status", status("OK"), driver.Value{Text: "OK"}},
		{"an integer", int64(-42), driver.Value{Text: "-42"}},
		{"a float", 1.5, driver.Value{Text: "1.5"}},
		{"a whole float", float64(3), driver.Value{Text: "3"}},
		{"true", true, driver.Value{Text: "true"}},
		{"an error among other replies", &serverError{"ERR no such key"}, driver.Value{Text: "ERR no such key"}},
		{"a list", []any{[]byte("a"), int64(1), nil}, driver.Value{Text: `["a", 1, null]`}},
		{"a list in a list", []any{[]any{[]byte("a")}, []any{}}, driver.Value{Text: `[["a"], []]`}},
		{"fields and values", pairs{{[]byte("name"), []byte("Ann")}, {[]byte("age"), int64(30)}}, driver.Value{Text: `{"name": "Ann", "age": 30}`}},
		{"a string that JSON escapes", []any{[]byte(`say "hi"`)}, driver.Value{Text: `["say \"hi\""]`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := text(tt.reply); got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestShape(t *testing.T) {
	b := func(s string) []byte { return []byte(s) }
	row := func(values ...string) []driver.Value {
		out := make([]driver.Value, len(values))
		for i, v := range values {
			out[i] = driver.Value{Text: v}
		}
		return out
	}
	tests := []struct {
		name  string
		cmd   string
		reply any
		// wantCols are the names of the columns.
		wantCols    []string
		wantRows    [][]driver.Value
		wantCommand string
	}{
		{"a status has no rows", "set", status("OK"), nil, nil, "OK"},
		{"a string", "get", b("Ann"), []string{"value"}, [][]driver.Value{row("Ann")}, ""},
		{"nothing", "get", nil, []string{"value"}, [][]driver.Value{{{Null: true}}}, ""},
		{"a number", "incr", int64(5), []string{"value"}, [][]driver.Value{row("5")}, ""},
		{"a list", "lrange", []any{b("a"), b("b")}, []string{"value"}, [][]driver.Value{row("a"), row("b")}, ""},
		{"an empty list", "lrange", []any{}, []string{"value"}, nil, ""},
		{"fields and values", "hgetall", pairs{{b("name"), b("Ann")}, {b("age"), b("30")}}, []string{"field", "value"}, [][]driver.Value{row("name", "Ann"), row("age", "30")}, ""},
		{"members with their scores", "zrange", []any{[]any{b("a"), 1.5}, []any{b("b"), float64(2)}}, []string{"member", "score"}, [][]driver.Value{row("a", "1.5"), row("b", "2")}, ""},
		{"entries of a stream", "xrange", []any{[]any{b("1-0"), []any{b("k"), b("v")}}}, []string{"id", "fields"}, [][]driver.Value{row("1-0", `["k", "v"]`)}, ""},
		{"lists of three, under numbers", "geopos", []any{[]any{b("a"), b("b"), b("c")}}, []string{"1", "2", "3"}, [][]driver.Value{row("a", "b", "c")}, ""},
		{"lists of unlike lengths are values", "x", []any{[]any{b("a"), b("b")}, []any{b("c"), b("d"), b("e")}}, []string{"value"}, [][]driver.Value{row(`["a", "b"]`), row(`["c", "d", "e"]`)}, ""},
		{"a scan says where to go on from", "scan", []any{b("17"), []any{b("a"), b("b")}}, []string{"value"}, [][]driver.Value{row("a"), row("b")}, "cursor 17"},
		{"a scan of a hash pairs what it found", "hscan", []any{b("0"), []any{b("name"), b("Ann"), b("age"), b("30")}}, []string{"field", "value"}, [][]driver.Value{row("name", "Ann"), row("age", "30")}, "cursor 0"},
		{"a scan of a sorted set pairs what it found", "zscan", []any{b("0"), []any{b("a"), b("1")}}, []string{"field", "value"}, [][]driver.Value{row("a", "1")}, "cursor 0"},
		{"a list of two that is no scan", "lrange", []any{b("17"), []any{b("a")}}, []string{"value"}, [][]driver.Value{row("17"), row(`["a"]`)}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cols, rows, command := shape(tt.cmd, tt.reply)
			var names []string
			for _, col := range cols {
				names = append(names, col.Name)
			}
			if !slices.Equal(names, tt.wantCols) {
				t.Errorf("columns %q, want %q", names, tt.wantCols)
			}
			if !reflect.DeepEqual(rows, tt.wantRows) {
				t.Errorf("rows %+v, want %+v", rows, tt.wantRows)
			}
			if command != tt.wantCommand {
				t.Errorf("command %q, want %q", command, tt.wantCommand)
			}
		})
	}
}

func TestShapeKindOfOneValue(t *testing.T) {
	tests := []struct {
		name  string
		reply any
		want  driver.ColumnKind
	}{
		{"an integer", int64(1), driver.KindNumber},
		{"a float", 1.5, driver.KindNumber},
		{"a boolean", true, driver.KindBool},
		{"a string", []byte("1"), driver.KindText},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if cols, _, _ := shape("x", tt.reply); len(cols) != 1 || cols[0].Kind != tt.want {
				t.Errorf("got %+v, want kind %d", cols, tt.want)
			}
		})
	}
}

func TestTuples(t *testing.T) {
	two := []any{1, 2}
	tests := []struct {
		name string
		list []any
		want int
	}{
		{"pairs", []any{two, two}, 2},
		{"lists of eight", []any{make([]any, 8)}, 8},
		{"lists of nine are too wide", []any{make([]any, 9)}, 0},
		{"lists of one", []any{[]any{1}}, 0},
		{"unlike lengths", []any{two, []any{1, 2, 3}}, 0},
		{"a value among the lists", []any{two, "x"}, 0},
		{"no items", nil, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tuples(tt.list); got != tt.want {
				t.Errorf("got %d, want %d", got, tt.want)
			}
		})
	}
}

func TestInspect(t *testing.T) {
	tests := []struct {
		kind        string
		wantLength  string
		wantPreview string
	}{
		{"string", "STRLEN k", "GETRANGE k 0"},
		{"hash", "HLEN k", "HSCAN k 0 COUNT"},
		{"list", "LLEN k", "LRANGE k 0"},
		{"set", "SCARD k", "SSCAN k 0 COUNT"},
		{"zset", "ZCARD k", "ZRANGE k 0"},
		{"stream", "XLEN k", "XREVRANGE k + - COUNT 5"},
		{"a type of a module", "TYPE k", "TYPE k"},
	}
	for _, tt := range tests {
		t.Run(tt.kind, func(t *testing.T) {
			length, preview := inspect(tt.kind, "k")
			if got := strings.Join(length, " "); got != tt.wantLength {
				t.Errorf("length is asked with %q, want %q", got, tt.wantLength)
			}
			if got := strings.Join(preview, " "); !strings.HasPrefix(got, tt.wantPreview) {
				t.Errorf("the start is asked with %q, want it to start %q", got, tt.wantPreview)
			}
		})
	}
}

func TestPreview(t *testing.T) {
	b := func(s string) []byte { return []byte(s) }
	tests := []struct {
		name   string
		kind   string
		length int64
		reply  any
		want   string
	}{
		{"a string", "string", 5, b("hello"), "hello"},
		{"a string cut short", "string", 105, b("hello"), "hello… (100 bytes more)"},
		{"a string that is no text", "string", 2, []byte{0xff, 0x00}, "0xff00"},
		{"a list", "list", 2, []any{b("a"), b("b")}, `["a", "b"]`},
		{"a list with more", "list", 12, []any{b("a"), b("b")}, `["a", "b", "… 10 more"]`},
		{"an empty list", "list", 0, []any{}, `[]`},
		{"a set, as a scan answers", "set", 2, []any{b("0"), []any{b("a"), b("b")}}, `["a", "b"]`},
		{"a hash, as a scan answers", "hash", 2, []any{b("0"), []any{b("name"), b("Ann"), b("age"), b("30")}}, `{"name": "Ann", "age": "30"}`},
		{"a hash with more", "hash", 5, []any{b("0"), []any{b("name"), b("Ann")}}, `{"name": "Ann", "…": "4 more"}`},
		{"a sorted set, as pairs", "zset", 2, []any{[]any{b("a"), 1.5}, []any{b("b"), float64(2)}}, `{"a": 1.5, "b": 2}`},
		{"a sorted set, one after the other", "zset", 2, []any{b("a"), b("1.5"), b("b"), b("2")}, `{"a": 1.5, "b": 2}`},
		{"a stream", "stream", 1, []any{[]any{b("1-0"), []any{b("k"), b("v")}}}, `{"1-0": {"k": "v"}}`},
		{"a stream with more", "stream", 9, []any{[]any{b("1-0"), []any{b("k"), b("v")}}}, `{"1-0": {"k": "v"}, "…": "8 more"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := preview(tt.kind, tt.length, tt.reply); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestRead(t *testing.T) {
	tests := []struct {
		name string
		// wire is what the server sends.
		wire string
		want any
		// wantErr is a part of what the error says, and "" for none.
		wantErr string
	}{
		{"a status", "+OK\r\n", status("OK"), ""},
		{"an error", "-ERR unknown command\r\n", &serverError{"ERR unknown command"}, ""},
		{"an integer", ":42\r\n", int64(42), ""},
		{"a negative integer", ":-7\r\n", int64(-7), ""},
		{"a float", ",1.5\r\n", 1.5, ""},
		{"true", "#t\r\n", true, ""},
		{"false", "#f\r\n", false, ""},
		{"nothing", "_\r\n", nil, ""},
		{"a number too large for an integer", "(12345678901234567890123\r\n", []byte("12345678901234567890123"), ""},
		{"a string", "$5\r\nhello\r\n", []byte("hello"), ""},
		{"an empty string", "$0\r\n\r\n", []byte(""), ""},
		{"a string that holds the end of a line", "$7\r\na\r\nb\r\nc\r\n", []byte("a\r\nb\r\nc"), ""},
		{"no string", "$-1\r\n", nil, ""},
		{"a text that says what it is", "=8\r\ntxt:abcd\r\n", []byte("abcd"), ""},
		{"an error with a length", "!9\r\nERR oops!\r\n", &serverError{"ERR oops!"}, ""},
		{"a list", "*2\r\n$1\r\na\r\n:1\r\n", []any{[]byte("a"), int64(1)}, ""},
		{"an empty list", "*0\r\n", []any{}, ""},
		{"no list", "*-1\r\n", nil, ""},
		{"a list in a list", "*1\r\n*2\r\n+a\r\n+b\r\n", []any{[]any{status("a"), status("b")}}, ""},
		{"a set", "~2\r\n+a\r\n+b\r\n", []any{status("a"), status("b")}, ""},
		{"fields and values", "%2\r\n+name\r\n$3\r\nAnn\r\n+age\r\n:30\r\n", pairs{{status("name"), []byte("Ann")}, {status("age"), int64(30)}}, ""},
		{"what the server sends unasked is passed over", ">2\r\n+invalidate\r\n+k\r\n+OK\r\n", status("OK"), ""},
		{"attributes before a reply are passed over", "|1\r\n+ttl\r\n:10\r\n$1\r\na\r\n", []byte("a"), ""},
		{"an empty line", "\r\n", nil, "the server sent an empty reply"},
		{"a kind this program does not know", "@x\r\n", nil, `a reply of an unknown kind '@'`},
		{"a length that is no number", "$abc\r\n", nil, "invalid syntax"},
		{"a string cut short", "$5\r\nhel", nil, "EOF"},
		{"a list cut short", "*2\r\n+a\r\n", nil, "EOF"},
		{"nothing at all", "", nil, "EOF"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &client{r: bufio.NewReader(strings.NewReader(tt.wire))}
			got, err := c.read()
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Errorf("err = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %#v, %v, want %#v", got, err, tt.want)
			}
		})
	}
}

func TestReadSeveralReplies(t *testing.T) {
	c := &client{r: bufio.NewReader(strings.NewReader("+OK\r\n:1\r\n$1\r\na\r\n"))}
	for i, want := range []any{status("OK"), int64(1), []byte("a")} {
		if got, err := c.read(); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("reply %d: got %#v, %v, want %#v", i, got, err, want)
		}
	}
}
