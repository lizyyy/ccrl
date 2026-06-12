#!/usr/bin/env bats

load shared-functions
load arch-test-helper
load '../../node_modules/bats-support/load'
load '../../node_modules/bats-assert/load'


function setup() {
  unset_n_env
  setup_tmp_prefix
}


function teardown() {
  rm -rf "${TMP_PREFIX_DIR}"
}


# ── N_ARCH environment variable ──────────────────────────────────────────


@test "N_ARCH sets the tarball platform architecture" {
  local mock_dir="${TMP_PREFIX_DIR}/mock_bin"
  # N_ARCH=arm64 overrides auto-detected x86_64
  N_ARCH=arm64 get_platform_info_mock "${mock_dir}" \
    "Linux host 5.15.0 #1 SMP x86_64 GNU/Linux" "x86_64"
  assert_output --partial "platform: linux-arm64"
  assert_output --partial "arch: arm64"
}


@test "N_ARCH with custom value (e.g. x64-musl) passes through to platform" {
  local mock_dir="${TMP_PREFIX_DIR}/mock_bin"
  N_ARCH=x64-musl get_platform_info_mock "${mock_dir}" \
    "Linux host 5.15.0 #1 SMP x86_64 GNU/Linux" "x86_64"
  assert_output --partial "platform: linux-x64-musl"
  assert_output --partial "arch: x64-musl"
}


# ── --arch command line flag ─────────────────────────────────────────────


@test "--arch overrides N_ARCH" {
  local mock_dir="${TMP_PREFIX_DIR}/mock_bin"
  N_ARCH=arm64 get_platform_info_mock "${mock_dir}" \
    "Linux host 5.15.0 #1 SMP x86_64 GNU/Linux" "x86_64" \
    --arch x64
  assert_output --partial "platform: linux-x64"
  assert_output --partial "arch: x64"
}


@test "--arch works without N_ARCH" {
  get_platform_info --arch armv7l
  assert_output --partial "arch: armv7l"
}


# ── display_tarball_platform (sourced, with mocked uname) ────────────────


@test "display_tarball_platform uses N_ARCH when set" {
  local mock_dir="${TMP_PREFIX_DIR}/mock_bin"
  mock_uname "${mock_dir}" "Darwin Kernel Version 21.0.0: root:xnu-8020/RELEASE_ARM64_T8101 arm64" "arm64"

  load_n_functions
  ARCH="arm64"  # simulate N_ARCH=arm64
  local result
  result="$(PATH="${mock_dir}:${PATH}" display_tarball_platform)"
  assert_equal "${result}" "darwin-arm64"
}


@test "display_tarball_platform: --arch overrides N_ARCH via ARCH variable" {
  local mock_dir="${TMP_PREFIX_DIR}/mock_bin"
  mock_uname "${mock_dir}" "Linux host 5.15.0 #1 SMP x86_64 GNU/Linux" "x86_64"

  load_n_functions
  ARCH="x64"  # simulate --arch x64 overriding N_ARCH
  local result
  result="$(PATH="${mock_dir}:${PATH}" display_tarball_platform)"
  assert_equal "${result}" "linux-x64"
}


@test "display_tarball_platform auto-detects x86_64 as x64" {
  local mock_dir="${TMP_PREFIX_DIR}/mock_bin"
  mock_uname "${mock_dir}" "Linux host 5.15.0 #1 SMP x86_64 GNU/Linux" "x86_64"

  load_n_functions
  ARCH=""  # no N_ARCH, no --arch
  local result
  result="$(PATH="${mock_dir}:${PATH}" display_tarball_platform)"
  assert_equal "${result}" "linux-x64"
}


@test "display_tarball_platform auto-detects aarch64 as arm64" {
  local mock_dir="${TMP_PREFIX_DIR}/mock_bin"
  mock_uname "${mock_dir}" "Linux host 5.15.0 #1 SMP aarch64 GNU/Linux" "aarch64"

  load_n_functions
  ARCH=""
  local result
  result="$(PATH="${mock_dir}:${PATH}" display_tarball_platform)"
  assert_equal "${result}" "linux-arm64"
}


# ── display_compatible_file_field ────────────────────────────────────────


@test "display_compatible_file_field: darwin-arm64 without ARCH matches both arm64 and x64" {
  local mock_dir="${TMP_PREFIX_DIR}/mock_bin"
  mock_uname "${mock_dir}" "Darwin Kernel Version 21.0.0: root:xnu-8020/RELEASE_ARM64_T8101 arm64" "arm64"

  load_n_functions
  ARCH=""  # not explicitly set
  local result
  result="$(PATH="${mock_dir}:${PATH}" display_compatible_file_field)"
  assert_equal "${result}" "osx-arm64-tar|osx-x64-tar"
}


