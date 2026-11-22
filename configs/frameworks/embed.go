package frameworks

import "embed"

// FS embeds all built-in framework contract definitions.
//
//go:embed *.yaml
var FS embed.FS
