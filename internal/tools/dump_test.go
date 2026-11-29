package tools

import (
	"os"
	"slices"
	"strings"
	"testing"
)

func TestMysqlDump(t *testing.T) {
	target := Target{Host: "db", User: "me", Password: "pw"}
	start := []string{"--host=db", "--user=me", "--single-transaction", "--default-character-set=utf8mb4"}
	tests := []struct {
		name string
		o    DumpOptions
		// want follows start.
		want []string
	}{
		{"a schema", DumpOptions{Target: target, Schema: "blog"}, []string{"--skip-add-drop-table", "--skip-triggers", "blog"}},
		{"a port, which only counts over TCP", DumpOptions{Target: Target{Host: "db", User: "me", Password: "pw", Port: 3306}, Schema: "blog"}, []string{"--port=3306", "--protocol=TCP", "--skip-add-drop-table", "--skip-triggers", "blog"}},
		{"encrypted", DumpOptions{Target: Target{Host: "db", User: "me", Password: "pw", Options: map[string]string{"tls": "true"}}, Schema: "blog"}, []string{"--ssl-mode=VERIFY_IDENTITY", "--skip-add-drop-table", "--skip-triggers", "blog"}},
		{"the structure alone", DumpOptions{Target: target, Schema: "blog", Content: StructureOnly}, []string{"--no-data", "--skip-add-drop-table", "--skip-triggers", "blog"}},
		{"the data alone", DumpOptions{Target: target, Schema: "blog", Content: DataOnly}, []string{"--no-create-info", "--skip-add-drop-table", "--skip-triggers", "blog"}},
		{"dropping first", DumpOptions{Target: target, Schema: "blog", Drop: true}, []string{"--skip-triggers", "blog"}},
		{"with routines and triggers", DumpOptions{Target: target, Schema: "blog", Extras: map[string]bool{"routines": true, "triggers": true}}, []string{"--skip-add-drop-table", "--routines", "--events", "blog"}},
		{"tables", DumpOptions{Target: target, Schema: "blog", Tables: []string{"posts", "my table"}}, []string{"--skip-add-drop-table", "--skip-triggers", "blog", "posts", "my table"}},
		{"routines belong to no table", DumpOptions{Target: target, Schema: "blog", Tables: []string{"posts"}, Extras: map[string]bool{"routines": true, "triggers": true}}, []string{"--skip-add-drop-table", "blog", "posts"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args, env := mysqldump(tt.o)
			if want := append(slices.Clone(start), tt.want...); !slices.Equal(args, want) {
				t.Errorf("got  %q\nwant %q", args, want)
			}
			if !slices.Equal(env, []string{"MYSQL_PWD=pw"}) {
				t.Errorf("env = %q", env)
			}
		})
	}
}

func TestMariadbDumpEncryptsItsOwnWay(t *testing.T) {
	o := DumpOptions{Target: Target{Host: "db", User: "me", Options: map[string]string{"tls": "true"}}, Schema: "blog"}
	args, _ := mariadbDump(o)
	if !slices.Contains(args, "--ssl-verify-server-cert") || slices.ContainsFunc(args, func(a string) bool { return strings.HasPrefix(a, "--ssl-mode") }) {
		t.Errorf("got %q", args)
	}
}

func TestPgDump(t *testing.T) {
	target := Target{Host: "db", User: "me", Password: "pw", Database: "app"}
	const connect = `--dbname=host='db' user='me' dbname='app'`
	tests := []struct {
		name string
		o    DumpOptions
		// want follows the connection and --no-password.
		want []string
	}{
		{"a schema", DumpOptions{Target: target, Schema: "public"}, []string{"--no-owner", "--no-privileges", `--schema="public"`}},
		{"a schema whose name is a pattern", DumpOptions{Target: target, Schema: `my*"s`}, []string{"--no-owner", "--no-privileges", `--schema="my*""s"`}},
		{"the structure alone", DumpOptions{Target: target, Schema: "public", Content: StructureOnly}, []string{"--schema-only", "--no-owner", "--no-privileges", `--schema="public"`}},
		{"the data alone", DumpOptions{Target: target, Schema: "public", Content: DataOnly}, []string{"--data-only", "--no-owner", "--no-privileges", `--schema="public"`}},
		{"dropping first", DumpOptions{Target: target, Schema: "public", Drop: true}, []string{"--clean", "--if-exists", "--no-owner", "--no-privileges", `--schema="public"`}},
		{"with owners and privileges", DumpOptions{Target: target, Schema: "public", Extras: map[string]bool{"owner": true}}, []string{`--schema="public"`}},
		{"tables, in place of the schema", DumpOptions{Target: target, Schema: "public", Tables: []string{"users", "Order Items"}}, []string{"--no-owner", "--no-privileges", `--table="public"."users"`, `--table="public"."Order Items"`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args, env := pgDump(tt.o)
			if want := append([]string{connect, "--no-password"}, tt.want...); !slices.Equal(args, want) {
				t.Errorf("got  %q\nwant %q", args, want)
			}
			if !slices.Equal(env, []string{"PGPASSWORD=pw"}) {
				t.Errorf("env = %q", env)
			}
		})
	}
}

