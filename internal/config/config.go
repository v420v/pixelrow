// Package config reads the connections from the app's config file.
package config

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

// Connection is one [connections.<name>] table of the config file.
type Connection struct {
	Name     string `toml:"-"`
	Kind     string `toml:"kind,omitempty"`
	Host     string `toml:"host,omitempty"`
	Port     int    `toml:"port,omitzero"`
	User     string `toml:"user,omitempty"`
	Password string `toml:"password,omitempty"`
	// PasswordFile is the file the password is looked up in while Password is empty, or "" for the one the kind reads by itself, such as ~/.pgpass.
	// It is absolute once loaded.
	PasswordFile string `toml:"password_file,omitempty"`
	Database     string `toml:"database,omitempty"`
	// Path is the file of a database that is one, as SQLite's is, in place of Host. It is absolute once loaded.
	Path string `toml:"path,omitempty"`
	// SSH is the SSH server to reach Host through. Its zero value connects directly.
	SSH SSH `toml:"ssh,omitempty"`
	// Color marks the connection wherever it shows, as "#rgb" or "#rrggbb", or is "" for none.
	Color string `toml:"color,omitempty"`
	// Space is the name of the space of the sidebar the connection shows in, or "" for the one without a name.
	Space string `toml:"space,omitempty"`
	// Group is the name the sidebar shows the connection under, with the others of its space that name it, or "" for none.
	Group string `toml:"group,omitempty"`
	// ReadOnly keeps the app from writing to the database.
	ReadOnly bool `toml:"readonly"`
	// Options are the connection parameters of the kind's own driver, such as sslmode for PostgreSQL and tls for MySQL.
	Options Options `toml:"options,omitempty"`
}

// Options is the options table of a connection. Numbers and booleans are kept as the text the drivers take.
type Options map[string]string

func (o *Options) UnmarshalTOML(v any) error {
	table, ok := v.(map[string]any)
	if !ok {
		return errors.New("options must be a table")
	}
	*o = Options{}
	for key, value := range table {
		switch value.(type) {
		case string, int64, float64, bool:
			(*o)[key] = fmt.Sprint(value)
		default:
			return fmt.Errorf("options.%s must be a string, a number or a boolean", key)
		}
	}
	return nil
}

// ownKeys are what a connection sets itself, so that an option cannot point it somewhere else.
var ownKeys = []string{"host", "hostaddr", "port", "user", "password", "database", "dbname"}

var hexColor = regexp.MustCompile(`^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6})$`)

// SSH is the server an SSH tunnel goes through: the ssh table of a connection, or a string that is its host alone.
type SSH struct {
	// Host is the server, as the ssh command takes it: a name, an address, or a Host of ~/.ssh/config.
	Host string `toml:"host,omitempty"`
	User string `toml:"user,omitempty"`
	// Port is 0 for the port ssh would use by itself.
	Port int `toml:"port,omitzero"`
	// Key is the path of the private key to sign in with, or "" for the keys ssh would try by itself.
	Key string `toml:"key,omitempty"`
	// Passphrase unlocks the key, and Password signs in to the server. Either can be empty.
	Passphrase string `toml:"passphrase,omitempty"`
	Password   string `toml:"password,omitempty"`
}

func (s SSH) Destination() string {
	if s.User != "" {
		return s.User + "@" + s.Host
	}
	return s.Host
}

func (s *SSH) UnmarshalTOML(v any) error {
	switch v := v.(type) {
	case string:
		s.Host = v
	case map[string]any:
		for key, value := range v {
			text, isText := value.(string)
			number, isNumber := value.(int64)
			switch {
			case key == "host" && isText:
				s.Host = text
			case key == "user" && isText:
				s.User = text
			case key == "key" && isText:
				s.Key = text
			case key == "passphrase" && isText:
				s.Passphrase = text
			case key == "password" && isText:
				s.Password = text
			case key == "port" && isNumber:
				s.Port = int(number)
			// The decoder cannot report what this method passes over, so a misspelled key is caught here.
			case key == "host" || key == "user" || key == "key" || key == "port" || key == "passphrase" || key == "password":
				return fmt.Errorf("ssh.%s has the wrong type", key)
			default:
				return fmt.Errorf("unknown key %q in ssh", key)
			}
		}
		if s.Host == "" {
			return errors.New("ssh has no host")
		}
	default:
		return errors.New("ssh must be a string or a table")
	}
	if s.Port < 0 || s.Port > 65535 {
		return fmt.Errorf("ssh has an invalid port %d", s.Port)
	}
	return nil
}

