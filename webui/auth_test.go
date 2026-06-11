package webui

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dave-gray101/v2keyauth"
	fiber "github.com/gofiber/fiber/v2"
)

// ---------------------------------------------------------------------------
// Parsing tests
// ---------------------------------------------------------------------------

func TestParseAPIKeyEntries_PlainKey(t *testing.T) {
	entries := ParseAPIKeyEntries([]string{"sk-abc123"})
	if len(entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(entries))
	}
	e := entries[0]
	if e.RawKey != "sk-abc123" {
		t.Errorf("RawKey = %q, want %q", e.RawKey, "sk-abc123")
	}
	if !e.FullAccess {
		t.Error("expected FullAccess = true for plain key")
	}
}

func TestParseAPIKeyEntries_ScopedResponses(t *testing.T) {
	entries := ParseAPIKeyEntries([]string{"sk-abc123:responses"})
	if len(entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(entries))
	}
	e := entries[0]
	if e.RawKey != "sk-abc123" {
		t.Errorf("RawKey = %q, want %q", e.RawKey, "sk-abc123")
	}
	if e.FullAccess {
		t.Error("expected FullAccess = false for scoped key")
	}
	if len(e.Scopes) != 1 || e.Scopes[0] != ScopeResponses {
		t.Errorf("Scopes = %v, want [responses]", e.Scopes)
	}
}

func TestParseAPIKeyEntries_ScopedAdmin(t *testing.T) {
	entries := ParseAPIKeyEntries([]string{"sk-abc123:admin"})
	e := entries[0]
	if e.RawKey != "sk-abc123" {
		t.Errorf("RawKey = %q", e.RawKey)
	}
	if len(e.Scopes) != 1 || e.Scopes[0] != ScopeAdmin {
		t.Errorf("Scopes = %v, want [admin]", e.Scopes)
	}
}

func TestParseAPIKeyEntries_ScopedAdminRead(t *testing.T) {
	entries := ParseAPIKeyEntries([]string{"sk-abc123:admin:read"})
	e := entries[0]
	if e.RawKey != "sk-abc123" {
		t.Errorf("RawKey = %q", e.RawKey)
	}
	if len(e.Scopes) != 1 || e.Scopes[0] != ScopeAdminRead {
		t.Errorf("Scopes = %v, want [admin:read]", e.Scopes)
	}
}

func TestParseAPIKeyEntries_MultipleScopes(t *testing.T) {
	entries := ParseAPIKeyEntries([]string{"sk-abc123:responses,admin:read"})
	e := entries[0]
	if e.RawKey != "sk-abc123" {
		t.Errorf("RawKey = %q", e.RawKey)
	}
	if e.FullAccess {
		t.Error("expected FullAccess = false")
	}
	if len(e.Scopes) != 2 {
		t.Fatalf("expected 2 scopes, got %d: %v", len(e.Scopes), e.Scopes)
	}
	if e.Scopes[0] != ScopeResponses || e.Scopes[1] != ScopeAdminRead {
		t.Errorf("Scopes = %v, want [responses, admin:read]", e.Scopes)
	}
}

func TestParseAPIKeyEntries_ColonButInvalidScope(t *testing.T) {
	// "sk:abc:xyz" — "xyz" is not a valid scope, so the whole string is the key.
	entries := ParseAPIKeyEntries([]string{"sk:abc:xyz"})
	e := entries[0]
	if e.RawKey != "sk:abc:xyz" {
		t.Errorf("RawKey = %q, want %q (colon is part of key)", e.RawKey, "sk:abc:xyz")
	}
	if !e.FullAccess {
		t.Error("expected FullAccess = true for key with invalid scope suffix")
	}
}

func TestParseAPIKeyEntries_ColonButOneValidOneInvalid(t *testing.T) {
	// "sk-abc:responses,notascope" — "notascope" invalid → whole string is key.
	entries := ParseAPIKeyEntries([]string{"sk-abc:responses,notascope"})
	e := entries[0]
	if e.RawKey != "sk-abc:responses,notascope" {
		t.Errorf("RawKey = %q, want full string", e.RawKey)
	}
	if !e.FullAccess {
		t.Error("expected FullAccess = true")
	}
}

func TestParseAPIKeyEntries_EmptyAndWhitespace(t *testing.T) {
	entries := ParseAPIKeyEntries([]string{"", "  ", "sk-abc123"})
	if len(entries) != 1 {
		t.Fatalf("expected 1 entry (skipping empties), got %d", len(entries))
	}
	if entries[0].RawKey != "sk-abc123" {
		t.Errorf("RawKey = %q", entries[0].RawKey)
	}
}

