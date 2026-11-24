package stdlib

import "embed"

// FS embeds all built-in standard library contract definitions.
//
//go:embed *.yaml
var FS embed.FS
