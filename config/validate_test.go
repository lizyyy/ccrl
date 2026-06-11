// SPDX-License-Identifier: AGPL-3.0-only
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published
// by the Free Software Foundation, version 3.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.
// See the GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program. If not, see <https://www.gnu.org/licenses/>

package config

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestMaskValue(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		value     string
		sensitive bool
		expected  string
	}{
		{"sensitive set", "my-secret", true, "[SET]"},
		{"sensitive empty", "", true, "[EMPTY]"},
		{"normal value", "127.0.0.1", false, "127.0.0.1"},
		{"normal empty", "", false, "(empty)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tt.expected, maskValue(tt.value, tt.sensitive))
		})
	}
}

func TestDetectSource(t *testing.T) {
	t.Run("env var set", func(t *testing.T) {
		t.Setenv("TEST_DETECT_SOURCE_VAR", "value")
		require.Equal(t, "env:TEST_DETECT_SOURCE_VAR", detectSource("TEST_DETECT_SOURCE_VAR", false))
	})

	t.Run("env var set with fromFile", func(t *testing.T) {
		t.Setenv("TEST_DETECT_SOURCE_VAR2", "value")
		// env takes priority over file
		require.Equal(t, "env:TEST_DETECT_SOURCE_VAR2", detectSource("TEST_DETECT_SOURCE_VAR2", true))
	})

	t.Run("no env from file", func(t *testing.T) {
		require.Equal(t, "file", detectSource("TEST_DETECT_SOURCE_UNSET_789", true))
	})

	t.Run("no env no file", func(t *testing.T) {
		require.Equal(t, "default", detectSource("TEST_DETECT_SOURCE_UNSET_789", false))
	})

	t.Run("no env var name from file", func(t *testing.T) {
		require.Equal(t, "file", detectSource("", true))
	})

	t.Run("no env var name no file", func(t *testing.T) {
		require.Equal(t, "default", detectSource("", false))
	})
}

// validBaseConfig returns a minimal valid config with all required fields populated.
func validBaseConfig(appType string) AppConfig {
	return AppConfig{
		RedisURL: "redis://127.0.0.1:6379/0",
		Mysql: struct {
			Host            string        `toml:"host" env:"MYSQL_HOST" env-default:"127.0.0.1"`
			Port            string        `toml:"port" env:"MYSQL_PORT" env-default:"3306"`
			UserName        string        `toml:"user-name" env:"MYSQL_USER" env-default:"user"`
			Password        string        `toml:"password" env:"MYSQL_PASS" env-default:"password"`
			Database        string        `toml:"database" env:"MYSQL_DB" env-default:"bangumi"`
			MaxConn         int           `toml:"max-conn" env:"MYSQL_MAX_CONNECTION" env-default:"4"`
			MaxIdleTime     time.Duration `toml:"max-idle-time" env-default:"4h"`
			MaxLifeTime     time.Duration `toml:"max-life-time" env-default:"6h"`
			SlowSQLDuration time.Duration `toml:"slow-sql-duration" env:"SLOW_SQL_DURATION"`
		}{
			Host:     "127.0.0.1",
			Port:     "3306",
			UserName: "user",
			Password: "secret-pass",
			Database: "bangumi",
			MaxConn:  4,
		},
		HTTP: struct {
			Host string `toml:"host" env:"HTTP_HOST" env-default:"127.0.0.1"`
			Port int    `toml:"port" env:"HTTP_PORT" env-default:"3000"`
		}{
			Host: "127.0.0.1",
			Port: 3000,
		},
		RateLimit: struct {
			LimitLongTime time.Duration `toml:"long-time" env:"RATE_LIMIT_LONG_TIME" env-default:"1h"`
			LimitWindow   time.Duration `toml:"window" env:"RATE_LIMIT_WINDOW" env-default:"10m"`
			LimitCount    uint          `toml:"count" env:"RATE_LIMIT_COUNT" env-default:"3000"`
		}{
			LimitLongTime: time.Hour,
			LimitWindow:   10 * time.Minute,
			LimitCount:    3000,
		},
		Kafka: struct {
			Broker string   `toml:"broker" env:"KAFKA_BROKER"`
			Topics []string `toml:"topics"`
		}{
			Broker: "localhost:9092",
			Topics: []string{"events"},
		},
		AppType: appType,
	}
}

