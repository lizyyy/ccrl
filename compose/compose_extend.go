// Copyright © 2025 Ory Corp
// SPDX-License-Identifier: Apache-2.0

package compose

import (
	"errors"
	"fmt"
	"reflect"

	"github.com/ory/fosite"
	"github.com/ory/fosite/handler/oauth2"
	"github.com/ory/fosite/handler/openid"
	"github.com/ory/fosite/handler/pkce"
)

// The handlers registered with Compose run sequentially and mutate a shared
// requester/responder. Their order therefore matters: a handler that reads a
// value (such as the issued authorization code) must run after the handler that
// produces it. Today such mistakes only surface at runtime, when a request
// finally reaches the endpoint (for example the PKCE handler returns
// "The PKCE handler must be loaded after the authorize code handler.").
//
// This file adds a compose-layer mechanism to (1) insert custom authorize/token
// handlers at a controlled position relative to the built-in handlers without
// rebuilding the default composition, and (2) validate the resulting ordering at
// composition time so that an unsafe configuration fails fast instead of at
// request time.

// HandlerPosition describes where a handler is inserted relative to an anchor
// handler within an ordered handler list.
type HandlerPosition int

const (
	// PositionBefore inserts the handler immediately before the anchor handler.
	PositionBefore HandlerPosition = iota
	// PositionAfter inserts the handler immediately after the anchor handler.
	PositionAfter
	// PositionStart inserts the handler at the beginning of the list. The anchor
	// is ignored.
	PositionStart
	// PositionEnd appends the handler at the end of the list. The anchor is
	// ignored. This matches the behaviour of plain Compose.
	PositionEnd
)

// ErrAnchorNotFound is returned by the insertion helpers when the requested
// anchor handler is not present in the target handler list.
var ErrAnchorNotFound = errors.New("compose: insertion anchor handler was not found in the handler list")

// ErrDuplicateHandler is returned by the insertion helpers when a handler whose
// concrete type is already registered would be inserted. This mirrors the
// duplicate handling of fosite's *EndpointHandlers.Append.
var ErrDuplicateHandler = errors.New("compose: a handler of the same type is already registered")

// HandlerOrderError describes an ordering-dependency violation discovered while
// validating a composed set of handlers. It is returned by ValidateHandlerOrder
// and ComposeAndValidate so that a misconfiguration is reported at composition
// time instead of failing later at runtime when a request reaches the endpoint.
type HandlerOrderError struct {
	// List is a human-readable name of the handler list in which the violation
	// occurred, for example "authorize endpoint".
	List string
	// Earlier is the handler type that must be registered before Later.
	Earlier reflect.Type
	// Later is the handler type that must be registered after Earlier.
	Later reflect.Type
	// Reason explains why the ordering matters.
	Reason string
	// MissingEarlier is true when Later is registered but Earlier is missing
	// entirely (rather than merely being in the wrong position). This only
	// happens for ordering requirements explicitly declared by a handler.
	MissingEarlier bool
}

func (e *HandlerOrderError) Error() string {
	if e.MissingEarlier {
		return fmt.Sprintf(
			"compose: %s handler ordering is unsafe: %s requires %s to be registered before it, but %s is missing (%s)",
			e.List, typeName(e.Later), typeName(e.Earlier), typeName(e.Earlier), e.Reason,
		)
	}
	return fmt.Sprintf(
		"compose: %s handler ordering is unsafe: %s must be registered before %s (%s)",
		e.List, typeName(e.Earlier), typeName(e.Later), e.Reason,
	)
}

// AuthorizeHandlerOrderingProvider is an optional interface that a custom
// fosite.AuthorizeEndpointHandler may implement to declare which other authorize
// endpoint handlers must be registered before it. When the handler is part of a
// list validated by ValidateHandlerOrder, the declared ordering is enforced and a
// *HandlerOrderError is reported if it is violated - turning a latent runtime
// failure into a composition-time error.
//
// Unlike the built-in rules, a declared dependency is strict: if a required
// handler is not registered at all, that is reported as an error too.
type AuthorizeHandlerOrderingProvider interface {
	// AuthorizeEndpointHandlersBefore returns example values of the handler types
	// that must appear before this handler in the authorize endpoint list. Only
	// the dynamic type of each value is used; the values are never invoked.
	AuthorizeEndpointHandlersBefore() []fosite.AuthorizeEndpointHandler
}

// TokenHandlerOrderingProvider is the token endpoint equivalent of
// AuthorizeHandlerOrderingProvider.
type TokenHandlerOrderingProvider interface {
	// TokenEndpointHandlersBefore returns example values of the handler types that
	// must appear before this handler in the token endpoint list. Only the dynamic
	// type of each value is used; the values are never invoked.
	TokenEndpointHandlersBefore() []fosite.TokenEndpointHandler
}

