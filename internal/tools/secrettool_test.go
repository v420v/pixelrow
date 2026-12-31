package tools

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// answer is what a fake secret-tool gives for one of its commands.
type answer struct {
	stdout string
	stderr string
	exit   int
	err    error
}

// call is one run of the fake secret-tool.
type call struct {
	stdin string
	args  []string
}

// fakeSecretTool answers each command, the first argument, with what answers has for it, and exit 0 for the rest.
func fakeSecretTool(answers map[string]answer, calls *[]call) toolRun {
	return func(ctx context.Context, stdin string, args ...string) (string, string, int, error) {
		*calls = append(*calls, call{stdin: stdin, args: args})
		a := answers[args[0]]
		return a.stdout, a.stderr, a.exit, a.err
	}
}

func TestKeyring(t *testing.T) {
	const noService = "secret-tool: The name org.freedesktop.secrets was not provided by any .service files\n"
	// A secret-tool search of an item that is there, which holds the secret when the keyring is unlocked.
	const found = "[/1]\nlabel = PixelRow: c/password\nsecret = hunter2\n"

	t.Run("reading a secret", func(t *testing.T) {
		tests := []struct {
			name    string
			service string
			answers map[string]answer
			want    string
			// wantErr holds words the error has, and nil means no error.
			wantErr []string
			// wantIs is an error the error matches.
			wantIs error
			// wantCalls is the arguments of each run, when the rule is about them.
			wantCalls [][]string
		}{
			{
				name:    "reads a secret as the keyring holds it, line breaks and all",
				answers: map[string]answer{"lookup": {stdout: "p\"a\nb é\n"}},
				want:    "p\"a\nb é\n",
			},
			{
				name:      "asks for a secret by the service and the account of the connection",
				service:   "PixelRow (/d/connections.toml)",
				answers:   map[string]answer{"lookup": {stdout: "p"}},
				want:      "p",
				wantCalls: [][]string{{"lookup", "--", "service", "PixelRow (/d/connections.toml)", "account", "c/password"}},
			},
			{
				name:    "reads nothing for a connection the keyring does not hold",
				answers: map[string]answer{"lookup": {exit: 1}},
				want:    "",
				wantCalls: [][]string{
					{"lookup", "--", "service", "PixelRow", "account", "c/password"},
					{"search", "--", "service", "PixelRow", "account", "c/password"},
				},
			},
			{
				name:    "refuses to read a secret the locked keyring holds",
				answers: map[string]answer{"lookup": {exit: 1}, "search": {stdout: found}},
				wantErr: []string{"keyring:", `"c/password"`, "locked"},
			},
			{
				name:    "says why the keyring could not be reached",
				answers: map[string]answer{"lookup": {exit: 1, stderr: noService}},
				wantErr: []string{"keyring:", `"c/password"`, "org.freedesktop.secrets was not provided"},
			},
			{
				name:    "says how to install secret-tool when it is missing",
				answers: map[string]answer{"lookup": {err: errNoSecretTool}},
				wantErr: []string{"keyring:", "libsecret-tools", "config.toml"},
				wantIs:  errNoSecretTool,
			},
			{
				name:    "stops waiting for the keyring when the context ends",
				answers: map[string]answer{"lookup": {err: context.Canceled}},
				wantErr: []string{"keyring:"},
				wantIs:  context.Canceled,
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				var calls []call
				store := secretTool{service: tt.service, run: fakeSecretTool(tt.answers, &calls)}
				if store.service == "" {
					store.service = "PixelRow"
				}
				got, err := store.Get(context.Background(), "c", "password")
				checkKeyringError(t, err, tt.wantErr, tt.wantIs)
				if got != tt.want {
					t.Errorf("got %q want %q", got, tt.want)
				}
				if tt.wantCalls != nil {
					if args := argsOf(calls); !reflect.DeepEqual(args, tt.wantCalls) {
						t.Errorf("got the runs %q want %q", args, tt.wantCalls)
					}
				}
			})
		}
	})

	t.Run("saving a secret", func(t *testing.T) {
		tests := []struct {
			name      string
			value     string
			answers   map[string]answer
			wantErr   []string
			wantCalls []call
		}{
			{
				name:  "passes a secret on stdin and never as an argument",
				value: "hunter2\nline",
				wantCalls: []call{{
					stdin: "hunter2\nline",
					args:  []string{"store", "--label", "PixelRow: c/password", "--", "service", "PixelRow", "account", "c/password"},
				}},
			},
			{
				name:      "removes a secret that is saved empty",
				value:     "",
				wantCalls: []call{{args: []string{"clear", "--", "service", "PixelRow", "account", "c/password"}}},
			},
			{
				name:    "refuses to save to a locked keyring",
				value:   "hunter2",
				answers: map[string]answer{"store": {exit: 1, stderr: "secret-tool: Cannot create an item in a locked collection\n"}},
				wantErr: []string{"keyring:", `"c/password"`, "locked collection"},
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				var calls []call
				store := secretTool{service: "PixelRow", run: fakeSecretTool(tt.answers, &calls)}
				err := store.Set(context.Background(), "c", "password", tt.value)
				checkKeyringError(t, err, tt.wantErr, nil)
				if err != nil && tt.value != "" && strings.Contains(err.Error(), tt.value) {
					t.Errorf("the error %q holds the secret", err)
				}
				if tt.wantCalls != nil && !reflect.DeepEqual(calls, tt.wantCalls) {
					t.Errorf("got the runs %q want %q", calls, tt.wantCalls)
				}
			})
		}
	})

	t.Run("removing secrets", func(t *testing.T) {
		tests := []struct {
			name      string
			answers   map[string]answer
			wantErr   []string
			wantCalls [][]string
		}{
			{
				name: "removes every secret of a deleted connection",
				wantCalls: [][]string{
					{"clear", "--", "service", "PixelRow", "account", "c/password"},
					{"clear", "--", "service", "PixelRow", "account", "c/ssh-passphrase"},
					{"clear", "--", "service", "PixelRow", "account", "c/ssh-password"},
				},
			},
			{
				name:    "removes nothing without an error when the keyring holds nothing",
				answers: map[string]answer{"clear": {exit: 1}},
			},
			{
				name:    "refuses to call a secret removed that the locked keyring still holds",
				answers: map[string]answer{"clear": {exit: 1}, "search": {stdout: found}},
				wantErr: []string{"keyring:", `"c/password"`, "locked"},
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				var calls []call
				store := secretTool{service: "PixelRow", run: fakeSecretTool(tt.answers, &calls)}
				err := store.Delete(context.Background(), "c")
				checkKeyringError(t, err, tt.wantErr, nil)
				if tt.wantCalls != nil {
					if args := argsOf(calls); !reflect.DeepEqual(args, tt.wantCalls) {
						t.Errorf("got the runs %q want %q", args, tt.wantCalls)
					}
				}
			})
		}
	})

	t.Run("keeps a connection whose name starts with a dash from being read as an option of secret-tool", func(t *testing.T) {
		var calls []call
		store := secretTool{service: "PixelRow", run: fakeSecretTool(nil, &calls)}
		if _, err := store.Get(context.Background(), "-prod", "password"); err != nil {
			t.Fatal(err)
		}
		want := [][]string{{"lookup", "--", "service", "PixelRow", "account", "-prod/password"}}
		if args := argsOf(calls); !reflect.DeepEqual(args, want) {
			t.Errorf("got the runs %q want %q", args, want)
		}
	})

	t.Run("looks for secret-tool in no folder under the working directory", func(t *testing.T) {
		t.Setenv("HOME", "")
		t.Setenv("USER", "")
		t.Setenv("PATH", strings.Join([]string{"", ".", "bin"}, string(os.PathListSeparator)))
		for _, dir := range secretToolDirs() {
			if !filepath.IsAbs(dir) || strings.Contains(dir, "//") {
				t.Errorf("got the folder %q want only whole paths", dir)
			}
		}
	})

	t.Run("keeps what secret-tool search prints, which can hold the secret, out of the error", func(t *testing.T) {
		var calls []call
		store := secretTool{service: "PixelRow", run: fakeSecretTool(map[string]answer{"lookup": {exit: 1}, "search": {stdout: found}}, &calls)}
		_, err := store.Get(context.Background(), "c", "password")
		if err == nil || strings.Contains(err.Error(), "hunter2") {
			t.Errorf("got the error %v want one without the secret", err)
		}
	})

	t.Run("looks for secret-tool on PATH after the folders of the system", func(t *testing.T) {
		t.Setenv("PATH", "")
		system := secretToolDirs()
		first, second := t.TempDir(), t.TempDir()
		t.Setenv("PATH", first+string(os.PathListSeparator)+second)
		if got, want := secretToolDirs(), append(system, first, second); !slices.Equal(got, want) {
			t.Errorf("got the folders %q want %q", got, want)
		}
	})

	t.Run("looks for the secret-tool a package brings before any other", func(t *testing.T) {
		others := secretToolDirs()
		bundledSecretToolDir = t.TempDir()
		t.Cleanup(func() { bundledSecretToolDir = "" })
		if got, want := secretToolDirs(), append([]string{bundledSecretToolDir}, others...); !slices.Equal(got, want) {
			t.Errorf("got the folders %q want %q", got, want)
		}
	})

	t.Run("uses the secret-tool of the first folder that has one", func(t *testing.T) {
		empty, first, second := t.TempDir(), t.TempDir(), t.TempDir()
		for _, dir := range []string{first, second} {
			if err := os.WriteFile(filepath.Join(dir, "secret-tool"), []byte("#!/bin/sh\n"), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		got, err := secretToolPath([]string{empty, first, second})
		if want := filepath.Join(first, "secret-tool"); err != nil || got != want {
			t.Errorf("got %q, %v want %q", got, err, want)
		}
		if _, err := secretToolPath([]string{empty}); !errors.Is(err, errNoSecretTool) {
			t.Errorf("got %v want errNoSecretTool", err)
		}
	})
}

// checkKeyringError fails the test unless err has every one of words and matches is, where nil words mean no error.
func checkKeyringError(t *testing.T, err error, words []string, is error) {
	t.Helper()
	if words == nil {
		if err != nil {
			t.Fatalf("got the error %v want none", err)
		}
		return
	}
	if err == nil {
		t.Fatalf("got no error want one with %q", words)
	}
	for _, word := range words {
		if !strings.Contains(err.Error(), word) {
			t.Errorf("got the error %q want it to hold %q", err, word)
		}
	}
	if is != nil && !errors.Is(err, is) {
		t.Errorf("got the error %v want one that is %v", err, is)
	}
}

func argsOf(calls []call) [][]string {
	var args [][]string
	for _, c := range calls {
		args = append(args, slices.Clone(c.args))
	}
	return args
}
