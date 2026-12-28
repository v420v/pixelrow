//go:build !darwin && !windows && !linux

package tools

// OSStore gives nil, as there is no credential store that every system of this kind has.
func OSStore(string) Store { return nil }
