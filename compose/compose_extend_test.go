// Copyright © 2025 Ory Corp
// SPDX-License-Identifier: Apache-2.0

package compose_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ory/fosite"
	"github.com/ory/fosite/compose"
	"github.com/ory/fosite/handler/oauth2"
	"github.com/ory/fosite/handler/openid"
	"github.com/ory/fosite/handler/par"
	"github.com/ory/fosite/handler/pkce"
	"github.com/ory/fosite/storage"
)

// codeObserver is a custom authorize endpoint handler used by the tests. It reads
// the authorization code from the shared responder, so it must run *after* the
// authorize code handler. It declares that dependency via
// AuthorizeHandlerOrderingProvider so a wrong placement is detected at
// composition time.
type codeObserver struct {
	ran      bool
	seenCode string
}

var (
	_ fosite.AuthorizeEndpointHandler          = (*codeObserver)(nil)
	_ compose.AuthorizeHandlerOrderingProvider = (*codeObserver)(nil)
)

func (o *codeObserver) HandleAuthorizeEndpointRequest(_ context.Context, _ fosite.AuthorizeRequester, resp fosite.AuthorizeResponder) error {
	o.ran = true
	o.seenCode = resp.GetCode()
	return nil
}

func (o *codeObserver) AuthorizeEndpointHandlersBefore() []fosite.AuthorizeEndpointHandler {
	return []fosite.AuthorizeEndpointHandler{&oauth2.AuthorizeExplicitGrantHandler{}}
}

func authorizeTypes(list fosite.AuthorizeEndpointHandlers) []string {
	out := make([]string, len(list))
	for i, h := range list {
		out[i] = compose.HandlerTypeName(h)
	}
	return out
}

func TestValidateHandlerOrder_BuiltinDependencies(t *testing.T) {
	codeHandler := &oauth2.AuthorizeExplicitGrantHandler{}
	pkceHandler := &pkce.Handler{}
	oidcHandler := &openid.OpenIDConnectExplicitHandler{}

	t.Run("correct order passes", func(t *testing.T) {
		cfg := new(fosite.Config)
		cfg.AuthorizeEndpointHandlers = fosite.AuthorizeEndpointHandlers{codeHandler, pkceHandler, oidcHandler}
		require.NoError(t, compose.ValidateHandlerOrder(cfg))
	})

	t.Run("PKCE before authorize code is rejected", func(t *testing.T) {
		cfg := new(fosite.Config)
		cfg.AuthorizeEndpointHandlers = fosite.AuthorizeEndpointHandlers{pkceHandler, codeHandler}

		err := compose.ValidateHandlerOrder(cfg)
		require.Error(t, err)

		var orderErr *compose.HandlerOrderError
		require.ErrorAs(t, err, &orderErr)
		assert.Equal(t, "authorize endpoint", orderErr.List)
		assert.Equal(t, "*oauth2.AuthorizeExplicitGrantHandler", compose.HandlerTypeName(codeHandler))
		assert.Contains(t, orderErr.Error(), "*oauth2.AuthorizeExplicitGrantHandler must be registered before *pkce.Handler")
	})

	t.Run("OIDC explicit before authorize code is rejected", func(t *testing.T) {
		cfg := new(fosite.Config)
		cfg.AuthorizeEndpointHandlers = fosite.AuthorizeEndpointHandlers{oidcHandler, codeHandler}

		err := compose.ValidateHandlerOrder(cfg)
		require.Error(t, err)
		var orderErr *compose.HandlerOrderError
		require.ErrorAs(t, err, &orderErr)
		assert.Contains(t, orderErr.Error(), "*openid.OpenIDConnectExplicitHandler")
	})

	t.Run("built-in rule is conditional on the authorize code handler being present", func(t *testing.T) {
		// A deployment may use a custom code-issuing handler instead of the
		// built-in one, so a built-in rule must not fire when the earlier handler
		// is absent.
		cfg := new(fosite.Config)
		cfg.AuthorizeEndpointHandlers = fosite.AuthorizeEndpointHandlers{pkceHandler}
		require.NoError(t, compose.ValidateHandlerOrder(cfg))
	})
}

