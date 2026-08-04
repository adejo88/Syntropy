// Package openapi embeds the Syntropy Core OpenAPI 3.1 contract for runtime serving (Scalar, clients).
package openapi

import _ "embed"

// Spec is the frozen OpenAPI document served at /openapi.yaml and consumed by Scalar at /docs.
//
//go:embed openapi-v1.yaml
var Spec []byte
