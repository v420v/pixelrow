// Package mysql implements driver.Driver for MySQL, and for MariaDB and TiDB, which it tells apart by itself once connected.
package mysql

import (
	"cmp"
	"context"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-sql-driver/mysql"

	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/internal/driver/sqltext"
)

type Driver struct {
	// Port is the port of a database that speaks MySQL's protocol on one of its own, as TiDB does, or 0 for MySQL's.
	Port int
}

var _ driver.Driver = Driver{}

// dialect is what MySQL and MariaDB write that other databases do not.
var dialect = sqltext.MySQL

func (d Driver) Open(ctx context.Context, cfg driver.Config) (driver.Conn, error) {
	if cfg.Host == "" {
		return nil, errors.New("a MySQL connection needs host, the server of its database")
	}
	port := cfg.Port
	if port == 0 {
		port = d.DefaultPort()
	}
	// The options are the parameters of a DSN, and parsing one is the driver's only way to take them.
	var params []string
	files := map[string]string{}
	for key, value := range cfg.Options {
		switch key {
		case "ssl-ca", "ssl-cert", "ssl-key":
			files[key] = value
		default:
			params = append(params, key+"="+url.QueryEscape(value))
		}
	}
	mc, err := mysql.ParseDSN("/?" + strings.Join(params, "&"))
	if err != nil {
		return nil, err
	}
	if len(files) > 0 {
		// A certificate given without tls asks for a checked connection.
		if mc.TLS == nil {
			mc.TLS = &tls.Config{}
		}
		if err := loadCerts(mc.TLS, files); err != nil {
			return nil, err
		}
	}
	// Parsing took the name to check from the DSN, which has no host.
	if mc.TLS != nil && !mc.TLS.InsecureSkipVerify {
		mc.TLS.ServerName = cmp.Or(cfg.ServerName, cfg.Host)
	}
	mc.Net = "tcp"
	mc.Addr = net.JoinHostPort(cfg.Host, strconv.Itoa(port))
	mc.User = cfg.User
	mc.Passwd = cfg.Password
	mc.DBName = cfg.Database
	mc.MultiStatements = true
	connector, err := mysql.NewConnector(mc)
	if err != nil {
		return nil, err
	}

	// A Conn is one session, so the pool is only a way to reach a single pinned connection.
	db := sql.OpenDB(connector)
	sc, err := db.Conn(ctx)
	if err != nil {
		db.Close()
		return nil, wrapErr(ctx, err)
	}
	c := &conn{db: db, sc: sc}
	// The ID is what KILL QUERY names to cancel a query of this session.
	var version string
	if err := sc.QueryRowContext(ctx, "SELECT CONNECTION_ID(), VERSION()").Scan(&c.id, &version); err != nil {
		c.Close()
		return nil, wrapErr(ctx, err)
	}
	c.maria = strings.Contains(version, "MariaDB")
	c.tidb = isTiDB(version)
	if cfg.ReadOnly {
		if err := readOnly(version); err != nil {
			c.Close()
			return nil, err
		}
		if _, err := sc.ExecContext(ctx, "SET SESSION TRANSACTION READ ONLY"); err != nil {
			c.Close()
			return nil, wrapErr(ctx, err)
		}
	}
	return session(c, mc.Addr, cfg.ReadOnly), nil
}

// loadCerts gives t the certificates of files: the authority that signed the server's under ssl-ca, and the client's own under ssl-cert and ssl-key.
func loadCerts(t *tls.Config, files map[string]string) error {
	if ca := files["ssl-ca"]; ca != "" {
		pem, err := os.ReadFile(ca)
		if err != nil {
			return err
		}
		t.RootCAs = x509.NewCertPool()
		if !t.RootCAs.AppendCertsFromPEM(pem) {
			return fmt.Errorf("ssl-ca: no certificate in %s", ca)
		}
	}
	if files["ssl-cert"] != "" || files["ssl-key"] != "" {
		cert, err := tls.LoadX509KeyPair(files["ssl-cert"], files["ssl-key"])
		if err != nil {
			return fmt.Errorf("ssl-cert and ssl-key: %w", err)
		}
		t.Certificates = []tls.Certificate{cert}
	}
	return nil
}

func (d Driver) DefaultPort() int { return cmp.Or(d.Port, 3306) }

func (Driver) DefaultSchema(database string) string { return database }

func (Driver) QuoteIdent(name string) string {
	return "`" + strings.ReplaceAll(name, "`", "``") + "`"
}

