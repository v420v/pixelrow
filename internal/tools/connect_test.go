package tools

import (
	"cmp"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestConnecting(t *testing.T) {
	t.Run("with psql and pg_dump", func(t *testing.T) {
		tests := []struct {
			name   string
			target Target
			want   string
			// wantEnv is an empty password alone when not set.
			wantEnv []string
		}{
			{
				name:    "names the host, the port, the user and the database, and puts the password in the environment",
				target:  Target{Host: "db", Port: 5432, User: "me", Password: "pw", Database: "app"},
				want:    `--dbname=host='db' port='5432' user='me' dbname='app'`,
				wantEnv: []string{"PGPASSWORD=pw"},
			},
			{
				name:   "leaves out a port and a database that are not set",
				target: Target{Host: "db", User: "me"},
				want:   `--dbname=host='db' user='me'`,
			},
			{
				name:   "escapes the quotes and backslashes of a value, and keeps its spaces",
				target: Target{Host: "db", User: `o'br\ien`, Database: "my app"},
				want:   `--dbname=host='db' user='o\'br\\ien' dbname='my app'`,
			},
			{
				name:   "checks the certificate against the name of the server through a tunnel",
				target: Target{Host: "127.0.0.1", Port: 50001, User: "me", ServerName: "db.example.com"},
				want:   `--dbname=host='db.example.com' hostaddr='127.0.0.1' port='50001' user='me'`,
			},
			{
				name:   "ignores a server name beside a host that is no address",
				target: Target{Host: "localhost", User: "me", ServerName: "db.example.com"},
				want:   `--dbname=host='localhost' user='me'`,
			},
			{
				name:   "writes connection parameters in the order of their names",
				target: Target{Host: "db", User: "me", Options: map[string]string{"sslmode": "verify-full", "connect_timeout": "10", "sslrootcert": "/certs/ca.pem"}},
				want:   `--dbname=host='db' user='me' connect_timeout='10' sslmode='verify-full' sslrootcert='/certs/ca.pem'`,
			},
			{
				name:   "passes the settings of the session as options",
				target: Target{Host: "db", User: "me", Options: map[string]string{"search_path": "app,public", "statement_timeout": "30s"}},
				want:   `--dbname=host='db' user='me' options='-c search_path=app,public -c statement_timeout=30s'`,
			},
			{
				name:   "escapes a space in a setting",
				target: Target{Host: "db", User: "me", Options: map[string]string{"application_title": "my app"}},
				want:   `--dbname=host='db' user='me' options='-c application_title=my\\ app'`,
			},
			{
				name:   "puts settings after those the user wrote as options",
				target: Target{Host: "db", User: "me", Options: map[string]string{"options": "-c geqo=off", "search_path": "app"}},
				want:   `--dbname=host='db' user='me' options='-c geqo=off -c search_path=app'`,
			},
			{
				name:   "writes parameters before settings",
				target: Target{Host: "db", User: "me", Options: map[string]string{"sslmode": "require", "search_path": "app"}},
				want:   `--dbname=host='db' user='me' sslmode='require' options='-c search_path=app'`,
			},
			{
				name:    "puts a service file in the environment",
				target:  Target{Host: "db", User: "me", Password: "pw", Options: map[string]string{"servicefile": "/etc/pg_service.conf", "service": "app"}},
				want:    `--dbname=host='db' user='me' service='app'`,
				wantEnv: []string{"PGPASSWORD=pw", "PGSERVICEFILE=/etc/pg_service.conf"},
			},
			{
				name:   "leaves out what would show a secret, and what only the driver knows",
				target: Target{Host: "db", User: "me", Options: map[string]string{"sslpassword": "key-secret", "krbspn": "x"}},
				want:   `--dbname=host='db' user='me'`,
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				got, env := pgConnect(tt.target)
				want := tt.want
				// The cases are about the rest of the argument: what a target without a password adds has cases of its own below.
				if tt.target.Password == "" {
					want += " passfile='" + noPassfile + "'"
				}
				if got != want {
					t.Errorf("got  %s\nwant %s", got, want)
				}
				wantEnv := tt.wantEnv
				if wantEnv == nil {
					wantEnv = []string{"PGPASSWORD="}
				}
				if !slices.Equal(env, wantEnv) {
					t.Errorf("env = %q, want %q", env, wantEnv)
				}
			})
		}
	})

	t.Run("with mysql and mysqldump", func(t *testing.T) {
		tests := []struct {
			name string
			// serverName is set when the connection goes through a tunnel.
			serverName string
			options    map[string]string
			// want is nil when the program is told nothing of encryption.
			want []string
		}{
			{
				name: "says nothing of encryption when the connection asks for none",
			},
			{
				name:    "encrypts and checks the certificate and its name when tls is true",
				options: map[string]string{"tls": "true"},
				want:    []string{"--ssl-mode=VERIFY_IDENTITY"},
			},
			{
				name:    "reads true in upper case",
				options: map[string]string{"tls": "TRUE"},
				want:    []string{"--ssl-mode=VERIFY_IDENTITY"},
			},
			{
				name:    "reads 1 as true",
				options: map[string]string{"tls": "1"},
				want:    []string{"--ssl-mode=VERIFY_IDENTITY"},
			},
			{
				name:       "checks the certificate but not its name through a tunnel",
				serverName: "db.example.com",
				options:    map[string]string{"tls": "true"},
				want:       []string{"--ssl-mode=VERIFY_CA"},
			},
			{
				name:    "encrypts without checking the certificate when tls is skip-verify",
				options: map[string]string{"tls": "skip-verify"},
				want:    []string{"--ssl-mode=REQUIRED"},
			},
			{
				name:    "encrypts when the server can when tls is preferred",
				options: map[string]string{"tls": "preferred"},
				want:    []string{"--ssl-mode=PREFERRED"},
			},
			{
				name:    "does not encrypt when tls is false",
				options: map[string]string{"tls": "false"},
				want:    []string{"--ssl-mode=DISABLED"},
			},
			{
				name:    "reads 0 as false",
				options: map[string]string{"tls": "0"},
				want:    []string{"--ssl-mode=DISABLED"},
			},
			{
				name:    "encrypts when a certificate file alone is set",
				options: map[string]string{"ssl-ca": "/ca.pem"},
				want:    []string{"--ssl-ca=/ca.pem", "--ssl-mode=VERIFY_IDENTITY"},
			},
			{
				name:    "passes every certificate file, in the order of their names",
				options: map[string]string{"ssl-key": "/key.pem", "ssl-ca": "/ca.pem", "ssl-cert": "/cert.pem"},
				want:    []string{"--ssl-ca=/ca.pem", "--ssl-cert=/cert.pem", "--ssl-key=/key.pem", "--ssl-mode=VERIFY_IDENTITY"},
			},
			{
				name:    "does not encrypt when tls is false beside a certificate file",
				options: map[string]string{"ssl-ca": "/ca.pem", "tls": "false"},
				want:    []string{"--ssl-ca=/ca.pem", "--ssl-mode=DISABLED"},
			},
			{
				name:    "says nothing of encryption for a mode only the driver knows",
				options: map[string]string{"tls": "custom"},
			},
			{
				name:    "says nothing of encryption for options that are not about it",
				options: map[string]string{"charset": "utf8mb4", "timeout": "5s"},
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := mysqlTLS(Target{ServerName: tt.serverName, Options: tt.options}); !slices.Equal(got, tt.want) {
					t.Errorf("got %q, want %q", got, tt.want)
				}
			})
		}
	})

	t.Run("with mariadb and mariadb-dump", func(t *testing.T) {
		tests := []struct {
			name string
			// serverName is set when the connection goes through a tunnel.
			serverName string
			options    map[string]string
			// want is nil when the program is told nothing of encryption.
			want []string
		}{
			{
				name: "says nothing of encryption when the connection asks for none",
			},
			{
				name:    "encrypts and checks the certificate when tls is true",
				options: map[string]string{"tls": "true"},
				want:    []string{"--ssl", "--ssl-verify-server-cert"},
			},
			{
				name:    "reads 1 as true",
				options: map[string]string{"tls": "1"},
				want:    []string{"--ssl", "--ssl-verify-server-cert"},
			},
			{
				name:       "checks the certificate through a tunnel as without one",
				serverName: "db.example.com",
				options:    map[string]string{"tls": "true"},
				want:       []string{"--ssl", "--ssl-verify-server-cert"},
			},
			{
				name:    "encrypts without checking the certificate when tls is skip-verify",
				options: map[string]string{"tls": "skip-verify"},
				want:    []string{"--ssl", "--skip-ssl-verify-server-cert"},
			},
			{
				name:    "does not check the certificate when tls is preferred",
				options: map[string]string{"tls": "preferred"},
				want:    []string{"--skip-ssl-verify-server-cert"},
			},
			{
				name:    "does not encrypt when tls is false",
				options: map[string]string{"tls": "false"},
				want:    []string{"--skip-ssl"},
			},
			{
				name:    "reads 0 as false",
				options: map[string]string{"tls": "0"},
				want:    []string{"--skip-ssl"},
			},
			{
				name:    "encrypts when a certificate file alone is set",
				options: map[string]string{"ssl-ca": "/ca.pem"},
				want:    []string{"--ssl-ca=/ca.pem", "--ssl", "--ssl-verify-server-cert"},
			},
			{
				name:    "passes every certificate file, in the order of their names",
				options: map[string]string{"ssl-key": "/key.pem", "ssl-ca": "/ca.pem", "ssl-cert": "/cert.pem"},
				want:    []string{"--ssl-ca=/ca.pem", "--ssl-cert=/cert.pem", "--ssl-key=/key.pem", "--ssl", "--ssl-verify-server-cert"},
			},
			{
				name:    "says nothing of encryption for a mode only the driver knows",
				options: map[string]string{"tls": "custom"},
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := mariadbTLS(Target{ServerName: tt.serverName, Options: tt.options}); !slices.Equal(got, tt.want) {
					t.Errorf("got %q, want %q", got, tt.want)
				}
			})
		}
	})

	t.Run("to a database in a file", func(t *testing.T) {
		dir := t.TempDir()
		there := filepath.Join(dir, "notes.db")
		if err := os.WriteFile(there, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		gone := filepath.Join(dir, "gone.db")
		tests := []struct {
			name string
			// path is "" for a database that is a server.
			path string
			// want is what the error says, and "" for none.
			want string
		}{
			{name: "asks for no file when the database is a server"},
			{name: "accepts a file that is there", path: there},
			{name: "says where a file that is not there should be", path: gone, want: "there is no file at " + gone},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				err := Target{Path: tt.path}.checkFile()
				if tt.want == "" && err != nil || tt.want != "" && (err == nil || err.Error() != tt.want) {
					t.Errorf("err = %v, want %q", err, tt.want)
				}
			})
		}
	})
}

