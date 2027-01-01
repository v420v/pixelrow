package driver

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestPasswordFiles(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		// mode is the permissions of the file, or 0 for no file at all.
		mode os.FileMode
		// folder puts a folder where the file would be.
		folder bool
		named  bool
		want   string
		// wantRefused is a part of why a password of the file must not be used, and wantErr of why it cannot be read, each "" for none.
		wantRefused, wantErr string
	}{
		{name: "reads a file only its owner can read and write", mode: 0o600, want: "secret"},
		{name: "reads a file its owner can only read", mode: 0o400, want: "secret"},
		{name: "refuses the passwords of a file the group can read, and says to run chmod 600", mode: 0o640, want: "secret", wantRefused: "run chmod 600 '"},
		{name: "refuses the passwords of a file others can read", mode: 0o604, want: "secret", wantRefused: "has permissions 0604"},
		{name: "refuses the passwords of a file others can only write", mode: 0o602, want: "secret", wantRefused: "has permissions 0602"},
		{name: "takes a file that is not there as one without passwords"},
		{name: "takes a folder as a file without passwords", folder: true},
		{name: "fails on a missing file that the connection names itself", named: true, wantErr: "there is no password file at "},
		{name: "fails on a folder that the connection names itself", folder: true, named: true, wantErr: "is not a file"},
	}
	for i, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.mode&0o077 != 0 && runtime.GOOS == "windows" {
				t.Skip("Windows has no such modes")
			}
			path := filepath.Join(dir, string(rune('a'+i)))
			switch {
			case c.folder:
				if err := os.Mkdir(path, 0o700); err != nil {
					t.Fatal(err)
				}
			case c.mode != 0:
				if err := os.WriteFile(path, []byte("secret"), 0o600); err != nil {
					t.Fatal(err)
				}
				// WriteFile's mode passes through the umask, which would take the bits under test away.
				if err := os.Chmod(path, c.mode); err != nil {
					t.Fatal(err)
				}
			}
			got, refused, err := ReadPasswordFile(path, c.named)
			has := func(err error, part string) bool {
				if part == "" {
					return err == nil
				}
				return err != nil && strings.Contains(err.Error(), part) && strings.Contains(err.Error(), path)
			}
			if string(got) != c.want || !has(refused, c.wantRefused) || !has(err, c.wantErr) {
				t.Errorf("got %q, refused for %v, %v, want %q, refused for %q, an error with %q", got, refused, err, c.want, c.wantRefused, c.wantErr)
			}
		})
	}
}
