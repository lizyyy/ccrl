package middlewares

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/oauth2-proxy/mockoidc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/muety/wakapi/config"
	"github.com/muety/wakapi/mocks"
	"github.com/muety/wakapi/models"
	routeutils "github.com/muety/wakapi/routes/utils"
)

func TestAuthenticateMiddleware_tryGetUserByApiKeyHeader_Success(t *testing.T) {
	testApiKey := "z5uig69cn9ut93n"
	testToken := base64.StdEncoding.EncodeToString([]byte(testApiKey))
	testUser := &models.User{ApiKey: testApiKey}
	// In the case of the API Key from User Model - it's always full access
	testApiKeyRequireFullAccess := false

	mockRequest := &http.Request{
		Header: http.Header{
			"Authorization": []string{fmt.Sprintf("Basic %s", testToken)},
		},
	}

	userServiceMock := new(mocks.UserServiceMock)
	userServiceMock.On("GetUserByKey", testApiKey, testApiKeyRequireFullAccess).Return(testUser, nil)

	sut := NewAuthenticateMiddleware(userServiceMock)

	result, err := sut.tryGetUserByApiKeyHeader(mockRequest)

	assert.Nil(t, err)
	assert.Equal(t, testUser, result)
}

func TestAuthenticateMiddleware_tryGetUserByApiKeyHeader_Invalid(t *testing.T) {
	testApiKey := "z5uig69cn9ut93n"
	testToken := base64.StdEncoding.EncodeToString([]byte(testApiKey))

	mockRequest := &http.Request{
		Header: http.Header{
			// 'Basic' prefix missing here
			"Authorization": []string{fmt.Sprintf("%s", testToken)},
		},
	}

	userServiceMock := new(mocks.UserServiceMock)

	sut := NewAuthenticateMiddleware(userServiceMock)
	sut.WithFullAccessOnly(false)

	result, err := sut.tryGetUserByApiKeyHeader(mockRequest)

	assert.Error(t, err)
	assert.Nil(t, result)
}

func TestAuthenticateMiddleware_tryGetUserByApiKeyHeaderWithReadOnlyKey_Invalid(t *testing.T) {
	testApiKey := "read-only-additional-key"
	testToken := base64.StdEncoding.EncodeToString([]byte(testApiKey))

	mockRequest := &http.Request{
		Header: http.Header{
			"Authorization": []string{fmt.Sprintf("Basic %s", testToken)},
		},
	}

	userServiceMock := new(mocks.UserServiceMock)
	userServiceMock.On("GetUserByKey", testApiKey, true).Return(nil, errors.New("forbidden: requires full access"))

	sut := NewAuthenticateMiddleware(userServiceMock)
	sut.WithFullAccessOnly(true)

	result, err := sut.tryGetUserByApiKeyHeader(mockRequest)

	assert.Error(t, err)
	assert.Nil(t, result)
}

func TestAuthenticateMiddleware_tryGetUserByApiKeyQuery_Success(t *testing.T) {
	testApiKey := "z5uig69cn9ut93n"
	testUser := &models.User{ApiKey: testApiKey}
	// In the case of the API Key from User Model - it's always full access
	testApiKeyRequireFullAccess := true

	params := url.Values{}
	params.Add("api_key", testApiKey)
	mockRequest := &http.Request{
		URL: &url.URL{
			RawQuery: params.Encode(),
		},
	}

	userServiceMock := new(mocks.UserServiceMock)
	userServiceMock.On("GetUserByKey", testApiKey, testApiKeyRequireFullAccess).Return(testUser, nil)

	sut := NewAuthenticateMiddleware(userServiceMock)
	sut.WithFullAccessOnly(true)

	result, err := sut.tryGetUserByApiKeyQuery(mockRequest)

	assert.Nil(t, err)
	assert.Equal(t, testUser, result)
}