// DefaultKind is the kind of a connection that names none.
const DefaultKind = "postgres"

// template is written when there is no config file yet.
const template = `# Connections of PixelRow.
# Each [connections.<name>] table is one connection. Quote names with spaces: [connections."My DB"].
# Connections are made with the + button of the sidebar, which keeps their passwords in the password store of the system. They can also be written here, as below.

# The language of the app: "en" or "ja". Without it, the app follows the language of the system.
# It goes here, above the first table.
# language = "ja"

# The colors of the app: "light", "dark" or "system". Without it, the app follows the system.
# It goes above the first table too.
# theme = "dark"

# The app opens the tabs of the last time again, and keeps them, with the text of their queries, in tabs.json to do so.
# false keeps none, and removes that file.
# restore_tabs = false

# The app notifies you when a query, a dump or a SQL file that ran for this many seconds ends while another app is in front.
# 0 turns the notifications off.
# notify_after = 10

# [connections.local]
# kind = "postgres"        # or "mysql", "mariadb", "tidb", "cockroach", "redis" or "sqlite"
# host = "127.0.0.1"
# port = 5432
# user = "postgres"
# A password written here makes the app read this file only while it is readable by you alone (chmod 600).
# A connection without a password takes it from ~/.pgpass (PostgreSQL, CockroachDB) or from [client] of ~/.my.cnf (MySQL, MariaDB, TiDB).
# password_file names another file of the same kind. Either is used only while it is readable by you alone (chmod 600).
# password_file = "~/work/.pgpass"
# database = "postgres"

# A database that only an SSH server reaches: host is the database as that server sees it.
# The server's host key must already be known: connect to it once with ssh in a terminal.
# [connections.production]
# host = "db.internal"
# user = "app"
# database = "app"
#
# [connections.production.ssh]
# host = "bastion.example.com"
# user = "me"
# port = 22
# key = "~/.ssh/id_ed25519"

# Redis: database is the number of one of its databases, and a password alone is enough where the server has no users.
# [connections.cache]
# kind = "redis"
# host = "127.0.0.1"
# database = "0"

# A SQLite database is a file, named by path in place of host. A path that does not start at / or ~ starts at this file's folder.
# [connections.notes]
# kind = "sqlite"
# path = "~/Documents/notes.db"

# A color to tell a connection apart wherever it shows, and readonly to keep the app from writing to it.
# [connections.production]
# color = "#dc2626"
# readonly = true

# A space to keep the connections of a project together: the sidebar shows one space at a time, and a sideways swipe goes to the next.
# [connections.production]
# space = "Side Project"

# A group to keep some connections of a space together: the sidebar shows them under a row with its name, which folds.
# [connections.production]
# space = "Side Project"
# group = "Production"

# A color for a space, which tints the sidebar and the bars while it shows, or several for a gradient through them.
# [spaces."Side Project"]
# color = "#2f9461"
# colors = ["#2f9461", "#4a6fe3"]

# Anything else the driver takes when it connects goes in options, under the driver's own names.
# PostgreSQL: its connection parameters (sslmode, sslrootcert, connect_timeout, …) and settings (search_path, statement_timeout, …).
# MySQL, MariaDB and TiDB: the parameters of their Go driver (tls, charset, timeout, …), and ssl-ca, ssl-cert and ssl-key for certificate files.
# SQLite: its PRAGMAs (foreign_keys, busy_timeout, …).
# Redis: tls ("true", or "skip-verify" to encrypt without checking the certificate).
# [connections.production.options]
# sslmode = "verify-full"
# sslrootcert = "~/certs/ca.pem"

# Where the programs that dump and that run SQL files are, when the app does not find them by itself.
# [tools]
# mysqldump = "/opt/homebrew/opt/mysql-client/bin/mysqldump"
# mysql = "/opt/homebrew/opt/mysql-client/bin/mysql"
# mariadb-dump = "/opt/homebrew/opt/mariadb/bin/mariadb-dump"
# mariadb = "/opt/homebrew/opt/mariadb/bin/mariadb"
# pg_dump = "/opt/homebrew/opt/libpq/bin/pg_dump"
# pg_restore = "/opt/homebrew/opt/libpq/bin/pg_restore"
# psql = "/opt/homebrew/opt/libpq/bin/psql"
# sqlite3 = "/opt/homebrew/opt/sqlite/bin/sqlite3"

# The keys of the app. An action takes one key, or several in an array, and [] leaves it without one.
# A key is modifiers (cmd, shift, alt, ctrl) and one key, joined with +. cmd is Ctrl on Windows and Linux.
# These are the keys an action has when this table does not name it.
# [keys]
# new_query = "cmd+t"
# reopen_tab = "cmd+shift+t"
# close_tab = "cmd+w"
# next_tab = ["cmd+shift+]", "ctrl+tab"]
# previous_tab = ["cmd+shift+[", "ctrl+shift+tab"]
# next_space = "cmd+alt+right"
# previous_space = "cmd+alt+left"
# search = "cmd+shift+f"
# reload = "cmd+shift+r"
# run = "cmd+enter"
# run_all = "cmd+shift+enter"
# commit = "cmd+s"
# history = "cmd+shift+y"
`