func TestFindingAProgram(t *testing.T) {
	dir := t.TempDir()
	there := filepath.Join(dir, "pg_dump")
	if err := os.WriteFile(there, nil, 0o700); err != nil {
		t.Fatal(err)
	}
	gone := filepath.Join(dir, "gone")
	tests := []struct {
		name string
		// program is pg_dump when not set.
		program string
		// configured is where the config file places the program, and "" when it does not.
		configured string
		// want is "" when the program is not found.
		want string
		// wantErr is a part of what the error says.
		wantErr string
	}{
		{
			name:       "takes the program from where the config file places it",
			configured: there,
			want:       there,
		},
		{
			name:       "says where the program is not when the config file places it wrong",
			configured: gone,
			wantErr:    "pg_dump is not at " + gone,
		},
		{
			name:    "says that a program the machine does not have was not found",
			program: "pixelrow-no-such-program",
			wantErr: "pixelrow-no-such-program was not found",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Find(cmp.Or(tt.program, "pg_dump"), tt.configured)
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
			if tt.wantErr == "" && err != nil || tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)) {
				t.Errorf("err = %v, want %q", err, tt.wantErr)
			}
		})
	}
}

func TestPasswordFilesOfThePrograms(t *testing.T) {
	cases := []struct {
		name   string
		target Target
		want   string
	}{
		{
			name:   "keeps psql and pg_dump from looking a password up themselves when the app found none",
			target: Target{Host: "db", User: "me"},
			want:   "--dbname=host='db' user='me' passfile='" + noPassfile + "'",
		},
		{
			name:   "leaves out the passfile of the options then, which the app has read already",
			target: Target{Host: "db", User: "me", Options: map[string]string{"passfile": "/home/me/pgpass"}},
			want:   "--dbname=host='db' user='me' passfile='" + noPassfile + "'",
		},
		{
			name:   "names no password file beside a password",
			target: Target{Host: "db", User: "me", Password: "pw"},
			want:   "--dbname=host='db' user='me'",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got, _ := pgConnect(c.target); got != c.want {
				t.Errorf("got  %s\nwant %s", got, c.want)
			}
		})
	}
}

