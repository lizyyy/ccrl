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

			// Also rewrite RoutePath in chi's routing context so that
			// the middleware works correctly inside subrouters (Route/Mount).
			if rctx := chi.RouteContext(r.Context()); rctx != nil && rctx.RoutePath != "" {
				rctx.RoutePath = strings.Replace(rctx.RoutePath, old, new, 1)
			}

			next.ServeHTTP(w, r)
		})
	}
}
