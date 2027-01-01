package tools

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
)

type RunOptions struct {
	// Target's Database is the database the file runs in. It can be empty for MySQL, when the file chooses one itself.
	Target

	KeepGoing bool
	// SingleTransaction undoes everything the file did when it fails or is canceled. Only some clients offer it.
	SingleTransaction bool
	// Drop and Owners are asked of the restore of an archive alone.
	// Drop drops each object of the archive before creating it, and Owners restores who owns each object and who may use it.
	Drop   bool
	Owners bool
}

// Client is a program that runs a SQL file, as the dump tools write them, or that restores an archive of one of them.
// A dump holds what only these programs read, such as the rows after COPY … FROM stdin and DELIMITER lines.
type Client struct {
	Name              string
	SingleTransaction bool
	// PerSchema says whether a schema of the tree is a database the client can run a file in.
	PerSchema bool
	// Archive marks a program that restores an archive of pg_dump in place of running SQL, and takes Drop and Owners.
	Archive bool
	// Restore is the program that takes an archive in place of this one, or nil where the database restores none.
	Restore *Client
	command func(o RunOptions) (args, env []string)
}

// Clients maps a connection's kind to its client.
var Clients = map[string]*Client{
	"mysql":    {Name: "mysql", PerSchema: true, command: mysqlClient},
	"mariadb":  {Name: "mariadb", PerSchema: true, command: mariadbClient},
	"tidb":     {Name: "mysql", PerSchema: true, command: tidbClient},
	"postgres": {Name: "psql", SingleTransaction: true, Restore: pgRestoreClient, command: psql},
	// CockroachDB commits before a statement that changes the schema, so one transaction would not undo a file.
	"cockroach": {Name: "psql", command: cockroachClient},
	// A dump of SQLite opens a transaction of its own, which one around the file would collide with.
	"sqlite": {Name: "sqlite3", command: sqliteClient},
}

func mysqlClient(o RunOptions) (args, env []string) { return mysqlClientArgs(o, mysqlTLS(o.Target)) }

func mariadbClient(o RunOptions) (args, env []string) {
	return mysqlClientArgs(o, mariadbTLS(o.Target))
}

func tidbClient(o RunOptions) (args, env []string) {
	o.Target = tidbTarget(o.Target)
	// A dump writes out the values of the AUTO_RANDOM keys, which TiDB takes only from a session that asks to give them.
	return mysqlClientArgs(o, append(mysqlTLS(o.Target), "--init-command=SET SESSION allow_auto_random_explicit_insert = ON"))
}

// tidbTarget is t with the port of TiDB, where mysql and mysqldump would go to MySQL's when told none.
func tidbTarget(t Target) Target {
	if t.Port == 0 {
		t.Port = 4000
	}
	return t
}

// own are the options only one of the programs has, or only one of the databases needs.
func mysqlClientArgs(o RunOptions, own []string) (args, env []string) {
	args = []string{"--host=" + o.Host, "--user=" + o.User, "--default-character-set=utf8mb4"}
	if o.Port != 0 {
		args = append(args, fmt.Sprintf("--port=%d", o.Port), "--protocol=TCP")
	}
	args = append(args, own...)
	if o.KeepGoing {
		args = append(args, "--force")
	}
	if o.Database != "" {
		args = append(args, o.Database)
	}
	return args, []string{"MYSQL_PWD=" + o.Password}
}

func cockroachClient(o RunOptions) (args, env []string) {
	o.Target = cockroachTarget(o.Target)
	return psql(o)
}

// cockroachTarget is t with the port of CockroachDB, where psql and pg_dump would go to PostgreSQL's when told none.
func cockroachTarget(t Target) Target {
	if t.Port == 0 {
		t.Port = 26257
	}
	return t
}

func psql(o RunOptions) (args, env []string) {
	connect, env := pgConnect(o.Target)
	args = []string{
		connect,
		"--no-password",
		// The user's own startup file could change how the file runs.
		"--no-psqlrc",
		"--quiet",
	}
	// psql carries on after an error unless told to stop.
	if !o.KeepGoing {
		args = append(args, "--set=ON_ERROR_STOP=1")
	}
	if o.SingleTransaction {
		args = append(args, "--single-transaction")
	}
	return args, env
}

