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
// A file that is not there, or is no plain file, reads as an empty one, unless named is set, which it is for a file the connection names itself.
// refused is why a password of the file must not be used, or nil: the group or others have some access to it.
// The caller returns it once the file turns out to hold a password for the connection, so that a file that holds none keeps nothing from connecting.
// Windows has no such modes: every file there reports the same one.
func ReadPasswordFile(path string, named bool) (data []byte, refused, err error) {
	// Looked at before it is opened, as opening what is no plain file, such as a pipe, can wait for ever.
	info, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist) && named:
		return nil, nil, fmt.Errorf("there is no password file at %q: create it, or change password_file", path)
	case errors.Is(err, fs.ErrNotExist):
		return nil, nil, nil
	case err != nil:
		return nil, nil, err
	case !info.Mode().IsRegular() && named:
		return nil, nil, fmt.Errorf("password file %q is not a file: name a file in password_file", path)
	case !info.Mode().IsRegular():
		return nil, nil, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	// The mode is taken from the open file, so that it is the mode of what gets read.
	if info, err = f.Stat(); err != nil {
		return nil, nil, err
	}
	if mode := info.Mode().Perm(); mode&0o077 != 0 && runtime.GOOS != "windows" {
		quoted := "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
		refused = fmt.Errorf("password file %q has permissions %04o, which let others use it: run chmod 600 %s", path, mode, quoted)
	}
	data, err = io.ReadAll(f)
	return data, refused, err
}