// A backslash starts an escape in MySQL's strings, unless the server's mode says otherwise.
func (Driver) QuoteString(s string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, "'", "''").Replace(s) + "'"
}

func (Driver) InsertDefaults(table string) string { return "INSERT INTO " + table + " () VALUES ()" }

func (Driver) Placeholder(int) string { return "?" }

func (Driver) Statements(text string) []driver.Span { return dialect.Statements(text) }

// Select asks for NULL after every value, and before them all going down, which is where the rows read are sorted to.
// MySQL sorts NULL the other way and has no NULLS LAST, so whether the value is NULL is sorted by first.
func (d Driver) Select(q driver.Query) (string, bool) {
	term := func(o driver.Order) string {
		name := d.QuoteIdent(o.Column)
		if o.Descending {
			return name + " IS NOT NULL, " + name + " DESC"
		}
		return name + " IS NULL, " + name
	}
	return sqltext.Select(d.QuoteIdent(q.Schema)+"."+d.QuoteIdent(q.Table), q, term, d.QuoteIdent), true
}

type conn struct {
	db *sql.DB
	sc *sql.Conn
	id int64
	// maria is set when the server is MariaDB, which speaks MySQL's protocol and differs in what it keeps about itself.
	maria bool
	// tidb is set when the server is TiDB, which speaks MySQL's protocol and differs in what it lists and counts.
	tidb bool
}

func (c *conn) Ping(ctx context.Context) error {
	return wrapErr(ctx, c.sc.PingContext(ctx))
}

func (c *conn) Close() error {
	return errors.Join(c.sc.Close(), c.db.Close())
}

// Databases and Schemas return the same names: a MySQL schema is a database.
func (c *conn) Databases(ctx context.Context) ([]string, error) {
	return c.Schemas(ctx)
}

