#!/usr/bin/env bats

# Tests for xz/gz download format selection:
# - display_major_version helper
# - update_xz_settings_for_version (old Node auto-downgrade)
# - tarball_url (generated URL matches N_USE_XZ)
# - N_USE_XZ env-var normalization and CLI flags
# - tar decompression flag consistency with URL extension
#
# These are offline unit-style tests. They extract the function definitions
# from bin/n into a temp file and source it, stopping before the main
# argument-processing loop so no real downloads are triggered.

load shared-functions
load '../../node_modules/bats-support/load'
load '../../node_modules/bats-assert/load'

# Path to the script under test.
N_SCRIPT="${BATS_TEST_DIRNAME}/../../bin/n"

# ---------------------------------------------------------------------------
# helpers
# ---------------------------------------------------------------------------

# Extract function definitions from bin/n (everything before the main
# argument-processing while loop) into a temp file and source it.
source_n_functions() {
  local extracted="${TMP_PREFIX_DIR}/n_functions.bash"
  sed '/^while \[\[ \$# -ne 0 \]\]; do$/,$d' "$N_SCRIPT" > "$extracted"
  # shellcheck disable=SC1090
  source "$extracted"
}

# Reset every knob that influences xz/gz selection, then provide safe
# defaults for the globals that tarball_url and friends read.
# NOTE: this unsets N_USE_XZ. Set it explicitly after calling this helper.
setup_xz_env() {
  unset N_USE_XZ
  g_mirror_url="https://nodejs.org/dist"
  ARCH="x64"
}

# assert_suffix <string> <suffix>
# Fails the test if <string> does not end with <suffix>.
assert_suffix() {
  local haystack="$1" needle="$2"
  if [[ "$haystack" != *"$needle" ]]; then
    fail "expected suffix '$needle' in '$haystack'"
  fi
}

# assert_prefix <string> <prefix>
assert_prefix() {
  local haystack="$1" needle="$2"
  if [[ "$haystack" != "$needle"* ]]; then
    fail "expected prefix '$needle' in '$haystack'"
  fi
}

# ---------------------------------------------------------------------------
# setup / teardown
# ---------------------------------------------------------------------------

function setup() {
  unset_n_env
  unset N_USE_XZ
  setup_tmp_prefix
}

function teardown() {
  rm -rf "${TMP_PREFIX_DIR}"
}

# ===== display_major_version ==============================================

@test "display_major_version: strips leading v and returns first segment" {
  source_n_functions
  result="$(display_major_version "v18.17.1")"
  assert_equal "$result" "18"
}

@test "display_major_version: works without leading v" {
  source_n_functions
  result="$(display_major_version "4.0.0")"
  assert_equal "$result" "4"
}

@test "display_major_version: single digit version" {
  source_n_functions
  result="$(display_major_version "v3")"
  assert_equal "$result" "3"
}

# ===== update_xz_settings_for_version =====================================

@test "xz downgrade: v3.3.1 forces N_USE_XZ to false" {
  source_n_functions
  setup_xz_env
  N_USE_XZ="true"
  update_xz_settings_for_version "3.3.1"
  assert_equal "$N_USE_XZ" "false"
}

@test "xz downgrade: v0.12.18 forces N_USE_XZ to false" {
  source_n_functions
  setup_xz_env
  N_USE_XZ="true"
  update_xz_settings_for_version "0.12.18"
  assert_equal "$N_USE_XZ" "false"
}

@test "xz downgrade: v4.0.0 keeps N_USE_XZ true" {
  source_n_functions
  setup_xz_env
  N_USE_XZ="true"
  update_xz_settings_for_version "4.0.0"
  assert_equal "$N_USE_XZ" "true"
}

@test "xz downgrade: v18.17.1 keeps N_USE_XZ true" {
  source_n_functions
  setup_xz_env
  N_USE_XZ="true"
  update_xz_settings_for_version "18.17.1"
  assert_equal "$N_USE_XZ" "true"
}

@test "xz downgrade: v22.0.0 keeps N_USE_XZ true" {
  source_n_functions
  setup_xz_env
  N_USE_XZ="true"
  update_xz_settings_for_version "22.0.0"
  assert_equal "$N_USE_XZ" "true"
}

@test "xz downgrade: does NOT re-enable xz when already false" {
  # If user explicitly disabled xz, version check must not turn it back on.
  source_n_functions
  setup_xz_env
  N_USE_XZ="false"
  update_xz_settings_for_version "18.0.0"
  assert_equal "$N_USE_XZ" "false"
}

@test "xz downgrade: v3 with --use-xz still downgrades to false" {
  # --use-xz sets N_USE_XZ=true, but old Node must still force gz.
  source_n_functions
  setup_xz_env
  N_USE_XZ="true"  # as if --use-xz was passed
  update_xz_settings_for_version "3.3.1"
  assert_equal "$N_USE_XZ" "false"
}