func TestParseAPIKeyEntries_MultipleKeys(t *testing.T) {
	entries := ParseAPIKeyEntries([]string{
		"sk-full",
		"sk-responses:responses",
		"sk-admin:admin:write",
	})
	if len(entries) != 3 {
		t.Fatalf("expected 3 entries, got %d", len(entries))
	}
	if !entries[0].FullAccess {
		t.Error("entry 0 should be FullAccess")
	}
	if entries[1].FullAccess || entries[1].Scopes[0] != ScopeResponses {
		t.Errorf("entry 1 unexpected: %+v", entries[1])
	}
	if entries[2].FullAccess || entries[2].Scopes[0] != ScopeAdminWrite {
		t.Errorf("entry 2 unexpected: %+v", entries[2])
	}
}

func TestParseAPIKeyEntries_EmptyScopePart(t *testing.T) {
	// "sk-abc:" — empty scope part → whole string is key.
	entries := ParseAPIKeyEntries([]string{"sk-abc:"})
	e := entries[0]
	if e.RawKey != "sk-abc:" {
		t.Errorf("RawKey = %q, want %q", e.RawKey, "sk-abc:")
	}
	if !e.FullAccess {
		t.Error("expected FullAccess = true for trailing colon with no scope")
	}
}

func TestParseAPIKeyEntries_CaseInsensitiveScopes(t *testing.T) {
	entries := ParseAPIKeyEntries([]string{"sk-abc:Responses,ADMIN:READ"})
	e := entries[0]
	if e.RawKey != "sk-abc" {
		t.Errorf("RawKey = %q", e.RawKey)
	}
	if len(e.Scopes) != 2 {
		t.Fatalf("expected 2 scopes, got %d", len(e.Scopes))
	}
	if e.Scopes[0] != ScopeResponses {
		t.Errorf("scope[0] = %q, want responses", e.Scopes[0])
	}
	if e.Scopes[1] != ScopeAdminRead {
		t.Errorf("scope[1] = %q, want admin:read", e.Scopes[1])
	}
}

// ---------------------------------------------------------------------------
// HasScope tests
// ---------------------------------------------------------------------------

func TestHasScope_FullAccess(t *testing.T) {
	e := &KeyEntry{RawKey: "sk-full", FullAccess: true}
	for _, s := range []Scope{ScopeResponses, ScopeAdmin, ScopeAdminRead, ScopeAdminWrite} {
		if !e.HasScope(s) {
			t.Errorf("FullAccess key should have scope %q", s)
		}
	}
}

func TestHasScope_ResponsesOnly(t *testing.T) {
	e := &KeyEntry{RawKey: "sk-r", Scopes: []Scope{ScopeResponses}}
	if !e.HasScope(ScopeResponses) {
		t.Error("should have responses scope")
	}
	if e.HasScope(ScopeAdminRead) {
		t.Error("should NOT have admin:read scope")
	}
	if e.HasScope(ScopeAdminWrite) {
		t.Error("should NOT have admin:write scope")
	}
}

func TestHasScope_AdminGrantsReadWrite(t *testing.T) {
	e := &KeyEntry{RawKey: "sk-a", Scopes: []Scope{ScopeAdmin}}
	if !e.HasScope(ScopeAdminRead) {
		t.Error("admin scope should grant admin:read")
	}
	if !e.HasScope(ScopeAdminWrite) {
		t.Error("admin scope should grant admin:write")
	}
	if e.HasScope(ScopeResponses) {
		t.Error("admin scope should NOT grant responses")
	}
}

func TestHasScope_AdminReadWriteExplicit(t *testing.T) {
	e := &KeyEntry{RawKey: "sk-ar", Scopes: []Scope{ScopeAdminRead}}
	if !e.HasScope(ScopeAdminRead) {
		t.Error("should have admin:read")
	}
	if e.HasScope(ScopeAdminWrite) {
		t.Error("admin:read should NOT grant admin:write")
	}
}

// ---------------------------------------------------------------------------
// lookupKey tests
// ---------------------------------------------------------------------------

func TestLookupKey(t *testing.T) {
	entries := ParseAPIKeyEntries([]string{"sk-aaa", "sk-bbb:responses"})

	e := lookupKey(entries, "sk-aaa")
	if e == nil || e.RawKey != "sk-aaa" {
		t.Errorf("lookupKey(sk-aaa) = %v", e)
	}

	e = lookupKey(entries, "sk-bbb")
	if e == nil || e.RawKey != "sk-bbb" {
		t.Errorf("lookupKey(sk-bbb) = %v", e)
	}

	e = lookupKey(entries, "sk-ccc")
	if e != nil {
		t.Errorf("lookupKey(sk-ccc) should be nil, got %v", e)
	}
}

