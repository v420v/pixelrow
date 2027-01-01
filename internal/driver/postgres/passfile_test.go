package postgres

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/v420v/pixelrow/internal/driver"
)

func TestThePasswordFile(t *testing.T) {
	shop := driver.Config{Host: "db.example.com", Port: 5433, User: "app", Database: "shop"}
	cases := []struct {
		name string
		// home is what ~/.pgpass holds, and the other files are those the case names, each "" for no file.
		home, named, option, env string
		driver                   Driver
		cfg                      driver.Config
		want                     string
		// from is the file the password came from: "home", "named", "option" or "env", or "" for none.
		from string
	}{
		{name: "gives the password of the line that names the connection", home: "db.example.com:5433:shop:app:secret\n", cfg: shop, want: "secret", from: "home"},
		{name: "gives the password of the first line that matches", home: "db.example.com:5433:shop:app:first\n*:*:*:*:second\n", cfg: shop, want: "first", from: "home"},
		{name: "passes over a line of another host", home: "other:5433:shop:app:no\ndb.example.com:5433:shop:app:yes\n", cfg: shop, want: "yes", from: "home"},
		{name: "passes over a line of another port", home: "db.example.com:5432:shop:app:no\n", cfg: shop},
		{name: "passes over a line of another database", home: "db.example.com:5433:blog:app:no\n", cfg: shop},
		{name: "passes over a line of another user", home: "db.example.com:5433:shop:root:no\n", cfg: shop},
		{name: "matches anything with a star", home: "*:*:*:*:any\n", cfg: shop, want: "any", from: "home"},
		{name: "reads an escaped colon and an escaped backslash as themselves", home: `db.example.com:5433:shop:app:a\:b\\c` + "\n", cfg: shop, want: `a:b\c`, from: "home"},
		{name: "passes over a comment", home: "#db.example.com:5433:shop:app:no\n", cfg: shop},
		{name: "gives no password when there is no file", cfg: shop},
		{
			name: "looks up the port of PostgreSQL for a connection that sets none",
			home: "db.example.com:5432:shop:app:secret\n", cfg: driver.Config{Host: "db.example.com", User: "app", Database: "shop"},
			want: "secret", from: "home",
		},
		{
			name: "looks up the port of CockroachDB for a connection of that kind that sets none",
			home: "db.example.com:26257:shop:app:secret\n", cfg: driver.Config{Host: "db.example.com", User: "app", Database: "shop"},
			driver: Driver{Port: 26257}, want: "secret", from: "home",
		},
		{
			name: "looks up the database of the user's name for a connection that names none",
			home: "db.example.com:5433:app:app:secret\n", cfg: driver.Config{Host: "db.example.com", Port: 5433, User: "app"},
			want: "secret", from: "home",
		},
		{name: "reads the file of PGPASSFILE in place of ~/.pgpass", home: "*:*:*:*:home\n", env: "*:*:*:*:env\n", cfg: shop, want: "env", from: "env"},
		{name: "reads the file of the option passfile in place of that of PGPASSFILE", env: "*:*:*:*:env\n", option: "*:*:*:*:option\n", cfg: shop, want: "option", from: "option"},
		{name: "reads the file the connection names in place of every other", home: "*:*:*:*:home\n", env: "*:*:*:*:env\n", option: "*:*:*:*:option\n", named: "*:*:*:*:named\n", cfg: shop, want: "named", from: "named"},
		{name: "gives no password of another file when the one the connection names has none for it", home: "*:*:*:*:home\n", named: "other:*:*:*:named\n", cfg: shop},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("HOME", dir)
			t.Setenv("APPDATA", dir)
			t.Setenv("PGPASSFILE", "")
			paths := map[string]string{"home": filepath.Join(dir, ".pgpass"), "named": filepath.Join(dir, "named"), "option": filepath.Join(dir, "option"), "env": filepath.Join(dir, "env")}
			for key, text := range map[string]string{"home": c.home, "named": c.named, "option": c.option, "env": c.env} {
				if text == "" {
					continue
				}
				if err := os.WriteFile(paths[key], []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			cfg, file := c.cfg, ""
			if c.named != "" {
				file = paths["named"]
			}
			if c.option != "" {
				cfg.Options = map[string]string{"passfile": paths["option"]}
			}
			if c.env != "" {
				t.Setenv("PGPASSFILE", paths["env"])
			}
			got, from, err := c.driver.FilePassword(cfg, file)
			if err != nil || got != c.want || from != paths[c.from] {
				t.Errorf("got %q from %q, %v, want %q from %q", got, from, err, c.want, paths[c.from])
			}
		})
	}

	t.Run("connects without a password when a file others can read keeps none for the connection", func(t *testing.T) {
		dir := t.TempDir()
		t.Setenv("HOME", dir)
		t.Setenv("PGPASSFILE", "")
		path := filepath.Join(dir, ".pgpass")
		if err := os.WriteFile(path, []byte("other:*:*:*:secret\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, 0o644); err != nil {
			t.Fatal(err)
		}
		if got, _, err := (Driver{}).FilePassword(shop, ""); err != nil || got != "" {
			t.Errorf("got %q, %v, want no password and no error", got, err)
		}
	})
	t.Run("takes a PGPASSFILE that is no file, as /dev/null, as a file without passwords", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		t.Setenv("PGPASSFILE", os.DevNull)
		if got, _, err := (Driver{}).FilePassword(shop, ""); err != nil || got != "" {
			t.Errorf("got %q, %v, want no password and no error", got, err)
		}
	})
	t.Run("refuses a file that others can read", func(t *testing.T) {
		dir := t.TempDir()
		t.Setenv("HOME", dir)
		t.Setenv("PGPASSFILE", "")
		path := filepath.Join(dir, ".pgpass")
		if err := os.WriteFile(path, []byte("*:*:*:*:secret\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, 0o644); err != nil {
			t.Fatal(err)
		}
		if got, _, err := (Driver{}).FilePassword(shop, ""); err == nil || got != "" {
			t.Errorf("got %q, %v, want no password and an error", got, err)
		}
	})
}
