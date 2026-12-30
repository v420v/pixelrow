package tools

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// secretToolNothing is the exit status of secret-tool when it found no item, and also when the keyring holds one but stayed locked.
const secretToolNothing = 1

var errNoSecretTool = errors.New("secret-tool was not found: install libsecret-tools on Debian and Ubuntu, or libsecret on Fedora and Arch, or write the connection in config.toml")

// toolRun runs secret-tool with args and stdin, and waits for it.
// exit is its exit status, and err is only for a run that had none: the program is missing, or ctx ended.
type toolRun func(ctx context.Context, stdin string, args ...string) (stdout, stderr string, exit int, err error)

// secretTool keeps secrets in the Secret Service of the desktop, such as GNOME Keyring or KWallet, through secret-tool of libsecret.
// Each secret is an item with the attributes service and account, where the account is conn/key.
// The attributes come after "--", so that a connection named "-prod" is not read as an option.
type secretTool struct {
	service string
	run     toolRun
}

func (s secretTool) Get(ctx context.Context, conn, key string) (string, error) {
	account := conn + "/" + key
	// On success stdout is the secret, so it is returned and never put in an error.
	stdout, stderr, exit, err := s.run(ctx, "", "lookup", "--", "service", s.service, "account", account)
	if err == nil && exit == 0 {
		return stdout, nil
	}
	return "", s.failed(ctx, "read", account, stderr, exit, err)
}

func (s secretTool) Set(ctx context.Context, conn, key, value string) error {
	account := conn + "/" + key
	if value == "" {
		return s.clear(ctx, account)
	}
	// The value goes through stdin, as the arguments of a program can be listed by any user of the machine.
	_, stderr, exit, err := s.run(ctx, value, "store", "--label", s.service+": "+account, "--", "service", s.service, "account", account)
	if err != nil {
		return fmt.Errorf("keyring: %w", err)
	}
	if exit != 0 {
		return secretToolError("save", account, stderr, exit)
	}
	return nil
}

func (s secretTool) Delete(ctx context.Context, conn string) error {
	for _, key := range SecretKeys {
		if err := s.clear(ctx, conn+"/"+key); err != nil {
			return err
		}
	}
	return nil
}

func (s secretTool) clear(ctx context.Context, account string) error {
	_, stderr, exit, err := s.run(ctx, "", "clear", "--", "service", s.service, "account", account)
	if err == nil && exit == 0 {
		return nil
	}
	return s.failed(ctx, "delete", account, stderr, exit, err)
}

// failed gives nil when a lookup or a clear that did not succeed means that the keyring holds nothing for account.
// secret-tool ends both the same way for an item that is not there and for one the keyring kept locked, so search tells them apart: taking the second for the first would save a connection without its secrets.
func (s secretTool) failed(ctx context.Context, action, account, stderr string, exit int, err error) error {
	if err != nil {
		return fmt.Errorf("keyring: %w", err)
	}
	if exit != secretToolNothing || strings.TrimSpace(stderr) != "" {
		return secretToolError(action, account, stderr, exit)
	}
	// What search prints holds the secret when the keyring is unlocked, so it is only measured.
	found, stderr, exit, err := s.run(ctx, "", "search", "--", "service", s.service, "account", account)
	if err != nil {
		return fmt.Errorf("keyring: %w", err)
	}
	if exit != 0 {
		return secretToolError(action, account, stderr, exit)
	}
	if found != "" {
		return fmt.Errorf("keyring: could not %s %q, which the keyring holds but keeps locked: unlock the keyring and try again", action, account)
	}
	return nil
}

func secretToolError(action, account, stderr string, exit int) error {
	why := fmt.Sprintf("secret-tool ended with status %d", exit)
	if msg := strings.TrimSpace(stderr); msg != "" {
		why = msg
	}
	return fmt.Errorf("keyring: could not %s %q, unlock your keyring, or start one such as GNOME Keyring or KWallet: %s", action, account, why)
}

// bundledSecretToolDir is the folder of the secret-tool a package brings, which flake.nix links in with -X, and "" when it brings none.
var bundledSecretToolDir string

// The folders a system installs secret-tool in come before those of PATH, so that no other program of that name on PATH is handed the secrets in its place.
func secretToolDirs() []string {
	var dirs []string
	// The secret-tool of the system may not start with the libraries the wrapper of the Nix package puts on LD_LIBRARY_PATH, so the bundled one comes first.
	if bundledSecretToolDir != "" {
		dirs = append(dirs, bundledSecretToolDir)
	}
	dirs = append(dirs, "/usr/bin", "/bin", "/usr/local/bin", "/run/current-system/sw/bin")
	// Without a user or a home these would name a folder that is not theirs, or one under the working directory.
	if user := os.Getenv("USER"); user != "" {
		dirs = append(dirs, "/etc/profiles/per-user/"+user+"/bin")
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		dirs = append(dirs, filepath.Join(home, ".nix-profile", "bin"))
	}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		// An empty or relative entry names a folder under the working directory.
		if filepath.IsAbs(dir) {
			dirs = append(dirs, dir)
		}
	}
	return dirs
}

func secretToolPath(dirs []string) (string, error) {
	for _, dir := range dirs {
		path := filepath.Join(dir, "secret-tool")
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path, nil
		}
	}
	return "", errNoSecretTool
}
