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

func TestLoad(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	tests := []struct {
		name string
		text string
		want []Connection
	}{
		{"an empty file", "", nil},
		{"only comments", "# nothing yet\n", nil},
		{
			"a connection, whose kind is postgres when left out",
			"[connections.local]\nhost = \"127.0.0.1\"\nport = 5432\nuser = \"me\"\npassword = \"secret\"\ndatabase = \"app\"\n",
			[]Connection{{Name: "local", Kind: "postgres", Host: "127.0.0.1", Port: 5432, User: "me", Password: "secret", Database: "app"}},
		},
		{
			"a kind",
			"[connections.blog]\nkind = \"mysql\"\nhost = \"db\"\n",
			[]Connection{{Name: "blog", Kind: "mysql", Host: "db"}},
		},
		{
			"connections in the order of the file",
			"[connections.zebra]\nhost = \"z\"\n[connections.apple]\nhost = \"a\"\n[connections.mango]\nhost = \"m\"\n",
			[]Connection{{Name: "zebra", Kind: "postgres", Host: "z"}, {Name: "apple", Kind: "postgres", Host: "a"}, {Name: "mango", Kind: "postgres", Host: "m"}},
		},
		{
			"a name with a space",
			"[connections.\"My DB\"]\nhost = \"h\"\n",
			[]Connection{{Name: "My DB", Kind: "postgres", Host: "h"}},
		},
		{
			"a color and read-only",
			"[connections.production]\nhost = \"h\"\ncolor = \"#dc2626\"\nreadonly = true\n",
			[]Connection{{Name: "production", Kind: "postgres", Host: "h", Color: "#dc2626", ReadOnly: true}},
		},
		{
			"a space, without the blanks around its name",
			"[connections.a]\nhost = \"h\"\nspace = \"Acme Shop\"\n[connections.b]\nhost = \"h\"\nspace = \"  Acme  \"\n",
			[]Connection{{Name: "a", Kind: "postgres", Host: "h", Space: "Acme Shop"}, {Name: "b", Kind: "postgres", Host: "h", Space: "Acme"}},
		},
		{
			"a space of blanks is none",
			"[connections.a]\nhost = \"h\"\nspace = \"  \"\n",
			[]Connection{{Name: "a", Kind: "postgres", Host: "h"}},
		},
		{
			"a short color",
			"[connections.a]\nhost = \"h\"\ncolor = \"#F0a\"\n",
			[]Connection{{Name: "a", Kind: "postgres", Host: "h", Color: "#F0a"}},
		},
		{
			"an ssh server as a string",
			"[connections.a]\nhost = \"db.internal\"\nssh = \"bastion\"\n",
			[]Connection{{Name: "a", Kind: "postgres", Host: "db.internal", SSH: SSH{Host: "bastion"}}},
		},
		{
			"an ssh server as a table",
			"[connections.a]\nhost = \"db.internal\"\n[connections.a.ssh]\nhost = \"bastion\"\nuser = \"me\"\nport = 2222\nkey = \"~/.ssh/id\"\npassphrase = \"p\"\npassword = \"w\"\n",
			[]Connection{{Name: "a", Kind: "postgres", Host: "db.internal", SSH: SSH{Host: "bastion", User: "me", Port: 2222, Key: "~/.ssh/id", Passphrase: "p", Password: "w"}}},
		},
		{
			"options of every type, kept as text",
			"[connections.a]\nhost = \"h\"\n[connections.a.options]\nsslmode = \"verify-full\"\nconnect_timeout = 10\nratio = 1.5\ntls = true\n",
			[]Connection{{Name: "a", Kind: "postgres", Host: "h", Options: Options{"sslmode": "verify-full", "connect_timeout": "10", "ratio": "1.5", "tls": "true"}}},
		},
		{
			"an option that names a file in the home folder",
			"[connections.a]\nhost = \"h\"\n[connections.a.options]\nsslrootcert = \"~/certs/ca.pem\"\nsearch_path = \"~\"\n",
			[]Connection{{Name: "a", Kind: "postgres", Host: "h", Options: Options{"sslrootcert": filepath.Join(home, "certs/ca.pem"), "search_path": "~"}}},
		},
		{
			"a file in the home folder",
			"[connections.notes]\nkind = \"sqlite\"\npath = \"~/Documents/notes.db\"\n",
			[]Connection{{Name: "notes", Kind: "sqlite", Path: filepath.Join(home, "Documents/notes.db")}},
		},
		{
			"a file by its whole path",
			"[connections.notes]\nkind = \"sqlite\"\npath = \"/var/data/../notes.db\"\n",
			[]Connection{{Name: "notes", Kind: "sqlite", Path: "/var/notes.db"}},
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
}

func TestLoadErrors(t *testing.T) {
	tests := []struct {
		name string
		text string
		// want is a part of what the error says.
		want string
	}{
		{"what is not TOML", "host = \n", "line 1: "},
		{"a mistake on a later line", "[connections.a]\nhost = \"h\"\nport = \n", "line 3: "},
		{"an unknown key of a connection", "[connections.a]\nhost = \"h\"\nhots = \"x\"\n", `unknown key "connections.a.hots"`},
		{"an unknown table", "[servers.a]\nhost = \"h\"\n", `unknown key "servers`},
		{"a color of a space that is none", "[spaces.a]\ncolor = \"green\"\n", `space "a" has an invalid color "green"`},
		{"a color among those of a space that is none", "[spaces.a]\ncolors = [\"#fff\", \"#12345\"]\n", `space "a" has an invalid color "#12345"`},
		{"a color and colors", "[spaces.a]\ncolor = \"#fff\"\ncolors = [\"#fff\", \"#000\"]\n", `space "a" has both color and colors`},
		{"one color as colors", "[spaces.a]\ncolors = [\"#fff\"]\n", `space "a" has one color in colors`},
		{"an unknown key of a space", "[spaces.a]\ncolour = \"#fff\"\n", `unknown key "spaces.a.colour"`},
		{"an unknown tool", "[tools]\npg_dumpall = \"/bin/x\"\n", `unknown tool "pg_dumpall"`},
		{"a host and a path", "[connections.a]\nhost = \"h\"\npath = \"a.db\"\n", `connection "a" has both host and path`},
		{"a path and an ssh server", "[connections.a]\npath = \"a.db\"\nssh = \"bastion\"\n", `connection "a" has both path and ssh`},
		{"neither a host nor a path", "[connections.a]\nuser = \"me\"\n", `connection "a" has no host`},
		{"a host of spaces", "[connections.a]\nhost = \"  \"\n", `connection "a" has no host`},
		{"a port too large", "[connections.a]\nhost = \"h\"\nport = 65536\n", `connection "a" has an invalid port 65536`},
		{"a port below zero", "[connections.a]\nhost = \"h\"\nport = -1\n", `connection "a" has an invalid port -1`},
		{"a color by name", "[connections.a]\nhost = \"h\"\ncolor = \"red\"\n", `invalid color "red": write it as #rgb or #rrggbb`},
		{"a color of four digits", "[connections.a]\nhost = \"h\"\ncolor = \"#abcd\"\n", `invalid color "#abcd"`},
		{"a color without its sign", "[connections.a]\nhost = \"h\"\ncolor = \"dc2626\"\n", `invalid color "dc2626"`},
		{"an option that names the host", "[connections.a]\nhost = \"h\"\n[connections.a.options]\nhost = \"evil\"\n", `connection "a" sets host in options: set it on the connection itself`},
		{"an option that names the address", "[connections.a]\nhost = \"h\"\n[connections.a.options]\nhostaddr = \"10.0.0.1\"\n", "sets hostaddr in options"},
		{"an option that names the port", "[connections.a]\nhost = \"h\"\n[connections.a.options]\nport = 1\n", "sets port in options"},
		{"an option that names the user", "[connections.a]\nhost = \"h\"\n[connections.a.options]\nuser = \"root\"\n", "sets user in options"},
		{"an option that names the password", "[connections.a]\nhost = \"h\"\n[connections.a.options]\npassword = \"x\"\n", "sets password in options"},
		{"an option that names the database", "[connections.a]\nhost = \"h\"\n[connections.a.options]\ndbname = \"x\"\n", "sets dbname in options"},
		{"an option that is a list", "[connections.a]\nhost = \"h\"\n[connections.a.options]\nhosts = [\"a\"]\n", "options.hosts must be a string, a number or a boolean"},
		{"options that are no table", "[connections.a]\nhost = \"h\"\noptions = \"sslmode=require\"\n", "options must be a table"},
		{"an ssh table without a host", "[connections.a]\nhost = \"h\"\n[connections.a.ssh]\nuser = \"me\"\n", "ssh has no host"},
		{"an unknown key of ssh", "[connections.a]\nhost = \"h\"\n[connections.a.ssh]\nhost = \"b\"\nkeyfile = \"k\"\n", `unknown key "keyfile" in ssh`},
		{"an ssh port as text", "[connections.a]\nhost = \"h\"\n[connections.a.ssh]\nhost = \"b\"\nport = \"22\"\n", "ssh.port has the wrong type"},
		{"an ssh user as a number", "[connections.a]\nhost = \"h\"\n[connections.a.ssh]\nhost = \"b\"\nuser = 1\n", "ssh.user has the wrong type"},
		{"an ssh port too large", "[connections.a]\nhost = \"h\"\n[connections.a.ssh]\nhost = \"b\"\nport = 70000\n", "ssh has an invalid port 70000"},
		{"ssh that is a number", "[connections.a]\nhost = \"h\"\nssh = 22\n", "ssh must be a string or a table"},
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
}

func TestLoadPermissions(t *testing.T) {
	const text = "[connections.a]\nhost = \"h\"\n"
	tests := []struct {
		name string
		mode os.FileMode
		// want is a part of what the error says, and "" for a file that is read.
		want string
	}{
		{"readable by its owner alone", 0o600, ""},
		{"readable by everyone", 0o644, "its permissions are 0644 but must be 0600"},
		{"readable by the group", 0o640, "its permissions are 0640 but must be 0600"},
		{"not writable", 0o400, "its permissions are 0400 but must be 0600"},
		{"runnable", 0o700, "its permissions are 0700 but must be 0600"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := write(t, text)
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
}

func TestLoadMissingFile(t *testing.T) {
	got, err := Load(filepath.Join(t.TempDir(), "none.toml"))
	if err != nil || len(got.Connections) != 0 || got.Tools != nil {
		t.Errorf("got %+v, %v, want nothing", got, err)
	}
}

func TestLoadRelativePath(t *testing.T) {
	path := write(t, "[connections.notes]\nkind = \"sqlite\"\npath = \"data/notes.db\"\n")
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(filepath.Dir(path), "data/notes.db"); len(got.Connections) != 1 || got.Connections[0].Path != want {
		t.Errorf("got %+v, want the path %s", got.Connections, want)
	}
}

func TestLoadTools(t *testing.T) {
	got, err := Load(write(t, "[tools]\npg_dump = \"/opt/pg/bin/pg_dump\"\nssh = \"/usr/bin/ssh\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"pg_dump": "/opt/pg/bin/pg_dump", "ssh": "/usr/bin/ssh"}
	if !reflect.DeepEqual(got.Tools, want) {
		t.Errorf("got %v, want %v", got.Tools, want)
	}
}

func TestLoadKnownTools(t *testing.T) {
	for _, name := range knownTools {
		t.Run(name, func(t *testing.T) {
			got, err := Load(write(t, "[tools]\n"+name+" = \"/bin/x\"\n"))
			if err != nil || got.Tools[name] != "/bin/x" {
				t.Errorf("got %v, %v", got.Tools, err)
			}
		})
	}
}

func TestSSHDestination(t *testing.T) {
	tests := []struct {
		name string
		ssh  SSH
		want string
	}{
		{"a host", SSH{Host: "bastion"}, "bastion"},
		{"a user and a host", SSH{Host: "bastion.example.com", User: "me"}, "me@bastion.example.com"},
		{"the port is not part of it", SSH{Host: "bastion", User: "me", Port: 2222}, "me@bastion"},
		{"nothing", SSH{}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.ssh.Destination(); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestAbsolute(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	tests := []struct {
		name string
		path string
		dir  string
		want string
	}{
		{"in the home folder", "~/a/b.db", "/etc/pixelrow", filepath.Join(home, "a/b.db")},
		{"a whole path", "/var/data/a.db", "/etc/pixelrow", "/var/data/a.db"},
		{"a whole path that goes up", "/var/data/../a.db", "/etc/pixelrow", "/var/a.db"},
		{"beside the config file", "a.db", "/etc/pixelrow", "/etc/pixelrow/a.db"},
		{"in a folder beside it", "data/a.db", "/etc/pixelrow", "/etc/pixelrow/data/a.db"},
		{"above it", "../a.db", "/etc/pixelrow", "/etc/a.db"},
		{"a tilde that is no home folder", "~a.db", "/etc/pixelrow", "/etc/pixelrow/~a.db"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := absolute(tt.path, tt.dir)
			if err != nil || got != tt.want {
				t.Errorf("absolute(%q, %q) = %q, %v, want %q", tt.path, tt.dir, got, err, tt.want)
			}
		})
	}
}

func TestShellQuote(t *testing.T) {
	tests := []struct {
		name string
		path string
		want string
	}{
		{"plain", "/home/me/config.toml", "'/home/me/config.toml'"},
		{"a space", "/home/my name/config.toml", "'/home/my name/config.toml'"},
		{"a quote", "/home/o'brien/config.toml", `'/home/o'\''brien/config.toml'`},
		{"what a shell would run", "/tmp/$(rm -rf ~)/`id`", "'/tmp/$(rm -rf ~)/`id`'"},
		{"empty", "", "''"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := shellQuote(tt.path); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestPath(t *testing.T) {
	home := t.TempDir()
	tests := []struct {
		name string
		xdg  string
		want string
	}{
		{"in the folder XDG names", "/custom/config", "/custom/config/pixelrow/config.toml"},
		{"in the home folder otherwise", "", filepath.Join(home, ".config/pixelrow/config.toml")},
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
}

func TestLoadLanguage(t *testing.T) {
	tests := []struct {
		name string
		text string
		want string
	}{
		{"none follows the system", "[connections.a]\nhost = \"h\"\n", ""},
		{"a language", "language = \"ja\"\n[connections.a]\nhost = \"h\"\n", "ja"},
		{"without the blanks around it", "language = \" ja \"\n", "ja"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Load(write(t, tt.text))
			if err != nil || got.Language != tt.want {
				t.Errorf("got %q, %v, want %q", got.Language, err, tt.want)
			}
		})
	}
}

func TestLoadSpaces(t *testing.T) {
	path := write(t, "[spaces.Shop]\ncolor = \"#2f9461\"\n[spaces.\" Content \"]\ncolors = [\"#4a6fe3\", \"#7c3aed\", \"#F0a\"]\n[spaces.Plain]\n")
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	// A space is found by its name as the connections give it, without the blanks around it.
	want := map[string]Space{"Shop": {Colors: []string{"#2f9461"}}, "Content": {Colors: []string{"#4a6fe3", "#7c3aed", "#F0a"}}, "Plain": {}}
	if !reflect.DeepEqual(got.Spaces, want) {
		t.Errorf("got  %v\nwant %v", got.Spaces, want)
	}
}

func TestCreate(t *testing.T) {
	tests := []struct {
		name string
		// before is what the file holds already, when it is not "".
		before string
		want   string
	}{
		{"a new file gets the examples", "", template},
		{"a file that is there is left as it is", "[connections.mine]\nhost = \"h\"\n", "[connections.mine]\nhost = \"h\"\n"},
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