func (c *conn) Schemas(ctx context.Context) ([]string, error) {
	// System schemas sort last. TiDB writes the names of some in upper case, and has one of its own.
	rows, err := c.sc.QueryContext(ctx, `
		SELECT schema_name FROM information_schema.schemata
		ORDER BY LOWER(schema_name) IN ('information_schema', 'metrics_schema', 'mysql', 'performance_schema', 'sys'), schema_name`)
	if err != nil {
		return nil, wrapErr(ctx, err)
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, wrapErr(ctx, rows.Err())
}

// listed is the condition that leaves out of the tables a query may name those the server lists and has no rows to read from, or "".
// t is what the query calls information_schema.tables.
func (c *conn) listed(t string) string {
	// TiDB lists a sequence as MariaDB does, and has nothing to select from one.
	if c.tidb {
		return " AND " + t + ".table_type <> 'SEQUENCE'"
	}
	return ""
}

func (c *conn) Tables(ctx context.Context, schema string) ([]driver.Table, error) {
	return c.tables(ctx, schema, " AND table_type <> 'SEQUENCE'")
}

// only is a condition on information_schema.tables that starts with AND, or "" for all the server lists there.
func (c *conn) tables(ctx context.Context, schema, only string) ([]driver.Table, error) {
	rows, err := c.sc.QueryContext(ctx, `
		SELECT table_name, table_type FROM information_schema.tables
		WHERE table_schema = ?`+only+` ORDER BY table_name`, schema)
	if err != nil {
		return nil, wrapErr(ctx, err)
	}
	defer rows.Close()
	var tables []driver.Table
	for rows.Next() {
		var name, kind string
		if err := rows.Scan(&name, &kind); err != nil {
			return nil, err
		}
		table := driver.Table{Name: name}
		if strings.Contains(kind, "VIEW") {
			table.Kind = driver.KindView
		}
		tables = append(tables, table)
	}
	return tables, wrapErr(ctx, rows.Err())
}

func (c *conn) Routines(ctx context.Context, schema string) ([]driver.Routine, error) {
	rows, err := c.sc.QueryContext(ctx, `
		SELECT routine_name, routine_type FROM information_schema.routines
		WHERE routine_schema = ? ORDER BY routine_name, routine_type`, schema)
	if err != nil {
		return nil, wrapErr(ctx, err)
	}
	defer rows.Close()
	var routines []driver.Routine
	for rows.Next() {
		var name, kind string
		if err := rows.Scan(&name, &kind); err != nil {
			return nil, err
		}
		r := driver.Routine{Name: name}
		if kind == "PROCEDURE" {
			r.Kind = driver.KindProcedure
		}
		routines = append(routines, r)
	}
	return routines, wrapErr(ctx, rows.Err())
}

func (c *conn) Definition(ctx context.Context, schema string, r driver.Routine) (string, error) {
	kind := "FUNCTION"
	if r.Kind == driver.KindProcedure {
		kind = "PROCEDURE"
	}
	created, err := c.created(ctx, kind, schema, r.Name)
	if err != nil {
		return "", err
	}
	// The server lists a routine to a user it does not show the body of.
	if !created.Valid {
		privilege := "SHOW_ROUTINE"
		if c.maria {
			privilege = "SHOW CREATE ROUTINE"
		}
		return "", fmt.Errorf("the server does not show this user how %q of %q is created: connect as a user with the %s privilege, or as the one who defined it", r.Name, schema, privilege)
	}
	return created.String, nil
}

// kind is the word SHOW CREATE takes for what name is.
// What it returns is not valid when the server answered and kept the statement to itself.
func (c *conn) created(ctx context.Context, kind, schema, name string) (sql.NullString, error) {
	rows, err := c.sc.QueryContext(ctx, "SHOW CREATE "+kind+" "+Driver{}.QuoteIdent(schema)+"."+Driver{}.QuoteIdent(name))
	if err != nil {
		return sql.NullString{}, wrapErr(ctx, err)
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return sql.NullString{}, err
	}
	at := slices.IndexFunc(cols, statementColumn)
	if at < 0 || !rows.Next() {
		return sql.NullString{}, cmp.Or(wrapErr(ctx, rows.Err()), fmt.Errorf("the server did not write how %q of %q is created: refresh the connection", name, schema))
	}
	vals := make([]sql.NullString, len(cols))
	dest := make([]any, len(cols))
	for i := range vals {
		dest[i] = &vals[i]
	}
	if err := rows.Scan(dest...); err != nil {
		return sql.NullString{}, err
	}
	return vals[at], wrapErr(ctx, rows.Err())
}

// The server lists a trigger only to a user with the TRIGGER privilege on its table.
// TiDB has no triggers.
func (c *conn) Triggers(ctx context.Context, schema string) ([]driver.Trigger, error) {
	if c.tidb {
		return nil, nil
	}
	rows, err := c.sc.QueryContext(ctx, `
		SELECT trigger_name, event_object_table FROM information_schema.triggers
		WHERE trigger_schema = ? ORDER BY trigger_name, event_object_table`, schema)
	if err != nil {
		return nil, wrapErr(ctx, err)
	}
	defer rows.Close()
	var triggers []driver.Trigger
	for rows.Next() {
		var t driver.Trigger
		if err := rows.Scan(&t.Name, &t.Table); err != nil {
			return nil, err
		}
		triggers = append(triggers, t)
	}
	return triggers, wrapErr(ctx, rows.Err())
}

func (c *conn) Trigger(ctx context.Context, schema string, t driver.Trigger) (string, error) {
	created, err := c.created(ctx, "TRIGGER", schema, t.Name)
	if err != nil {
		return "", err
	}
	if !created.Valid {
		return "", fmt.Errorf("the server does not show this user how the trigger %q of %q is created: connect as a user with the TRIGGER privilege on %q", t.Name, schema, t.Table)
	}
	return created.String, nil
}

// The statement SHOW CREATE answers with is in the column named for what was asked, such as "Create Function", or in "SQL Original Statement" for a trigger, among others that differ from one server to another.
func statementColumn(name string) bool {
	return strings.HasPrefix(name, "Create ") || name == "SQL Original Statement"
}

// mariadb-dump takes a sequence by name as it takes a table, and leaves it out of a dump of tables that does not name it.
// TiDB is dumped with mysqldump, which knows nothing of sequences, so its list is that of its tables.
func (c *conn) Dumped(ctx context.Context, schema string) ([]driver.Table, error) {
	if c.maria {
		return c.tables(ctx, schema, "")
	}
	return c.Tables(ctx, schema)
}

// MySQL has no sequences, and no table of this type to list.
func (c *conn) Sequences(ctx context.Context, schema string) ([]string, error) {
	rows, err := c.sc.QueryContext(ctx, `
		SELECT table_name FROM information_schema.tables
		WHERE table_schema = ? AND table_type = 'SEQUENCE' ORDER BY table_name`, schema)
	if err != nil {
		return nil, wrapErr(ctx, err)
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, wrapErr(ctx, rows.Err())
}

func (c *conn) Sequence(ctx context.Context, schema, name string) (string, error) {
	created, err := c.created(ctx, "SEQUENCE", schema, name)
	if err != nil {
		return "", err
	}
	if !created.Valid {
		return "", fmt.Errorf("the server does not show this user how the sequence %q of %q is created: connect as a user who may read it", name, schema)
	}
	// TiDB has nothing to select from a sequence, so where one stands is left out.
	if c.tidb {
		return sequenceText(created.String, "", 0, 0), nil
	}
	ident := Driver{}.QuoteIdent(schema) + "." + Driver{}.QuoteIdent(name)
	var next, start int64
	err = wrapErr(ctx, c.sc.QueryRowContext(ctx, "SELECT next_not_cached_value, start_value FROM "+ident).Scan(&next, &start))
	// A user the server shows the sequence to and does not let read it still gets how it is created.
	if _, refused := errors.AsType[*driver.Error](err); refused {
		return sequenceText(created.String, "", 0, 0), nil
	}
	if err != nil {
		return "", err
	}
	return sequenceText(created.String, ident, next, start), nil
}

// sequenceText puts together what is read of a sequence: the statement that creates it without its end, and the next value it gives, which is start for one that has given none.
// ident is how a statement names the sequence, or "" when where it stands is not known.
func sequenceText(created, ident string, next, start int64) string {
	text := created + ";"
	if ident != "" && next != start {
		// As mariadb-dump writes it: the value is the next to give, and not one given.
		text += fmt.Sprintf("\nSELECT SETVAL(%s, %d, 0);", ident, next)
	}
	return text
}

// A user who may not read the list of the server's users gets the one of the session alone, whose grants the server always shows.
func (c *conn) Roles(ctx context.Context) ([]driver.Role, error) {
	rows, err := c.sc.QueryContext(ctx, "SELECT user, host FROM mysql.user ORDER BY user, host")
	if err != nil {
		err = wrapErr(ctx, err)
		if de, ok := errors.AsType[*driver.Error](err); !ok || !slices.Contains(denied, de.Code) {
			return nil, err
		}
		var user string
		if err := c.sc.QueryRowContext(ctx, "SELECT CURRENT_USER()").Scan(&user); err != nil {
			return nil, wrapErr(ctx, err)
		}
		return []driver.Role{account(user)}, nil
	}
	defer rows.Close()
	var roles []driver.Role
	for rows.Next() {
		var r driver.Role
		if err := rows.Scan(&r.Name, &r.Host); err != nil {
			return nil, err
		}
		roles = append(roles, r)
	}
	return roles, wrapErr(ctx, rows.Err())
}

// account reads a user as CURRENT_USER() writes it, name@host. A name can hold an @, and a host cannot.
func account(user string) driver.Role {
	at := strings.LastIndex(user, "@")
	if at < 0 {
		return driver.Role{Name: user}
	}
	return driver.Role{Name: user[:at], Host: user[at+1:]}
}

// denied are the errors of a server that keeps a table from the user: of the table, of its database, and of a column of it.
var denied = []string{"1142", "1044", "1143"}

func (c *conn) Grants(ctx context.Context, r driver.Role) (string, error) {
	// A role of MariaDB has no host.
	who := Driver{}.QuoteString(r.Name)
	if r.Host != "" {
		who += "@" + Driver{}.QuoteString(r.Host)
	}
	rows, err := c.sc.QueryContext(ctx, "SHOW GRANTS FOR "+who)
	if err != nil {
		return "", wrapErr(ctx, err)
	}
	defer rows.Close()
	var b strings.Builder
	for rows.Next() {
		var grant string
		if err := rows.Scan(&grant); err != nil {
			return "", err
		}
		b.WriteString(unsecret(grant) + ";\n")
	}
	return b.String(), wrapErr(ctx, rows.Err())
}

// unsecret takes out of a grant how its user proves who it is, which MariaDB writes into it with the hash of the password: IDENTIFIED and what follows, up to the options that are not of it.
// The grants are shown in an editor and kept with its text, where a hash has no place.
func unsecret(grant string) string {
	at := unquoted(grant, " IDENTIFIED ", 0)
	if at < 0 {
		return grant
	}
	end := len(grant)
	for _, option := range []string{" REQUIRE ", " WITH "} {
		if i := unquoted(grant, option, at); i >= 0 {
			end = min(end, i)
		}
	}
	return grant[:at] + grant[end:]
}

// unquoted returns where word first is in s from the byte at from on, outside the names and strings s quotes, or -1.
// A name or a string of a grant can hold any word, and what it holds is not the grant's.
func unquoted(s, word string, from int) int {
	for i := from; i < len(s); i++ {
		switch c := s[i]; {
		case c == '`' || c == '\'':
			// A quote doubled inside closes and opens again, which comes to the same.
			end := strings.IndexByte(s[i+1:], c)
			if end < 0 {
				return -1
			}
			i += end + 1
		case strings.HasPrefix(s[i:], word):
			return i
		}
	}
	return -1
}

func (c *conn) Describe(ctx context.Context, schema, table string) (*driver.TableInfo, error) {
	info := &driver.TableInfo{}

	rows, err := c.sc.QueryContext(ctx, `
		SELECT column_name, column_type, is_nullable = 'YES', column_default, column_key = 'PRI',
			COALESCE(generation_expression, '') <> ''
		FROM information_schema.columns
		WHERE table_schema = ? AND table_name = ? ORDER BY ordinal_position`, schema, table)
	if err != nil {
		return nil, wrapErr(ctx, err)
	}
	for rows.Next() {
		var col driver.ColumnInfo
		var def sql.NullString
		if err := rows.Scan(&col.Name, &col.Type, &col.Nullable, &def, &col.PrimaryKey, &col.Generated); err != nil {
			rows.Close()
			return nil, err
		}
		col.Default = driver.Value{Text: def.String, Null: !def.Valid}
		// MariaDB writes the lack of a default as the word NULL, and a default that is that text in quotes.
		if c.maria && def.String == "NULL" {
			col.Default = driver.Value{Null: true}
		}
		col.Values, col.TimeOnly = enumValues(col.Type), timeOnly(col.Type)
		info.Columns = append(info.Columns, col)
	}
	if err := closeRows(ctx, rows); err != nil {
		return nil, err
	}

	// MySQL names the expression of a part of an index that is one. MariaDB has no such indexes, nor the column.
	// The expression comes first, as TiDB writes the word NULL for the column of such a part.
	part := "COALESCE(expression, column_name)"
	if c.maria {
		part = "column_name"
	}
	rows, err = c.sc.QueryContext(ctx, `
		SELECT index_name, NOT non_unique, index_name = 'PRIMARY',
			COALESCE(GROUP_CONCAT(`+part+` ORDER BY seq_in_index SEPARATOR ', '), '')
		FROM information_schema.statistics
		WHERE table_schema = ? AND table_name = ?
		GROUP BY index_name, non_unique ORDER BY index_name = 'PRIMARY' DESC, index_name`, schema, table)
	if err != nil {
		return nil, wrapErr(ctx, err)
	}
	for rows.Next() {
		var idx driver.Index
		if err := rows.Scan(&idx.Name, &idx.Unique, &idx.Primary, &idx.Columns); err != nil {
			rows.Close()
			return nil, err
		}
		info.Indexes = append(info.Indexes, idx)
	}
	if err := closeRows(ctx, rows); err != nil {
		return nil, err
	}

	rows, err = c.sc.QueryContext(ctx, `
		SELECT constraint_name, GROUP_CONCAT(column_name ORDER BY ordinal_position SEPARATOR ', '),
			referenced_table_schema, referenced_table_name,
			GROUP_CONCAT(referenced_column_name ORDER BY ordinal_position SEPARATOR ', ')
		FROM information_schema.key_column_usage
		WHERE table_schema = ? AND table_name = ? AND referenced_table_name IS NOT NULL
		GROUP BY constraint_name, referenced_table_schema, referenced_table_name ORDER BY constraint_name`, schema, table)
	if err != nil {
		return nil, wrapErr(ctx, err)
	}
	for rows.Next() {
		var fk driver.ForeignKey
		if err := rows.Scan(&fk.Name, &fk.Columns, &fk.RefSchema, &fk.RefTable, &fk.RefColumns); err != nil {
			rows.Close()
			return nil, err
		}
		info.ForeignKeys = append(info.ForeignKeys, fk)
	}
	if err := closeRows(ctx, rows); err != nil {
		return nil, err
	}

	// The statement is the second column for a table and for a view, whatever the columns after it.
	ddl, err := c.sc.QueryContext(ctx, "SHOW CREATE TABLE "+Driver{}.QuoteIdent(schema)+"."+Driver{}.QuoteIdent(table))
	if err != nil {
		return nil, wrapErr(ctx, err)
	}
	if cols, _ := ddl.Columns(); len(cols) >= 2 && ddl.Next() {
		dest := make([]any, len(cols))
		raw := make([]sql.RawBytes, len(cols))
		for i := range dest {
			dest[i] = &raw[i]
		}
		if err := ddl.Scan(dest...); err != nil {
			ddl.Close()
			return nil, err
		}
		info.DDL = string(raw[1]) + ";"
	}
	if err := closeRows(ctx, ddl); err != nil {
		return nil, err
	}
	return info, nil
}

func (c *conn) References(ctx context.Context, schema, table string) ([]driver.Reference, error) {
	rows, err := c.sc.QueryContext(ctx, `
		SELECT table_schema, table_name, constraint_name,
			GROUP_CONCAT(column_name ORDER BY ordinal_position SEPARATOR ', '),
			GROUP_CONCAT(referenced_column_name ORDER BY ordinal_position SEPARATOR ', ')
		FROM information_schema.key_column_usage
		WHERE referenced_table_schema = ? AND referenced_table_name = ?
		GROUP BY table_schema, table_name, constraint_name ORDER BY table_schema, table_name, constraint_name`, schema, table)
	if err != nil {
		return nil, wrapErr(ctx, err)
	}
	var refs []driver.Reference
	for rows.Next() {
		var ref driver.Reference
		if err := rows.Scan(&ref.Schema, &ref.Table, &ref.Name, &ref.Columns, &ref.RefColumns); err != nil {
			rows.Close()
			return nil, err
		}
		refs = append(refs, ref)
	}
	return refs, closeRows(ctx, rows)
}

func (c *conn) Diagram(ctx context.Context, schema string) (*driver.SchemaDiagram, error) {
	rows, err := c.sc.QueryContext(ctx, `
		SELECT c.table_name, c.column_name, c.column_type, c.column_key = 'PRI'
		FROM information_schema.columns c
		JOIN information_schema.tables t ON t.table_schema = c.table_schema AND t.table_name = c.table_name
		WHERE c.table_schema = ? AND t.table_type IN ('BASE TABLE', 'SYSTEM VERSIONED')
		ORDER BY c.table_name, c.ordinal_position`, schema)
	if err != nil {
		return nil, wrapErr(ctx, err)
	}
	d := &driver.SchemaDiagram{}
	for rows.Next() {
		var name string
		var col driver.ColumnInfo
		if err := rows.Scan(&name, &col.Name, &col.Type, &col.PrimaryKey); err != nil {
			rows.Close()
			return nil, err
		}
		if n := len(d.Tables); n == 0 || d.Tables[n-1].Name != name {
			d.Tables = append(d.Tables, driver.DiagramTable{Name: name})
		}
		t := &d.Tables[len(d.Tables)-1]
		t.Columns = append(t.Columns, col)
	}
	if err := closeRows(ctx, rows); err != nil {
		return nil, err
	}

	rows, err = c.sc.QueryContext(ctx, `
		SELECT table_name, constraint_name, GROUP_CONCAT(column_name ORDER BY ordinal_position SEPARATOR ', '),
			referenced_table_schema, referenced_table_name,
			GROUP_CONCAT(referenced_column_name ORDER BY ordinal_position SEPARATOR ', ')
		FROM information_schema.key_column_usage
		WHERE table_schema = ? AND referenced_table_name IS NOT NULL
		GROUP BY table_name, constraint_name, referenced_table_schema, referenced_table_name
		ORDER BY table_name, constraint_name`, schema)
	if err != nil {
		return nil, wrapErr(ctx, err)
	}
	for rows.Next() {
		var fk driver.DiagramForeignKey
		if err := rows.Scan(&fk.Table, &fk.Name, &fk.Columns, &fk.RefSchema, &fk.RefTable, &fk.RefColumns); err != nil {
			rows.Close()
			return nil, err
		}
		d.ForeignKeys = append(d.ForeignKeys, fk)
	}
	return d, closeRows(ctx, rows)
}

func (c *conn) Catalog(ctx context.Context, schema string) ([]driver.CatalogTable, error) {
	rows, err := c.sc.QueryContext(ctx, `
		SELECT c.table_name, t.table_type, c.column_name, c.column_type
		FROM information_schema.columns c
		JOIN information_schema.tables t ON t.table_schema = c.table_schema AND t.table_name = c.table_name
		WHERE c.table_schema = ?`+c.listed("t")+`
		ORDER BY c.table_name, c.ordinal_position`, schema)
	if err != nil {
		return nil, wrapErr(ctx, err)
	}
	var tables []driver.CatalogTable
	for rows.Next() {
		var name, kind string
		var col driver.ColumnInfo
		if err := rows.Scan(&name, &kind, &col.Name, &col.Type); err != nil {
			rows.Close()
			return nil, err
		}
		if n := len(tables); n == 0 || tables[n-1].Name != name {
			table := driver.CatalogTable{Name: name}
			if strings.Contains(kind, "VIEW") {
				table.Kind = driver.KindView
			}
			tables = append(tables, table)
		}
		t := &tables[len(tables)-1]
		t.Columns = append(t.Columns, col)
	}
	return tables, closeRows(ctx, rows)
}

func closeRows(ctx context.Context, rows *sql.Rows) error {
	err := rows.Err()
	rows.Close()
	return wrapErr(ctx, err)
}

// A cancel drops the connection rather than KILL the statement as Query does; the server then rolls back.
func (c *conn) Exec(ctx context.Context, query string, args ...driver.Value) (int64, error) {
	params := make([]any, len(args))
	for i, a := range args {
		if !a.Null {
			params[i] = a.Text
		}
	}
	res, err := c.sc.ExecContext(ctx, query, params...)
	if err != nil {
		return 0, wrapErr(ctx, err)
	}
	return res.RowsAffected()
}

func (c *conn) Query(ctx context.Context, query string) (driver.Results, error) {
	r := &results{ctx: ctx, c: c, done: make(chan struct{})}
	r.uncounted = c.tidb && uncounted(query)
	r.run = context.WithoutCancel(ctx)
	r.watch.Go(func() {
		select {
		case <-ctx.Done():
			c.kill()
		case <-r.done:
		}
	})
	rows, err := c.sc.QueryContext(r.run, query)
	if err != nil {
		r.err = wrapErr(ctx, err)
		r.finished = true
		return r, nil
	}
	r.rows = rows
	return r, nil
}

func (c *conn) kill() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c.db.ExecContext(ctx, "KILL QUERY "+strconv.FormatInt(c.id, 10))
}

type results struct {
	ctx  context.Context
	run  context.Context
	c    *conn
	rows *sql.Rows

	// done is closed when the results are, and watch waits for the goroutine that cancels the query.
	done  chan struct{}
	watch sync.WaitGroup

	started bool
	// finished is set once every result set has been read.
	finished bool
	// status is set while the current result is that of a statement that returned no rows.
	status bool
	closed bool
	// uncounted is set when the count of rows after the last result would not be that of a statement of its own.
	uncounted bool

	cols     []driver.Column
	binary   []bool
	raw      []sql.RawBytes
	dest     []any
	row      []driver.Value
	affected int64
	err      error
}

func (r *results) NextResultSet() bool {
	if r.closed || r.finished || r.err != nil {
		return false
	}
	r.cols, r.row, r.status, r.affected = nil, nil, false, 0

	// The driver passes over the statements that return no rows, so each result set here has columns,
	// except the first when the query's first statements return none.
	more := true
	if r.started || !r.hasColumns() {
		more = r.rows.NextResultSet()
	}
	r.started = true
	if more {
		return r.readColumns()
	}
	if err := r.rows.Err(); err != nil {
		r.err = wrapErr(r.ctx, err)
		r.finished = true
		return false
	}

	// ROW_COUNT is -1 after a statement that returned rows, whose result was read above.
	// Otherwise the last statement returned none, and its count stands for a result of its own.
	r.finished = true
	if r.uncounted {
		return false
	}
	var count int64
	if err := r.c.sc.QueryRowContext(r.run, "SELECT ROW_COUNT()").Scan(&count); err != nil || count < 0 {
		return false
	}
	r.status, r.affected = true, count
	return true
}

func (r *results) hasColumns() bool {
	cols, err := r.rows.Columns()
	return err == nil && len(cols) > 0
}

func (r *results) readColumns() bool {
	types, err := r.rows.ColumnTypes()
	if err != nil {
		r.err = wrapErr(r.ctx, err)
		return false
	}
	r.cols = make([]driver.Column, len(types))
	r.binary = make([]bool, len(types))
	r.raw = make([]sql.RawBytes, len(types))
	r.dest = make([]any, len(types))
	for i, t := range types {
		name := t.DatabaseTypeName()
		kind := kindOf(name)
		r.cols[i] = driver.Column{Name: t.Name(), Type: strings.ToLower(name), Kind: kind}
		r.binary[i] = kind == driver.KindBinary
		r.dest[i] = &r.raw[i]
	}
	return true
}

func (r *results) Next() bool {
	if r.closed || r.status || r.cols == nil || r.err != nil {
		return false
	}
	if !r.rows.Next() {
		if err := r.rows.Err(); err != nil {
			r.err = wrapErr(r.ctx, err)
		}
		return false
	}
	if err := r.rows.Scan(r.dest...); err != nil {
		r.err = wrapErr(r.ctx, err)
		return false
	}
	r.row = make([]driver.Value, len(r.raw))
	for i, v := range r.raw {
		switch {
		case v == nil:
			r.row[i].Null = true
		case r.binary[i]:
			r.row[i].Text, r.row[i].Binary = "0x"+hex.EncodeToString(v), true
		default:
			r.row[i].Text = string(v)
		}
	}
	return true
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
	if r.rows != nil {
		// Closing reads the rows that remain, so stop the query first rather than receive them all.
		if !r.finished && r.err == nil {
			r.c.kill()
		}
		r.rows.Close()
	}
	// Some statements end without an error when killed, as SLEEP does, so the cancel is reported here.
	if r.err == nil && r.ctx.Err() != nil {
		r.err = r.ctx.Err()
	}
	close(r.done)
	// A cancel on its way must land before the next query starts, or it would stop that one.
	r.watch.Wait()
	return r.err
}

func wrapErr(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return fmt.Errorf("%w: %v", ctx.Err(), err)
	}
	if me, ok := errors.AsType[*mysql.MySQLError](err); ok {
		return &driver.Error{Code: strconv.Itoa(int(me.Number)), Message: me.Message}
	}
	return err
}

