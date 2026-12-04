// Package redis implements driver.Driver for Redis, which has neither tables nor SQL.
//
// What the app knows as a schema is one of the server's numbered databases, db0 and up, and what it knows as a table
// is the keys that start the same way, up to their first colon, as "user:*" is those of user:1 and user:2:name.
// A query is commands as redis-cli takes them, one to a line, and SHOW KEYS, which is of this package's own making.
package redis

import (
	"cmp"
	"context"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/v420v/pixelrow/internal/driver"
)

type Driver struct{}

var _ driver.Driver = Driver{}

func (Driver) Open(ctx context.Context, cfg driver.Config) (driver.Conn, error) {
	if cfg.Host == "" {
		return nil, errors.New("a Redis connection needs host, the server of its database")
	}
	port := cfg.Port
	if port == 0 {
		port = Driver{}.DefaultPort()
	}
	c := &conn{
		ep:       endpoint{address: net.JoinHostPort(cfg.Host, strconv.Itoa(port)), user: cfg.User, password: cfg.Password},
		readOnly: cfg.ReadOnly,
		refused:  map[string]string{},
	}
	if cfg.Database != "" {
		db, err := strconv.Atoi(cfg.Database)
		if err != nil || db < 0 {
			return nil, fmt.Errorf("database %q is not the number of a Redis database, such as \"0\"", cfg.Database)
		}
		c.db = db
	}
	for key, value := range cfg.Options {
		if key != "tls" {
			return nil, fmt.Errorf("options.%s is not an option of a Redis connection: it takes tls", key)
		}
		switch strings.ToLower(value) {
		case "true", "1":
			c.ep.tls = &tls.Config{ServerName: cmp.Or(cfg.ServerName, cfg.Host)}
		case "skip-verify":
			c.ep.tls = &tls.Config{InsecureSkipVerify: true}
		case "false", "0":
		default:
			return nil, fmt.Errorf("options.tls is %q: it takes true, skip-verify or false", value)
		}
	}
	if _, err := c.client(ctx); err != nil {
		return nil, err
	}
	return c, nil
}

func (Driver) DefaultPort() int { return 6379 }

func (Driver) DefaultSchema(database string) string { return "db" + cmp.Or(database, "0") }

// QuoteIdent writes name as one word of a command.
func (Driver) QuoteIdent(name string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`).Replace(name) + `"`
}

func (d Driver) QuoteString(s string) string { return d.QuoteIdent(s) }

func (Driver) SelectAll(schema, table string) string {
	return "SHOW KEYS " + Driver{}.QuoteIdent(table) + " IN " + strings.TrimPrefix(schema, "db")
}

// Rows are not edited, so neither of these is asked for.
func (Driver) InsertDefaults(string) string { return "" }

func (Driver) Placeholder(int) string { return "" }

// Statements returns the commands of text, which are one to a line as parse reads them, without the semicolon that may end each.
func (Driver) Statements(text string) []driver.Span {
	var out []driver.Span
	start := 0
	for line := range strings.Lines(text) {
		command := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(line), ";"))
		if command != "" && !comment(command) {
			at := start + strings.Index(line, command)
			out = append(out, driver.Span{Start: at, End: at + len(command)})
		}
		start += len(line)
	}
	return out
}

// comment reports whether a line, without the space around it, is one parse passes over.
func comment(line string) bool {
	return strings.HasPrefix(line, "#") || strings.HasPrefix(line, "--")
}

// Reads reports whether text is SHOW KEYS alone, whose keys the server hands out a page at a time.
func (Driver) Reads(text string) bool {
	commands, show, err := parse(text)
	return err == nil && len(commands) == 1 && show[0] != nil
}

// The keys of SHOW KEYS come in the order the server scans them, and no other can be asked for.
func (Driver) OrderBy(string, string, bool) (string, bool) { return "", false }

type conn struct {
	ep       endpoint
	readOnly bool
	// c is nil after the connection was lost, or given up on to cancel a command, until the next command opens one.
	c *client
	// db is the database commands run in, which a new connection is put back to.
	db int
	// refused holds, for a read-only connection, why each command asked about so far is refused, or "" when it is not.
	refused map[string]string
}

