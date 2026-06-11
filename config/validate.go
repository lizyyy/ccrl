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
	"fmt"
	"os"
	"strconv"
	"strings"

	"go.uber.org/zap"

	"github.com/bangumi/server/internal/pkg/logger"
)

// fieldDiag holds diagnostic info for a single config field.
type fieldDiag struct {
	Name    string // display name, e.g. "mysql.host"
	Value   string // masked if sensitive
	Source  string // "env:VAR_NAME", "file", or "default"
	Problem string // empty means OK
}

// maskValue returns a safe display value. Sensitive fields show "[SET]" or "[EMPTY]".
func maskValue(value string, sensitive bool) string {
	if sensitive {
		if value == "" {
			return "[EMPTY]"
		}
		return "[SET]"
	}
	if value == "" {
		return "(empty)"
	}
	return value
}

// detectSource determines the origin of a config value.
func detectSource(envVar string, fromFile bool) string {
	if envVar != "" {
		if _, ok := os.LookupEnv(envVar); ok {
			return "env:" + envVar
		}
	}
	if fromFile {
		return "file"
	}
	return "default"
}

// validateConfig inspects all key fields and returns diagnostics.
func validateConfig(cfg *AppConfig, fromFile bool) (fields []fieldDiag, errs []string, warns []string) {
	addField := func(name, envVar, value string, sensitive bool) *fieldDiag {
		f := fieldDiag{
			Name:   name,
			Value:  maskValue(value, sensitive),
			Source: detectSource(envVar, fromFile),
		}
		fields = append(fields, f)
		return &fields[len(fields)-1]
	}

	requireField := func(name, envVar, value string, sensitive bool) {
		f := addField(name, envVar, value, sensitive)
		if value == "" {
			f.Problem = "required but empty"
			errs = append(errs, fmt.Sprintf("%s: required but empty (source: %s)", name, f.Source))
		}
	}

	// ---- MySQL ----
	requireField("mysql.host", "MYSQL_HOST", cfg.Mysql.Host, false)
	requireField("mysql.port", "MYSQL_PORT", cfg.Mysql.Port, false)
	requireField("mysql.user-name", "MYSQL_USER", cfg.Mysql.UserName, false)
	requireField("mysql.password", "MYSQL_PASS", cfg.Mysql.Password, true)
	requireField("mysql.database", "MYSQL_DB", cfg.Mysql.Database, false)

	if f := addField("mysql.max-conn", "MYSQL_MAX_CONNECTION",
		strconv.Itoa(cfg.Mysql.MaxConn), false); cfg.Mysql.MaxConn <= 0 {
		f.Problem = "must be positive"
		warns = append(warns, fmt.Sprintf("mysql.max-conn: must be positive, got %d", cfg.Mysql.MaxConn))
	}

	// ---- Redis ----
	requireField("redis-url", "REDIS_URI", cfg.RedisURL, true)

	// ---- HTTP ----
	addField("http.host", "HTTP_HOST", cfg.HTTP.Host, false)
	if f := addField("http.port", "HTTP_PORT",
		strconv.Itoa(cfg.HTTP.Port), false); cfg.HTTP.Port < 1 || cfg.HTTP.Port > 65535 {
		f.Problem = "port out of range (1-65535)"
		errs = append(errs, fmt.Sprintf("http.port: out of range (1-65535), got %d", cfg.HTTP.Port))
	}

	// ---- Kafka ----
	if f := addField("kafka.broker", "KAFKA_BROKER", cfg.Kafka.Broker, false); cfg.AppType == AppTypeCanal && cfg.Kafka.Broker == "" {
		f.Problem = "required for canal"
		errs = append(errs, fmt.Sprintf("kafka.broker: required for canal (source: %s)", f.Source))
	}

	topicVal := strings.Join(cfg.Kafka.Topics, ",")
	if f := addField("kafka.topics", "", topicVal, false); cfg.AppType == AppTypeCanal && len(cfg.Kafka.Topics) == 0 {
		f.Problem = "required for canal"
		errs = append(errs, fmt.Sprintf("kafka.topics: required for canal (source: %s)", f.Source))
	}

	// ---- MeiliSearch ----
	addField("search.meilisearch.url", "MEILISEARCH_URL", cfg.Search.MeiliSearch.URL, false)
	if f := addField("search.meilisearch.key", "MEILISEARCH_KEY",
		cfg.Search.MeiliSearch.Key, true); cfg.Search.MeiliSearch.URL != "" && cfg.Search.MeiliSearch.Key == "" {
		f.Problem = "URL is set but key is empty"
		warns = append(warns, "search.meilisearch.key: URL is set but key is empty")
	}
	addField("search.meilisearch.timeout", "MEILISEARCH_REQUEST_TIMEOUT",
		cfg.Search.MeiliSearch.Timeout.String(), false)

	// ---- S3 ----
	addField("s3-entry-point", "S3_ENTRY_POINT", cfg.S3EntryPoint, false)
	if f := addField("s3-access-key", "S3_ACCESS_KEY", cfg.S3AccessKey, true); cfg.S3EntryPoint != "" && cfg.S3AccessKey == "" {
		f.Problem = "S3 endpoint is set but access key is empty"
		warns = append(warns, "s3-access-key: S3 endpoint is set but access key is empty")
	}
	if f := addField("s3-secret-key", "S3_SECRET_KEY", cfg.S3SecretKey, true); cfg.S3EntryPoint != "" && cfg.S3SecretKey == "" {
		f.Problem = "S3 endpoint is set but secret key is empty"
		warns = append(warns, "s3-secret-key: S3 endpoint is set but secret key is empty")
	}
	addField("s3-image-resize-bucket", "S3_IMAGE_RESIZE_BUCKET", cfg.S3ImageResizeBucket, false)

	// ---- Rate Limit ----
	addField("rate-limit.long-time", "RATE_LIMIT_LONG_TIME", cfg.RateLimit.LimitLongTime.String(), false)
	addField("rate-limit.window", "RATE_LIMIT_WINDOW", cfg.RateLimit.LimitWindow.String(), false)
	addField("rate-limit.count", "RATE_LIMIT_COUNT",
		strconv.FormatUint(uint64(cfg.RateLimit.LimitCount), 10), false)

	return fields, errs, warns
}

// formatSummary builds a human-readable table of all config fields.
func formatSummary(fields []fieldDiag) string {
	var sb strings.Builder
	sb.WriteString("\n")
	for _, f := range fields {
		line := fmt.Sprintf("  %-35s = %-20s [%s]", f.Name, f.Value, f.Source)
		if f.Problem != "" {
			line += "  !! " + f.Problem
		}
		sb.WriteString(line)
		sb.WriteString("\n")
	}
	return sb.String()
}

// ValidateConfig validates the config, logs a diagnostic summary, and returns
// an error if any required field is missing or invalid.
// Sensitive values (passwords, keys, tokens) are never printed.
func ValidateConfig(cfg *AppConfig, fromFile bool) error {
	fields, errs, warns := validateConfig(cfg, fromFile)
	summary := formatSummary(fields)

	logger.Info("config diagnostic summary"+summary,
		zap.String("app-type", cfg.AppType),
		zap.Int("errors", len(errs)),
		zap.Int("warnings", len(warns)),
	)

	for _, w := range warns {
		logger.Warn("config: " + w)
	}

	if len(errs) > 0 {
		return fmt.Errorf("config validation failed:\n  %s", strings.Join(errs, "\n  "))
	}
	return nil
}
