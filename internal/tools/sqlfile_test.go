package tools

import (
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestRunningAFile(t *testing.T) {
	t.Run("with psql", func(t *testing.T) {
		target := Target{Host: "db", User: "me", Password: "pw", Database: "app"}
		const connect = `--dbname=host='db' user='me' dbname='app'`
		tests := []struct {
			name              string
			keepGoing         bool
			singleTransaction bool
			// want follows the connection.
			want []string
		}{
			{
				name: "stops at the first error",
				want: []string{"--no-password", "--no-psqlrc", "--quiet", "--set=ON_ERROR_STOP=1"},
			},
			{
				name:      "carries on after errors when asked to",
				keepGoing: true,
				want:      []string{"--no-password", "--no-psqlrc", "--quiet"},
			},
			{
				name:              "runs the file in one transaction when asked to",
				singleTransaction: true,
				want:              []string{"--no-password", "--no-psqlrc", "--quiet", "--set=ON_ERROR_STOP=1", "--single-transaction"},
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				args, env := psql(RunOptions{Target: target, KeepGoing: tt.keepGoing, SingleTransaction: tt.singleTransaction})
				if want := append([]string{connect}, tt.want...); !slices.Equal(args, want) {
					t.Errorf("got  %q\nwant %q", args, want)
				}
				if !slices.Equal(env, []string{"PGPASSWORD=pw"}) {
					t.Errorf("env = %q", env)
				}
			})
		}
	})

	t.Run("with pg_restore", func(t *testing.T) {
		target := Target{Host: "db", User: "me", Password: "pw", Database: "app"}
		const connect = `--dbname=host='db' user='me' dbname='app'`
		tests := []struct {
			name              string
			keepGoing         bool
			singleTransaction bool
			drop              bool
			owners            bool
			// want follows the connection and --no-password.
			want []string
		}{
			{
				name: "stops at the first error, and restores neither owners nor privileges",
				want: []string{"--exit-on-error", "--no-owner", "--no-privileges"},
			},
			{
				name:      "carries on after errors when asked to, as pg_restore does unless told to stop",
				keepGoing: true,
				want:      []string{"--no-owner", "--no-privileges"},
			},
			{
				name:              "restores in one transaction when asked to",
				singleTransaction: true,
				want:              []string{"--exit-on-error", "--single-transaction", "--no-owner", "--no-privileges"},
			},
			{
				name:              "restores in one transaction, which stops at the first error, even when asked to carry on",
				keepGoing:         true,
				singleTransaction: true,
				want:              []string{"--single-transaction", "--no-owner", "--no-privileges"},
			},
			{
				name: "drops each object before creating it when asked to, without failing on one that is not there",
				drop: true,
				want: []string{"--exit-on-error", "--clean", "--if-exists", "--no-owner", "--no-privileges"},
			},
			{
				name:   "restores owners and privileges when asked to",
				owners: true,
				want:   []string{"--exit-on-error"},
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				args, env := pgRestore(RunOptions{Target: target, KeepGoing: tt.keepGoing, SingleTransaction: tt.singleTransaction, Drop: tt.drop, Owners: tt.owners})
				if want := append([]string{connect, "--no-password"}, tt.want...); !slices.Equal(args, want) {
					t.Errorf("got  %q\nwant %q", args, want)
				}
				if !slices.Equal(env, []string{"PGPASSWORD=pw"}) {
					t.Errorf("env = %q", env)
				}
			})
		}

		never := []struct {
			name string
			// is reports whether an argument after the connection is what the rule forbids.
			is func(arg string) bool
		}{
			{
				name: "never creates a database, so that it restores into that of the connection",
				is:   func(arg string) bool { return arg == "--create" || arg == "-C" },
			},
			{
				name: "never asks for several jobs, which its standard input cannot feed",
				is:   func(arg string) bool { return strings.HasPrefix(arg, "--jobs") || strings.HasPrefix(arg, "-j") },
			},
			{
				name: "never names a file, so that it reads the archive from its standard input",
				is:   func(arg string) bool { return !strings.HasPrefix(arg, "-") },
			},
		}
		for _, tt := range never {
			t.Run(tt.name, func(t *testing.T) {
				for _, o := range []RunOptions{{}, {KeepGoing: true, SingleTransaction: true, Drop: true, Owners: true}} {
					o.Target = target
					if args, _ := pgRestore(o); slices.ContainsFunc(args[1:], tt.is) {
						t.Errorf("got %q", args)
					}
				}
			})
		}
	})

	t.Run("by how the file starts", func(t *testing.T) {
		const sql = "CREATE TABLE users (id int);\n"
		// What follows the five bytes is not read to tell an archive.
		const archive = "PGDMP\x01\x10\x00rest of the archive"
		tests := []struct {
			name string
			kind string
			file string
			data string
			// gzip is set for a file that holds data compressed.
			gzip bool
			// want is the name of the program, or "" where the file is refused.
			want string
		}{
			{name: "runs a SQL file with psql", kind: "postgres", file: "shop.sql", data: sql, want: "psql"},
			{name: "restores an archive with pg_restore", kind: "postgres", file: "shop.dump", data: archive, want: "pg_restore"},
			{name: "restores an archive whose name ends in .sql with pg_restore", kind: "postgres", file: "shop.sql", data: archive, want: "pg_restore"},
			{name: "runs a SQL file whose name ends in .dump with psql", kind: "postgres", file: "shop.dump", data: sql, want: "psql"},
			{name: "restores an archive under a name ending in .gz, decompressed first", kind: "postgres", file: "shop.dump.gz", data: archive, gzip: true, want: "pg_restore"},
			{name: "runs a compressed SQL file with psql", kind: "postgres", file: "shop.sql.gz", data: sql, gzip: true, want: "psql"},
			{name: "runs a file shorter than the start of an archive with psql", kind: "postgres", file: "short.sql", data: "PGD", want: "psql"},
			{name: "runs an empty file with psql", kind: "postgres", file: "empty.sql", want: "psql"},
			{name: "runs a SQL file that names PGDMP after its start with psql", kind: "postgres", file: "shop.sql", data: "-- PGDMP\n" + sql, want: "psql"},
			{name: "refuses an archive on a MySQL connection", kind: "mysql", file: "shop.dump", data: archive},
			{name: "refuses an archive on a MariaDB connection", kind: "mariadb", file: "shop.dump", data: archive},
			{name: "refuses an archive on a TiDB connection", kind: "tidb", file: "shop.dump", data: archive},
			{name: "refuses an archive on a SQLite connection", kind: "sqlite", file: "shop.dump", data: archive},
			{name: "refuses an archive on a CockroachDB connection", kind: "cockroach", file: "shop.dump", data: archive},
			{name: "refuses a compressed archive on a MySQL connection", kind: "mysql", file: "shop.sql.gz", data: archive, gzip: true},
			{name: "runs a SQL file on a MySQL connection with mysql", kind: "mysql", file: "blog.sql", data: sql, want: "mysql"},
			{name: "runs a SQL file on a SQLite connection with sqlite3", kind: "sqlite", file: "notes.sql", data: sql, want: "sqlite3"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				path := filepath.Join(t.TempDir(), tt.file)
				data := []byte(tt.data)
				if tt.gzip {
					var b bytes.Buffer
					gz := gzip.NewWriter(&b)
					gz.Write(data)
					gz.Close()
					data = b.Bytes()
				}
				if err := os.WriteFile(path, data, 0o600); err != nil {
					t.Fatal(err)
				}
				got, err := Clients[tt.kind].For(path)
				if tt.want == "" {
					const what, where = "is an archive of pg_dump", "run it on a PostgreSQL connection"
					if err == nil || !strings.Contains(err.Error(), what) || !strings.Contains(err.Error(), where) {
						t.Errorf("got %v, want an error that says the file %s and to %s", err, what, where)
					}
					// The program named is not there, so a refusal of Run itself shows that it started none.
					missing := filepath.Join(t.TempDir(), "no-such-program")
					if ran := Clients[tt.kind].Run(t.Context(), missing, path, RunOptions{}, nil); ran == nil || ran.Error() != err.Error() {
						t.Errorf("a run of the file gave %v, want %v and no program started", ran, err)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				if got.Name != tt.want {
					t.Errorf("got %s, want %s", got.Name, tt.want)
				}
			})
		}
	})

	t.Run("with psql on cockroach", func(t *testing.T) {
		tests := []struct {
			name string
			// port is 0 when the connection names none.
			port int
			want string
		}{
			{
				name: "connects to the port of cockroach when none is named",
				want: `--dbname=host='db' port='26257' user='root'`,
			},
			{
				name: "connects to the port named",
				port: 5000,
				want: `--dbname=host='db' port='5000' user='root'`,
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				args, _ := cockroachClient(RunOptions{Target: Target{Host: "db", Port: tt.port, User: "root", Password: "pw"}})
				if args[0] != tt.want {
					t.Errorf("got %s, want %s", args[0], tt.want)
				}
			})
		}
	})

	t.Run("with mysql on tidb", func(t *testing.T) {
		const explicit = "--init-command=SET SESSION allow_auto_random_explicit_insert = ON"
		tests := []struct {
			name string
			// port is 0 when the connection names none.
			port int
			want []string
		}{
			{
				name: "connects to the port of tidb when none is named, and lets the file give the values of AUTO_RANDOM keys",
				want: []string{"--no-defaults", "--host=db", "--user=root", "--default-character-set=utf8mb4", "--port=4000", "--protocol=TCP", explicit, "rides"},
			},
			{
				name: "connects to the port named",
				port: 4001,
				want: []string{"--no-defaults", "--host=db", "--user=root", "--default-character-set=utf8mb4", "--port=4001", "--protocol=TCP", explicit, "rides"},
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				args, _ := tidbClient(RunOptions{Target: Target{Host: "db", Port: tt.port, User: "root", Database: "rides"}})
				if !slices.Equal(args, tt.want) {
					t.Errorf("got  %q\nwant %q", args, tt.want)
				}
			})
		}
	})

	t.Run("with mysql", func(t *testing.T) {
		tests := []struct {
			name string
			// noDatabase is set for a connection that names no database, and the others name blog.
			noDatabase bool
			port       int
			keepGoing  bool
			options    map[string]string
			want       []string
		}{
			{
				name: "names the database of the connection",
				want: []string{"--no-defaults", "--host=db", "--user=me", "--default-character-set=utf8mb4", "blog"},
			},
			{
				name:       "names no database when the connection has none, for a file that chooses one",
				noDatabase: true,
				want:       []string{"--no-defaults", "--host=db", "--user=me", "--default-character-set=utf8mb4"},
			},
			{
				name: "asks for TCP with a port, which only counts over TCP",
				port: 3307,
				want: []string{"--no-defaults", "--host=db", "--user=me", "--default-character-set=utf8mb4", "--port=3307", "--protocol=TCP", "blog"},
			},
			{
				name:      "carries on after errors when asked to",
				keepGoing: true,
				want:      []string{"--no-defaults", "--host=db", "--user=me", "--default-character-set=utf8mb4", "--force", "blog"},
			},
			{
				name:    "encrypts as the connection asks",
				options: map[string]string{"tls": "skip-verify"},
				want:    []string{"--no-defaults", "--host=db", "--user=me", "--default-character-set=utf8mb4", "--ssl-mode=REQUIRED", "blog"},
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				target := Target{Host: "db", Port: tt.port, User: "me", Password: "pw", Database: "blog", Options: tt.options}
				if tt.noDatabase {
					target.Database = ""
				}
				args, env := mysqlClient(RunOptions{Target: target, KeepGoing: tt.keepGoing})
				if !slices.Equal(args, tt.want) {
					t.Errorf("got  %q\nwant %q", args, tt.want)
				}
				if !slices.Equal(env, []string{"MYSQL_PWD=pw"}) {
					t.Errorf("env = %q", env)
				}
			})
		}
	})

	t.Run("with sqlite3", func(t *testing.T) {
		start := []string{"-safe", "-init", os.DevNull, "-cmd", ".timeout 5000"}
		tests := []struct {
			name      string
			keepGoing bool
			// options are the settings of the connection.
			options map[string]string
			// want follows start.
			want []string
		}{
			{
				name: "stops at the first error",
				want: []string{"-bail", "-cmd", "PRAGMA foreign_keys = ON", "file:/data/notes.db?mode=rw"},
			},
			{
				name:      "carries on after errors when asked to",
				keepGoing: true,
				want:      []string{"-cmd", "PRAGMA foreign_keys = ON", "file:/data/notes.db?mode=rw"},
			},
			{
				name:    "applies the settings of the connection in the order of their names",
				options: map[string]string{"journal_mode": "wal", "busy_timeout": "1000", "cache_size": "-2000"},
				want:    []string{"-bail", "-cmd", "PRAGMA foreign_keys = ON", "-cmd", "PRAGMA busy_timeout = 1000", "-cmd", "PRAGMA cache_size = -2000", "-cmd", "PRAGMA journal_mode = wal", "file:/data/notes.db?mode=rw"},
			},
			{
				name:    "applies a setting that turns the foreign keys off after the one that turns them on",
				options: map[string]string{"foreign_keys": "off"},
				want:    []string{"-bail", "-cmd", "PRAGMA foreign_keys = ON", "-cmd", "PRAGMA foreign_keys = off", "file:/data/notes.db?mode=rw"},
			},
			{
				name:    "writes a value that is not a number or a word as a string",
				options: map[string]string{"temp_store_directory": "/tmp/it's; DROP"},
				want:    []string{"-bail", "-cmd", "PRAGMA foreign_keys = ON", "-cmd", "PRAGMA temp_store_directory = '/tmp/it''s; DROP'", "file:/data/notes.db?mode=rw"},
			},
			{
				name:    "leaves out a name that is no name of a setting",
				options: map[string]string{"a; DROP TABLE t": "1", "1abc": "1", "": "1"},
				want:    []string{"-bail", "-cmd", "PRAGMA foreign_keys = ON", "file:/data/notes.db?mode=rw"},
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				args, env := sqliteClient(RunOptions{Target: Target{Path: "/data/notes.db", Options: tt.options}, KeepGoing: tt.keepGoing})
				if want := append(slices.Clone(start), tt.want...); !slices.Equal(args, want) {
					t.Errorf("got  %q\nwant %q", args, want)
				}
				if env != nil {
					t.Errorf("env = %q", env)
				}
			})
		}
	})

	t.Run("on a file of sqlite", func(t *testing.T) {
		tests := []struct {
			name string
			path string
			mode string
			want string
		}{
			{
				name: "opens the file only to read when asked to",
				path: "/data/notes.db",
				mode: "ro",
				want: "file:/data/notes.db?mode=ro",
			},
			{
				name: "opens the file to write when asked to",
				path: "/data/notes.db",
				mode: "rw",
				want: "file:/data/notes.db?mode=rw",
			},
			{
				name: "keeps a space in the path as it is",
				path: "/my data/notes.db",
				mode: "ro",
				want: "file:/my data/notes.db?mode=ro",
			},
			{
				name: "escapes what an address reads as its own",
				path: "/a?b#c%d.db",
				mode: "ro",
				want: "file:/a%3fb%23c%25d.db?mode=ro",
			},
			{
				name: "escapes a name that asks for another mode",
				path: "/a.db?mode=rwc",
				mode: "ro",
				want: "file:/a.db%3fmode=rwc?mode=ro",
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := sqliteFile(tt.path, tt.mode); got != tt.want {
					t.Errorf("got %s, want %s", got, tt.want)
				}
			})
		}
	})

	t.Run("with a name in a command of sqlite3", func(t *testing.T) {
		tests := []struct {
			name string
			in   string
			want string
		}{
			{name: "puts a plain name in double quotes", in: "notes", want: `"notes"`},
			{name: "keeps a space inside the quotes", in: "my notes", want: `"my notes"`},
			{name: "escapes a double quote", in: `a"b`, want: `"a\"b"`},
			{name: "escapes a backslash", in: `a\b`, want: `"a\\b"`},
			{name: "writes an empty name as two quotes", want: `""`},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := dotArg(tt.in); got != tt.want {
					t.Errorf("got %s, want %s", got, tt.want)
				}
			})
		}
	})

	t.Run("with text in a string of a query", func(t *testing.T) {
		tests := []struct {
			name string
			in   string
			want string
		}{
			{name: "puts plain text in single quotes", in: "notes", want: "'notes'"},
			{name: "doubles a single quote", in: "o'k", want: "'o''k'"},
			{name: "keeps what would end the string and go on inside it", in: "x'; DROP TABLE t; --", want: "'x''; DROP TABLE t; --'"},
			{name: "leaves a double quote as it is", in: `a"b`, want: `'a"b'`},
			{name: "writes empty text as two quotes", want: "''"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := sqlString(tt.in); got != tt.want {
					t.Errorf("got %s, want %s", got, tt.want)
				}
			})
		}
	})
}
