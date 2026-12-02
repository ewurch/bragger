package templates

import _ "embed"

//go:embed AGENTS.md
var AgentsMD []byte

// Version is the current version of Bragger
const Version = "0.6.0"
