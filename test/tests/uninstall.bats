#!/usr/bin/env bats

load shared-functions
load '../../node_modules/bats-support/load'
load '../../node_modules/bats-assert/load'

function setup() {
  unset_n_env
  setup_tmp_prefix
}

function teardown() {
  rm -rf "${TMP_PREFIX_DIR}"
}


@test "n uninstall (of lts)" {
  n lts
  [ -f "${N_PREFIX}/bin/node" ]
  [ -f "${N_PREFIX}/bin/npm" ]
  [ -f "${N_PREFIX}/lib/node_modules/npm/package.json" ]

  # Check we get all the files if we uninstall and rm cache.
  echo y | n uninstall
  n rm lts
  output="$(find "${N_PREFIX}" -not -type d)"
  assert_equal "$output" ""
}


@test "n uninstall (of nightly/latest)" {
  n nightly/latest
  [ -f "${N_PREFIX}/bin/node" ]
  [ -f "${N_PREFIX}/bin/npm" ]
  [ -f "${N_PREFIX}/lib/node_modules/npm/package.json" ]

  # Check we get all the files if we uninstall and rm cache.
  echo y | n uninstall
  n rm nightly/latest
  output="$(find "${N_PREFIX}" -not -type d)"
  assert_equal "$output" ""
}


# The following tests use fake binaries so they are fast and need no network.
# They guard the default protection: without --yes/-y, "uninstall" must still gate
# deletion behind a confirmation. Note: bash's `read -p` only renders the prompt to a
# TTY, so we assert behavior (files kept vs deleted) rather than the prompt text.

@test "n uninstall keeps node when declined (default protection retained)" {
  mkdir -p "${N_PREFIX}/bin"
  touch "${N_PREFIX}/bin/node" "${N_PREFIX}/bin/npm"

  # Declining must abort without deleting anything; this fails if the prompt gate is removed.
  run bash -c "echo n | n uninstall"
  assert_success
  [ -f "${N_PREFIX}/bin/node" ]
  [ -f "${N_PREFIX}/bin/npm" ]
}


@test "n uninstall still deletes when confirmed with 'y'" {
  mkdir -p "${N_PREFIX}/bin"
  touch "${N_PREFIX}/bin/node" "${N_PREFIX}/bin/npm"

  run bash -c "echo y | n uninstall"
  assert_success
  [ ! -f "${N_PREFIX}/bin/node" ]
  [ ! -f "${N_PREFIX}/bin/npm" ]
}


@test "n uninstall --yes skips the confirmation prompt (non-interactive)" {
  mkdir -p "${N_PREFIX}/bin"
  touch "${N_PREFIX}/bin/node" "${N_PREFIX}/bin/npm"

  # With no usable stdin the command must complete without waiting for input.
  run bash -c "n uninstall --yes < /dev/null"
  assert_success
  refute_output --partial "Please answer yes or no"
  [ ! -f "${N_PREFIX}/bin/node" ]
  [ ! -f "${N_PREFIX}/bin/npm" ]
}


@test "n -y uninstall accepts the short flag before the command" {
  mkdir -p "${N_PREFIX}/bin"
  touch "${N_PREFIX}/bin/node"

  run bash -c "n -y uninstall < /dev/null"
  assert_success
  [ ! -f "${N_PREFIX}/bin/node" ]
}
