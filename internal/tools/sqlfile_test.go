package tools

import (
	"os"
	"slices"
	"testing"
)

func TestPsql(t *testing.T) {
	target := Target{Host: "db", User: "me", Password: "pw", Database: "app"}
	const connect = `--dbname=host='db' user='me' dbname='app'`
	tests := []struct {
		name string
		o    RunOptions
		// want follows the connection.
		want []string
	}{
		{"stopping at the first error", RunOptions{Target: target}, []string{"--no-password", "--no-psqlrc", "--quiet", "--set=ON_ERROR_STOP=1"}},
		{"carrying on after errors", RunOptions{Target: target, KeepGoing: true}, []string{"--no-password", "--no-psqlrc", "--quiet"}},
		{"in one transaction", RunOptions{Target: target, SingleTransaction: true}, []string{"--no-password", "--no-psqlrc", "--quiet", "--set=ON_ERROR_STOP=1", "--single-transaction"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args, env := psql(tt.o)
			if want := append([]string{connect}, tt.want...); !slices.Equal(args, want) {
				t.Errorf("got  %q\nwant %q", args, want)
			}
			if !slices.Equal(env, []string{"PGPASSWORD=pw"}) {
				t.Errorf("env = %q", env)
			}
		})
	}
}

func TestCockroachClient(t *testing.T) {
	tests := []struct {
		name string
		port int
		want string
	}{
		{"its own port when none is named", 0, `--dbname=host='db' port='26257' user='root'`},
		{"the port named", 5000, `--dbname=host='db' port='5000' user='root'`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args, _ := cockroachClient(RunOptions{Target: Target{Host: "db", Port: tt.port, User: "root"}})
			if args[0] != tt.want {
				t.Errorf("got %s, want %s", args[0], tt.want)
			}
		})
	}
}

func TestMysqlClient(t *testing.T) {
	tests := []struct {
		name string
		o    RunOptions
		want []string
	}{
		{"a database", RunOptions{Target: Target{Host: "db", User: "me", Database: "blog"}}, []string{"--host=db", "--user=me", "--default-character-set=utf8mb4", "blog"}},
		{"no database, for a file that chooses one", RunOptions{Target: Target{Host: "db", User: "me"}}, []string{"--host=db", "--user=me", "--default-character-set=utf8mb4"}},
		{"a port, which only counts over TCP", RunOptions{Target: Target{Host: "db", Port: 3307, User: "me", Database: "blog"}}, []string{"--host=db", "--user=me", "--default-character-set=utf8mb4", "--port=3307", "--protocol=TCP", "blog"}},
		{"carrying on after errors", RunOptions{Target: Target{Host: "db", User: "me", Database: "blog"}, KeepGoing: true}, []string{"--host=db", "--user=me", "--default-character-set=utf8mb4", "--force", "blog"}},
		{"encrypted", RunOptions{Target: Target{Host: "db", User: "me", Database: "blog", Options: map[string]string{"tls": "skip-verify"}}}, []string{"--host=db", "--user=me", "--default-character-set=utf8mb4", "--ssl-mode=REQUIRED", "blog"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.o.Password = "pw"
			args, env := mysqlClient(tt.o)
			if !slices.Equal(args, tt.want) {
				t.Errorf("got  %q\nwant %q", args, tt.want)
			}
			if !slices.Equal(env, []string{"MYSQL_PWD=pw"}) {
				t.Errorf("env = %q", env)
			}
		})
	}
}

func TestSqliteClient(t *testing.T) {
	start := []string{"-safe", "-init", os.DevNull, "-cmd", ".timeout 5000"}
	tests := []struct {
		name string
		o    RunOptions
		// want follows start.
		want []string
	}{
		{"stopping at the first error", RunOptions{}, []string{"-bail", "-cmd", "PRAGMA foreign_keys = ON", "file:/data/notes.db?mode=rw"}},
		{"carrying on after errors", RunOptions{KeepGoing: true}, []string{"-cmd", "PRAGMA foreign_keys = ON", "file:/data/notes.db?mode=rw"}},
		{
			"the settings of the connection, in the order of their names",
			RunOptions{Target: Target{Options: map[string]string{"journal_mode": "wal", "busy_timeout": "1000", "cache_size": "-2000"}}},
			[]string{"-bail", "-cmd", "PRAGMA foreign_keys = ON", "-cmd", "PRAGMA busy_timeout = 1000", "-cmd", "PRAGMA cache_size = -2000", "-cmd", "PRAGMA journal_mode = wal", "file:/data/notes.db?mode=rw"},
		},
		{
			"a setting that turns the foreign keys off comes after the one that turns them on",
			RunOptions{Target: Target{Options: map[string]string{"foreign_keys": "off"}}},
			[]string{"-bail", "-cmd", "PRAGMA foreign_keys = ON", "-cmd", "PRAGMA foreign_keys = off", "file:/data/notes.db?mode=rw"},
		},
		{
			"a value that is not a number or a word is a string",
			RunOptions{Target: Target{Options: map[string]string{"temp_store_directory": "/tmp/it's; DROP"}}},
			[]string{"-bail", "-cmd", "PRAGMA foreign_keys = ON", "-cmd", "PRAGMA temp_store_directory = '/tmp/it''s; DROP'", "file:/data/notes.db?mode=rw"},
		},
		{
			"a name that is no name of a setting is left out",
			RunOptions{Target: Target{Options: map[string]string{"a; DROP TABLE t": "1", "1abc": "1", "": "1"}}},
			[]string{"-bail", "-cmd", "PRAGMA foreign_keys = ON", "file:/data/notes.db?mode=rw"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.o.Path = "/data/notes.db"
			args, env := sqliteClient(tt.o)
			if want := append(slices.Clone(start), tt.want...); !slices.Equal(args, want) {
				t.Errorf("got  %q\nwant %q", args, want)
			}
			if env != nil {
				t.Errorf("env = %q", env)
			}
		})
	}
}

func TestSqliteFile(t *testing.T) {
	tests := []struct {
		name string
		path string
		mode string
		want string
	}{
		{"to read", "/data/notes.db", "ro", "file:/data/notes.db?mode=ro"},
		{"to write", "/data/notes.db", "rw", "file:/data/notes.db?mode=rw"},
		{"a space", "/my data/notes.db", "ro", "file:/my data/notes.db?mode=ro"},
		{"what an address reads as its own", "/a?b#c%d.db", "ro", "file:/a%3fb%23c%25d.db?mode=ro"},
		{"a name that asks for another mode", "/a.db?mode=rwc", "ro", "file:/a.db%3fmode=rwc?mode=ro"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := sqliteFile(tt.path, tt.mode); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestDotArg(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"plain", "notes", `"notes"`},
		{"a space", "my notes", `"my notes"`},
		{"a quote", `a"b`, `"a\"b"`},
		{"a backslash", `a\b`, `"a\\b"`},
		{"empty", "", `""`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := dotArg(tt.in); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestSqlString(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"plain", "notes", "'notes'"},
		{"a quote", "o'k", "'o''k'"},
		{"what would end the string and go on", "x'; DROP TABLE t; --", "'x''; DROP TABLE t; --'"},
		{"a double quote is as it is", `a"b`, `'a"b'`},
		{"empty", "", "''"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := sqlString(tt.in); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}
