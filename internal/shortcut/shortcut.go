// Package shortcut reads and writes Windows shortcuts (.lnk files) and
// knows where the Desktop and the Start menu are.
package shortcut

import "errors"

// ErrUnsupported is returned on systems without .lnk shortcuts.
var ErrUnsupported = errors.New("shortcuts are a Windows feature")

// Link is what a shortcut points to.
type Link struct {
	Target  string // the program
	Dir     string // the working directory
	Icon    string // the file with the icon; "" = the target's
	IconIdx int
}
