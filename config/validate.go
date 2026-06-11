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
	"reflect"
	"strings"
	"time"
)

// FieldSource describes where a config field value originated from.
type FieldSource string

const (
	SourceEnv     FieldSource = "env"
	SourceFile    FieldSource = "file"
	SourceDefault FieldSource = "default"
	SourceMissing FieldSource = "missing"
)

// FieldSummary is a single field's validation snapshot.
type FieldSummary struct {
	Name      string      // dotted path, e.g. "Mysql.Host"
	Source    FieldSource // where the value came from
	EnvVar    string      // env var name (empty if no env tag)
	Display   string      // masked display value, safe for logging
	Issue     string      // non-empty when the field has a problem
}

// ValidateResult holds the full validation output.
type ValidateResult struct {
	Fields   []FieldSummary
	Warnings []string // human-readable problem descriptions
}

// sensitiveParts are lower-case substrings in a field name that indicate a secret.
var sensitiveParts = []string{
	"password", "pass", "secret", "key", "token",
}

// isSensitive reports whether a struct field should be masked in log output.
func isSensitive(fieldName string) bool {
	lower := strings.ToLower(fieldName)
	for _, s := range sensitiveParts {
		if strings.Contains(lower, s) {
			return true
		}
	}
	return false
}

// mask returns "***" for sensitive values, otherwise a truncated representation.
func mask(val any, sensitive bool) string {
	if sensitive {
		return "***"
	}
	return fmt.Sprintf("%v", val)
}

// Validate inspects cfg via reflection and returns a summary of field states.
// fileUsed indicates whether a TOML config file was loaded (vs. env-only).
func Validate(cfg AppConfig, fileUsed bool) ValidateResult {
	var result ValidateResult
	walkStruct(reflect.ValueOf(cfg), "", fileUsed, &result)

	// Run cross-field / semantic checks.
	semanticChecks(cfg, &result)

	return result
}

// walkStruct recursively visits every exported field of a struct value.
func walkStruct(v reflect.Value, prefix string, fileUsed bool, result *ValidateResult) {
	t := v.Type()
	for i := 0; i < t.NumField(); i++ {
		sf := t.Field(i)
		if !sf.IsExported() {
			continue
		}

		fieldName := sf.Name
		if prefix != "" {
			fieldName = prefix + "." + sf.Name
		}

		fv := v.Field(i)

		// Recurse into nested structs (but not time.Duration which is int64).
		if sf.Type.Kind() == reflect.Struct && sf.Type != reflect.TypeOf(time.Duration(0)) {
			walkStruct(fv, fieldName, fileUsed, result)
			continue
		}

		fs := FieldSummary{Name: fieldName}

		envTag := sf.Tag.Get("env")
		defaultTag := sf.Tag.Get("env-default")
		fs.EnvVar = envTag

		// Determine source.
		fs.Source = resolveSource(fv, envTag, defaultTag, fileUsed)

		// Masked display.
		sensitive := isSensitive(fieldName)
		if fv.Kind() == reflect.Slice {
			fs.Display = maskSlice(fv, sensitive)
		} else {
			fs.Display = mask(fv.Interface(), sensitive)
		}

		// Field-level validation.
		fs.Issue = fieldIssue(sf, fv, fs.Source)
		if fs.Issue != "" {
			result.Warnings = append(result.Warnings, fmt.Sprintf("%s: %s", fieldName, fs.Issue))
		}

		result.Fields = append(result.Fields, fs)
	}
}

// resolveSource figures out where a field's value originated.
func resolveSource(fv reflect.Value, envTag, defaultTag string, fileUsed bool) FieldSource {
	isZero := fv.IsZero()

	// Check if the env var is actually set in the process environment.
	envSet := false
	if envTag != "" {
		_, envSet = os.LookupEnv(envTag)
	}

	switch {
	case envSet && !isZero:
		return SourceEnv
	case envSet && isZero:
		// Env var is explicitly set to empty — treat as missing.
		return SourceMissing
	case !envSet && !isZero && fileUsed:
		// Value present, env not set, file was loaded → from file or its default.
		if defaultTag != "" && fmt.Sprintf("%v", fv.Interface()) == defaultTag {
			return SourceDefault
		}
		return SourceFile
	case !envSet && !isZero && !fileUsed:
		// No file, env not set, but value present → must be from env-default.
		if defaultTag != "" {
			return SourceDefault
		}
		return SourceEnv // set by some other means
	case isZero && defaultTag == "":
		return SourceMissing
	case isZero && defaultTag != "":
		return SourceDefault
	default:
		return SourceDefault
	}
}

