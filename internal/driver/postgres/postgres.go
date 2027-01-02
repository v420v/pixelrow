// Package postgres implements driver.Driver for PostgreSQL, and for CockroachDB, which it tells apart by itself once connected.
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgconn/ctxwatch"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/internal/driver/sqltext"
)

type Driver struct {
	// Port is the port of a database that speaks PostgreSQL's protocol on one of its own, as CockroachDB does, or 0 for PostgreSQL's.
	Port int
	// NullsFirst is set for a database that sorts NULL before every value where PostgreSQL sorts it after, as CockroachDB does.
	NullsFirst bool
}

var _ driver.Driver = Driver{}

// dialect is what PostgreSQL and CockroachDB write that other databases do not.
var dialect = sqltext.PostgreSQL

func (d Driver) Open(ctx context.Context, cfg driver.Config) (driver.Conn, error) {
	if cfg.Host == "" {
		return nil, errors.New("a PostgreSQL connection needs host, the server of its database")
	}
	port := cfg.Port
	if port == 0 {
		port = d.DefaultPort()
	}
	u := url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(cfg.User, cfg.Password),
		Host:   net.JoinHostPort(cfg.Host, strconv.Itoa(port)),
		Path:   "/" + cfg.Database,
	}
	// What pgconn does not know as a connection parameter it sends to the server as a setting of the session.
	query := url.Values{}
	for key, value := range cfg.Options {
		query.Set(key, value)
	}
	// pgconn reads a "+" as it stands, not as the space Encode means by it.
	u.RawQuery = strings.ReplaceAll(query.Encode(), "+", "%20")
	pc, err := pgconn.ParseConfig(u.String())
	if err != nil {
		return nil, err
	}
	// pgconn fills an empty password from a password file of its own choosing, by the host of a tunnel and whatever the file's permissions.
	// The app reads that file itself, through FilePassword.
	pc.Password = cfg.Password
	// On ctx cancel, send a cancel request to stop the query instead of dropping the connection.
	// If the query has not stopped after the delay, drop the connection.
	pc.BuildContextWatcherHandler = func(c *pgconn.PgConn) ctxwatch.Handler {
		return &pgconn.CancelRequestContextWatcherHandler{Conn: c, DeadlineDelay: 5 * time.Second}
	}
	if cfg.ServerName != "" {
		if pc.TLSConfig != nil {
			pc.TLSConfig.ServerName = cfg.ServerName
		}
		for _, fb := range pc.Fallbacks {
			if fb.TLSConfig != nil {
				fb.TLSConfig.ServerName = cfg.ServerName
			}
		}
	}
	// Set after the options, so that none of them lifts it.
	if cfg.ReadOnly {
		pc.RuntimeParams["default_transaction_read_only"] = "on"
	}
	c, err := pgconn.ConnectConfig(ctx, pc)
	if err != nil {
		return nil, wrapErr(ctx, err)
	}
	// CockroachDB says what it is as it greets, which PostgreSQL does not.
	cn := &conn{pg: c, cockroach: c.ParameterStatus("crdb_version") != ""}
	return session(cn, u.Host, strconv.FormatUint(uint64(c.PID()), 10), cfg.ReadOnly), nil
}

func (d Driver) DefaultPort() int {
	if d.Port != 0 {
		return d.Port
	}
	return 5432
}

// A session's search path can name others, and "public" is the one nearly every database keeps.
func (Driver) DefaultSchema(string) string { return "public" }

func (Driver) QuoteIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func (Driver) QuoteString(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func (Driver) InsertDefaults(table string) string { return "INSERT INTO " + table + " DEFAULT VALUES" }

func (Driver) Placeholder(n int) string { return "$" + strconv.Itoa(n) }

func (Driver) Statements(text string) []driver.Span { return dialect.Statements(text) }

// Select asks for NULL after every value, and before them all going down, which is where the rows read are sorted to.
// PostgreSQL puts it there by itself, so only a database that does not is told.
func (d Driver) Select(q driver.Query) (string, bool) {
	term := func(o driver.Order) string {
		switch name := d.QuoteIdent(o.Column); {
		case o.Descending && d.NullsFirst:
			return name + " DESC NULLS FIRST"
		case o.Descending:
			return name + " DESC"
		case d.NullsFirst:
			return name + " NULLS LAST"
		default:
			return name
		}
	}
	return sqltext.Select(d.QuoteIdent(q.Schema)+"."+d.QuoteIdent(q.Table), q, term, d.QuoteIdent), true
}

type conn struct {
	pg *pgconn.PgConn
	// cockroach is set when the server is CockroachDB, which speaks PostgreSQL's protocol and keeps more in its tables than it shows.
	cockroach bool
}

// shown is the condition that leaves out the columns of a that CockroachDB makes for itself and SELECT * passes over,
// such as the bucket of a hash-sharded index. The one it makes for a table without a key stays, being the key.
func (c *conn) shown(a, primary string) string {
	if !c.cockroach {
		return "true"
	}
	return "(NOT " + a + ".attishidden OR " + primary + ")"
}

func (c *conn) Ping(ctx context.Context) error {
	return wrapErr(ctx, c.pg.Ping(ctx))
}

func (c *conn) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return c.pg.Close(ctx)
}