// ---------------------------------------------------------------------------
// RequiredScope tests
// ---------------------------------------------------------------------------

func TestRequiredScope_Responses(t *testing.T) {
	scope, ok := RequiredScope("POST", "/v1/responses")
	if !ok || scope != ScopeResponses {
		t.Errorf("POST /v1/responses → (%q, %v), want (responses, true)", scope, ok)
	}
}

func TestRequiredScope_Chat(t *testing.T) {
	scope, ok := RequiredScope("POST", "/api/chat/myagent")
	if !ok || scope != ScopeResponses {
		t.Errorf("POST /api/chat/myagent → (%q, %v), want (responses, true)", scope, ok)
	}
}

func TestRequiredScope_Notify(t *testing.T) {
	scope, ok := RequiredScope("GET", "/api/notify/myagent")
	if !ok || scope != ScopeResponses {
		t.Errorf("GET /api/notify/myagent → (%q, %v), want (responses, true)", scope, ok)
	}
}

func TestRequiredScope_SSE(t *testing.T) {
	scope, ok := RequiredScope("GET", "/sse/myagent")
	if !ok || scope != ScopeResponses {
		t.Errorf("GET /sse/myagent → (%q, %v), want (responses, true)", scope, ok)
	}
}

func TestRequiredScope_AdminRead(t *testing.T) {
	tests := []struct {
		method, path string
	}{
		{"GET", "/api/agents"},
		{"GET", "/api/agent/myagent"},
		{"GET", "/api/agent/myagent/config"},
		{"GET", "/api/agent/myagent/status"},
		{"GET", "/api/agent/myagent/observables"},
		{"GET", "/api/actions"},
		{"GET", "/api/skills"},
		{"GET", "/api/skills/myskill"},
		{"GET", "/api/collections"},
		{"GET", "/api/git-repos"},
		{"GET", "/settings/export/myagent"},
	}
	for _, tt := range tests {
		scope, ok := RequiredScope(tt.method, tt.path)
		if !ok || scope != ScopeAdminRead {
			t.Errorf("%s %s → (%q, %v), want (admin:read, true)", tt.method, tt.path, scope, ok)
		}
	}
}

func TestRequiredScope_AdminWrite(t *testing.T) {
	tests := []struct {
		method, path string
	}{
		{"POST", "/api/agent/create"},
		{"DELETE", "/api/agent/myagent"},
		{"PUT", "/api/agent/myagent/pause"},
		{"PUT", "/api/agent/myagent/start"},
		{"PUT", "/api/agent/myagent/config"},
		{"POST", "/api/agent/group/create"},
		{"POST", "/api/action/myaction/run"},
		{"POST", "/api/skills"},
		{"PUT", "/api/skills/myskill"},
		{"DELETE", "/api/skills/myskill"},
		{"POST", "/api/collections"},
		{"POST", "/api/git-repos"},
		{"DELETE", "/api/git-repos/1"},
		{"POST", "/settings/import"},
		{"DELETE", "/api/agent/myagent/observables"},
	}
	for _, tt := range tests {
		scope, ok := RequiredScope(tt.method, tt.path)
		if !ok || scope != ScopeAdminWrite {
			t.Errorf("%s %s → (%q, %v), want (admin:write, true)", tt.method, tt.path, scope, ok)
		}
	}
}

func TestRequiredScope_SkipRoutes(t *testing.T) {
	tests := []struct {
		method, path string
	}{
		{"GET", "/"},
		{"GET", "/login"},
		{"GET", "/app"},
		{"GET", "/app/"},
		{"GET", "/app/dashboard"},
		{"GET", "/public/css/style.css"},
	}
	for _, tt := range tests {
		_, ok := RequiredScope(tt.method, tt.path)
		if ok {
			t.Errorf("%s %s should skip scope checking, but got ok=true", tt.method, tt.path)
		}
	}
}

func TestRequiredScope_UnknownPath(t *testing.T) {
	// Unknown paths that don't match any prefix → no scope required
	_, ok := RequiredScope("GET", "/unknown/path")
	if ok {
		t.Error("unknown path should not require a scope")
	}
}

// ---------------------------------------------------------------------------
// Middleware integration tests
// ---------------------------------------------------------------------------

