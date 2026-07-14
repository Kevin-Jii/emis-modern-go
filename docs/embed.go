package docs

import _ "embed"

// OpenAPI contains the API contract served by the Go process.
//
//go:embed openapi.yaml
var OpenAPI []byte
