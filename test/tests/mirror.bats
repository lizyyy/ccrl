#!/usr/bin/env bats

load shared-functions
load '../../node_modules/bats-support/load'
load '../../node_modules/bats-assert/load'


function setup() {
  unset_n_env
}


# Helper: run the test hook and return the three output lines as an array.
# Usage: read_mirror <version-spec> [tarball-version]
# Sets: MIRROR_URL (line 1), MIRROR_FOLDER (line 2), TARBALL_URL (line 3)
function read_mirror() {
  local output
  output="$(n N_TEST_DISPLAY_MIRROR_URL "$1" "$2")"
  MIRROR_URL="$(echo "${output}" | sed -n '1p')"
  MIRROR_FOLDER="$(echo "${output}" | sed -n '2p')"
  TARBALL_URL="$(echo "${output}" | sed -n '3p')"
}


# ---------- Regular release stream uses N_NODE_MIRROR ----------

@test "mirror: lts uses N_NODE_MIRROR" {
  read_mirror "lts"
  assert_equal "${MIRROR_URL}" "https://nodejs.org/dist"
  assert_equal "${MIRROR_FOLDER}" "node"
}

@test "mirror: latest uses N_NODE_MIRROR" {
  read_mirror "latest"
  assert_equal "${MIRROR_URL}" "https://nodejs.org/dist"
  assert_equal "${MIRROR_FOLDER}" "node"
}

@test "mirror: numeric version uses N_NODE_MIRROR" {
  read_mirror "18"
  assert_equal "${MIRROR_URL}" "https://nodejs.org/dist"
  assert_equal "${MIRROR_FOLDER}" "node"
}

@test "mirror: exact version uses N_NODE_MIRROR" {
  read_mirror "18.17.0"
  assert_equal "${MIRROR_URL}" "https://nodejs.org/dist"
  assert_equal "${MIRROR_FOLDER}" "node"
}


# ---------- Download streams use N_NODE_DOWNLOAD_MIRROR ----------

@test "mirror: nightly uses N_NODE_DOWNLOAD_MIRROR/nightly" {
  read_mirror "nightly"
  assert_equal "${MIRROR_URL}" "https://nodejs.org/download/nightly"
  assert_equal "${MIRROR_FOLDER}" "nightly"
}

@test "mirror: next-nightly uses N_NODE_DOWNLOAD_MIRROR/next-nightly" {
  read_mirror "next-nightly"
  assert_equal "${MIRROR_URL}" "https://nodejs.org/download/next-nightly"
  assert_equal "${MIRROR_FOLDER}" "next-nightly"
}

@test "mirror: rc uses N_NODE_DOWNLOAD_MIRROR/rc" {
  read_mirror "rc"
  assert_equal "${MIRROR_URL}" "https://nodejs.org/download/rc"
  assert_equal "${MIRROR_FOLDER}" "rc"
}

@test "mirror: test uses N_NODE_DOWNLOAD_MIRROR/test" {
  read_mirror "test"
  assert_equal "${MIRROR_URL}" "https://nodejs.org/download/test"
  assert_equal "${MIRROR_FOLDER}" "test"
}

@test "mirror: release uses N_NODE_DOWNLOAD_MIRROR/release" {
  read_mirror "release"
  assert_equal "${MIRROR_URL}" "https://nodejs.org/download/release"
  assert_equal "${MIRROR_FOLDER}" "release"
}

@test "mirror: v8-canary uses N_NODE_DOWNLOAD_MIRROR/v8-canary" {
  read_mirror "v8-canary"
  assert_equal "${MIRROR_URL}" "https://nodejs.org/download/v8-canary"
  assert_equal "${MIRROR_FOLDER}" "v8-canary"
}


# ---------- Download versions (folder/version) ----------

@test "mirror: nightly/latest uses N_NODE_DOWNLOAD_MIRROR/nightly" {
  read_mirror "nightly/latest"
  assert_equal "${MIRROR_URL}" "https://nodejs.org/download/nightly"
  assert_equal "${MIRROR_FOLDER}" "nightly"
}

@test "mirror: rc/18 uses N_NODE_DOWNLOAD_MIRROR/rc" {
  read_mirror "rc/18"
  assert_equal "${MIRROR_URL}" "https://nodejs.org/download/rc"
  assert_equal "${MIRROR_FOLDER}" "rc"
}