func TestAuthenticateMiddleware_tryGetUserByApiKeyQuery_Invalid(t *testing.T) {
	testApiKey := "z5uig69cn9ut93n"

	params := url.Values{}
	params.Add("token", testApiKey)
	mockRequest := &http.Request{
		URL: &url.URL{
			RawQuery: params.Encode(),
		},
	}

	userServiceMock := new(mocks.UserServiceMock)

	sut := NewAuthenticateMiddleware(userServiceMock)

	result, actualErr := sut.tryGetUserByApiKeyQuery(mockRequest)

	assert.Error(t, actualErr)
	assert.Equal(t, errEmptyKey, actualErr)
	assert.Nil(t, result)
}

func TestAuthenticateMiddleware_tryGetUserByTrustedHeader_Disabled(t *testing.T) {
	cfg := config.Empty()
	cfg.Security.TrustedHeaderAuth = false
	cfg.Security.TrustedHeaderAuthKey = "Remote-User"
	cfg.Security.TrustReverseProxyIps = "127.0.0.1,::1"
	cfg.Security.ParseTrustReverseProxyIPs()
	config.Set(cfg)

	testUser := &models.User{ID: "user01"}

	mockRequest := &http.Request{
		Header:     http.Header{"Remote-User": []string{testUser.ID}},
		RemoteAddr: "127.0.0.1:54654",
	}

	userServiceMock := new(mocks.UserServiceMock)
	userServiceMock.On("GetUserById", testUser.ID).Return(testUser, nil)

	sut := NewAuthenticateMiddleware(userServiceMock)

	result, actualErr := sut.tryGetUserByTrustedHeader(mockRequest, false)
	assert.Error(t, actualErr)
	assert.Nil(t, result)
}

func TestAuthenticateMiddleware_tryGetUserByTrustedHeader_Untrusted(t *testing.T) {
	cfg := config.Empty()
	cfg.Security.TrustedHeaderAuth = true
	cfg.Security.TrustedHeaderAuthKey = "Remote-User"
	cfg.Security.TrustReverseProxyIps = "127.0.0.1,::1,192.168.0.1,192.168.178.0/24,33b7:08d8:c07a:c2ee:0fac:cb95:dadc:dafb,1ddc:e2d6:dcce:ab6c::1/64"
	cfg.Security.ParseTrustReverseProxyIPs()
	config.Set(cfg)

	testIps := []string{"192.168.0.2", "192.168.179.35", "[33b7:08d8:c07a:c2ee:0fac:cb95:dadc:dafa]", "[1ddc:e2d6:dcce:ab6b:1ba7:7aaa:58dc:a42b]"} // none of these should be authorized
	testUser := &models.User{ID: "user01"}

	for _, ip := range testIps {
		mockRequest := &http.Request{
			Header: http.Header{
				"Remote-User":     []string{testUser.ID},
				"X-Forwarded-For": []string{"192.168.0.1"}, // forward for some trusted ip -> header should be ignored for auth. checks, because only actual reverse proxy must be legitimized
			},
			RemoteAddr: fmt.Sprintf("%s:54654", ip),
		}

		userServiceMock := new(mocks.UserServiceMock)
		userServiceMock.On("GetUserById", testUser.ID).Return(testUser, nil)

		sut := NewAuthenticateMiddleware(userServiceMock)

		result, actualErr := sut.tryGetUserByTrustedHeader(mockRequest, false)
		assert.Error(t, actualErr)
		assert.Nil(t, result)
	}
}

func TestAuthenticateMiddleware_tryGetUserByTrustedHeader_Success(t *testing.T) {
	cfg := config.Empty()
	cfg.Security.TrustedHeaderAuth = true
	cfg.Security.TrustedHeaderAuthKey = "Remote-User"
	cfg.Security.TrustReverseProxyIps = "127.0.0.1,::1,192.168.0.1,192.168.178.0/24,33b7:08d8:c07a:c2ee:0fac:cb95:dadc:dafb,1ddc:e2d6:dcce:ab6c::1/64"
	cfg.Security.ParseTrustReverseProxyIPs()
	config.Set(cfg)

	testIps := []string{"127.0.0.1", "[::1]", "192.168.0.1", "192.168.178.1", "192.168.178.35", "[33b7:08d8:c07a:c2ee:0fac:cb95:dadc:dafb]", "[1ddc:e2d6:dcce:ab6c:2ba7:7aaa:58dc:a42b]", "[1ddc:e2d6:dcce:ab6c:1ba7:7aaa:58dc:a42b]"} // all of these should be authorized
	testUser := &models.User{ID: "user01"}

	for _, ip := range testIps {
		mockRequest := &http.Request{
			Header:     http.Header{"Remote-User": []string{testUser.ID}},
			RemoteAddr: fmt.Sprintf("%s:54654", ip),
		}

		userServiceMock := new(mocks.UserServiceMock)
		userServiceMock.On("GetUserById", testUser.ID).Return(testUser, nil)

		sut := NewAuthenticateMiddleware(userServiceMock)

		result, actualErr := sut.tryGetUserByTrustedHeader(mockRequest, false)
		assert.Equal(t, testUser, result)
		assert.Nil(t, actualErr)
	}
}