// newTestApp creates a Fiber app with keyauth + scope middleware for testing.
// The testHandler is mounted at all routes (catch-all) to verify that
// middleware allowed the request through.
func newTestApp(apiKeys []string, testHandler fiber.Handler) *fiber.App {
	app := fiber.New()

	if len(apiKeys) > 0 {
		kaConfig, err := GetKeyAuthConfig(apiKeys)
		if err != nil {
			panic(err)
		}

		// Install keyauth middleware
		app.Use(newKeyAuthMiddleware(kaConfig))
		// Install scope middleware
		app.Use(ScopeMiddleware(apiKeys))
	}

	// Catch-all handler to verify the request reached past middleware
	app.Use(testHandler)

	return app
}

// newKeyAuthMiddleware wraps the v2keyauth config into a Fiber middleware.
func newKeyAuthMiddleware(kaConfig *v2keyauth.Config) fiber.Handler {
	return func(c *fiber.Ctx) error {
		// Extract key
		key, err := kaConfig.CustomKeyLookup(c)
		if err != nil {
			if hErr := kaConfig.ErrorHandler(c, err); hErr != nil {
				// Error handler returned an unhandled error — send bare 401
				// to avoid Fiber's default 500.
				return c.SendStatus(fiber.StatusUnauthorized)
			}
			return nil
		}
		valid, err := kaConfig.Validator(c, key)
		if err == nil && valid {
			return c.Next()
		}
		if err != nil {
			if hErr := kaConfig.ErrorHandler(c, err); hErr != nil {
				return c.SendStatus(fiber.StatusUnauthorized)
			}
			return nil
		}
		return c.SendStatus(fiber.StatusUnauthorized)
	}
}

// okHandler is a simple handler that returns 200 OK with a JSON body.
func okHandler(c *fiber.Ctx) error {
	return c.JSON(fiber.Map{"status": "ok"})
}

func doRequest(app *fiber.App, method, path, apiKey string) *http.Response {
	req := httptest.NewRequest(method, path, nil)
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	resp, err := app.Test(req, -1)
	if err != nil {
		panic(err)
	}
	return resp
}

func doRequestWithHeader(app *fiber.App, method, path, headerName, headerValue string) *http.Response {
	req := httptest.NewRequest(method, path, nil)
	if headerName != "" {
		req.Header.Set(headerName, headerValue)
	}
	resp, err := app.Test(req, -1)
	if err != nil {
		panic(err)
	}
	return resp
}

func doRequestWithCookie(app *fiber.App, method, path, cookieValue string) *http.Response {
	req := httptest.NewRequest(method, path, nil)
	req.AddCookie(&http.Cookie{Name: "token", Value: cookieValue})
	resp, err := app.Test(req, -1)
	if err != nil {
		panic(err)
	}
	return resp
}

func readBody(t *testing.T, resp *http.Response) string {
	t.Helper()
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("failed to read body: %v", err)
	}
	return string(body)
}

// --- Integration tests ---

func TestMiddleware_NoKeys_AcceptsAll(t *testing.T) {
	app := newTestApp(nil, okHandler)
	resp := doRequest(app, "GET", "/api/agents", "")
	if resp.StatusCode != 200 {
		t.Errorf("expected 200, got %d", resp.StatusCode)
	}
}

func TestMiddleware_FullAccessKey(t *testing.T) {
	keys := []string{"sk-full-access"}
	app := newTestApp(keys, okHandler)

	// Should work on any route
	for _, path := range []string{"/v1/responses", "/api/agents", "/api/agent/create"} {
		method := "GET"
		if strings.Contains(path, "create") {
			method = "POST"
		}
		resp := doRequest(app, method, path, "sk-full-access")
		body := readBody(t, resp)
		if resp.StatusCode != 200 {
			t.Errorf("%s %s with full-access key: expected 200, got %d, body=%s", method, path, resp.StatusCode, body)
		}
	}
}

func TestMiddleware_InvalidKey(t *testing.T) {
	keys := []string{"sk-valid"}
	app := newTestApp(keys, okHandler)

	resp := doRequest(app, "GET", "/api/agents", "sk-invalid")
	body := readBody(t, resp)
	if resp.StatusCode != 401 {
		t.Errorf("expected 401, got %d", resp.StatusCode)
	}
	// Key must NOT appear in the response body
	if strings.Contains(body, "sk-invalid") {
		t.Errorf("401 response body contains the key: %s", body)
	}
	if strings.Contains(body, "sk-valid") {
		t.Errorf("401 response body contains a valid key: %s", body)
	}
}

