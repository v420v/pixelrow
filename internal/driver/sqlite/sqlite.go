// Package sqlite implements driver.Driver for SQLite, whose database is a file on this machine.
package sqlite

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ncruces/go-sqlite3"
	"github.com/ncruces/go-sqlite3/ext/fts5"
	"github.com/ncruces/go-sqlite3/ext/rtree"

	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/internal/driver/sqltext"
)

type Driver struct{}

var _ driver.Driver = Driver{}

// busyTimeout is how long a statement waits for another program to let go of the file.
const busyTimeout = 5 * time.Second

var (
	pragmaName  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	pragmaValue = regexp.MustCompile(`^(-?[0-9]+|[A-Za-z_]+)$`)
)

func (Driver) Open(ctx context.Context, cfg driver.Config) (driver.Conn, error) {
	if cfg.Path == "" {
		return nil, errors.New("a SQLite connection needs path, the file of its database")
	}
	// SQLite would make an empty database of a path that is misspelled.
	info, err := os.Stat(cfg.Path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, fmt.Errorf("there is no file at %s", cfg.Path)
	case err != nil:
		return nil, err
	case info.IsDir():
		return nil, fmt.Errorf("%s is a folder, not a database file", cfg.Path)
	}

	// The path is taken as it is, not as a URI, so that no character in it means anything.
	flags := sqlite3.OPEN_READWRITE
	if cfg.ReadOnly {
		flags = sqlite3.OPEN_READONLY
	}
	db, err := sqlite3.OpenFlags(cfg.Path, flags)
	if err != nil {
		return nil, wrapErr(ctx, err)
	}
	c := &conn{db: db}
	defer c.interruptWith(ctx)()
	// The library leaves these out until asked, and a table made with one cannot be read without it.
	if err := errors.Join(fts5.Register(db), rtree.Register(db)); err != nil {
		db.Close()
		return nil, wrapErr(ctx, err)
	}

	db.BusyTimeout(busyTimeout)
	// SQLite checks foreign keys only when asked to, on each connection.
	pragmas := []string{"PRAGMA foreign_keys = ON"}
	for _, key := range slices.Sorted(maps.Keys(cfg.Options)) {
		if !pragmaName.MatchString(key) {
			db.Close()
			return nil, fmt.Errorf("options.%s is not the name of a PRAGMA", key)
		}
		value := cfg.Options[key]
		if !pragmaValue.MatchString(value) {
			value = sqlite3.Quote(value)
		}
		pragmas = append(pragmas, "PRAGMA "+key+" = "+value)
	}
	// Reading the schema is what finds out that the file is not a database.
	pragmas = append(pragmas, "SELECT count(*) FROM sqlite_schema")
	for _, pragma := range pragmas {
		if err := db.Exec(pragma); err != nil {
			db.Close()
			return nil, wrapErr(ctx, err)
		}
	}
	return c, nil
}

// DefaultPort is 0: there is no server to connect to.
func (Driver) DefaultPort() int { return 0 }

func (Driver) DefaultSchema(string) string { return "main" }

func (Driver) QuoteIdent(name string) string { return sqlite3.QuoteIdentifier(name) }