func TestValidateConfig_ValidHTTP(t *testing.T) {
	t.Parallel()
	cfg := validBaseConfig(AppTypeHTTP)
	_, errs, warns := validateConfig(&cfg, false)
	require.Empty(t, errs, "expected no errors for valid HTTP config")
	require.Empty(t, warns, "expected no warnings for valid HTTP config")
}

func TestValidateConfig_ValidCanal(t *testing.T) {
	t.Parallel()
	cfg := validBaseConfig(AppTypeCanal)
	_, errs, warns := validateConfig(&cfg, false)
	require.Empty(t, errs, "expected no errors for valid canal config")
	require.Empty(t, warns, "expected no warnings for valid canal config")
}

func TestValidateConfig_MissingMysqlFields(t *testing.T) {
	t.Parallel()
	cfg := validBaseConfig(AppTypeHTTP)
	cfg.Mysql.Host = ""
	cfg.Mysql.Password = ""

	_, errs, _ := validateConfig(&cfg, false)
	require.Len(t, errs, 2)
	require.Contains(t, errs[0], "mysql.host")
	require.Contains(t, errs[1], "mysql.password")
}

func TestValidateConfig_MissingRedis(t *testing.T) {
	t.Parallel()
	cfg := validBaseConfig(AppTypeHTTP)
	cfg.RedisURL = ""

	_, errs, _ := validateConfig(&cfg, false)
	require.Len(t, errs, 1)
	require.Contains(t, errs[0], "redis-url")
}

func TestValidateConfig_InvalidPort(t *testing.T) {
	t.Parallel()
	cfg := validBaseConfig(AppTypeHTTP)
	cfg.HTTP.Port = 0

	_, errs, _ := validateConfig(&cfg, false)
	require.Len(t, errs, 1)
	require.Contains(t, errs[0], "http.port")
	require.Contains(t, errs[0], "out of range")
}

func TestValidateConfig_CanalMissingKafka(t *testing.T) {
	t.Parallel()
	cfg := validBaseConfig(AppTypeCanal)
	cfg.Kafka.Broker = ""
	cfg.Kafka.Topics = nil

	_, errs, _ := validateConfig(&cfg, false)
	require.Len(t, errs, 2)
	require.Contains(t, errs[0], "kafka.broker")
	require.Contains(t, errs[1], "kafka.topics")
}

func TestValidateConfig_HTTPDoesNotRequireKafka(t *testing.T) {
	t.Parallel()
	cfg := validBaseConfig(AppTypeHTTP)
	cfg.Kafka.Broker = ""
	cfg.Kafka.Topics = nil

	_, errs, _ := validateConfig(&cfg, false)
	require.Empty(t, errs, "HTTP mode should not require Kafka fields")
}

func TestValidateConfig_S3ConditionalWarning(t *testing.T) {
	t.Parallel()
	cfg := validBaseConfig(AppTypeHTTP)
	cfg.S3EntryPoint = "https://s3.example.com"
	cfg.S3AccessKey = ""
	cfg.S3SecretKey = ""

	_, errs, warns := validateConfig(&cfg, false)
	require.Empty(t, errs)
	require.Len(t, warns, 2)
	require.Contains(t, warns[0], "s3-access-key")
	require.Contains(t, warns[1], "s3-secret-key")
}

func TestValidateConfig_MeiliSearchConditionalWarning(t *testing.T) {
	t.Parallel()
	cfg := validBaseConfig(AppTypeHTTP)
	cfg.Search.MeiliSearch.URL = "http://meili:7700"
	cfg.Search.MeiliSearch.Key = ""

	_, errs, warns := validateConfig(&cfg, false)
	require.Empty(t, errs)
	require.Len(t, warns, 1)
	require.Contains(t, warns[0], "search.meilisearch.key")
}

