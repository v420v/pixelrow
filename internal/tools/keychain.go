package tools

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// The keychain is reached through /usr/bin/security rather than PATH, so that no other program named security is handed the secrets.
const (
	keychainProgram = "/usr/bin/security"
	// keychainLine is the most bytes security -i reads as one line, before its line break.
	// A longer line is cut there, and its rest is run as another command.
	keychainLine = 4096
	// keychainNotFound is the exit status of security when the keychain holds no such item.
	keychainNotFound = 44
)

// security -i splits a line at spaces outside double quotes, and inside them a backslash keeps the character after it as it is.
func keychainScript(command, service, account, value string) string {
	return fmt.Sprintf("%s -U -s %s -a %s -w %s\n", command, keychainQuote(service), keychainQuote(account), keychainQuote(value))
}

func keychainQuote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

// The value goes through its stdin, as its arguments can be listed by any user of the machine.
// The error never holds the value.
func keychainSet(ctx context.Context, service, account, value string) (*exec.Cmd, error) {
	script := keychainScript("add-generic-password", service, account, value)
	if strings.ContainsAny(service, "\n\r\x00") {
		return nil, fmt.Errorf("the keychain service %q holds a line break or a NUL character: move the data folder of PixelRow to a path without one", service)
	}
	if strings.ContainsAny(account, "\n\r\x00") {
		conn := account[:strings.LastIndex(account, "/")]
		return nil, fmt.Errorf("the name of the connection %q holds a line break or a NUL character, which the keychain cannot take: rename the connection", conn)
	}
	if strings.ContainsAny(value, "\n\r\x00") {
		return nil, errors.New("a secret cannot hold a line break or a NUL character: remove it")
	}
	if len(script) > keychainLine+1 {
		return nil, fmt.Errorf("the secret of %q is too long for the keychain: shorten it, or the name of the connection", account)
	}
	cmd := exec.CommandContext(ctx, keychainProgram, "-i")
	cmd.Stdin = strings.NewReader(script)
	return cmd, nil
}

// keychainPassword reads the password out of what security find-generic-password -g writes to stderr.
// It writes "password: " and then the value in double quotes when every byte is plain, or else 0x and the bytes in hex.
// The -w of security writes hex without the 0x, which a password of hex digits could not be told apart from.
func keychainPassword(stderr string) (string, error) {
	for line := range strings.Lines(stderr) {
		rest, ok := strings.CutPrefix(strings.TrimSuffix(line, "\n"), "password: ")
		if !ok {
			continue
		}
		if digits, ok := strings.CutPrefix(rest, "0x"); ok {
			digits, _, _ = strings.Cut(digits, " ")
			b, err := hex.DecodeString(digits)
			if err != nil {
				return "", errors.New("security printed a password that is not hex")
			}
			return string(b), nil
		}
		if len(rest) >= 2 && rest[0] == '"' && rest[len(rest)-1] == '"' {
			return rest[1 : len(rest)-1], nil
		}
		if rest == "" {
			return "", nil
		}
		return "", errors.New("security printed a password in a form PixelRow does not read")
	}
	return "", errors.New("security printed no password")
}
