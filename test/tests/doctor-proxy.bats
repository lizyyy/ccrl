#!/usr/bin/env bats

load shared-functions
load '../../node_modules/bats-support/load'
load '../../node_modules/bats-assert/load'


# `n doctor` reports the proxy environment variables. The credentials in a
# proxy URL must be masked so the diagnostics are safe to paste into a bug
# report, while protocol/host/port stay visible for troubleshooting.
#
# `n doctor` ends with a mirror-reachability network check that honours the
# proxy variables. Each test points the mirror at a local unreachable address
# and sets `no_proxy` so that check fails fast without dialing the fake proxy,
# keeping the tests quick and offline-safe. `run` captures stdout+stderr, so
# the refute also guards the verbose mirror-failure branch.

UNREACHABLE_MIRROR="http://127.0.0.1:59999"
NO_PROXY_HOSTS="127.0.0.1,localhost"


function setup() {
  unset_n_env
  setup_tmp_prefix
}


function teardown() {
  [[ -n "${TMP_PREFIX_DIR}" ]] && rm -rf "${TMP_PREFIX_DIR}"
}


@test "doctor masks the password in lowercase http_proxy" {
  run env no_proxy="${NO_PROXY_HOSTS}" N_NODE_MIRROR="${UNREACHABLE_MIRROR}" \
    http_proxy="http://alice:lc-http-pw-DONOTLEAK@proxy.example.com:8080" \
    n doctor

  refute_output --partial "lc-http-pw-DONOTLEAK"
  assert_output --partial "http_proxy: http://alice:****@proxy.example.com:8080"
}


@test "doctor masks the password in lowercase https_proxy" {
  run env no_proxy="${NO_PROXY_HOSTS}" N_NODE_MIRROR="${UNREACHABLE_MIRROR}" \
    https_proxy="https://alice:lc-https-pw-DONOTLEAK@proxy.example.com:8443" \
    n doctor

  refute_output --partial "lc-https-pw-DONOTLEAK"
  assert_output --partial "https_proxy: https://alice:****@proxy.example.com:8443"
}


@test "doctor masks the password in lowercase all_proxy" {
  command -v curl &> /dev/null || skip "all_proxy only reported when curl is present"

  run env no_proxy="${NO_PROXY_HOSTS}" N_NODE_MIRROR="${UNREACHABLE_MIRROR}" \
    all_proxy="http://alice:lc-all-pw-DONOTLEAK@proxy.example.com:1080" \
    n doctor

  refute_output --partial "lc-all-pw-DONOTLEAK"
  assert_output --partial "all_proxy: http://alice:****@proxy.example.com:1080"
}


@test "doctor masks the password in uppercase ALL_PROXY" {
  command -v curl &> /dev/null || skip "ALL_PROXY only reported when curl is present"

  run env no_proxy="${NO_PROXY_HOSTS}" N_NODE_MIRROR="${UNREACHABLE_MIRROR}" \
    ALL_PROXY="http://alice:uc-all-pw-DONOTLEAK@proxy.example.com:1081" \
    n doctor

  refute_output --partial "uc-all-pw-DONOTLEAK"
  assert_output --partial "ALL_PROXY: http://alice:****@proxy.example.com:1081"
}


@test "doctor masks the password in uppercase HTTP_PROXY" {
  command -v curl &> /dev/null || skip "HTTP_PROXY only reported when curl is present"

  run env no_proxy="${NO_PROXY_HOSTS}" N_NODE_MIRROR="${UNREACHABLE_MIRROR}" \
    HTTP_PROXY="http://alice:uc-http-pw-DONOTLEAK@proxy.example.com:3128" \
    n doctor

  refute_output --partial "uc-http-pw-DONOTLEAK"
  assert_output --partial "HTTP_PROXY: http://alice:****@proxy.example.com:3128"
}


@test "doctor masks the password in uppercase HTTPS_PROXY" {
  command -v curl &> /dev/null || skip "HTTPS_PROXY only reported when curl is present"

  run env no_proxy="${NO_PROXY_HOSTS}" N_NODE_MIRROR="${UNREACHABLE_MIRROR}" \
    HTTPS_PROXY="https://alice:uc-https-pw-DONOTLEAK@proxy.example.com:3129" \
    n doctor

  refute_output --partial "uc-https-pw-DONOTLEAK"
  assert_output --partial "HTTPS_PROXY: https://alice:****@proxy.example.com:3129"
}
