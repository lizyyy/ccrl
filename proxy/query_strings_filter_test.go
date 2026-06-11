// SPDX-License-Identifier: Apache-2.0

package proxy

import (
	"context"
	"testing"

	"github.com/luraproject/lura/v2/config"
	"github.com/luraproject/lura/v2/logging"
)

func TestNewFilterQueryStringsMiddleware(t *testing.T) {
	mw := NewFilterQueryStringsMiddleware(
		logging.NoOp,
		&config.Backend{
			QueryStringsToPass: []string{
				"oak",
				"cedar",
			},
		},
	)

	var receivedReq *Request
	prxy := mw(func(ctx context.Context, req *Request) (*Response, error) {
		receivedReq = req
		return nil, nil
	})

	sentReq := &Request{
		Body:   nil,
		Params: map[string]string{},
		Query: map[string][]string{
			"oak":    []string{"acorn", "evergreen"},
			"maple":  []string{"tree", "shrub"},
			"cedar":  []string{"mediterranean", "himalayas"},
			"willow": []string{"350"},
		},
	}

	prxy(context.Background(), sentReq)

	if receivedReq == sentReq {
		t.Errorf("request should be different")
		return
	}

	oak, ok := receivedReq.Query["oak"]
	if !ok {
		t.Errorf("missing 'oak'")
		return
	}
	if len(oak) != len(sentReq.Query["oak"]) {
		t.Errorf("want len(oak): %d, got %d",
			len(sentReq.Query["oak"]), len(oak))
		return
	}

	for idx, expected := range sentReq.Query["oak"] {
		if expected != oak[idx] {
			t.Errorf("want oak[%d] = %s, got %s",
				idx, expected, oak[idx])
			return
		}
	}

	if _, ok := receivedReq.Query["cedar"]; !ok {
		t.Errorf("missing 'cedar'")
		return
	}

	if _, ok := receivedReq.Query["mapple"]; ok {
		t.Errorf("should not be there: 'mapple'")
		return
	}

	if _, ok := receivedReq.Query["willow"]; ok {
		t.Errorf("should not be there: 'willow'")
		return
	}

	// check that when query strings are all the expected, no need to copy
	sentReq = &Request{
		Body:   nil,
		Params: map[string]string{},
		Query: map[string][]string{
			"oak":   []string{"acorn", "evergreen"},
			"cedar": []string{"mediterranean", "himalayas"},
		},
	}

	prxy(context.Background(), sentReq)

	if receivedReq != sentReq {
		t.Errorf("request should be the same, no modification of query string expected")
		return
	}
}

func TestNewFilterQueryStringsMiddleware_NoAliasPollution(t *testing.T) {
	// Regression: when a downstream plugin mutates the filtered query
	// values, sibling backends (which still see the original request)
	// must NOT observe the mutation.
	mw := NewFilterQueryStringsMiddleware(
		logging.NoOp,
		&config.Backend{
			QueryStringsToPass: []string{"oak", "cedar"},
		},
	)

	var receivedReq *Request
	prxy := mw(func(ctx context.Context, req *Request) (*Response, error) {
		receivedReq = req
		// Simulate a downstream plugin that rewrites query values.
		req.Query["oak"][0] = "MUTATED"
		req.Query["cedar"][0] = "MUTATED"
		return nil, nil
	})

	originalQuery := map[string][]string{
		"oak":    {"acorn", "evergreen"},
		"cedar":  {"mediterranean", "himalayas"},
		"maple":  {"tree", "shrub"},
		"willow": {"350"},
	}
	sentReq := &Request{
		Body:   nil,
		Params: map[string]string{},
		Query:  originalQuery,
	}

	prxy(context.Background(), sentReq)

	if receivedReq == nil {
		t.Fatal("proxy was not called")
	}

	// The original request's query values must be untouched — sibling
	// backends share this same *Request, so any alias would have leaked
	// the mutation.
	for key, wantVals := range map[string][]string{
		"oak":   {"acorn", "evergreen"},
		"cedar": {"mediterranean", "himalayas"},
	} {
		gotVals, ok := sentReq.Query[key]
		if !ok {
			t.Errorf("original query missing key %q", key)
			continue
		}
		for i, want := range wantVals {
			if gotVals[i] != want {
				t.Errorf("original request query[%q][%d] = %q, want %q (alias pollution from downstream plugin)",
					key, i, gotVals[i], want)
			}
		}
	}

	// And the filtered request should carry the mutated values (proving
	// the plugin really did write to something).
	if receivedReq.Query["oak"][0] != "MUTATED" {
		t.Errorf("expected downstream mutation to be visible in filtered request, got %q",
			receivedReq.Query["oak"][0])
	}
}

func TestFilterQueryStringsBlockAll(t *testing.T) {
	// In order to block all the query strings, we must only let pass
	// the 'empty' string ""
	mw := NewFilterQueryStringsMiddleware(
		logging.NoOp,
		&config.Backend{
			QueryStringsToPass: []string{""},
		},
	)

	var receivedReq *Request
	prxy := mw(func(ctx context.Context, req *Request) (*Response, error) {
		receivedReq = req
		return nil, nil
	})

	sentReq := &Request{
		Body:   nil,
		Params: map[string]string{},
		Query: map[string][]string{
			"oak":   []string{"acorn", "evergreen"},
			"maple": []string{"tree", "shrub"},
		},
	}

	prxy(context.Background(), sentReq)

	if receivedReq == sentReq {
		t.Errorf("request should be different")
		return
	}

	if len(receivedReq.Query) != 0 {
		t.Errorf("should have blocked all query strings")
		return
	}
}

func TestFilterQueryStringsAllowAll(t *testing.T) {
	// Empty backend query strings to passa everything
	mw := NewFilterQueryStringsMiddleware(
		logging.NoOp,
		&config.Backend{
			QueryStringsToPass: []string{},
		},
	)

	var receivedReq *Request
	prxy := mw(func(ctx context.Context, req *Request) (*Response, error) {
		receivedReq = req
		return nil, nil
	})

	sentReq := &Request{
		Body:   nil,
		Params: map[string]string{},
		Query: map[string][]string{
			"oak":   []string{"acorn", "evergreen"},
			"maple": []string{"tree", "shrub"},
		},
	}

	prxy(context.Background(), sentReq)

	if len(receivedReq.Query) != 2 {
		t.Errorf("should have passed all query strings")
		return
	}
}
