package tools

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestPgConnect(t *testing.T) {
	tests := []struct {
		name    string
		target  Target
		want    string
		wantEnv []string
	}{
		{
			"everything",
			Target{Host: "db", Port: 5432, User: "me", Password: "pw", Database: "app"},
			`--dbname=host='db' port='5432' user='me' dbname='app'`,
			[]string{"PGPASSWORD=pw"},
		},
		{
			"no port and no database",
			Target{Host: "db", User: "me"},
			`--dbname=host='db' user='me'`,
			[]string{"PGPASSWORD="},
		},
		{
			"values with quotes, backslashes and spaces",
			Target{Host: "db", User: `o'br\ien`, Database: "my app"},
			`--dbname=host='db' user='o\'br\\ien' dbname='my app'`,
			[]string{"PGPASSWORD="},
		},
		{
			"through a tunnel, the certificate is checked against the server's name",
			Target{Host: "127.0.0.1", Port: 50001, User: "me", ServerName: "db.example.com"},
			`--dbname=host='db.example.com' hostaddr='127.0.0.1' port='50001' user='me'`,
			[]string{"PGPASSWORD="},
		},
		{
			"a server name beside a host that is no address",
			Target{Host: "localhost", User: "me", ServerName: "db.example.com"},
			`--dbname=host='localhost' user='me'`,
			[]string{"PGPASSWORD="},
		},
		{
			"connection parameters, in the order of their names",
			Target{Host: "db", User: "me", Options: map[string]string{"sslmode": "verify-full", "connect_timeout": "10", "sslrootcert": "/certs/ca.pem"}},
			`--dbname=host='db' user='me' connect_timeout='10' sslmode='verify-full' sslrootcert='/certs/ca.pem'`,
			[]string{"PGPASSWORD="},
		},
		{
			"settings of the session",
			Target{Host: "db", User: "me", Options: map[string]string{"search_path": "app,public", "statement_timeout": "30s"}},
			`--dbname=host='db' user='me' options='-c search_path=app,public -c statement_timeout=30s'`,
			[]string{"PGPASSWORD="},
		},
		{
			"a setting with a space",
			Target{Host: "db", User: "me", Options: map[string]string{"application_title": "my app"}},
			`--dbname=host='db' user='me' options='-c application_title=my\\ app'`,
			[]string{"PGPASSWORD="},
		},
		{
			"settings after those the user wrote as options",
			Target{Host: "db", User: "me", Options: map[string]string{"options": "-c geqo=off", "search_path": "app"}},
			`--dbname=host='db' user='me' options='-c geqo=off -c search_path=app'`,
			[]string{"PGPASSWORD="},
		},
		{
			"parameters and settings",
			Target{Host: "db", User: "me", Options: map[string]string{"sslmode": "require", "search_path": "app"}},
			`--dbname=host='db' user='me' sslmode='require' options='-c search_path=app'`,
			[]string{"PGPASSWORD="},
		},
		{
			"a service file goes in the environment",
			Target{Host: "db", User: "me", Password: "pw", Options: map[string]string{"servicefile": "/etc/pg_service.conf", "service": "app"}},
			`--dbname=host='db' user='me' service='app'`,
			[]string{"PGPASSWORD=pw", "PGSERVICEFILE=/etc/pg_service.conf"},
		},
		{
			"what would show a secret, and what is the driver's alone, are left out",
			Target{Host: "db", User: "me", Options: map[string]string{"sslpassword": "key-secret", "krbspn": "x"}},
			`--dbname=host='db' user='me'`,
			[]string{"PGPASSWORD="},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, env := pgConnect(tt.target)
			if got != tt.want {
				t.Errorf("got  %s\nwant %s", got, tt.want)
			}
			if !slices.Equal(env, tt.wantEnv) {
				t.Errorf("env = %q, want %q", env, tt.wantEnv)
			}
		})
	}
}

