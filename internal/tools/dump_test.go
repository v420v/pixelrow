package tools

import (
	"cmp"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestDumping(t *testing.T) {
	t.Run("with mysqldump", func(t *testing.T) {
		start := []string{"--no-defaults", "--host=db", "--user=me", "--single-transaction", "--default-character-set=utf8mb4"}
		tests := []struct {
			name string
			port int
			// options are those of the connection.
			options map[string]string
			content Content
			drop    bool
			extras  map[string]bool
			tables  []string
			// want follows start.
			want []string
		}{
			{
				name: "dumps the schema named, with no drops and no triggers",
				want: []string{"--set-gtid-purged=OFF", "--skip-add-drop-table", "--skip-triggers", "blog"},
			},
			{
				name: "asks for TCP with a port, which only counts over TCP",
				port: 3306,
				want: []string{"--port=3306", "--protocol=TCP", "--set-gtid-purged=OFF", "--skip-add-drop-table", "--skip-triggers", "blog"},
			},
			{
				name:    "encrypts as the connection asks",
				options: map[string]string{"tls": "true"},
				want:    []string{"--set-gtid-purged=OFF", "--ssl-mode=VERIFY_IDENTITY", "--skip-add-drop-table", "--skip-triggers", "blog"},
			},
			{
				name:    "dumps the structure alone when asked to",
				content: StructureOnly,
				want:    []string{"--set-gtid-purged=OFF", "--no-data", "--skip-add-drop-table", "--skip-triggers", "blog"},
			},
			{
				name:    "dumps the data alone when asked to",
				content: DataOnly,
				want:    []string{"--set-gtid-purged=OFF", "--no-create-info", "--skip-add-drop-table", "--skip-triggers", "blog"},
			},
			{
				name: "drops each table first when asked to",
				drop: true,
				want: []string{"--set-gtid-purged=OFF", "--skip-triggers", "blog"},
			},
			{
				name:   "dumps routines, events and triggers when asked to",
				extras: map[string]bool{"routines": true, "triggers": true},
				want:   []string{"--set-gtid-purged=OFF", "--skip-add-drop-table", "--routines", "--events", "blog"},
			},
			{
				name:   "dumps the tables named alone",
				tables: []string{"posts", "my table"},
				want:   []string{"--set-gtid-purged=OFF", "--skip-add-drop-table", "--skip-triggers", "blog", "posts", "my table"},
			},
			{
				name:   "leaves out routines beside tables, as they belong to no table",
				tables: []string{"posts"},
				extras: map[string]bool{"routines": true, "triggers": true},
				want:   []string{"--set-gtid-purged=OFF", "--skip-add-drop-table", "blog", "posts"},
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				args, env := mysqldump(DumpOptions{
					Target:  Target{Host: "db", Port: tt.port, User: "me", Password: "pw", Options: tt.options},
					Schema:  "blog",
					Content: tt.content,
					Drop:    tt.drop,
					Extras:  tt.extras,
					Tables:  tt.tables,
				})
				if want := append(slices.Clone(start), tt.want...); !slices.Equal(args, want) {
					t.Errorf("got  %q\nwant %q", args, want)
				}
				if !slices.Equal(env, []string{"MYSQL_PWD=pw"}) {
					t.Errorf("env = %q", env)
				}
			})
		}
	})

	t.Run("with mysqldump leaves out the GTIDs, whose read lock RDS refuses", func(t *testing.T) {
		args, _ := mysqldump(DumpOptions{Target: Target{Host: "db", User: "me"}, Schema: "blog"})
		if !slices.Contains(args, "--set-gtid-purged=OFF") {
			t.Errorf("got %q, want --set-gtid-purged=OFF among them", args)
		}
	})

	t.Run("with mariadb-dump gives no option for GTIDs, which it does not know", func(t *testing.T) {
		args, _ := mariadbDump(DumpOptions{Target: Target{Host: "db", User: "me"}, Schema: "blog"})
		if slices.ContainsFunc(args, func(a string) bool { return strings.HasPrefix(a, "--set-gtid-purged") }) {
			t.Errorf("got %q, want no --set-gtid-purged", args)
		}
	})

	t.Run("with mariadb-dump encrypts with its own options, not those of mysqldump", func(t *testing.T) {
		o := DumpOptions{Target: Target{Host: "db", User: "me", Options: map[string]string{"tls": "true"}}, Schema: "blog"}
		args, _ := mariadbDump(o)
		if !slices.Contains(args, "--ssl-verify-server-cert") || slices.ContainsFunc(args, func(a string) bool { return strings.HasPrefix(a, "--ssl-mode") }) {
			t.Errorf("got %q", args)
		}
	})

	t.Run("with mysqldump on tidb", func(t *testing.T) {
		const snapshot = "--init-command=SET SESSION tidb_snapshot = NOW()"
		tests := []struct {
			name string
			// port is 0 when the connection names none.
			port    int
			options map[string]string
			drop    bool
			extras  map[string]bool
			tables  []string
			want    []string
		}{
			{
				name:   "reads every table as of the moment it starts, in no transaction, which TiDB would end",
				extras: map[string]bool{"snapshot": true},
				want:   []string{"--no-defaults", "--host=db", "--user=root", "--skip-lock-tables", snapshot, "--default-character-set=utf8mb4", "--port=4000", "--protocol=TCP", "--skip-add-drop-table", "--skip-triggers", "rides"},
			},
			{
				name: "reads the tables as they are when asked for no snapshot",
				want: []string{"--no-defaults", "--host=db", "--user=root", "--skip-lock-tables", "--default-character-set=utf8mb4", "--port=4000", "--protocol=TCP", "--skip-add-drop-table", "--skip-triggers", "rides"},
			},
			{
				name: "connects to the port named",
				port: 4001,
				want: []string{"--no-defaults", "--host=db", "--user=root", "--skip-lock-tables", "--default-character-set=utf8mb4", "--port=4001", "--protocol=TCP", "--skip-add-drop-table", "--skip-triggers", "rides"},
			},
			{
				name:    "encrypts as the connection asks",
				options: map[string]string{"tls": "true"},
				want:    []string{"--no-defaults", "--host=db", "--user=root", "--skip-lock-tables", "--default-character-set=utf8mb4", "--port=4000", "--protocol=TCP", "--ssl-mode=VERIFY_IDENTITY", "--skip-add-drop-table", "--skip-triggers", "rides"},
			},
			{
				name:   "drops each table first and dumps the tables named when asked to",
				drop:   true,
				tables: []string{"trips"},
				want:   []string{"--no-defaults", "--host=db", "--user=root", "--skip-lock-tables", "--default-character-set=utf8mb4", "--port=4000", "--protocol=TCP", "--skip-triggers", "rides", "trips"},
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				args, env := tidbDump(DumpOptions{
					Target: Target{Host: "db", Port: tt.port, User: "root", Password: "pw", Options: tt.options},
					Schema: "rides",
					Drop:   tt.drop,
					Extras: tt.extras,
					Tables: tt.tables,
				})
				if !slices.Equal(args, tt.want) {
					t.Errorf("got  %q\nwant %q", args, tt.want)
				}
				if !slices.Equal(env, []string{"MYSQL_PWD=pw"}) {
					t.Errorf("env = %q", env)
				}
			})
		}
	})

	t.Run("with mysqldump on tidb offers the snapshot, and neither routines nor triggers, which TiDB has not", func(t *testing.T) {
		var keys []string
		for _, extra := range Dumpers["tidb"].Extras {
			keys = append(keys, extra.Key)
		}
		if !slices.Equal(keys, []string{"snapshot"}) || !Dumpers["tidb"].Extras[0].Default {
			t.Errorf("got %+v, want the snapshot alone, on", Dumpers["tidb"].Extras)
		}
	})

	t.Run("with mysqldump on tidb, of a failure", func(t *testing.T) {
		const without = `turn off "Read every table as it was when the dump started" to dump without one`
		tests := []struct {
			name string
			msg  string
			want string
		}{
			{
				name: "says to dump without a snapshot when the server keeps none",
				msg:  "mysqldump: Got error: 1105: can not get 'tikv_gc_safe_point' when trying to connect",
				want: ": this server keeps no snapshot to read, so " + without,
			},
			{
				name: "says to keep snapshots longer when the dump outlived its own",
				msg:  "mysqldump: Error 9006: GC life time is shorter than transaction duration",
				want: ": the dump took longer than the cluster keeps a snapshot, so raise its tidb_gc_life_time or " + without,
			},
			{
				name: "says to use a newer mysqldump when this one cannot ask for a snapshot",
				msg:  "mysqldump: [ERROR] unknown variable 'init-command=SET SESSION tidb_snapshot = NOW()'.",
				want: ": this mysqldump cannot ask for a snapshot, so use a newer one or " + without,
			},
			{
				name: "passes on any other failure as mysqldump said it",
				msg:  "mysqldump: Got error: 1045: Access denied for user 'root'@'%'",
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := Dumpers["tidb"].explain(tt.msg); got != tt.msg+tt.want {
					t.Errorf("got  %q\nwant %q", got, tt.msg+tt.want)
				}
			})
		}
	})

	t.Run("with pg_dump", func(t *testing.T) {
		target := Target{Host: "db", User: "me", Password: "pw", Database: "app"}
		const connect = `--dbname=host='db' user='me' dbname='app'`
		tests := []struct {
			name string
			// schema is public when not set.
			schema  string
			content Content
			drop    bool
			extras  map[string]bool
			tables  []string
			custom  bool
			// want follows the connection and --no-password.
			want []string
		}{
			{
				name: "dumps the schema named, with no owners and no privileges",
				want: []string{"--no-owner", "--no-privileges", `--schema="public"`},
			},
			{
				name:   "quotes a schema whose name is a pattern",
				schema: `my*"s`,
				want:   []string{"--no-owner", "--no-privileges", `--schema="my*""s"`},
			},
			{
				name:    "dumps the structure alone when asked to",
				content: StructureOnly,
				want:    []string{"--schema-only", "--no-owner", "--no-privileges", `--schema="public"`},
			},
			{
				name:    "dumps the data alone when asked to",
				content: DataOnly,
				want:    []string{"--data-only", "--no-owner", "--no-privileges", `--schema="public"`},
			},
			{
				name: "drops what is there first when asked to",
				drop: true,
				want: []string{"--clean", "--if-exists", "--no-owner", "--no-privileges", `--schema="public"`},
			},
			{
				name:   "dumps owners and privileges when asked to",
				extras: map[string]bool{"owner": true},
				want:   []string{`--schema="public"`},
			},
			{
				name:   "names the tables in place of the schema",
				tables: []string{"users", "Order Items"},
				want:   []string{"--no-owner", "--no-privileges", `--table="public"."users"`, `--table="public"."Order Items"`},
			},
			{
				name:   "writes an archive with its owners and privileges in the custom format, for the restore to leave out",
				custom: true,
				want:   []string{"--format=custom", `--schema="public"`},
			},
			{
				name:   "asks an archive for no drops, which pg_dump ignores and the restore is asked for",
				custom: true,
				drop:   true,
				want:   []string{"--format=custom", `--schema="public"`},
			},
			{
				name:    "writes the structure alone to an archive when asked to",
				custom:  true,
				content: StructureOnly,
				want:    []string{"--schema-only", "--format=custom", `--schema="public"`},
			},
			{
				name:   "writes the tables named alone to an archive",
				custom: true,
				tables: []string{"users"},
				want:   []string{"--format=custom", `--table="public"."users"`},
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				args, env := pgDump(DumpOptions{
					Target:  target,
					Schema:  cmp.Or(tt.schema, "public"),
					Content: tt.content,
					Drop:    tt.drop,
					Extras:  tt.extras,
					Tables:  tt.tables,
					Custom:  tt.custom,
				})
				if want := append([]string{connect, "--no-password"}, tt.want...); !slices.Equal(args, want) {
					t.Errorf("got  %q\nwant %q", args, want)
				}
				if !slices.Equal(env, []string{"PGPASSWORD=pw"}) {
					t.Errorf("env = %q", env)
				}
			})
		}
	})

	t.Run("with pg_dump on cockroach", func(t *testing.T) {
		tests := []struct {
			name string
			// port is 0 when the connection names none.
			port   int
			drop   bool
			custom bool
			// options are those of the connection, which the dump must leave as they are.
			options map[string]string
			want    []string
		}{
			{
				name: "connects to the port of cockroach when none is named, with the setting it needs",
				want: []string{`--dbname=host='db' port='26257' user='root' dbname='ledger' options='-c pg_dump_compatibility=cockroachdb'`, "--no-password", "--no-owner", "--no-privileges", `--schema="public"`},
			},
			{
				name: "connects to the port named",
				port: 5000,
				want: []string{`--dbname=host='db' port='5000' user='root' dbname='ledger' options='-c pg_dump_compatibility=cockroachdb'`, "--no-password", "--no-owner", "--no-privileges", `--schema="public"`},
			},
			{
				name: "drops nothing, even when asked to",
				drop: true,
				want: []string{`--dbname=host='db' port='26257' user='root' dbname='ledger' options='-c pg_dump_compatibility=cockroachdb'`, "--no-password", "--no-owner", "--no-privileges", `--schema="public"`},
			},
			{
				name:   "writes SQL, even when asked for an archive",
				custom: true,
				want:   []string{`--dbname=host='db' port='26257' user='root' dbname='ledger' options='-c pg_dump_compatibility=cockroachdb'`, "--no-password", "--no-owner", "--no-privileges", `--schema="public"`},
			},
			{
				name:    "puts its setting beside the options of the connection",
				options: map[string]string{"sslmode": "disable"},
				want:    []string{`--dbname=host='db' port='26257' user='root' dbname='ledger' sslmode='disable' options='-c pg_dump_compatibility=cockroachdb'`, "--no-password", "--no-owner", "--no-privileges", `--schema="public"`},
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				o := DumpOptions{Target: Target{Host: "db", Port: tt.port, User: "root", Password: "pw", Database: "ledger", Options: tt.options}, Schema: "public", Drop: tt.drop, Custom: tt.custom}
				before := len(o.Options)
				args, _ := cockroachDump(o)
				if !slices.Equal(args, tt.want) {
					t.Errorf("got  %q\nwant %q", args, tt.want)
				}
				if len(o.Options) != before {
					t.Errorf("the options of the connection were changed: %v", o.Options)
				}
			})
		}
	})

	t.Run("in the custom format", func(t *testing.T) {
		tests := []struct {
			name string
			kind string
			want bool
		}{
			{name: "is offered for PostgreSQL", kind: "postgres", want: true},
			{name: "is not offered for CockroachDB", kind: "cockroach"},
			{name: "is not offered for MySQL", kind: "mysql"},
			{name: "is not offered for MariaDB", kind: "mariadb"},
			{name: "is not offered for TiDB", kind: "tidb"},
			{name: "is not offered for SQLite", kind: "sqlite"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := Dumpers[tt.kind].Custom; got != tt.want {
					t.Errorf("got %v, want %v", got, tt.want)
				}
			})
		}
		if len(tests) != len(Dumpers) {
			t.Errorf("the cases state %d kinds of database, want the %d that are dumped", len(tests), len(Dumpers))
		}
	})

	t.Run("with sqlite3", func(t *testing.T) {
		start := []string{"-safe", "-init", os.DevNull, "-cmd", ".timeout 5000", "file:/data/notes.db?mode=ro"}
		const drop = "DROP "
		tests := []struct {
			name    string
			content Content
			drop    bool
			tables  []string
			// want follows start. An entry that starts with "…" stands for an argument that holds the rest of it.
			want []string
		}{
			{
				name: "dumps everything when no table is named",
				want: []string{".dump"},
			},
			{
				name:   "dumps the tables named, as patterns that match their names alone",
				tables: []string{"notes", "a_b%"},
				want:   []string{`.dump "notes" "a\\_b\\%"`, "…tbl_name IN ('notes', 'a_b%')"},
			},
			{
				name:   "dumps a table whose name has quotes",
				tables: []string{`o'k "x"`},
				want:   []string{`.dump "o'k \"x\""`, `…tbl_name IN ('o''k "x"')`},
			},
			{
				name:    "dumps the structure alone when asked to",
				content: StructureOnly,
				want:    []string{".schema --nosys"},
			},
			{
				name:    "dumps the structure of the tables named",
				content: StructureOnly,
				tables:  []string{"notes", "tags"},
				want:    []string{`.schema --nosys "notes"`, `.schema --nosys "tags"`},
			},
			{
				name:    "dumps the data alone in a transaction",
				content: DataOnly,
				want:    []string{"SELECT 'PRAGMA foreign_keys=OFF;'; SELECT 'BEGIN TRANSACTION;'", ".dump --data-only", "SELECT 'COMMIT;'"},
			},
			{
				name:    "dumps the data of the tables named",
				content: DataOnly,
				tables:  []string{"notes"},
				want:    []string{"SELECT 'PRAGMA foreign_keys=OFF;'; SELECT 'BEGIN TRANSACTION;'", `.dump --data-only "notes"`, "SELECT 'COMMIT;'"},
			},
			{
				name: "drops what is there first when asked to",
				drop: true,
				want: []string{"…" + drop, ".dump"},
			},
			{
				name:   "drops the tables named alone",
				drop:   true,
				tables: []string{"notes"},
				want:   []string{"…name IN ('notes')", `.dump "notes"`, "…tbl_name IN ('notes')"},
			},
			{
				name:    "drops first for the structure alone",
				drop:    true,
				content: StructureOnly,
				want:    []string{"…" + drop, ".schema --nosys"},
			},
			{
				name:    "drops nothing for the data alone",
				drop:    true,
				content: DataOnly,
				want:    []string{"SELECT 'PRAGMA foreign_keys=OFF;'; SELECT 'BEGIN TRANSACTION;'", ".dump --data-only", "SELECT 'COMMIT;'"},
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				args, env := sqliteDump(DumpOptions{Target: Target{Path: "/data/notes.db"}, Content: tt.content, Drop: tt.drop, Tables: tt.tables})
				if env != nil {
					t.Errorf("env = %q", env)
				}
				if len(args) < len(start) || !slices.Equal(args[:len(start)], start) {
					t.Fatalf("starts with %q, want %q", args, start)
				}
				rest := args[len(start):]
				if len(rest) != len(tt.want) {
					t.Fatalf("got %d arguments after the file, want %d: %q", len(rest), len(tt.want), rest)
				}
				for i, want := range tt.want {
					if part, ok := strings.CutPrefix(want, "…"); ok {
						if !strings.Contains(rest[i], part) {
							t.Errorf("argument %d is %q, which lacks %q", i, rest[i], part)
						}
					} else if rest[i] != want {
						t.Errorf("argument %d is %q, want %q", i, rest[i], want)
					}
				}
			})
		}
	})

	t.Run("of a name given to pg_dump", func(t *testing.T) {
		tests := []struct {
			name string
			in   string
			want string
		}{
			{name: "puts a plain name in double quotes", in: "users", want: `"users"`},
			{name: "keeps upper case and a space", in: "Order Items", want: `"Order Items"`},
			{name: "doubles a double quote", in: `a"b`, want: `"a""b"`},
			{name: "keeps what pg_dump reads as a pattern inside the quotes", in: "a*b?", want: `"a*b?"`},
			{name: "writes an empty name as two quotes", want: `""`},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := pgName(tt.in); got != tt.want {
					t.Errorf("got %s, want %s", got, tt.want)
				}
			})
		}
	})
}