func (c *conn) client(ctx context.Context) (*client, error) {
	if c.c != nil {
		return c.c, nil
	}
	cl, err := dial(ctx, c.ep)
	if err != nil {
		return nil, wrapErr(err)
	}
	if c.db != 0 {
		reply, err := cl.do(ctx, "SELECT", strconv.Itoa(c.db))
		if err == nil {
			err = asError(reply)
		}
		if err != nil {
			cl.close()
			return nil, wrapErr(err)
		}
	}
	c.c = cl
	return cl, nil
}

// pipeline runs the commands on the connection, opening it first if needed. An error of the server is a reply, not an error.
func (c *conn) pipeline(ctx context.Context, commands [][]string) ([]any, error) {
	cl, err := c.client(ctx)
	if err != nil {
		return nil, err
	}
	replies, err := cl.pipeline(ctx, commands)
	if err != nil {
		cl.close()
		c.c = nil
		return nil, wrapErr(err)
	}
	return replies, nil
}

// do runs one command, and returns an error of the server as an error.
func (c *conn) do(ctx context.Context, args ...string) (any, error) {
	replies, err := c.pipeline(ctx, [][]string{args})
	if err != nil {
		return nil, err
	}
	return replies[0], wrapErr(asError(replies[0]))
}

func wrapErr(err error) error {
	if se, ok := errors.AsType[*serverError](err); ok {
		// The first word of an error is its kind, as in "WRONGTYPE Operation against a key…".
		code, _, _ := strings.Cut(se.message, " ")
		message := se.message
		// What the server says of a missing password is about the command this program greets it with.
		if code == "NOAUTH" {
			message = "NOAUTH The server asks for a password, and the connection has none"
		}
		return &driver.Error{Code: code, Message: message}
	}
	return err
}

func (c *conn) Ping(ctx context.Context) error {
	_, err := c.do(ctx, "PING")
	return err
}

func (c *conn) Close() error {
	if c.c == nil {
		return nil
	}
	err := c.c.close()
	c.c = nil
	return err
}

func (c *conn) Databases(ctx context.Context) ([]string, error) { return c.Schemas(ctx) }

// Schemas returns the databases that hold a key, with the one the connection is in. A server has 16 unless set up
// otherwise, and listing them all would be a list of empty ones.
func (c *conn) Schemas(ctx context.Context) ([]string, error) {
	reply, err := c.do(ctx, "INFO", "keyspace")
	if err != nil {
		return nil, err
	}
	numbers := []int{0, c.db}
	info, _ := reply.([]byte)
	for line := range strings.Lines(string(info)) {
		name, _, found := strings.Cut(line, ":")
		if n, err := strconv.Atoi(strings.TrimPrefix(name, "db")); found && err == nil && strings.HasPrefix(name, "db") {
			numbers = append(numbers, n)
		}
	}
	slices.Sort(numbers)
	numbers = slices.Compact(numbers)
	names := make([]string, len(numbers))
	for i, n := range numbers {
		names[i] = "db" + strconv.Itoa(n)
	}
	return names, nil
}

func dbNumber(schema string) (int, error) {
	n, err := strconv.Atoi(strings.TrimPrefix(schema, "db"))
	if err != nil || n < 0 || !strings.HasPrefix(schema, "db") {
		return 0, fmt.Errorf("%q is not a Redis database, which are named db0, db1, …", schema)
	}
	return n, nil
}

// in runs fn with the connection in the database schema, and puts it back in its own.
func (c *conn) in(ctx context.Context, schema string, fn func() error) error {
	n, err := dbNumber(schema)
	if err != nil {
		return err
	}
	if n == c.db {
		return fn()
	}
	if _, err := c.do(ctx, "SELECT", strconv.Itoa(n)); err != nil {
		return err
	}
	err = fn()
	// A connection lost on the way is opened in its own database by itself.
	if c.c != nil {
		if _, back := c.do(context.WithoutCancel(ctx), "SELECT", strconv.Itoa(c.db)); back != nil && err == nil {
			err = back
		}
	}
	return err
}

