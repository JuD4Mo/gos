// Package assets embeds the static resources compiled into Go's.
//
// The examples live in a directory starting with "_" so the go tool ignores
// them for ./... patterns (each one is its own `package main`), while
// go:embed still includes them because the directory is named explicitly.
package assets

import "embed"

// Examples holds the built-in learning library. Embedded files are
// read-only: loading an example always gives the editor a copy.
//
//go:embed _examples
var Examples embed.FS
