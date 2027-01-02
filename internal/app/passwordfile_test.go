package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/v420v/pixelrow/internal/config"
	"github.com/v420v/pixelrow/internal/driver"
	"github.com/v420v/pixelrow/internal/tools"
	"github.com/v420v/pixelrow/locales"
)

// passwordFile is where fileDriver says its passwords come from.
const passwordFile = "/home/me/.pgpass"

// fileDriver is a driver whose database has a password file, which keeps password for every connection, or none when it is "".
type fileDriver struct {
	testDriver
	password string
	// err, if not nil, is what reading the file gives, and refused what opening a session does.
	err, refused error
	// asked and files are set to what each lookup was asked for, and the file it was to read.
	asked *[]driver.Config
	files *[]string
}

func (d fileDriver) FilePassword(cfg driver.Config, file string) (string, string, error) {
	*d.asked, *d.files = append(*d.asked, cfg), append(*d.files, file)
	if d.err != nil || d.password == "" {
		return "", "", d.err
	}
	return d.password, passwordFile, nil
}

func (d fileDriver) Open(ctx context.Context, cfg driver.Config) (driver.Conn, error) {
	if d.refused != nil {
		return nil, d.refused
	}
	return d.testDriver.Open(ctx, cfg)
}

func TestPasswordFiles(t *testing.T) {
	const conf = `[connections.bare]
host = "db.internal"
port = 5433
user = "app"
database = "shop"
ssh = "bastion.example.com"

[connections.saved]
host = "h"
password = "config secret"

[connections.named]
host = "h"
password_file = "/etc/pixelrow/pgpass"
`
	// start runs the app on conf with d as the driver of PostgreSQL, which it completes with what records its calls.
	start := func(t *testing.T, conf string, d fileDriver) (*connections, fileDriver) {
		t.Helper()
		path := filepath.Join(t.TempDir(), "config.toml")
		if err := os.WriteFile(path, []byte(conf), 0o600); err != nil {
			t.Fatal(err)
		}
		d.opened, d.asked, d.files = new(driver.Config), new([]driver.Config), new([]string)
		a := New(Options{
			Drivers:    map[string]driver.Driver{"postgres": d, "sqlite": testDriver{}},
			ConfigPath: path,
			Update:     func(fn func()) {},
		})
		return a.connections, d
	}

	t.Run("opens a connection saved without a password with the one its file keeps", func(t *testing.T) {
		s, d := start(t, conf, fileDriver{password: "file secret"})
		if _, err := s.dial(t.Context(), "named", ""); err != nil {
			t.Fatal(err)
		}
		if d.opened.Password != "file secret" {
			t.Errorf("got password %q, want %q", d.opened.Password, "file secret")
		}
	})
	t.Run("never reads the file for a connection with a saved password", func(t *testing.T) {
		s, d := start(t, conf, fileDriver{password: "file secret"})
		if _, err := s.dial(t.Context(), "saved", ""); err != nil {
			t.Fatal(err)
		}
		var target tools.Target
		saved, _ := s.conf("saved")
		if err := s.reach(t.Context(), saved, &target); err != nil {
			t.Fatal(err)
		}
		if len(*d.asked) != 0 || d.opened.Password != "config secret" || target.Password != "config secret" {
			t.Errorf("the file was read %d times, the session got %q and the program %q", len(*d.asked), d.opened.Password, target.Password)
		}
	})
	t.Run("opens without a password when the file keeps none for the connection", func(t *testing.T) {
		s, d := start(t, conf, fileDriver{})
		if _, err := s.dial(t.Context(), "named", ""); err != nil {
			t.Fatal(err)
		}
		if d.opened.Password != "" {
			t.Errorf("got password %q, want none", d.opened.Password)
		}
	})
	t.Run("looks a connection through an SSH tunnel up by its own host and port", func(t *testing.T) {
		s, d := start(t, conf, fileDriver{password: "file secret"})
		bare, _ := s.conf("bare")
		if _, _, err := s.filePassword(bare, "shop"); err != nil {
			t.Fatal(err)
		}
		want := []driver.Config{{Host: "db.internal", Port: 5433, User: "app", Database: "shop"}}
		if !slices.EqualFunc(*d.asked, want, func(a, b driver.Config) bool {
			return a.Host == b.Host && a.Port == b.Port && a.User == b.User && a.Database == b.Database
		}) {
			t.Errorf("got %+v, want %+v", *d.asked, want)
		}
	})
	t.Run("reads the file the connection names, and the one of its kind for a connection that names none", func(t *testing.T) {
		s, d := start(t, conf, fileDriver{password: "file secret"})
		for _, name := range []string{"named", "bare"} {
			c, _ := s.conf(name)
			if _, _, err := s.filePassword(c, c.Database); err != nil {
				t.Fatal(err)
			}
		}
		if want := []string{"/etc/pixelrow/pgpass", ""}; !slices.Equal(*d.files, want) {
			t.Errorf("got %q, want %q", *d.files, want)
		}
	})
	t.Run("hands a dump and a SQL file the password a tab gets, looked up by the database they work on", func(t *testing.T) {
		s, d := start(t, conf, fileDriver{password: "file secret"})
		named, _ := s.conf("named")
		target := target(named, "other")
		if err := s.reach(t.Context(), named, &target); err != nil {
			t.Fatal(err)
		}
		if target.Password != "file secret" || len(*d.asked) != 1 || (*d.asked)[0].Database != "other" {
			t.Errorf("the program got %q, looked up as %+v", target.Password, *d.asked)
		}
	})
	t.Run("connects nothing when the file cannot be used", func(t *testing.T) {
		unusable := errors.New("password file /home/me/.pgpass has permissions 0644, which let others use it: run chmod 600 '/home/me/.pgpass'")
		s, d := start(t, conf, fileDriver{err: unusable})
		named, _ := s.conf("named")
		var target tools.Target
		if _, err := s.dial(t.Context(), "named", ""); !errors.Is(err, unusable) {
			t.Errorf("a tab got %v, want %v", err, unusable)
		}
		if err := s.reach(t.Context(), named, &target); !errors.Is(err, unusable) {
			t.Errorf("a program got %v, want %v", err, unusable)
		}
		if d.opened.Host != "" {
			t.Errorf("a session was opened on %q", d.opened.Host)
		}
	})
	t.Run("names the file when the database refuses a password that came from it", func(t *testing.T) {
		s, _ := start(t, conf, fileDriver{password: "file secret", refused: &driver.Error{Message: "password authentication failed"}})
		_, err := s.dial(t.Context(), "named", "")
		if err == nil || !strings.Contains(errorText(err), "password authentication failed · the password is from "+passwordFile) {
			t.Errorf("got %v", err)
		}
	})
	t.Run("names no file when the database refuses a saved password", func(t *testing.T) {
		s, _ := start(t, conf, fileDriver{password: "file secret", refused: &driver.Error{Message: "password authentication failed"}})
		_, err := s.dial(t.Context(), "saved", "")
		if err == nil || strings.Contains(errorText(err), passwordFile) {
			t.Errorf("got %v", err)
		}
	})
	t.Run("refuses a config file that names a password file for a kind that reads none", func(t *testing.T) {
		s, _ := start(t, "[connections.notes]\nkind = \"sqlite\"\npath = \"/var/notes.db\"\npassword_file = \"/etc/pgpass\"\n", fileDriver{})
		want := `connection "notes" sets password_file, which a connection of kind "sqlite" does not read: remove it`
		if s.loadErr == nil || s.loadErr.Error() != want {
			t.Errorf("got %v, want %q", s.loadErr, want)
		}
	})
}

