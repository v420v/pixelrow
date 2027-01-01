package tools

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
)

// Content is which part of the tables a dump holds.
type Content int

const (
	StructureAndData Content = iota
	StructureOnly
	DataOnly
)

type DumpOptions struct {
	// Target's Database is the database to connect to. PostgreSQL needs it, and MySQL takes Schema instead.
	Target

	// Schema is the schema to dump: for MySQL, a database.
	Schema string
	// Tables limits the dump to these tables of Schema. Empty dumps all of it.
	Tables  []string
	Content Content
	// Drop adds statements that drop each object before creating it, so the dump replaces what a database has.
	Drop bool
	// Extras turns the tool's own options on, by the Key of the Extra.
	Extras map[string]bool
	// Custom asks for an archive in the tool's own format, which only its own program restores, in place of SQL.
	Custom bool
}

// Extra is an option of one tool, offered as a check box.
type Extra struct {
	Key     string
	Label   string
	Default bool
	// WholeSchema marks an option that only applies when all of a schema is dumped.
	WholeSchema bool
	// SQLOnly marks an option the tool ignores when it writes an archive, where it is asked of the restore.
	SQLOnly bool
}

type Dumper struct {
	Name   string
	Extras []Extra
	// NoDrop marks a tool whose dump cannot drop what it creates, so that Drop is not offered.
	NoDrop bool
	// Custom marks a tool that can write an archive of its own, so that the format is offered.
	Custom bool
	// command returns the arguments and the environment for o. The password goes in the environment, never in the arguments, which other users of the machine can list.
	command func(o DumpOptions) (args, env []string)
	// explain, if not nil, returns what the tool said of a failure with what to do about it, where its words alone do not tell.
	explain func(msg string) string
}

// Dumpers maps a connection's kind to the program that dumps it.
var Dumpers = map[string]*Dumper{
	"mysql": {Name: "mysqldump", Extras: mysqlExtras, command: mysqldump},
	// MySQL's mysqldump asks a MariaDB server for tables it does not have, so MariaDB is dumped with its own.
	"mariadb": {Name: "mariadb-dump", Extras: mysqlExtras, command: mariadbDump},
	// TiDB has no routines, events or triggers to dump, and reads its tables at one moment its own way.
	"tidb":     {Name: "mysqldump", Extras: tidbExtras, command: tidbDump, explain: tidbExplain},
	"postgres": {Name: "pg_dump", Extras: pgExtras, Custom: true, command: pgDump},
	// CockroachDB answers pg_dump as PostgreSQL would once asked to, and names the version of PostgreSQL that pg_dump must be at least.
	// What pg_dump writes to drop a table takes its constraints off first, which CockroachDB refuses of a table whose schema is locked, as its tables are made.
	"cockroach": {Name: "pg_dump", Extras: pgExtras, NoDrop: true, command: cockroachDump},
	"sqlite":    {Name: "sqlite3", command: sqliteDump},
}

var mysqlExtras = []Extra{
	{Key: "routines", Label: "Stored procedures, functions and events", Default: true, WholeSchema: true},
	{Key: "triggers", Label: "Triggers", Default: true},
}

func mysqldump(o DumpOptions) (args, env []string) {
	// Since mysqldump 8.0.32, it reads the GTIDs of a server that has them under FLUSH TABLES WITH READ LOCK, which RDS refuses to every user.
	// So the dump holds no GTID_PURGED, and cannot seed a GTID replica.
	return mysqlDumpArgs(o, oneTransaction, append([]string{"--set-gtid-purged=OFF"}, mysqlTLS(o.Target)...))
}

func mariadbDump(o DumpOptions) (args, env []string) {
	return mysqlDumpArgs(o, oneTransaction, mariadbTLS(o.Target))
}

// oneTransaction gives a consistent copy of InnoDB tables without locking them.
var oneTransaction = []string{"--single-transaction"}

var tidbExtras = []Extra{
	{Key: "snapshot", Label: "Read every table as it was when the dump started", Default: true},
}

// tidbDump reads the tables without the transaction of --single-transaction: TiDB ends it at the UNLOCK TABLES mysqldump sends next, and then fails the dump for the savepoint that went with it.
// What holds the tables to one state is the session itself, set to read the moment the dump starts, to the second.
// A cluster keeps what a moment saw for its tidb_gc_life_time, ten minutes unless set, and a server without TiKV keeps none, so the snapshot can be turned off.
func tidbDump(o DumpOptions) (args, env []string) {
	o.Target = tidbTarget(o.Target)
	read := []string{"--skip-lock-tables"}
	if o.Extras["snapshot"] {
		read = append(read, "--init-command=SET SESSION tidb_snapshot = NOW()")
	}
	return mysqlDumpArgs(o, read, mysqlTLS(o.Target))
}

// tidbExplain tells of a dump that failed for its snapshot that it can be taken without one.
func tidbExplain(msg string) string {
	without := "turn off \"" + tidbExtras[0].Label + "\" to dump without one"
	switch {
	case strings.Contains(msg, "tikv_gc_safe_point"):
		return msg + ": this server keeps no snapshot to read, so " + without
	case strings.Contains(msg, "GC life time"), strings.Contains(msg, "GC safe point"):
		return msg + ": the dump took longer than the cluster keeps a snapshot, so raise its tidb_gc_life_time or " + without
	case strings.Contains(msg, "unknown variable 'init-command"):
		return msg + ": this mysqldump cannot ask for a snapshot, so use a newer one or " + without
	}
	return msg
}

