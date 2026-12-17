//go:build !windows

package shortcut

// Read is not supported here.
func Read(string) (Link, error) { return Link{}, ErrUnsupported }

// Write is not supported here.
func Write(string, Link) error { return ErrUnsupported }

// Places is empty here.
func Places() []string { return nil }
