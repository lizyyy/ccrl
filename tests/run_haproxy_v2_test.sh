#!/bin/sh
# Build and run the PROXY protocol v2 header parser verification.
# Exits non-zero if any check fails. Honors $CC (defaults to cc).

DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
CC=${CC:-cc}
OUT="${TMPDIR:-/tmp}/haproxy_v2_test.$$"

"$CC" -Wall -Wextra -o "$OUT" "$DIR/haproxy_v2_test.c" || exit 1
"$OUT"
rc=$?
rm -f "$OUT"
exit $rc
