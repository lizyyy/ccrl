package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	defaultPort     = "3000"
	defaultIPv4     = "127.0.0.1"
	defaultBasePath = "/"
	healthEndpoint  = "api/health"
)

// hasExplicitPath reports whether rawURL contains a path component other than
// "" or "/".  For example "http://host:8080" returns false, while
// "http://host:8080/api/health" returns true.
func hasExplicitPath(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	return u.Path != "" && u.Path != "/"
}

// buildHealthURL constructs the health-check URL from the given parameters.
//
// Priority:
//  1. If overrideURL is non-empty it is returned as-is (after appending the
//     health endpoint when it doesn't already contain it).
//  2. If listenIPv4 is set (not "-" and not empty) -> http(s)://<ipv4>:<port>/<base>/<endpoint>
//  3. If listenIPv6 is set (not "-" and not empty) -> http(s)://[<ipv6>]:<port>/<base>/<endpoint>
//  4. If listenSocket is set (not "-" and not empty) -> http://unix/<endpoint>
//     (a placeholder; the real dialing is handled via a Unix-socket transport)
//
// scheme is "https" when useTLS is true, "http" otherwise.
func buildHealthURL(overrideURL, listenIPv4, listenIPv6, listenSocket, port, basePath, scheme string) string {
	// Normalise base path so it always starts with "/" and never ends with "/".
	basePath = "/" + strings.Trim(basePath, "/")
	if basePath == "/" {
		basePath = ""
	}
	endpoint := basePath + "/" + healthEndpoint

	// 1. Explicit override – used verbatim (trailing slash stripped).
	//    If the URL has no path (or just "/"), the standard endpoint is appended
	//    so users can point at a base URL like "http://proxy:8080".
	if overrideURL != "" {
		overrideURL = strings.TrimRight(overrideURL, "/")
		// Detect whether the user gave an explicit path beyond the host.
		// "http://host:port" or "http://host:port/" -> append endpoint
		// "http://host:port/some/path"             -> use as-is
		if hasExplicitPath(overrideURL) {
			return overrideURL
		}
		return overrideURL + endpoint
	}

	// 2. IPv4
	if listenIPv4 != "" && listenIPv4 != "-" {
		return fmt.Sprintf("%s://%s:%s%s", scheme, listenIPv4, port, endpoint)
	}

	// 3. IPv6
	if listenIPv6 != "" && listenIPv6 != "-" {
		return fmt.Sprintf("%s://[%s]:%s%s", scheme, listenIPv6, port, endpoint)
	}

	// 4. Unix socket (placeholder URL – actual dialing uses a custom transport)
	if listenSocket != "" && listenSocket != "-" {
		return fmt.Sprintf("http://unix%s", endpoint)
	}

	// Absolute fallback (should not happen when config validation is in place)
	return fmt.Sprintf("%s://%s:%s%s", scheme, defaultIPv4, port, endpoint)
}

func envOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	overrideURL := os.Getenv("WAKAPI_HEALTHCHECK_URL")
	listenIPv4 := os.Getenv("WAKAPI_LISTEN_IPV4")
	listenIPv6 := os.Getenv("WAKAPI_LISTEN_IPV6")
	listenSocket := os.Getenv("WAKAPI_LISTEN_SOCKET")
	port := envOrDefault("WAKAPI_PORT", defaultPort)
	basePath := envOrDefault("WAKAPI_BASE_PATH", defaultBasePath)

	useTLS := os.Getenv("WAKAPI_TLS_CERT_PATH") != "" && os.Getenv("WAKAPI_TLS_KEY_PATH") != ""
	scheme := "http"
	if useTLS {
		scheme = "https"
	}

	url := buildHealthURL(overrideURL, listenIPv4, listenIPv6, listenSocket, port, basePath, scheme)

	client := http.Client{
		Timeout: 2 * time.Second,
	}

	// When targeting a Unix socket, install a custom transport that dials
	// the socket path instead of a TCP address.
	if listenSocket != "" && listenSocket != "-" && overrideURL == "" {
		socketPath := listenSocket
		client.Transport = &http.Transport{
			DialContext: func(_ context.Context, _, _ string) (net.Conn, error) {
				return net.DialTimeout("unix", socketPath, 2*time.Second)
			},
		}
	}

	resp, err := client.Get(url)
	if err != nil {
		fmt.Printf("Healthcheck failed: %v\n", err)
		os.Exit(1)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		fmt.Printf("Healthcheck returned status: %d\n", resp.StatusCode)
		os.Exit(1)
	}

	os.Exit(0)
}
