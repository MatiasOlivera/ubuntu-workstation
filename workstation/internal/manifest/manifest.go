// Package manifest exposes the capability manifests embedded in the CLI.
package manifest

import "embed"

// Files holds the report and dependency manifests owned by the Go
// implementation, grouped by capability tree and capability name.
//
//go:embed data
var Files embed.FS