func TestInsertAuthorizeEndpointHandler(t *testing.T) {
	newConfig := func() *fosite.Config {
		cfg := new(fosite.Config)
		cfg.AuthorizeEndpointHandlers = fosite.AuthorizeEndpointHandlers{
			&oauth2.AuthorizeExplicitGrantHandler{},
			&pkce.Handler{},
		}
		return cfg
	}

	t.Run("inserts after an anchor without disturbing the defaults", func(t *testing.T) {
		cfg := newConfig()
		require.NoError(t, compose.InsertAuthorizeEndpointHandler(cfg, &codeObserver{}, compose.PositionAfter, &oauth2.AuthorizeExplicitGrantHandler{}))
		assert.Equal(t, []string{
			"*oauth2.AuthorizeExplicitGrantHandler",
			"*compose_test.codeObserver",
			"*pkce.Handler",
		}, authorizeTypes(cfg.AuthorizeEndpointHandlers))
	})

	t.Run("inserts before an anchor", func(t *testing.T) {
		cfg := newConfig()
		require.NoError(t, compose.InsertAuthorizeEndpointHandler(cfg, &codeObserver{}, compose.PositionBefore, &pkce.Handler{}))
		assert.Equal(t, []string{
			"*oauth2.AuthorizeExplicitGrantHandler",
			"*compose_test.codeObserver",
			"*pkce.Handler",
		}, authorizeTypes(cfg.AuthorizeEndpointHandlers))
	})

	t.Run("PositionStart and PositionEnd ignore the anchor", func(t *testing.T) {
		cfg := newConfig()
		require.NoError(t, compose.InsertAuthorizeEndpointHandler(cfg, &codeObserver{}, compose.PositionStart, nil))
		assert.Equal(t, "*compose_test.codeObserver", authorizeTypes(cfg.AuthorizeEndpointHandlers)[0])

		cfg = newConfig()
		require.NoError(t, compose.InsertAuthorizeEndpointHandler(cfg, &codeObserver{}, compose.PositionEnd, nil))
		last := authorizeTypes(cfg.AuthorizeEndpointHandlers)
		assert.Equal(t, "*compose_test.codeObserver", last[len(last)-1])
	})

	t.Run("rejects duplicate handler types", func(t *testing.T) {
		cfg := newConfig()
		err := compose.InsertAuthorizeEndpointHandler(cfg, &pkce.Handler{}, compose.PositionEnd, nil)
		require.ErrorIs(t, err, compose.ErrDuplicateHandler)
	})

	t.Run("rejects a missing anchor", func(t *testing.T) {
		cfg := newConfig()
		err := compose.InsertAuthorizeEndpointHandler(cfg, &codeObserver{}, compose.PositionAfter, &openid.OpenIDConnectExplicitHandler{})
		require.ErrorIs(t, err, compose.ErrAnchorNotFound)
	})
}