func TestAuthenticateMiddleware_tryGetUserByTrustedHeader_NoSignup(t *testing.T) {
	cfg := config.Empty()
	cfg.Security.TrustedHeaderAuth = true
	cfg.Security.TrustedHeaderAuthAllowSignup = false
	cfg.Security.TrustedHeaderAuthKey = "Remote-User"
	cfg.Security.TrustReverseProxyIps = "127.0.0.1,::1,192.168.0.1,192.168.178.0/24,33b7:08d8:c07a:c2ee:0fac:cb95:dadc:dafb,1ddc:e2d6:dcce:ab6c::1/64"
	cfg.Security.ParseTrustReverseProxyIPs()
	config.Set(cfg)

	testIps := []string{"127.0.0.1", "[::1]", "192.168.0.1", "192.168.178.1", "192.168.178.35", "[33b7:08d8:c07a:c2ee:0fac:cb95:dadc:dafb]", "[1ddc:e2d6:dcce:ab6c:2ba7:7aaa:58dc:a42b]", "[1ddc:e2d6:dcce:ab6c:1ba7:7aaa:58dc:a42b]"} // all of these should be authorized
	testUser := &models.User{ID: "nonexisting"}

	for _, ip := range testIps {
		mockRequest := &http.Request{
			Header:     http.Header{"Remote-User": []string{testUser.ID}},
			RemoteAddr: fmt.Sprintf("%s:54654", ip),
		}

		userServiceMock := new(mocks.UserServiceMock)
		userServiceMock.On("GetUserById", testUser.ID).Return(nil, errors.New("record not found"))

		sut := NewAuthenticateMiddleware(userServiceMock)

		result, actualErr := sut.tryGetUserByTrustedHeader(mockRequest, false)
		assert.Error(t, actualErr)
		assert.Nil(t, result)
		userServiceMock.AssertNumberOfCalls(t, "GetUserById", 1)
	}
}

func TestAuthenticateMiddleware_tryGetUserByTrustedHeader_Signup(t *testing.T) {
	cfg := config.Empty()
	cfg.Security.TrustedHeaderAuth = true
	cfg.Security.TrustedHeaderAuthAllowSignup = true
	cfg.Security.TrustedHeaderAuthKey = "Remote-User"
	cfg.Security.TrustReverseProxyIps = "127.0.0.1,::1,192.168.0.1,192.168.178.0/24,33b7:08d8:c07a:c2ee:0fac:cb95:dadc:dafb,1ddc:e2d6:dcce:ab6c::1/64"
	cfg.Security.ParseTrustReverseProxyIPs()
	config.Set(cfg)

	testIps := []string{"127.0.0.1", "[::1]", "192.168.0.1", "192.168.178.1", "192.168.178.35", "[33b7:08d8:c07a:c2ee:0fac:cb95:dadc:dafb]", "[1ddc:e2d6:dcce:ab6c:2ba7:7aaa:58dc:a42b]", "[1ddc:e2d6:dcce:ab6c:1ba7:7aaa:58dc:a42b]"} // all of these should be authorized
	testUser := &models.User{ID: "tobecreated"}

	for _, ip := range testIps {
		mockRequest := &http.Request{
			Header:     http.Header{"Remote-User": []string{testUser.ID}},
			RemoteAddr: fmt.Sprintf("%s:54654", ip),
		}

		userServiceMock := new(mocks.UserServiceMock)
		userServiceMock.On("GetUserById", testUser.ID).Return(nil, errors.New("record not found"))
		userServiceMock.On("CreateOrGet", mock.Anything, false).Return(testUser, true, nil)
		userServiceMock.On("GetUserById", testUser.ID).Return(testUser, nil)

		sut := NewAuthenticateMiddleware(userServiceMock)

		result, actualErr := sut.tryGetUserByTrustedHeader(mockRequest, true)
		assert.Error(t, actualErr)
		assert.Nil(t, result)
		userServiceMock.AssertNumberOfCalls(t, "GetUserById", 2)
	}
}

