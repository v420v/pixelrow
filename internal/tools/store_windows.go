package tools

import (
	"context"
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	advapi32        = windows.NewLazySystemDLL("advapi32.dll")
	procCredWriteW  = advapi32.NewProc("CredWriteW")
	procCredReadW   = advapi32.NewProc("CredReadW")
	procCredDeleteW = advapi32.NewProc("CredDeleteW")
	procCredFree    = advapi32.NewProc("CredFree")
)

const (
	credTypeGeneric         = 1
	credPersistLocalMachine = 2
	// credMaxBlob is CRED_MAX_CREDENTIAL_BLOB_SIZE, in bytes.
	credMaxBlob = 5 * 512
)

// credential is the CREDENTIALW of wincred.h.
type credential struct {
	Flags              uint32
	Type               uint32
	TargetName         *uint16
	Comment            *uint16
	LastWritten        windows.Filetime
	CredentialBlobSize uint32
	CredentialBlob     *byte
	Persist            uint32
	AttributeCount     uint32
	Attributes         uintptr
	TargetAlias        *uint16
	UserName           *uint16
}

// OSStore gives the Credential Manager, where each secret is a generic credential of the target service:conn/key.
func OSStore(service string) Store { return credentials{service: service} }

// credentials calls the Credential Manager, which answers at once, so ctx is only checked before each call.
type credentials struct {
	service string
}

func (c credentials) target(conn, key string) string {
	return c.service + ":" + conn + "/" + key
}

func (c credentials) Get(ctx context.Context, conn, key string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	target, err := windows.UTF16PtrFromString(c.target(conn, key))
	if err != nil {
		return "", fmt.Errorf("credential manager: %w", err)
	}
	var cred *credential
	if r, _, err := procCredReadW.Call(uintptr(unsafe.Pointer(target)), credTypeGeneric, 0, uintptr(unsafe.Pointer(&cred))); r == 0 {
		if errors.Is(err, windows.ERROR_NOT_FOUND) {
			return "", nil
		}
		return "", fmt.Errorf("credential manager: could not read the %s of %q, check that Windows lets PixelRow use the Credential Manager: %w", key, conn, err)
	}
	defer procCredFree.Call(uintptr(unsafe.Pointer(cred)))
	return string(unsafe.Slice(cred.CredentialBlob, cred.CredentialBlobSize)), nil
}

func (c credentials) Set(ctx context.Context, conn, key, value string) error {
	if value == "" {
		return c.delete(ctx, conn, key)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	target, err := windows.UTF16PtrFromString(c.target(conn, key))
	if err != nil {
		return fmt.Errorf("credential manager: %w", err)
	}
	blob := []byte(value)
	if len(blob) > credMaxBlob {
		return fmt.Errorf("credential manager: the %s of %q is longer than %d bytes: shorten it", key, conn, credMaxBlob)
	}
	cred := credential{
		Type:               credTypeGeneric,
		TargetName:         target,
		CredentialBlobSize: uint32(len(blob)),
		CredentialBlob:     &blob[0],
		Persist:            credPersistLocalMachine,
	}
	if r, _, err := procCredWriteW.Call(uintptr(unsafe.Pointer(&cred)), 0); r == 0 {
		return fmt.Errorf("credential manager: could not save the %s of %q, check that Windows lets PixelRow use the Credential Manager: %w", key, conn, err)
	}
	return nil
}

func (c credentials) Delete(ctx context.Context, conn string) error {
	for _, key := range SecretKeys {
		if err := c.delete(ctx, conn, key); err != nil {
			return err
		}
	}
	return nil
}

func (c credentials) delete(ctx context.Context, conn, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	target, err := windows.UTF16PtrFromString(c.target(conn, key))
	if err != nil {
		return fmt.Errorf("credential manager: %w", err)
	}
	if r, _, err := procCredDeleteW.Call(uintptr(unsafe.Pointer(target)), credTypeGeneric, 0); r == 0 && !errors.Is(err, windows.ERROR_NOT_FOUND) {
		return fmt.Errorf("credential manager: could not delete the %s of %q, remove the credential %s in the Credential Manager by hand: %w", key, conn, c.target(conn, key), err)
	}
	return nil
}