// scanLimit is how many keys are looked at to find how keys start. A database of more shows the starts found among these.
const scanLimit = 200_000

// Tables returns "*", which is every key, and then one name for each way keys start, as "user:*".
func (c *conn) Tables(ctx context.Context, schema string) ([]driver.Table, error) {
	starts := map[string]bool{}
	err := c.in(ctx, schema, func() error {
		cursor, seen := "0", 0
		for {
			reply, err := c.do(ctx, "SCAN", cursor, "COUNT", "1000")
			if err != nil {
				return err
			}
			page, _ := reply.([]any)
			if len(page) != 2 {
				return errors.New("SCAN answered with something other than a cursor and keys")
			}
			keys, _ := page[1].([]any)
			for _, key := range keys {
				name, _ := key.([]byte)
				if start, _, found := strings.Cut(string(name), ":"); found && start != "" && printable(start) {
					starts[start] = true
				}
			}
			seen += len(keys)
			cursor = text(page[0]).Text
			if cursor == "0" || seen >= scanLimit {
				return nil
			}
		}
	})
	if err != nil {
		return nil, err
	}
	tables := []driver.Table{{Name: "*"}}
	for _, start := range slices.Sorted(mapKeys(starts)) {
		tables = append(tables, driver.Table{Name: globEscape(start) + ":*"})
	}
	return tables, nil
}

func mapKeys(m map[string]bool) func(yield func(string) bool) {
	return func(yield func(string) bool) {
		for key := range m {
			if !yield(key) {
				return
			}
		}
	}
}

