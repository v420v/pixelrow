package driver

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"runtime"
	"strings"
)

// PasswordFiler is what a Driver implements when its database has a file of the user's that keeps passwords, as ~/.pgpass is.
type PasswordFiler interface {
	// FilePassword returns the password the file keeps for cfg, and the path of the file it came from. Both are "" when the file keeps none for it.
	// cfg is the connection as the user wrote it, and not the local end of a tunnel: the file names the server itself.
	// file is the file the connection names, or "" for the one the database's own programs read.
	// It reads a file, so it runs off the UI thread.
	FilePassword(cfg Config, file string) (password, path string, err error)
}

// ReadPasswordFile reads the file of a PasswordFiler.
// A file that is not there reads as an empty one, unless named is set, which it is for a file the connection names itself.
// A file the group or others have any access to is refused. Windows has no such modes: every file there reports the same one.
func ReadPasswordFile(path string, named bool) ([]byte, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		if named {
			return nil, fmt.Errorf("there is no password file at %s: create it, or change password_file", path)
		}
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	// The mode is taken from the open file, so that it is the mode of what gets read.
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return nil, fmt.Errorf("password file %s is a folder: name a file", path)
	}
	if mode := info.Mode().Perm(); mode&0o077 != 0 && runtime.GOOS != "windows" {
		quoted := "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
		return nil, fmt.Errorf("password file %s has permissions %04o, which let others use it: run chmod 600 %s", path, mode, quoted)
	}
	return io.ReadAll(f)
}
