// Package taxonomy holds AnyPart's shared building blocks as data files: measures and their
// units, and the makers parts come from. The packages below it read and use them.
package taxonomy

import "embed"

// Data is the data directory: measures.json and the rest.
//
//go:embed data
var Data embed.FS