func TestMiddleware_MissingKey(t *testing.T) {
	keys := []string{"sk-valid"}
	app := newTestApp(keys, okHandler)

	resp := doRequest(app, "GET", "/api/agents", "")
	body := readBody(t, resp)
	if resp.StatusCode != 401 {
		t.Errorf("expected 401, got %d", resp.StatusCode)
	}
	if strings.Contains(body, "sk-valid") {
		t.Errorf("401 response body contains a valid key: %s", body)
	}
}

func TestMiddleware_ScopedKey_ResponsesOnly(t *testing.T) {
	keys := []string{"sk-resp:responses"}
	app := newTestApp(keys, okHandler)

	// /v1/responses should work
	resp := doRequest(app, "POST", "/v1/responses", "sk-resp")
	body := readBody(t, resp)
	if resp.StatusCode != 200 {
		t.Errorf("POST /v1/responses: expected 200, got %d, body=%s", resp.StatusCode, body)
	}

	// /api/chat/myagent should work
	resp = doRequest(app, "POST", "/api/chat/myagent", "sk-resp")
	body = readBody(t, resp)
	if resp.StatusCode != 200 {
		t.Errorf("POST /api/chat/myagent: expected 200, got %d, body=%s", resp.StatusCode, body)
	}

	// GET /api/agents should be forbidden (admin:read)
	resp = doRequest(app, "GET", "/api/agents", "sk-resp")
	body = readBody(t, resp)
	if resp.StatusCode != 403 {
		t.Errorf("GET /api/agents: expected 403, got %d, body=%s", resp.StatusCode, body)
	}
	assertKeyNotInResponse(t, body, "sk-resp")

	// POST /api/agent/create should be forbidden (admin:write)
	resp = doRequest(app, "POST", "/api/agent/create", "sk-resp")
	body = readBody(t, resp)
	if resp.StatusCode != 403 {
		t.Errorf("POST /api/agent/create: expected 403, got %d, body=%s", resp.StatusCode, body)
	}
	assertKeyNotInResponse(t, body, "sk-resp")
}

func TestMiddleware_ScopedKey_AdminRead(t *testing.T) {
	keys := []string{"sk-reader:admin:read"}
	app := newTestApp(keys, okHandler)

	// GET /api/agents should work
	resp := doRequest(app, "GET", "/api/agents", "sk-reader")
	if resp.StatusCode != 200 {
		t.Errorf("GET /api/agents: expected 200, got %d", resp.StatusCode)
	}

	// GET /api/agent/myagent should work
	resp = doRequest(app, "GET", "/api/agent/myagent", "sk-reader")
	if resp.StatusCode != 200 {
		t.Errorf("GET /api/agent/myagent: expected 200, got %d", resp.StatusCode)
	}

	// POST /api/agent/create should be forbidden
	resp = doRequest(app, "POST", "/api/agent/create", "sk-reader")
	body := readBody(t, resp)
	if resp.StatusCode != 403 {
		t.Errorf("POST /api/agent/create: expected 403, got %d", resp.StatusCode)
	}
	assertKeyNotInResponse(t, body, "sk-reader")

	// POST /v1/responses should be forbidden
	resp = doRequest(app, "POST", "/v1/responses", "sk-reader")
	body = readBody(t, resp)
	if resp.StatusCode != 403 {
		t.Errorf("POST /v1/responses: expected 403, got %d", resp.StatusCode)
	}
	assertKeyNotInResponse(t, body, "sk-reader")
}

func TestMiddleware_ScopedKey_AdminWrite(t *testing.T) {
	keys := []string{"sk-writer:admin:write"}
	app := newTestApp(keys, okHandler)

	// POST /api/agent/create should work
	resp := doRequest(app, "POST", "/api/agent/create", "sk-writer")
	if resp.StatusCode != 200 {
		t.Errorf("POST /api/agent/create: expected 200, got %d", resp.StatusCode)
	}

	// DELETE /api/agent/myagent should work
	resp = doRequest(app, "DELETE", "/api/agent/myagent", "sk-writer")
	if resp.StatusCode != 200 {
		t.Errorf("DELETE /api/agent/myagent: expected 200, got %d", resp.StatusCode)
	}

	// GET /api/agents should be forbidden (admin:read)
	resp = doRequest(app, "GET", "/api/agents", "sk-writer")
	body := readBody(t, resp)
	if resp.StatusCode != 403 {
		t.Errorf("GET /api/agents: expected 403, got %d", resp.StatusCode)
	}
	assertKeyNotInResponse(t, body, "sk-writer")
}

