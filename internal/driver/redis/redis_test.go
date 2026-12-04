package redis

import (
	"bufio"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/v420v/pixelrow/internal/driver"
)

func TestCommandWords(t *testing.T) {
	tests := []struct {
		name string
		line string
		want []string
		// wantErr is what the error says, and "" for none.
		wantErr string
	}{
		{
			name: "splits a line into its words",
			line: "SET user:1 Ann",
			want: []string{"SET", "user:1", "Ann"},
		},
		{
			name: "passes over spaces and tabs between and around the words",
			line: "  GET \t user:1  ",
			want: []string{"GET", "user:1"},
		},
		{
			name: "reads a value in double quotes as one word",
			line: `SET greeting "hello world"`,
			want: []string{"SET", "greeting", "hello world"},
		},
		{
			name: "reads a value in single quotes as one word",
			line: `SET greeting 'hello world'`,
			want: []string{"SET", "greeting", "hello world"},
		},
		{
			name: "reads a pair of quotes as an empty value",
			line: `SET k ""`,
			want: []string{"SET", "k", ""},
		},
		{
			name: "reads the escapes in double quotes",
			line: `SET k "a\nb\tc\rd\\e\"f"`,
			want: []string{"SET", "k", "a\nb\tc\rd\\e\"f"},
		},
		{
			name: "reads a byte by its hex digits",
			line: `SET k "\x00\xff\x41"`,
			want: []string{"SET", "k", "\x00\xffA"},
		},
		{
			name: "reads the escapes of a bell and a backspace",
			line: `SET k "\a\b"`,
			want: []string{"SET", "k", "\a\b"},
		},
		{
			name: "reads an escape that is none as its letter",
			line: `SET k "\q"`,
			want: []string{"SET", "k", "q"},
		},
		{
			name: "reads no escape in single quotes but that of the quote",
			line: `SET k 'a\nb\'c'`,
			want: []string{"SET", "k", `a\nb'c`},
		},
		{
			name: "keeps a quote of the other kind inside quotes",
			line: `SET k "it's" 'say "hi"'`,
			want: []string{"SET", "k", "it's", `say "hi"`},
		},
		{
			name: "keeps a quote inside a bare word as part of it",
			line: `SET k a"b`,
			want: []string{"SET", "k", `a"b`},
		},
		{
			name: "keeps a semicolon in a quoted value",
			line: `SET k "a;b"`,
			want: []string{"SET", "k", "a;b"},
		},
		{
			name: "finds no word in an empty line",
			line: "",
		},
		{
			name: "finds no word in a line of only spaces",
			line: "   ",
		},
		{
			name:    "refuses a double quote left open",
			line:    `SET k "open`,
			wantErr: "a quote is not closed",
		},
		{
			name:    "refuses a single quote left open",
			line:    `SET k 'open`,
			wantErr: "a quote is not closed",
		},
		{
			name:    "refuses a word right after a closing quote",
			line:    `SET k "a"b`,
			wantErr: "a closing quote must be followed by a space",
		},
		{
			name:    "refuses hex digits that are none",
			line:    `SET k "\xzz"`,
			wantErr: `\x must be followed by two hex digits`,
		},
		{
			name:    "refuses one hex digit",
			line:    `SET k "\x4"`,
			wantErr: `\x must be followed by two hex digits`,
		},
		{
			name:    "reports hex digits cut short by the end of the line as a quote left open",
			line:    `SET k "\x4`,
			wantErr: "a quote is not closed",
		},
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

func TestCommands(t *testing.T) {
	keys := func(pattern string, db int) *showKeys { return &showKeys{pattern: pattern, db: db} }
	tests := []struct {
		name  string
		query string
		want  [][]string
		// wantShow holds, for each command, the keys it asks to list, and nil for a command sent to the server.
		// Every command is sent to the server when it is not set.
		wantShow []*showKeys
		// wantErr is a part of what the error says, and "" for none.
		wantErr string
	}{
		{
			name:  "reads one command",
			query: "GET user:1",
			want:  [][]string{{"GET", "user:1"}},
		},
		{
			name:  "reads a command to a line",
			query: "GET a\nGET b\n",
			want:  [][]string{{"GET", "a"}, {"GET", "b"}},
		},
		{
			name:  "ends a command at a semicolon",
			query: "GET a;\nGET b ;",
			want:  [][]string{{"GET", "a"}, {"GET", "b"}},
		},
		{
			name:  "keeps a semicolon in quotes as the value",
			query: `SET k "a;"`,
			want:  [][]string{{"SET", "k", "a;"}},
		},
		{
			name:  "passes over empty lines and comments",
			query: "\n# a note\n-- another\n  \nPING\n",
			want:  [][]string{{"PING"}},
		},
		{
			name:  "reads lines that end as those of Windows do",
			query: "GET a\r\nGET b\r\n",
			want:  [][]string{{"GET", "a"}, {"GET", "b"}},
		},
		{
			name:  "reads no command in an empty query",
			query: "",
		},
		{
			name:     "lists every key of the database of the connection for SHOW KEYS",
			query:    "SHOW KEYS",
			want:     [][]string{{"SHOW", "KEYS"}},
			wantShow: []*showKeys{keys("*", -1)},
		},
		{
			name:     "lists the keys of a pattern, in whatever case SHOW KEYS is written",
			query:    "show keys user:*",
			want:     [][]string{{"show", "keys", "user:*"}},
			wantShow: []*showKeys{keys("user:*", -1)},
		},
		{
			name:     "lists the keys of a pattern in quotes",
			query:    `SHOW KEYS "my key:*"`,
			want:     [][]string{{"SHOW", "KEYS", "my key:*"}},
			wantShow: []*showKeys{keys("my key:*", -1)},
		},
		{
			name:     "lists the keys of a database",
			query:    "SHOW KEYS IN 2",
			want:     [][]string{{"SHOW", "KEYS", "IN", "2"}},
			wantShow: []*showKeys{keys("*", 2)},
		},
		{
			name:     "lists the keys of a pattern in a database",
			query:    "SHOW KEYS user:* IN 3",
			want:     [][]string{{"SHOW", "KEYS", "user:*", "IN", "3"}},
			wantShow: []*showKeys{keys("user:*", 3)},
		},
		{
			name:     "takes a database by its name, in either case",
			query:    "SHOW KEYS * in DB1",
			want:     [][]string{{"SHOW", "KEYS", "*", "in", "DB1"}},
			wantShow: []*showKeys{keys("*", 1)},
		},
		{
			name:     "reads SHOW KEYS beside other commands",
			query:    "PING\nSHOW KEYS a*\nGET a",
			want:     [][]string{{"PING"}, {"SHOW", "KEYS", "a*"}, {"GET", "a"}},
			wantShow: []*showKeys{nil, keys("a*", -1), nil},
		},
		{
			name:  "sends a command that only starts as SHOW KEYS to the server",
			query: "SHOW",
			want:  [][]string{{"SHOW"}},
		},
		{
			name:    "refuses a database that is no number",
			query:   "SHOW KEYS * IN main",
			wantErr: `"main" is not the number of a database`,
		},
		{
			name:    "refuses a database below zero",
			query:   "SHOW KEYS * IN -1",
			wantErr: `"-1" is not the number of a database`,
		},
		{
			name:    "refuses IN with no database after it",
			query:   "SHOW KEYS * IN",
			wantErr: "write it as SHOW KEYS [pattern] [IN database]",
		},
		{
			name:    "refuses SHOW KEYS with too many words",
			query:   "SHOW KEYS a b",
			wantErr: "write it as SHOW KEYS [pattern] [IN database]",
		},
		{
			name:    "names the line of a quote left open",
			query:   "PING\nSET k \"open",
			wantErr: `SET k "open: a quote is not closed`,
		},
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
			wantShow := tt.wantShow
			if wantShow == nil && tt.want != nil {
				wantShow = make([]*showKeys, len(tt.want))
			}
			if !reflect.DeepEqual(show, wantShow) {
				t.Errorf("show keys differ for %q", tt.query)
			}
		})
	}
}

