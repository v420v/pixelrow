// Package driver defines the common interface that hides differences between databases.
package driver

import (
	"context"
	"errors"
	"sync"
	"time"
)

type Config struct {
	Host     string
	Port     int
	User     string
	Password string
	Database string
	// Path is the file of a database that is one, in place of Host.
	Path string
	// ReadOnly makes the session refuse statements that write.
	ReadOnly bool
	// Options are the driver's own connection parameters, by the names the driver gives them.
	Options map[string]string
	// ServerName is the host the server's certificate is checked against when Host is not the server itself, as the local end of a tunnel is not. "" means Host.
	ServerName string
}

type Driver interface {
	// Open establishes a connection. Canceling ctx aborts the attempt.
	Open(ctx context.Context, cfg Config) (Conn, error)
	QuoteIdent(name string) string
	// QuoteString writes s as the text a query holds a value as, where it cannot be a parameter.
	QuoteString(s string) string
	// Placeholder is how the sql of Conn.Exec writes its nth parameter, counted from 1.
	Placeholder(n int) string
	// Select is the query that reads the rows q asks for, which is what the tab of a table runs.
	// It reports false for a database that takes no condition, order or page: its query reads what it can of the table, and the rest of q is left out.
	// NULL comes after every value of the order, and before them all when descending, wherever the database would put it by itself: it is where the rows read are sorted to.
	Select(q Query) (sql string, paged bool)
	// InsertDefaults is the statement that adds to table, written as the sql names it, a row of defaults alone, which each database writes its own way.
	InsertDefaults(table string) string
	// DefaultPort is the port Open connects to when Config names none.
	DefaultPort() int
	// Statements returns where each statement of text is, without what ends it or the space around it.
	Statements(text string) []Span
	// DefaultSchema is the schema a table named without one is looked up in, on a connection to database. It is "" when there is none.
	DefaultSchema(database string) string
}

// Order is one of the columns the rows of a Query are sorted by.
type Order struct {
	Column     string
	Descending bool
}

// Query is what the tab of a table reads of it.
type Query struct {
	Schema, Table string
	// Where is a condition as the user wrote it, in the SQL of the database, or "" for every row.
	Where string
	// Order is the columns the rows are sorted by, the first of them first, or none for the order of Keys alone.
	Order []Order
	// Keys are the columns of the primary key, which order the rows that Order leaves equal, so that no page repeats or misses a row.
	Keys []string
	// Limit is how many rows are read at most, or 0 for all of them, and Offset how many are passed over first.
	Limit, Offset int
}

// Span is a range of bytes of a text.
type Span struct{ Start, End int }