func TestCockroachDump(t *testing.T) {
	tests := []struct {
		name string
		o    DumpOptions
		want []string
	}{
		{
			"its own port when none is named, and its own setting",
			DumpOptions{Target: Target{Host: "db", User: "root", Database: "ledger"}, Schema: "public"},
			[]string{`--dbname=host='db' port='26257' user='root' dbname='ledger' options='-c pg_dump_compatibility=cockroachdb'`, "--no-password", "--no-owner", "--no-privileges", `--schema="public"`},
		},
		{
			"the port named",
			DumpOptions{Target: Target{Host: "db", Port: 5000, User: "root", Database: "ledger"}, Schema: "public"},
			[]string{`--dbname=host='db' port='5000' user='root' dbname='ledger' options='-c pg_dump_compatibility=cockroachdb'`, "--no-password", "--no-owner", "--no-privileges", `--schema="public"`},
		},
		{
			"nothing is dropped, even when asked",
			DumpOptions{Target: Target{Host: "db", User: "root", Database: "ledger"}, Schema: "public", Drop: true},
			[]string{`--dbname=host='db' port='26257' user='root' dbname='ledger' options='-c pg_dump_compatibility=cockroachdb'`, "--no-password", "--no-owner", "--no-privileges", `--schema="public"`},
		},
		{
			"beside the options of the connection",
			DumpOptions{Target: Target{Host: "db", User: "root", Database: "ledger", Options: map[string]string{"sslmode": "disable"}}, Schema: "public"},
			[]string{`--dbname=host='db' port='26257' user='root' dbname='ledger' sslmode='disable' options='-c pg_dump_compatibility=cockroachdb'`, "--no-password", "--no-owner", "--no-privileges", `--schema="public"`},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := len(tt.o.Options)
			args, _ := cockroachDump(tt.o)
			if !slices.Equal(args, tt.want) {
				t.Errorf("got  %q\nwant %q", args, tt.want)
			}
			if len(tt.o.Options) != before {
				t.Errorf("the options of the connection were changed: %v", tt.o.Options)
			}
		})
	}
}

func TestSqliteDump(t *testing.T) {
	start := []string{"-safe", "-init", os.DevNull, "-cmd", ".timeout 5000", "file:/data/notes.db?mode=ro"}
	const drop = "DROP "
	tests := []struct {
		name string
		o    DumpOptions
		// want follows start. An entry that starts with "…" stands for an argument that holds the rest of it.
		want []string
	}{
		{"everything", DumpOptions{}, []string{".dump"}},
		{"tables, as patterns that match their names alone", DumpOptions{Tables: []string{"notes", "a_b%"}}, []string{`.dump "notes" "a\\_b\\%"`, "…tbl_name IN ('notes', 'a_b%')"}},
		{"a table whose name has quotes", DumpOptions{Tables: []string{`o'k "x"`}}, []string{`.dump "o'k \"x\""`, `…tbl_name IN ('o''k "x"')`}},
		{"the structure alone", DumpOptions{Content: StructureOnly}, []string{".schema --nosys"}},
		{"the structure of tables", DumpOptions{Content: StructureOnly, Tables: []string{"notes", "tags"}}, []string{`.schema --nosys "notes"`, `.schema --nosys "tags"`}},
		{"the data alone, in a transaction", DumpOptions{Content: DataOnly}, []string{"SELECT 'PRAGMA foreign_keys=OFF;'; SELECT 'BEGIN TRANSACTION;'", ".dump --data-only", "SELECT 'COMMIT;'"}},
		{"the data of tables", DumpOptions{Content: DataOnly, Tables: []string{"notes"}}, []string{"SELECT 'PRAGMA foreign_keys=OFF;'; SELECT 'BEGIN TRANSACTION;'", `.dump --data-only "notes"`, "SELECT 'COMMIT;'"}},
		{"dropping first", DumpOptions{Drop: true}, []string{"…" + drop, ".dump"}},
		{"dropping the tables named", DumpOptions{Drop: true, Tables: []string{"notes"}}, []string{"…name IN ('notes')", `.dump "notes"`, "…tbl_name IN ('notes')"}},
		{"dropping the structure alone", DumpOptions{Drop: true, Content: StructureOnly}, []string{"…" + drop, ".schema --nosys"}},
		{"the data alone drops nothing", DumpOptions{Drop: true, Content: DataOnly}, []string{"SELECT 'PRAGMA foreign_keys=OFF;'; SELECT 'BEGIN TRANSACTION;'", ".dump --data-only", "SELECT 'COMMIT;'"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.o.Path = "/data/notes.db"
			args, env := sqliteDump(tt.o)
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
}

func TestPgName(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"plain", "users", `"users"`},
		{"upper case and a space", "Order Items", `"Order Items"`},
		{"a quote", `a"b`, `"a""b"`},
		{"what pg_dump reads as a pattern", "a*b?", `"a*b?"`},
		{"empty", "", `""`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := pgName(tt.in); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

// The arguments of a program show to the other users of the machine, so a password goes in the environment.
func TestPasswordsStayOutOfTheArguments(t *testing.T) {
	const secret = "s3cret-PW"
	target := Target{Host: "db", Port: 1, User: "me", Password: secret, Database: "app", Path: "/data/a.db"}
	inArgs := func(args []string) bool {
		return slices.ContainsFunc(args, func(a string) bool { return strings.Contains(a, secret) })
	}
	for kind, d := range Dumpers {
		t.Run("dump "+kind, func(t *testing.T) {
			args, _ := d.command(DumpOptions{Target: target, Schema: "s", Tables: []string{"t"}})
			if inArgs(args) {
				t.Errorf("the password is in %q", args)
			}
		})
	}
	for kind, c := range Clients {
		t.Run("run "+kind, func(t *testing.T) {
			args, _ := c.command(RunOptions{Target: target})
			if inArgs(args) {
				t.Errorf("the password is in %q", args)
			}
		})
	}
}