func TestOptionFiles(t *testing.T) {
	target := Target{Host: "db", User: "me", Password: "pw", Database: "blog"}
	cases := []struct {
		name string
		args func() ([]string, []string)
	}{
		{name: "mysqldump reads no option file", args: func() ([]string, []string) { return mysqldump(DumpOptions{Target: target, Schema: "blog"}) }},
		{name: "mariadb-dump reads no option file", args: func() ([]string, []string) { return mariadbDump(DumpOptions{Target: target, Schema: "blog"}) }},
		{name: "mysqldump reads no option file for TiDB", args: func() ([]string, []string) { return tidbDump(DumpOptions{Target: target, Schema: "blog"}) }},
		{name: "mysql reads no option file", args: func() ([]string, []string) { return mysqlClient(RunOptions{Target: target}) }},
		{name: "mariadb reads no option file", args: func() ([]string, []string) { return mariadbClient(RunOptions{Target: target}) }},
		{name: "mysql reads no option file for TiDB", args: func() ([]string, []string) { return tidbClient(RunOptions{Target: target}) }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			args, env := c.args()
			// The programs take --no-defaults only as their first argument.
			if len(args) == 0 || args[0] != "--no-defaults" {
				t.Errorf("got %v, want --no-defaults first", args)
			}
			if !slices.Equal(env, []string{"MYSQL_PWD=pw"}) {
				t.Errorf("got the environment %v, want the connection's password in MYSQL_PWD", env)
			}
		})
	}
}
