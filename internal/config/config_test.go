package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// write puts text in a config file of its own folder, with the mode a config file must have.
func write(t *testing.T, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestReadingTheConfigFile(t *testing.T) {
	t.Run("for its connections", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		tests := []struct {
			name string
			text string
			// want is nil for a file of no connection.
			want []Connection
		}{
			{
				name: "gives no connection for an empty file",
			},
			{
				name: "gives no connection for a file of comments alone",
				text: "# nothing yet\n",
			},
			{
				name: "takes a connection as one of postgres when its kind is left out",
				text: "[connections.local]\nhost = \"127.0.0.1\"\nport = 5432\nuser = \"me\"\npassword = \"secret\"\ndatabase = \"app\"\n",
				want: []Connection{{Name: "local", Kind: "postgres", Host: "127.0.0.1", Port: 5432, User: "me", Password: "secret", Database: "app"}},
			},
			{
				name: "takes the kind a connection names",
				text: "[connections.blog]\nkind = \"mysql\"\nhost = \"db\"\n",
				want: []Connection{{Name: "blog", Kind: "mysql", Host: "db"}},
			},
			{
				name: "keeps the connections in the order of the file",
				text: "[connections.zebra]\nhost = \"z\"\n[connections.apple]\nhost = \"a\"\n[connections.mango]\nhost = \"m\"\n",
				want: []Connection{{Name: "zebra", Kind: "postgres", Host: "z"}, {Name: "apple", Kind: "postgres", Host: "a"}, {Name: "mango", Kind: "postgres", Host: "m"}},
			},
			{
				name: "accepts a name with a space",
				text: "[connections.\"My DB\"]\nhost = \"h\"\n",
				want: []Connection{{Name: "My DB", Kind: "postgres", Host: "h"}},
			},
			{
				name: "reads the color of a connection, and that it is read-only",
				text: "[connections.production]\nhost = \"h\"\ncolor = \"#dc2626\"\nreadonly = true\n",
				want: []Connection{{Name: "production", Kind: "postgres", Host: "h", Color: "#dc2626", ReadOnly: true}},
			},
			{
				name: "reads the space of a connection, without the blanks around its name",
				text: "[connections.a]\nhost = \"h\"\nspace = \"Side Project\"\n[connections.b]\nhost = \"h\"\nspace = \"  Storefront  \"\n",
				want: []Connection{{Name: "a", Kind: "postgres", Host: "h", Space: "Side Project"}, {Name: "b", Kind: "postgres", Host: "h", Space: "Storefront"}},
			},
			{
				name: "takes a space of blanks as no space",
				text: "[connections.a]\nhost = \"h\"\nspace = \"  \"\n",
				want: []Connection{{Name: "a", Kind: "postgres", Host: "h"}},
			},
			{
				name: "reads the group of a connection, without the blanks around its name",
				text: "[connections.a]\nhost = \"h\"\nspace = \"Storefront\"\ngroup = \"Development\"\n[connections.b]\nhost = \"h\"\ngroup = \"  Production  \"\n",
				want: []Connection{{Name: "a", Kind: "postgres", Host: "h", Space: "Storefront", Group: "Development"}, {Name: "b", Kind: "postgres", Host: "h", Group: "Production"}},
			},
			{
				name: "takes a group of blanks as no group",
				text: "[connections.a]\nhost = \"h\"\ngroup = \"  \"\n",
				want: []Connection{{Name: "a", Kind: "postgres", Host: "h"}},
			},
			{
				name: "accepts a short color",
				text: "[connections.a]\nhost = \"h\"\ncolor = \"#F0a\"\n",
				want: []Connection{{Name: "a", Kind: "postgres", Host: "h", Color: "#F0a"}},
			},
			{
				name: "reads an ssh server written as a string",
				text: "[connections.a]\nhost = \"db.internal\"\nssh = \"bastion\"\n",
				want: []Connection{{Name: "a", Kind: "postgres", Host: "db.internal", SSH: SSH{Host: "bastion"}}},
			},
			{
				name: "reads an ssh server written as a table",
				text: "[connections.a]\nhost = \"db.internal\"\n[connections.a.ssh]\nhost = \"bastion\"\nuser = \"me\"\nport = 2222\nkey = \"~/.ssh/id\"\npassphrase = \"p\"\npassword = \"w\"\n",
				want: []Connection{{Name: "a", Kind: "postgres", Host: "db.internal", SSH: SSH{Host: "bastion", User: "me", Port: 2222, Key: "~/.ssh/id", Passphrase: "p", Password: "w"}}},
			},
			{
				name: "keeps options of every type as text",
				text: "[connections.a]\nhost = \"h\"\n[connections.a.options]\nsslmode = \"verify-full\"\nconnect_timeout = 10\nratio = 1.5\ntls = true\n",
				want: []Connection{{Name: "a", Kind: "postgres", Host: "h", Options: Options{"sslmode": "verify-full", "connect_timeout": "10", "ratio": "1.5", "tls": "true"}}},
			},
			{
				name: "finds the home folder in an option that names a file",
				text: "[connections.a]\nhost = \"h\"\n[connections.a.options]\nsslrootcert = \"~/certs/ca.pem\"\nsearch_path = \"~\"\n",
				want: []Connection{{Name: "a", Kind: "postgres", Host: "h", Options: Options{"sslrootcert": filepath.Join(home, "certs/ca.pem"), "search_path": "~"}}},
			},
			{
				name: "finds the home folder in the password file of a connection",
				text: "[connections.shop]\nhost = \"h\"\npassword_file = \"~/work/.pgpass\"\n",
				want: []Connection{{Name: "shop", Kind: "postgres", Host: "h", PasswordFile: filepath.Join(home, "work/.pgpass")}},
			},
			{
				name: "finds the home folder in the path of a database",
				text: "[connections.notes]\nkind = \"sqlite\"\npath = \"~/Documents/notes.db\"\n",
				want: []Connection{{Name: "notes", Kind: "sqlite", Path: filepath.Join(home, "Documents/notes.db")}},
			},
			{
				name: "takes the whole path of a database, made plain",
				text: "[connections.notes]\nkind = \"sqlite\"\npath = \"/var/data/../notes.db\"\n",
				want: []Connection{{Name: "notes", Kind: "sqlite", Path: "/var/notes.db"}},
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				got, err := Load(write(t, tt.text))
				if err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(got.Connections, tt.want) {
					t.Errorf("got  %+v\nwant %+v", got.Connections, tt.want)
				}
			})
		}

		t.Run("looks for the password file of a connection from the folder of the file", func(t *testing.T) {
			path := write(t, "[connections.shop]\nhost = \"h\"\npassword_file = \"secrets/pgpass\"\n")
			got, err := Load(path)
			if err != nil {
				t.Fatal(err)
			}
			if want := filepath.Join(filepath.Dir(path), "secrets/pgpass"); len(got.Connections) != 1 || got.Connections[0].PasswordFile != want {
				t.Errorf("got %+v, want the password file %s", got.Connections, want)
			}
		})
		t.Run("reads a file that names a password file and holds no password with any permissions", func(t *testing.T) {
			path := write(t, "[connections.shop]\nhost = \"h\"\npassword_file = \"~/.pgpass\"\n")
			if err := os.Chmod(path, 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := Load(path); err != nil {
				t.Errorf("got %v, want the file read", err)
			}
		})
		t.Run("looks for the path of a database from the folder of the file", func(t *testing.T) {
			path := write(t, "[connections.notes]\nkind = \"sqlite\"\npath = \"data/notes.db\"\n")
			got, err := Load(path)
			if err != nil {
				t.Fatal(err)
			}
			if want := filepath.Join(filepath.Dir(path), "data/notes.db"); len(got.Connections) != 1 || got.Connections[0].Path != want {
				t.Errorf("got %+v, want the path %s", got.Connections, want)
			}
		})
	})

	t.Run("with a mistake", func(t *testing.T) {
		tests := []struct {
			name string
			text string
			// want is a part of what the error says.
			want string
		}{
			{
				name: "refuses a theme the app does not have",
				text: "theme = \"sepia\"\n",
				want: `unknown theme "sepia": write one of light, dark, system`,
			},
			{
				name: "refuses a size of the editor too small to read",
				text: "[editor]\nsize = 7\n",
				want: "editor has an invalid size 7: write one from 8 to 40",
			},
			{
				name: "refuses a size of the editor too large for a pane",
				text: "[editor]\nsize = 40.5\n",
				want: "editor has an invalid size 40.5: write one from 8 to 40",
			},
			{
				name: "refuses a size of the editor that is not a number",
				text: "[editor]\nsize = nan\n",
				want: "editor has an invalid size NaN: write one from 8 to 40",
			},
			{
				name: "refuses a negative number of seconds to notify after",
				text: "notify_after = -1\n",
				want: "notify_after has an invalid number of seconds -1: write 0 for no notifications, or a number above it",
			},
			{
				name: "refuses fewer rows of a result than are of use",
				text: "[results]\nmax_rows = 99\n",
				want: "results has an invalid max_rows 99: write one from 100 to 100000",
			},
			{
				name: "refuses more rows of a result than the app keeps in memory",
				text: "[results]\nmax_rows = 100001\n",
				want: "results has an invalid max_rows 100001: write one from 100 to 100000",
			},
			{
				name: "refuses a page of a table of too few rows",
				text: "[results]\npage_rows = 49\n",
				want: "results has an invalid page_rows 49: write one from 50 to 10000",
			},
			{
				name: "refuses a page of a table of too many rows",
				text: "[results]\npage_rows = 10001\n",
				want: "results has an invalid page_rows 10001: write one from 50 to 10000",
			},
			{
				name: "refuses a key the results do not have",
				text: "[results]\nrows = 500\n",
				want: `unknown key "results.rows"`,
			},
			{
				name: "refuses a key the editor does not have",
				text: "[editor]\nfamily = \"Menlo\"\n",
				want: `unknown key "editor.family"`,
			},
			{
				name: "names the line of what is not TOML",
				text: "host = \n",
				want: "line 1: ",
			},
			{
				name: "names the line of a mistake on a later line",
				text: "[connections.a]\nhost = \"h\"\nport = \n",
				want: "line 3: ",
			},
			{
				name: "refuses an unknown key of a connection",
				text: "[connections.a]\nhost = \"h\"\nhots = \"x\"\n",
				want: `unknown key "connections.a.hots"`,
			},
			{
				name: "refuses a group that is a number, and says to write a name in quotes",
				text: "[connections.a]\nhost = \"h\"\ngroup = 3\n",
				want: `connection "a" has an invalid group 3: write a name in quotes, as group = "Production"`,
			},
			{
				name: "refuses a group that is a list, as a connection is in one group",
				text: "[connections.a]\nhost = \"h\"\ngroup = [\"Development\", \"Production\"]\n",
				want: `connection "a" has an invalid group [Development Production]: write a name in quotes`,
			},
			{
				name: "refuses an unknown table",
				text: "[servers.a]\nhost = \"h\"\n",
				want: `unknown key "servers`,
			},
			{
				name: "refuses a color of a space that is no color",
				text: "[spaces.a]\ncolor = \"green\"\n",
				want: `space "a" has an invalid color "green"`,
			},
			{
				name: "refuses one among the colors of a space that is no color",
				text: "[spaces.a]\ncolors = [\"#fff\", \"#12345\"]\n",
				want: `space "a" has an invalid color "#12345"`,
			},
			{
				name: "refuses a space with both a color and colors",
				text: "[spaces.a]\ncolor = \"#fff\"\ncolors = [\"#fff\", \"#000\"]\n",
				want: `space "a" has both color and colors`,
			},
			{
				name: "refuses a space with one color written as colors",
				text: "[spaces.a]\ncolors = [\"#fff\"]\n",
				want: `space "a" has one color in colors`,
			},
			{
				name: "refuses an unknown key of a space",
				text: "[spaces.a]\ncolour = \"#fff\"\n",
				want: `unknown key "spaces.a.colour"`,
			},
			{
				name: "refuses an unknown tool",
				text: "[tools]\npg_dumpall = \"/bin/x\"\n",
				want: `unknown tool "pg_dumpall"`,
			},
			{
				name: "refuses a connection with both a host and a path",
				text: "[connections.a]\nhost = \"h\"\npath = \"a.db\"\n",
				want: `connection "a" has both host and path`,
			},
			{
				name: "refuses a connection with both a path and an ssh server",
				text: "[connections.a]\npath = \"a.db\"\nssh = \"bastion\"\n",
				want: `connection "a" has both path and ssh`,
			},
			{
				name: "refuses a connection with neither a host nor a path",
				text: "[connections.a]\nuser = \"me\"\n",
				want: `connection "a" has no host`,
			},
			{
				name: "refuses a host of spaces",
				text: "[connections.a]\nhost = \"  \"\n",
				want: `connection "a" has no host`,
			},
			{
				name: "refuses a port too large",
				text: "[connections.a]\nhost = \"h\"\nport = 65536\n",
				want: `connection "a" has an invalid port 65536`,
			},
			{
				name: "refuses a port below zero",
				text: "[connections.a]\nhost = \"h\"\nport = -1\n",
				want: `connection "a" has an invalid port -1`,
			},
			{
				name: "refuses a color written by its name, and says how to write one",
				text: "[connections.a]\nhost = \"h\"\ncolor = \"red\"\n",
				want: `invalid color "red": write it as #rgb or #rrggbb`,
			},
			{
				name: "refuses a color of four digits",
				text: "[connections.a]\nhost = \"h\"\ncolor = \"#abcd\"\n",
				want: `invalid color "#abcd"`,
			},
			{
				name: "refuses a color without its sign",
				text: "[connections.a]\nhost = \"h\"\ncolor = \"dc2626\"\n",
				want: `invalid color "dc2626"`,
			},
			{
				name: "refuses an option that names the host, and says where to set it",
				text: "[connections.a]\nhost = \"h\"\n[connections.a.options]\nhost = \"evil\"\n",
				want: `connection "a" sets host in options: set it on the connection itself`,
			},
			{
				name: "refuses an option that names the address",
				text: "[connections.a]\nhost = \"h\"\n[connections.a.options]\nhostaddr = \"10.0.0.1\"\n",
				want: "sets hostaddr in options",
			},
			{
				name: "refuses an option that names the port",
				text: "[connections.a]\nhost = \"h\"\n[connections.a.options]\nport = 1\n",
				want: "sets port in options",
			},
			{
				name: "refuses an option that names the user",
				text: "[connections.a]\nhost = \"h\"\n[connections.a.options]\nuser = \"root\"\n",
				want: "sets user in options",
			},
			{
				name: "refuses an option that names the password",
				text: "[connections.a]\nhost = \"h\"\n[connections.a.options]\npassword = \"x\"\n",
				want: "sets password in options",
			},
			{
				name: "refuses an option that names the database",
				text: "[connections.a]\nhost = \"h\"\n[connections.a.options]\ndbname = \"x\"\n",
				want: "sets dbname in options",
			},
			{
				name: "refuses an option that is a list",
				text: "[connections.a]\nhost = \"h\"\n[connections.a.options]\nhosts = [\"a\"]\n",
				want: "options.hosts must be a string, a number or a boolean",
			},
			{
				name: "refuses options that are no table",
				text: "[connections.a]\nhost = \"h\"\noptions = \"sslmode=require\"\n",
				want: "options must be a table",
			},
			{
				name: "refuses an ssh table without a host",
				text: "[connections.a]\nhost = \"h\"\n[connections.a.ssh]\nuser = \"me\"\n",
				want: "ssh has no host",
			},
			{
				name: "refuses an unknown key of ssh",
				text: "[connections.a]\nhost = \"h\"\n[connections.a.ssh]\nhost = \"b\"\nkeyfile = \"k\"\n",
				want: `unknown key "keyfile" in ssh`,
			},
			{
				name: "refuses an ssh port written as text",
				text: "[connections.a]\nhost = \"h\"\n[connections.a.ssh]\nhost = \"b\"\nport = \"22\"\n",
				want: "ssh.port has the wrong type",
			},
			{
				name: "refuses an ssh user written as a number",
				text: "[connections.a]\nhost = \"h\"\n[connections.a.ssh]\nhost = \"b\"\nuser = 1\n",
				want: "ssh.user has the wrong type",
			},
			{
				name: "refuses an ssh port too large",
				text: "[connections.a]\nhost = \"h\"\n[connections.a.ssh]\nhost = \"b\"\nport = 70000\n",
				want: "ssh has an invalid port 70000",
			},
			{
				name: "refuses ssh written as a number",
				text: "[connections.a]\nhost = \"h\"\nssh = 22\n",
				want: "ssh must be a string or a table",
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				got, err := Load(write(t, tt.text))
				if err == nil {
					t.Fatalf("no error, and %+v", got)
				}
				if !strings.Contains(err.Error(), tt.want) {
					t.Errorf("the error says %q, which lacks %q", err, tt.want)
				}
				if len(got.Connections) != 0 || got.Tools != nil {
					t.Errorf("a file with a mistake gave %+v", got)
				}
			})
		}
	})

	t.Run("by its permissions", func(t *testing.T) {
		const open = "[connections.a]\nhost = \"h\"\n"
		const secret = "[connections.a]\nhost = \"h\"\npassword = \"p\"\n"
		tests := []struct {
			name string
			text string
			mode os.FileMode
			// want is a part of what the error says, and "" for a file that is read.
			want string
		}{
			{
				name: "reads a file that its owner alone can read and write",
				text: secret,
				mode: 0o600,
			},
			{
				name: "reads a file of mode 0644 that holds no password",
				text: open,
				mode: 0o644,
			},
			{
				name: "refuses a file that everyone can read and holds a password, and says what to run",
				text: secret,
				mode: 0o644,
				want: "its permissions are 0644 but must be 0600",
			},
			{
				name: "refuses a file of mode 0644 that holds the passphrase of an SSH key",
				text: "[connections.a]\nhost = \"h\"\n[connections.a.ssh]\nhost = \"s\"\npassphrase = \"p\"\n",
				mode: 0o644,
				want: "its permissions are 0644 but must be 0600",
			},
			{
				name: "refuses a file of mode 0644 that holds the password of an SSH server",
				text: "[connections.a]\nhost = \"h\"\n[connections.a.ssh]\nhost = \"s\"\npassword = \"p\"\n",
				mode: 0o644,
				want: "its permissions are 0644 but must be 0600",
			},
			{
				name: "refuses a file that its group can read and holds a password",
				text: secret,
				mode: 0o640,
				want: "its permissions are 0640 but must be 0600",
			},
			{
				name: "refuses a file that its owner cannot write and holds a password",
				text: secret,
				mode: 0o400,
				want: "its permissions are 0400 but must be 0600",
			},
			{
				name: "refuses a file that can be run and holds a password",
				text: secret,
				mode: 0o700,
				want: "its permissions are 0700 but must be 0600",
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				path := write(t, tt.text)
				if err := os.Chmod(path, tt.mode); err != nil {
					t.Fatal(err)
				}
				got, err := Load(path)
				if tt.want == "" {
					if err != nil || len(got.Connections) != 1 {
						t.Errorf("got %+v, %v", got, err)
					}
					return
				}
				if err == nil || !strings.Contains(err.Error(), tt.want) {
					t.Fatalf("the error says %v, which lacks %q", err, tt.want)
				}
				if !strings.Contains(err.Error(), "run chmod 600 '"+path+"'") {
					t.Errorf("the error does not say what to run: %v", err)
				}
				if len(got.Connections) != 0 {
					t.Errorf("a file that is not private was read: %+v", got)
				}
			})
		}
	})

	t.Run("gives nothing, and no error, when there is no file", func(t *testing.T) {
		got, err := Load(filepath.Join(t.TempDir(), "none.toml"))
		if err != nil || len(got.Connections) != 0 || got.Tools != nil {
			t.Errorf("got %+v, %v, want nothing", got, err)
		}
	})

	t.Run("for its tools", func(t *testing.T) {
		t.Run("reads where each program is placed", func(t *testing.T) {
			got, err := Load(write(t, "[tools]\npg_dump = \"/opt/pg/bin/pg_dump\"\nssh = \"/usr/bin/ssh\"\n"))
			if err != nil {
				t.Fatal(err)
			}
			want := map[string]string{"pg_dump": "/opt/pg/bin/pg_dump", "ssh": "/usr/bin/ssh"}
			if !reflect.DeepEqual(got.Tools, want) {
				t.Errorf("got %v, want %v", got.Tools, want)
			}
		})
		for _, name := range knownTools {
			t.Run("accepts a place for "+name, func(t *testing.T) {
				got, err := Load(write(t, "[tools]\n"+name+" = \"/bin/x\"\n"))
				if err != nil || got.Tools[name] != "/bin/x" {
					t.Errorf("got %v, %v", got.Tools, err)
				}
			})
		}
	})

	t.Run("for its language", func(t *testing.T) {
		tests := []struct {
			name string
			text string
			// want is "" for the language of the system.
			want string
		}{
			{
				name: "follows the system when the file names none",
				text: "[connections.a]\nhost = \"h\"\n",
			},
			{
				name: "takes the language the file names",
				text: "language = \"ja\"\n[connections.a]\nhost = \"h\"\n",
				want: "ja",
			},
			{
				name: "takes the language without the blanks around it",
				text: "language = \" ja \"\n",
				want: "ja",
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				got, err := Load(write(t, tt.text))
				if err != nil || got.Language != tt.want {
					t.Errorf("got %q, %v, want %q", got.Language, err, tt.want)
				}
			})
		}
	})

	t.Run("for the tabs of the last run", func(t *testing.T) {
		tests := []struct {
			name string
			text string
			// want is whether the app is to keep no tabs.
			want bool
		}{
			{
				name: "keeps the tabs when the file says nothing of them",
				text: "[connections.a]\nhost = \"h\"\n",
			},
			{
				name: "keeps the tabs when restore_tabs is true",
				text: "restore_tabs = true\n",
			},
			{
				name: "keeps no tabs when restore_tabs is false",
				text: "restore_tabs = false\n",
				want: true,
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				got, err := Load(write(t, tt.text))
				if err != nil || got.ForgetTabs != tt.want {
					t.Errorf("got %v, %v, want %v", got.ForgetTabs, err, tt.want)
				}
			})
		}
	})

	t.Run("for its notifications", func(t *testing.T) {
		tests := []struct {
			name string
			text string
			// after is 0 for the seconds the app decides itself.
			after int
			none  bool
		}{
			{
				name: "leaves the seconds to notify after to the app when the file names none",
				text: "[connections.a]\nhost = \"h\"\n",
			},
			{
				name:  "takes the seconds to notify after that the file names",
				text:  "notify_after = 3\n",
				after: 3,
			},
			{
				name: "notifies of nothing when notify_after is 0",
				text: "notify_after = 0\n",
				none: true,
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				got, err := Load(write(t, tt.text))
				if err != nil || got.NotifyAfter != tt.after || got.NoNotify != tt.none {
					t.Errorf("got %d, %v, %v, want %d, %v", got.NotifyAfter, got.NoNotify, err, tt.after, tt.none)
				}
			})
		}
	})

	t.Run("for its theme", func(t *testing.T) {
		tests := []struct {
			name string
			text string
			// want is "" for the appearance of the system.
			want string
		}{
			{
				name: "follows the system when the file names no theme",
				text: "[connections.a]\nhost = \"h\"\n",
			},
			{
				name: "takes the light theme",
				text: "theme = \"light\"\n",
				want: "light",
			},
			{
				name: "takes the dark theme",
				text: "theme = \"dark\"\n",
				want: "dark",
			},
			{
				name: "follows the system when the file says so",
				text: "theme = \"system\"\n",
			},
			{
				name: "takes the theme without the blanks around it",
				text: "theme = \" dark \"\n",
				want: "dark",
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				got, err := Load(write(t, tt.text))
				if err != nil || got.Theme != tt.want {
					t.Errorf("got %q, %v, want %q", got.Theme, err, tt.want)
				}
			})
		}
	})

	t.Run("for its editor", func(t *testing.T) {
		tests := []struct {
			name string
			text string
			// want has a zero field for what the app decides itself.
			want Editor
		}{
			{
				name: "leaves the font and the size of the editor to the app when the file names none",
				text: "[connections.a]\nhost = \"h\"\n",
			},
			{
				name: "takes the font and the size the file names",
				text: "[editor]\nfont = \"JetBrains Mono\"\nsize = 15\n",
				want: Editor{Font: "JetBrains Mono", Size: 15},
			},
			{
				name: "takes a size that is not a whole number",
				text: "[editor]\nsize = 13.5\n",
				want: Editor{Size: 13.5},
			},
			{
				name: "takes a font without a size",
				text: "[editor]\nfont = \"Menlo\"\n",
				want: Editor{Font: "Menlo"},
			},
			{
				name: "takes the font without the blanks around its name",
				text: "[editor]\nfont = \" Menlo \"\n",
				want: Editor{Font: "Menlo"},
			},
			{
				name: "takes the smallest size",
				text: "[editor]\nsize = 8\n",
				want: Editor{Size: 8},
			},
			{
				name: "takes the largest size",
				text: "[editor]\nsize = 40\n",
				want: Editor{Size: 40},
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				got, err := Load(write(t, tt.text))
				if err != nil || got.Editor != tt.want {
					t.Errorf("got %+v, %v, want %+v", got.Editor, err, tt.want)
				}
			})
		}
	})

	t.Run("for its results", func(t *testing.T) {
		tests := []struct {
			name string
			text string
			// want has a zero field for what the app decides itself.
			want Results
		}{
			{
				name: "leaves both numbers of rows to the app when the file names none",
				text: "[connections.a]\nhost = \"h\"\n",
			},
			{
				name: "takes the rows of a result and of a page the file names",
				text: "[results]\nmax_rows = 5000\npage_rows = 500\n",
				want: Results{MaxRows: 5000, PageRows: 500},
			},
			{
				name: "takes one number and leaves the other to the app",
				text: "[results]\npage_rows = 200\n",
				want: Results{PageRows: 200},
			},
			{
				name: "takes the fewest rows it allows",
				text: "[results]\nmax_rows = 100\npage_rows = 50\n",
				want: Results{MaxRows: 100, PageRows: 50},
			},
			{
				name: "takes the most rows it allows",
				text: "[results]\nmax_rows = 100000\npage_rows = 10000\n",
				want: Results{MaxRows: 100000, PageRows: 10000},
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				got, err := Load(write(t, tt.text))
				if err != nil || got.Results != tt.want {
					t.Errorf("got %+v, %v, want %+v", got.Results, err, tt.want)
				}
			})
		}
	})

	t.Run("for its spaces", func(t *testing.T) {
		path := write(t, "[spaces.Shop]\ncolor = \"#2f9461\"\n[spaces.\" Content \"]\ncolors = [\"#4a6fe3\", \"#7c3aed\", \"#F0a\"]\n[spaces.Plain]\n")
		got, err := Load(path)
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Spaces) != 3 {
			t.Fatalf("got %v, want three spaces", got.Spaces)
		}
		tests := []struct {
			name string
			// space is the name the connections give it.
			space string
			want  Space
		}{
			{
				name:  "reads the one color of a space",
				space: "Shop",
				want:  Space{Colors: []string{"#2f9461"}},
			},
			{
				name:  "reads the colors of a space, found by its name without the blanks around it",
				space: "Content",
				want:  Space{Colors: []string{"#4a6fe3", "#7c3aed", "#F0a"}},
			},
			{
				name:  "reads a space of no color",
				space: "Plain",
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if space, ok := got.Spaces[tt.space]; !ok || !reflect.DeepEqual(space, tt.want) {
					t.Errorf("got  %v, %v\nwant %v", space, ok, tt.want)
				}
			})
		}
	})

	t.Run("for a path", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		// dir is the folder of the config file.
		const dir = "/etc/pixelrow"
		tests := []struct {
			name string
			path string
			want string
		}{
			{name: "finds the home folder", path: "~/a/b.db", want: filepath.Join(home, "a/b.db")},
			{name: "keeps a whole path", path: "/var/data/a.db", want: "/var/data/a.db"},
			{name: "makes plain a whole path that goes up", path: "/var/data/../a.db", want: "/var/a.db"},
			{name: "looks for a name beside the config file", path: "a.db", want: "/etc/pixelrow/a.db"},
			{name: "looks in a folder beside the config file", path: "data/a.db", want: "/etc/pixelrow/data/a.db"},
			{name: "looks above the config file", path: "../a.db", want: "/etc/a.db"},
			{name: "takes a tilde that is no home folder as part of a name", path: "~a.db", want: "/etc/pixelrow/~a.db"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				got, err := absolute(tt.path, dir)
				if err != nil || got != tt.want {
					t.Errorf("absolute(%q, %q) = %q, %v, want %q", tt.path, dir, got, err, tt.want)
				}
			})
		}
	})

	t.Run("names its path for a shell", func(t *testing.T) {
		tests := []struct {
			name string
			path string
			want string
		}{
			{name: "in single quotes", path: "/home/me/config.toml", want: "'/home/me/config.toml'"},
			{name: "with a space kept inside the quotes", path: "/home/my name/config.toml", want: "'/home/my name/config.toml'"},
			{name: "with a quote escaped", path: "/home/o'brien/config.toml", want: `'/home/o'\''brien/config.toml'`},
			{name: "so that nothing in it is run", path: "/tmp/$(rm -rf ~)/`id`", want: "'/tmp/$(rm -rf ~)/`id`'"},
			{name: "as two quotes when it is empty", want: "''"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := shellQuote(tt.path); got != tt.want {
					t.Errorf("got %s, want %s", got, tt.want)
				}
			})
		}
	})

	t.Run("from its place", func(t *testing.T) {
		home := t.TempDir()
		tests := []struct {
			name string
			// xdg is what XDG_CONFIG_HOME holds, and "" when it is not set.
			xdg  string
			want string
		}{
			{
				name: "looks in the folder XDG names",
				xdg:  "/custom/config",
				want: "/custom/config/pixelrow/config.toml",
			},
			{
				name: "looks in the home folder otherwise",
				want: filepath.Join(home, ".config/pixelrow/config.toml"),
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				t.Setenv("HOME", home)
				t.Setenv("XDG_CONFIG_HOME", tt.xdg)
				got, err := Path()
				if err != nil || got != tt.want {
					t.Errorf("got %q, %v, want %q", got, err, tt.want)
				}
			})
		}
	})
}