func TestMiddleware_ScopedKey_AdminShorthand(t *testing.T) {
	keys := []string{"sk-admin:admin"}
	app := newTestApp(keys, okHandler)

	// Both read and write admin should work
	resp := doRequest(app, "GET", "/api/agents", "sk-admin")
	if resp.StatusCode != 200 {
		t.Errorf("GET /api/agents: expected 200, got %d", resp.StatusCode)
	}

	resp = doRequest(app, "POST", "/api/agent/create", "sk-admin")
	if resp.StatusCode != 200 {
		t.Errorf("POST /api/agent/create: expected 200, got %d", resp.StatusCode)
	}

	// /v1/responses should be forbidden
	resp = doRequest(app, "POST", "/v1/responses", "sk-admin")
	body := readBody(t, resp)
	if resp.StatusCode != 403 {
		t.Errorf("POST /v1/responses: expected 403, got %d", resp.StatusCode)
	}
	assertKeyNotInResponse(t, body, "sk-admin")
}

func TestMiddleware_MultipleKeys_DifferentScopes(t *testing.T) {
	keys := []string{
		"sk-full",
		"sk-resp:responses",
		"sk-reader:admin:read",
	}
	app := newTestApp(keys, okHandler)

	// Full-access key works everywhere
	resp := doRequest(app, "GET", "/api/agents", "sk-full")
	if resp.StatusCode != 200 {
		t.Errorf("sk-full GET /api/agents: expected 200, got %d", resp.StatusCode)
	}
	resp = doRequest(app, "POST", "/v1/responses", "sk-full")
	if resp.StatusCode != 200 {
		t.Errorf("sk-full POST /v1/responses: expected 200, got %d", resp.StatusCode)
	}

	// Responses-only key
	resp = doRequest(app, "POST", "/v1/responses", "sk-resp")
	if resp.StatusCode != 200 {
		t.Errorf("sk-resp POST /v1/responses: expected 200, got %d", resp.StatusCode)
	}
	resp = doRequest(app, "GET", "/api/agents", "sk-resp")
	if resp.StatusCode != 403 {
		t.Errorf("sk-resp GET /api/agents: expected 403, got %d", resp.StatusCode)
	}

	// Reader key
	resp = doRequest(app, "GET", "/api/agents", "sk-reader")
	if resp.StatusCode != 200 {
		t.Errorf("sk-reader GET /api/agents: expected 200, got %d", resp.StatusCode)
	}
	resp = doRequest(app, "POST", "/v1/responses", "sk-reader")
	if resp.StatusCode != 403 {
		t.Errorf("sk-reader POST /v1/responses: expected 403, got %d", resp.StatusCode)
	}
}

func TestMiddleware_CookieAuth(t *testing.T) {
	keys := []string{"sk-cookie:responses"}
	app := newTestApp(keys, okHandler)

	// Cookie auth should work
	resp := doRequestWithCookie(app, "POST", "/v1/responses", "sk-cookie")
	if resp.StatusCode != 200 {
		t.Errorf("cookie auth POST /v1/responses: expected 200, got %d", resp.StatusCode)
	}

	// Cookie with wrong scope
	resp = doRequestWithCookie(app, "GET", "/api/agents", "sk-cookie")
	if resp.StatusCode != 403 {
		t.Errorf("cookie auth GET /api/agents: expected 403, got %d", resp.StatusCode)
	}

	// Invalid cookie
	resp = doRequestWithCookie(app, "GET", "/api/agents", "sk-invalid")
	body := readBody(t, resp)
	if resp.StatusCode != 401 {
		t.Errorf("invalid cookie GET /api/agents: expected 401, got %d", resp.StatusCode)
	}
	assertKeyNotInResponse(t, body, "sk-invalid")
	assertKeyNotInResponse(t, body, "sk-cookie")
}

func TestMiddleware_XAPIKeyHeader(t *testing.T) {
	keys := []string{"sk-xheader:responses"}
	app := newTestApp(keys, okHandler)

	// x-api-key header (with Bearer prefix, as v2keyauth expects)
	resp := doRequestWithHeader(app, "POST", "/v1/responses", "x-api-key", "Bearer sk-xheader")
	if resp.StatusCode != 200 {
		t.Errorf("x-api-key header: expected 200, got %d", resp.StatusCode)
	}

	// x-api-key header with wrong scope
	resp = doRequestWithHeader(app, "GET", "/api/agents", "x-api-key", "Bearer sk-xheader")
	if resp.StatusCode != 403 {
		t.Errorf("x-api-key header wrong scope: expected 403, got %d", resp.StatusCode)
	}
}

