#!/usr/bin/env bash

set -e

BATS_ROOT="${0%/*}"
PREFIX="${1%/}"
LIBDIR="${2:-lib}"
DESTDIR="${DESTDIR%/}"

if [[ -z "$PREFIX" ]]; then
  printf '%s\n' \
    "usage: $0 <prefix> [base_libdir]" \
    "  e.g. $0 /usr/local" \
    "       $0 /usr/local lib64" \
    "" \
    "Environment variables:" \
    "  DESTDIR  Staging directory for packaging (default: empty)" \
    "           e.g. DESTDIR=/tmp/staging $0 /usr/local" >&2
  exit 1
fi

# Combine DESTDIR with PREFIX for actual installation path
INSTALL_PREFIX="${DESTDIR}${PREFIX}"

install -d -m 755 "$INSTALL_PREFIX"/{bin,libexec/bats-core,"${LIBDIR}"/bats-core,share/man/man{1,7}}

install -m 755 "$BATS_ROOT/bin"/* "$INSTALL_PREFIX/bin"
install -m 755 "$BATS_ROOT/libexec/bats-core"/* "$INSTALL_PREFIX/libexec/bats-core"
install -m 755 "$BATS_ROOT/lib/bats-core"/* "$INSTALL_PREFIX/${LIBDIR}/bats-core"
install -m 644 "$BATS_ROOT/man/bats.1" "$INSTALL_PREFIX/share/man/man1"
install -m 644 "$BATS_ROOT/man/bats.7" "$INSTALL_PREFIX/share/man/man7"

read -rd '' BATS_EXE_CONTENTS <"$INSTALL_PREFIX/bin/bats" || true
BATS_EXE_CONTENTS=${BATS_EXE_CONTENTS/"BATS_BASE_LIBDIR=lib"/"BATS_BASE_LIBDIR=${LIBDIR}"}
printf "%s" "$BATS_EXE_CONTENTS" >| "$INSTALL_PREFIX/bin/bats"

echo "Installed Bats to $INSTALL_PREFIX/bin/bats"