@test "display_compatible_file_field: darwin-arm64 with ARCH=arm64 matches arm64 only" {
  local mock_dir="${TMP_PREFIX_DIR}/mock_bin"
  mock_uname "${mock_dir}" "Darwin Kernel Version 21.0.0: root:xnu-8020/RELEASE_ARM64_T8101 arm64" "arm64"

  load_n_functions
  ARCH="arm64"  # explicitly set (via N_ARCH or --arch)
  local result
  result="$(PATH="${mock_dir}:${PATH}" display_compatible_file_field)"
  assert_equal "${result}" "osx-arm64-tar"
}


@test "display_compatible_file_field: darwin-x64 maps to osx-x64-tar" {
  local mock_dir="${TMP_PREFIX_DIR}/mock_bin"
  mock_uname "${mock_dir}" "Darwin Kernel Version 21.0.0: root:xnu-8020/RELEASE_X86_64 x86_64" "x86_64"

  load_n_functions
  ARCH=""
  local result
  result="$(PATH="${mock_dir}:${PATH}" display_compatible_file_field)"
  assert_equal "${result}" "osx-x64-tar"
}


@test "display_compatible_file_field: linux-x64 passes through unchanged" {
  local mock_dir="${TMP_PREFIX_DIR}/mock_bin"
  mock_uname "${mock_dir}" "Linux host 5.15.0 #1 SMP x86_64 GNU/Linux" "x86_64"

  load_n_functions
  ARCH=""
  local result
  result="$(PATH="${mock_dir}:${PATH}" display_compatible_file_field)"
  assert_equal "${result}" "linux-x64"
}


# ── macOS arm64 fallback (update_arch_settings_for_version) ──────────────


@test "macOS arm64 fallback: Node < 16 falls back to x64" {
  local mock_dir="${TMP_PREFIX_DIR}/mock_bin"
  mock_uname "${mock_dir}" "Darwin Kernel Version 21.0.0: root:xnu-8020/RELEASE_ARM64_T8101 arm64" "arm64"

  load_n_functions
  ARCH=""
  PATH="${mock_dir}:${PATH}" update_arch_settings_for_version "14.21.3"
  assert_equal "${ARCH}" "x64"
}


@test "macOS arm64 fallback: Node >= 16 stays arm64 (no fallback)" {
  local mock_dir="${TMP_PREFIX_DIR}/mock_bin"
  mock_uname "${mock_dir}" "Darwin Kernel Version 21.0.0: root:xnu-8020/RELEASE_ARM64_T8101 arm64" "arm64"

  load_n_functions
  ARCH=""
  PATH="${mock_dir}:${PATH}" update_arch_settings_for_version "16.0.0"
  # ARCH should remain empty — the fallback does not apply for v16+
  assert_equal "${ARCH}" ""
}


@test "macOS arm64 fallback: N_ARCH=arm64 disables fallback" {
  local mock_dir="${TMP_PREFIX_DIR}/mock_bin"
  mock_uname "${mock_dir}" "Darwin Kernel Version 21.0.0: root:xnu-8020/RELEASE_ARM64_T8101 arm64" "arm64"

  load_n_functions
  ARCH="arm64"  # simulates N_ARCH=arm64
  PATH="${mock_dir}:${PATH}" update_arch_settings_for_version "14.21.3"
  # ARCH should remain arm64 — user explicitly requested it, even though v14 has no arm64 build
  assert_equal "${ARCH}" "arm64"
}


@test "macOS arm64 fallback: --arch arm64 disables fallback" {
  local mock_dir="${TMP_PREFIX_DIR}/mock_bin"
  mock_uname "${mock_dir}" "Darwin Kernel Version 21.0.0: root:xnu-8020/RELEASE_ARM64_T8101 arm64" "arm64"

  load_n_functions
  ARCH="arm64"  # simulates --arch arm64
  PATH="${mock_dir}:${PATH}" update_arch_settings_for_version "14.21.3"
  assert_equal "${ARCH}" "arm64"
}


@test "macOS arm64 fallback: does not trigger on linux-arm64" {
  local mock_dir="${TMP_PREFIX_DIR}/mock_bin"
  mock_uname "${mock_dir}" "Linux host 5.15.0 #1 SMP aarch64 GNU/Linux" "aarch64"

  load_n_functions
  ARCH=""
  PATH="${mock_dir}:${PATH}" update_arch_settings_for_version "14.21.3"
  # Fallback only applies to darwin-arm64, not linux-arm64
  assert_equal "${ARCH}" ""
}