// mysqlDumpArgs is what mysqldump and mariadb-dump share. read is how the tables are kept to one state while they are read, and own the options only one of the programs has.
func mysqlDumpArgs(o DumpOptions, read, own []string) (args, env []string) {
	args = append([]string{noDefaults, "--host=" + o.Host, "--user=" + o.User}, read...)
	args = append(args, "--default-character-set=utf8mb4")
	if o.Port != 0 {
		// A port only counts over TCP, and "localhost" alone means the socket file.
		args = append(args, fmt.Sprintf("--port=%d", o.Port), "--protocol=TCP")
	}
	args = append(args, own...)
	switch o.Content {
	case StructureOnly:
		args = append(args, "--no-data")
	case DataOnly:
		args = append(args, "--no-create-info")
	}
	if !o.Drop {
		args = append(args, "--skip-add-drop-table")
	}
	if o.Extras["routines"] && len(o.Tables) == 0 {
		args = append(args, "--routines", "--events")
	}
	if !o.Extras["triggers"] {
		args = append(args, "--skip-triggers")
	}
	args = append(args, o.Schema)
	args = append(args, o.Tables...)
	return args, []string{"MYSQL_PWD=" + o.Password}
}

var pgExtras = []Extra{
	{Key: "owner", Label: "Owners and privileges", SQLOnly: true},
}

func pgDump(o DumpOptions) (args, env []string) {
	connect, env := pgConnect(o.Target)
	args = []string{
		connect,
		// Without a terminal nobody could answer a password prompt.
		"--no-password",
	}
	switch o.Content {
	case StructureOnly:
		args = append(args, "--schema-only")
	case DataOnly:
		args = append(args, "--data-only")
	}
	if o.Custom {
		// pg_dump ignores --clean and --no-owner when it writes an archive, which holds all of it for pg_restore to choose from.
		args = append(args, "--format=custom")
	} else {
		if o.Drop {
			args = append(args, "--clean", "--if-exists")
		}
		if !o.Extras["owner"] {
			args = append(args, "--no-owner", "--no-privileges")
		}
	}
	// The names are patterns to pg_dump, and quotes make it take them as they are.
	if len(o.Tables) == 0 {
		args = append(args, "--schema="+pgName(o.Schema))
	}
	for _, table := range o.Tables {
		args = append(args, "--table="+pgName(o.Schema)+"."+pgName(table))
	}
	return args, env
}

func cockroachDump(o DumpOptions) (args, env []string) {
	o.Target = cockroachTarget(o.Target)
	o.Drop, o.Custom = false, false
	// The server turns this on by itself for a program named pg_dump, with a notice that would stand before every error.
	// A server too old to know the setting says so, and could not be dumped either way.
	o.Options = maps.Clone(o.Options)
	if o.Options == nil {
		o.Options = map[string]string{}
	}
	o.Options["pg_dump_compatibility"] = "cockroachdb"
	return pgDump(o)
}

func pgName(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

// A file whose name ends in .gz is compressed on the way.
// written, if not nil, is kept at the size of the file so far, for another goroutine to read.
// A dump that fails or is canceled leaves no file.
func (t *Dumper) Run(ctx context.Context, program, path string, o DumpOptions, written *atomic.Int64) (int64, error) {
	if err := o.checkFile(); err != nil {
		return 0, err
	}
	return save(path, written, func(out io.Writer) error { return t.run(ctx, program, out, o) })
}

// save writes what fill gives to the file at path, and returns the size of the file.
func save(path string, written *atomic.Int64, fill func(out io.Writer) error) (int64, error) {
	// The file takes its name only once it is whole, so a dump that failed is never mistaken for one that worked.
	part := path + ".part"
	f, err := os.OpenFile(part, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return 0, err
	}
	counter := &countingWriter{w: f, n: written}
	if counter.n == nil {
		counter.n = new(atomic.Int64)
	}
	var out io.WriteCloser = nopCloser{counter}
	if gzipped(path) {
		out = gzip.NewWriter(counter)
	}
	err = fill(out)
	// Closing writes what the compression still holds, so the file is not whole before it.
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(part, path)
	}
	if err != nil {
		os.Remove(part)
	}
	return counter.n.Load(), err
}

func gzipped(path string) bool {
	return strings.HasSuffix(strings.ToLower(path), ".gz")
}

type nopCloser struct{ io.Writer }

func (nopCloser) Close() error { return nil }

func (t *Dumper) run(ctx context.Context, program string, out io.Writer, o DumpOptions) error {
	args, env := t.command(o)
	cmd := exec.CommandContext(ctx, program, args...)
	cmd.Env = append(os.Environ(), env...)
	var stderr bytes.Buffer
	cmd.Stdout = out
	cmd.Stderr = &stderr

	err := cmd.Run()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		// What the tool printed says why, where the exit status only says that it failed.
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			if t.explain != nil {
				msg = t.explain(msg)
			}
			return errors.New(msg)
		}
		return fmt.Errorf("%s: %w", t.Name, err)
	}
	return nil
}

type countingWriter struct {
	w io.Writer
	n *atomic.Int64
}

func (c *countingWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n.Add(int64(n))
	return n, err
}