func (Driver) QuoteString(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func (Driver) InsertDefaults(table string) string { return "INSERT INTO " + table + " DEFAULT VALUES" }

func (Driver) Placeholder(int) string { return "?" }

func (Driver) Statements(text string) []driver.Span { return sqltext.SQLite.Statements(text) }

// Select asks for NULL after every value, and before them all going down, which is where the rows read are sorted to.
// SQLite sorts NULL the other way unless told.
func (d Driver) Select(q driver.Query) (string, bool) {
	term := func(o driver.Order) string {
		if o.Descending {
			return d.QuoteIdent(o.Column) + " DESC NULLS FIRST"
		}
		return d.QuoteIdent(o.Column) + " NULLS LAST"
	}
	return sqltext.Select(d.QuoteIdent(q.Schema)+"."+d.QuoteIdent(q.Table), q, term, d.QuoteIdent), true
}

type conn struct {
	db *sqlite3.Conn
}

// interruptWith makes the statements that run until the returned function is called stop when ctx is done.
func (c *conn) interruptWith(ctx context.Context) (restore func()) {
	old := c.db.SetInterrupt(ctx)
	return func() { c.db.SetInterrupt(old) }
}

func (c *conn) Ping(ctx context.Context) error {
	defer c.interruptWith(ctx)()
	return wrapErr(ctx, c.db.Exec("SELECT 1"))
}

func (c *conn) Close() error {
	return c.db.Close()
}

// read runs a statement that returns rows, with args as its parameters, and calls row for each of them.
func (c *conn) read(ctx context.Context, query string, args []string, row func(s *sqlite3.Stmt)) error {
	defer c.interruptWith(ctx)()
	stmt, _, err := c.db.Prepare(query)
	if err != nil {
		return wrapErr(ctx, err)
	}
	defer stmt.Close()
	for i, arg := range args {
		if err := stmt.BindText(i+1, arg); err != nil {
			return wrapErr(ctx, err)
		}
	}
	for stmt.Step() {
		row(stmt)
	}
	return wrapErr(ctx, stmt.Err())
}

// Databases and Schemas return the same names: the file opened is main, and those attached to it follow.
func (c *conn) Databases(ctx context.Context) ([]string, error) {
	return c.Schemas(ctx)
}

func (c *conn) Schemas(ctx context.Context) ([]string, error) {
	var names []string
	// temp holds what this session alone made, which is nothing.
	err := c.read(ctx, `SELECT name FROM pragma_database_list WHERE name <> 'temp' ORDER BY seq`, nil, func(s *sqlite3.Stmt) {
		names = append(names, s.ColumnText(0))
	})
	return names, err
}

// ownTables leaves out the tables SQLite keeps for itself, such as sqlite_sequence.
const ownTables = `name NOT LIKE 'sqlite\_%' ESCAPE '\'`

func (c *conn) Routines(context.Context, string) ([]driver.Routine, error) { return nil, nil }

func (c *conn) Roles(context.Context) ([]driver.Role, error) { return nil, nil }

func (c *conn) Grants(_ context.Context, r driver.Role) (string, error) {
	return "", fmt.Errorf("SQLite keeps no roles or users, so %q is none", r.Name)
}

func (c *conn) Definition(_ context.Context, _ string, r driver.Routine) (string, error) {
	return "", fmt.Errorf("SQLite keeps no functions or procedures, so %q is none", r.Name)
}

func (c *conn) Sequences(context.Context, string) ([]string, error) { return nil, nil }

func (c *conn) Sequence(_ context.Context, _, name string) (string, error) {
	return "", fmt.Errorf("SQLite keeps no sequences, so %q is none", name)
}

func (c *conn) Triggers(ctx context.Context, schema string) ([]driver.Trigger, error) {
	var triggers []driver.Trigger
	err := c.read(ctx, `
		SELECT name, tbl_name FROM `+sqlite3.QuoteIdentifier(schema)+`.sqlite_schema
		WHERE type = 'trigger' ORDER BY name`, nil, func(s *sqlite3.Stmt) {
		triggers = append(triggers, driver.Trigger{Name: s.ColumnText(0), Table: s.ColumnText(1)})
	})
	return triggers, err
}

func (c *conn) Trigger(ctx context.Context, schema string, t driver.Trigger) (string, error) {
	var found bool
	var created string
	err := c.read(ctx, `
		SELECT sql FROM `+sqlite3.QuoteIdentifier(schema)+`.sqlite_schema
		WHERE type = 'trigger' AND name = ?1`, []string{t.Name}, func(s *sqlite3.Stmt) {
		found, created = true, s.ColumnText(0)
	})
	if err != nil {
		return "", err
	}
	if !found {
		return "", fmt.Errorf("%q has no trigger %q anymore: refresh the connection", schema, t.Name)
	}
	return created, nil
}

func (c *conn) Tables(ctx context.Context, schema string) ([]driver.Table, error) {
	var tables []driver.Table
	err := c.read(ctx, `
		SELECT name, type FROM `+sqlite3.QuoteIdentifier(schema)+`.sqlite_schema
		WHERE type IN ('table', 'view') AND `+ownTables+` ORDER BY name`, nil, func(s *sqlite3.Stmt) {
		tables = append(tables, driver.Table{Name: s.ColumnText(0), Kind: tableKind(s.ColumnText(1))})
	})
	return tables, err
}

func tableKind(kind string) driver.TableKind {
	if kind == "view" {
		return driver.KindView
	}
	return driver.KindTable
}

// A foreign key that names no columns points at the primary key of its table, which is looked up here.
const refColumn = `coalesce(fk."to", (SELECT name FROM pragma_table_info(fk."table", ?1) WHERE pk = fk.seq + 1), '')`

func (c *conn) Describe(ctx context.Context, schema, table string) (*driver.TableInfo, error) {
	info := &driver.TableInfo{}

	// hidden is 1 for the columns a virtual table keeps to itself. Generated columns are shown, and have 2 or 3.
	err := c.read(ctx, `
		SELECT name, type, "notnull", dflt_value, pk, hidden
		FROM pragma_table_xinfo(?2, ?1) WHERE hidden <> 1 ORDER BY cid`, []string{schema, table}, func(s *sqlite3.Stmt) {
		info.Columns = append(info.Columns, driver.ColumnInfo{
			Name:       s.ColumnText(0),
			Type:       s.ColumnText(1),
			Nullable:   !s.ColumnBool(2),
			Default:    driver.Value{Text: s.ColumnText(3), Null: s.ColumnType(3) == sqlite3.NULL},
			PrimaryKey: s.ColumnInt(4) > 0,
			Generated:  s.ColumnInt(5) > 1,
			Values:     valuesOf(s.ColumnText(1)),
			TimeOnly:   timeOnly(s.ColumnText(1)),
		})
	})
	if err != nil {
		return nil, err
	}
	// A lone INTEGER PRIMARY KEY is the number of the row itself, which is never NULL whatever the column says.
	keys := 0
	for _, col := range info.Columns {
		if col.PrimaryKey {
			keys++
		}
	}
	for i, col := range info.Columns {
		if keys == 1 && col.PrimaryKey && strings.EqualFold(col.Type, "INTEGER") {
			info.Columns[i].Nullable = false
		}
	}

	// A column of an index has no name when it is an expression.
	err = c.read(ctx, `
		SELECT il.name, il."unique", il.origin = 'pk',
			coalesce((SELECT group_concat(coalesce(ii.name, '(expression)'), ', ' ORDER BY ii.seqno)
				FROM pragma_index_xinfo(il.name, ?1) AS ii WHERE ii.key), '')
		FROM pragma_index_list(?2, ?1) AS il
		ORDER BY il.origin = 'pk' DESC, il.name`, []string{schema, table}, func(s *sqlite3.Stmt) {
		info.Indexes = append(info.Indexes, driver.Index{
			Name: s.ColumnText(0), Unique: s.ColumnBool(1), Primary: s.ColumnBool(2), Columns: s.ColumnText(3),
		})
	})
	if err != nil {
		return nil, err
	}

	info.ForeignKeys, err = c.foreignKeys(ctx, schema, table)
	if err != nil {
		return nil, err
	}

	// The table comes first, then the indexes and triggers made on it.
	var ddl []string
	err = c.read(ctx, `
		SELECT sql FROM `+sqlite3.QuoteIdentifier(schema)+`.sqlite_schema
		WHERE tbl_name = ?1 AND sql IS NOT NULL
		ORDER BY type NOT IN ('table', 'view'), rowid`, []string{table}, func(s *sqlite3.Stmt) {
		ddl = append(ddl, s.ColumnText(0)+";")
	})
	if err != nil {
		return nil, err
	}
	info.DDL = strings.Join(ddl, "\n\n")
	return info, nil
}

// each calls fn for every table of schema, and for every view too when views is set, in the order of their names.
// A table that fn cannot read is passed over, so that one made with a module this program lacks, or a view of a table
// that is gone, does not hide the rest.
func (c *conn) each(ctx context.Context, schema string, views bool, fn func(table driver.Table) error) error {
	tables, err := c.Tables(ctx, schema)
	if err != nil {
		return err
	}
	for _, table := range tables {
		if table.Kind != driver.KindTable && !views {
			continue
		}
		if err := fn(table); err != nil && ctx.Err() != nil {
			return err
		}
	}
	return nil
}

func (c *conn) foreignKeys(ctx context.Context, schema, table string) ([]driver.ForeignKey, error) {
	var keys []driver.ForeignKey
	// SQLite does not keep the names of foreign keys, so they have none here.
	err := c.read(ctx, `
		SELECT group_concat(fk."from", ', ' ORDER BY fk.seq), fk."table", group_concat(`+refColumn+`, ', ' ORDER BY fk.seq)
		FROM pragma_foreign_key_list(?2, ?1) AS fk
		GROUP BY fk.id ORDER BY fk.id`, []string{schema, table}, func(s *sqlite3.Stmt) {
		keys = append(keys, driver.ForeignKey{
			Columns: s.ColumnText(0), RefSchema: schema, RefTable: s.ColumnText(1), RefColumns: s.ColumnText(2),
		})
	})
	return keys, err
}

// columns reads the Name, Type and PrimaryKey of the columns of table.
func (c *conn) columns(ctx context.Context, schema, table string) ([]driver.ColumnInfo, error) {
	var cols []driver.ColumnInfo
	// hidden is 1 for the columns a virtual table keeps to itself. Generated columns are shown.
	err := c.read(ctx, `
		SELECT name, type, pk > 0 FROM pragma_table_xinfo(?2, ?1) WHERE hidden <> 1 ORDER BY cid`, []string{schema, table}, func(s *sqlite3.Stmt) {
		cols = append(cols, driver.ColumnInfo{Name: s.ColumnText(0), Type: s.ColumnText(1), PrimaryKey: s.ColumnBool(2)})
	})
	return cols, err
}

func (c *conn) References(ctx context.Context, schema, table string) ([]driver.Reference, error) {
	var refs []driver.Reference
	err := c.each(ctx, schema, false, func(from driver.Table) error {
		keys, err := c.foreignKeys(ctx, schema, from.Name)
		for _, key := range keys {
			// SQLite matches the name of the table a foreign key points at without regard to case.
			if strings.EqualFold(key.RefTable, table) {
				refs = append(refs, driver.Reference{Schema: schema, Table: from.Name, Columns: key.Columns, RefColumns: key.RefColumns})
			}
		}
		return err
	})
	return refs, err
}

// Diagram reads each table by itself, which a file on this machine answers as fast as one query for them all.
func (c *conn) Diagram(ctx context.Context, schema string) (*driver.SchemaDiagram, error) {
	d := &driver.SchemaDiagram{}
	err := c.each(ctx, schema, false, func(table driver.Table) error {
		cols, err := c.columns(ctx, schema, table.Name)
		if err != nil {
			return err
		}
		d.Tables = append(d.Tables, driver.DiagramTable{Name: table.Name, Columns: cols})
		keys, err := c.foreignKeys(ctx, schema, table.Name)
		for _, key := range keys {
			d.ForeignKeys = append(d.ForeignKeys, driver.DiagramForeignKey{Table: table.Name, ForeignKey: key})
		}
		return err
	})
	return d, err
}

func (c *conn) Catalog(ctx context.Context, schema string) ([]driver.CatalogTable, error) {
	var tables []driver.CatalogTable
	err := c.each(ctx, schema, true, func(table driver.Table) error {
		cols, err := c.columns(ctx, schema, table.Name)
		if err != nil {
			return err
		}
		tables = append(tables, driver.CatalogTable{Name: table.Name, Kind: table.Kind, Columns: cols})
		return nil
	})
	return tables, err
}

func (c *conn) Exec(ctx context.Context, query string, args ...driver.Value) (int64, error) {
	defer c.interruptWith(ctx)()
	stmt, _, err := c.db.Prepare(query)
	if err != nil {
		return 0, wrapErr(ctx, err)
	}
	if stmt == nil {
		return 0, nil
	}
	defer stmt.Close()
	// A parameter goes in as text, which a column with a type turns into a value of that type.
	for i, a := range args {
		if a.Null {
			err = stmt.BindNull(i + 1)
		} else {
			err = stmt.BindText(i+1, a.Text)
		}
		if err != nil {
			return 0, wrapErr(ctx, err)
		}
	}
	before := c.db.TotalChanges()
	for stmt.Step() {
	}
	if err := stmt.Err(); err != nil {
		return 0, wrapErr(ctx, err)
	}
	return c.db.TotalChanges() - before, nil
}

func (c *conn) Query(ctx context.Context, query string) (driver.Results, error) {
	return &results{ctx: ctx, c: c, rest: query, restore: c.interruptWith(ctx)}, nil
}

// results runs the statements of a query one at a time, each when the result before it has been read.
type results struct {
	ctx     context.Context
	c       *conn
	restore func()

	// rest is what of the query has not run yet.
	rest string
	stmt *sqlite3.Stmt
	// ready is set while stmt stands on a row that Next has not handed out.
	ready bool
	// status is set while the current result is that of a statement that returned no rows.
	status bool
	// finished is set once every statement has run and every row has been read.
	finished bool
	closed   bool

	cols     []driver.Column
	row      []driver.Value
	affected int64
	err      error
}

func (r *results) NextResultSet() bool {
	if r.closed || r.finished || r.err != nil {
		return false
	}
	r.closeStmt()
	r.cols, r.row, r.status, r.affected = nil, nil, false, 0

	for {
		if strings.TrimSpace(r.rest) == "" {
			r.finished = true
			return false
		}
		stmt, tail, err := r.c.db.Prepare(r.rest)
		if err != nil {
			r.err = wrapErr(r.ctx, err)
			return false
		}
		r.rest = tail
		// What is left is a comment, or nothing between two semicolons.
		if stmt == nil {
			continue
		}
		r.stmt = stmt
		break
	}

	before := r.c.db.TotalChanges()
	r.ready = r.stmt.Step()
	if err := r.stmt.Err(); err != nil {
		r.err = wrapErr(r.ctx, err)
		return false
	}
	n := r.stmt.ColumnCount()
	if n == 0 {
		r.status, r.affected = true, r.c.db.TotalChanges()-before
		r.closeStmt()
		return true
	}
	r.cols = make([]driver.Column, n)
	for i := range r.cols {
		decl := r.stmt.ColumnDeclType(i)
		kind := kindOf(decl)
		// An expression has no declared type, and neither has a column made without one: the first row stands for the rest.
		if decl == "" && r.ready {
			kind = kindOfValue(r.stmt.ColumnType(i))
			// A blob in the first row does not make the rest binary, and the screens take no value for a binary column.
			// Each value says for itself whether it is one.
			if kind == driver.KindBinary {
				kind = driver.KindText
			}
		}
		r.cols[i] = driver.Column{Name: r.stmt.ColumnName(i), Type: strings.ToLower(decl), Kind: kind}
	}
	return true
}

func (r *results) Next() bool {
	if r.closed || r.status || r.stmt == nil || r.err != nil {
		return false
	}
	if !r.ready && !r.stmt.Step() {
		if err := r.stmt.Err(); err != nil {
			r.err = wrapErr(r.ctx, err)
		}
		return false
	}
	r.ready = false
	r.row = make([]driver.Value, len(r.cols))
	for i := range r.row {
		// A column holds values of any type, whatever it was declared as, so each value is read as what it is.
		switch r.stmt.ColumnType(i) {
		case sqlite3.NULL:
			r.row[i].Null = true
		case sqlite3.BLOB:
			r.row[i].Text, r.row[i].Binary = "0x"+hex.EncodeToString(r.stmt.ColumnRawBlob(i)), true
		default:
			r.row[i].Text = r.stmt.ColumnText(i)
		}
	}
	return true
}

func (r *results) closeStmt() {
	if r.stmt != nil {
		r.stmt.Close()
		r.stmt, r.ready = nil, false
	}
}

func (r *results) Columns() []driver.Column { return r.cols }
func (r *results) Row() []driver.Value      { return r.row }
func (r *results) RowsAffected() int64      { return r.affected }
func (r *results) Err() error               { return r.err }

func (r *results) Command() string {
	if !r.status {
		return ""
	}
	if r.affected == 1 {
		return "Query OK, 1 row affected"
	}
	return fmt.Sprintf("Query OK, %d rows affected", r.affected)
}

func (r *results) Close() error {
	if r.closed {
		return r.err
	}
	r.closed = true
	r.closeStmt()
	r.restore()
	// A statement that was not reached does not fail by itself when the query is canceled.
	if r.err == nil && !r.finished && r.ctx.Err() != nil {
		r.err = r.ctx.Err()
	}
	return r.err
}

func wrapErr(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return fmt.Errorf("%w: %v", ctx.Err(), err)
	}
	// Every error of SQLite starts with the name of the library, whichever of its types it is.
	message, ok := strings.CutPrefix(err.Error(), "sqlite3: ")
	if !ok {
		return err
	}
	e := &driver.Error{Message: message}
	if se, ok := errors.AsType[*sqlite3.Error](err); ok {
		e.Code = strconv.Itoa(int(se.ExtendedCode()))
	}
	return e
}

