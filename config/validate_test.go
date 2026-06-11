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
	"os"
	"strings"
	"testing"
	"time"
)

// helper: set env vars for the duration of a test, then restore them.
func setEnvs(t *testing.T, envs map[string]string) {
	t.Helper()
	for k, v := range envs {
		t.Setenv(k, v)
	}
}

// validCfg returns an AppConfig with all required fields populated so that
// Validate produces zero warnings. Tests can override individual fields.
func validCfg() AppConfig {
	var cfg AppConfig
	cfg.RedisURL = "redis://127.0.0.1:6379/0"
	cfg.Mysql.Host = "127.0.0.1"
	cfg.Mysql.Port = "3306"
	cfg.Mysql.UserName = "user"
	cfg.Mysql.Password = "password"
	cfg.Mysql.Database = "bangumi"
	cfg.Mysql.MaxConn = 4
	cfg.HTTP.Host = "127.0.0.1"
	cfg.HTTP.Port = 3000
	cfg.RateLimit.LimitWindow = 10 * time.Minute
	cfg.RateLimit.LimitCount = 3000
	cfg.AppType = AppTypeHTTP
	return cfg
}

func TestValidate_SourceDetection_EnvSet(t *testing.T) {
	setEnvs(t, map[string]string{
		"REDIS_URI":   "redis://custom:6379/1",
		"MYSQL_HOST":  "db.example.com",
		"KAFKA_BROKER": "kafka:9092",
	})

	cfg := AppConfig{}
	cfg.RedisURL = "redis://custom:6379/1"
	cfg.Mysql.Host = "db.example.com"
	cfg.Kafka.Broker = "kafka:9092"
	cfg.HTTP.Port = 3000
	cfg.Mysql.MaxConn = 4
	cfg.RateLimit.LimitWindow = 10 * time.Minute
	cfg.RateLimit.LimitCount = 3000

	result := Validate(cfg, false)

	assertFieldSource(t, result, "RedisURL", SourceEnv)
	assertFieldSource(t, result, "Mysql.Host", SourceEnv)
	assertFieldSource(t, result, "Kafka.Broker", SourceEnv)
}

func TestValidate_SourceDetection_Default(t *testing.T) {
	// Ensure no env vars leak from the host environment.
	for _, env := range []string{
		"REDIS_URI", "MYSQL_HOST", "MYSQL_PORT", "MYSQL_USER",
		"MYSQL_PASS", "MYSQL_DB", "HTTP_HOST", "HTTP_PORT",
		"KAFKA_BROKER", "MEILISEARCH_URL", "MEILISEARCH_KEY",
		"S3_ENTRY_POINT", "S3_ACCESS_KEY", "S3_SECRET_KEY",
		"MYSQL_MAX_CONNECTION", "RATE_LIMIT_LONG_TIME",
		"RATE_LIMIT_WINDOW", "RATE_LIMIT_COUNT",
		"MEILISEARCH_REQUEST_TIMEOUT", "SLOW_SQL_DURATION",
		"S3_IMAGE_RESIZE_BUCKET",
	} {
		os.Unsetenv(env)
	}

	cfg := AppConfig{}
	cfg.RedisURL = "redis://127.0.0.1:6379/0" // matches env-default
	cfg.HTTP.Port = 3000                       // matches env-default
	cfg.Mysql.MaxConn = 4
	cfg.RateLimit.LimitWindow = 10 * time.Minute
	cfg.RateLimit.LimitCount = 3000

	result := Validate(cfg, false)

	// RedisURL has env-default "redis://127.0.0.1:6379/0" and no env set → default.
	assertFieldSource(t, result, "RedisURL", SourceDefault)
	assertFieldSource(t, result, "HTTP.Port", SourceDefault)
}

func TestValidate_SourceDetection_File(t *testing.T) {
	// Clear env vars so source is detected as "file".
	for _, env := range []string{"MYSQL_HOST", "KAFKA_BROKER"} {
		os.Unsetenv(env)
	}

	cfg := AppConfig{}
	cfg.Mysql.Host = "file-db-host"
	cfg.Kafka.Broker = "file-kafka:9092"
	cfg.HTTP.Port = 3000
	cfg.Mysql.MaxConn = 4
	cfg.RateLimit.LimitWindow = 10 * time.Minute
	cfg.RateLimit.LimitCount = 3000

	result := Validate(cfg, true)

	assertFieldSource(t, result, "Mysql.Host", SourceFile)
	assertFieldSource(t, result, "Kafka.Broker", SourceFile)
}

