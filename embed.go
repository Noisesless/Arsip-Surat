package arsipsurat

import "embed"

//go:embed all:web/templates
var TemplateFS embed.FS

//go:embed all:web/static
var StaticFS embed.FS

//go:embed web/seed/opensid-templates.json
var OpenSIDSeedJSON []byte