func TestMiddleware_StaticRoutesBypassScope(t *testing.T) {
	keys := []string{"sk-resp:responses"}
	app := newTestApp(keys, okHandler)

	// Static/UI routes should bypass scope checking even for scoped keys
	for _, path := range []string{"/", "/app", "/app/dashboard"} {
		resp := doRequest(app, "GET", path, "sk-resp")
		// These should pass through (200) because they skip scope checking
		// and the key is valid for auth
		if resp.StatusCode != 200 {
			t.Errorf("GET %s with responses key: expected 200, got %d", path, resp.StatusCode)
		}
	}
}

// ---------------------------------------------------------------------------
// Key-leak prevention tests
// ---------------------------------------------------------------------------

func TestKeyLeak_InvalidKeyNotInResponse(t *testing.T) {
	keys := []string{"sk-super-secret-key-12345"}
	app := newTestApp(keys, okHandler)

	// Try with a completely wrong key
	resp := doRequest(app, "GET", "/api/agents", "sk-totally-wrong-key")
	body := readBody(t, resp)

	if resp.StatusCode != 401 {
		t.Errorf("expected 401, got %d", resp.StatusCode)
	}

	// Neither the invalid key nor any valid key should appear
	assertKeyNotInResponse(t, body, "sk-totally-wrong-key")
	assertKeyNotInResponse(t, body, "sk-super-secret-key-12345")
}

func TestKeyLeak_ForbiddenResponseNoKey(t *testing.T) {
	keys := []string{"sk-secret-resp:responses"}
	app := newTestApp(keys, okHandler)

	resp := doRequest(app, "GET", "/api/agents", "sk-secret-resp")
	body := readBody(t, resp)

	if resp.StatusCode != 403 {
		t.Errorf("expected 403, got %d", resp.StatusCode)
	}

	assertKeyNotInResponse(t, body, "sk-secret-resp")

	// Also verify no scope names are leaked
	for _, s := range []string{"responses", "admin:read", "admin:write"} {
		if strings.Contains(body, s) {
			t.Errorf("403 response body contains scope name %q: %s", s, body)
		}
	}
}

func TestKeyLeak_ValidKeyNotInErrorResponse(t *testing.T) {
	keys := []string{"sk-secret-full"}
	app := newTestApp(keys, okHandler)

	// Try with a key that has a typo
	resp := doRequest(app, "GET", "/api/agents", "sk-secret-ful") // typo
	body := readBody(t, resp)

	if resp.StatusCode != 401 {
		t.Errorf("expected 401, got %d", resp.StatusCode)
	}

	// The valid key should never appear even as a substring
	assertKeyNotInResponse(t, body, "sk-secret-full")
	assertKeyNotInResponse(t, body, "sk-secret-ful")
}

func TestKeyLeak_NoKeyInWWWAuthenticateHeader(t *testing.T) {
	keys := []string{"sk-secret-key"}
	app := newTestApp(keys, okHandler)

	resp := doRequest(app, "GET", "/api/agents", "wrong-key")
	if resp.StatusCode != 401 {
		t.Errorf("expected 401, got %d", resp.StatusCode)
	}

	wwwAuth := resp.Header.Get("WWW-Authenticate")
	if wwwAuth != "Bearer" {
		t.Errorf("WWW-Authenticate header = %q, want %q", wwwAuth, "Bearer")
	}
	assertKeyNotInResponse(t, wwwAuth, "sk-secret-key")
	assertKeyNotInResponse(t, wwwAuth, "wrong-key")
}

func TestKeyLeak_403BodyIsGeneric(t *testing.T) {
	keys := []string{"sk-resp:responses"}
	app := newTestApp(keys, okHandler)

	resp := doRequest(app, "POST", "/api/agent/create", "sk-resp")
	body := readBody(t, resp)

	if resp.StatusCode != 403 {
		t.Errorf("expected 403, got %d", resp.StatusCode)
	}

	// Parse the JSON body
	var result map[string]interface{}
	if err := json.Unmarshal([]byte(body), &result); err != nil {
		t.Fatalf("failed to parse 403 body: %v", err)
	}

	errMsg, _ := result["error"].(string)
	if errMsg == "" {
		t.Error("expected 'error' field in 403 response")
	}

	// Verify the error message is generic
	if !strings.Contains(errMsg, "Forbidden") && !strings.Contains(errMsg, "insufficient") {
		t.Errorf("403 error message should be generic, got: %q", errMsg)
	}

	// Key must not be in the message
	assertKeyNotInResponse(t, errMsg, "sk-resp")
}