// What is quoted is read back by words as the one word it was, and a string is quoted as a name is: every case checks both.
func TestQuoting(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "wraps a plain key in double quotes", in: "user:*", want: `"user:*"`},
		{name: "keeps a space inside the quotes", in: "my key", want: `"my key"`},
		{name: "escapes a double quote", in: `a"b`, want: `"a\"b"`},
		{name: "escapes a backslash", in: `a\b`, want: `"a\\b"`},
		{name: "escapes the ends of lines", in: "a\nb\rc", want: `"a\nb\rc"`},
		{name: "leaves a single quote as it is", in: "it's", want: `"it's"`},
		{name: "keeps a semicolon at the end inside the quotes", in: "a;", want: `"a;"`},
		{name: "writes an empty key as two double quotes", in: "", want: `""`},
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

func TestBrowsingKeys(t *testing.T) {
	tests := []struct {
		name          string
		schema, table string
		want          string
		// The query is read back as these keys.
		wantPattern string
		wantDB      int
	}{
		{
			name:        "asks for every key of a database",
			schema:      "db0",
			table:       "*",
			want:        `SHOW KEYS "*" IN 0`,
			wantPattern: "*",
		},
		{
			name:        "asks for the keys that start alike",
			schema:      "db3",
			table:       "user:*",
			want:        `SHOW KEYS "user:*" IN 3`,
			wantPattern: "user:*",
			wantDB:      3,
		},
		{
			name:        "quotes a start with a space and a quote",
			schema:      "db1",
			table:       `my "k":*`,
			want:        `SHOW KEYS "my \"k\":*" IN 1`,
			wantPattern: `my "k":*`,
			wantDB:      1,
		},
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
		{name: "the port is 6379 when the connection sets none", got: d.DefaultPort(), want: 6379},
		{name: "the database is db0 when the connection names none", got: d.DefaultSchema(""), want: "db0"},
		{name: "the database a connection names by its number is db and that number", got: d.DefaultSchema("3"), want: "db3"},
		{name: "a row of defaults has no statement", got: d.InsertDefaults("x"), want: ""},
		{name: "a parameter has no placeholder", got: d.Placeholder(1), want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Errorf("got %v, want %v", tt.got, tt.want)
			}
		})
	}
}