// enumValues returns the values of a type the server writes as enum('a','b'), in its order, and nil for any other type.
// A set is left out, as a value of one is several of its members at once.
func enumValues(typ string) []string {
	list, ok := strings.CutPrefix(typ, "enum(")
	if !ok || !strings.HasSuffix(list, ")") {
		return nil
	}
	list = strings.TrimSuffix(list, ")")
	var values []string
	for list != "" {
		if list[0] != '\'' {
			return nil
		}
		// A quote inside a value is written twice, and a backslash as two, with a line feed, a carriage return and a zero byte as \n, \r and \0.
		// TiDB writes a backslash once, so one of its values that has a backslash before another, or before n, r or 0, is read wrongly.
		var value strings.Builder
		i := 1
		for ; i < len(list); i++ {
			next := byte(0)
			if i+1 < len(list) {
				next = list[i+1]
			}
			if list[i] == '\'' && next != '\'' {
				break
			}
			at := i
			switch {
			case list[i] == '\'' || list[i] == '\\' && next == '\\':
				i++
			case list[i] == '\\' && next == 'n':
				value.WriteByte('\n')
				i++
				continue
			case list[i] == '\\' && next == 'r':
				value.WriteByte('\r')
				i++
				continue
			case list[i] == '\\' && next == '0':
				value.WriteByte(0)
				i++
				continue
			}
			value.WriteByte(list[at])
		}
		if i == len(list) {
			return nil
		}
		values = append(values, value.String())
		list = strings.TrimPrefix(list[i+1:], ",")
	}
	return values
}

// timeOnly reports whether typ, a type as the server writes it, is a time of day, with or without a precision.
func timeOnly(typ string) bool {
	return typ == "time" || strings.HasPrefix(typ, "time(")
}

// kindOf classifies a type name as the driver reports it, such as "UNSIGNED BIGINT" or "VARCHAR".
func kindOf(name string) driver.ColumnKind {
	switch {
	case name == "JSON":
		return driver.KindJSON
	case strings.Contains(name, "INT"), name == "DECIMAL", name == "FLOAT", name == "DOUBLE", name == "YEAR",
		strings.HasPrefix(name, "UNSIGNED "):
		return driver.KindNumber
	case name == "DATE", name == "DATETIME", name == "TIMESTAMP", name == "TIME":
		return driver.KindTime
	case strings.Contains(name, "BLOB"), strings.Contains(name, "BINARY"), name == "BIT", name == "GEOMETRY":
		return driver.KindBinary
	}
	return driver.KindText
}