func TestTheDestinationOfATunnel(t *testing.T) {
	tests := []struct {
		name string
		ssh  SSH
		want string
	}{
		{name: "is the host alone when no user is set", ssh: SSH{Host: "bastion"}, want: "bastion"},
		{name: "has the user before the host", ssh: SSH{Host: "bastion.example.com", User: "me"}, want: "me@bastion.example.com"},
		{name: "leaves out the port", ssh: SSH{Host: "bastion", User: "me", Port: 2222}, want: "me@bastion"},
		{name: "is empty when no ssh server is set"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.ssh.Destination(); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCreatingTheConfigFile(t *testing.T) {
	tests := []struct {
		name string
		// before is what the file holds already, when it is not "".
		before string
		want   string
	}{
		{
			name: "writes the examples to a new file",
			want: template,
		},
		{
			name:   "leaves a file that is there as it is",
			before: "[connections.mine]\nhost = \"h\"\n",
			want:   "[connections.mine]\nhost = \"h\"\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "pixelrow", "config.toml")
			if tt.before != "" {
				if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(tt.before), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if err := Create(path); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(path)
			if err != nil || string(got) != tt.want {
				t.Errorf("the file holds %q, %v", got, err)
			}
			info, err := os.Stat(path)
			if err != nil || info.Mode().Perm() != 0o600 {
				t.Errorf("the file's mode is %v, %v, want 0600", info.Mode().Perm(), err)
			}
			// What Create writes is what Load reads.
			if _, err := Load(path); err != nil {
				t.Errorf("Load refuses the file: %v", err)
			}
		})
	}
}

func TestConnectionsMadeInTheApp(t *testing.T) {
	tests := []struct {
		name string
		conn Connection
		want string
	}{
		{
			name: "refuses a port of the SSH server that the file would not be read with again",
			conn: Connection{Name: "a", Host: "h", SSH: SSH{Host: "bastion", Port: 70000}},
			want: `connection "a" has an invalid ssh port 70000`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Check(tt.conn, t.TempDir())
			if err == nil || err.Error() != tt.want {
				t.Errorf("got %v want %q", err, tt.want)
			}
		})
	}
}
