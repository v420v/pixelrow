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
		// wantErr is a part of the error, or "" for none.
		wantErr string
	}{
		{name: "reads a file only its owner can read and write", mode: 0o600, want: "secret"},
		{name: "reads a file its owner can only read", mode: 0o400, want: "secret"},
		{name: "refuses a file the group can read, and says to run chmod 600", mode: 0o640, wantErr: "run chmod 600 '"},
		{name: "refuses a file others can read", mode: 0o604, wantErr: "has permissions 0604"},
		{name: "refuses a file others can only write", mode: 0o602, wantErr: "has permissions 0602"},
		{name: "takes a file that is not there as one without passwords"},
		{name: "fails on a missing file that the connection names itself", named: true, wantErr: "there is no password file at "},
		{name: "fails on a folder", folder: true, wantErr: "is a folder"},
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
			got, err := ReadPasswordFile(path, c.named)
			if c.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), c.wantErr) || !strings.Contains(err.Error(), path) {
					t.Fatalf("got error %v, want one with %q and the path %s", err, c.wantErr, path)
				}
				return
			}
			if err != nil || string(got) != c.want {
				t.Errorf("got %q, %v, want %q", got, err, c.want)
			}
		})
	}
}