// InsertAuthorizeEndpointHandler inserts handler into the config's authorize
// endpoint handler list at position relative to anchor (matched by dynamic type).
// For PositionStart and PositionEnd the anchor is ignored and may be nil.
//
// It returns ErrDuplicateHandler if a handler of the same concrete type is
// already registered, or ErrAnchorNotFound if the anchor type is not present.
// The default composition is left intact; only the requested handler is added.
//
// Call ValidateHandlerOrder afterwards (or use ComposeAndValidate) to verify that
// the resulting ordering is safe.
func InsertAuthorizeEndpointHandler(config *fosite.Config, handler fosite.AuthorizeEndpointHandler, position HandlerPosition, anchor fosite.AuthorizeEndpointHandler) error {
	next, err := insertByType(config.AuthorizeEndpointHandlers, handler, position, anchor)
	if err != nil {
		return err
	}
	config.AuthorizeEndpointHandlers = next
	return nil
}

// InsertTokenEndpointHandler inserts handler into the config's token endpoint
// handler list. See InsertAuthorizeEndpointHandler for the semantics.
func InsertTokenEndpointHandler(config *fosite.Config, handler fosite.TokenEndpointHandler, position HandlerPosition, anchor fosite.TokenEndpointHandler) error {
	next, err := insertByType(config.TokenEndpointHandlers, handler, position, anchor)
	if err != nil {
		return err
	}
	config.TokenEndpointHandlers = next
	return nil
}

// InsertPushedAuthorizeEndpointHandler inserts handler into the config's pushed
// authorize (PAR) endpoint handler list. See InsertAuthorizeEndpointHandler for
// the semantics.
//
// Note that the PAR completion flow replays the stored request through the
// regular authorize endpoint handlers, so the ordering of
// config.AuthorizeEndpointHandlers (validated by ValidateHandlerOrder) is what
// protects PKCE, the authorization code and OpenID Connect during PAR.
func InsertPushedAuthorizeEndpointHandler(config *fosite.Config, handler fosite.PushedAuthorizeEndpointHandler, position HandlerPosition, anchor fosite.PushedAuthorizeEndpointHandler) error {
	next, err := insertByType(config.PushedAuthorizeEndpointHandlers, handler, position, anchor)
	if err != nil {
		return err
	}
	config.PushedAuthorizeEndpointHandlers = next
	return nil
}

// ComposeAndValidate behaves exactly like Compose but additionally validates the
// ordering dependencies of the composed handlers (see ValidateHandlerOrder) and
// returns an error instead of letting an unsafe ordering fail later at runtime.
func ComposeAndValidate(config *fosite.Config, storage interface{}, strategy interface{}, factories ...Factory) (fosite.OAuth2Provider, error) {
	provider := Compose(config, storage, strategy, factories...)
	if err := ValidateHandlerOrder(config); err != nil {
		return nil, err
	}
	return provider, nil
}

// ValidateHandlerOrder checks that every known ordering dependency holds for the
// composed handler lists in config. It returns a *HandlerOrderError describing
// the first violation, or nil if the ordering is safe.
//
// The following built-in dependencies are checked on the authorize endpoint list
// (each only when both handlers are present, so that custom replacements are not
// flagged):
//
//   - *oauth2.AuthorizeExplicitGrantHandler before *pkce.Handler
//   - *oauth2.AuthorizeExplicitGrantHandler before *openid.OpenIDConnectExplicitHandler
//
// In addition, any handler implementing AuthorizeHandlerOrderingProvider or
// TokenHandlerOrderingProvider has its declared dependencies enforced on the
// respective list.
//
// Because PAR replays its stored request through the authorize endpoint handler
// list, validating that list also protects the PAR flow.
func ValidateHandlerOrder(config *fosite.Config) error {
	if err := validateList("authorize endpoint", config.AuthorizeEndpointHandlers, builtinAuthorizeOrderRules, collectAuthorizeDeclaredRules(config.AuthorizeEndpointHandlers)); err != nil {
		return err
	}
	if err := validateList("token endpoint", config.TokenEndpointHandlers, nil, collectTokenDeclaredRules(config.TokenEndpointHandlers)); err != nil {
		return err
	}
	return nil
}

// orderRule expresses that the handler of type earlier must be registered before
// the handler of type later. A conditional rule is only enforced when both types
// are present; a strict rule additionally requires earlier to be present.
type orderRule struct {
	earlier reflect.Type
	later   reflect.Type
	reason  string
	strict  bool
}

