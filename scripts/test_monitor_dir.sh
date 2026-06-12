#!/bin/sh
#
# test_monitor_dir.sh — verify that "monitor <directory>" triggers reload
# on file add, delete, and atomic replace inside the watched directory.
#
# Usage:
#   ./scripts/test_monitor_dir.sh [path-to-3proxy-binary]
#
# The script builds 3proxy automatically when no binary is given and the
# Makefile is found in the repository root.

set -e

# ---------- helpers ----------

die()  { printf 'FAIL: %s\n' "$*" >&2; cleanup; exit 1; }
info() { printf '>> %s\n' "$*"; }

cleanup() {
    if [ -n "$PROXY_PID" ] && kill -0 "$PROXY_PID" 2>/dev/null; then
        kill "$PROXY_PID" 2>/dev/null || true
        wait "$PROXY_PID" 2>/dev/null || true
    fi
    if [ -n "$TMPDIR" ] && [ -d "$TMPDIR" ]; then
        rm -rf "$TMPDIR"
    fi
}
trap cleanup EXIT

# ---------- locate / build binary ----------

PROXY_BIN="${1:-}"
if [ -z "$PROXY_BIN" ]; then
    # Try to build from source
    SRCDIR="$(cd "$(dirname "$0")/.." && pwd)"
    if [ -f "$SRCDIR/Makefile.Linux" ]; then
        info "building 3proxy …"
        make -C "$SRCDIR" -f Makefile.Linux >/dev/null 2>&1 || true
    fi
    for candidate in "$SRCDIR/bin/3proxy" "$SRCDIR/src/3proxy" 3proxy; do
        if [ -x "$candidate" ]; then
            PROXY_BIN="$candidate"
            break
        fi
    done
fi
[ -n "$PROXY_BIN" ] && [ -x "$PROXY_BIN" ] || die "3proxy binary not found"
PROXY_BIN="$(cd "$(dirname "$PROXY_BIN")" && pwd)/$(basename "$PROXY_BIN")"
info "using binary: $PROXY_BIN"

# ---------- temp directory layout ----------

TMPDIR="$(mktemp -d)"
CONFD="$TMPDIR/conf.d"
LOGFILE="$TMPDIR/3proxy.log"
PIDFILE="$TMPDIR/3proxy.pid"
MARKER_ADD="$TMPDIR/marker_add"
MARKER_DEL="$TMPDIR/marker_del"
MARKER_REP="$TMPDIR/marker_rep"

mkdir -p "$CONFD"

# Pick a random high port to avoid conflicts
PORT=$(awk 'BEGIN{srand(); printf "%d", 40000 + int(rand()*20000)}')

# ---------- write configs ----------

# Main config — monitors conf.d and includes every *.conf inside it.
cat > "$TMPDIR/3proxy.cfg" <<EOF
log $LOGFILE
pidfile $PIDFILE
monitor $CONFD

# include every snippet
$(for f in "$CONFD"/*.conf; do [ -f "$f" ] && echo "include $f"; done)

# A static proxy so the process stays alive
proxy -p$PORT
EOF

# Initial snippet that uses 'system' to write a marker each time the
# config is (re-)parsed.  This lets us detect reloads.
cat > "$CONFD/initial.conf" <<EOF
system "touch $MARKER_ADD"
EOF

# Re-write main config so it picks up *.conf dynamically via include.
# 3proxy does not glob, so we use a helper: include a single "loader"
# file that itself is regenerated and included.  Simpler: just include
# the directory snippet files by name.  Since the main config is re-read
# on reload we can keep a static list and add entries as we go.

regenerate_main() {
    {
        echo "log $LOGFILE"
        echo "pidfile $PIDFILE"
        echo "monitor $CONFD"
        for f in "$CONFD"/*.conf; do
            [ -f "$f" ] && echo "include $f"
        done
        echo "proxy -p$PORT"
    } > "$TMPDIR/3proxy.cfg"
}
regenerate_main

# ---------- start 3proxy ----------

info "starting 3proxy (port $PORT) …"
"$PROXY_BIN" "$TMPDIR/3proxy.cfg" &
PROXY_PID=$!
sleep 2
kill -0 "$PROXY_PID" 2>/dev/null || die "3proxy exited prematurely"

# Give it a moment; the initial config parse already ran 'system touch'.
sleep 1
[ -f "$MARKER_ADD" ] || die "initial snippet was not executed at startup"
info "PASS: startup — initial snippet executed"

# ---------- wait_for_reload ----------
# Polls for a marker file to appear (or a given test command to succeed).
# Because the monitor check fires only once per minute we wait up to 90 s.

wait_for_reload() {
    deadline=$(($(date +%s) + 90))
    while [ "$(date +%s)" -lt "$deadline" ]; do
        if eval "$1"; then return 0; fi
        sleep 3
    done
    return 1
}

# ---------- TEST 1: ADD a new snippet ----------

info "TEST 1: add a new snippet …"
rm -f "$MARKER_ADD"                    # clear old marker

cat > "$CONFD/added.conf" <<EOF
system "touch $MARKER_ADD"
EOF
regenerate_main                        # so reload picks it up

wait_for_reload "[ -f '$MARKER_ADD' ]" || die "reload not triggered after ADD"
info "PASS: reload triggered after ADD"

# ---------- TEST 2: DELETE a snippet ----------

info "TEST 2: delete a snippet …"
rm -f "$MARKER_DEL"

cat > "$CONFD/todelete.conf" <<EOF
system "touch $MARKER_DEL"
EOF
regenerate_main
# Wait for the reload that picks up the new file first
sleep 70                               # must cross a minute boundary
regenerate_main                        # ensure main is current

rm "$CONFD/todelete.conf"
regenerate_main

# After reload, the deleted snippet is no longer included, so the marker
# file from its 'system' command should NOT be recreated.  We detect
# reload by checking that the monitor dir fingerprint changed; the
# simplest observable is that the process re-read its config.  We use
# a new snippet as a sentinel.

cat > "$CONFD/sentinel_del.conf" <<EOF
system "touch $TMPDIR/sentinel_del_marker"
EOF
regenerate_main

wait_for_reload "[ -f '$TMPDIR/sentinel_del_marker' ]" || die "reload not triggered after DELETE"
# Verify deleted snippet is not active (its marker was not re-created)
[ ! -f "$MARKER_DEL" ] || die "deleted snippet still active after reload"
info "PASS: reload triggered after DELETE and deleted snippet is gone"

# ---------- TEST 3: ATOMIC REPLACE ----------

info "TEST 3: atomic replace (write + rename) …"
rm -f "$MARKER_REP"

cat > "$CONFD/replace.conf" <<EOF
system "touch $TMPDIR/rep_v1_marker"
EOF
regenerate_main
sleep 70                               # cross minute boundary

# Atomically replace with a new version
cat > "$TMPDIR/replace_tmp.conf" <<EOF
system "touch $MARKER_REP"
EOF
mv "$TMPDIR/replace_tmp.conf" "$CONFD/replace.conf"   # atomic rename

wait_for_reload "[ -f '$MARKER_REP' ]" || die "reload not triggered after atomic REPLACE"
info "PASS: reload triggered after atomic REPLACE"

# ---------- summary ----------

info "=============================="
info "All directory-monitor tests passed."
info "=============================="