func TestValidate_SourceDetection_Missing(t *testing.T) {
	// MEILISEARCH_URL has env tag but no default and no env set → missing.
	os.Unsetenv("MEILISEARCH_URL")
	os.Unsetenv("MEILISEARCH_KEY")
	os.Unsetenv("KAFKA_BROKER")
	os.Unsetenv("S3_ENTRY_POINT")
	os.Unsetenv("S3_ACCESS_KEY")
	os.Unsetenv("S3_SECRET_KEY")

	cfg := AppConfig{}
	cfg.HTTP.Port = 3000
	cfg.Mysql.MaxConn = 4
	cfg.RateLimit.LimitWindow = 10 * time.Minute
	cfg.RateLimit.LimitCount = 3000

	result := Validate(cfg, false)

	assertFieldSource(t, result, "Search.MeiliSearch.URL", SourceMissing)
	assertFieldSource(t, result, "Search.MeiliSearch.Key", SourceMissing)
	assertFieldSource(t, result, "Kafka.Broker", SourceMissing)
}

func TestValidate_SensitiveMasking(t *testing.T) {
	setEnvs(t, map[string]string{
		"MYSQL_PASS":     "super-secret-password",
		"MEILISEARCH_KEY": "search-api-key-12345",
		"S3_ACCESS_KEY":  "AKIAIOSFODNN7EXAMPLE",
		"S3_SECRET_KEY":  "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY",
	})

	cfg := AppConfig{}
	cfg.Mysql.Password = "super-secret-password"
	cfg.Search.MeiliSearch.Key = "search-api-key-12345"
	cfg.S3AccessKey = "AKIAIOSFODNN7EXAMPLE"
	cfg.S3SecretKey = "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY"
	cfg.HTTP.Port = 3000
	cfg.Mysql.MaxConn = 4
	cfg.RateLimit.LimitWindow = 10 * time.Minute
	cfg.RateLimit.LimitCount = 3000

	result := Validate(cfg, false)
	log := result.FormatLog()

	// Secrets must never appear in the log output.
	for _, secret := range []string{
		"super-secret-password",
		"search-api-key-12345",
		"AKIAIOSFODNN7EXAMPLE",
		"wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY",
	} {
		if strings.Contains(log, secret) {
			t.Errorf("secret %q leaked in log output", secret)
		}
	}

	// Masked fields should show "***".
	assertFieldDisplay(t, result, "Mysql.Password", "***")
	assertFieldDisplay(t, result, "Search.MeiliSearch.Key", "***")
	assertFieldDisplay(t, result, "S3AccessKey", "***")
	assertFieldDisplay(t, result, "S3SecretKey", "***")
}

func TestValidate_SemanticChecks_InvalidPort(t *testing.T) {
	cfg := validCfg()
	cfg.HTTP.Port = 0 // invalid

	result := Validate(cfg, false)

	assertHasWarning(t, result, "HTTP.Port")
}

func TestValidate_SemanticChecks_PortOutOfRange(t *testing.T) {
	cfg := validCfg()
	cfg.HTTP.Port = 70000 // > 65535

	result := Validate(cfg, false)

	assertHasWarning(t, result, "HTTP.Port")
}

func TestValidate_SemanticChecks_MaxConn(t *testing.T) {
	cfg := validCfg()
	cfg.Mysql.MaxConn = 0 // invalid

	result := Validate(cfg, false)

	assertHasWarning(t, result, "Mysql.MaxConn")
}

func TestValidate_SemanticChecks_CanalKafka(t *testing.T) {
	os.Unsetenv("KAFKA_BROKER")

	cfg := validCfg()
	cfg.AppType = AppTypeCanal
	cfg.Kafka.Broker = "" // clear for canal test
	cfg.Kafka.Topics = nil

	result := Validate(cfg, false)

	assertHasWarning(t, result, "Kafka.Broker")
	assertHasWarning(t, result, "Kafka.Topics")
}

func TestValidate_SemanticChecks_CanalKafka_OK(t *testing.T) {
	cfg := validCfg()
	cfg.AppType = AppTypeCanal
	cfg.Kafka.Broker = "kafka:9092"
	cfg.Kafka.Topics = []string{"topic1"}

	result := Validate(cfg, false)

	assertNoWarning(t, result, "Kafka.Broker")
	assertNoWarning(t, result, "Kafka.Topics")
}

