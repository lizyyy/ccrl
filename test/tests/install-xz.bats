#!/usr/bin/env bats

# Tests for the xz/gz download-format selection.
#
# These tests do NOT download any Node version. They drive the real bin/n via
# the N_TEST_XZ hook, which reports the download-format decision for a version
# and exits. The hook emits five lines:
#
#   lines[0]  can_use_xz result (true/false) for this host
#   lines[1]  N_USE_XZ resolved from env/flags/default, BEFORE version adjustment
#   lines[2]  N_USE_XZ AFTER update_xz_settings_for_version (old-Node downgrade)
#   lines[3]  tarball_url (its extension must match the compression in use)
#   lines[4]  tar extract flag (-Jx for xz, -zx for gz)
#
# The behaviours under test, and that they do not fight each other:
#   * default auto-detection (no env, no flag) follows can_use_xz
#   * N_USE_XZ env var: "0" disables, any other defined value enables
#   * --use-xz / --no-use-xz override the env var
#   * old Node (major < 4) downgrades xz -> gz, and never the reverse
#   * the tarball URL extension and the tar flag always agree

load shared-functions
load '../../node_modules/bats-support/load'
load '../../node_modules/bats-assert/load'


function setup() {
  unset_n_env
  # unset_n_env does not cover N_USE_XZ; clear it so default-detection tests
  # start from a known state and are not affected by the caller's environment.
  unset N_USE_XZ
  N_BIN="${BATS_TEST_DIRNAME}/../../bin/n"
}


# Core invariant: the URL extension and the tar flag must both match the final
# (post-adjustment) N_USE_XZ value, whatever it is. This is the check that stops
# the download URL and the extract command from disagreeing.
function assert_consistent() {
  if [[ "${lines[2]}" = "true" ]]; then
    assert_equal "${lines[4]}" "-Jx"
    [[ "${lines[3]}" == *.tar.xz ]] || fail "expected .tar.xz URL, got: ${lines[3]}"
  else
    assert_equal "${lines[4]}" "-zx"
    [[ "${lines[3]}" == *.tar.gz ]] || fail "expected .tar.gz URL, got: ${lines[3]}"
  fi
}


@test "default detection follows can_use_xz (no env, no flag)" {
  run env -u N_USE_XZ bash "${N_BIN}" N_TEST_XZ 18.0.0
  assert_success
  # With neither env var nor flag set, the resolved value must match the
  # system capability reported by can_use_xz.
  assert_equal "${lines[1]}" "${lines[0]}"
  # Node 18 is never downgraded, so the value is unchanged by the version step.
  assert_equal "${lines[2]}" "${lines[1]}"
  assert_consistent
}


@test "N_USE_XZ=0 disables xz even when the host supports it" {
  run env N_USE_XZ=0 bash "${N_BIN}" N_TEST_XZ 18.0.0
  assert_success
  assert_equal "${lines[1]}" "false"
  assert_equal "${lines[2]}" "false"
  assert_equal "${lines[4]}" "-zx"
  assert_consistent
}


@test "N_USE_XZ=1 enables xz" {
  run env N_USE_XZ=1 bash "${N_BIN}" N_TEST_XZ 18.0.0
  assert_success
  assert_equal "${lines[1]}" "true"
  assert_equal "${lines[2]}" "true"
  assert_equal "${lines[4]}" "-Jx"
  assert_consistent
}


@test "N_USE_XZ with an arbitrary value enables xz" {
  # Any defined value other than "0" is normalised to true.
  run env N_USE_XZ=please bash "${N_BIN}" N_TEST_XZ 18.0.0
  assert_success
  assert_equal "${lines[1]}" "true"
  assert_consistent
}


@test "--use-xz enables xz" {
  run env -u N_USE_XZ bash "${N_BIN}" --use-xz N_TEST_XZ 18.0.0
  assert_success
  assert_equal "${lines[1]}" "true"
  assert_equal "${lines[2]}" "true"
  assert_consistent
}


@test "--no-use-xz disables xz" {
  run env -u N_USE_XZ bash "${N_BIN}" --no-use-xz N_TEST_XZ 18.0.0
  assert_success
  assert_equal "${lines[1]}" "false"
  assert_equal "${lines[2]}" "false"
  assert_consistent
}


