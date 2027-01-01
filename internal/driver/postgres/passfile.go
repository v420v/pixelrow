package postgres

import (
	"bytes"
	"cmp"
	"os"
	"path/filepath"
	"runtime"
	"strconv"

	"github.com/jackc/pgpassfile"

	"github.com/v420v/pixelrow/internal/driver"
)

var _ driver.PasswordFiler = Driver{}

// FilePassword reads one file alone: that of file, else of the option passfile, else of PGPASSFILE, else the one of the home folder.
// A file with no line for cfg gives no password, and the next is not asked, as psql asks none.
func (d Driver) FilePassword(cfg driver.Config, file string) (password, path string, err error) {
	path = cmp.Or(file, cfg.Options["passfile"], os.Getenv("PGPASSFILE"))
	if path == "" {
		if path, err = defaultPassfile(); err != nil {
			return "", "", err
		}
	}
	data, refused, err := driver.ReadPasswordFile(path, file != "")
	if err != nil {
		return "", "", err
	}
	lines, err := pgpassfile.ParsePassfile(bytes.NewReader(data))
	if err != nil {
		return "", "", err
	}
	port := strconv.Itoa(cmp.Or(cfg.Port, d.DefaultPort()))
	// A session that names no database opens the one of the user's name.
	password = lines.FindPassword(cfg.Host, port, cmp.Or(cfg.Database, cfg.User), cfg.User)
	if password == "" {
		return "", "", nil
	}
	if refused != nil {
		return "", "", refused
	}
	return password, path, nil
}

func defaultPassfile() (string, error) {
	if runtime.GOOS == "windows" {
		dir, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(dir, "postgresql", "pgpass.conf"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".pgpass"), nil
}
