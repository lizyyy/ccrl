#!/usr/bin/env bats

load shared-functions
load '../../node_modules/bats-support/load'
load '../../node_modules/bats-assert/load'

# Extract display_masked_url() from bin/n so we can unit-test it without
# running the whole script.
function load_display_masked_url() {
  eval "$(sed -n '/^display_masked_url()/,/^}/p' "${BATS_TEST_DIRNAME}/../../bin/n")"
}

function setup() {
  unset_n_env
  load_display_masked_url
  export PATH="${BATS_TEST_DIRNAME}/../../bin:${PATH}"
}

# ---------------------------------------------------------------------------
# Unit tests for display_masked_url
# ---------------------------------------------------------------------------

@test "display_masked_url: masks user:password in https URL" {
  run display_masked_url "https://alice:s3cret@proxy.example.com:8080"
  assert_output "https://****@proxy.example.com:8080"
  refute_output --partial "s3cret"
  refute_output --partial "alice"
}

@test "display_masked_url: masks user:password in http URL" {
  run display_masked_url "http://bob:hunter2@proxy.local:3128"
  assert_output "http://****@proxy.local:3128"
  refute_output --partial "hunter2"
}

@test "display_masked_url: masks user:password in socks5 URL" {
  run display_masked_url "socks5://admin:P%40ssw0rd@socks.example.com:1080"
  assert_output "socks5://****@socks.example.com:1080"
  refute_output --partial "P%40ssw0rd"
}

@test "display_masked_url: leaves URL without credentials unchanged" {
  run display_masked_url "https://proxy.example.com:8080"
  assert_output "https://proxy.example.com:8080"
}

@test "display_masked_url: preserves host and port after masking" {
  run display_masked_url "https://user:pass@proxy.example.com:8080/path"
  assert_output --partial "proxy.example.com:8080"
  assert_output --partial "https://"
  refute_output --partial "pass"
}

# ---------------------------------------------------------------------------
# Integration tests: n doctor proxy section must not leak credentials
# ---------------------------------------------------------------------------

@test "n doctor: http_proxy password is masked" {
  export http_proxy="http://alice:s3cret@proxy.example.com:3128"
  run n doctor
  refute_output --partial "s3cret"
  assert_output --partial "proxy.example.com:3128"
}

@test "n doctor: https_proxy password is masked" {
  export https_proxy="https://bob:hunter2@proxy.local:8080"
  run n doctor
  refute_output --partial "hunter2"
  assert_output --partial "proxy.local:8080"
}

@test "n doctor: HTTP_PROXY password is masked" {
  export HTTP_PROXY="http://carol:topsecret@proxy.corp:9090"
  run n doctor
  refute_output --partial "topsecret"
  assert_output --partial "proxy.corp:9090"
}

@test "n doctor: HTTPS_PROXY password is masked" {
  export HTTPS_PROXY="https://dave:p%40ss@secure.proxy:443"
  run n doctor
  refute_output --partial "p%40ss"
  assert_output --partial "secure.proxy:443"
}

@test "n doctor: ALL_PROXY (socks5) password is masked" {
  export ALL_PROXY="socks5://eve:mysecret@socks.proxy:1080"
  run n doctor
  refute_output --partial "mysecret"
  assert_output --partial "socks.proxy:1080"
}

@test "n doctor: all_proxy (lowercase, socks5) password is masked" {
  export all_proxy="socks5://frank:hidden@lower.proxy:1080"
  run n doctor
  refute_output --partial "hidden"
  assert_output --partial "lower.proxy:1080"
}

@test "n doctor: proxy URL without credentials is shown as-is" {
  export http_proxy="http://plain.proxy:3128"
  run n doctor
  assert_output --partial "http_proxy: http://plain.proxy:3128"
}

@test "n doctor: no raw password appears anywhere in output" {
  local PASSWORD="Sup3rS3cretPassw0rd"
  export http_proxy="http://user:${PASSWORD}@proxy1.example.com:3128"
  export https_proxy="https://admin:${PASSWORD}@proxy2.example.com:8080"
  export HTTP_PROXY="http://root:${PASSWORD}@proxy3.example.com:9090"
  export HTTPS_PROXY="https://test:${PASSWORD}@proxy4.example.com:443"
  export ALL_PROXY="socks5://socks:${PASSWORD}@proxy5.example.com:1080"
  export all_proxy="socks5://lower:${PASSWORD}@proxy6.example.com:1080"
  run n doctor
  refute_output --partial "${PASSWORD}"
  # but host:port should still be visible
  assert_output --partial "proxy1.example.com:3128"
  assert_output --partial "proxy2.example.com:8080"
  assert_output --partial "proxy5.example.com:1080"
}