func TestThePasswordFileOfTheConnectionDialog(t *testing.T) {
	const conf = "[connections.fixed]\nhost = \"h\"\n"
	t.Run("saves the file named, and nothing of what it holds", func(t *testing.T) {
		e := editorApp(t, conf, "", 0o600, map[string]map[string]string{})
		e.dials.filePassword = "file secret"
		e.click(locales.SidebarAddConnection())
		e.fill(locales.ConnFormName(), "added")
		e.fill(locales.ConnFormHost(), "h")
		e.fill(locales.ConnFormPasswordFile(), "/etc/pixelrow/pgpass")
		e.click(locales.ConnFormSave())
		e.next()
		want := []config.Connection{{Name: "added", Kind: "postgres", Host: "h", PasswordFile: "/etc/pixelrow/pgpass"}}
		if got := e.saved(); len(got) != 1 || got[0].PasswordFile != want[0].PasswordFile || got[0].Password != "" {
			t.Errorf("connections.toml holds %+v, want %+v", got, want)
		}
		if got := e.secrets.items["added"]["password"]; got != "" {
			t.Errorf("the keychain holds the password %q", got)
		}
	})
	t.Run("takes the file the button chooses", func(t *testing.T) {
		e := editorApp(t, conf, "", 0o600, map[string]map[string]string{})
		e.click(locales.SidebarAddConnection())
		e.fill(locales.ConnFormName(), "added")
		e.fill(locales.ConnFormHost(), "h")
		e.click(locales.ConnFormChooseFile())
		e.click(locales.ConnFormSave())
		e.next()
		if got := e.saved(); len(got) != 1 || got[0].PasswordFile != e.chosen {
			t.Errorf("connections.toml holds %+v, want the password file %s", got, e.chosen)
		}
	})
	t.Run("shows the file of the connection edited, and keeps it when nothing is changed", func(t *testing.T) {
		e := editorApp(t, conf, "[connections.made]\nhost = \"h\"\npassword_file = \"/etc/pixelrow/pgpass\"\n", 0o600, map[string]map[string]string{"made": {}})
		if err := e.menu("made", locales.SidebarEditConnection()); err != nil {
			t.Fatal(err)
		}
		e.click(locales.ConnFormSave())
		e.next()
		if got := e.saved(); len(got) != 1 || got[0].PasswordFile != "/etc/pixelrow/pgpass" {
			t.Errorf("connections.toml holds %+v", got)
		}
	})
	t.Run("offers no password file for a kind that reads none", func(t *testing.T) {
		e := editorApp(t, conf, "", 0o600, map[string]map[string]string{})
		e.click(locales.SidebarAddConnection())
		if !e.tester.HasText(locales.ConnFormPasswordFile()) {
			t.Fatalf("the form of PostgreSQL shows %q", e.tester.Texts())
		}
		e.a.editor.form.kind = "sqlite"
		e.tester.Frame()
		if e.tester.HasText(locales.ConnFormPasswordFile()) {
			t.Errorf("the form of SQLite shows %q", e.tester.Texts())
		}
	})
	t.Run("tests with the password of the file when none is typed or saved", func(t *testing.T) {
		e := editorApp(t, conf, "", 0o600, map[string]map[string]string{})
		e.dials.filePassword = "file secret"
		e.click(locales.SidebarAddConnection())
		e.fill(locales.ConnFormName(), "added")
		e.fill(locales.ConnFormHost(), "h")
		e.click(locales.ConnFormTest())
		e.next()
		if got := e.dials.last.Password; got != "file secret" {
			t.Errorf("Test connected with the password %q, want %q", got, "file secret")
		}
	})
	t.Run("tests with the password typed, and not the one of the file", func(t *testing.T) {
		e := editorApp(t, conf, "", 0o600, map[string]map[string]string{})
		e.dials.filePassword = "file secret"
		e.click(locales.SidebarAddConnection())
		e.fill(locales.ConnFormName(), "added")
		e.fill(locales.ConnFormHost(), "h")
		e.fill(locales.ConnFormPassword(), "typed")
		e.click(locales.ConnFormTest())
		e.next()
		if got := e.dials.last.Password; got != "typed" {
			t.Errorf("Test connected with the password %q, want %q", got, "typed")
		}
	})
}