var _ driver.Reaching = (*conn)(nil)

func (c *conn) OtherDatabases(ctx context.Context) ([]string, error) {
	names, err := c.names(ctx, `
		SELECT datname FROM pg_database
		WHERE NOT datistemplate AND datallowconn AND datname <> current_database()
		ORDER BY datname`)
	return reachable(names, c.cockroach), err
}

// reachable leaves out of names the database CockroachDB keeps for itself, which is the server's own as a template of PostgreSQL is.
func reachable(names []string, cockroach bool) []string {
	if !cockroach {
		return names
	}
	return slices.DeleteFunc(names, func(name string) bool { return name == "system" })
}

func (c *conn) Schemas(ctx context.Context) ([]string, error) {
	// System schemas sort last.
	return c.names(ctx, `
		SELECT nspname FROM pg_namespace
		WHERE nspname !~ '^pg_(toast|temp_|toast_temp_)'
		ORDER BY nspname IN ('pg_catalog', 'information_schema', 'pg_extension', 'crdb_internal'), nspname`)
}

func (c *conn) Tables(ctx context.Context, schema string) ([]driver.Table, error) {
	rows, err := c.read(ctx, `
		SELECT c.relname, c.relkind
		FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = $1 AND c.relkind IN ('r', 'p', 'f', 'v', 'm')
		ORDER BY c.relname`, schema)
	if err != nil {
		return nil, err
	}
	tables := make([]driver.Table, len(rows))
	for i, r := range rows {
		tables[i].Name = string(r[0])
		switch string(r[1]) {
		case "v":
			tables[i].Kind = driver.KindView
		case "m":
			tables[i].Kind = driver.KindMaterializedView
		}
	}
	return tables, nil
}

// The routines of the server itself, whose oids are below 16384, and those an extension brought are left out: they are not the user's, and are thousands.
// Aggregates are left out too, which pg_get_functiondef does not write.
func (c *conn) Routines(ctx context.Context, schema string) ([]driver.Routine, error) {
	rows, err := c.read(ctx, `
		SELECT p.proname, p.prokind, pg_get_function_identity_arguments(p.oid)
		FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
		WHERE n.nspname = $1 AND p.prokind IN ('f', 'p') AND p.oid >= 16384
			AND NOT EXISTS (
				SELECT 1 FROM pg_depend d
				WHERE d.classid = 'pg_proc'::regclass AND d.objid = p.oid AND d.deptype = 'e')
		ORDER BY 1, 3`, schema)
	if err != nil {
		return nil, err
	}
	routines := make([]driver.Routine, len(rows))
	for i, r := range rows {
		routines[i] = driver.Routine{Name: string(r[0]), Args: string(r[2])}
		if string(r[1]) == "p" {
			routines[i].Kind = driver.KindProcedure
		}
	}
	return routines, nil
}

func (c *conn) Definition(ctx context.Context, schema string, r driver.Routine) (string, error) {
	rows, err := c.read(ctx, `
		SELECT pg_get_functiondef(p.oid)
		FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
		WHERE n.nspname = $1 AND p.proname = $2 AND pg_get_function_identity_arguments(p.oid) = $3`, schema, r.Name, r.Args)
	if err != nil {
		return "", err
	}
	if len(rows) == 0 {
		return "", fmt.Errorf("%q has no %q taking (%s) anymore: refresh the connection", schema, r.Name, r.Args)
	}
	return string(rows[0][0]), nil
}

// ownTriggers leaves out the triggers the server makes itself: those that hold a foreign key, and the copy in each partition of a trigger of a partitioned table.
// A copy is told by its dependency on the trigger it copies, which every version that makes one records, where tgparentid is only in the later ones.
const ownTriggers = `NOT t.tgisinternal AND NOT EXISTS (
	SELECT 1 FROM pg_depend d
	WHERE d.classid = 'pg_trigger'::regclass AND d.objid = t.oid AND d.refclassid = 'pg_trigger'::regclass)`

// CockroachDB has triggers, which the app does not read yet.
func (c *conn) Triggers(ctx context.Context, schema string) ([]driver.Trigger, error) {
	if c.cockroach {
		return nil, nil
	}
	rows, err := c.read(ctx, `
		SELECT t.tgname, c.relname
		FROM pg_trigger t JOIN pg_class c ON c.oid = t.tgrelid JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = $1 AND `+ownTriggers+`
		ORDER BY 1, 2`, schema)
	if err != nil {
		return nil, err
	}
	triggers := make([]driver.Trigger, len(rows))
	for i, r := range rows {
		triggers[i] = driver.Trigger{Name: string(r[0]), Table: string(r[1])}
	}
	return triggers, nil
}

