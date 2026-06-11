#!/usr/bin/env bash

set -e

BATS_ROOT="${0%/*}"
PREFIX="${1%/}"
LIBDIR="${2:-lib}"

if [[ -z "$PREFIX" ]]; then
  printf '%s\n' \
    "usage: $0 <prefix> [base_libdir]" \
    "  e.g. $0 /usr/local" \
    "       $0 /usr/local lib64" \
    "" \
    "Set the DESTDIR environment variable to stage the installation under a" \
    "packaging directory. Files are written to \$DESTDIR<prefix>, e.g." \
    "       DESTDIR=/tmp/stage $0 /usr/local" >&2
  exit 1
fi

# DESTDIR (GNU convention) prepends a staging directory to every install path
# without changing the paths baked into the installed files. bin/bats computes
# its BATS_ROOT relative to its own location at runtime, and below we only patch
# the relative BATS_BASE_LIBDIR, so nothing references DESTDIR. Once the staged
# tree is moved into place the installed bats resolves the final <prefix>.
DESTDIR="${DESTDIR%/}"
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

if [[ -n "$DESTDIR" ]]; then
  echo "Installed Bats to $INSTALL_PREFIX/bin/bats (staged for prefix $PREFIX/bin/bats)"
else
  echo "Installed Bats to $PREFIX/bin/bats"
fi
