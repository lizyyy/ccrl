package webui

import (
	"crypto/subtle"
	"errors"
	"strings"

	"github.com/dave-gray101/v2keyauth"
	fiber "github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/keyauth"
)

// ---------------------------------------------------------------------------
// Scope types
// ---------------------------------------------------------------------------

// Scope represents a permission scope for an API key.
type Scope string

const (
	ScopeResponses Scope = "responses"   // Access to /v1/responses, /api/chat, /api/notify, /sse
	ScopeAdmin     Scope = "admin"       // Shorthand for admin:read + admin:write
	ScopeAdminRead Scope = "admin:read"  // Read access to admin/management APIs
	ScopeAdminWrite Scope = "admin:write" // Write access to admin/management APIs
)

// allScopes lists every recognised scope token.
var allScopes = []Scope{ScopeResponses, ScopeAdmin, ScopeAdminRead, ScopeAdminWrite}

// ---------------------------------------------------------------------------
// KeyEntry — a parsed API key with its allowed scopes
// ---------------------------------------------------------------------------

// KeyEntry represents a single API key together with the scopes it grants.
// When FullAccess is true the key has unrestricted access (backward-compatible
// behaviour for plain keys without a scope suffix).
type KeyEntry struct {
	RawKey     string  // The actual key value used for authentication
	Scopes     []Scope // Explicit scopes (empty when FullAccess == true)
	FullAccess bool    // true when no scope restriction was specified
}

// ---------------------------------------------------------------------------
// Parsing
// ---------------------------------------------------------------------------

// ParseAPIKeyEntries parses a list of raw API-key entries from the
// LOCALAGI_API_KEYS environment variable.
//
// Supported formats:
//
//	"sk-abc123"                      → full access (backward compatible)
//	"sk-abc123:responses"            → only /v1/responses
//	"sk-abc123:admin"                → admin read + write
//	"sk-abc123:admin:read"           → admin read only
//	"sk-abc123:responses,admin:read" → /v1/responses + admin read
//
// Colons that are NOT followed exclusively by valid scope tokens are treated
// as part of the key itself, preserving backward compatibility.
func ParseAPIKeyEntries(raw []string) []KeyEntry {
	entries := make([]KeyEntry, 0, len(raw))
	for _, r := range raw {
		r = strings.TrimSpace(r)
		if r == "" {
			continue
		}
		entries = append(entries, parseKeyEntry(r))
	}
	return entries
}

// parseKeyEntry parses a single entry string into a KeyEntry.
func parseKeyEntry(raw string) KeyEntry {
	// Try every colon position from left to right.  The first position that
	// yields a valid scope list wins.  This correctly handles scopes that
	// themselves contain colons (e.g. "admin:read").
	for i := 0; i < len(raw); i++ {
		if raw[i] != ':' {
			continue
		}
		key := raw[:i]
		scopePart := raw[i+1:]

		if key == "" || scopePart == "" {
			continue
		}

		scopes, ok := parseScopeList(scopePart)
		if ok {
			return KeyEntry{RawKey: key, Scopes: scopes}
		}
	}

	// No valid scope suffix found — treat the whole string as a full-access key.
	return KeyEntry{RawKey: raw, FullAccess: true}
}

// parseScopeList splits a comma-separated scope string and validates every
// token.  Returns (nil, false) when any token is not a known scope.
func parseScopeList(s string) ([]Scope, bool) {
	parts := strings.Split(s, ",")
	scopes := make([]Scope, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			return nil, false
		}
		sc := Scope(strings.ToLower(p))
		if !isValidScope(sc) {
			return nil, false
		}
		scopes = append(scopes, sc)
	}
	if len(scopes) == 0 {
		return nil, false
	}
	return scopes, true
}

