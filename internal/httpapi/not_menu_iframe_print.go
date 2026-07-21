package httpapi

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

// registerNotMenuIframePrintRoutes exposes only the verified capability
// boundary. The legacy route has no server-side print payload or template API.
func (s *Server) registerNotMenuIframePrintRoutes(project chi.Router) {
	project.Handle("/not-menu-iframe-print/capability", http.HandlerFunc(s.apiProjectIframePrintCapability))
}