// The arguments of a program show to the other users of the machine, so a password goes in the environment.
func TestPasswords(t *testing.T) {
	const secret = "s3cret-PW"
	target := Target{Host: "db", Port: 1, User: "me", Password: secret, Database: "app", Path: "/data/a.db"}
	inArgs := func(args []string) bool {
		return slices.ContainsFunc(args, func(a string) bool { return strings.Contains(a, secret) })
	}
	for kind, d := range Dumpers {
		t.Run("stay out of the arguments of a dump of "+kind, func(t *testing.T) {
			args, _ := d.command(DumpOptions{Target: target, Schema: "s", Tables: []string{"t"}})
			if inArgs(args) {
				t.Errorf("the password is in %q", args)
			}
		})
	}
	for kind, c := range Clients {
		t.Run("stay out of the arguments of a file run on "+kind, func(t *testing.T) {
			args, _ := c.command(RunOptions{Target: target})
			if inArgs(args) {
				t.Errorf("the password is in %q", args)
			}
		})
		if c.Restore == nil {
			continue
		}
		t.Run("stay out of the arguments of an archive restored on "+kind, func(t *testing.T) {
			args, _ := c.Restore.command(RunOptions{Target: target})
			if inArgs(args) {
				t.Errorf("the password is in %q", args)
			}
		})
	}
}