@test "mirror: test/v18.0.0-test202301 uses N_NODE_DOWNLOAD_MIRROR/test" {
  read_mirror "test/v18.0.0-test202301"
  assert_equal "${MIRROR_URL}" "https://nodejs.org/download/test"
  assert_equal "${MIRROR_FOLDER}" "test"
}

@test "mirror: v8-canary/latest uses N_NODE_DOWNLOAD_MIRROR/v8-canary" {
  read_mirror "v8-canary/latest"
  assert_equal "${MIRROR_URL}" "https://nodejs.org/download/v8-canary"
  assert_equal "${MIRROR_FOLDER}" "v8-canary"
}


# ---------- Custom N_NODE_MIRROR for regular releases ----------

@test "mirror: custom N_NODE_MIRROR used for lts" {
  export N_NODE_MIRROR="https://my-mirror.example.com/node-dist"
  read_mirror "lts"
  assert_equal "${MIRROR_URL}" "https://my-mirror.example.com/node-dist"
  assert_equal "${MIRROR_FOLDER}" "node"
}

@test "mirror: custom N_NODE_MIRROR used for numeric version" {
  export N_NODE_MIRROR="https://my-mirror.example.com/node-dist"
  read_mirror "20"
  assert_equal "${MIRROR_URL}" "https://my-mirror.example.com/node-dist"
  assert_equal "${MIRROR_FOLDER}" "node"
}

@test "mirror: custom N_NODE_MIRROR trailing slash stripped" {
  export N_NODE_MIRROR="https://my-mirror.example.com/node-dist/"
  read_mirror "lts"
  assert_equal "${MIRROR_URL}" "https://my-mirror.example.com/node-dist"
}


# ---------- Custom N_NODE_DOWNLOAD_MIRROR for download streams ----------

@test "mirror: custom N_NODE_DOWNLOAD_MIRROR used for nightly" {
  export N_NODE_DOWNLOAD_MIRROR="https://my-mirror.example.com/node-dl"
  read_mirror "nightly"
  assert_equal "${MIRROR_URL}" "https://my-mirror.example.com/node-dl/nightly"
  assert_equal "${MIRROR_FOLDER}" "nightly"
}

@test "mirror: custom N_NODE_DOWNLOAD_MIRROR used for rc" {
  export N_NODE_DOWNLOAD_MIRROR="https://my-mirror.example.com/node-dl"
  read_mirror "rc"
  assert_equal "${MIRROR_URL}" "https://my-mirror.example.com/node-dl/rc"
  assert_equal "${MIRROR_FOLDER}" "rc"
}

@test "mirror: custom N_NODE_DOWNLOAD_MIRROR used for nightly/latest" {
  export N_NODE_DOWNLOAD_MIRROR="https://my-mirror.example.com/node-dl"
  read_mirror "nightly/latest"
  assert_equal "${MIRROR_URL}" "https://my-mirror.example.com/node-dl/nightly"
  assert_equal "${MIRROR_FOLDER}" "nightly"
}

@test "mirror: custom N_NODE_DOWNLOAD_MIRROR trailing slash stripped" {
  export N_NODE_DOWNLOAD_MIRROR="https://my-mirror.example.com/node-dl/"
  read_mirror "nightly"
  assert_equal "${MIRROR_URL}" "https://my-mirror.example.com/node-dl/nightly"
}


# ---------- Both mirrors set independently ----------

@test "mirror: both custom mirrors used independently" {
  export N_NODE_MIRROR="https://release-mirror.example.com/dist"
  export N_NODE_DOWNLOAD_MIRROR="https://download-mirror.example.com/download"

  read_mirror "lts"
  assert_equal "${MIRROR_URL}" "https://release-mirror.example.com/dist"

  read_mirror "nightly"
  assert_equal "${MIRROR_URL}" "https://download-mirror.example.com/download/nightly"

  read_mirror "rc"
  assert_equal "${MIRROR_URL}" "https://download-mirror.example.com/download/rc"

  read_mirror "20"
  assert_equal "${MIRROR_URL}" "https://release-mirror.example.com/dist"
}


# ---------- NODE_MIRROR legacy fallback ----------

@test "mirror: NODE_MIRROR fallback used when N_NODE_MIRROR not set" {
  export NODE_MIRROR="https://legacy-mirror.example.com/node"
  read_mirror "lts"
  assert_equal "${MIRROR_URL}" "https://legacy-mirror.example.com/node"
  assert_equal "${MIRROR_FOLDER}" "node"
}