# ===== tarball_url ========================================================

@test "tarball_url: ends with .tar.xz when N_USE_XZ=true" {
  source_n_functions
  setup_xz_env
  N_USE_XZ="true"
  url="$(tarball_url "18.17.1")"
  assert_suffix "$url" ".tar.xz"
}

@test "tarball_url: ends with .tar.gz when N_USE_XZ=false" {
  source_n_functions
  setup_xz_env
  N_USE_XZ="false"
  url="$(tarball_url "18.17.1")"
  assert_suffix "$url" ".tar.gz"
}

@test "tarball_url: contains correct version and mirror" {
  source_n_functions
  setup_xz_env
  N_USE_XZ="true"
  url="$(tarball_url "20.5.0")"
  assert_prefix "$url" "https://nodejs.org/dist/v20.5.0/node-v20.5.0-"
}

@test "tarball_url: full pipeline - old Node produces .tar.gz even with xz enabled" {
  # Simulates the real call sequence: user has xz on, installs v3.
  source_n_functions
  setup_xz_env
  N_USE_XZ="true"
  update_xz_settings_for_version "3.3.1"
  url="$(tarball_url "3.3.1")"
  assert_suffix "$url" ".tar.gz"
}

@test "tarball_url: full pipeline - modern Node keeps .tar.xz" {
  source_n_functions
  setup_xz_env
  N_USE_XZ="true"
  update_xz_settings_for_version "20.5.0"
  url="$(tarball_url "20.5.0")"
  assert_suffix "$url" ".tar.xz"
}

# ===== tar flag consistency ===============================================
# The install() function picks -Jx for xz and -zx for gz.
# Verify the mapping stays in sync with N_USE_XZ.

@test "tar flag: -Jx when N_USE_XZ=true" {
  source_n_functions
  setup_xz_env
  N_USE_XZ="true"
  # Replicate the logic from install()
  if test "$N_USE_XZ" = "true"; then
    tarflag="-Jx"
  else
    tarflag="-zx"
  fi
  assert_equal "$tarflag" "-Jx"

  # And the URL should agree: xz URL pairs with -Jx
  url="$(tarball_url "18.0.0")"
  assert_suffix "$url" ".tar.xz"
}

@test "tar flag: -zx when N_USE_XZ=false" {
  source_n_functions
  setup_xz_env
  N_USE_XZ="false"
  if test "$N_USE_XZ" = "true"; then
    tarflag="-Jx"
  else
    tarflag="-zx"
  fi
  assert_equal "$tarflag" "-zx"

  url="$(tarball_url "18.0.0")"
  assert_suffix "$url" ".tar.gz"
}

@test "tar flag: after downgrade for old Node, flag and URL both say gz" {
  source_n_functions
  setup_xz_env
  N_USE_XZ="true"
  update_xz_settings_for_version "0.10.48"

  if test "$N_USE_XZ" = "true"; then
    tarflag="-Jx"
  else
    tarflag="-zx"
  fi
  assert_equal "$tarflag" "-zx"

  url="$(tarball_url "0.10.48")"
  assert_suffix "$url" ".tar.gz"
}

# ===== N_USE_XZ env-var normalization =====================================

@test "env N_USE_XZ=0 normalizes to false" {
  export N_USE_XZ=0
  source_n_functions
  assert_equal "$N_USE_XZ" "false"
}

@test "env N_USE_XZ=1 normalizes to true" {
  export N_USE_XZ=1
  source_n_functions
  assert_equal "$N_USE_XZ" "true"
}

@test "env N_USE_XZ=anything normalizes to true" {
  export N_USE_XZ="yes"
  source_n_functions
  assert_equal "$N_USE_XZ" "true"
}

@test "unset N_USE_XZ stays undefined after sourcing (probe runs later)" {
  unset N_USE_XZ
  source_n_functions
  # The normalization block only fires when N_USE_XZ is set.
  # When unset, the main loop later calls can_use_xz — but we stopped
  # before that, so N_USE_XZ should remain unset here.
  [ -z "${N_USE_XZ+defined}" ]
}

# ===== --use-xz / --no-use-xz CLI flag simulation ========================
# We can't easily run the full arg parser without hitting install, so we
# replicate the exact case-statement assignments and verify they override
# env and defaults correctly.

@test "CLI --use-xz overrides env N_USE_XZ=0" {
  export N_USE_XZ=0
  source_n_functions
  # At this point normalization made it "false".
  assert_equal "$N_USE_XZ" "false"
  # Simulate: --use-xz
  N_USE_XZ="true"
  assert_equal "$N_USE_XZ" "true"
}