func (c *conn) Trigger(ctx context.Context, schema string, t driver.Trigger) (string, error) {
	if c.cockroach {
		return "", fmt.Errorf("the app does not read the triggers of CockroachDB yet: run SHOW CREATE TRIGGER for %q in a query", t.Name)
	}
	rows, err := c.read(ctx, `
		SELECT pg_get_triggerdef(t.oid)
		FROM pg_trigger t JOIN pg_class c ON c.oid = t.tgrelid JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = $1 AND c.relname = $2 AND t.tgname = $3`, schema, t.Table, t.Name)
	if err != nil {
		return "", err
	}
	if len(rows) == 0 {
		return "", fmt.Errorf("%q has no trigger %q on %q anymore: refresh the connection", schema, t.Name, t.Table)
	}
	return string(rows[0][0]), nil
}

func (c *conn) Sequences(ctx context.Context, schema string) ([]string, error) {
	rows, err := c.read(ctx, `
		SELECT c.relname FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = $1 AND c.relkind = 'S' ORDER BY 1`, schema)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(rows))
	for i, r := range rows {
		names[i] = string(r[0])
	}
	return names, nil
}

func (c *conn) Sequence(ctx context.Context, schema, name string) (string, error) {
	gone := fmt.Errorf("%q has no sequence %q anymore: refresh the connection", schema, name)
	if c.cockroach {
		return c.cockroachSequence(ctx, schema, name, gone)
	}
	// last_value is NULL for a sequence that has given no value, and for one the user may not read.
	// owner is the column the sequence goes with: 'a' for one it is owned by, as that of a serial column, and 'i' for an identity column, whose sequence no statement creates apart from it.
	rows, err := c.read(ctx, `
		SELECT format('CREATE SEQUENCE %I.%I AS %s START WITH %s INCREMENT BY %s MINVALUE %s MAXVALUE %s CACHE %s%s',
				s.schemaname, s.sequencename, s.data_type, s.start_value, s.increment_by, s.min_value, s.max_value, s.cache_size,
				CASE WHEN s.cycle THEN ' CYCLE' ELSE '' END),
			CASE WHEN s.last_value IS NOT NULL THEN
				format('SELECT setval(%L, %s, true);', format('%I.%I', s.schemaname, s.sequencename), s.last_value) END,
			o.deptype, o.owner
		FROM pg_sequences s
		LEFT JOIN LATERAL (
			SELECT d.deptype, format('%I.%I.%I', tn.nspname, t.relname, a.attname) AS owner
			FROM pg_class c
			JOIN pg_namespace n ON n.oid = c.relnamespace
			JOIN pg_depend d ON d.classid = 'pg_class'::regclass AND d.objid = c.oid
				AND d.refclassid = 'pg_class'::regclass AND d.deptype IN ('a', 'i')
			JOIN pg_class t ON t.oid = d.refobjid
			JOIN pg_namespace tn ON tn.oid = t.relnamespace
			JOIN pg_attribute a ON a.attrelid = t.oid AND a.attnum = d.refobjsubid
			WHERE n.nspname = s.schemaname AND c.relname = s.sequencename AND c.relkind = 'S'
			LIMIT 1) o ON true
		WHERE s.schemaname = $1 AND s.sequencename = $2`, schema, name)
	if err != nil {
		return "", err
	}
	if len(rows) == 0 {
		return "", gone
	}
	r := rows[0]
	return sequenceText(string(r[0]), string(r[1]), string(r[2]), string(r[3])), nil
}

// sequenceText puts together what is read of a sequence: the statement that creates it without its end, the one that sets it or "", and the column it goes with, which dependency says how, or "" for none.
func sequenceText(create, set, dependency, owner string) string {
	var b strings.Builder
	switch dependency {
	case "i":
		b.WriteString("-- The sequence of the identity column " + owner + ", which is created with the column.\n")
	case "a":
		create += " OWNED BY " + owner
	}
	b.WriteString(create + ";")
	if set != "" {
		b.WriteString("\n" + set)
	}
	return b.String()
}

// CockroachDB writes the statement itself, and names the type of a sequence by a number where PostgreSQL writes it.
func (c *conn) cockroachSequence(ctx context.Context, schema, name string, gone error) (string, error) {
	rows, err := c.read(ctx, "SELECT create_statement FROM [SHOW CREATE SEQUENCE "+Driver{}.QuoteIdent(schema)+"."+Driver{}.QuoteIdent(name)+"]")
	if err != nil {
		return "", err
	}
	if len(rows) == 0 {
		return "", gone
	}
	text := ended(string(rows[0][0]))
	state, err := c.read(ctx, `
		SELECT format('SELECT setval(%L, %s, true);', format('%I.%I', schemaname, sequencename), last_value)
		FROM pg_sequences WHERE schemaname = $1 AND sequencename = $2 AND last_value IS NOT NULL`, schema, name)
	if err != nil {
		return "", err
	}
	if len(state) > 0 {
		text += "\n" + string(state[0][0])
	}
	return text, nil
}

// The roles of the server itself, which start with pg_, are left out.
func (c *conn) Roles(ctx context.Context) ([]driver.Role, error) {
	rows, err := c.read(ctx, `SELECT rolname FROM pg_roles WHERE rolname NOT LIKE 'pg\_%' ORDER BY 1`)
	if err != nil {
		return nil, err
	}
	roles := make([]driver.Role, len(rows))
	for i, r := range rows {
		roles[i].Name = string(r[0])
	}
	return roles, nil
}