func Path() (string, error) {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "pixelrow", "config.toml"), nil
}

// Create writes a commented example to path unless a file is already there.
func Create(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = f.WriteString(template)
	return errors.Join(err, f.Close())
}

// Space is one [spaces.<name>] table: how the space that connections name looks.
type Space struct {
	// Colors tint the app while the space shows, each as "#rgb" or "#rrggbb": one is a plain color, and more a gradient through them.
	// None leaves the colors of the theme.
	Colors []string
}

// Editor is the [editor] table: the font the app shows SQL and other code in.
type Editor struct {
	// Font is the family of a font of the system, or several by commas of which the first one there is used, or "" for the app's own.
	Font string
	// Size is the size of the text in DIPs, or 0 for the app's own.
	Size float64
}

// The sizes an [editor] table can give, in DIPs: below, the text cannot be read, and above, a line no longer fits a pane.
const minEditorSize, maxEditorSize = 8, 40

// Results is the [results] table: how many rows the app reads.
type Results struct {
	// MaxRows is how many rows of the result of a query the app keeps, or 0 for the app's own.
	MaxRows int
	// PageRows is how many rows of a table the app loads at a time, or 0 for the app's own.
	PageRows int
}

// What a [results] table can give: below, a result shows too little to be of use, and above, it takes the memory the limits are there to spare.
// A page is no smaller than a window shows of a table, which would otherwise ask for one page after another to fill itself.
const (
	minMaxRows, maxMaxRows   = 100, 100000
	minPageRows, maxPageRows = 50, 10000
)

type File struct {
	// Connections are in the order the file lists them.
	Connections []Connection
	// Tools maps the name of a program the app runs, such as "pg_dump", to its path.
	Tools map[string]string
	// Spaces maps the name of a space to how it looks. A space without a table of its own is not in it.
	Spaces map[string]Space
	// Language is the language the app shows, as a BCP 47 tag such as "ja", or "" to follow the system's.
	// Whether the app speaks it is for the app to check: this package does not know its languages.
	Language string
	// Theme is "light" or "dark", or "" to follow the system's appearance.
	Theme string
	// ForgetTabs is set when the app is to keep no tabs from one run to the next, by restore_tabs = false.
	ForgetTabs bool
	// NotifyAfter is how many seconds work runs for before the app notifies of its end, or 0 for the app's own.
	NotifyAfter int
	// NoNotify is set when the app is to notify of nothing, by notify_after = 0.
	NoNotify bool
	Editor   Editor
	Results  Results
	// Keys is the [keys] table as the file writes it: the keys of each action it names, and none for an action it gives an empty array.
	// Whether they can be given is for CheckKeys to say, with the actions of the app, which this package does not know.
	Keys map[string][]string
}

// knownTools are the programs a [tools] table can place.
var knownTools = []string{"mysqldump", "pg_dump", "pg_restore", "mysql", "psql", "mariadb-dump", "mariadb", "sqlite3", "ssh"}

// fileMode is the only mode a config file that holds a password is read with.
const fileMode fs.FileMode = 0o600