@test "--use-xz overrides N_USE_XZ=0" {
  run env N_USE_XZ=0 bash "${N_BIN}" --use-xz N_TEST_XZ 18.0.0
  assert_success
  assert_equal "${lines[1]}" "true"
  assert_consistent
}


@test "--no-use-xz overrides N_USE_XZ=1" {
  run env N_USE_XZ=1 bash "${N_BIN}" --no-use-xz N_TEST_XZ 18.0.0
  assert_success
  assert_equal "${lines[1]}" "false"
  assert_consistent
}


@test "old Node (major < 4) downgrades xz to gz" {
  # xz tarballs are only used from v4 up. Even with xz requested, older majors
  # must fall back to gz, and the tar flag must follow.
  for version in 0.10.48 0.12.18 1.8.4 3.3.1 ; do
    run env N_USE_XZ=1 bash "${N_BIN}" N_TEST_XZ "${version}"
    assert_success
    assert_equal "${lines[1]}" "true"          # requested xz
    assert_equal "${lines[2]}" "false"         # downgraded for old Node
    assert_equal "${lines[4]}" "-zx"
    [[ "${lines[3]}" == *.tar.gz ]] || fail "expected gz for ${version}, got: ${lines[3]}"
  done
}


@test "--use-xz is also downgraded for old Node" {
  run env -u N_USE_XZ bash "${N_BIN}" --use-xz N_TEST_XZ 0.12.18
  assert_success
  assert_equal "${lines[1]}" "true"
  assert_equal "${lines[2]}" "false"
  assert_consistent
}


@test "Node 4 keeps xz (downgrade boundary)" {
  for version in 4.0.0 4.9.1 ; do
    run env N_USE_XZ=1 bash "${N_BIN}" N_TEST_XZ "${version}"
    assert_success
    assert_equal "${lines[2]}" "true"
    assert_equal "${lines[4]}" "-Jx"
    [[ "${lines[3]}" == *.tar.xz ]] || fail "expected xz for ${version}, got: ${lines[3]}"
  done
}


@test "version adjustment never upgrades gz to xz" {
  # update_xz_settings_for_version only ever downgrades. A gz choice stays gz
  # for both new and old Node.
  run env -u N_USE_XZ bash "${N_BIN}" --no-use-xz N_TEST_XZ 18.0.0
  assert_success
  assert_equal "${lines[2]}" "false"

  run env -u N_USE_XZ bash "${N_BIN}" --no-use-xz N_TEST_XZ 0.10.48
  assert_success
  assert_equal "${lines[2]}" "false"
}


@test "tarball_url has the expected node-vVERSION shape" {
  run env N_USE_XZ=1 bash "${N_BIN}" N_TEST_XZ 18.0.0
  assert_success
  [[ "${lines[3]}" == *"/v18.0.0/node-v18.0.0-"*".tar.xz" ]] \
    || fail "unexpected xz URL: ${lines[3]}"

  run env N_USE_XZ=0 bash "${N_BIN}" N_TEST_XZ 18.0.0
  assert_success
  [[ "${lines[3]}" == *"/v18.0.0/node-v18.0.0-"*".tar.gz" ]] \
    || fail "unexpected gz URL: ${lines[3]}"
}


@test "URL extension and tar flag always agree across settings" {
  # The headline guard: across env, flag, and version-downgrade combinations,
  # the URL extension and the extract flag must never disagree.
  run env N_USE_XZ=1 bash "${N_BIN}" N_TEST_XZ 18.0.0
  assert_consistent
  run env N_USE_XZ=0 bash "${N_BIN}" N_TEST_XZ 18.0.0
  assert_consistent
  run env N_USE_XZ=1 bash "${N_BIN}" N_TEST_XZ 0.12.18
  assert_consistent
  run env -u N_USE_XZ bash "${N_BIN}" --use-xz N_TEST_XZ 3.3.1
  assert_consistent
  run env -u N_USE_XZ bash "${N_BIN}" --no-use-xz N_TEST_XZ 4.9.1
  assert_consistent
  run env N_USE_XZ=0 bash "${N_BIN}" --use-xz N_TEST_XZ 4.9.1
  assert_consistent
}
