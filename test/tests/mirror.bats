#!/usr/bin/env bats

# Mirror routing: plain releases come from N_NODE_MIRROR (/dist), while the
# nightly/rc/test/etc. streams come from N_NODE_DOWNLOAD_MIRROR (/download/<folder>).
# These tests use the N_TEST_DISPLAY_MIRROR_URL and N_TEST_DISPLAY_TARBALL_URL
# hooks so they are deterministic and need no network (numeric versions and the
# stream labels are routed without a remote lookup).

load shared-functions
load '../../node_modules/bats-support/load'
load '../../node_modules/bats-assert/load'


function setup() {
  unset_n_env
}


# Default routing: releases use the node (dist) mirror

@test "release routes to default node mirror" {
  run n N_TEST_DISPLAY_MIRROR_URL 18.0.0
  assert_success
  assert_output "https://nodejs.org/dist"
}

@test "release tarball url uses default node mirror" {
  run n N_TEST_DISPLAY_TARBALL_URL 999.999.999
  assert_success
  assert_output --partial "https://nodejs.org/dist/v999.999.999/node-v999.999.999-"
}


# Default routing: download streams use the downloads mirror

@test "nightly routes to default downloads mirror" {
  run n N_TEST_DISPLAY_MIRROR_URL nightly
  assert_success
  assert_output "https://nodejs.org/download/nightly"
}

@test "rc routes to default downloads mirror" {
  run n N_TEST_DISPLAY_MIRROR_URL rc
  assert_success
  assert_output "https://nodejs.org/download/rc"
}

@test "rc/<version> routes to default downloads mirror" {
  run n N_TEST_DISPLAY_MIRROR_URL rc/19
  assert_success
  assert_output "https://nodejs.org/download/rc"
}

@test "test routes to default downloads mirror" {
  run n N_TEST_DISPLAY_MIRROR_URL test
  assert_success
  assert_output "https://nodejs.org/download/test"
}

@test "next-nightly routes to default downloads mirror" {
  run n N_TEST_DISPLAY_MIRROR_URL next-nightly
  assert_success
  assert_output "https://nodejs.org/download/next-nightly"
}

@test "v8-canary routes to default downloads mirror" {
  run n N_TEST_DISPLAY_MIRROR_URL v8-canary
  assert_success
  assert_output "https://nodejs.org/download/v8-canary"
}


# Custom sources are honoured for each stream

@test "custom N_NODE_MIRROR is used for releases" {
  N_NODE_MIRROR="https://example.com/node" run n N_TEST_DISPLAY_MIRROR_URL 18.0.0
  assert_success
  assert_output "https://example.com/node"
}

@test "custom N_NODE_MIRROR flows into the release tarball url" {
  N_NODE_MIRROR="https://example.com/node" run n N_TEST_DISPLAY_TARBALL_URL 999.999.999
  assert_success
  assert_output --partial "https://example.com/node/v999.999.999/node-v999.999.999-"
}

@test "trailing slash on N_NODE_MIRROR is trimmed" {
  N_NODE_MIRROR="https://example.com/node/" run n N_TEST_DISPLAY_MIRROR_URL 18.0.0
  assert_success
  assert_output "https://example.com/node"
}

@test "legacy NODE_MIRROR is used for releases" {
  NODE_MIRROR="https://legacy.example/node" run n N_TEST_DISPLAY_MIRROR_URL 18.0.0
  assert_success
  assert_output "https://legacy.example/node"
}

@test "custom N_NODE_DOWNLOAD_MIRROR is used for nightly" {
  N_NODE_DOWNLOAD_MIRROR="https://example.com/dl" run n N_TEST_DISPLAY_MIRROR_URL nightly
  assert_success
  assert_output "https://example.com/dl/nightly"
}


# The two streams stay separate

@test "custom downloads mirror does not affect release routing" {
  N_NODE_DOWNLOAD_MIRROR="https://example.com/dl" run n N_TEST_DISPLAY_MIRROR_URL 18.0.0
  assert_success
  assert_output "https://nodejs.org/dist"
}

@test "custom node mirror does not affect nightly routing" {
  N_NODE_MIRROR="https://example.com/node" run n N_TEST_DISPLAY_MIRROR_URL nightly
  assert_success
  assert_output "https://nodejs.org/download/nightly"
}


# Regression: routing must not leak state between versions in one invocation
# (previously a release after a download stream stayed on the download mirror).

@test "download stream then release routes each correctly" {
  run n N_TEST_DISPLAY_MIRROR_URL nightly 18.0.0
  assert_success
  assert_line --index 0 "https://nodejs.org/download/nightly"
  assert_line --index 1 "https://nodejs.org/dist"
}

@test "release then download stream routes each correctly" {
  run n N_TEST_DISPLAY_MIRROR_URL 18.0.0 rc/19
  assert_success
  assert_line --index 0 "https://nodejs.org/dist"
  assert_line --index 1 "https://nodejs.org/download/rc"
}
