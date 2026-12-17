// Package android carries the Java of the window, compiled, for the
// command that builds packages. A program does not import it.
package android

import _ "embed"

// Classes is what is in java, as Android runs it. After changing a source,
// classes.sh makes it again.
//
//go:embed classes.dex
var Classes []byte