@test "mirror: N_NODE_MIRROR takes precedence over NODE_MIRROR" {
  export NODE_MIRROR="https://legacy-mirror.example.com/node"
  export N_NODE_MIRROR="https://new-mirror.example.com/dist"
  read_mirror "lts"
  assert_equal "${MIRROR_URL}" "https://new-mirror.example.com/dist"
}


# ---------- Tarball URL construction ----------

@test "mirror: tarball URL for regular release uses N_NODE_MIRROR" {
  export N_USE_XZ="0"
  read_mirror "18.17.0" "18.17.0"
  local platform
  platform="$(uname -s | tr '[:upper:]' '[:lower:]')-$(uname -m | sed 's/x86_64/x64/')"
  assert_equal "${TARBALL_URL}" "https://nodejs.org/dist/v18.17.0/node-v18.17.0-${platform}.tar.gz"
}

@test "mirror: tarball URL for nightly uses N_NODE_DOWNLOAD_MIRROR" {
  export N_USE_XZ="0"
  read_mirror "nightly" "12.0.0-nightly2019040166b95362df"
  local platform
  platform="$(uname -s | tr '[:upper:]' '[:lower:]')-$(uname -m | sed 's/x86_64/x64/')"
  assert_equal "${TARBALL_URL}" "https://nodejs.org/download/nightly/v12.0.0-nightly2019040166b95362df/node-v12.0.0-nightly2019040166b95362df-${platform}.tar.gz"
}

@test "mirror: tarball URL with custom N_NODE_MIRROR" {
  export N_NODE_MIRROR="https://my-mirror.example.com/dist"
  export N_USE_XZ="0"
  read_mirror "18.17.0" "18.17.0"
  local platform
  platform="$(uname -s | tr '[:upper:]' '[:lower:]')-$(uname -m | sed 's/x86_64/x64/')"
  assert_equal "${TARBALL_URL}" "https://my-mirror.example.com/dist/v18.17.0/node-v18.17.0-${platform}.tar.gz"
}

@test "mirror: tarball URL with custom N_NODE_DOWNLOAD_MIRROR for rc" {
  export N_NODE_DOWNLOAD_MIRROR="https://my-mirror.example.com/dl"
  export N_USE_XZ="0"
  read_mirror "rc" "18.0.0-rc.1"
  local platform
  platform="$(uname -s | tr '[:upper:]' '[:lower:]')-$(uname -m | sed 's/x86_64/x64/')"
  assert_equal "${TARBALL_URL}" "https://my-mirror.example.com/dl/rc/v18.0.0-rc.1/node-v18.0.0-rc.1-${platform}.tar.gz"
}

@test "mirror: tarball URL with xz enabled" {
  export N_USE_XZ="true"
  read_mirror "18.17.0" "18.17.0"
  local platform
  platform="$(uname -s | tr '[:upper:]' '[:lower:]')-$(uname -m | sed 's/x86_64/x64/')"
  assert_equal "${TARBALL_URL}" "https://nodejs.org/dist/v18.17.0/node-v18.17.0-${platform}.tar.xz"
}


# ---------- Diagnostics output ----------

@test "mirror: doctor shows per-stream URLs" {
  run n doctor
  assert_output --partial "release index: https://nodejs.org/dist/index.tab"
  assert_output --partial "nightly index: https://nodejs.org/download/nightly/index.tab"
  assert_output --partial "rc index: https://nodejs.org/download/rc/index.tab"
  assert_output --partial "test index: https://nodejs.org/download/test/index.tab"
  assert_output --partial "v8-canary index: https://nodejs.org/download/v8-canary/index.tab"
  assert_output --partial "next-nightly index: https://nodejs.org/download/next-nightly/index.tab"
}

@test "mirror: doctor shows custom mirror per-stream URLs" {
  export N_NODE_MIRROR="https://custom-release.example.com/dist"
  export N_NODE_DOWNLOAD_MIRROR="https://custom-download.example.com/dl"
  run n doctor
  assert_output --partial "release index: https://custom-release.example.com/dist/index.tab"
  assert_output --partial "nightly index: https://custom-download.example.com/dl/nightly/index.tab"
  assert_output --partial "rc index: https://custom-download.example.com/dl/rc/index.tab"
  assert_output --partial "test index: https://custom-download.example.com/dl/test/index.tab"
}