func TestParseRemoteIP(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{"ipv4 with port", "192.168.0.1:8080", "192.168.0.1"},
		{"ipv4 without port", "192.168.0.1", "192.168.0.1"},
		{"ipv6 with port and brackets", "[::1]:8080", "::1"},
		{"ipv6 without port without brackets", "::1", "::1"},
		{"ipv6 without port with brackets", "[::1]", "::1"},
		{"ipv6 full with port", "[2001:db8::1]:443", "2001:db8::1"},
		{"ipv6 full without port", "2001:db8::1", "2001:db8::1"},
		{"empty string", "", ""},
		{"garbage", "not-an-ip", ""},
		{"port only", ":8080", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ip := parseRemoteIP(tt.input)
			if tt.expected == "" {
				assert.Nil(t, ip)
			} else {
				assert.NotNil(t, ip)
				assert.Equal(t, tt.expected, ip.String())
			}
		})
	}
}

func TestAuthenticateMiddleware_tryGetUserByTrustedHeader_RemoteAddrFormats(t *testing.T) {
	cfg := config.Empty()
	cfg.Security.TrustedHeaderAuth = true
	cfg.Security.TrustedHeaderAuthKey = "Remote-User"
	cfg.Security.TrustReverseProxyIps = "127.0.0.1,::1,192.168.0.1"
	cfg.Security.ParseTrustReverseProxyIPs()
	config.Set(cfg)

	testUser := &models.User{ID: "user01"}

	// all formats should succeed — same trusted IP, different RemoteAddr encodings
	testAddrs := []string{
		"127.0.0.1:54654",   // IPv4 with port
		"127.0.0.1",         // IPv4 without port
		"[::1]:54654",       // IPv6 with port
		"::1",               // bare IPv6
		"[::1]",             // bracketed IPv6 without port
		"192.168.0.1:80",    // another IPv4 with port
		"192.168.0.1",       // another IPv4 without port
	}

	for _, addr := range testAddrs {
		t.Run(addr, func(t *testing.T) {
			mockRequest := &http.Request{
				Header:     http.Header{"Remote-User": []string{testUser.ID}},
				RemoteAddr: addr,
			}

			userServiceMock := new(mocks.UserServiceMock)
			userServiceMock.On("GetUserById", testUser.ID).Return(testUser, nil)

			sut := NewAuthenticateMiddleware(userServiceMock)

			result, err := sut.tryGetUserByTrustedHeader(mockRequest, false)
			assert.Nil(t, err, "addr=%s should be trusted", addr)
			assert.Equal(t, testUser, result, "addr=%s", addr)
		})
	}
}

func TestAuthenticateMiddleware_tryGetUserByTrustedHeader_MalformedRemoteAddr(t *testing.T) {
	cfg := config.Empty()
	cfg.Security.TrustedHeaderAuth = true
	cfg.Security.TrustedHeaderAuthKey = "Remote-User"
	cfg.Security.TrustReverseProxyIps = "127.0.0.1,::1"
	cfg.Security.ParseTrustReverseProxyIPs()
	config.Set(cfg)

	testUser := &models.User{ID: "user01"}

	// all of these should be safely rejected without panic
	badAddrs := []string{
		"",
		"garbage",
		":8080",
		"[invalid]:80",
		"999.999.999.999:80",
	}

	for _, addr := range badAddrs {
		t.Run(addr, func(t *testing.T) {
			mockRequest := &http.Request{
				Header:     http.Header{"Remote-User": []string{testUser.ID}},
				RemoteAddr: addr,
			}

			userServiceMock := new(mocks.UserServiceMock)

			sut := NewAuthenticateMiddleware(userServiceMock)

			result, err := sut.tryGetUserByTrustedHeader(mockRequest, false)
			assert.Error(t, err, "addr=%q should be rejected", addr)
			assert.Nil(t, result, "addr=%q", addr)
		})
	}
}

