package mysql

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/v420v/pixelrow/internal/driver"
)

func TestTheOptionFile(t *testing.T) {
	blog := driver.Config{Host: "db.example.com", Port: 3306, User: "app", Database: "blog"}
	cases := []struct {
		name string
		// home is what ~/.my.cnf holds, and named what the file the connection names does, each "" for no file.
		home, named string
		want        string
		// from is the file the password came from: "home" or "named", or "" for none.
		from string
	}{
		{name: "gives the password under [client]", home: "[client]\npassword=secret\n", want: "secret", from: "home"},
		{name: "reads the key and the value without the spaces around them", home: "[client]\n  password = secret  \n", want: "secret", from: "home"},
		{name: "reads the group of a line that goes on after its name", home: "[client] # this laptop\npassword=secret\n", want: "secret", from: "home"},
		{name: "gives no password of another group", home: "[mysqldump]\npassword=secret\n"},
		{name: "gives no password written before any group", home: "password=secret\n[client]\n"},
		{name: "ends the group at the next one", home: "[client]\nuser=app\n[mysql]\npassword=secret\n"},
		{name: "reads a value in double quotes without them", home: "[client]\npassword=\"se cret\"\n", want: "se cret", from: "home"},
		{name: "reads a value in single quotes without them", home: "[client]\npassword='se cret'\n", want: "se cret", from: "home"},
		{name: "keeps a # inside quotes", home: "[client]\npassword=\"a#b\" # the password\n", want: "a#b", from: "home"},
		{name: "ends a value without quotes at a #", home: "[client]\npassword=secret # the password\n", want: "secret", from: "home"},
		{name: "passes over the lines that start with # or ;", home: "[client]\n#password=no\n;password=no\npassword=yes\n", want: "yes", from: "home"},
		{name: `reads \\ as a backslash and \s as a space`, home: "[client]\npassword=a\\\\b\\sc\n", want: `a\b c`, from: "home"},
		{name: "takes the last password of the group", home: "[client]\npassword=first\n[client]\npassword=second\n", want: "second", from: "home"},
		{name: "gives no password for a key without a value", home: "[client]\npassword\n"},
		{name: "gives the password of a group that names the connection's user and host", home: "[client]\nuser=app\nhost=db.example.com\npassword=secret\n", want: "secret", from: "home"},
		{name: "gives no password of a group that names another user", home: "[client]\nuser=root\npassword=secret\n"},
		{name: "gives no password of a group that names another host", home: "[client]\nhost=other.example.com\npassword=secret\n"},
		{name: "gives no password when there is no file"},
		{name: "reads the file the connection names in place of ~/.my.cnf", home: "[client]\npassword=home\n", named: "[client]\npassword=named\n", want: "named", from: "named"},
		{name: "gives no password of ~/.my.cnf when the file the connection names has none", home: "[client]\npassword=home\n", named: "[client]\nuser=app\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if runtime.GOOS == "windows" && c.from == "home" {
				t.Skip("no option file is read by itself on Windows")
			}
			dir := t.TempDir()
			t.Setenv("HOME", dir)
			paths := map[string]string{"home": filepath.Join(dir, ".my.cnf"), "named": filepath.Join(dir, "named.cnf")}
			for key, text := range map[string]string{"home": c.home, "named": c.named} {
				if text == "" {
					continue
				}
				if err := os.WriteFile(paths[key], []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			file := ""
			if c.named != "" {
				file = paths["named"]
			}
			got, from, err := (Driver{}).FilePassword(blog, file)
			if err != nil || got != c.want || from != paths[c.from] {
				t.Errorf("got %q from %q, %v, want %q from %q", got, from, err, c.want, paths[c.from])
			}
		})
	}

	t.Run("connects without a password when a file others can read keeps none for the connection", func(t *testing.T) {
		dir := t.TempDir()
		t.Setenv("HOME", dir)
		path := filepath.Join(dir, ".my.cnf")
		if err := os.WriteFile(path, []byte("[mysql]\nprompt=me\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, 0o644); err != nil {
			t.Fatal(err)
		}
		if got, _, err := (Driver{}).FilePassword(blog, ""); err != nil || got != "" {
			t.Errorf("got %q, %v, want no password and no error", got, err)
		}
	})
	t.Run("refuses a file that others can read", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("Windows has no such modes")
		}
		dir := t.TempDir()
		t.Setenv("HOME", dir)
		path := filepath.Join(dir, ".my.cnf")
		if err := os.WriteFile(path, []byte("[client]\npassword=secret\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, 0o644); err != nil {
			t.Fatal(err)
		}
		if got, _, err := (Driver{}).FilePassword(blog, ""); err == nil || got != "" {
			t.Errorf("got %q, %v, want no password and an error", got, err)
		}
	})
}