// The server has no statement that writes a role, so this writes one from its attributes, the roles it is a member of, and what it was granted on the tables of the database of the session.
// What it may do in other databases, and on what is not a table, is left out.
func (c *conn) Grants(ctx context.Context, r driver.Role) (string, error) {
	rows, err := c.read(ctx, `
		SELECT rolcanlogin, rolsuper, rolcreatedb, rolcreaterole, rolreplication, rolbypassrls, rolinherit, rolconnlimit, rolvaliduntil
		FROM pg_roles WHERE rolname = $1`, r.Name)
	if err != nil {
		return "", err
	}
	if len(rows) == 0 {
		return "", fmt.Errorf("role %q does not exist anymore: refresh the connection", r.Name)
	}
	name := Driver{}.QuoteIdent(r.Name)
	var b strings.Builder
	b.WriteString(createRole(name, rows[0]))

	// A role can be granted another by more than one role, which is one membership to show.
	rows, err = c.read(ctx, `
		SELECT DISTINCT g.rolname FROM pg_auth_members m
		JOIN pg_roles g ON g.oid = m.roleid JOIN pg_roles u ON u.oid = m.member
		WHERE u.rolname = $1 ORDER BY 1`, r.Name)
	if err != nil {
		return "", err
	}
	for _, row := range rows {
		b.WriteString("GRANT " + Driver{}.QuoteIdent(string(row[0])) + " TO " + name + ";\n")
	}

	// What a role may do on its own tables is not a grant, and would be a line for each of them.
	// CockroachDB names no grantor, so its owners get those lines.
	// One privilege granted by two roles is one to show, and is told apart before string_agg, which CockroachDB gives no DISTINCT with an order.
	rows, err = c.read(ctx, `
		SELECT table_schema, table_name, string_agg(privilege_type, ', ' ORDER BY privilege_type)
		FROM (
			SELECT DISTINCT table_schema, table_name, privilege_type
			FROM information_schema.table_privileges
			WHERE grantee = $1 AND grantor IS DISTINCT FROM grantee) AS granted
		GROUP BY 1, 2 ORDER BY 1, 2`, r.Name)
	if err != nil {
		return "", err
	}
	for _, row := range rows {
		b.WriteString("GRANT " + string(row[2]) + " ON " + Driver{}.QuoteIdent(string(row[0])) + "." + Driver{}.QuoteIdent(string(row[1])) + " TO " + name + ";\n")
	}
	return b.String(), nil
}

// createRole writes the statement that creates the role named name, already quoted, from row: the columns of pg_roles that Grants reads, in its order.
func createRole(name string, row [][]byte) string {
	var b strings.Builder
	b.WriteString("CREATE ROLE " + name + " WITH")
	// Each attribute is written when it is not what CREATE ROLE gives by itself, but for LOGIN, which tells a user from a role.
	for i, attr := range []struct{ set, unset string }{
		{"LOGIN", "NOLOGIN"}, {"SUPERUSER", ""}, {"CREATEDB", ""}, {"CREATEROLE", ""}, {"REPLICATION", ""}, {"BYPASSRLS", ""}, {"", "NOINHERIT"},
	} {
		word := attr.unset
		if string(row[i]) == "t" {
			word = attr.set
		}
		if word != "" {
			b.WriteString(" " + word)
		}
	}
	if limit := string(row[7]); row[7] != nil && limit != "-1" {
		b.WriteString(" CONNECTION LIMIT " + limit)
	}
	if row[8] != nil {
		b.WriteString(" VALID UNTIL " + Driver{}.QuoteString(string(row[8])))
	}
	b.WriteString(";\n")
	return b.String()
}