// A missing file is an empty one. A file with any mode but fileMode is not read when it holds a password.
func Load(path string) (File, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return File{}, nil
	}
	if err != nil {
		return File{}, err
	}
	defer f.Close()
	// The mode is taken from the open file, so that it is the mode of what gets read.
	info, err := f.Stat()
	if err != nil {
		return File{}, err
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return File{}, err
	}
	var file struct {
		Language    string                `toml:"language"`
		Theme       string                `toml:"theme"`
		RestoreTabs *bool                 `toml:"restore_tabs"`
		NotifyAfter *int                  `toml:"notify_after"`
		Connections map[string]Connection `toml:"connections"`
		Tools       map[string]string     `toml:"tools"`
		Spaces      map[string]struct {
			Color  string   `toml:"color"`
			Colors []string `toml:"colors"`
		} `toml:"spaces"`
		Editor struct {
			Font string   `toml:"font"`
			Size *float64 `toml:"size"`
		} `toml:"editor"`
		Results struct {
			MaxRows  *int `toml:"max_rows"`
			PageRows *int `toml:"page_rows"`
		} `toml:"results"`
		Keys keyTable `toml:"keys"`
	}
	md, err := toml.Decode(string(data), &file)
	if err != nil {
		return File{}, decodeError(string(data), err)
	}
	if unknown := md.Undecoded(); len(unknown) > 0 {
		return File{}, fmt.Errorf("unknown key %q", unknown[0].String())
	}
	for name := range file.Tools {
		if !slices.Contains(knownTools, name) {
			return File{}, fmt.Errorf("unknown tool %q: [tools] takes %s", name, strings.Join(knownTools, ", "))
		}
	}

	out := File{Tools: file.Tools, Keys: file.Keys, Language: strings.TrimSpace(file.Language), ForgetTabs: file.RestoreTabs != nil && !*file.RestoreTabs}
	switch theme := strings.TrimSpace(file.Theme); theme {
	case "light", "dark":
		out.Theme = theme
	case "", "system":
	default:
		return File{}, fmt.Errorf("unknown theme %q: write one of light, dark, system", theme)
	}
	if n := file.NotifyAfter; n != nil {
		if *n < 0 {
			return File{}, fmt.Errorf("notify_after has an invalid number of seconds %d: write 0 for no notifications, or a number above it", *n)
		}
		out.NotifyAfter, out.NoNotify = *n, *n == 0
	}
	out.Editor.Font = strings.TrimSpace(file.Editor.Font)
	if size := file.Editor.Size; size != nil {
		// Written so that nan, which TOML has and which compares as neither small nor large, is refused too.
		if !(*size >= minEditorSize && *size <= maxEditorSize) {
			return File{}, fmt.Errorf("editor has an invalid size %v: write one from %d to %d", *size, minEditorSize, maxEditorSize)
		}
		out.Editor.Size = *size
	}
	if n := file.Results.MaxRows; n != nil {
		if *n < minMaxRows || *n > maxMaxRows {
			return File{}, fmt.Errorf("results has an invalid max_rows %d: write one from %d to %d", *n, minMaxRows, maxMaxRows)
		}
		out.Results.MaxRows = *n
	}
	if n := file.Results.PageRows; n != nil {
		if *n < minPageRows || *n > maxPageRows {
			return File{}, fmt.Errorf("results has an invalid page_rows %d: write one from %d to %d", *n, minPageRows, maxPageRows)
		}
		out.Results.PageRows = *n
	}
	for name, space := range file.Spaces {
		colors := space.Colors
		switch {
		case space.Color != "" && colors != nil:
			return File{}, fmt.Errorf("space %q has both color and colors: write one color as color, or several as colors", name)
		case len(colors) == 1:
			return File{}, fmt.Errorf("space %q has one color in colors: write it as color, or add another for a gradient", name)
		case space.Color != "":
			colors = []string{space.Color}
		}
		for _, color := range colors {
			if !hexColor.MatchString(color) {
				return File{}, fmt.Errorf("space %q has an invalid color %q: write it as #rgb or #rrggbb", name, color)
			}
		}
		if out.Spaces == nil {
			out.Spaces = map[string]Space{}
		}
		out.Spaces[strings.TrimSpace(name)] = Space{Colors: colors}
	}
	out.Connections, err = checked(md, file.Connections, filepath.Dir(path))
	if err != nil {
		return File{}, err
	}
	// Windows has no such modes: every file there reports the same one.
	if mode := info.Mode().Perm(); mode != fileMode && runtime.GOOS != "windows" && secretsIn(out.Connections) {
		return File{}, fmt.Errorf("its permissions are %04o but must be %04o, as it holds passwords: run chmod 600 %s", mode, fileMode, shellQuote(path))
	}
	return out, nil
}

