package middleware

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
)

// PathRewrite is a simple middleware which allows you to rewrite the request URL path.
func PathRewrite(old, new string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.URL.Path = strings.Replace(r.URL.Path, old, new, 1)
			if r.URL.RawPath != "" {
				r.URL.RawPath = strings.Replace(r.URL.RawPath, old, new, 1)
			}
			// When running inside a chi sub-router (Route/Mount), the routing
			// engine uses rctx.RoutePath (set by the mount handler) rather than
			// r.URL.Path to look up the next route. Rewrite it as well so that
			// PathRewrite works correctly inside sub-routers.
			if rctx := chi.RouteContext(r.Context()); rctx != nil {
				rctx.RoutePath = strings.Replace(rctx.RoutePath, old, new, 1)
			}
			next.ServeHTTP(w, r)
		})
	}
}
