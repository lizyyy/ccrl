package imports

import (
	"net/url"
	"testing"

	"github.com/muety/wakapi/config"
	"github.com/muety/wakapi/models"
	"github.com/stretchr/testify/suite"
)

type WakatimeImporterTestSuite struct {
	suite.Suite
	conf *config.Config
}

func TestWakatimeImporterTestSuite(t *testing.T) {
	suite.Run(t, new(WakatimeImporterTestSuite))
}

func (suite *WakatimeImporterTestSuite) SetupTest() {
	suite.conf = config.Empty()
	suite.conf.Server.PublicNetUrl, _ = url.Parse("https://wakapi.dev")
	config.Set(suite.conf)
}

func (suite *WakatimeImporterTestSuite) TestCheckUrl() {
	importer := NewWakatimeImporter("test-key", false)

	testCases := []struct {
		name      string
		whitelist []string
		url       string
		wantErr   bool
		errText   string
	}{
		{
			name:      "no whitelist - allowed",
			whitelist: []string{},
			url:       "https://api.wakatime.com/api/v1",
			wantErr:   false,
			errText:   "",
		},
		{
			name:      "on whitelist - allowed",
			whitelist: []string{"wakatime.com"},
			url:       "https://wakatime.com/api/v1",
			wantErr:   false,
			errText:   "",
		},
		{
			name:      "on whitelist wildcard - allowed",
			whitelist: []string{"*.wakatime.com"},
			url:       "https://api.wakatime.com/api/v1",
			wantErr:   false,
			errText:   "",
		},
		{
			name:      "not on whitelist - denied",
			whitelist: []string{"wakatime.com"},
			url:       "https://evil.com/api/v1",
			wantErr:   true,
			errText:   "not allowed",
		},
		{
			name:      "on whitelist, but private - not allowed",
			whitelist: []string{"wakatime.com"},
			url:       "https://localhost:3000/api/v1",
			wantErr:   true,
			errText:   "cannot use private ip",
		},
		{
			name:      "port url on whitelist - allowed",
			whitelist: []string{"wakatime.com"},
			url:       "https://wakatime.com:8443/api/v1",
			wantErr:   false,
			errText:   "",
		},
		{
			name:      "port url not on whitelist - denied with hostname diagnostic",
			whitelist: []string{"wakatime.com"},
			url:       "https://evil.com:8443/api/v1",
			wantErr:   true,
			errText:   "not allowed",
		},
		{
			name:      "wildcard does not match unrelated host",
			whitelist: []string{"*.wakatime.com"},
			url:       "https://evil.com/api/v1",
			wantErr:   true,
			errText:   "not allowed",
		},
		{
			name:      "invalid url with control char",
			whitelist: []string{},
			url:       "https://evil\x7f.com/api/v1",
			wantErr:   true,
			errText:   "invalid",
		},
	}

	for _, tc := range testCases {
		suite.Run(tc.name, func() {
			suite.conf.App.ImportHostsWhitelist = tc.whitelist

			err := importer.Validate(&models.User{WakatimeApiUrl: tc.url})
			if tc.wantErr {
				suite.Error(err)
				suite.Contains(err.Error(), tc.errText)
			} else {
				suite.NoError(err)
			}
		})
	}
}

func (suite *WakatimeImporterTestSuite) TestCheckUrlDiagnosticDoesNotLeakSecrets() {
	apiKey := "waka_secret_abc123"
	importer := NewWakatimeImporter(apiKey, false)
	suite.conf.App.ImportHostsWhitelist = []string{"wakatime.com"}

	err := importer.Validate(&models.User{
		WakatimeApiUrl: "https://evil.com/api/v1?token=sensitive",
	})

	suite.Error(err)
	msg := err.Error()
	suite.NotContains(msg, apiKey, "error must not leak API key")
	suite.NotContains(msg, "/api/v1", "error must not leak URL path")
	suite.NotContains(msg, "sensitive", "error must not leak query params")
	suite.Contains(msg, "evil.com", "error should show the checked hostname")
	suite.Contains(msg, "wakatime.com", "error should show whitelist rules")
}