func (c *conn) Describe(ctx context.Context, schema, table string) (*driver.TableInfo, error) {
	rows, err := c.read(ctx, `
		SELECT c.oid, c.relkind,
			CASE WHEN c.relkind IN ('v', 'm') THEN pg_get_viewdef(c.oid, true) END
		FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = $1 AND c.relname = $2`, schema, table)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("table %s.%s does not exist", schema, table)
	}
	oid, relkind, viewDef := string(rows[0][0]), string(rows[0][1]), string(rows[0][2])
	name := Driver{}.QuoteIdent(schema) + "." + Driver{}.QuoteIdent(table)
	info := &driver.TableInfo{}

	// serial names the sequence a column owns, which is what makes its nextval default a serial column.
	// Only a table is asked for one: CockroachDB refuses the question about a view.
	primary := "EXISTS (SELECT 1 FROM pg_index i WHERE i.indrelid = a.attrelid AND i.indisprimary AND a.attnum = ANY (i.indkey))"
	rows, err = c.read(ctx, `
		SELECT a.attname, format_type(a.atttypid, a.atttypmod), a.attnotnull, pg_get_expr(d.adbin, d.adrelid),
			`+primary+`,
			a.attidentity, a.attgenerated, CASE WHEN $3::text IN ('r', 'p') THEN pg_get_serial_sequence($2, a.attname) END,
			a.atttypid, (SELECT json_agg(e.enumlabel ORDER BY e.enumsortorder)::text FROM pg_enum e WHERE e.enumtypid = a.atttypid)
		FROM pg_attribute a
		LEFT JOIN pg_attrdef d ON d.adrelid = a.attrelid AND d.adnum = a.attnum
		WHERE a.attrelid = $1::oid AND a.attnum > 0 AND NOT a.attisdropped AND `+c.shown("a", primary)+`
		ORDER BY a.attnum`, oid, name, relkind)
	if err != nil {
		return nil, err
	}
	var defs, post []string
	for _, r := range rows {
		typ, _ := strconv.ParseUint(string(r[8]), 10, 32)
		col := driver.ColumnInfo{
			Name:       string(r[0]),
			Type:       string(r[1]),
			Nullable:   string(r[2]) == "f",
			Default:    driver.Value{Text: string(r[3]), Null: r[3] == nil},
			PrimaryKey: string(r[4]) == "t",
			// An identity column takes a value unless it is GENERATED ALWAYS, which attidentity writes as a.
			Generated: string(r[6]) != "" || string(r[5]) == "a",
			Values:    valuesOf(uint32(typ), r[9]),
			TimeOnly:  timeOnly(uint32(typ)),
		}
		info.Columns = append(info.Columns, col)

		quoted := Driver{}.QuoteIdent(col.Name)
		identity, sequence := string(r[5]), string(r[7])
		serial := sequence != "" && identity == "" && strings.HasPrefix(col.Default.Text, "nextval(")
		def := quoted + " " + col.Type
		switch {
		case string(r[6]) != "":
			def += " GENERATED ALWAYS AS (" + col.Default.Text + ") STORED"
		case identity != "":
			def += " GENERATED BY DEFAULT AS IDENTITY"
			if identity == "a" {
				def = quoted + " " + col.Type + " GENERATED ALWAYS AS IDENTITY"
			}
		case serial:
			def = quoted + " " + serialType(col.Type)
		case !col.Default.Null:
			def += " DEFAULT " + col.Default.Text
		}
		if !col.Nullable && !serial {
			def += " NOT NULL"
		}
		defs = append(defs, "    "+def)
	}

	rows, err = c.read(ctx, `
		SELECT ic.relname, i.indisunique, i.indisprimary,
			(SELECT string_agg(pg_get_indexdef(i.indexrelid, k, true), ', ' ORDER BY k) FROM generate_series(1, i.indnkeyatts) AS k),
			CASE WHEN NOT EXISTS (SELECT 1 FROM pg_constraint con WHERE con.conindid = i.indexrelid) THEN pg_get_indexdef(i.indexrelid) END
		FROM pg_index i JOIN pg_class ic ON ic.oid = i.indexrelid
		WHERE i.indrelid = $1::oid
		ORDER BY i.indisprimary DESC, ic.relname`, oid)
	if err != nil {
		return nil, err
	}
	var indexes []string
	for _, r := range rows {
		info.Indexes = append(info.Indexes, driver.Index{
			Name:    string(r[0]),
			Unique:  string(r[1]) == "t",
			Primary: string(r[2]) == "t",
			Columns: string(r[3]),
		})
		// An index that backs a constraint is created with it.
		if r[4] != nil {
			indexes = append(indexes, string(r[4])+";")
		}
	}

	rows, err = c.read(ctx, `
		SELECT con.conname, con.contype, pg_get_constraintdef(con.oid, true),
			(SELECT string_agg(a.attname, ', ' ORDER BY k.ord) FROM unnest(con.conkey) WITH ORDINALITY AS k(attnum, ord)
				JOIN pg_attribute a ON a.attrelid = con.conrelid AND a.attnum = k.attnum),
			fn.nspname, fc.relname,
			(SELECT string_agg(a.attname, ', ' ORDER BY k.ord) FROM unnest(con.confkey) WITH ORDINALITY AS k(attnum, ord)
				JOIN pg_attribute a ON a.attrelid = con.confrelid AND a.attnum = k.attnum)
		FROM pg_constraint con
		LEFT JOIN pg_class fc ON fc.oid = con.confrelid
		LEFT JOIN pg_namespace fn ON fn.oid = fc.relnamespace
		WHERE con.conrelid = $1::oid AND con.contype IN ('p', 'u', 'c', 'x', 'f')
		ORDER BY con.contype = 'f', con.contype <> 'p', con.conname`, oid)
	if err != nil {
		return nil, err
	}
	var constraints []string
	for _, r := range rows {
		add := "ALTER TABLE " + name + " ADD CONSTRAINT " + Driver{}.QuoteIdent(string(r[0])) + " " + string(r[2]) + ";"
		if string(r[1]) != "f" {
			constraints = append(constraints, add)
			continue
		}
		post = append(post, add)
		info.ForeignKeys = append(info.ForeignKeys, driver.ForeignKey{
			Name:       string(r[0]),
			Columns:    string(r[3]),
			RefSchema:  string(r[4]),
			RefTable:   string(r[5]),
			RefColumns: string(r[6]),
		})
	}

	var ddl []string
	switch relkind {
	case "v":
		ddl = append(ddl, "CREATE VIEW "+name+" AS\n"+viewDef)
	case "m":
		ddl = append(ddl, "CREATE MATERIALIZED VIEW "+name+" AS\n"+viewDef)
	default:
		ddl = append(ddl, "CREATE TABLE "+name+" (\n"+strings.Join(defs, ",\n")+"\n);")
		ddl = append(ddl, constraints...)
	}
	ddl = append(ddl, indexes...)
	ddl = append(ddl, post...)
	info.DDL = strings.Join(ddl, "\n")
	// CockroachDB writes the statement itself, with what PostgreSQL's tables have no place for, such as column families.
	if c.cockroach {
		rows, err := c.read(ctx, "SELECT create_statement FROM [SHOW CREATE "+name+"]")
		if err != nil {
			return nil, err
		}
		if len(rows) > 0 {
			info.DDL = ended(string(rows[0][0]))
		}
	}
	return info, nil
}

