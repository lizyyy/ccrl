#!/usr/bin/env bats

load test_helper
export RUBY_BUILD_SKIP_MIRROR=1
export RUBY_BUILD_CACHE_PATH=

setup() {
  export RUBY_BUILD_BUILD_PATH="${TMP}/source"
  mkdir -p "${RUBY_BUILD_BUILD_PATH}"
  # Reset all download-related env vars to prevent leakage between tests
  export RUBY_BUILD_HTTP_CLIENT="curl"
  export RUBY_BUILD_ARIA2_OPTS=
  export RUBY_BUILD_CURL_OPTS=
  export RUBY_BUILD_WGET_OPTS=
  export RUBY_BUILD_DOWNLOAD_TIMEOUT=
  export RUBY_BUILD_MIRROR_URL=
  export RUBY_BUILD_SKIP_MIRROR=1
}

@test "curl download uses RUBY_BUILD_DOWNLOAD_TIMEOUT" {
  export RUBY_BUILD_DOWNLOAD_TIMEOUT=30
  stub curl "-q -fL --connect-timeout 30 -o * http://example.com/* : cp $FIXTURE_ROOT/\${7##*/} \$6"

  install_fixture definitions/without-checksum
  assert_success

  unstub curl
}

@test "wget download uses RUBY_BUILD_DOWNLOAD_TIMEOUT" {
  export RUBY_BUILD_HTTP_CLIENT="wget"
  export RUBY_BUILD_DOWNLOAD_TIMEOUT=30
  stub wget "--timeout=30 -O * http://example.com/* : cp $FIXTURE_ROOT/\${4##*/} \$3"

  install_fixture definitions/without-checksum
  assert_success

  unstub wget
}

@test "aria2c download uses RUBY_BUILD_DOWNLOAD_TIMEOUT" {
  export RUBY_BUILD_HTTP_CLIENT="aria2c"
  export RUBY_BUILD_DOWNLOAD_TIMEOUT=30
  stub aria2c "--allow-overwrite=true --no-conf=true --console-log-level=warn --stderr --connect-timeout=30 -o * http://example.com/* : cp $FIXTURE_ROOT/\${8##*/} \$7"

  install_fixture definitions/without-checksum
  assert_success

  unstub aria2c
}

@test "curl mirror HEAD uses RUBY_BUILD_DOWNLOAD_TIMEOUT" {
  export RUBY_BUILD_SKIP_MIRROR=
  export RUBY_BUILD_MIRROR_URL=http://mirror.example.com
  export RUBY_BUILD_DOWNLOAD_TIMEOUT=30
  local checksum="ba988b1bb4250dee0b9dd3d4d722f9c64b2bacfc805d1b6eba7426bda72dd3c5"
  local mirror_url="${RUBY_BUILD_MIRROR_URL}/$checksum"

  stub shasum true "echo $checksum"
  stub curl "-*I* --connect-timeout 30 $mirror_url : true" \
    "-q -fL --connect-timeout 30 -o * $mirror_url : cp $FIXTURE_ROOT/package-1.0.0.tar.gz \$6"

  install_fixture definitions/with-checksum

  assert_success
  assert [ -x "${INSTALL_ROOT}/bin/package" ]

  unstub curl
  unstub shasum
}

@test "RUBY_BUILD_CURL_OPTS is preserved alongside RUBY_BUILD_DOWNLOAD_TIMEOUT" {
  export RUBY_BUILD_CURL_OPTS="--retry 3"
  export RUBY_BUILD_DOWNLOAD_TIMEOUT=30
  stub curl "-q -fL --retry 3 --connect-timeout 30 -o * http://example.com/* : cp $FIXTURE_ROOT/\${9##*/} \$8"

  install_fixture definitions/without-checksum
  assert_success

  unstub curl
}

@test "RUBY_BUILD_WGET_OPTS is preserved alongside RUBY_BUILD_DOWNLOAD_TIMEOUT" {
  export RUBY_BUILD_HTTP_CLIENT="wget"
  export RUBY_BUILD_WGET_OPTS="--tries=5"
  export RUBY_BUILD_DOWNLOAD_TIMEOUT=30
  stub wget "--tries=5 --timeout=30 -O * http://example.com/* : cp $FIXTURE_ROOT/\${5##*/} \$4"

  install_fixture definitions/without-checksum
  assert_success

  unstub wget
}

@test "RUBY_BUILD_ARIA2_OPTS is preserved alongside RUBY_BUILD_DOWNLOAD_TIMEOUT" {
  export RUBY_BUILD_HTTP_CLIENT="aria2c"
  export RUBY_BUILD_ARIA2_OPTS="--max-connection-per-server=4"
  export RUBY_BUILD_DOWNLOAD_TIMEOUT=30
  stub aria2c "--allow-overwrite=true --no-conf=true --console-log-level=warn --stderr --max-connection-per-server=4 --connect-timeout=30 -o * http://example.com/* : cp $FIXTURE_ROOT/\${9##*/} \$8"

  install_fixture definitions/without-checksum
  assert_success

  unstub aria2c
}

@test "no timeout flags when RUBY_BUILD_DOWNLOAD_TIMEOUT is empty" {
  stub curl "-q -fL -o * http://example.com/* : cp $FIXTURE_ROOT/\${5##*/} \$4"

  install_fixture definitions/without-checksum
  assert_success

  unstub curl
}