func decodeError(text string, err error) error {
	// The decoder names the types of Go for a value of the wrong type, which says nothing of what to write.
	var loose struct {
		Connections map[string]map[string]any `toml:"connections"`
	}
	if _, looseErr := toml.Decode(text, &loose); looseErr == nil {
		for _, name := range slices.Sorted(maps.Keys(loose.Connections)) {
			group, has := loose.Connections[name]["group"]
			if _, ok := group.(string); has && !ok {
				return fmt.Errorf("connection %q has an invalid group %v: write a name in quotes, as group = \"Production\"", name, group)
			}
		}
	}
	if pe, ok := errors.AsType[toml.ParseError](err); ok {
		return fmt.Errorf("line %d: %s", pe.Position.Line, pe.Message)
	}
	return err
}

// checked runs Check on each connection, in the order the file lists them.
func checked(md toml.MetaData, conns map[string]Connection, dir string) ([]Connection, error) {
	var out []Connection
	for _, key := range md.Keys() {
		if len(key) != 2 || key[0] != "connections" {
			continue
		}
		conn := conns[key[1]]
		conn.Name = key[1]
		conn, err := Check(conn, dir)
		if err != nil {
			return nil, err
		}
		out = append(out, conn)
	}
	return out, nil
}

// Check applies the defaults and the rules of the config file to conn, which has its Name set.
// A relative path starts at dir.
func Check(conn Connection, dir string) (Connection, error) {
	var err error
	if conn.Kind == "" {
		conn.Kind = DefaultKind
	}
	conn.Space, conn.Group = strings.TrimSpace(conn.Space), strings.TrimSpace(conn.Group)
	switch {
	case conn.Path != "" && conn.Host != "":
		return Connection{}, fmt.Errorf("connection %q has both host and path: a database is a server or a file", conn.Name)
	case conn.Path != "" && conn.SSH.Host != "":
		return Connection{}, fmt.Errorf("connection %q has both path and ssh: a file is opened on this machine", conn.Name)
	case conn.Path != "":
		conn.Path, err = absolute(conn.Path, dir)
		if err != nil {
			return Connection{}, err
		}
	case strings.TrimSpace(conn.Host) == "":
		return Connection{}, fmt.Errorf("connection %q has no host, nor path for a database that is a file", conn.Name)
	}
	if conn.PasswordFile != "" {
		conn.PasswordFile, err = absolute(conn.PasswordFile, dir)
		if err != nil {
			return Connection{}, err
		}
	}
	if conn.Port < 0 || conn.Port > 65535 {
		return Connection{}, fmt.Errorf("connection %q has an invalid port %d", conn.Name, conn.Port)
	}
	if conn.SSH.Port < 0 || conn.SSH.Port > 65535 {
		return Connection{}, fmt.Errorf("connection %q has an invalid ssh port %d", conn.Name, conn.SSH.Port)
	}
	if conn.Color != "" && !hexColor.MatchString(conn.Color) {
		return Connection{}, fmt.Errorf("connection %q has an invalid color %q: write it as #rgb or #rrggbb", conn.Name, conn.Color)
	}
	// Cloned so that the caller's map is not rewritten by the expansion below.
	conn.Options = maps.Clone(conn.Options)
	for key, value := range conn.Options {
		if slices.Contains(ownKeys, key) {
			return Connection{}, fmt.Errorf("connection %q sets %s in options: set it on the connection itself", conn.Name, key)
		}
		// The options that name files are read by programs that do not know "~".
		if rest, ok := strings.CutPrefix(value, "~/"); ok {
			home, err := os.UserHomeDir()
			if err != nil {
				return Connection{}, err
			}
			conn.Options[key] = filepath.Join(home, rest)
		}
	}
	return conn, nil
}

// Options are not looked into: a secret written there, such as sslpassword, does not make the file need 0600.
func secretsIn(conns []Connection) bool {
	return slices.ContainsFunc(conns, func(c Connection) bool {
		return c.Password != "" || c.SSH.Passphrase != "" || c.SSH.Password != ""
	})
}

// absolute resolves a path of the config file: "~/" is the home folder, and a relative path starts at dir, the folder of the file.
func absolute(path, dir string) (string, error) {
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, rest), nil
	}
	if filepath.IsAbs(path) {
		return filepath.Clean(path), nil
	}
	return filepath.Abs(filepath.Join(dir, path))
}

// shellQuote writes path so that a shell takes it as one word.
func shellQuote(path string) string {
	return "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
}