func TestDatabaseNames(t *testing.T) {
	tests := []struct {
		name   string
		schema string
		want   int
		// refused is set for a name that is not one of a database.
		refused bool
	}{
		{name: "db0 is the database 0", schema: "db0"},
		{name: "db15 is the database 15", schema: "db15", want: 15},
		{name: "refuses db with no number", schema: "db", refused: true},
		{name: "refuses a number with no db", schema: "0", refused: true},
		{name: "refuses a number below zero", schema: "db-1", refused: true},
		{name: "refuses db with a letter", schema: "dbx", refused: true},
		{name: "refuses DB in upper case", schema: "DB1", refused: true},
		{name: "refuses an empty name", schema: "", refused: true},
		{name: "refuses a name of another kind of database", schema: "main", refused: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := dbNumber(tt.schema)
			if got != tt.want || (err != nil) != tt.refused {
				t.Errorf("got %d, %v, want %d, refused %v", got, err, tt.want, tt.refused)
			}
			if err != nil && !strings.Contains(err.Error(), "which are named db0, db1") {
				t.Errorf("the error does not say how they are named: %v", err)
			}
		})
	}
}

func TestKeysInPatterns(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "leaves a plain key as it is", in: "user:1", want: "user:1"},
		{name: "escapes a star", in: "a*b", want: `a\*b`},
		{name: "escapes a question mark", in: "a?b", want: `a\?b`},
		{name: "escapes brackets", in: "a[1]", want: `a\[1\]`},
		{name: "escapes a backslash", in: `a\b`, want: `a\\b`},
		{name: "escapes every one of them side by side", in: `\*?[]`, want: `\\\*\?\[\]`},
		{name: "leaves an empty key empty", in: "", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := globEscape(tt.in); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestReplyText(t *testing.T) {
	tests := []struct {
		name  string
		reply any
		want  driver.Value
	}{
		{name: "shows nothing as NULL", reply: nil, want: driver.Value{Null: true}},
		{name: "shows a string as it is", reply: []byte("hello"), want: driver.Value{Text: "hello"}},
		{name: "shows an empty string as empty, not as NULL", reply: []byte(""), want: driver.Value{Text: ""}},
		{name: "keeps the lines and tabs of a string", reply: []byte("a\nb\tc"), want: driver.Value{Text: "a\nb\tc"}},
		{name: "shows bytes that are no text in hex", reply: []byte{0xff, 0x00, 0x10}, want: driver.Value{Text: "0xff0010"}},
		{name: "shows text with a control character in hex", reply: []byte("a\x01b"), want: driver.Value{Text: "0x610162"}},
		{name: "shows a status by its word", reply: status("OK"), want: driver.Value{Text: "OK"}},
		{name: "shows an integer with its sign", reply: int64(-42), want: driver.Value{Text: "-42"}},
		{name: "shows a float with its fraction", reply: 1.5, want: driver.Value{Text: "1.5"}},
		{name: "shows a whole float without a fraction", reply: float64(3), want: driver.Value{Text: "3"}},
		{name: "shows true as the word", reply: true, want: driver.Value{Text: "true"}},
		{name: "shows an error among other replies by what it says", reply: &serverError{"ERR no such key"}, want: driver.Value{Text: "ERR no such key"}},
		{name: "shows a list as JSON", reply: []any{[]byte("a"), int64(1), nil}, want: driver.Value{Text: `["a", 1, null]`}},
		{name: "shows a list in a list as JSON", reply: []any{[]any{[]byte("a")}, []any{}}, want: driver.Value{Text: `[["a"], []]`}},
		{name: "shows fields and values as an object of JSON", reply: pairs{{[]byte("name"), []byte("Ann")}, {[]byte("age"), int64(30)}}, want: driver.Value{Text: `{"name": "Ann", "age": 30}`}},
		{name: "escapes a string in a list as JSON does", reply: []any{[]byte(`say "hi"`)}, want: driver.Value{Text: `["say \"hi\""]`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := text(tt.reply); got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestReplyRows(t *testing.T) {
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
		wantCols []string
		wantRows [][]driver.Value
		// wantCommand is what the result says beside its rows, and "" for nothing.
		wantCommand string
	}{
		{
			name:        "a status has no rows and is said as it is",
			cmd:         "set",
			reply:       status("OK"),
			wantCommand: "OK",
		},
		{
			name:     "a string is one row",
			cmd:      "get",
			reply:    b("Ann"),
			wantCols: []string{"value"},
			wantRows: [][]driver.Value{row("Ann")},
		},
		{
			name:     "nothing is one row of NULL",
			cmd:      "get",
			reply:    nil,
			wantCols: []string{"value"},
			wantRows: [][]driver.Value{{{Null: true}}},
		},
		{
			name:     "a number is one row",
			cmd:      "incr",
			reply:    int64(5),
			wantCols: []string{"value"},
			wantRows: [][]driver.Value{row("5")},
		},
		{
			name:     "a list is a row to an item",
			cmd:      "lrange",
			reply:    []any{b("a"), b("b")},
			wantCols: []string{"value"},
			wantRows: [][]driver.Value{row("a"), row("b")},
		},
		{
			name:     "an empty list is a column and no rows",
			cmd:      "lrange",
			reply:    []any{},
			wantCols: []string{"value"},
		},
		{
			name:     "fields and values are a row to a field",
			cmd:      "hgetall",
			reply:    pairs{{b("name"), b("Ann")}, {b("age"), b("30")}},
			wantCols: []string{"field", "value"},
			wantRows: [][]driver.Value{row("name", "Ann"), row("age", "30")},
		},
		{
			name:     "members with their scores are a row to a member",
			cmd:      "zrange",
			reply:    []any{[]any{b("a"), 1.5}, []any{b("b"), float64(2)}},
			wantCols: []string{"member", "score"},
			wantRows: [][]driver.Value{row("a", "1.5"), row("b", "2")},
		},
		{
			name:     "entries of a stream are a row to an entry",
			cmd:      "xrange",
			reply:    []any{[]any{b("1-0"), []any{b("k"), b("v")}}},
			wantCols: []string{"id", "fields"},
			wantRows: [][]driver.Value{row("1-0", `["k", "v"]`)},
		},
		{
			name:     "lists of three are columns under numbers",
			cmd:      "geopos",
			reply:    []any{[]any{b("a"), b("b"), b("c")}},
			wantCols: []string{"1", "2", "3"},
			wantRows: [][]driver.Value{row("a", "b", "c")},
		},
		{
			name:     "lists of unlike lengths are values of one column",
			cmd:      "x",
			reply:    []any{[]any{b("a"), b("b")}, []any{b("c"), b("d"), b("e")}},
			wantCols: []string{"value"},
			wantRows: [][]driver.Value{row(`["a", "b"]`), row(`["c", "d", "e"]`)},
		},
		{
			name:        "a scan says where to go on from",
			cmd:         "scan",
			reply:       []any{b("17"), []any{b("a"), b("b")}},
			wantCols:    []string{"value"},
			wantRows:    [][]driver.Value{row("a"), row("b")},
			wantCommand: "cursor 17",
		},
		{
			name:        "a scan of a hash pairs what it found",
			cmd:         "hscan",
			reply:       []any{b("0"), []any{b("name"), b("Ann"), b("age"), b("30")}},
			wantCols:    []string{"field", "value"},
			wantRows:    [][]driver.Value{row("name", "Ann"), row("age", "30")},
			wantCommand: "cursor 0",
		},
		{
			name:        "a scan of a sorted set pairs what it found",
			cmd:         "zscan",
			reply:       []any{b("0"), []any{b("a"), b("1")}},
			wantCols:    []string{"field", "value"},
			wantRows:    [][]driver.Value{row("a", "1")},
			wantCommand: "cursor 0",
		},
		{
			name:     "a list of two that is no scan is two rows",
			cmd:      "lrange",
			reply:    []any{b("17"), []any{b("a")}},
			wantCols: []string{"value"},
			wantRows: [][]driver.Value{row("17"), row(`["a"]`)},
		},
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

	t.Run("the column of one value", func(t *testing.T) {
		tests := []struct {
			name  string
			reply any
			// want is text when not set.
			want driver.ColumnKind
		}{
			{name: "is a number for an integer", reply: int64(1), want: driver.KindNumber},
			{name: "is a number for a float", reply: 1.5, want: driver.KindNumber},
			{name: "is a boolean for a boolean", reply: true, want: driver.KindBool},
			{name: "is text for a string, even one of digits", reply: []byte("1")},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if cols, _, _ := shape("x", tt.reply); len(cols) != 1 || cols[0].Kind != tt.want {
					t.Errorf("got %+v, want kind %d", cols, tt.want)
				}
			})
		}
	})
}

func TestReplyColumns(t *testing.T) {
	two := []any{1, 2}
	tests := []struct {
		name string
		list []any
		// want is how many columns the list is shown in, and 0 for one column of values.
		want int
	}{
		{name: "pairs make two columns", list: []any{two, two}, want: 2},
		{name: "lists of eight make eight columns", list: []any{make([]any, 8)}, want: 8},
		{name: "lists of nine are too wide for columns", list: []any{make([]any, 9)}},
		{name: "lists of one make no columns", list: []any{[]any{1}}},
		{name: "lists of unlike lengths make no columns", list: []any{two, []any{1, 2, 3}}},
		{name: "a value among the lists makes no columns", list: []any{two, "x"}},
		{name: "a list of no items makes no columns", list: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tuples(tt.list); got != tt.want {
				t.Errorf("got %d, want %d", got, tt.want)
			}
		})
	}
}

func TestInspectingKeys(t *testing.T) {
	tests := []struct {
		name string
		kind string
		// wantLength is the command that asks how much the key holds.
		wantLength string
		// wantPreview is how the command that asks for the start of the key begins.
		wantPreview string
	}{
		{name: "a string is measured with STRLEN and read with GETRANGE", kind: "string", wantLength: "STRLEN k", wantPreview: "GETRANGE k 0"},
		{name: "a hash is measured with HLEN and read with HSCAN", kind: "hash", wantLength: "HLEN k", wantPreview: "HSCAN k 0 COUNT"},
		{name: "a list is measured with LLEN and read with LRANGE", kind: "list", wantLength: "LLEN k", wantPreview: "LRANGE k 0"},
		{name: "a set is measured with SCARD and read with SSCAN", kind: "set", wantLength: "SCARD k", wantPreview: "SSCAN k 0 COUNT"},
		{name: "a sorted set is measured with ZCARD and read with ZRANGE", kind: "zset", wantLength: "ZCARD k", wantPreview: "ZRANGE k 0"},
		{name: "a stream is measured with XLEN and read from its last five entries", kind: "stream", wantLength: "XLEN k", wantPreview: "XREVRANGE k + - COUNT 5"},
		{name: "a type of a module is only asked for its type", kind: "a type of a module", wantLength: "TYPE k", wantPreview: "TYPE k"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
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

func TestKeyPreviews(t *testing.T) {
	b := func(s string) []byte { return []byte(s) }
	tests := []struct {
		name string
		kind string
		// length is how much the key holds, of which reply is the start.
		length int64
		reply  any
		want   string
	}{
		{
			name:   "shows a string as it is",
			kind:   "string",
			length: 5,
			reply:  b("hello"),
			want:   "hello",
		},
		{
			name:   "says how many bytes more a string cut short has",
			kind:   "string",
			length: 105,
			reply:  b("hello"),
			want:   "hello… (100 bytes more)",
		},
		{
			name:   "shows a string that is no text in hex",
			kind:   "string",
			length: 2,
			reply:  []byte{0xff, 0x00},
			want:   "0xff00",
		},
		{
			name:   "shows a list as JSON",
			kind:   "list",
			length: 2,
			reply:  []any{b("a"), b("b")},
			want:   `["a", "b"]`,
		},
		{
			name:   "says how many items more a list has",
			kind:   "list",
			length: 12,
			reply:  []any{b("a"), b("b")},
			want:   `["a", "b", "… 10 more"]`,
		},
		{
			name:  "shows an empty list as empty",
			kind:  "list",
			reply: []any{},
			want:  `[]`,
		},
		{
			name:   "shows a set as a scan answers it",
			kind:   "set",
			length: 2,
			reply:  []any{b("0"), []any{b("a"), b("b")}},
			want:   `["a", "b"]`,
		},
		{
			name:   "shows a hash as a scan answers it",
			kind:   "hash",
			length: 2,
			reply:  []any{b("0"), []any{b("name"), b("Ann"), b("age"), b("30")}},
			want:   `{"name": "Ann", "age": "30"}`,
		},
		{
			name:   "says how many fields more a hash has",
			kind:   "hash",
			length: 5,
			reply:  []any{b("0"), []any{b("name"), b("Ann")}},
			want:   `{"name": "Ann", "…": "4 more"}`,
		},
		{
			name:   "shows a sorted set answered as pairs",
			kind:   "zset",
			length: 2,
			reply:  []any{[]any{b("a"), 1.5}, []any{b("b"), float64(2)}},
			want:   `{"a": 1.5, "b": 2}`,
		},
		{
			name:   "shows a sorted set answered one after the other",
			kind:   "zset",
			length: 2,
			reply:  []any{b("a"), b("1.5"), b("b"), b("2")},
			want:   `{"a": 1.5, "b": 2}`,
		},
		{
			name:   "shows a stream by its entries",
			kind:   "stream",
			length: 1,
			reply:  []any{[]any{b("1-0"), []any{b("k"), b("v")}}},
			want:   `{"1-0": {"k": "v"}}`,
		},
		{
			name:   "says how many entries more a stream has",
			kind:   "stream",
			length: 9,
			reply:  []any{[]any{b("1-0"), []any{b("k"), b("v")}}},
			want:   `{"1-0": {"k": "v"}, "…": "8 more"}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := preview(tt.kind, tt.length, tt.reply); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestReplies(t *testing.T) {
	tests := []struct {
		name string
		// wire is what the server sends.
		wire string
		want any
		// wantErr is a part of what the error says, and "" for none.
		wantErr string
	}{
		{name: "reads a status", wire: "+OK\r\n", want: status("OK")},
		{name: "reads an error as a reply", wire: "-ERR unknown command\r\n", want: &serverError{"ERR unknown command"}},
		{name: "reads an integer", wire: ":42\r\n", want: int64(42)},
		{name: "reads a negative integer", wire: ":-7\r\n", want: int64(-7)},
		{name: "reads a float", wire: ",1.5\r\n", want: 1.5},
		{name: "reads true", wire: "#t\r\n", want: true},
		{name: "reads false", wire: "#f\r\n", want: false},
		{name: "reads nothing", wire: "_\r\n", want: nil},
		{name: "reads a number too large for an integer as its digits", wire: "(12345678901234567890123\r\n", want: []byte("12345678901234567890123")},
		{name: "reads a string", wire: "$5\r\nhello\r\n", want: []byte("hello")},
		{name: "reads an empty string", wire: "$0\r\n\r\n", want: []byte("")},
		{name: "reads a string that holds the end of a line", wire: "$7\r\na\r\nb\r\nc\r\n", want: []byte("a\r\nb\r\nc")},
		{name: "reads no string as nothing", wire: "$-1\r\n", want: nil},
		{name: "reads a text that says what it is without that", wire: "=8\r\ntxt:abcd\r\n", want: []byte("abcd")},
		{name: "reads an error with a length", wire: "!9\r\nERR oops!\r\n", want: &serverError{"ERR oops!"}},
		{name: "reads a list", wire: "*2\r\n$1\r\na\r\n:1\r\n", want: []any{[]byte("a"), int64(1)}},
		{name: "reads an empty list", wire: "*0\r\n", want: []any{}},
		{name: "reads no list as nothing", wire: "*-1\r\n", want: nil},
		{name: "reads a list in a list", wire: "*1\r\n*2\r\n+a\r\n+b\r\n", want: []any{[]any{status("a"), status("b")}}},
		{name: "reads a set as a list", wire: "~2\r\n+a\r\n+b\r\n", want: []any{status("a"), status("b")}},
		{name: "reads fields and values in their order", wire: "%2\r\n+name\r\n$3\r\nAnn\r\n+age\r\n:30\r\n", want: pairs{{status("name"), []byte("Ann")}, {status("age"), int64(30)}}},
		{name: "passes over what the server sends unasked", wire: ">2\r\n+invalidate\r\n+k\r\n+OK\r\n", want: status("OK")},
		{name: "passes over attributes before a reply", wire: "|1\r\n+ttl\r\n:10\r\n$1\r\na\r\n", want: []byte("a")},
		{name: "refuses an empty line", wire: "\r\n", wantErr: "the server sent an empty reply"},
		{name: "refuses a kind this program does not know", wire: "@x\r\n", wantErr: `a reply of an unknown kind '@'`},
		{name: "refuses a length that is no number", wire: "$abc\r\n", wantErr: "invalid syntax"},
		{name: "fails on a string cut short", wire: "$5\r\nhel", wantErr: "EOF"},
		{name: "fails on a list cut short", wire: "*2\r\n+a\r\n", wantErr: "EOF"},
		{name: "fails when the server sends nothing at all", wire: "", wantErr: "EOF"},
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

	t.Run("reads several replies one after the other", func(t *testing.T) {
		c := &client{r: bufio.NewReader(strings.NewReader("+OK\r\n:1\r\n$1\r\na\r\n"))}
		for i, want := range []any{status("OK"), int64(1), []byte("a")} {
			if got, err := c.read(); err != nil || !reflect.DeepEqual(got, want) {
				t.Errorf("reply %d: got %#v, %v, want %#v", i, got, err, want)
			}
		}
	})
}

func TestOrdering(t *testing.T) {
	t.Run("is never asked of the server, which hands out keys in the order it scans them", func(t *testing.T) {
		if got, ok := (Driver{}).OrderBy("", "key", false); ok || got != "" {
			t.Errorf("got %q, %v", got, ok)
		}
	})
}

func TestStatements(t *testing.T) {
	tests := []struct {
		name string
		text string
		want []string
	}{
		{
			name: "are the commands of a text, one to a line",
			text: "GET user:1\nDEL user:1",
			want: []string{"GET user:1", "DEL user:1"},
		},
		{
			name: "leave out the semicolon that ends a command",
			text: "GET user:1;\nDEL user:1 ;",
			want: []string{"GET user:1", "DEL user:1"},
		},
		{
			name: "leave out the space around a command",
			text: "  GET user:1  \r\n\tDEL user:1",
			want: []string{"GET user:1", "DEL user:1"},
		},
		{
			name: "pass over empty lines and comments",
			text: "# the first user\n\nGET user:1\n-- and no more\n",
			want: []string{"GET user:1"},
		},
		{
			name: "are found after a comment and an empty line between two",
			text: "GET user:1\n# then\n\nDEL user:1",
			want: []string{"GET user:1", "DEL user:1"},
		},
		{
			name: "are found after a line in another script",
			text: "SET 名前 山田\nGET 名前",
			want: []string{"SET 名前 山田", "GET 名前"},
		},
		{
			name: "keep a semicolon inside a line in its command",
			text: "SET note a;b",
			want: []string{"SET note a;b"},
		},
		{
			name: "are none in an empty text",
		},
		{
			name: "are none in a text of only a semicolon",
			text: " ; ",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for _, s := range (Driver{}).Statements(tt.text) {
				got = append(got, tt.text[s.Start:s.End])
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("got %q want %q", got, tt.want)
			}
		})
	}
}

func TestReadingAPageAtATime(t *testing.T) {
	tests := []struct {
		name string
		text string
		// want is set for a text whose rows are read a page at a time.
		want bool
	}{
		{name: "reads the keys of SHOW KEYS", text: "SHOW KEYS", want: true},
		{name: "reads the keys of a pattern in a database", text: "show keys user:* IN 1;", want: true},
		{name: "refuses a command sent to the server", text: "GET user:1"},
		{name: "refuses SELECT, which changes the database and reads nothing", text: "SELECT 1"},
		{name: "refuses SHOW KEYS with a command after it", text: "SHOW KEYS\nGET user:1"},
		{name: "refuses SHOW KEYS with a quote left open", text: `SHOW KEYS "user`},
		{name: "refuses SHOW KEYS of a database that is no number", text: "SHOW KEYS user:* IN abc"},
		{name: "reads the keys of SHOW KEYS after a comment", text: "# every key\nSHOW KEYS", want: true},
		{name: "refuses an empty text"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := (Driver{}).Reads(tt.text); got != tt.want {
				t.Errorf("got %v want %v", got, tt.want)
			}
		})
	}
}
