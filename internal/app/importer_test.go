package app

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/v420v/pixelrow/internal/config"
	"github.com/v420v/pixelrow/locales"
)

const (
	// dbeaverFile holds a PostgreSQL connection with its password, one without, and one to a database the app has no driver for.
	dbeaverFile = `{"connections":{
		"a":{"provider":"postgresql","driver":"postgres-jdbc","name":"shop","read-only":true,"configuration":{"host":"db.example.com","port":"5433","database":"shop","user":"shop","password":"s3cret"}},
		"b":{"provider":"postgresql","driver":"postgres-jdbc","name":"staging","configuration":{"host":"staging.example.com"}},
		"d":{"provider":"postgresql","driver":"postgres-jdbc","name":"tunneled","configuration":{"host":"10.0.0.5","handlers":{"ssh_tunnel":{"enabled":true,"properties":{}}}}},
		"c":{"provider":"oracle","driver":"oracle_thin","name":"erp","configuration":{"host":"erp.example.com"}}}}`
	tablePlusFile = `<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><array>
		<dict><key>ConnectionName</key><string>notes</string><key>Driver</key><string>SQLite</string><key>DatabasePath</key><string>/data/notes.db</string></dict>
		</array></plist>`
)

// importApp starts the app with connections.toml holding mine and a home folder where DBeaver and TablePlus have saved connections, and opens the dialog.
func importApp(t *testing.T, mine string) *editorTest {
	t.Helper()
	e := editorApp(t, "", mine, 0o600, map[string]map[string]string{})
	e.a.importer.home = importHome(t)
	e.a.connections.onImport = e.a.importer.ask
	e.tester.Frame()
	e.click(locales.SidebarImport())
	e.next()
	return e
}