func maskSlice(fv reflect.Value, sensitive bool) string {
	if sensitive {
		return "***"
	}
	if fv.Len() == 0 {
		return "[]"
	}
	parts := make([]string, fv.Len())
	for i := 0; i < fv.Len(); i++ {
		parts[i] = fmt.Sprintf("%v", fv.Index(i).Interface())
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// fieldIssue checks a single field for type-level problems (not missing-value).
// Missing-value warnings are handled in semanticChecks where we know the app type
// and can decide which fields are actually required.
func fieldIssue(sf reflect.StructField, fv reflect.Value, src FieldSource) string {
	// Duration must be non-negative.
	if sf.Type == reflect.TypeOf(time.Duration(0)) {
		if d := fv.Interface().(time.Duration); d < 0 {
			return fmt.Sprintf("duration must be non-negative, got %s", d)
		}
	}

	return ""
}

// semanticChecks performs cross-field or app-type-aware validation.
func semanticChecks(cfg AppConfig, result *ValidateResult) {
	// HTTP port range.
	if cfg.HTTP.Port <= 0 || cfg.HTTP.Port > 65535 {
		msg := fmt.Sprintf("HTTP.Port: port %d is out of valid range (1-65535)", cfg.HTTP.Port)
		result.Warnings = append(result.Warnings, msg)
	}

	// MySQL max connections.
	if cfg.Mysql.MaxConn <= 0 {
		result.Warnings = append(result.Warnings, "Mysql.MaxConn: must be > 0")
	}

	// Rate-limit sanity.
	if cfg.RateLimit.LimitWindow <= 0 {
		result.Warnings = append(result.Warnings, "RateLimit.LimitWindow: must be > 0")
	}
	if cfg.RateLimit.LimitCount == 0 {
		result.Warnings = append(result.Warnings, "RateLimit.LimitCount: must be > 0")
	}

	// Required fields for all app types.
	requiredString := []struct {
		name, val string
	}{
		{"RedisURL", cfg.RedisURL},
		{"Mysql.Host", cfg.Mysql.Host},
		{"Mysql.Port", cfg.Mysql.Port},
		{"Mysql.UserName", cfg.Mysql.UserName},
		{"Mysql.Database", cfg.Mysql.Database},
	}
	for _, f := range requiredString {
		if f.val == "" {
			result.Warnings = append(result.Warnings,
				fmt.Sprintf("%s: required but empty", f.name))
		}
	}

	// Canal-specific: Kafka broker and topics are required.
	if cfg.AppType == AppTypeCanal {
		if cfg.Kafka.Broker == "" {
			result.Warnings = append(result.Warnings, "Kafka.Broker: required for canal mode but empty")
		}
		if len(cfg.Kafka.Topics) == 0 {
			result.Warnings = append(result.Warnings, "Kafka.Topics: required for canal mode but empty")
		}
	}
}

// FormatLog returns a human-readable, secret-safe summary suitable for structured logging.
func (r ValidateResult) FormatLog() string {
	var b strings.Builder
	b.WriteString("=== Config Validation Summary ===\n")
	for _, f := range r.Fields {
		line := fmt.Sprintf("  %-35s  source=%-8s  value=%s", f.Name, f.Source, f.Display)
		if f.EnvVar != "" {
			line += fmt.Sprintf("  env=%s", f.EnvVar)
		}
		if f.Issue != "" {
			line += fmt.Sprintf("  ⚠ %s", f.Issue)
		}
		b.WriteString(line + "\n")
	}
	if len(r.Warnings) > 0 {
		b.WriteString("\nWarnings:\n")
		for _, w := range r.Warnings {
			b.WriteString("  - " + w + "\n")
		}
	} else {
		b.WriteString("\nAll checks passed.\n")
	}
	b.WriteString("=================================")
	return b.String()
}