// Conn is a single database session.
// To read the schema while a query is running, open another Conn.
type Conn interface {
	Ping(ctx context.Context) error

	// Schemas returns the schema names in the connected database.
	Schemas(ctx context.Context) ([]string, error)
	// Tables returns the tables and views in schema, sorted by name.
	Tables(ctx context.Context, schema string) ([]Table, error)
	// Routines returns the functions and procedures of schema, sorted by name. A database that has none returns none.
	Routines(ctx context.Context, schema string) ([]Routine, error)
	// Definition returns the statement that creates r, one of the Routines of schema, as the database writes it.
	Definition(ctx context.Context, schema string, r Routine) (string, error)
	// Sequences returns the names of the sequences of schema, sorted. A database that has none returns none.
	Sequences(ctx context.Context, schema string) ([]string, error)
	// Sequence returns the statement that creates the sequence name, one of the Sequences of schema, ending in a semicolon.
	// A statement that sets the sequence to where it stands follows on a line of its own, when it has given a value and the database tells which.
	Sequence(ctx context.Context, schema, name string) (string, error)
	// Triggers returns the triggers of schema, sorted by name and then by table. A database that has none returns none.
	Triggers(ctx context.Context, schema string) ([]Trigger, error)
	// Trigger returns the statement that creates t, one of the Triggers of schema, as the database writes it.
	Trigger(ctx context.Context, schema string, t Trigger) (string, error)
	// Roles returns the roles and users of the server, sorted by name. A database that has none returns none.
	Roles(ctx context.Context) ([]Role, error)
	// Grants returns statements that say what r, one of the Roles, is and may do, each ending in a semicolon.
	// They are what the database tells of r to the user of the session, which need not be all of it.
	Grants(ctx context.Context, r Role) (string, error)
	Describe(ctx context.Context, schema, table string) (*TableInfo, error)
	// References returns the foreign keys of other tables, and of the table itself, that point at table.
	References(ctx context.Context, schema, table string) ([]Reference, error)
	// Diagram returns the tables of schema with their columns, and the foreign keys between them, read in a fixed number of queries however many tables there are.
	Diagram(ctx context.Context, schema string) (*SchemaDiagram, error)
	// Catalog returns the tables and views of schema, sorted by name, each with the Name and Type of its columns, in one query.
	Catalog(ctx context.Context, schema string) ([]CatalogTable, error)

	// Query runs sql, which may contain multiple statements.
	// Canceling ctx stops the running query on the server.
	// The resulting error matches errors.Is(err, context.Canceled).
	// The Conn stays usable after a cancel.
	Query(ctx context.Context, sql string) (Results, error)

	// Exec runs a single statement with args as its parameters, and returns how many rows it affected.
	Exec(ctx context.Context, sql string, args ...Value) (int64, error)

	Close() error
}

type TableKind int

const (
	KindTable TableKind = iota
	KindView
	KindMaterializedView
)

type Table struct {
	Name string
	Kind TableKind
}

type RoutineKind int

const (
	KindFunction RoutineKind = iota
	KindProcedure
)

type Routine struct {
	Name string
	Kind RoutineKind
	// Args tells apart the routines of one name and Kind, as the types of their arguments the way the database writes them, such as "integer, text".
	// It is "" for a routine that takes nothing, and in a database where Name and Kind are enough to tell one.
	Args string
}

type Trigger struct {
	Name string
	// Table is the table or view the trigger is on, which tells apart the triggers of one name in a database that names them by table.
	Table string
}

// Role is a role or a user of a server, which some databases keep apart and others do not.
type Role struct {
	Name string
	// Host is where a user of this name connects from, in a database that tells its users apart by it, and "" elsewhere.
	Host string
}

// TableInfo is the structure of a table or view.
type TableInfo struct {
	Columns     []ColumnInfo
	Indexes     []Index
	ForeignKeys []ForeignKey
	// DDL holds the statements that create the table, each ending in a semicolon.
	DDL string
}

type ColumnInfo struct {
	Name string
	// Type is the type as the database writes it, with its length or precision, such as "varchar(20)".
	Type     string
	Nullable bool
	// Default is the default as the database writes it, and Null for a column that has none.
	Default    Value
	PrimaryKey bool
	// Generated is set for a column whose value the database computes itself and refuses to be given.
	Generated bool
	// Values are the texts the column takes, in the order of its type, as the labels of an enum or the two of a boolean.
	// nil is a column that takes any value.
	Values []string
	// TimeOnly is set for a column that holds a time of day and no date.
	TimeOnly bool
}

type Index struct {
	Name string
	// Columns lists what the index covers in order, separated by ", ". An entry can be an expression.
	Columns string
	Unique  bool
	Primary bool
}

type ForeignKey struct {
	Name string
	// Columns and RefColumns list the columns in matching order, separated by ", ".
	Columns    string
	RefSchema  string
	RefTable   string
	RefColumns string
}

type CatalogTable struct {
	Name    string
	Kind    TableKind
	Columns []ColumnInfo
}

// SchemaDiagram is what an entity-relationship diagram of a schema draws. Views are left out, as they have no keys.
type SchemaDiagram struct {
	// Tables are sorted by name.
	Tables      []DiagramTable
	ForeignKeys []DiagramForeignKey
}