func TestValidate_HTTPMode_NoKafkaWarning(t *testing.T) {
	os.Unsetenv("KAFKA_BROKER")

	cfg := validCfg()
	cfg.AppType = AppTypeHTTP

	result := Validate(cfg, false)

	// In HTTP mode, missing Kafka broker should NOT produce a warning.
	assertNoWarning(t, result, "Kafka.Broker")
}

func TestValidate_NegativeDuration(t *testing.T) {
	cfg := validCfg()
	cfg.Mysql.MaxIdleTime = -1 * time.Hour

	result := Validate(cfg, false)

	assertHasWarning(t, result, "Mysql.MaxIdleTime")
}

func TestValidate_EnvSetToEmpty_IsMissing(t *testing.T) {
	setEnvs(t, map[string]string{
		"KAFKA_BROKER": "", // explicitly empty
	})

	cfg := validCfg()
	cfg.Kafka.Broker = "" // zero because env is empty

	result := Validate(cfg, false)

	assertFieldSource(t, result, "Kafka.Broker", SourceMissing)
}

func TestValidate_AllGood_NoWarnings(t *testing.T) {
	cfg := validCfg()

	result := Validate(cfg, false)

	if len(result.Warnings) != 0 {
		t.Errorf("expected no warnings, got: %v", result.Warnings)
	}
}

func TestValidate_FormatLog_ContainsFieldInfo(t *testing.T) {
	cfg := AppConfig{}
	cfg.HTTP.Port = 3000
	cfg.Mysql.MaxConn = 4
	cfg.Mysql.Host = "my-db-host"
	cfg.RateLimit.LimitWindow = 10 * time.Minute
	cfg.RateLimit.LimitCount = 3000

	result := Validate(cfg, false)
	log := result.FormatLog()

	// Should contain field names and values.
	if !strings.Contains(log, "Mysql.Host") {
		t.Error("expected log to contain Mysql.Host")
	}
	if !strings.Contains(log, "my-db-host") {
		t.Error("expected log to contain the actual host value")
	}
	if !strings.Contains(log, "Config Validation Summary") {
		t.Error("expected log to contain header")
	}
}

func TestIsSensitive(t *testing.T) {
	cases := []struct {
		name   string
		expect bool
	}{
		{"Password", true},
		{"Mysql.Password", true},
		{"S3SecretKey", true},
		{"S3AccessKey", true},
		{"MeiliSearch.Key", true},
		{"Host", false},
		{"Port", false},
		{"Database", false},
		{"RedisURL", false},
		{"Broker", false},
	}
	for _, tc := range cases {
		if got := isSensitive(tc.name); got != tc.expect {
			t.Errorf("isSensitive(%q) = %v, want %v", tc.name, got, tc.expect)
		}
	}
}

// --- helpers ---

func findField(result ValidateResult, name string) *FieldSummary {
	for i := range result.Fields {
		if result.Fields[i].Name == name {
			return &result.Fields[i]
		}
	}
	return nil
}

func assertFieldSource(t *testing.T, result ValidateResult, name string, expected FieldSource) {
	t.Helper()
	f := findField(result, name)
	if f == nil {
		t.Fatalf("field %q not found in validation result", name)
	}
	if f.Source != expected {
		t.Errorf("field %q: source = %q, want %q (env=%q, display=%q)",
			name, f.Source, expected, f.EnvVar, f.Display)
	}
}

func assertFieldDisplay(t *testing.T, result ValidateResult, name string, expected string) {
	t.Helper()
	f := findField(result, name)
	if f == nil {
		t.Fatalf("field %q not found in validation result", name)
	}
	if f.Display != expected {
		t.Errorf("field %q: display = %q, want %q", name, f.Display, expected)
	}
}

func assertHasWarning(t *testing.T, result ValidateResult, substring string) {
	t.Helper()
	for _, w := range result.Warnings {
		if strings.Contains(w, substring) {
			return
		}
	}
	t.Errorf("expected warning containing %q, got warnings: %v", substring, result.Warnings)
}

func assertNoWarning(t *testing.T, result ValidateResult, substring string) {
	t.Helper()
	for _, w := range result.Warnings {
		if strings.Contains(w, substring) {
			t.Errorf("expected no warning containing %q, but found: %q", substring, w)
		}
	}
}