func TestMysqlTLS(t *testing.T) {
	tests := []struct {
		name   string
		target Target
		want   []string
	}{
		{"nothing asked", Target{}, nil},
		{"on", Target{Options: map[string]string{"tls": "true"}}, []string{"--ssl-mode=VERIFY_IDENTITY"}},
		{"on, in upper case", Target{Options: map[string]string{"tls": "TRUE"}}, []string{"--ssl-mode=VERIFY_IDENTITY"}},
		{"on, as 1", Target{Options: map[string]string{"tls": "1"}}, []string{"--ssl-mode=VERIFY_IDENTITY"}},
		{"on, through a tunnel", Target{ServerName: "db.example.com", Options: map[string]string{"tls": "true"}}, []string{"--ssl-mode=VERIFY_CA"}},
		{"without checking the certificate", Target{Options: map[string]string{"tls": "skip-verify"}}, []string{"--ssl-mode=REQUIRED"}},
		{"when the server can", Target{Options: map[string]string{"tls": "preferred"}}, []string{"--ssl-mode=PREFERRED"}},
		{"off", Target{Options: map[string]string{"tls": "false"}}, []string{"--ssl-mode=DISABLED"}},
		{"off, as 0", Target{Options: map[string]string{"tls": "0"}}, []string{"--ssl-mode=DISABLED"}},
		{"a certificate file alone turns it on", Target{Options: map[string]string{"ssl-ca": "/ca.pem"}}, []string{"--ssl-ca=/ca.pem", "--ssl-mode=VERIFY_IDENTITY"}},
		{"every certificate file", Target{Options: map[string]string{"ssl-key": "/key.pem", "ssl-ca": "/ca.pem", "ssl-cert": "/cert.pem"}}, []string{"--ssl-ca=/ca.pem", "--ssl-cert=/cert.pem", "--ssl-key=/key.pem", "--ssl-mode=VERIFY_IDENTITY"}},
		{"a certificate file, and off", Target{Options: map[string]string{"ssl-ca": "/ca.pem", "tls": "false"}}, []string{"--ssl-ca=/ca.pem", "--ssl-mode=DISABLED"}},
		{"a mode of the driver's own", Target{Options: map[string]string{"tls": "custom"}}, nil},
		{"options that are not about encryption", Target{Options: map[string]string{"charset": "utf8mb4", "timeout": "5s"}}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := mysqlTLS(tt.target); !slices.Equal(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestMariadbTLS(t *testing.T) {
	tests := []struct {
		name   string
		target Target
		want   []string
	}{
		{"nothing asked", Target{}, nil},
		{"on", Target{Options: map[string]string{"tls": "true"}}, []string{"--ssl", "--ssl-verify-server-cert"}},
		{"on, as 1", Target{Options: map[string]string{"tls": "1"}}, []string{"--ssl", "--ssl-verify-server-cert"}},
		{"on, through a tunnel", Target{ServerName: "db.example.com", Options: map[string]string{"tls": "true"}}, []string{"--ssl", "--ssl-verify-server-cert"}},
		{"without checking the certificate", Target{Options: map[string]string{"tls": "skip-verify"}}, []string{"--ssl", "--skip-ssl-verify-server-cert"}},
		{"when the server can", Target{Options: map[string]string{"tls": "preferred"}}, []string{"--skip-ssl-verify-server-cert"}},
		{"off", Target{Options: map[string]string{"tls": "false"}}, []string{"--skip-ssl"}},
		{"off, as 0", Target{Options: map[string]string{"tls": "0"}}, []string{"--skip-ssl"}},
		{"a certificate file alone turns it on", Target{Options: map[string]string{"ssl-ca": "/ca.pem"}}, []string{"--ssl-ca=/ca.pem", "--ssl", "--ssl-verify-server-cert"}},
		{"every certificate file", Target{Options: map[string]string{"ssl-key": "/key.pem", "ssl-ca": "/ca.pem", "ssl-cert": "/cert.pem"}}, []string{"--ssl-ca=/ca.pem", "--ssl-cert=/cert.pem", "--ssl-key=/key.pem", "--ssl", "--ssl-verify-server-cert"}},
		{"a mode of the driver's own", Target{Options: map[string]string{"tls": "custom"}}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := mariadbTLS(tt.target); !slices.Equal(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCheckFile(t *testing.T) {
	dir := t.TempDir()
	there := filepath.Join(dir, "notes.db")
	if err := os.WriteFile(there, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	gone := filepath.Join(dir, "gone.db")
	tests := []struct {
		name string
		path string
		// want is what the error says, and "" for none.
		want string
	}{
		{"a database that is a server", "", ""},
		{"a file that is there", there, ""},
		{"a file that is not", gone, "there is no file at " + gone},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := Target{Path: tt.path}.checkFile()
			if tt.want == "" && err != nil || tt.want != "" && (err == nil || err.Error() != tt.want) {
				t.Errorf("err = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestFind(t *testing.T) {
	dir := t.TempDir()
	there := filepath.Join(dir, "pg_dump")
	if err := os.WriteFile(there, nil, 0o700); err != nil {
		t.Fatal(err)
	}
	gone := filepath.Join(dir, "gone")
	tests := []struct {
		name       string
		program    string
		configured string
		want       string
		// wantErr is a part of what the error says.
		wantErr string
	}{
		{"where the config file places it", "pg_dump", there, there, ""},
		{"placed where it is not", "pg_dump", gone, "", "pg_dump is not at " + gone},
		{"a program the machine does not have", "pixelrow-no-such-program", "", "", "pixelrow-no-such-program was not found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Find(tt.program, tt.configured)
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
			if tt.wantErr == "" && err != nil || tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)) {
				t.Errorf("err = %v, want %q", err, tt.wantErr)
			}
		})
	}
}