// isValidScope reports whether s is a recognised scope token.
func isValidScope(s Scope) bool {
	for _, v := range allScopes {
		if s == v {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// Scope helpers
// ---------------------------------------------------------------------------

// HasScope reports whether the entry grants the given scope.
// A full-access entry grants every scope.  The "admin" scope implicitly
// grants both "admin:read" and "admin:write".
func (e *KeyEntry) HasScope(s Scope) bool {
	if e.FullAccess {
		return true
	}
	for _, sc := range e.Scopes {
		if sc == s {
			return true
		}
		// "admin" is shorthand for admin:read + admin:write
		if sc == ScopeAdmin && (s == ScopeAdminRead || s == ScopeAdminWrite) {
			return true
		}
	}
	return false
}

// lookupKey finds the entry whose raw key matches key using constant-time
// comparison.  Returns nil when no match is found.
func lookupKey(entries []KeyEntry, key string) *KeyEntry {
	for i := range entries {
		if subtle.ConstantTimeCompare([]byte(key), []byte(entries[i].RawKey)) == 1 {
			return &entries[i]
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// Route classification
// ---------------------------------------------------------------------------

// RequiredScope returns the scope required for a request with the given
// HTTP method and path.  Returns ("", false) for routes that should bypass
// scope checking (static assets, UI, health endpoints).
func RequiredScope(method, path string) (Scope, bool) {
	// Routes that skip scope checking entirely.
	if skipAuthScope(path) {
		return "", false
	}

	// /v1/responses — the OpenAI-compatible responses endpoint.
	if path == "/v1/responses" {
		return ScopeResponses, true
	}

	// /api/chat/*, /api/notify/*, /sse/* — interactive agent communication.
	if strings.HasPrefix(path, "/api/chat/") ||
		strings.HasPrefix(path, "/api/notify/") ||
		strings.HasPrefix(path, "/sse/") {
		return ScopeResponses, true
	}

	// /settings/* — import / export.
	if strings.HasPrefix(path, "/settings/") {
		return adminScopeForMethod(method), true
	}

	// /api/* — all management / admin APIs (agents, skills, collections, …).
	if strings.HasPrefix(path, "/api/") {
		return adminScopeForMethod(method), true
	}

	// Unknown routes — do not block (let the normal 404 path handle them).
	return "", false
}

// adminScopeForMethod maps an HTTP method to the corresponding admin scope.
func adminScopeForMethod(method string) Scope {
	switch strings.ToUpper(method) {
	case "GET", "HEAD", "OPTIONS":
		return ScopeAdminRead
	default: // POST, PUT, DELETE, PATCH, …
		return ScopeAdminWrite
	}
}

// skipAuthScope reports whether a path should skip scope checking.
// Static assets, the React SPA, and the login redirect do not need scopes.
func skipAuthScope(path string) bool {
	switch {
	case path == "/" || path == "/login":
		return true
	case strings.HasPrefix(path, "/app"):
		return true
	case strings.HasPrefix(path, "/public"):
		return true
	default:
		return false
	}
}

// ---------------------------------------------------------------------------
// Fiber locals key for passing the validated key between middleware
// ---------------------------------------------------------------------------

// localsKeyType is an unexported type used as a fiber.Locals key to prevent
// collisions with values set by other packages.
type localsKeyType int

const localsKey localsKeyType = 0x10ca15

// keyFromLocals retrieves the validated API key string that the v2keyauth
// middleware stored in fiber.Locals.
func keyFromLocals(c *fiber.Ctx) string {
	v := c.Locals(localsKey)
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

// setKeyLocals stores the validated API key in fiber.Locals so that
// downstream middleware (e.g. scope enforcement) can read it.
func setKeyLocals(c *fiber.Ctx, key string) {
	c.Locals(localsKey, key)
}

// ---------------------------------------------------------------------------
// Middleware construction
// ---------------------------------------------------------------------------

// GetKeyAuthConfig builds the v2keyauth.Config for the given raw API-key
// entries.  Plain (unscoped) keys keep their original full-access behaviour.
// Scoped keys are validated against their raw key portion only; scope
// enforcement happens in the ScopeValidationHandler middleware returned by
// ScopeMiddleware.
func GetKeyAuthConfig(apiKeys []string) (*v2keyauth.Config, error) {
	entries := ParseAPIKeyEntries(apiKeys)

	customLookup, err := v2keyauth.MultipleKeySourceLookup(
		[]string{
			"header:Authorization",
			"header:x-api-key",
			"header:xi-api-key",
			"cookie:token",
		},
		keyauth.ConfigDefault.AuthScheme,
	)
	if err != nil {
		return nil, err
	}

	return &v2keyauth.Config{
		CustomKeyLookup: customLookup,
		Next:            func(c *fiber.Ctx) bool { return false },
		Validator:       getApiKeyValidationFunction(entries),
		ErrorHandler:    getApiKeyErrorHandler(false),
		AuthScheme:      "Bearer",
	}, nil
}

// ScopeMiddleware returns a fiber.Handler that enforces scope-based access
// control.  It must be installed AFTER the v2keyauth middleware so that the
// validated key is already stored in fiber.Locals.
//
// For backward compatibility: when no API keys are configured, or when the
// matched key has full access, the middleware is a no-op.
func ScopeMiddleware(apiKeys []string) fiber.Handler {
	entries := ParseAPIKeyEntries(apiKeys)

	return func(c *fiber.Ctx) error {
		if len(entries) == 0 {
			return c.Next()
		}

		key := keyFromLocals(c)
		if key == "" {
			// Should not happen — keyauth already validated.
			return c.Next()
		}

		entry := lookupKey(entries, key)
		if entry == nil {
			return c.Next()
		}

		// Full-access keys bypass scope checks.
		if entry.FullAccess {
			return c.Next()
		}

		scope, required := RequiredScope(c.Method(), c.Path())
		if !required {
			return c.Next()
		}

		if !entry.HasScope(scope) {
			// 403 Forbidden — generic message, no key or scope values leaked.
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
				"error": "Forbidden: insufficient permissions",
			})
		}

		return c.Next()
	}
}

// ---------------------------------------------------------------------------
// Validator / error handler (used by GetKeyAuthConfig)
// ---------------------------------------------------------------------------

// getApiKeyValidationFunction returns a v2keyauth validator that checks the
// presented key against the parsed KeyEntry list using constant-time
// comparison.
func getApiKeyValidationFunction(entries []KeyEntry) func(*fiber.Ctx, string) (bool, error) {
	return func(ctx *fiber.Ctx, apiKey string) (bool, error) {
		if len(entries) == 0 {
			return true, nil // No keys configured → accept everything
		}
		if lookupKey(entries, apiKey) != nil {
			setKeyLocals(ctx, apiKey)
			return true, nil
		}
		return false, v2keyauth.ErrMissingOrMalformedAPIKey
	}
}

// getApiKeyErrorHandler returns a fiber.ErrorHandler for authentication
// failures.  The error response never includes the API key value.
//
// When opaqueErrors is true the handler returns a bare HTTP status with no
// body (useful for API-only deployments).  When false it renders the HTML
// login page for browser clients; if the template is unavailable it falls
// back to a plain 401 status.
func getApiKeyErrorHandler(opaqueErrors bool) fiber.ErrorHandler {
	return func(ctx *fiber.Ctx, err error) error {
		if errors.Is(err, v2keyauth.ErrMissingOrMalformedAPIKey) {
			ctx.Set("WWW-Authenticate", "Bearer")
			if opaqueErrors {
				return ctx.SendStatus(fiber.StatusUnauthorized)
			}
			if renderErr := ctx.Status(fiber.StatusUnauthorized).Render("public/views/login", fiber.Map{
				"Title": "Login Required",
			}); renderErr != nil {
				// Template not available — fall back to bare status.
				return ctx.SendStatus(fiber.StatusUnauthorized)
			}
			return nil
		}
		if opaqueErrors {
			return ctx.SendStatus(fiber.StatusInternalServerError)
		}
		return err
	}
}
