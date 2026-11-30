package api

import "embed"

//go:embed openapi.yaml
var OpenAPIYAML []byte

//go:embed ui
var UIFS embed.FS