// ---------------------------------------------------------------------------
// Backward compatibility tests
// ---------------------------------------------------------------------------

func TestBackwardCompat_PlainKeysWorkAsBefore(t *testing.T) {
	// Old-style config: just plain keys, no scopes.
	keys := []string{"key1", "key2", "key3"}
	app := newTestApp(keys, okHandler)

	// Every key should have full access
	for _, key := range keys {
		for _, path := range []string{"/v1/responses", "/api/agents", "/api/skills"} {
			method := "GET"
			if path == "/v1/responses" {
				method = "POST"
			}
			resp := doRequest(app, method, path, key)
			if resp.StatusCode != 200 {
				t.Errorf("key %q, %s %s: expected 200, got %d", key, method, path, resp.StatusCode)
			}
		}
	}
}

func TestBackwardCompat_EmptyKeysNoAuth(t *testing.T) {
	// No keys configured → no auth required
	app := newTestApp([]string{}, okHandler)

	resp := doRequest(app, "GET", "/api/agents", "")
	if resp.StatusCode != 200 {
		t.Errorf("no keys: expected 200, got %d", resp.StatusCode)
	}

	resp = doRequest(app, "POST", "/v1/responses", "")
	if resp.StatusCode != 200 {
		t.Errorf("no keys: expected 200, got %d", resp.StatusCode)
	}
}

func TestBackwardCompat_KeyWithColonNotAScope(t *testing.T) {
	// A key that happens to contain a colon but the suffix isn't a valid scope
	// should be treated as a plain full-access key.
	keys := []string{"sk-key:with:colons"}
	app := newTestApp(keys, okHandler)

	resp := doRequest(app, "GET", "/api/agents", "sk-key:with:colons")
	if resp.StatusCode != 200 {
		t.Errorf("key with colons: expected 200, got %d", resp.StatusCode)
	}

	resp = doRequest(app, "POST", "/v1/responses", "sk-key:with:colons")
	if resp.StatusCode != 200 {
		t.Errorf("key with colons: expected 200, got %d", resp.StatusCode)
	}
}

// ---------------------------------------------------------------------------
// Edge case tests
// ---------------------------------------------------------------------------

func TestMiddleware_MixedPlainAndScoped(t *testing.T) {
	keys := []string{
		"sk-plain",           // backward compat full access
		"sk-scoped:responses", // scoped
	}
	app := newTestApp(keys, okHandler)

	// Plain key has full access
	resp := doRequest(app, "GET", "/api/agents", "sk-plain")
	if resp.StatusCode != 200 {
		t.Errorf("plain key GET /api/agents: expected 200, got %d", resp.StatusCode)
	}

	// Scoped key is restricted
	resp = doRequest(app, "POST", "/v1/responses", "sk-scoped")
	if resp.StatusCode != 200 {
		t.Errorf("scoped key POST /v1/responses: expected 200, got %d", resp.StatusCode)
	}
	resp = doRequest(app, "GET", "/api/agents", "sk-scoped")
	if resp.StatusCode != 403 {
		t.Errorf("scoped key GET /api/agents: expected 403, got %d", resp.StatusCode)
	}
}

func TestMiddleware_PostBody_NotLeaked(t *testing.T) {
	// Ensure request body content doesn't end up in error responses
	keys := []string{"sk-resp:responses"}
	app := fiber.New()

	kaConfig, _ := GetKeyAuthConfig(keys)
	app.Use(newKeyAuthMiddleware(kaConfig))
	app.Use(ScopeMiddleware(keys))
	app.Post("/api/agent/create", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{"status": "ok"})
	})

	body := bytes.NewBufferString(`{"name":"secret-agent","system_prompt":"you are secret"}`)
	req := httptest.NewRequest("POST", "/api/agent/create", body)
	req.Header.Set("Authorization", "Bearer sk-resp")
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatal(err)
	}
	respBody := readBody(t, resp)

	if resp.StatusCode != 403 {
		t.Errorf("expected 403, got %d", resp.StatusCode)
	}
	assertKeyNotInResponse(t, respBody, "sk-resp")
	if strings.Contains(respBody, "secret-agent") {
		t.Errorf("403 response leaked request body: %s", respBody)
	}
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// assertKeyNotInResponse verifies the key does not appear anywhere in the response body.
func assertKeyNotInResponse(t *testing.T, body, key string) {
	t.Helper()
	if strings.Contains(body, key) {
		t.Errorf("SECURITY: key %q found in response body: %s", key, body)
	}
}