// CockroachDB ends the statement with a semicolon or with none, by its version.
func ended(statement string) string {
	return strings.TrimSuffix(strings.TrimSpace(statement), ";") + ";"
}

func serialType(typ string) string {
	switch typ {
	case "smallint":
		return "smallserial"
	case "bigint":
		return "bigserial"
	}
	return "serial"
}

func (c *conn) References(ctx context.Context, schema, table string) ([]driver.Reference, error) {
	rows, err := c.read(ctx, `
		SELECT n.nspname, c.relname, con.conname,
			(SELECT string_agg(a.attname, ', ' ORDER BY k.ord) FROM unnest(con.conkey) WITH ORDINALITY AS k(attnum, ord)
				JOIN pg_attribute a ON a.attrelid = con.conrelid AND a.attnum = k.attnum),
			(SELECT string_agg(a.attname, ', ' ORDER BY k.ord) FROM unnest(con.confkey) WITH ORDINALITY AS k(attnum, ord)
				JOIN pg_attribute a ON a.attrelid = con.confrelid AND a.attnum = k.attnum)
		FROM pg_constraint con
		JOIN pg_class c ON c.oid = con.conrelid
		JOIN pg_namespace n ON n.oid = c.relnamespace
		JOIN pg_class fc ON fc.oid = con.confrelid
		JOIN pg_namespace fn ON fn.oid = fc.relnamespace
		WHERE con.contype = 'f' AND fn.nspname = $1 AND fc.relname = $2
		ORDER BY n.nspname, c.relname, con.conname`, schema, table)
	if err != nil {
		return nil, err
	}
	refs := make([]driver.Reference, len(rows))
	for i, r := range rows {
		refs[i] = driver.Reference{Schema: string(r[0]), Table: string(r[1]), Name: string(r[2]), Columns: string(r[3]), RefColumns: string(r[4])}
	}
	return refs, nil
}

func (c *conn) Diagram(ctx context.Context, schema string) (*driver.SchemaDiagram, error) {
	rows, err := c.read(ctx, `
		SELECT c.relname, a.attname, format_type(a.atttypid, a.atttypmod), COALESCE(a.attnum = ANY (i.indkey), false)
		FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		JOIN pg_attribute a ON a.attrelid = c.oid AND a.attnum > 0 AND NOT a.attisdropped
		LEFT JOIN pg_index i ON i.indrelid = c.oid AND i.indisprimary
		WHERE n.nspname = $1 AND c.relkind IN ('r', 'p') AND `+c.shown("a", "COALESCE(a.attnum = ANY (i.indkey), false)")+`
		ORDER BY c.relname, a.attnum`, schema)
	if err != nil {
		return nil, err
	}
	d := &driver.SchemaDiagram{}
	for _, r := range rows {
		name := string(r[0])
		if n := len(d.Tables); n == 0 || d.Tables[n-1].Name != name {
			d.Tables = append(d.Tables, driver.DiagramTable{Name: name})
		}
		t := &d.Tables[len(d.Tables)-1]
		t.Columns = append(t.Columns, driver.ColumnInfo{Name: string(r[1]), Type: string(r[2]), PrimaryKey: string(r[3]) == "t"})
	}

	rows, err = c.read(ctx, `
		SELECT c.relname, con.conname,
			(SELECT string_agg(a.attname, ', ' ORDER BY k.ord) FROM unnest(con.conkey) WITH ORDINALITY AS k(attnum, ord)
				JOIN pg_attribute a ON a.attrelid = con.conrelid AND a.attnum = k.attnum),
			fn.nspname, fc.relname,
			(SELECT string_agg(a.attname, ', ' ORDER BY k.ord) FROM unnest(con.confkey) WITH ORDINALITY AS k(attnum, ord)
				JOIN pg_attribute a ON a.attrelid = con.confrelid AND a.attnum = k.attnum)
		FROM pg_constraint con
		JOIN pg_class c ON c.oid = con.conrelid
		JOIN pg_namespace n ON n.oid = c.relnamespace
		JOIN pg_class fc ON fc.oid = con.confrelid
		JOIN pg_namespace fn ON fn.oid = fc.relnamespace
		WHERE con.contype = 'f' AND n.nspname = $1
		ORDER BY c.relname, con.conname`, schema)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		d.ForeignKeys = append(d.ForeignKeys, driver.DiagramForeignKey{
			Table:      string(r[0]),
			ForeignKey: driver.ForeignKey{Name: string(r[1]), Columns: string(r[2]), RefSchema: string(r[3]), RefTable: string(r[4]), RefColumns: string(r[5])},
		})
	}
	return d, nil
}