func TestAuthenticateMiddleware_tryGetUserByTrustedHeader_XForwardedForIgnored(t *testing.T) {
	cfg := config.Empty()
	cfg.Security.TrustedHeaderAuth = true
	cfg.Security.TrustedHeaderAuthKey = "Remote-User"
	cfg.Security.TrustReverseProxyIps = "10.0.0.1"
	cfg.Security.ParseTrustReverseProxyIPs()
	config.Set(cfg)

	testUser := &models.User{ID: "user01"}

	// RemoteAddr is untrusted, but X-Forwarded-For claims a trusted IP — must be rejected
	mockRequest := &http.Request{
		Header: http.Header{
			"Remote-User":     []string{testUser.ID},
			"X-Forwarded-For": []string{"10.0.0.1"},
			"X-Real-Ip":       []string{"10.0.0.1"},
		},
		RemoteAddr: "192.168.99.99:12345",
	}

	userServiceMock := new(mocks.UserServiceMock)

	sut := NewAuthenticateMiddleware(userServiceMock)

	result, err := sut.tryGetUserByTrustedHeader(mockRequest, false)
	assert.Error(t, err)
	assert.Nil(t, result)
	assert.Contains(t, err.Error(), "reverse proxy not trusted")
}

func TestAuthenticateMiddleware_tryGetUserByTrustedHeader_CIDRMatch(t *testing.T) {
	cfg := config.Empty()
	cfg.Security.TrustedHeaderAuth = true
	cfg.Security.TrustedHeaderAuthKey = "Remote-User"
	cfg.Security.TrustReverseProxyIps = "10.0.0.0/8, fd00::/8"
	cfg.Security.ParseTrustReverseProxyIPs()
	config.Set(cfg)

	testUser := &models.User{ID: "user01"}

	// IPs within CIDR ranges — should succeed
	trustedAddrs := []string{
		"10.0.0.1:80",
		"10.255.255.255",
		"[fd00::1]:443",
		"fd00::ffff",
	}

	for _, addr := range trustedAddrs {
		t.Run("trusted_"+addr, func(t *testing.T) {
			mockRequest := &http.Request{
				Header:     http.Header{"Remote-User": []string{testUser.ID}},
				RemoteAddr: addr,
			}

			userServiceMock := new(mocks.UserServiceMock)
			userServiceMock.On("GetUserById", testUser.ID).Return(testUser, nil)

			sut := NewAuthenticateMiddleware(userServiceMock)

			result, err := sut.tryGetUserByTrustedHeader(mockRequest, false)
			assert.Nil(t, err, "addr=%s should be trusted", addr)
			assert.Equal(t, testUser, result, "addr=%s", addr)
		})
	}

	// IPs outside CIDR ranges — should fail
	untrustedAddrs := []string{
		"11.0.0.1:80",
		"192.168.1.1",
		"[fe80::1]:443",
	}

	for _, addr := range untrustedAddrs {
		t.Run("untrusted_"+addr, func(t *testing.T) {
			mockRequest := &http.Request{
				Header:     http.Header{"Remote-User": []string{testUser.ID}},
				RemoteAddr: addr,
			}

			userServiceMock := new(mocks.UserServiceMock)

			sut := NewAuthenticateMiddleware(userServiceMock)

			result, err := sut.tryGetUserByTrustedHeader(mockRequest, false)
			assert.Error(t, err, "addr=%s should not be trusted", addr)
			assert.Nil(t, result, "addr=%s", addr)
		})
	}
}