// TestComposeCrossHandler exercises a real authorize request flowing through three
// cooperating handlers - the built-in authorize code handler, a custom handler
// inserted right after it, and the built-in PKCE handler - and proves both that
// the ordering works at runtime and that a wrong ordering is caught at
// composition time.
func TestComposeCrossHandler(t *testing.T) {
	ctx := context.Background()

	newProvider := func() (*fosite.Config, *oauth2.HMACSHAStrategy, *storage.MemoryStore) {
		config := &fosite.Config{
			GlobalSecret: []byte("super-secret-that-is-at-least-32-bytes-long"),
		}
		strategy := compose.NewOAuth2HMACStrategy(config)
		store := storage.NewMemoryStore()
		// Default composition: authorize code first, PKCE after it.
		compose.Compose(config, store, strategy,
			compose.OAuth2AuthorizeExplicitFactory,
			compose.OAuth2PKCEFactory,
		)
		return config, strategy, store
	}

	verifier := "this-is-a-sufficiently-long-pkce-code-verifier-0123456789"
	challengeBytes := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(challengeBytes[:])

	newAuthorizeRequest := func() *fosite.AuthorizeRequest {
		redirect, _ := url.Parse("https://example.com/callback")
		ar := fosite.NewAuthorizeRequest()
		ar.ResponseTypes = fosite.Arguments{"code"}
		ar.RedirectURI = redirect
		ar.State = "some-random-state-value-1234"
		ar.Client = &fosite.DefaultClient{
			ID:            "test-client",
			RedirectURIs:  []string{"https://example.com/callback"},
			ResponseTypes: []string{"code"},
			Scopes:        []string{"foo"},
		}
		ar.RequestedScope = fosite.Arguments{"foo"}
		ar.GrantedScope = fosite.Arguments{"foo"}
		ar.Form = url.Values{
			"redirect_uri":          {"https://example.com/callback"},
			"code_challenge":        {challenge},
			"code_challenge_method": {"S256"},
		}
		return ar
	}

	t.Run("custom handler inserted after the code handler observes the issued code", func(t *testing.T) {
		config, strategy, store := newProvider()

		observer := &codeObserver{}
		require.NoError(t, compose.InsertAuthorizeEndpointHandler(config, observer, compose.PositionAfter, &oauth2.AuthorizeExplicitGrantHandler{}))

		// The ordering must be reported as safe before serving any traffic.
		require.NoError(t, compose.ValidateHandlerOrder(config))

		provider := fosite.NewOAuth2Provider(store, config)

		ar := newAuthorizeRequest()
		resp, err := provider.NewAuthorizeResponse(ctx, ar, &fosite.DefaultSession{})
		require.NoError(t, err)

		code := resp.GetParameters().Get("code")
		require.NotEmpty(t, code, "authorize code handler must have issued a code")

		// Cross-handler assertion 1: the custom handler ran *after* the code
		// handler, so it saw the issued code.
		assert.True(t, observer.ran, "custom handler should have run")
		assert.Equal(t, code, observer.seenCode, "custom handler should observe the code issued earlier in the chain")

		// Cross-handler assertion 2: the PKCE handler also ran after the code
		// handler and bound the challenge to the issued code.
		signature := strategy.AuthorizeCodeSignature(ctx, code)
		_, err = store.GetPKCERequestSession(ctx, signature, &fosite.DefaultSession{})
		require.NoError(t, err, "PKCE session must be stored against the issued code")
	})

	t.Run("wrong order is detected at composition time, not at runtime", func(t *testing.T) {
		config, _, _ := newProvider()

		// Placing the code-dependent custom handler *before* the code handler is
		// the classic foot-gun. The insertion itself succeeds...
		observer := &codeObserver{}
		require.NoError(t, compose.InsertAuthorizeEndpointHandler(config, observer, compose.PositionBefore, &oauth2.AuthorizeExplicitGrantHandler{}))

		// ...but validation catches it before any request is served.
		err := compose.ValidateHandlerOrder(config)
		require.Error(t, err)

		var orderErr *compose.HandlerOrderError
		require.ErrorAs(t, err, &orderErr)
		assert.Equal(t, "*compose_test.codeObserver", compose.HandlerTypeName(observer))
		assert.Contains(t, orderErr.Error(), "must be registered before *compose_test.codeObserver")
	})
}

// TestComposeAndValidate_PARFlowProtected verifies that PAR can be composed
// alongside the authorize code and PKCE handlers and that the authorize endpoint
// ordering - which the PAR completion flow replays through - is validated.
func TestComposeAndValidate_PARFlowProtected(t *testing.T) {
	config := &fosite.Config{
		GlobalSecret: []byte("super-secret-that-is-at-least-32-bytes-long"),
	}
	strategy := compose.NewOAuth2HMACStrategy(config)
	store := storage.NewMemoryStore()

	_, err := compose.ComposeAndValidate(config, store, strategy,
		compose.OAuth2AuthorizeExplicitFactory,
		compose.OAuth2PKCEFactory,
		compose.PushedAuthorizeHandlerFactory,
	)
	require.NoError(t, err)

	// Sanity check that PAR really is registered and that the authorize list is
	// what guards PKCE for the PAR replay.
	require.Len(t, config.PushedAuthorizeEndpointHandlers, 1)
	assert.Equal(t, "*par.PushedAuthorizeHandler", compose.HandlerTypeName(config.PushedAuthorizeEndpointHandlers[0]))

	// If the authorize list is corrupted into an unsafe order, validation fails -
	// protecting both the direct authorize flow and the PAR replay.
	config.AuthorizeEndpointHandlers = fosite.AuthorizeEndpointHandlers{
		&pkce.Handler{},
		&oauth2.AuthorizeExplicitGrantHandler{},
	}
	require.Error(t, compose.ValidateHandlerOrder(config))

	// Keep the par import meaningful even if the package layout changes.
	_ = par.PushedAuthorizeHandler{}
}
