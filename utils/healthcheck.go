package utils

import "fmt"

// BuildHealthcheckURL constructs the healthcheck target URL.
//
// Priority:
//  1. healthcheckURL – used as-is when non-empty (full custom URL).
//  2. listenIPv4 / listenIPv6 + port – derived from server bind config.
//     Wildcard addresses (0.0.0.0, ::) are mapped to their loopback equivalents.
//     IPv4 is preferred when available; IPv6 is used when IPv4 is disabled ("-").
//  3. Falls back to http://127.0.0.1:{port}/api/health.
func BuildHealthcheckURL(healthcheckURL, listenIPv4, listenIPv6, port string) string {
	if healthcheckURL != "" {
		return healthcheckURL
	}

	if port == "" {
		port = "3000"
	}

	// IPv4 available?
	if listenIPv4 != "-" {
		host := listenIPv4
		if host == "" || host == "0.0.0.0" {
			host = "127.0.0.1"
		}
		return fmt.Sprintf("http://%s:%s/api/health", host, port)
	}

	// IPv4 disabled – try IPv6
	if listenIPv6 != "" && listenIPv6 != "-" {
		host := listenIPv6
		if host == "::" {
			host = "::1"
		}
		return fmt.Sprintf("http://[%s]:%s/api/health", host, port)
	}

	// Fallback (should not normally happen – config validation rejects this)
	return fmt.Sprintf("http://127.0.0.1:%s/api/health", port)
}