// kindOf classifies a type as a column declares it, which in SQLite is any words at all: "VARCHAR(20)", "unsigned big int", "".
func kindOf(decl string) driver.ColumnKind {
	name := strings.ToUpper(decl)
	switch {
	case strings.Contains(name, "JSON"):
		return driver.KindJSON
	case strings.Contains(name, "BOOL"):
		return driver.KindBool
	case strings.Contains(name, "DATE"), strings.Contains(name, "TIME"):
		return driver.KindTime
	case strings.Contains(name, "INT"), strings.Contains(name, "REAL"), strings.Contains(name, "FLOA"), strings.Contains(name, "DOUB"),
		strings.Contains(name, "NUM"), strings.Contains(name, "DEC"):
		return driver.KindNumber
	case strings.Contains(name, "BLOB"), strings.Contains(name, "BINARY"):
		return driver.KindBinary
	}
	return driver.KindText
}

// valuesOf returns the values of a column declared as decl: the two numbers SQLite keeps a boolean as, and nil for any other.
// The column holds whatever it is given all the same, as every column of SQLite does.
func valuesOf(decl string) []string {
	if kindOf(decl) == driver.KindBool {
		return []string{"1", "0"}
	}
	return nil
}

// timeOnly reports whether decl declares a time of day: a type named for a time that names neither a date nor a timestamp.
func timeOnly(decl string) bool {
	name := strings.ToUpper(decl)
	return kindOf(decl) == driver.KindTime && !strings.Contains(name, "DATE") && !strings.Contains(name, "TIMESTAMP")
}

func kindOfValue(t sqlite3.Datatype) driver.ColumnKind {
	switch t {
	case sqlite3.INTEGER, sqlite3.FLOAT:
		return driver.KindNumber
	case sqlite3.BLOB:
		return driver.KindBinary
	}
	return driver.KindText
}
