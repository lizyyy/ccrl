#!/usr/bin/env bats

load test_helper

@test "installs ruby-build into PREFIX" {
  mkdir -p "$TMP"
  cd "$TMP"
  PREFIX="${PWD}/usr" run "${BATS_TEST_DIRNAME}/../install.sh"
  assert_success ""

  cd usr

  assert [ -x bin/ruby-build ]
  assert [ -x bin/rbenv-install ]
  assert [ -x bin/rbenv-uninstall ]

  assert [ -e share/ruby-build/1.8.6-p383 ]
  assert [ -e share/ruby-build/ree-1.8.7-2012.02 ]
  assert [ -e share/man/man1/ruby-build.1 ]
  assert [ ! -e share/man/man1/ruby-build.1.adoc ]
}

@test "build definitions don't have the executable bit" {
  mkdir -p "$TMP"
  cd "$TMP"
  PREFIX="${PWD}/usr" run "${BATS_TEST_DIRNAME}/../install.sh"
  assert_success ""

  run $BASH -c 'ls -l usr/share/ruby-build | tail -2 | cut -c1-10'
  assert_output <<OUT
-rw-r--r--
-rw-r--r--
OUT
}

@test "overwrites old installation" {
  mkdir -p "$TMP"
  cd "$TMP"
  mkdir -p bin share/ruby-build
  touch bin/ruby-build
  touch share/ruby-build/1.8.6-p383

  PREFIX="$PWD" run "${BATS_TEST_DIRNAME}/../install.sh"
  assert_success ""

  assert [ -x bin/ruby-build ]
  run grep "install_package" share/ruby-build/1.8.6-p383
  assert_success
}

@test "unrelated files are untouched" {
  mkdir -p "$TMP"
  cd "$TMP"
  mkdir -p bin share/bananas
  chmod g-w bin
  touch bin/bananas
  touch share/bananas/docs

  PREFIX="$PWD" run "${BATS_TEST_DIRNAME}/../install.sh"
  assert_success ""

  assert [ -e bin/bananas ]
  assert [ -e share/bananas/docs ]

  run ls -ld bin
  assert_equal "r-x" "${output:4:3}"
}

@test "installs ruby-build with DESTDIR and PREFIX" {
  mkdir -p "$TMP"
  cd "$TMP"
  DESTDIR="${PWD}/stage" PREFIX="/opt/ruby-build" run "${BATS_TEST_DIRNAME}/../install.sh"
  assert_success ""

  cd stage/opt/ruby-build

  assert [ -x bin/ruby-build ]
  assert [ -x bin/rbenv-install ]
  assert [ -x bin/rbenv-uninstall ]

  assert [ -e share/ruby-build/1.8.6-p383 ]
  assert [ -e share/ruby-build/ree-1.8.7-2012.02 ]
  assert [ -e share/man/man1/ruby-build.1 ]
  assert [ ! -e share/man/man1/ruby-build.1.adoc ]
}

@test "DESTDIR with default PREFIX installs under DESTDIR/usr/local" {
  mkdir -p "$TMP"
  cd "$TMP"
  DESTDIR="${PWD}/stage" run "${BATS_TEST_DIRNAME}/../install.sh"
  assert_success ""

  cd stage/usr/local

  assert [ -x bin/ruby-build ]
  assert [ -x bin/rbenv-install ]
  assert [ -x bin/rbenv-uninstall ]

  assert [ -e share/ruby-build/1.8.6-p383 ]
  assert [ -e share/man/man1/ruby-build.1 ]
}

@test "DESTDIR: build definitions don't have the executable bit" {
  mkdir -p "$TMP"
  cd "$TMP"
  DESTDIR="${PWD}/stage" PREFIX="/usr" run "${BATS_TEST_DIRNAME}/../install.sh"
  assert_success ""

  run $BASH -c 'ls -l stage/usr/share/ruby-build | tail -2 | cut -c1-10'
  assert_output <<OUT
-rw-r--r--
-rw-r--r--
OUT
}

@test "DESTDIR: overwrites old installation" {
  mkdir -p "$TMP"
  cd "$TMP"
  mkdir -p stage/usr/bin stage/usr/share/ruby-build
  touch stage/usr/bin/ruby-build
  touch stage/usr/share/ruby-build/1.8.6-p383

  DESTDIR="${PWD}/stage" PREFIX="/usr" run "${BATS_TEST_DIRNAME}/../install.sh"
  assert_success ""

  assert [ -x stage/usr/bin/ruby-build ]
  run grep "install_package" stage/usr/share/ruby-build/1.8.6-p383
  assert_success
}

@test "DESTDIR: unrelated files outside destdir are untouched" {
  mkdir -p "$TMP"
  cd "$TMP"
  mkdir -p stage/usr/bin stage/usr/share/bananas
  chmod g-w stage/usr/bin
  touch stage/usr/bin/bananas
  touch stage/usr/share/bananas/docs

  DESTDIR="${PWD}/stage" PREFIX="/usr" run "${BATS_TEST_DIRNAME}/../install.sh"
  assert_success ""

  assert [ -e stage/usr/bin/bananas ]
  assert [ -e stage/usr/share/bananas/docs ]

  run ls -ld stage/usr/bin
  assert_equal "r-x" "${output:4:3}"
}
