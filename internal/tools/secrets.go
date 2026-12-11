package tools

import "context"

// SecretKeys are the keys a connection keeps in a Store.
var SecretKeys = []string{"password", "ssh-passphrase", "ssh-password"}

// Store keeps the secrets of connections in the credential store of the system.
// Its methods wait on the system, so they are called off the UI thread.
type Store interface {
	// Get gives "" and no error when the store holds nothing for conn and key.
	Get(ctx context.Context, conn, key string) (string, error)
	// Set with an empty value deletes what the store holds for conn and key.
	Set(ctx context.Context, conn, key, value string) error
	// Delete removes every key of SecretKeys for conn.
	Delete(ctx context.Context, conn string) error
}