var builtinAuthorizeOrderRules = []orderRule{
	{
		earlier: typeOf(&oauth2.AuthorizeExplicitGrantHandler{}),
		later:   typeOf(&pkce.Handler{}),
		reason:  "the PKCE handler binds the code challenge to the authorization code issued by the authorize code handler",
	},
	{
		earlier: typeOf(&oauth2.AuthorizeExplicitGrantHandler{}),
		later:   typeOf(&openid.OpenIDConnectExplicitHandler{}),
		reason:  "the OpenID Connect explicit handler binds its session to the authorization code issued by the authorize code handler",
	},
}

// validateList enforces both the built-in rules and the declared (strict) rules
// against the ordered list of handlers.
func validateList[T any](listName string, list []T, builtin, declared []orderRule) error {
	// Record the first index at which each concrete type appears.
	index := make(map[reflect.Type]int, len(list))
	for i, h := range list {
		t := reflect.TypeOf(h)
		if _, ok := index[t]; !ok {
			index[t] = i
		}
	}

	for _, rule := range append(append([]orderRule{}, builtin...), declared...) {
		laterIdx, laterPresent := index[rule.later]
		if !laterPresent {
			continue
		}
		earlierIdx, earlierPresent := index[rule.earlier]
		if !earlierPresent {
			if rule.strict {
				return &HandlerOrderError{List: listName, Earlier: rule.earlier, Later: rule.later, Reason: rule.reason, MissingEarlier: true}
			}
			continue
		}
		if earlierIdx >= laterIdx {
			return &HandlerOrderError{List: listName, Earlier: rule.earlier, Later: rule.later, Reason: rule.reason}
		}
	}
	return nil
}

func collectAuthorizeDeclaredRules(list fosite.AuthorizeEndpointHandlers) []orderRule {
	var rules []orderRule
	for _, h := range list {
		provider, ok := h.(AuthorizeHandlerOrderingProvider)
		if !ok {
			continue
		}
		later := reflect.TypeOf(h)
		for _, before := range provider.AuthorizeEndpointHandlersBefore() {
			rules = append(rules, orderRule{
				earlier: reflect.TypeOf(before),
				later:   later,
				reason:  fmt.Sprintf("declared by %s via AuthorizeHandlerOrderingProvider", typeName(later)),
				strict:  true,
			})
		}
	}
	return rules
}

func collectTokenDeclaredRules(list fosite.TokenEndpointHandlers) []orderRule {
	var rules []orderRule
	for _, h := range list {
		provider, ok := h.(TokenHandlerOrderingProvider)
		if !ok {
			continue
		}
		later := reflect.TypeOf(h)
		for _, before := range provider.TokenEndpointHandlersBefore() {
			rules = append(rules, orderRule{
				earlier: reflect.TypeOf(before),
				later:   later,
				reason:  fmt.Sprintf("declared by %s via TokenHandlerOrderingProvider", typeName(later)),
				strict:  true,
			})
		}
	}
	return rules
}

// insertByType returns a new slice with h inserted relative to anchor. The input
// slice is never mutated.
func insertByType[T any](list []T, h T, position HandlerPosition, anchor T) ([]T, error) {
	handlerType := reflect.TypeOf(h)
	for _, existing := range list {
		if reflect.TypeOf(existing) == handlerType {
			return nil, fmt.Errorf("%w: %s", ErrDuplicateHandler, typeName(handlerType))
		}
	}

	switch position {
	case PositionStart:
		return append([]T{h}, list...), nil
	case PositionEnd:
		return append(append(make([]T, 0, len(list)+1), list...), h), nil
	}

	anchorType := reflect.TypeOf(anchor)
	idx := -1
	for i, existing := range list {
		if reflect.TypeOf(existing) == anchorType {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil, fmt.Errorf("%w: %s", ErrAnchorNotFound, typeName(anchorType))
	}
	if position == PositionAfter {
		idx++
	}

	out := make([]T, 0, len(list)+1)
	out = append(out, list[:idx]...)
	out = append(out, h)
	out = append(out, list[idx:]...)
	return out, nil
}

// HandlerTypeName returns a readable name for a handler value (for example
// "*pkce.Handler"). It is primarily useful when building diagnostics around the
// ordering helpers.
func HandlerTypeName(handler interface{}) string {
	return typeName(reflect.TypeOf(handler))
}

func typeOf(v interface{}) reflect.Type {
	return reflect.TypeOf(v)
}

func typeName(t reflect.Type) string {
	if t == nil {
		return "<nil>"
	}
	if t.Kind() == reflect.Ptr {
		return "*" + t.Elem().String()
	}
	return t.String()
}