type DiagramTable struct {
	Name string
	// Columns hold the Name, Type and PrimaryKey of each column, and nothing else.
	Columns []ColumnInfo
}

type DiagramForeignKey struct {
	// Table is the table of the schema that has the foreign key.
	Table string
	ForeignKey
}

// Reference is a foreign key seen from the table it points at.
type Reference struct {
	// Schema and Table name the table that has the foreign key.
	Schema string
	Table  string
	Name   string
	// Columns are those of Table, and RefColumns those they point at, in matching order, separated by ", ".
	Columns    string
	RefColumns string
}

// Results streams the results of a Query, one statement at a time.
//
//	for res.NextResultSet() {
//		cols := res.Columns()
//		for res.Next() {
//			row := res.Row()
//		}
//		tag := res.Command()
//	}
//	err := res.Close()
//
// Always call Close when done.
type Results interface {
	// NextResultSet advances to the next statement's result. Call it before reading the first one too.
	NextResultSet() bool
	// Columns returns the columns of the current result. Empty for statements that return no rows, such as UPDATE.
	Columns() []Column
	Next() bool
	// Row returns the current row. The caller may keep the returned slice.
	Row() []Value
	// Command returns the current statement's command tag, such as "UPDATE 3". Valid after Next returns false.
	Command() string
	// RowsAffected returns the number of rows the current statement affected. Valid after Next returns false.
	RowsAffected() int64
	Err() error
	// Close releases the Conn for the next operation and returns the same error as Err.
	// If rows remain unread, it stops the running query.
	Close() error
}

// ColumnKind is a rough category of a column's values, used to choose alignment and sort order.
type ColumnKind int

const (
	KindText ColumnKind = iota
	KindNumber
	KindBool
	KindTime
	KindBinary
	KindJSON
)

type Column struct {
	Name string
	// Type is the database's type name, such as "int4" or "timestamptz".
	Type string
	Kind ColumnKind
}

// Value is a single cell, holding the text representation the database returned.
// Null tells NULL apart from an empty string.
type Value struct {
	Text string
	Null bool
	// Binary is set when Text is the bytes of the value as 0x and hex digits, which written back as it is would be stored as that text.
	// A driver whose columns hold one type each may leave it unset and say so by the Kind of the column.
	Binary bool
}

// Error is an error returned by the database server.
type Error struct {
	// Code is the database-specific error code (SQLSTATE for PostgreSQL).
	Code    string
	Message string
	Detail  string
	Hint    string
	// Position is the 1-based character offset of the error within sql, or 0 if unknown.
	Position int
}

func (e *Error) Error() string { return e.Message }

// Reaching is what a Conn implements when its session reads one database of a server that has others, which a session of their own reads.
type Reaching interface {
	// OtherDatabases returns the names of the databases of the server that a session can be opened on, without the one of this session, sorted.
	OtherDatabases(ctx context.Context) ([]string, error)
}

// Dumping is what a Conn implements when the program that dumps its database takes by name more than its Tables, as that of MariaDB takes sequences.
type Dumping interface {
	// Dumped returns what a dump of some of schema chooses from, sorted by name: its Tables, and what else the program takes as one.
	Dumped(ctx context.Context, schema string) ([]Table, error)
}

// Refreshing is what a Conn implements when its database keeps the rows of a materialized view until it is told to read them again.
type Refreshing interface {
	// Refresh fills the materialized view name of schema again from what it reads, and returns once it has.
	// It is the plain statement of the database, which may keep the view from being read meanwhile, and a session that is read-only refuses it.
	Refresh(ctx context.Context, schema, name string) error
}

// Scanning is what Results implement when the rows of some result sets are scanned out of the database, each at a cost, as the keys of Redis are.
type Scanning interface {
	// Scanning reports whether the current result set is one of those: a reader stops at the rows it keeps, and does not read on to count the rest.
	Scanning() bool
}

// Batched is what Results implement when the server may hold the results of a text of several statements back until the last has run, as PostgreSQL does.
type Batched interface {
	// Batched reports whether the results are held back so: when one arrives then says nothing of how long its statement took.
	Batched() bool
}

