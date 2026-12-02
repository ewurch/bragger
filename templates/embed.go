package templates

import "embed"

//go:embed AGENTS.md
var Files embed.FS

// Version is the current version of Bragger
const Version = "0.6.0"
