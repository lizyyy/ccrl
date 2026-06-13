#!/usr/bin/env bats

load test_helper

SCRIPT="$BATS_TEST_DIRNAME/../script/update-jruby"
JRUBY_SHA256="c8b8c5a7a1581fdba3ba73f7c375f793f6528117b444cc6baf6fb29bbcf9696d"

setup() {
  export TMP="$BATS_TMPDIR/ruby-build-test"
  mkdir -p "$TMP/share/ruby-build" "$TMP/release"
}

teardown() {
  cd "$BATS_TEST_DIRNAME"
  rm -rf "${TMP:?}"
}

run_update_jruby() {
  cd "$TMP"
  run "$SCRIPT" "$@"
}

@test "update-jruby requires 2 arguments" {
  run "$SCRIPT"
  assert_failure
  assert_output_contains "usage:"

  run "$SCRIPT" 9.4.15.0
  assert_failure
}

@test "update-jruby reads sha256 from .sha256 checksum file" {
  echo "$JRUBY_SHA256  jruby-dist-9.4.15.0-bin.tar.gz" > "$TMP/release/jruby-dist-9.4.15.0-bin.tar.gz.sha256"

  run_update_jruby 9.4.15.0 "$TMP/release"
  assert_success

  run cat "$TMP/share/ruby-build/jruby-9.4.15.0"
  assert_success
  assert_output_contains "$JRUBY_SHA256"
}

@test "update-jruby reads sha256 from bare .sha256 file (hash only)" {
  echo "$JRUBY_SHA256" > "$TMP/release/jruby-dist-9.4.15.0-bin.tar.gz.sha256"

  run_update_jruby 9.4.15.0 "$TMP/release"
  assert_success

  run cat "$TMP/share/ruby-build/jruby-9.4.15.0"
  assert_success
  assert_output_contains "$JRUBY_SHA256"
}

@test "update-jruby reads sha256 from SHA256SUMS file" {
  echo "${JRUBY_SHA256}  jruby-dist-9.4.15.0-bin.tar.gz" > "$TMP/release/SHA256SUMS"

  run_update_jruby 9.4.15.0 "$TMP/release"
  assert_success

  run cat "$TMP/share/ruby-build/jruby-9.4.15.0"
  assert_success
  assert_output_contains "$JRUBY_SHA256"
}

@test "update-jruby skips download when checksum file exists" {
  echo "$JRUBY_SHA256" > "$TMP/release/jruby-dist-9.4.15.0-bin.tar.gz.sha256"

  # No archive, no wget stub — if it tries to download, it will fail
  run_update_jruby 9.4.15.0 "$TMP/release"
  assert_success
}

@test "update-jruby falls back to computing sha256 from existing archive" {
  echo "dummy jruby archive" > "$TMP/release/jruby-dist-9.4.15.0-bin.tar.gz"

  run_update_jruby 9.4.15.0 "$TMP/release"
  assert_success

  # Verify a definition was generated with some hash
  run cat "$TMP/share/ruby-build/jruby-9.4.15.0"
  assert_success
  assert_output_contains "jruby-9.4.15.0"
}

@test "update-jruby downloads archive when not present and no checksum file" {
  stub wget "-O * * : echo dummy > \$2"

  run_update_jruby 9.4.15.0 "$TMP/release"
  assert_success

  run cat "$TMP/share/ruby-build/jruby-9.4.15.0"
  assert_success
  assert_output_contains "jruby-9.4.15.0"

  unstub wget
}

@test "update-jruby generates correct definition for jruby < 10" {
  echo "$JRUBY_SHA256" > "$TMP/release/jruby-dist-9.4.15.0-bin.tar.gz.sha256"

  run_update_jruby 9.4.15.0 "$TMP/release"
  assert_success

  run cat "$TMP/share/ruby-build/jruby-9.4.15.0"
  assert_output "$(cat <<EOS
require_java 8
install_package "jruby-9.4.15.0" "https://repo1.maven.org/maven2/org/jruby/jruby-dist/9.4.15.0/jruby-dist-9.4.15.0-bin.tar.gz#${JRUBY_SHA256}" jruby
EOS
)"
}

@test "update-jruby generates correct definition for jruby >= 10" {
  echo "$JRUBY_SHA256" > "$TMP/release/jruby-dist-10.0.0.0-bin.tar.gz.sha256"

  run_update_jruby 10.0.0.0 "$TMP/release"
  assert_success

  run cat "$TMP/share/ruby-build/jruby-10.0.0.0"
  assert_output "$(cat <<EOS
require_java 21
install_package "jruby-10.0.0.0" "https://repo1.maven.org/maven2/org/jruby/jruby-dist/10.0.0.0/jruby-dist-10.0.0.0-bin.tar.gz#${JRUBY_SHA256}" jruby
EOS
)"
}

@test "update-jruby prefers checksum file over archive" {
  echo "dummy" > "$TMP/release/jruby-dist-9.4.15.0-bin.tar.gz"
  echo "$JRUBY_SHA256" > "$TMP/release/jruby-dist-9.4.15.0-bin.tar.gz.sha256"

  run_update_jruby 9.4.15.0 "$TMP/release"
  assert_success

  run cat "$TMP/share/ruby-build/jruby-9.4.15.0"
  assert_success
  assert_output_contains "$JRUBY_SHA256"
}

@test "update-jruby rejects invalid hash in checksum file" {
  echo "not-a-valid-hex-hash" > "$TMP/release/jruby-dist-9.4.15.0-bin.tar.gz.sha256"

  # No archive to fall back to, no wget — should fail
  run_update_jruby 9.4.15.0 "$TMP/release"
  assert_failure
}