func TestValidateConfig_SensitiveFieldsMasked(t *testing.T) {
	t.Parallel()
	cfg := validBaseConfig(AppTypeHTTP)
	cfg.Mysql.Password = "super-secret"
	cfg.RedisURL = "redis://:mypass@host:6379/0"
	cfg.S3AccessKey = "AKIAIOSFODNN7EXAMPLE"
	cfg.S3SecretKey = "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY"
	cfg.Search.MeiliSearch.Key = "meili-master-key"

	fields, _, _ := validateConfig(&cfg, false)

	sensitiveNames := map[string]bool{
		"mysql.password":        true,
		"redis-url":             true,
		"s3-access-key":         true,
		"s3-secret-key":         true,
		"search.meilisearch.key": true,
	}

	for _, f := range fields {
		if sensitiveNames[f.Name] {
			require.Equal(t, "[SET]", f.Value,
				"sensitive field %q should be masked, got %q", f.Name, f.Value)
			// ensure actual secret never appears
			require.NotContains(t, f.Value, "secret")
			require.NotContains(t, f.Value, "pass")
			require.NotContains(t, f.Value, "EXAMPLE")
			require.NotContains(t, f.Value, "meili-master")
		}
	}
}

func TestValidateConfig_SourceDetectionWithEnv(t *testing.T) {
	t.Setenv("MYSQL_HOST", "db.stage.internal")

	cfg := validBaseConfig(AppTypeHTTP)
	cfg.Mysql.Host = "db.stage.internal"

	fields, _, _ := validateConfig(&cfg, true)

	for _, f := range fields {
		if f.Name == "mysql.host" {
			require.Equal(t, "env:MYSQL_HOST", f.Source,
				"mysql.host should be detected as env source")
			return
		}
	}
	t.Fatal("mysql.host field not found in diagnostics")
}

func TestValidateConfig_SourceDetectionFromFile(t *testing.T) {
	t.Parallel()
	cfg := validBaseConfig(AppTypeHTTP)

	fields, _, _ := validateConfig(&cfg, true)

	for _, f := range fields {
		if f.Name == "mysql.host" {
			require.Equal(t, "file", f.Source,
				"mysql.host should be detected as file source when fromFile=true and env not set")
			return
		}
	}
	t.Fatal("mysql.host field not found in diagnostics")
}

func TestValidateConfig_SourceDetectionDefault(t *testing.T) {
	t.Parallel()
	cfg := validBaseConfig(AppTypeHTTP)

	fields, _, _ := validateConfig(&cfg, false)

	for _, f := range fields {
		if f.Name == "mysql.host" {
			require.Equal(t, "default", f.Source,
				"mysql.host should be detected as default when fromFile=false and env not set")
			return
		}
	}
	t.Fatal("mysql.host field not found in diagnostics")
}

func TestValidateConfig_MaxConnWarning(t *testing.T) {
	t.Parallel()
	cfg := validBaseConfig(AppTypeHTTP)
	cfg.Mysql.MaxConn = 0

	_, _, warns := validateConfig(&cfg, false)
	require.Len(t, warns, 1)
	require.Contains(t, warns[0], "mysql.max-conn")
}

func TestFormatSummary(t *testing.T) {
	t.Parallel()
	fields := []fieldDiag{
		{Name: "mysql.host", Value: "127.0.0.1", Source: "default", Problem: ""},
		{Name: "mysql.password", Value: "[SET]", Source: "env:MYSQL_PASS", Problem: ""},
		{Name: "kafka.broker", Value: "(empty)", Source: "default", Problem: "required for canal"},
	}

	summary := formatSummary(fields)
	require.Contains(t, summary, "mysql.host")
	require.Contains(t, summary, "127.0.0.1")
	require.Contains(t, summary, "[default]")
	require.Contains(t, summary, "[SET]")
	require.Contains(t, summary, "[env:MYSQL_PASS]")
	require.Contains(t, summary, "!! required for canal")
	// must not contain any raw secret
	require.NotContains(t, summary, "secret")
}

func TestValidateConfig_Integration(t *testing.T) {
	t.Parallel()
	cfg := validBaseConfig(AppTypeHTTP)

	err := ValidateConfig(&cfg, false)
	require.NoError(t, err)
}

func TestValidateConfig_IntegrationError(t *testing.T) {
	t.Parallel()
	cfg := AppConfig{AppType: AppTypeCanal}

	err := ValidateConfig(&cfg, false)
	require.Error(t, err)
	require.Contains(t, err.Error(), "config validation failed")
}
