/*
 * Copyright (c) 2021 yedf. All rights reserved.
 * Use of this source code is governed by a BSD-style
 * license that can be found in the LICENSE file.
 */

package dtmsvr

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

func TestParsePositiveInt(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		defaultVal int
		want       int
	}{
		{"empty string uses default", "", 100, 100},
		{"non-numeric string uses default", "abc", 100, 100},
		{"negative value uses default", "-1", 100, 100},
		{"zero uses default", "0", 100, 100},
		{"valid positive int", "50", 100, 50},
		{"large valid int", "9999", 100, 9999},
		{"one is valid", "1", 100, 1},
		{"float string uses default", "3.14", 100, 100},
		{"trailing chars uses default", "10abc", 100, 100},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parsePositiveInt(tt.input, tt.defaultVal)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestParseNonNegInt(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		defaultVal int
		want       int
	}{
		{"empty string uses default", "", 30, 30},
		{"non-numeric string uses default", "abc", 30, 30},
		{"negative value uses default", "-1", 30, 30},
		{"zero is valid", "0", 30, 0},
		{"valid positive int", "50", 30, 50},
		{"float string uses default", "3.14", 30, 30},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseNonNegInt(tt.input, tt.defaultVal)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestStringTotime(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  time.Time
	}{
		{"empty string returns zero", "", time.Time{}},
		{"non-numeric returns zero", "abc", time.Time{}},
		{"negative returns zero", "-1", time.Time{}},
		{"valid timestamp", "1000", time.Unix(1, 0)},
		{"valid timestamp millis", "1609459200000", time.Unix(1609459200, 0)},
		{"zero is valid", "0", time.Unix(0, 0)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := stringTotime(tt.input)
			assert.Equal(t, tt.want, got)
		})
	}
}

// recoverParamPanic calls fn and returns true if it panicked due to parameter
// parsing (the "convert to int error" from MustAtoi). Other panics (e.g. nil
// store in unit-test env) are tolerated.
func recoverParamPanic(fn func()) (paramPanic bool, msg string) {
	defer func() {
		if r := recover(); r != nil {
			s := fmt.Sprintf("%v", r)
			if err, ok := r.(error); ok {
				s = err.Error()
			}
			// MustAtoi panics with "convert to int error: <value>"
			if containsSubstr(s, "convert to int error") {
				paramPanic = true
				msg = s
			}
		}
	}()
	fn()
	return false, ""
}

func containsSubstr(s, sub string) bool {
	return len(s) >= len(sub) && searchSubstr(s, sub)
}

func searchSubstr(s, sub string) bool {
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func makeTestCtx(path string, params map[string]string) *gin.Context {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req, _ := http.NewRequest("GET", path, nil)
	q := req.URL.Query()
	for k, v := range params {
		q.Set(k, v)
	}
	req.URL.RawQuery = q.Encode()
	c.Request = req
	return c
}

func TestAllHandlerInvalidParams(t *testing.T) {
	tests := []struct {
		name   string
		params map[string]string
	}{
		{"limit=abc", map[string]string{"limit": "abc"}},
		{"limit=-1", map[string]string{"limit": "-1"}},
		{"limit=0", map[string]string{"limit": "0"}},
		{"limit=3.14", map[string]string{"limit": "3.14"}},
		{"createTimeStart=abc", map[string]string{"createTimeStart": "abc"}},
		{"createTimeEnd=not-a-number", map[string]string{"createTimeEnd": "not-a-number"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := makeTestCtx("/api/dtmsvr/all", tt.params)
			bad, msg := recoverParamPanic(func() { all(c) })
			assert.False(t, bad, "handler panicked on parameter parsing: %s", msg)
		})
	}
}

func TestScanKVHandlerInvalidParams(t *testing.T) {
	tests := []struct {
		name   string
		params map[string]string
	}{
		{"limit=abc", map[string]string{"cat": "topics", "limit": "abc"}},
		{"limit=-1", map[string]string{"cat": "topics", "limit": "-1"}},
		{"limit=0", map[string]string{"cat": "topics", "limit": "0"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := makeTestCtx("/api/dtmsvr/scanKV", tt.params)
			bad, msg := recoverParamPanic(func() { scanKV(c) })
			assert.False(t, bad, "handler panicked on parameter parsing: %s", msg)
		})
	}
}

func TestResetCronTimeHandlerInvalidParams(t *testing.T) {
	tests := []struct {
		name   string
		params map[string]string
	}{
		{"limit=abc", map[string]string{"limit": "abc"}},
		{"limit=-1", map[string]string{"limit": "-1"}},
		{"timeout=abc", map[string]string{"timeout": "abc"}},
		{"timeout=-1", map[string]string{"timeout": "-1"}},
		{"both invalid", map[string]string{"limit": "xyz", "timeout": "xyz"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := makeTestCtx("/api/dtmsvr/resetCronTime", tt.params)
			bad, msg := recoverParamPanic(func() { resetCronTime(c) })
			assert.False(t, bad, "handler panicked on parameter parsing: %s", msg)
		})
	}
}
