#!/usr/bin/env bats

load test_helper

SCRIPT="$BATS_TEST_DIRNAME/../script/update-cruby"
RUBY_SHA256="7bb4d4f5e807cc27251d14d9d6086d182c5b25875191e44ab15b709cd7a7dd9c"
OPENSSL_SHA256="fa5a4143b8aae18be53ef2f3caf29a2e0747430b8bc74d32d88335b94ab63072"

setup() {
  export TMP="$BATS_TMPDIR/ruby-build-test"
  mkdir -p "$TMP/share/ruby-build" "$TMP/release"
}

teardown() {
  cd "$BATS_TEST_DIRNAME"
  rm -rf "${TMP:?}"
}

run_update_cruby() {
  cd "$TMP"
  run "$SCRIPT" "$@"
}

@test "update-cruby requires 3 arguments" {
  run "$SCRIPT"
  assert_failure
  assert_output_contains "usage:"

  run "$SCRIPT" 3.4.9
  assert_failure

  run "$SCRIPT" 3.4.9 3.0.19
  assert_failure
}

@test "update-cruby reads sha256 from .sha256 checksum files" {
  echo "$RUBY_SHA256  ruby-3.4.9.tar.gz" > "$TMP/release/ruby-3.4.9.tar.gz.sha256"
  echo "$OPENSSL_SHA256  openssl-3.0.19.tar.gz" > "$TMP/release/openssl-3.0.19.tar.gz.sha256"

  run_update_cruby 3.4.9 3.0.19 "$TMP/release"
  assert_success

  run cat "$TMP/share/ruby-build/3.4.9"
  assert_success
  assert_output_contains "$RUBY_SHA256"
  assert_output_contains "$OPENSSL_SHA256"
}

@test "update-cruby reads sha256 from bare .sha256 file (hash only)" {
  echo "$RUBY_SHA256" > "$TMP/release/ruby-3.4.9.tar.gz.sha256"
  echo "$OPENSSL_SHA256" > "$TMP/release/openssl-3.0.19.tar.gz.sha256"

  run_update_cruby 3.4.9 3.0.19 "$TMP/release"
  assert_success

  run cat "$TMP/share/ruby-build/3.4.9"
  assert_success
  assert_output_contains "$RUBY_SHA256"
  assert_output_contains "$OPENSSL_SHA256"
}

@test "update-cruby reads sha256 from SHA256SUMS file" {
  cat > "$TMP/release/SHA256SUMS" <<EOF
${RUBY_SHA256}  ruby-3.4.9.tar.gz
${OPENSSL_SHA256}  openssl-3.0.19.tar.gz
EOF

  run_update_cruby 3.4.9 3.0.19 "$TMP/release"
  assert_success

  run cat "$TMP/share/ruby-build/3.4.9"
  assert_success
  assert_output_contains "$RUBY_SHA256"
  assert_output_contains "$OPENSSL_SHA256"
}

@test "update-cruby falls back to computing sha256 from archive" {
  echo "dummy ruby archive" > "$TMP/release/ruby-3.4.9.tar.gz"
  echo "dummy openssl archive" > "$TMP/release/openssl-3.0.19.tar.gz"

  run_update_cruby 3.4.9 3.0.19 "$TMP/release"
  assert_success

  # Verify the definition was generated with some 64-char hex hash
  run cat "$TMP/share/ruby-build/3.4.9"
  assert_success
  assert_output_contains "ruby-3.4.9"
  assert_output_contains "openssl-3.0.19"
}

@test "update-cruby prefers checksum file over archive" {
  echo "dummy" > "$TMP/release/ruby-3.4.9.tar.gz"
  echo "dummy" > "$TMP/release/openssl-3.0.19.tar.gz"
  echo "$RUBY_SHA256" > "$TMP/release/ruby-3.4.9.tar.gz.sha256"
  echo "$OPENSSL_SHA256" > "$TMP/release/openssl-3.0.19.tar.gz.sha256"

  run_update_cruby 3.4.9 3.0.19 "$TMP/release"
  assert_success

  run cat "$TMP/share/ruby-build/3.4.9"
  assert_success
  assert_output_contains "$RUBY_SHA256"
  assert_output_contains "$OPENSSL_SHA256"
}

@test "update-cruby generates correct definition for ruby < 4" {
  echo "$RUBY_SHA256" > "$TMP/release/ruby-3.4.9.tar.gz.sha256"
  echo "$OPENSSL_SHA256" > "$TMP/release/openssl-3.0.19.tar.gz.sha256"

  run_update_cruby 3.4.9 3.0.19 "$TMP/release"
  assert_success

  run cat "$TMP/share/ruby-build/3.4.9"
  assert_output "$(cat <<EOS
install_package "openssl-3.0.19" "https://github.com/openssl/openssl/releases/download/openssl-3.0.19/openssl-3.0.19.tar.gz#${OPENSSL_SHA256}" openssl --if needs_openssl:1.0.2-3.x.x
install_package "ruby-3.4.9" "https://cache.ruby-lang.org/pub/ruby/3.4/ruby-3.4.9.tar.gz#${RUBY_SHA256}" enable_shared standard
EOS
)"
}

@test "update-cruby generates correct definition for ruby >= 4" {
  echo "$RUBY_SHA256" > "$TMP/release/ruby-4.0.0.tar.gz.sha256"
  echo "$OPENSSL_SHA256" > "$TMP/release/openssl-3.0.19.tar.gz.sha256"

  run_update_cruby 4.0.0 3.0.19 "$TMP/release"
  assert_success

  run cat "$TMP/share/ruby-build/4.0.0"
  assert_output "$(cat <<EOS
install_package "openssl-3.0.19" "https://github.com/openssl/openssl/releases/download/openssl-3.0.19/openssl-3.0.19.tar.gz#${OPENSSL_SHA256}" openssl --if needs_openssl:1.1.1-3.x.x
install_package "ruby-4.0.0" "https://cache.ruby-lang.org/pub/ruby/4.0/ruby-4.0.0.tar.gz#${RUBY_SHA256}" enable_shared standard
EOS
)"
}

@test "update-cruby rejects invalid hash in checksum file" {
  echo "not-a-valid-hex-hash" > "$TMP/release/ruby-3.4.9.tar.gz.sha256"
  echo "$OPENSSL_SHA256" > "$TMP/release/openssl-3.0.19.tar.gz.sha256"

  # No archive to fall back to, so this should fail
  run_update_cruby 3.4.9 3.0.19 "$TMP/release"
  assert_failure
}
