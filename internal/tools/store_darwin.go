package tools

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// OSStore gives the keychain, where each secret is a generic password of service and the account conn/key.
func OSStore(service string) Store { return keychain{service: service} }

type keychain struct {
	service string
}

func (k keychain) Get(ctx context.Context, conn, key string) (string, error) {
	account := conn + "/" + key
	cmd := exec.CommandContext(ctx, keychainProgram, "find-generic-password", "-s", k.service, "-a", account, "-g")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	// On success stderr holds the password, so it is read here and never put in an error.
	if err := keychainRun(ctx, cmd); err != nil {
		if keychainMissing(err) {
			return "", nil
		}
		return "", keychainError("read", account, err, stderr.String())
	}
	value, err := keychainPassword(stderr.String())
	if err != nil {
		return "", fmt.Errorf("keychain: read %q: %w", account, err)
	}
	return value, nil
}

func (k keychain) Set(ctx context.Context, conn, key, value string) error {
	account := conn + "/" + key
	if value == "" {
		return k.delete(ctx, account)
	}
	cmd, err := keychainSet(ctx, k.service, account, value)
	if err != nil {
		return fmt.Errorf("keychain: %w", err)
	}
	// What security -i writes on an error can echo the line it read, and with it the value, so it is not shown.
	if err := keychainRun(ctx, cmd); err != nil {
		return keychainError("save", account, err, "")
	}
	return nil
}

func (k keychain) Delete(ctx context.Context, conn string) error {
	for _, key := range SecretKeys {
		if err := k.delete(ctx, conn+"/"+key); err != nil {
			return err
		}
	}
	return nil
}

func (k keychain) delete(ctx context.Context, account string) error {
	cmd := exec.CommandContext(ctx, keychainProgram, "delete-generic-password", "-s", k.service, "-a", account)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := keychainRun(ctx, cmd); err != nil && !keychainMissing(err) {
		return keychainError("delete", account, err, stderr.String())
	}
	return nil
}

// keychainRun gives the error of ctx once it has ended, as security killed by it ends with a signal that says nothing of the cause.
// Every error but an *exec.ExitError comes back wrapped as keychain: %w.
func keychainRun(ctx context.Context, cmd *exec.Cmd) error {
	err := cmd.Run()
	if err != nil && ctx.Err() != nil {
		return fmt.Errorf("keychain: %w", ctx.Err())
	}
	if _, ok := errors.AsType[*exec.ExitError](err); err != nil && !ok {
		return fmt.Errorf("keychain: %w", err)
	}
	return err
}

func keychainMissing(err error) bool {
	exit, ok := errors.AsType[*exec.ExitError](err)
	return ok && exit.ExitCode() == keychainNotFound
}

func keychainError(action, account string, err error, stderr string) error {
	if _, ok := errors.AsType[*exec.ExitError](err); ok {
		if msg := strings.TrimSpace(stderr); msg != "" {
			err = fmt.Errorf("%s: %w", msg, err)
		}
		return fmt.Errorf("keychain: could not %s %q, unlock the login keychain and allow PixelRow to use it: %w", action, account, err)
	}
	return err
}
