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


@test "n uninstall --yes skips confirmation prompt" {
  n lts
  [ -f "${N_PREFIX}/bin/node" ]
  [ -f "${N_PREFIX}/bin/npm" ]

  # --yes should uninstall without any stdin/prompt
  n uninstall --yes
  [ ! -f "${N_PREFIX}/bin/node" ]
  [ ! -f "${N_PREFIX}/bin/npm" ]
}


@test "n uninstall -y short form skips confirmation prompt" {
  n lts
  [ -f "${N_PREFIX}/bin/node" ]
  [ -f "${N_PREFIX}/bin/npm" ]

  # -y short form should also work
  n uninstall -y
  [ ! -f "${N_PREFIX}/bin/node" ]
  [ ! -f "${N_PREFIX}/bin/npm" ]
}


@test "n uninstall without --yes still prompts (answering no preserves files)" {
  n lts
  [ -f "${N_PREFIX}/bin/node" ]
  [ -f "${N_PREFIX}/bin/npm" ]
  [ -f "${N_PREFIX}/lib/node_modules/npm/package.json" ]

  # Without --yes, answering "n" should NOT delete anything
  echo n | n uninstall
  [ -f "${N_PREFIX}/bin/node" ]
  [ -f "${N_PREFIX}/bin/npm" ]
  [ -f "${N_PREFIX}/lib/node_modules/npm/package.json" ]
}