// globEscape writes s so that a pattern of keys takes each of its characters as itself.
func globEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`, `[`, `\[`, `]`, `\]`).Replace(s)
}

// keyColumns are the columns of SHOW KEYS.
var keyColumns = []driver.Column{
	{Name: "key", Type: "key"},
	{Name: "type", Type: "type"},
	{Name: "ttl", Type: "seconds", Kind: driver.KindNumber},
	{Name: "length", Type: "integer", Kind: driver.KindNumber},
	{Name: "value", Type: "preview"},
}

// Describe gives the columns keys are shown with, whatever the table: Redis keeps no structure to describe.
func (c *conn) Describe(ctx context.Context, schema, table string) (*driver.TableInfo, error) {
	info := &driver.TableInfo{}
	for _, col := range keyColumns {
		info.Columns = append(info.Columns, driver.ColumnInfo{
			Name: col.Name, Type: col.Type, Nullable: col.Name == "ttl" || col.Name == "length", Default: driver.Value{Null: true},
		})
	}
	return info, nil
}

func (c *conn) References(context.Context, string, string) ([]driver.Reference, error) {
	return nil, nil
}

func (c *conn) Diagram(context.Context, string) (*driver.SchemaDiagram, error) {
	return &driver.SchemaDiagram{}, nil
}

func (c *conn) Catalog(context.Context, string) ([]driver.CatalogTable, error) { return nil, nil }

func (c *conn) Exec(context.Context, string, ...driver.Value) (int64, error) {
	return 0, errors.New("the keys of Redis are changed with its commands, such as SET and HSET, not in the grid")
}

// showKeys is what SHOW KEYS asks for.
type showKeys struct {
	pattern string
	// db is the database to move to first, or -1 to stay.
	db int
}

// parse splits a query into its commands, one to a line. show[i] is set where line i is SHOW KEYS.
func parse(query string) (commands [][]string, show []*showKeys, err error) {
	for line := range strings.Lines(query) {
		// A semicolon may end a command, as it ends a statement of SQL. A value that ends in one has to be quoted.
		line = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(line), ";"))
		if line == "" || comment(line) {
			continue
		}
		args, err := words(line)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", line, err)
		}
		var keys *showKeys
		if len(args) >= 2 && strings.EqualFold(args[0], "SHOW") && strings.EqualFold(args[1], "KEYS") {
			keys = &showKeys{pattern: "*", db: -1}
			rest := args[2:]
			if len(rest) > 0 && !strings.EqualFold(rest[0], "IN") {
				keys.pattern, rest = rest[0], rest[1:]
			}
			if len(rest) == 2 && strings.EqualFold(rest[0], "IN") {
				if keys.db, err = strconv.Atoi(strings.TrimPrefix(strings.ToLower(rest[1]), "db")); err != nil || keys.db < 0 {
					return nil, nil, fmt.Errorf("%s: %q is not the number of a database", line, rest[1])
				}
			} else if len(rest) != 0 {
				return nil, nil, fmt.Errorf("%s: write it as SHOW KEYS [pattern] [IN database]", line)
			}
		}
		commands, show = append(commands, args), append(show, keys)
	}
	return commands, show, nil
}

// words splits a line as redis-cli does: at spaces, with "…" holding escapes such as \n and \x00, and '…' holding none but \'.
func words(line string) ([]string, error) {
	var args []string
	for i := 0; i < len(line); {
		if line[i] == ' ' || line[i] == '\t' {
			i++
			continue
		}
		var b strings.Builder
		switch quote := line[i]; quote {
		case '"', '\'':
			i++
			closed := false
			for i < len(line) && !closed {
				switch ch := line[i]; {
				case ch == quote:
					closed = true
				case ch == '\\' && quote == '\'' && i+1 < len(line) && line[i+1] == '\'':
					b.WriteByte('\'')
					i++
				case ch == '\\' && quote == '"' && i+1 < len(line):
					i++
					switch esc := line[i]; esc {
					case 'n':
						b.WriteByte('\n')
					case 'r':
						b.WriteByte('\r')
					case 't':
						b.WriteByte('\t')
					case 'a':
						b.WriteByte('\a')
					case 'b':
						b.WriteByte('\b')
					case 'x':
						value, err := strconv.ParseUint(line[min(i+1, len(line)):min(i+3, len(line))], 16, 8)
						if err != nil {
							return nil, errors.New(`\x must be followed by two hex digits`)
						}
						b.WriteByte(byte(value))
						i += 2
					default:
						b.WriteByte(esc)
					}
				default:
					b.WriteByte(ch)
				}
				i++
			}
			if !closed {
				return nil, errors.New("a quote is not closed")
			}
			if i < len(line) && line[i] != ' ' && line[i] != '\t' {
				return nil, errors.New("a closing quote must be followed by a space")
			}
		default:
			for i < len(line) && line[i] != ' ' && line[i] != '\t' {
				b.WriteByte(line[i])
				i++
			}
		}
		args = append(args, b.String())
	}
	return args, nil
}

func (c *conn) Query(ctx context.Context, query string) (driver.Results, error) {
	commands, show, err := parse(query)
	r := &results{ctx: ctx, c: c, commands: commands, show: show, err: err}
	return r, nil
}

// results runs the commands of a query one at a time, each when the result before it has been read.
type results struct {
	ctx      context.Context
	c        *conn
	commands [][]string
	show     []*showKeys
	next     int

	cols []driver.Column
	// rows are those of the current result not handed out yet. scan, when set, has more to add to them.
	rows [][]driver.Value
	scan *keyScan
	row  []driver.Value
	// command is what a command that returned no rows answered, such as "OK".
	command  string
	finished bool
	closed   bool
	err      error
}

func (r *results) NextResultSet() bool {
	if r.closed || r.finished || r.err != nil {
		return false
	}
	r.cols, r.rows, r.row, r.scan, r.command = nil, nil, nil, nil, ""
	if r.next >= len(r.commands) {
		r.finished = true
		return false
	}
	args, show := r.commands[r.next], r.show[r.next]
	r.next++

	if show != nil {
		if show.db >= 0 && show.db != r.c.db {
			if _, r.err = r.c.do(r.ctx, "SELECT", strconv.Itoa(show.db)); r.err != nil {
				return false
			}
			r.c.db = show.db
		}
		r.cols, r.scan = keyColumns, &keyScan{c: r.c, pattern: show.pattern, cursor: "0"}
		return true
	}
	if r.c.readOnly {
		if r.err = r.c.refuse(r.ctx, args); r.err != nil {
			return false
		}
	}
	reply, err := r.c.do(r.ctx, args...)
	if err != nil {
		r.err = err
		return false
	}
	name := strings.ToLower(args[0])
	// A new connection is opened in the database the last one was left in.
	if name == "select" && len(args) == 2 {
		if n, err := strconv.Atoi(args[1]); err == nil {
			r.c.db = n
		}
	}
	r.cols, r.rows, r.command = shape(name, reply)
	return true
}

func (r *results) Next() bool {
	if r.closed || r.err != nil || r.cols == nil {
		return false
	}
	for len(r.rows) == 0 && r.scan != nil && !r.scan.done {
		if r.rows, r.err = r.scan.more(r.ctx); r.err != nil {
			return false
		}
	}
	if len(r.rows) == 0 {
		return false
	}
	r.row, r.rows = r.rows[0], r.rows[1:]
	return true
}

func (r *results) Columns() []driver.Column { return r.cols }
func (r *results) Row() []driver.Value      { return r.row }
func (r *results) Command() string          { return r.command }
func (r *results) RowsAffected() int64      { return 0 }
func (r *results) Err() error               { return r.err }

func (r *results) Close() error {
	r.closed = true
	// A command that was not reached does not fail by itself when the query is canceled.
	if r.err == nil && !r.finished && r.ctx.Err() != nil {
		r.err = r.ctx.Err()
	}
	return r.err
}

// shape turns the reply of the command named name into a result: rows under columns, or what it answered when it has none.
func shape(name string, reply any) (cols []driver.Column, rows [][]driver.Value, command string) {
	one := func(names ...string) []driver.Column {
		cols := make([]driver.Column, len(names))
		for i, name := range names {
			cols[i].Name = name
		}
		return cols
	}
	switch v := reply.(type) {
	case status:
		return nil, nil, string(v)
	case pairs:
		for _, p := range v {
			rows = append(rows, []driver.Value{text(p.key), text(p.value)})
		}
		return one("field", "value"), rows, ""
	case []any:
		// The commands that walk through keys answer with where to go on from, and then what they found.
		if inner, ok := scanned(name, v); ok {
			command = "cursor " + text(v[0]).Text
			if name == "hscan" || name == "zscan" {
				for i := 0; i+1 < len(inner); i += 2 {
					rows = append(rows, []driver.Value{text(inner[i]), text(inner[i+1])})
				}
				return one("field", "value"), rows, command
			}
			v = inner
		}
		// Rows of the same few values each are shown as columns, as the members of a sorted set with their scores are.
		if width := tuples(v); width > 0 {
			for _, item := range v {
				row := make([]driver.Value, width)
				for i, cell := range item.([]any) {
					row[i] = text(cell)
				}
				rows = append(rows, row)
			}
			names := make([]string, width)
			for i := range names {
				names[i] = strconv.Itoa(i + 1)
			}
			// The commands whose pairs are known for what they are say so.
			switch {
			case width == 2 && strings.HasPrefix(name, "z"):
				names = []string{"member", "score"}
			case width == 2 && (name == "xrange" || name == "xrevrange"):
				names = []string{"id", "fields"}
			}
			return one(names...), rows, command
		}
		for _, item := range v {
			rows = append(rows, []driver.Value{text(item)})
		}
		return one("value"), rows, command
	}
	cols = one("value")
	switch reply.(type) {
	case int64, float64:
		cols[0].Kind = driver.KindNumber
	case bool:
		cols[0].Kind = driver.KindBool
	}
	return cols, [][]driver.Value{{text(reply)}}, ""
}

func scanned(name string, reply []any) ([]any, bool) {
	switch name {
	case "scan", "hscan", "sscan", "zscan":
		if len(reply) == 2 {
			inner, ok := reply[1].([]any)
			return inner, ok
		}
	}
	return nil, false
}

// tuples returns how many values each item of list holds, when they are lists of the same few values, or 0.
func tuples(list []any) int {
	width := 0
	for _, item := range list {
		tuple, ok := item.([]any)
		if !ok || len(tuple) < 2 || len(tuple) > 8 || width != 0 && len(tuple) != width {
			return 0
		}
		width = len(tuple)
	}
	return width
}

// text writes a reply as one cell. What holds other replies is written as JSON.
func text(reply any) driver.Value {
	switch v := reply.(type) {
	case nil:
		return driver.Value{Null: true}
	case []byte:
		return driver.Value{Text: plain(v)}
	case status:
		return driver.Value{Text: string(v)}
	case int64:
		return driver.Value{Text: strconv.FormatInt(v, 10)}
	case float64:
		return driver.Value{Text: strconv.FormatFloat(v, 'g', -1, 64)}
	case bool:
		return driver.Value{Text: strconv.FormatBool(v)}
	case *serverError:
		return driver.Value{Text: v.message}
	}
	var b strings.Builder
	writeJSON(&b, reply)
	return driver.Value{Text: b.String()}
}

// plain writes a value as its text, or as 0x and hex digits when it is not text.
func plain(value []byte) string {
	if s := string(value); printable(s) {
		return s
	}
	return "0x" + hex.EncodeToString(value)
}

func printable(s string) bool {
	if !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) && r != '\n' && r != '\t' && r != '\r' {
			return false
		}
	}
	return true
}

func writeJSON(b *strings.Builder, reply any) {
	switch v := reply.(type) {
	case nil:
		b.WriteString("null")
	case int64, float64, bool:
		b.WriteString(text(v).Text)
	case []any:
		b.WriteByte('[')
		for i, item := range v {
			if i > 0 {
				b.WriteString(", ")
			}
			writeJSON(b, item)
		}
		b.WriteByte(']')
	case pairs:
		b.WriteByte('{')
		for i, p := range v {
			if i > 0 {
				b.WriteString(", ")
			}
			writeString(b, text(p.key).Text)
			b.WriteString(": ")
			writeJSON(b, p.value)
		}
		b.WriteByte('}')
	default:
		writeString(b, text(v).Text)
	}
}

func writeString(b *strings.Builder, s string) {
	quoted, _ := json.Marshal(s)
	b.Write(quoted)
}

// readingWords are the subcommands that only look, among those of the commands that manage the server.
var readingWords = []string{
	"get", "list", "info", "help", "docs", "count", "getkeys", "getuser", "users", "whoami", "cat", "log",
	"len", "latest", "history", "doctor", "stats", "usage", "slots", "shards", "nodes", "myid", "id", "getname", "trackinginfo",
}

// refuse returns why a read-only connection does not run the command, or nil when it only reads.
// The server is asked what the command does, so that commands this program has never heard of are judged too.
func (c *conn) refuse(ctx context.Context, args []string) error {
	name := strings.ToLower(args[0])
	asked := []string{name}
	// What a command with subcommands does depends on which, as CONFIG GET reads and CONFIG SET does not.
	if len(args) > 1 {
		asked = []string{name + "|" + strings.ToLower(args[1]), name}
	}
	reason, known := c.refused[asked[0]]
	if !known {
		reason = "is not a command the server knows, so it is not run on a read-only connection"
		for _, ask := range asked {
			reply, err := c.do(ctx, "COMMAND", "INFO", ask)
			if err != nil {
				return err
			}
			list, _ := reply.([]any)
			if len(list) != 1 {
				continue
			}
			info, _ := list[0].([]any)
			if len(info) < 3 {
				continue
			}
			reason = ""
			flags, _ := info[2].([]any)
			for _, flag := range flags {
				switch text(flag).Text {
				case "write":
					reason = "writes, and the connection is read-only"
				case "admin":
					// The server calls CONFIG GET as much a matter of managing it as CONFIG SET, so the word after tells them apart.
					if len(args) < 2 || !slices.Contains(readingWords, strings.ToLower(args[1])) {
						reason = "manages the server, and the connection is read-only"
					}
				}
			}
			break
		}
		// A script can do anything, whatever the command that runs it says of itself.
		switch name {
		case "eval", "evalsha", "fcall", "script", "function":
			reason = "runs a script, which can write, and the connection is read-only"
		}
		c.refused[asked[0]] = reason
	}
	if reason == "" {
		return nil
	}
	return fmt.Errorf("%s %s", strings.ToUpper(args[0]), reason)
}