func (c *conn) Catalog(ctx context.Context, schema string) ([]driver.CatalogTable, error) {
	rows, err := c.read(ctx, `
		SELECT c.relname, c.relkind, a.attname, format_type(a.atttypid, a.atttypmod)
		FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		JOIN pg_attribute a ON a.attrelid = c.oid AND a.attnum > 0 AND NOT a.attisdropped
		WHERE n.nspname = $1 AND c.relkind IN ('r', 'p', 'f', 'v', 'm') AND `+c.shown("a", "false")+`
		ORDER BY c.relname, a.attnum`, schema)
	if err != nil {
		return nil, err
	}
	var tables []driver.CatalogTable
	for _, r := range rows {
		name := string(r[0])
		if n := len(tables); n == 0 || tables[n-1].Name != name {
			table := driver.CatalogTable{Name: name}
			switch string(r[1]) {
			case "v":
				table.Kind = driver.KindView
			case "m":
				table.Kind = driver.KindMaterializedView
			}
			tables = append(tables, table)
		}
		t := &tables[len(tables)-1]
		t.Columns = append(t.Columns, driver.ColumnInfo{Name: string(r[2]), Type: string(r[3])})
	}
	return tables, nil
}

func (c *conn) names(ctx context.Context, sql string) ([]string, error) {
	rows, err := c.read(ctx, sql)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(rows))
	for i, r := range rows {
		names[i] = string(r[0])
	}
	return names, nil
}

func (c *conn) read(ctx context.Context, sql string, args ...string) ([][][]byte, error) {
	params := make([][]byte, len(args))
	for i, a := range args {
		params[i] = []byte(a)
	}
	res := c.pg.ExecParams(ctx, sql, params, nil, nil, nil).Read()
	if res.Err != nil {
		return nil, wrapErr(ctx, res.Err)
	}
	return res.Rows, nil
}

// The parameters go as text of no declared type, so the server reads each as the type of the column it meets.
func (c *conn) Exec(ctx context.Context, sql string, args ...driver.Value) (int64, error) {
	params := make([][]byte, len(args))
	for i, a := range args {
		if !a.Null {
			params[i] = append([]byte{}, a.Text...)
		}
	}
	res := c.pg.ExecParams(ctx, sql, params, nil, nil, nil).Read()
	return res.CommandTag.RowsAffected(), wrapErr(ctx, res.Err)
}

// Not CONCURRENTLY, which needs a unique index on the view and is refused without one.
func (c *conn) Refresh(ctx context.Context, schema, name string) error {
	_, err := c.Exec(ctx, "REFRESH MATERIALIZED VIEW "+Driver{}.QuoteIdent(schema)+"."+Driver{}.QuoteIdent(name))
	return err
}

func (c *conn) Query(ctx context.Context, sql string) (driver.Results, error) {
	ctx, cancel := context.WithCancel(ctx)
	bytes := c.pg.ParameterStatus("client_encoding") == "SQL_ASCII"
	return &results{ctx: ctx, cancel: cancel, sql: sql, bytes: bytes, mrr: c.pg.Exec(ctx, sql)}, nil
}

type results struct {
	ctx    context.Context
	cancel context.CancelFunc
	// sql is the text that was sent, in which an error is placed.
	sql string
	// bytes is set when the server counts the position of an error in bytes of sql, not in characters.
	bytes bool
	mrr   *pgconn.MultiResultReader
	rr    *pgconn.ResultReader

	cols   []driver.Column
	row    []driver.Value
	tag    pgconn.CommandTag
	err    error
	closed bool
}

// The server answers a text of several statements once it has run the last, unless the rows fill what it sends at a time.
func (r *results) Batched() bool { return true }

func (r *results) NextResultSet() bool {
	if r.closed || r.err != nil {
		return false
	}
	r.finish()
	r.cols, r.row, r.tag = nil, nil, pgconn.CommandTag{}
	if r.err != nil {
		return false
	}
	if !r.mrr.NextResult() {
		r.Close()
		return false
	}
	r.rr = r.mrr.ResultReader()
	fds := r.rr.FieldDescriptions()
	r.cols = make([]driver.Column, len(fds))
	for i, fd := range fds {
		r.cols[i] = driver.Column{Name: fd.Name, Type: typeName(fd.DataTypeOID), Kind: kindOf(fd.DataTypeOID)}
	}
	return true
}

func (r *results) Next() bool {
	if r.rr == nil {
		return false
	}
	if !r.rr.NextRow() {
		r.finish()
		return false
	}
	raw := r.rr.Values()
	r.row = make([]driver.Value, len(raw))
	for i, v := range raw {
		if v == nil {
			r.row[i].Null = true
		} else {
			r.row[i].Text = string(v)
		}
	}
	return true
}

func (r *results) finish() {
	if r.rr == nil {
		return
	}
	tag, err := r.rr.Close()
	r.rr = nil
	r.tag = tag
	if err != nil && r.err == nil {
		r.err = placed(wrapErr(r.ctx, err), r.sql, r.bytes)
	}
}