func TestAuthenticateMiddleware_tryHandleOidc_NoToken(t *testing.T) {
	config.Set(config.Empty())

	userServiceMock := new(mocks.UserServiceMock)

	r := httptest.NewRequest(http.MethodGet, "/summary", nil)
	w := httptest.NewRecorder()

	sut := NewAuthenticateMiddleware(userServiceMock)

	assert.False(t, sut.tryHandleOidc(w, r))
	assert.NotEqual(t, w.Code, http.StatusTemporaryRedirect)
	assert.NotEqual(t, w.Code, http.StatusFound)
}

func TestAuthenticateMiddleware_tryHandleOidc_InvalidToken_ExistingUser(t *testing.T) {
	const (
		testProvider = "mock"
		testSub      = "testsub"
	)
	var testUser = &models.User{ID: "testuser"}

	oidcMock, _ := mockoidc.Run()
	defer oidcMock.Shutdown()

	cfg := config.Empty()
	config.Set(cfg)
	config.WithOidcProvider(cfg, testProvider, oidcMock.ClientID, oidcMock.ClientSecret, oidcMock.Addr()+"/oidc", "")

	r := httptest.NewRequest(http.MethodGet, "/summary", nil)
	w := httptest.NewRecorder()

	testIdToken := &config.IdTokenPayload{
		Subject:      testSub,
		Expiry:       time.Now().Add(-time.Minute).Unix(),
		ProviderName: testProvider,
	}
	routeutils.SetOidcIdTokenPayload(testIdToken, r, w)

	userServiceMock := new(mocks.UserServiceMock)
	userServiceMock.On("GetUserByOidc", testProvider, testSub).Return(testUser, nil)

	sut := NewAuthenticateMiddleware(userServiceMock)

	assert.True(t, sut.tryHandleOidc(w, r))
	assert.Equal(t, w.Code, http.StatusFound)
	assert.True(t, strings.HasPrefix(w.Header().Get("Location"), oidcMock.AuthorizationEndpoint()))
	assert.NotEmpty(t, routeutils.GetOidcState(r))
	assert.Contains(t, w.Header().Get("Location"), fmt.Sprintf("state=%s", routeutils.GetOidcState(r)))
}

func TestAuthenticateMiddleware_tryHandleOidc_InvalidToken_NonExistingUser(t *testing.T) {
	const (
		testProvider = "mock"
		testSub      = "testsub"
	)

	oidcMock, _ := mockoidc.Run()
	defer oidcMock.Shutdown()

	cfg := config.Empty()
	config.Set(cfg)
	config.WithOidcProvider(cfg, testProvider, oidcMock.ClientID, oidcMock.ClientSecret, oidcMock.Addr()+"/oidc", "")

	r := httptest.NewRequest(http.MethodGet, "/summary", nil)
	w := httptest.NewRecorder()

	testIdToken := &config.IdTokenPayload{
		Subject:      testSub,
		Expiry:       time.Now().Add(-time.Minute).Unix(),
		ProviderName: testProvider,
	}
	routeutils.SetOidcIdTokenPayload(testIdToken, r, w)

	userServiceMock := new(mocks.UserServiceMock)
	userServiceMock.On("GetUserByOidc", testProvider, testSub).Return(nil, errors.New(""))

	sut := NewAuthenticateMiddleware(userServiceMock)

	assert.False(t, sut.tryHandleOidc(w, r))
	assert.NotEqual(t, w.Code, http.StatusTemporaryRedirect)
	assert.NotEqual(t, w.Code, http.StatusFound)
}

func TestAuthenticateMiddleware_tryHandleOidc_ValidToken(t *testing.T) {
	config.Set(config.Empty())

	userServiceMock := new(mocks.UserServiceMock)

	r := httptest.NewRequest(http.MethodGet, "/summary", nil)
	w := httptest.NewRecorder()

	routeutils.SetOidcIdTokenPayload(&config.IdTokenPayload{
		Expiry: time.Now().Add(1 * time.Minute).Unix(),
	}, r, w)

	sut := NewAuthenticateMiddleware(userServiceMock)

	assert.False(t, sut.tryHandleOidc(w, r))
	assert.NotEqual(t, w.Code, http.StatusTemporaryRedirect)
	assert.NotEqual(t, w.Code, http.StatusFound)
}

// TODO: somehow test cookie auth function