var pgRestoreClient = &Client{Name: "pg_restore", SingleTransaction: true, Archive: true, command: pgRestore}

// pgRestore reads the archive from its standard input, which leaves out --jobs: that needs a file it can seek in.
// It restores into the database of the connection, and so never takes --create.
func pgRestore(o RunOptions) (args, env []string) {
	connect, env := pgConnect(o.Target)
	args = []string{connect, "--no-password"}
	// pg_restore carries on after an error unless told to stop.
	if !o.KeepGoing {
		args = append(args, "--exit-on-error")
	}
	// One transaction stops at the first error by itself, whatever KeepGoing says.
	if o.SingleTransaction {
		args = append(args, "--single-transaction")
	}
	if o.Drop {
		args = append(args, "--clean", "--if-exists")
	}
	if !o.Owners {
		args = append(args, "--no-owner", "--no-privileges")
	}
	return args, env
}

// archiveStart is how every archive that pg_dump writes in its custom format starts.
const archiveStart = "PGDMP"

// For returns the program that takes the file at path: c for SQL, and for an archive what restores it in place of c.
// An archive is known by how it starts, decompressed when its name ends in .gz, and not by its name.
func (c *Client) For(path string) (*Client, error) {
	in, closeFile, err := open(path, nil)
	if err != nil {
		return nil, err
	}
	defer closeFile()
	switch {
	case !archive(in) || c.Archive:
		return c, nil
	case c.Restore == nil:
		return nil, errArchive(path)
	}
	return c.Restore, nil
}

func errArchive(path string) error {
	return fmt.Errorf("%q is an archive of pg_dump and not a SQL file: run it on a PostgreSQL connection, which restores it with pg_restore", filepath.Base(path))
}

func archive(in *bufio.Reader) bool {
	start, _ := in.Peek(len(archiveStart))
	return string(start) == archiveStart
}

// open returns what the file at path holds, decompressed when its name ends in .gz, and what closes it.
// read, if not nil, is kept at the count of bytes read from the file itself.
func open(path string, read *atomic.Int64) (*bufio.Reader, func(), error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	if read == nil {
		read = new(atomic.Int64)
	}
	var in io.Reader = &countingReader{r: f, n: read}
	if gzipped(path) {
		gz, err := gzip.NewReader(in)
		if err != nil {
			f.Close()
			return nil, nil, fmt.Errorf("%s is not a gzip file: %w", path, err)
		}
		in = gz
	}
	return bufio.NewReader(in), func() { f.Close() }, nil
}

// A file whose name ends in .gz is decompressed on the way.
// read, if not nil, is kept at the count of bytes read from the file so far, for another goroutine to read.
// The file is streamed, so its size does not matter to memory.
func (c *Client) Run(ctx context.Context, program, path string, o RunOptions, read *atomic.Int64) error {
	if err := o.checkFile(); err != nil {
		return err
	}
	in, closeFile, err := open(path, read)
	if err != nil {
		return err
	}
	defer closeFile()
	// A client of SQL would take the bytes of an archive for statements, and fail on each.
	if !c.Archive && archive(in) {
		return errArchive(path)
	}

	args, env := c.command(o)
	cmd := exec.CommandContext(ctx, program, args...)
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdin = in
	// A file can print a line per statement, of which only the last ones tell what went wrong.
	stderr := &tailBuffer{max: 16 << 10}
	cmd.Stderr = stderr

	err = cmd.Run()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	msg := strings.TrimSpace(stderr.String())
	switch {
	case err != nil && msg != "":
		return errors.New(msg)
	case err != nil:
		return fmt.Errorf("%s: %w", c.Name, err)
	// With KeepGoing the program ends well whatever failed, and what it printed is all that tells.
	case o.KeepGoing && msg != "":
		return errors.New(msg)
	}
	return nil
}

type countingReader struct {
	r io.Reader
	n *atomic.Int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n.Add(int64(n))
	return n, err
}

type tailBuffer struct {
	max int
	buf bytes.Buffer
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.buf.Write(p)
	if extra := t.buf.Len() - t.max; extra > 0 {
		t.buf.Next(extra)
	}
	return len(p), nil
}

func (t *tailBuffer) String() string { return t.buf.String() }