func (r *results) Columns() []driver.Column { return r.cols }
func (r *results) Row() []driver.Value      { return r.row }
func (r *results) Command() string          { return r.tag.String() }
func (r *results) RowsAffected() int64      { return r.tag.RowsAffected() }
func (r *results) Err() error               { return r.err }

func (r *results) Close() error {
	if r.closed {
		return r.err
	}
	r.closed = true
	abandoned := r.rr != nil && r.err == nil
	if abandoned {
		r.cancel()
	}
	err := r.mrr.Close()
	if err != nil && r.err == nil && !abandoned {
		r.err = placed(wrapErr(r.ctx, err), r.sql, r.bytes)
	}
	r.rr = nil
	r.cancel()
	return r.err
}

func wrapErr(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return fmt.Errorf("%w: %v", ctx.Err(), err)
	}
	if pe, ok := errors.AsType[*pgconn.PgError](err); ok {
		return &driver.Error{
			Code:     pe.Code,
			Message:  pe.Message,
			Detail:   pe.Detail,
			Hint:     pe.Hint,
			Position: int(pe.Position),
		}
	}
	return err
}

// placed gives an error of a run of sql a position that counts the characters of sql, whatever the server sent.
// A server whose client encoding is SQL_ASCII, which bytes says, counts bytes.
// CockroachDB sends no position, and writes the place of a syntax error in the detail instead:
// the statement from its first word to the end of the line of the error, and a caret under the byte of that line the error is at.
// Where the detail is not written so, or no statement of sql starts as it does, the error stays without a place.
func placed(err error, sql string, bytes bool) error {
	e, ok := errors.AsType[*driver.Error](err)
	if !ok {
		return err
	}
	if e.Position != 0 {
		if at := e.Position - 1; bytes && at <= len(sql) {
			e.Position = utf8.RuneCountInString(sql[:at]) + 1
		}
		return e
	}
	text, ok := strings.CutPrefix(e.Detail, "source SQL:\n")
	end := strings.LastIndexByte(text, '\n')
	if !ok || end <= 0 {
		return err
	}
	shown, caret := text[:end], text[end+1:]
	col := strings.IndexByte(caret, '^')
	if col < 0 || strings.Trim(caret, " ^") != "" {
		return err
	}
	for _, span := range dialect.Statements(sql) {
		at := span.Start + lead(sql[span.Start:span.End])
		rest, ok := strings.CutPrefix(sql[at:span.End], shown)
		// What is shown ends with a line, so a statement that goes on in that line is another one.
		if line, _, _ := strings.Cut(rest, "\n"); !ok || strings.Trim(line, " \t\r;") != "" {
			continue
		}
		at += strings.LastIndexByte(shown, '\n') + 1 + col
		if at > len(sql) {
			return err
		}
		e.Position = utf8.RuneCountInString(sql[:at]) + 1
		return e
	}
	return err
}

// lead returns how many bytes of spaces and comments a statement starts with.
func lead(text string) int {
	at := 0
	for {
		rest := strings.TrimLeft(text[at:], " \t\r\n")
		at = len(text) - len(rest)
		var end int
		switch {
		case strings.HasPrefix(rest, "--"):
			end = strings.IndexByte(rest, '\n')
		case strings.HasPrefix(rest, "/*"):
			if end = strings.Index(rest, "*/"); end >= 0 {
				end++
			}
		default:
			return at
		}
		if end < 0 {
			return len(text)
		}
		at += end + 1
	}
}

var typeMap = pgtype.NewMap()

func typeName(oid uint32) string {
	if t, ok := typeMap.TypeForOID(oid); ok {
		return t.Name
	}
	return "oid " + strconv.FormatUint(uint64(oid), 10)
}

// valuesOf returns the values a column of the type oid takes.
// labels are those of an enum, as the JSON array the server made of them, and nil for any other type.
// A boolean takes the two letters the server writes one as, which it reads back too.
func valuesOf(oid uint32, labels []byte) []string {
	if oid == pgtype.BoolOID {
		return []string{"t", "f"}
	}
	var values []string
	// A type that is no enum has no labels, which are then NULL.
	if json.Unmarshal(labels, &values) != nil {
		return nil
	}
	return values
}

func timeOnly(oid uint32) bool {
	return oid == pgtype.TimeOID || oid == pgtype.TimetzOID
}

func kindOf(oid uint32) driver.ColumnKind {
	switch oid {
	case pgtype.Int2OID, pgtype.Int4OID, pgtype.Int8OID, pgtype.Float4OID, pgtype.Float8OID,
		pgtype.NumericOID, pgtype.OIDOID:
		return driver.KindNumber
	case pgtype.BoolOID:
		return driver.KindBool
	case pgtype.DateOID, pgtype.TimeOID, pgtype.TimetzOID, pgtype.TimestampOID, pgtype.TimestamptzOID:
		return driver.KindTime
	case pgtype.ByteaOID:
		return driver.KindBinary
	case pgtype.JSONOID, pgtype.JSONBOID:
		return driver.KindJSON
	}
	return driver.KindText
}
