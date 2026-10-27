package middleware

import (
	"net/http"

	"github.com/salanium/syntropy/services/api/internal/auditlog"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
)

// Source records where a request came from (client IP behind the proxy, user
// agent, request ID) on the context so audit events can attribute actors
// without threading a *http.Request through the service layer. Runs after
// RequestID; httpx.ClientIP still prefers the proxy headers because it is
// Caddy, not RemoteAddr, that saw the client.
func Source(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s := auditlog.Source{
			IP:        httpx.ClientIP(r),
			UserAgent: r.UserAgent(),
			RequestID: RequestIDFrom(r.Context()),
		}
		next.ServeHTTP(w, r.WithContext(auditlog.WithSource(r.Context(), s)))
	})
}
