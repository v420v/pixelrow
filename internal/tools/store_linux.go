package tools

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"strings"
)

// OSStore gives the keyring of the desktop, and is never nil: without secret-tool its methods say to install it, as a secret left in the file would be hidden by the keyring once the program is there.
func OSStore(service string) Store { return secretTool{service: service, run: runSecretTool} }

// The program is looked for on each run, so that installing it needs no restart of the app.
func runSecretTool(ctx context.Context, stdin string, args ...string) (string, string, int, error) {
	path, err := secretToolPath(secretToolDirs())
	if err != nil {
		return "", "", 0, err
	}
	cmd := exec.CommandContext(ctx, path, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = strings.NewReader(stdin), &stdout, &stderr
	err = cmd.Run()
	// secret-tool killed by ctx ends with a signal that says nothing of the cause.
	if err != nil && ctx.Err() != nil {
		return "", "", 0, ctx.Err()
	}
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		return stdout.String(), stderr.String(), exit.ExitCode(), nil
	}
	return stdout.String(), stderr.String(), 0, err
}