// importHome makes a home folder where DBeaver and TablePlus have saved connections.
func importHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	for name, data := range map[string]string{
		"Library/DBeaverData/workspace6/General/.dbeaver/data-sources.json":        dbeaverFile,
		"Library/Application Support/com.tinyapp.TablePlus/Data/Connections.plist": tablePlusFile,
	} {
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

func TestImportingConnections(t *testing.T) {
	t.Run("offers no import when the app was given no home folder to look in", func(t *testing.T) {
		e := editorApp(t, "", "", 0o600, nil)
		if _, ok := e.tester.Find(locales.SidebarImport()); ok {
			t.Error("the sidebar shows the button")
		}
	})

	t.Run("shows each app that has connections, with how many it has saved", func(t *testing.T) {
		e := importApp(t, "")
		for _, text := range []string{"DBeaver", locales.ImportCount(4), "TablePlus", locales.ImportCount(1)} {
			if !e.tester.HasText(text) {
				t.Errorf("the dialog does not show %q: %q", text, e.tester.Texts())
			}
		}
	})

	t.Run("leaves out an app that has nothing to import", func(t *testing.T) {
		e := importApp(t, "")
		if e.tester.HasText("Sequel Ace") {
			t.Errorf("the dialog shows Sequel Ace, which has saved nothing: %q", e.tester.Texts())
		}
	})

	t.Run("says which apps it imports from when none of them has a connection", func(t *testing.T) {
		e := editorApp(t, "", "", 0o600, nil)
		e.a.importer.home = t.TempDir()
		e.a.connections.onImport = e.a.importer.ask
		e.tester.Frame()
		e.click(locales.SidebarImport())
		e.next()
		if !e.tester.HasText(locales.ImportNothing()) {
			t.Errorf("the dialog does not say so: %q", e.tester.Texts())
		}
	})

	t.Run("shows the connections of the app that is clicked, and of no other", func(t *testing.T) {
		e := importApp(t, "")
		e.click("DBeaver")
		for _, name := range []string{"shop", "staging", "erp"} {
			if !e.tester.HasText(name) {
				t.Errorf("the list does not show %q", name)
			}
		}
		if e.tester.HasText("notes") {
			t.Error("the list shows a connection of TablePlus")
		}
	})

	t.Run("goes back to the apps to choose another", func(t *testing.T) {
		e := importApp(t, "")
		e.click("DBeaver")
		e.click(locales.ImportBack())
		e.click("TablePlus")
		if !e.tester.HasText("notes") || e.tester.HasText("shop") {
			t.Errorf("the list shows %q, want the connection of TablePlus alone", e.tester.Texts())
		}
	})

	t.Run("says why a connection to a database without a driver cannot be imported", func(t *testing.T) {
		e := importApp(t, "")
		e.click("DBeaver")
		if !e.tester.HasText(locales.ImportUnsupported("oracle")) {
			t.Errorf("the list gives no reason: %q", e.tester.Texts())
		}
	})

	t.Run("does not import a connection without the SSH tunnel the other app reaches it through", func(t *testing.T) {
		e := importApp(t, "")
		e.click("DBeaver")
		if !e.tester.HasText(locales.ImportNoTunnel()) {
			t.Errorf("the list gives no reason: %q", e.tester.Texts())
		}
	})

	t.Run("forgets the passwords it read when the dialog is canceled", func(t *testing.T) {
		e := importApp(t, "")
		e.click("DBeaver")
		e.click(locales.CommonCancel())
		if e.a.importer.found != nil || e.a.importer.picked != nil {
			t.Error("the app still holds what it read")
		}
	})

	tests := []struct {
		name string
		// mine is connections.toml before the import, and uncheck the connections the user clicks before importing.
		mine    string
		uncheck []string
		want    []config.Connection
		// stored is what the keychain holds afterwards, by connection and then key.
		stored map[string]map[string]string
		// told is what the foot of the sidebar says afterwards.
		told string
	}{
		{
			name: "saves the connections of the app, with their passwords in the keychain and not in the file",
			want: []config.Connection{
				{Name: "shop", Kind: "postgres", Host: "db.example.com", Port: 5433, User: "shop", Database: "shop", ReadOnly: true},
				{Name: "staging", Kind: "postgres", Host: "staging.example.com"},
			},
			stored: map[string]map[string]string{"shop": {"password": "s3cret"}, "staging": {}},
			told:   locales.ImportDone(2) + " " + locales.ImportPasswordsMissing(1),
		},
		{
			name:    "leaves out a connection the user unchecks",
			uncheck: []string{"staging"},
			want:    []config.Connection{{Name: "shop", Kind: "postgres", Host: "db.example.com", Port: 5433, User: "shop", Database: "shop", ReadOnly: true}},
			stored:  map[string]map[string]string{"shop": {"password": "s3cret"}},
			told:    locales.ImportDone(1),
		},
		{
			name:    "puts a number after a name that a connection already has, and keeps that connection",
			mine:    "[connections.shop]\nhost = \"mine\"\n",
			uncheck: []string{"staging"},
			want: []config.Connection{
				{Name: "shop", Kind: "postgres", Host: "mine"},
				{Name: "shop (2)", Kind: "postgres", Host: "db.example.com", Port: 5433, User: "shop", Database: "shop", ReadOnly: true},
			},
			stored: map[string]map[string]string{"shop (2)": {"password": "s3cret"}},
			told:   locales.ImportDone(1),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := importApp(t, tt.mine)
			e.click("DBeaver")
			for _, name := range tt.uncheck {
				e.click(name)
			}
			e.click(locales.ImportConfirm(len(tt.stored)))
			e.next()
			if got := e.saved(); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("connections.toml holds\n     %+v\nwant %+v", got, tt.want)
			}
			if !reflect.DeepEqual(e.secrets.items, tt.stored) {
				t.Errorf("the keychain holds %v want %v", e.secrets.items, tt.stored)
			}
			if got := names(tt.want); !slices.Equal(e.shown(), got) {
				t.Errorf("the sidebar shows %q want %q", e.shown(), got)
			}
			if e.tester.HasText(locales.ImportFromTitle("DBeaver")) {
				t.Error("the dialog is still open")
			}
			if last := e.a.jobs.last; last == nil || last.text != tt.told {
				t.Errorf("the sidebar tells %+v want %q", last, tt.told)
			}
			if n := e.dials.opened.Load(); n != 0 {
				t.Errorf("the import connected %d times, and must connect to nothing", n)
			}
		})
	}

	t.Run("saves nothing, and says so, while connections.toml cannot be read", func(t *testing.T) {
		e := importApp(t, "[connections.a]\nbogus = 1\n")
		e.click("DBeaver")
		e.click(locales.ImportConfirm(2))
		e.idle()
		if !e.tester.HasText(locales.ImportFromTitle("DBeaver")) {
			t.Error("the dialog closed")
		}
		if len(e.secrets.items) != 0 {
			t.Errorf("the keychain was given %v", e.secrets.items)
		}
	})
}