// Activity is what a Conn implements when its server lists its sessions and stops them for another.
type Activity interface {
	// Sessions returns the sessions of the server that the user of this one may see, this one among them.
	Sessions(ctx context.Context) ([]Session, error)
	// CancelQuery stops the statement the session of id runs, and leaves the session connected.
	// id is the ID of one of the Sessions, and goes to the server as a value.
	CancelQuery(ctx context.Context, id string) error
	// TerminateSession closes the session of id, as CancelQuery takes it.
	TerminateSession(ctx context.Context, id string) error
}

// ErrReadOnly is what the Activity of a read-only session answers when asked to stop another.
// The servers would do it, as stopping a session writes nothing, so the drivers refuse themselves.
var ErrReadOnly = errors.New("a read-only connection stops no session: take readonly off to cancel a query or terminate a session")

type Session struct {
	ID       string
	User     string
	Database string
	// State is what the session does, in the words of the database, such as "active" or "Sleep".
	State string
	// Busy is set while the session runs a statement, which Elapsed is how long it has run. Elapsed is 0 without it.
	Busy    bool
	Elapsed time.Duration
	// Query is the text of the statement, which a database may keep of the last one once it ended, or "".
	Query string
	// Own is set for a session this program opened, the one that lists them too.
	Own bool
}

// Locks is what a Conn implements when its server tells which of its sessions waits for a lock that another holds.
type Locks interface {
	// LockWaits returns one wait for each pair of a session that waits for a lock and a session that holds what it waits for.
	// It takes no lock and writes nothing, so a read-only session reads it too.
	LockWaits(ctx context.Context) ([]LockWait, error)
}

type LockWait struct {
	// Waiting is the session that waits, whose Query is the statement that does, and Blocking the one it waits for.
	// The ID of either is one the Activity of the same Conn stops.
	Waiting, Blocking Session
	// Timed is set when the server says how long the wait has lasted, which Waited then is.
	Timed  bool
	Waited time.Duration
	// Table is the table the lock is on, after its schema and a dot, or "" when the server does not tell.
	Table string
	// Kind is the kind of the lock, in the words of the database, such as "transactionid ShareLock" or "RECORD X".
	Kind string
}

// Sizes is what a Conn implements when its server tells how much a table and its indexes take.
type Sizes interface {
	// Size returns what table of schema takes, or nil for what stores nothing, as a view.
	// It reads what the server keeps and counts nothing itself, so a read-only session reads it too.
	Size(ctx context.Context, schema, table string) (*TableSize, error)
}

// Figure is a number a server may not give: its zero value is one it did not.
type Figure struct {
	N     int64
	Known bool
}

// TableSize is what a table takes, in bytes but for Rows.
type TableSize struct {
	// Rows is how many rows the server estimates, which it does not count.
	Rows Figure
	// Total is the sum of Data and Indexes.
	Data, Indexes, Total Figure
	// Index holds the bytes of each index by its Name in TableInfo. An index that is not in it has a size the server does not give.
	Index map[string]int64
}

// Opened keeps the ids of the sessions a driver has open, for its Activity to tell them from the sessions of others.
// Its zero value holds none, and it is safe from any goroutine.
type Opened struct {
	// mu guards ids.
	mu sync.Mutex
	// ids holds the ids by the address of their server, as two servers give the same ids.
	ids map[string]map[string]bool
}

func (o *Opened) Add(server, id string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.ids == nil {
		o.ids = map[string]map[string]bool{}
	}
	if o.ids[server] == nil {
		o.ids[server] = map[string]bool{}
	}
	o.ids[server][id] = true
}

// Remove is called as the session closes, as the server gives its id to another afterwards.
func (o *Opened) Remove(server, id string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	delete(o.ids[server], id)
	if len(o.ids[server]) == 0 {
		delete(o.ids, server)
	}
}

func (o *Opened) Has(server, id string) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.ids[server][id]
}
