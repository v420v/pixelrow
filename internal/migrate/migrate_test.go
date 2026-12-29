package migrate

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/binary"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/v420v/pixelrow/internal/config"
)

const (
	dbeaverDir   = "Library/DBeaverData/workspace6/General/.dbeaver/"
	sequelAceDir = "Library/Containers/com.sequel-ace.sequel-ace/Data/Library/Application Support/Sequel Ace/Data/"
	tablePlusDir = "Library/Application Support/com.tinyapp.TablePlus/Data/"
	plistHead    = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">`
)

// homeOf makes a home folder holding files, by their paths from it.
func homeOf(t *testing.T, files map[string]string) string {
	t.Helper()
	home := t.TempDir()
	for name, data := range files {
		path := filepath.Join(home, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return home
}

// sealed encrypts text as DBeaver encrypts credentials-config.json.
func sealed(t *testing.T, text string) string {
	t.Helper()
	block, err := aes.NewCipher(dbeaverKey)
	if err != nil {
		t.Fatal(err)
	}
	pad := aes.BlockSize - len(text)%aes.BlockSize
	plain := append([]byte(text), bytes.Repeat([]byte{byte(pad)}, pad)...)
	iv := bytes.Repeat([]byte{7}, aes.BlockSize)
	out := make([]byte, len(plain))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(out, plain)
	return string(iv) + string(out)
}

// source gives the source of id, which the test fails without.
func source(t *testing.T, id string) Source {
	t.Helper()
	for _, s := range Sources() {
		if s.ID == id {
			return s
		}
	}
	t.Fatalf("no source %q", id)
	return Source{}
}

// imported checks that the source of id reads want out of files, each connection of want marked by Database as the source calls its database.
func imported(t *testing.T, id string, files map[string]string, want []Entry) {
	t.Helper()
	home := homeOf(t, files)
	for i := range want {
		// A case writes the paths it expects from the home folder, which is another for every case.
		for _, path := range []*string{&want[i].Conn.Path, &want[i].Conn.SSH.Key} {
			if *path != "" {
				*path = filepath.Join(home, *path)
			}
		}
	}
	got, found, err := source(t, id).Read(home)
	if err != nil {
		t.Fatal(err)
	}
	if !found {
		t.Fatal("the source found no file")
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestImportFromDBeaver(t *testing.T) {
	tests := []struct {
		name string
		// sources is data-sources.json, and secrets what credentials-config.json holds before it is encrypted.
		sources, secrets string
		// broken is what credentials-config.json holds as it is, in place of secrets.
		broken string
		want   []Entry
	}{
		{
			name:    "reads the host, the port and the database of a connection",
			sources: `{"connections":{"a":{"provider":"postgresql","driver":"postgres-jdbc","name":"shop","configuration":{"host":"db.example.com","port":"5433","database":"shop"}}}}`,
			want:    []Entry{{Database: "postgresql", Conn: config.Connection{Name: "shop", Kind: "postgres", Host: "db.example.com", Port: 5433, Database: "shop"}}},
		},
		{
			name:    "takes the user and the password out of the encrypted file beside the connections",
			sources: `{"connections":{"a":{"provider":"mysql","driver":"mysql8","name":"blog","configuration":{"host":"localhost","port":"3306"}}}}`,
			secrets: `{"a":{"#connection":{"user":"root","password":"s3cret"}}}`,
			want:    []Entry{{Database: "mysql", Conn: config.Connection{Name: "blog", Kind: "mysql", Host: "localhost", Port: 3306, User: "root", Password: "s3cret"}}},
		},
		{
			name:    "keeps the spaces a password begins or ends with",
			sources: `{"connections":{"a":{"provider":"mysql","driver":"mysql8","name":"blog","configuration":{"host":"h"}}}}`,
			secrets: `{"a":{"#connection":{"user":"root","password":" s3cret "}}}`,
			want:    []Entry{{Database: "mysql", Conn: config.Connection{Name: "blog", Kind: "mysql", Host: "h", User: "root", Password: " s3cret "}}},
		},
		{
			name:    "marks a connection whose SSH tunnel is on but names no server",
			sources: `{"connections":{"a":{"provider":"mysql","driver":"mysql8","name":"blog","configuration":{"host":"10.0.0.5","handlers":{"ssh_tunnel":{"enabled":true,"properties":{}}}}}}}`,
			want:    []Entry{{Database: "mysql", NoTunnel: true, Conn: config.Connection{Name: "blog", Kind: "mysql", Host: "10.0.0.5"}}},
		},
		{
			name:    "reads a connection without its password when the encrypted file cannot be opened",
			sources: `{"connections":{"a":{"provider":"mysql","driver":"mysql8","name":"blog","configuration":{"host":"localhost"}}}}`,
			broken:  "sixteen bytes!!! and sixteen more",
			want:    []Entry{{Database: "mysql", Conn: config.Connection{Name: "blog", Kind: "mysql", Host: "localhost"}}},
		},
		{
			name:    "reads a SQLite connection as the path of its file",
			sources: `{"connections":{"a":{"provider":"sqlite","driver":"sqlite_jdbc","name":"notes","configuration":{"database":"~/notes.db","url":"jdbc:sqlite:~/notes.db"}}}}`,
			want:    []Entry{{Database: "sqlite", Conn: config.Connection{Name: "notes", Kind: "sqlite", Path: "notes.db"}}},
		},
		{
			name:    "takes the host out of the URL of a connection that is set up by its URL alone",
			sources: `{"connections":{"a":{"provider":"postgresql","driver":"postgres-jdbc","name":"shop","configuration":{"url":"jdbc:postgresql://db.example.com:5433/shop?ssl=true"}}}}`,
			want:    []Entry{{Database: "postgresql", Conn: config.Connection{Name: "shop", Kind: "postgres", Host: "db.example.com", Port: 5433, Database: "shop"}}},
		},
		{
			name:    "reads the SSH tunnel of a connection, with the passphrase of its key",
			sources: `{"connections":{"a":{"provider":"postgresql","driver":"postgres-jdbc","name":"shop","configuration":{"host":"10.0.0.5","handlers":{"ssh_tunnel":{"type":"TUNNEL","enabled":true,"properties":{"host":"bastion.example.com","port":2222,"authType":"PUBLIC_KEY","keyPath":"~/.ssh/id_ed25519"}}}}}}}`,
			secrets: `{"a":{"network/ssh_tunnel":{"user":"deploy","password":"open sesame"}}}`,
			want: []Entry{{Database: "postgresql", Conn: config.Connection{Name: "shop", Kind: "postgres", Host: "10.0.0.5",
				SSH: config.SSH{Host: "bastion.example.com", Port: 2222, User: "deploy", Key: ".ssh/id_ed25519", Passphrase: "open sesame"}}}},
		},
		{
			name:    "reads the password of an SSH server that is signed in to with one",
			sources: `{"connections":{"a":{"provider":"postgresql","driver":"postgres-jdbc","name":"shop","configuration":{"host":"10.0.0.5","handlers":{"ssh_tunnel":{"enabled":true,"properties":{"host":"bastion.example.com","authType":"PASSWORD"}}}}}}}`,
			secrets: `{"a":{"network/ssh_tunnel":{"user":"deploy","password":"hunter2"}}}`,
			want: []Entry{{Database: "postgresql", Conn: config.Connection{Name: "shop", Kind: "postgres", Host: "10.0.0.5",
				SSH: config.SSH{Host: "bastion.example.com", User: "deploy", Password: "hunter2"}}}},
		},
		{
			name:    "leaves out an SSH tunnel that is switched off",
			sources: `{"connections":{"a":{"provider":"postgresql","driver":"postgres-jdbc","name":"shop","configuration":{"host":"10.0.0.5","handlers":{"ssh_tunnel":{"enabled":false,"properties":{"host":"bastion.example.com"}}}}}}}`,
			want:    []Entry{{Database: "postgresql", Conn: config.Connection{Name: "shop", Kind: "postgres", Host: "10.0.0.5"}}},
		},
		{
			name:    "keeps a read-only connection read-only",
			sources: `{"connections":{"a":{"provider":"postgresql","driver":"postgres-jdbc","name":"shop","read-only":true,"configuration":{"host":"h"}}}}`,
			want:    []Entry{{Database: "postgresql", Conn: config.Connection{Name: "shop", Kind: "postgres", Host: "h", ReadOnly: true}}},
		},
		{
			name: "tells MariaDB, TiDB and CockroachDB from the databases whose protocol they speak",
			sources: `{"connections":{
				"a":{"provider":"mysql","driver":"mariaDB","name":"1","configuration":{"host":"h"}},
				"b":{"provider":"mysql","driver":"tidb","name":"2","configuration":{"host":"h"}},
				"c":{"provider":"postgresql","driver":"postgres-cockroach","name":"3","configuration":{"host":"h"}}}}`,
			want: []Entry{
				{Database: "mysql", Conn: config.Connection{Name: "1", Kind: "mariadb", Host: "h"}},
				{Database: "mysql", Conn: config.Connection{Name: "2", Kind: "tidb", Host: "h"}},
				{Database: "postgresql", Conn: config.Connection{Name: "3", Kind: "cockroach", Host: "h"}},
			},
		},
		{
			name:    "gives no kind to a database PixelRow has no driver for, and names it as DBeaver does",
			sources: `{"connections":{"a":{"provider":"oracle","driver":"oracle_thin","name":"erp","configuration":{"host":"h"}}}}`,
			want:    []Entry{{Database: "oracle", Conn: config.Connection{Name: "erp", Host: "h"}}},
		},
		{
			name:    "lists the connections by their names",
			sources: `{"connections":{"a":{"provider":"mysql","name":"zebra","configuration":{"host":"h"}},"b":{"provider":"mysql","name":"Apple","configuration":{"host":"h"}}}}`,
			want: []Entry{
				{Database: "mysql", Conn: config.Connection{Name: "Apple", Kind: "mysql", Host: "h"}},
				{Database: "mysql", Conn: config.Connection{Name: "zebra", Kind: "mysql", Host: "h"}},
			},
		},
		{
			name:    "names a connection without a name by its host",
			sources: `{"connections":{"a":{"provider":"mysql","name":" ","configuration":{"host":"db.example.com"}}}}`,
			want:    []Entry{{Database: "mysql", Conn: config.Connection{Name: "db.example.com", Kind: "mysql", Host: "db.example.com"}}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files := map[string]string{dbeaverDir + "data-sources.json": tt.sources}
			if tt.secrets != "" {
				files[dbeaverDir+"credentials-config.json"] = sealed(t, tt.secrets)
			}
			if tt.broken != "" {
				files[dbeaverDir+"credentials-config.json"] = tt.broken
			}
			imported(t, "dbeaver", files, tt.want)
		})
	}

	t.Run("reads the connections of every project of the workspace", func(t *testing.T) {
		imported(t, "dbeaver", map[string]string{
			dbeaverDir + "data-sources.json":                                 `{"connections":{"a":{"provider":"mysql","name":"one","configuration":{"host":"h"}}}}`,
			"Library/DBeaverData/workspace6/Work/.dbeaver/data-sources.json": `{"connections":{"a":{"provider":"mysql","name":"two","configuration":{"host":"h"}}}}`,
		}, []Entry{
			{Database: "mysql", Conn: config.Connection{Name: "one", Kind: "mysql", Host: "h"}},
			{Database: "mysql", Conn: config.Connection{Name: "two", Kind: "mysql", Host: "h"}},
		})
	})

	t.Run("finds DBeaver where Linux and Windows keep its files", func(t *testing.T) {
		for _, dir := range []string{".local/share/", "AppData/Roaming/"} {
			imported(t, "dbeaver", map[string]string{
				dir + "DBeaverData/workspace6/General/.dbeaver/data-sources.json": `{"connections":{"a":{"provider":"mysql","name":"one","configuration":{"host":"h"}}}}`,
			}, []Entry{{Database: "mysql", Conn: config.Connection{Name: "one", Kind: "mysql", Host: "h"}}})
		}
	})

	t.Run("reads the projects that can be read when the file of another cannot", func(t *testing.T) {
		got, found, err := source(t, "dbeaver").Read(homeOf(t, map[string]string{
			dbeaverDir + "data-sources.json":                                `{"connections":{"a":{"provider":"mysql","name":"one","configuration":{"host":"h"}}}}`,
			"Library/DBeaverData/workspace6/Old/.dbeaver/data-sources.json": "",
		}))
		want := []Entry{{Database: "mysql", Conn: config.Connection{Name: "one", Kind: "mysql", Host: "h"}}}
		if !found || err == nil || !reflect.DeepEqual(got, want) {
			t.Errorf("got %+v, found %v and error %v, want %+v and an error", got, found, err, want)
		}
	})

	t.Run("finds the files under a home folder whose name has the characters of a pattern", func(t *testing.T) {
		home := filepath.Join(t.TempDir(), "a[b]*")
		path := filepath.Join(home, filepath.FromSlash(dbeaverDir+"data-sources.json"))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(`{"connections":{"a":{"provider":"mysql","name":"one","configuration":{"host":"h"}}}}`), 0o600); err != nil {
			t.Fatal(err)
		}
		got, found, err := source(t, "dbeaver").Read(home)
		if !found || err != nil || len(got) != 1 {
			t.Errorf("got %d connections, found %v and error %v, want one connection", len(got), found, err)
		}
	})

	t.Run("says what is wrong with a file that is not JSON", func(t *testing.T) {
		_, found, err := source(t, "dbeaver").Read(homeOf(t, map[string]string{dbeaverDir + "data-sources.json": "<xml/>"}))
		if !found || err == nil {
			t.Errorf("got found %v and error %v, want the file found and an error", found, err)
		}
	})
}

func TestImportFromSequelAce(t *testing.T) {
	favorite := func(body string) string {
		return plistHead + `<dict><key>Favorites Root</key><dict><key>Name</key><string>Favorites</string><key>Children</key><array>` + body + `</array></dict></dict></plist>`
	}
	tests := []struct {
		name      string
		favorites string
		want      []Entry
	}{
		{
			name: "reads a favorite as a MySQL connection",
			favorites: favorite(`<dict><key>id</key><integer>1</integer><key>name</key><string>blog</string><key>type</key><integer>0</integer>
				<key>host</key><string>127.0.0.1</string><key>port</key><string>3307</string><key>user</key><string>root</string><key>database</key><string>blog</string></dict>`),
			want: []Entry{{Database: "MySQL", Conn: config.Connection{Name: "blog", Kind: "mysql", Host: "127.0.0.1", Port: 3307, User: "root", Database: "blog"}}},
		},
		{
			name: "reads the SSH tunnel of a favorite that goes through one, with the key it names",
			favorites: favorite(`<dict><key>name</key><string>blog</string><key>type</key><integer>2</integer><key>host</key><string>10.0.0.5</string>
				<key>sshHost</key><string>bastion.example.com</string><key>sshUser</key><string>deploy</string><key>sshPort</key><string>2222</string>
				<key>sshKeyLocationEnabled</key><integer>1</integer><key>sshKeyLocation</key><string>~/.ssh/id_rsa</string></dict>`),
			want: []Entry{{Database: "MySQL", Conn: config.Connection{Name: "blog", Kind: "mysql", Host: "10.0.0.5",
				SSH: config.SSH{Host: "bastion.example.com", Port: 2222, User: "deploy", Key: ".ssh/id_rsa"}}}},
		},
		{
			name: "leaves out the SSH server a favorite keeps but does not go through",
			favorites: favorite(`<dict><key>name</key><string>blog</string><key>type</key><integer>0</integer><key>host</key><string>h</string>
				<key>sshHost</key><string>bastion.example.com</string></dict>`),
			want: []Entry{{Database: "MySQL", Conn: config.Connection{Name: "blog", Kind: "mysql", Host: "h"}}},
		},
		{
			name: "reads the favorites inside a group",
			favorites: favorite(`<dict><key>Name</key><string>Work</string><key>Children</key><array>
				<dict><key>name</key><string>inner</string><key>host</key><string>h</string></dict></array></dict>
				<dict><key>name</key><string>outer</string><key>host</key><string>h</string></dict>`),
			want: []Entry{
				{Database: "MySQL", Conn: config.Connection{Name: "inner", Kind: "mysql", Host: "h"}},
				{Database: "MySQL", Conn: config.Connection{Name: "outer", Kind: "mysql", Host: "h"}},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			imported(t, "sequel-ace", map[string]string{sequelAceDir + "Favorites.plist": tt.favorites}, tt.want)
		})
	}
}

func TestImportFromTablePlus(t *testing.T) {
	list := func(body string) string { return plistHead + `<array>` + body + `</array></plist>` }
	tests := []struct {
		name        string
		connections string
		want        []Entry
	}{
		{
			name: "reads the host, the port, the user and the database of a connection",
			connections: list(`<dict><key>ConnectionName</key><string>shop</string><key>Driver</key><string>PostgreSQL</string><key>DatabaseHost</key><string>db.example.com</string>
				<key>DatabasePort</key><string>5433</string><key>DatabaseUser</key><string>shop</string><key>DatabaseName</key><string>shop</string></dict>`),
			want: []Entry{{Database: "PostgreSQL", Conn: config.Connection{Name: "shop", Kind: "postgres", Host: "db.example.com", Port: 5433, User: "shop", Database: "shop"}}},
		},
		{
			name:        "reads a SQLite connection as the path of its file",
			connections: list(`<dict><key>ConnectionName</key><string>notes</string><key>Driver</key><string>SQLite</string><key>DatabasePath</key><string>~/notes.db</string></dict>`),
			want:        []Entry{{Database: "SQLite", Conn: config.Connection{Name: "notes", Kind: "sqlite", Path: "notes.db"}}},
		},
		{
			name: "reads Redis, MariaDB, MySQL and CockroachDB as their own kinds",
			connections: list(`<dict><key>ConnectionName</key><string>1</string><key>Driver</key><string>Redis</string><key>DatabaseHost</key><string>h</string></dict>
				<dict><key>ConnectionName</key><string>2</string><key>Driver</key><string>MariaDB</string><key>DatabaseHost</key><string>h</string></dict>
				<dict><key>ConnectionName</key><string>3</string><key>Driver</key><string>MySQL</string><key>DatabaseHost</key><string>h</string></dict>
				<dict><key>ConnectionName</key><string>4</string><key>Driver</key><string>Cockroach</string><key>DatabaseHost</key><string>h</string></dict>`),
			want: []Entry{
				{Database: "Redis", Conn: config.Connection{Name: "1", Kind: "redis", Host: "h"}},
				{Database: "MariaDB", Conn: config.Connection{Name: "2", Kind: "mariadb", Host: "h"}},
				{Database: "MySQL", Conn: config.Connection{Name: "3", Kind: "mysql", Host: "h"}},
				{Database: "Cockroach", Conn: config.Connection{Name: "4", Kind: "cockroach", Host: "h"}},
			},
		},
		{
			name:        "gives no kind to a database PixelRow has no driver for, and names it as TablePlus does",
			connections: list(`<dict><key>ConnectionName</key><string>erp</string><key>Driver</key><string>MicrosoftSQLServer</string><key>DatabaseHost</key><string>h</string></dict>`),
			want:        []Entry{{Database: "MicrosoftSQLServer", Conn: config.Connection{Name: "erp", Host: "h"}}},
		},
		{
			name: "leaves out a key TablePlus keeps in its own folder, which it names without a path",
			connections: list(`<dict><key>ConnectionName</key><string>shop</string><key>Driver</key><string>MySQL</string><key>DatabaseHost</key><string>h</string>
				<key>isOverSSH</key><true/><key>ServerAddress</key><string>bastion.example.com</string><key>isUsePrivateKey</key><true/><key>ServerPrivateKeyName</key><string>id_rsa</string></dict>`),
			want: []Entry{{Database: "MySQL", Conn: config.Connection{Name: "shop", Kind: "mysql", Host: "h", SSH: config.SSH{Host: "bastion.example.com"}}}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			imported(t, "tableplus", map[string]string{tablePlusDir + "Connections.plist": tt.connections}, tt.want)
		})
	}

	want := func() []Entry {
		return []Entry{{Database: "PostgreSQL", Conn: config.Connection{
			Name: "本番 shop", Kind: "postgres", Host: "db.example.com", Port: 5433, User: "shop", Database: "shop_production",
			SSH: config.SSH{Host: "bastion.example.com", Port: 2222, User: "deploy", Key: ".ssh/id_ed25519"},
		}}}
	}
	for _, tt := range []struct{ name, file string }{
		{name: "reads the SSH tunnel of a connection out of a list written as XML", file: "Connections.xml"},
		{name: "reads the same out of a list written in the binary format", file: "Connections.binary.plist"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("testdata", tt.file))
			if err != nil {
				t.Fatal(err)
			}
			imported(t, "tableplus", map[string]string{tablePlusDir + "Connections.plist": string(data)}, want())
		})
	}

	t.Run("finds the app as Setapp installs it", func(t *testing.T) {
		imported(t, "tableplus", map[string]string{
			"Library/Application Support/com.tinyapp.TablePlus-setapp/Data/Connections.plist": list(`<dict><key>ConnectionName</key><string>a</string><key>Driver</key><string>MySQL</string><key>DatabaseHost</key><string>h</string></dict>`),
		}, []Entry{{Database: "MySQL", Conn: config.Connection{Name: "a", Kind: "mysql", Host: "h"}}})
	})
}

func TestImportSources(t *testing.T) {
	t.Run("finds nothing of an app that keeps no file in the home folder", func(t *testing.T) {
		home := t.TempDir()
		for _, s := range Sources() {
			entries, found, err := s.Read(home)
			if found || err != nil || len(entries) != 0 {
				t.Errorf("%s: got %d connections, found %v and error %v, want nothing", s.Name, len(entries), found, err)
			}
		}
	})

	t.Run("fails on a damaged property list without reading past its end", func(t *testing.T) {
		data, err := os.ReadFile(filepath.Join("testdata", "Connections.binary.plist"))
		if err != nil {
			t.Fatal(err)
		}
		// Every shorter file, and every file with one byte of its layout changed, is read to an error or to a value, never to a panic.
		for n := range len(data) {
			plist(data[:n])
			damaged := bytes.Clone(data)
			damaged[n] ^= 0xff
			plist(damaged)
		}
		if _, err := plist(data[:len(data)-1]); err == nil {
			t.Error("a list cut short was read without an error")
		}
	})
}

func TestImportIcons(t *testing.T) {
	// icns builds an icon file of macOS holding pictures, each under its type.
	icns := func(pictures ...[2]string) string {
		var body bytes.Buffer
		for _, p := range pictures {
			body.WriteString(p[0])
			binary.Write(&body, binary.BigEndian, uint32(8+len(p[1])))
			body.WriteString(p[1])
		}
		var out bytes.Buffer
		out.WriteString("icns")
		binary.Write(&out, binary.BigEndian, uint32(8+body.Len()))
		out.Write(body.Bytes())
		return out.String()
	}
	info := plistHead + `<dict><key>CFBundleIconFile</key><string>AppIcon</string></dict></plist>`
	tests := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{
			name: "takes the picture of 256 pixels out of the icon of the installed app",
			files: map[string]string{
				"Applications/TablePlus.app/Contents/Info.plist":             info,
				"Applications/TablePlus.app/Contents/Resources/AppIcon.icns": icns([2]string{"ic09", "\x89PNG large"}, [2]string{"ic08", "\x89PNG 256"}, [2]string{"ic07", "\x89PNG small"}),
			},
			want: "\x89PNG 256",
		},
		{
			name: "passes over a picture that is not a PNG",
			files: map[string]string{
				"Applications/TablePlus.app/Contents/Info.plist":             info,
				"Applications/TablePlus.app/Contents/Resources/AppIcon.icns": icns([2]string{"ic08", "\x00\x00\x00\x0cjP  "}, [2]string{"ic07", "\x89PNG small"}),
			},
			want: "\x89PNG small",
		},
		{
			name:  "has no icon for an app that is not installed",
			files: map[string]string{},
		},
		{
			name: "has no icon for an app whose icon file is damaged",
			files: map[string]string{
				"Applications/TablePlus.app/Contents/Info.plist":             info,
				"Applications/TablePlus.app/Contents/Resources/AppIcon.icns": "icns\x00\x00\x00\x20ic08\xff\xff\xff\xff",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := homeOf(t, tt.files)
			if got := string(source(t, "tableplus").Icon(filepath.Join(home, "Missing"), filepath.Join(home, "Applications"))); got != tt.want {
				t.Errorf("got %q want %q", got, tt.want)
			}
		})
	}
}
