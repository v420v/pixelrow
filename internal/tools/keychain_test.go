package tools

import (
	"cmp"
	"context"
	"errors"
	"io"
	"runtime"
	"strings"
	"testing"
)

func TestKeychain(t *testing.T) {
	t.Run("the line written to security", func(t *testing.T) {
		tests := []struct {
			name    string
			service string
			account string
			value   string
			want    string
		}{
			{
				name:    "quotes an account with spaces and quotes so that security reads it as one word",
				account: `a "b"/password`,
				value:   "p w",
				want:    `add-generic-password -U -s "PixelRow" -a "a \"b\"/password" -w "p w"` + "\n",
			},
			{
				name:    "escapes a backslash so that security keeps it",
				account: "c/password",
				value:   `x\y`,
				want:    `add-generic-password -U -s "PixelRow" -a "c/password" -w "x\\y"` + "\n",
			},
			{
				name:    "quotes a service with spaces and parentheses so that security reads it as one word",
				service: "PixelRow (/Users/me/db/dev/pixelrow/connections.toml)",
				account: "c/password",
				value:   "p",
				want:    `add-generic-password -U -s "PixelRow (/Users/me/db/dev/pixelrow/connections.toml)" -a "c/password" -w "p"` + "\n",
			},
			{
				name:    "keeps Japanese as it is",
				account: "本番/password",
				value:   "パス",
				want:    `add-generic-password -U -s "PixelRow" -a "本番/password" -w "パス"` + "\n",
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := keychainScript("add-generic-password", cmp.Or(tt.service, "PixelRow"), tt.account, tt.value); got != tt.want {
					t.Errorf("got %q want %q", got, tt.want)
				}
			})
		}
	})

	t.Run("puts no secret in the arguments of security", func(t *testing.T) {
		cmd, err := keychainSet(context.Background(), "PixelRow", "c/password", "s3cret")
		if err != nil {
			t.Fatal(err)
		}
		for _, arg := range cmd.Args {
			if strings.Contains(arg, "s3cret") {
				t.Errorf("got %q among the arguments", arg)
			}
		}
		stdin, err := io.ReadAll(cmd.Stdin)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(stdin), "s3cret") {
			t.Errorf("got stdin %q, want the secret in it", stdin)
		}
	})

	t.Run("refuses a secret that security would cut or read as another command, and does not name it", func(t *testing.T) {
		tests := []struct {
			name  string
			value string
		}{
			{name: "refuses a line break, which would end the command", value: "s3cret\nrm"},
			{name: "refuses a NUL, which would end the line", value: "s3cret\x00"},
			{name: "refuses a line longer than security reads at once", value: "s3cret" + strings.Repeat("z", 4096)},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				_, err := keychainSet(context.Background(), "PixelRow", "c/password", tt.value)
				if err == nil {
					t.Fatal("got no error")
				}
				if strings.Contains(err.Error(), "s3cret") {
					t.Errorf("got %q, which names the secret", err)
				}
			})
		}
	})

	t.Run("refuses a connection name with a line break, and names the connection rather than the secret", func(t *testing.T) {
		_, err := keychainSet(context.Background(), "PixelRow", "a\nb/password", "s3cret")
		if err == nil {
			t.Fatal("got no error")
		}
		if !strings.Contains(err.Error(), `"a\nb"`) || strings.Contains(err.Error(), "s3cret") {
			t.Errorf("got %q, want the name of the connection and not the secret", err)
		}
	})

	t.Run("refuses a service with a line break, which would end the command", func(t *testing.T) {
		if _, err := keychainSet(context.Background(), "PixelRow (/a\nb)", "c/password", "s3cret"); err == nil {
			t.Fatal("got no error")
		}
	})

	t.Run("reads the value that security prints, plain or in hex", func(t *testing.T) {
		tests := []struct {
			name   string
			stderr string
			want   string
		}{
			{name: "reads a plain value between its quotes", stderr: "password: \"p w\"\n", want: "p w"},
			{name: "reads a value of hex digits as it is when it is quoted", stderr: "password: \"6162\"\n", want: "6162"},
			{name: "decodes a value that security prints in hex", stderr: "password: 0xE38391E382B9 \n", want: "パス"},
			{name: "decodes hex followed by its escaped form", stderr: "password: 0x6122625C6320  \"a\"b\\134c \"\n", want: `a"b\c `},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				got, err := keychainPassword(tt.stderr)
				if err != nil {
					t.Fatal(err)
				}
				if got != tt.want {
					t.Errorf("got %q want %q", got, tt.want)
				}
			})
		}
	})

	t.Run("stops waiting for the keychain when the context ends", func(t *testing.T) {
		if runtime.GOOS != "darwin" {
			t.Skip("the keychain is on macOS alone")
		}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := OSStore("PixelRow").Get(ctx, "c", "password")
		if !errors.Is(err, context.Canceled) {
			t.Errorf("got %v want context.Canceled", err)
		}
	})
}
