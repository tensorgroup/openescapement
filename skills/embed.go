// Package skills holds the esc adopter skills that ship inside the binary.
// The engine reads them through FS as the built-in pack builtin:esc; nothing
// writes them anywhere but a repo's skill directories.
package skills

import "embed"

// FS is the built-in pack: pack.json and one directory per skill.
//
//go:embed pack.json esc-setup esc-configure esc-maintain
var FS embed.FS