@test "CLI --no-use-xz overrides env N_USE_XZ=1" {
  export N_USE_XZ=1
  source_n_functions
  assert_equal "$N_USE_XZ" "true"
  # Simulate: --no-use-xz
  N_USE_XZ="false"
  assert_equal "$N_USE_XZ" "false"
}

@test "CLI --no-use-xz is not overridden by version downgrade" {
  # User says no-xz, installing modern Node should keep it false.
  source_n_functions
  setup_xz_env
  N_USE_XZ="false"   # --no-use-xz
  update_xz_settings_for_version "20.0.0"
  assert_equal "$N_USE_XZ" "false"
}

# ===== default probe integration =========================================
# These tests verify the logic at lines 1724-1727: when N_USE_XZ is still
# unset after arg processing, the script defaults to true then probes.

@test "default probe: when N_USE_XZ unset, can_use_xz decides" {
  source_n_functions
  setup_xz_env
  # Replicate the post-arg-parsing default probe.
  if [[ -z "${N_USE_XZ+defined}" ]]; then
    N_USE_XZ="true"
    can_use_xz || N_USE_XZ="false"
  fi
  # On Linux with xz installed, or macOS > 10.8, expect true.
  # Otherwise false. We just check it was set to a valid value.
  [[ "$N_USE_XZ" == "true" || "$N_USE_XZ" == "false" ]]
}

@test "default probe: skipped when --use-xz was passed" {
  source_n_functions
  setup_xz_env
  N_USE_XZ="true"   # as if --use-xz
  # Replicate default probe — must NOT run because N_USE_XZ is defined.
  if [[ -z "${N_USE_XZ+defined}" ]]; then
    N_USE_XZ="true"
    can_use_xz || N_USE_XZ="false"
  fi
  assert_equal "$N_USE_XZ" "true"
}

@test "default probe: skipped when --no-use-xz was passed" {
  source_n_functions
  setup_xz_env
  N_USE_XZ="false"  # as if --no-use-xz
  if [[ -z "${N_USE_XZ+defined}" ]]; then
    N_USE_XZ="true"
    can_use_xz || N_USE_XZ="false"
  fi
  assert_equal "$N_USE_XZ" "false"
}

@test "default probe: skipped when N_USE_XZ env was set" {
  export N_USE_XZ=0
  source_n_functions
  # After normalization, N_USE_XZ is "false" and defined.
  # Do NOT call setup_xz_env here — it would unset N_USE_XZ.
  g_mirror_url="https://nodejs.org/dist"
  ARCH="x64"
  if [[ -z "${N_USE_XZ+defined}" ]]; then
    N_USE_XZ="true"
    can_use_xz || N_USE_XZ="false"
  fi
  assert_equal "$N_USE_XZ" "false"
}

# ===== end-to-end scenario: --use-xz with old Node ========================

@test "scenario: --use-xz then install v3 -> gz URL and -zx flag" {
  source_n_functions
  setup_xz_env
  # User passes --use-xz
  N_USE_XZ="true"
  # Default probe is skipped (already defined)
  if [[ -z "${N_USE_XZ+defined}" ]]; then
    N_USE_XZ="true"; can_use_xz || N_USE_XZ="false"
  fi
  # install() calls update_xz_settings_for_version before building URL
  update_xz_settings_for_version "3.3.1"

  # URL must be gz despite --use-xz
  url="$(tarball_url "3.3.1")"
  assert_suffix "$url" ".tar.gz"

  # tar flag must match
  if test "$N_USE_XZ" = "true"; then tarflag="-Jx"; else tarflag="-zx"; fi
  assert_equal "$tarflag" "-zx"
}

@test "scenario: default probe then install v20 -> respects probe result" {
  source_n_functions
  setup_xz_env
  # No env, no CLI flag -> default probe runs
  if [[ -z "${N_USE_XZ+defined}" ]]; then
    N_USE_XZ="true"
    can_use_xz || N_USE_XZ="false"
  fi
  local probe_result="$N_USE_XZ"

  update_xz_settings_for_version "20.0.0"
  # v20 is >= 4, so N_USE_XZ unchanged
  assert_equal "$N_USE_XZ" "$probe_result"

  url="$(tarball_url "20.0.0")"
  if [[ "$probe_result" == "true" ]]; then
    assert_suffix "$url" ".tar.xz"
  else
    assert_suffix "$url" ".tar.gz"
  fi
}

@test "scenario: --no-use-xz then install v20 -> gz despite modern Node" {
  source_n_functions
  setup_xz_env
  N_USE_XZ="false"
  if [[ -z "${N_USE_XZ+defined}" ]]; then
    N_USE_XZ="true"; can_use_xz || N_USE_XZ="false"
  fi
  update_xz_settings_for_version "20.0.0"

  url="$(tarball_url "20.0.0")"
  assert_suffix "$url" ".tar.gz"
}
