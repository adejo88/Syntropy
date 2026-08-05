// Package docsapi serves OpenAPI and Scalar API Reference for Syntropy Core.
package docsapi

import (
	"net/http"

	"github.com/salanium/syntropy/services/api/openapi"
)

// Handler exposes OpenAPI YAML and Scalar UI.
type Handler struct{}

// NewHandler constructs docs Handler.
func NewHandler() *Handler { return &Handler{} }

// OpenAPI serves the raw OpenAPI 3.1 document.
func (h *Handler) OpenAPI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=60")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(openapi.Spec)
}

// Scalar serves the Scalar API Reference UI pointed at /openapi.yaml.
func (h *Handler) Scalar(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(scalarHTML))
}

const scalarHTML = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>Syntropy Core API — Scalar</title>
  <meta name="description" content="Syntropy Core OpenAPI reference (Scalar)" />
  <style>
    html, body { margin: 0; padding: 0; height: 100%; background: #070a0f; }
  </style>
</head>
<body>
  <script
    id="api-reference"
    data-url="/openapi.yaml"
    data-configuration='{"theme":"purple","layout":"modern","darkMode":true,"hideModels":false,"defaultOpenAllTags":false,"servers":[{"url":"/","description":"Current Server (Relative)"},{"url":"http://localhost:8080","description":"Local development"}],"metaData":{"title":"Syntropy Core API"}}'
  ></script>
  <script src="https://cdn.jsdelivr.net/npm/@scalar/api-reference@1.28.32"></script>
</body>
</html>
`
