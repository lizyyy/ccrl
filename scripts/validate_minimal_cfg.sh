#!/bin/sh
# validate_minimal_cfg.sh - check a 3proxy config file for directives
# that are incompatible with a minimal (STATIC=true) build.
#
# Usage: validate_minimal_cfg.sh [config-file]
#   If no config file is given, reads from stdin.
#
# Exit codes:
#   0 = config looks OK for minimal build
#   1 = found incompatible directives (details printed to stderr)
#
# This script is a convenience for CI/CD pipelines and operators who
# want to validate configs before deploying to a :minimal container.
# It is NOT a substitute for the runtime preflight checks built into
# 3proxy itself (which are more thorough and authoritative).

set -e

ERRORS=0
WARNINGS=0
HAS_NSERVER=0
HAS_FAKERESOLVE=0
LINENUM=0

if [ -n "$1" ] && [ "$1" != "-" ]; then
    INPUT="$1"
    if [ ! -r "$INPUT" ]; then
        echo "ERROR: cannot read config file: $INPUT" >&2
        exit 1
    fi
else
    INPUT="-"
fi

emit_error() {
    ERRORS=$((ERRORS + 1))
    echo "  ERROR [line $1]: $2" >&2
}

emit_warn() {
    WARNINGS=$((WARNINGS + 1))
    echo "  WARN  [line $1]: $2" >&2
}

# Read the config (handle include directives at one level)
process_line() {
    line="$1"
    LINENUM=$((LINENUM + 1))

    # Skip empty lines and comments
    case "$line" in
        ""|\#*) return ;;
    esac

    # Strip leading whitespace
    stripped=$(echo "$line" | sed 's/^[[:space:]]*//')

    # Get the first word (directive)
    directive=$(echo "$stripped" | awk '{print $1}')

    case "$directive" in
        plugin)
            # Check if it's a built-in plugin (ssl_plugin / pcre_plugin)
            # which are no-ops in full builds but errors in minimal
            arg2=$(echo "$stripped" | awk '{print $3}')
            case "$arg2" in
                ssl_plugin|pcre_plugin)
                    emit_warn "$LINENUM" "'plugin ... $arg2' is a no-op in full builds and an error in minimal builds (NOPLUGINS)"
                    ;;
                *)
                    emit_error "$LINENUM" "'plugin' directive is not supported in minimal builds (NOPLUGINS). Remove or comment out this line."
                    ;;
            esac
            ;;
        radius)
            emit_error "$LINENUM" "'radius' directive requires RADIUS support (OpenSSL). Not available in minimal builds (NORADIUS)."
            ;;
        log)
            target=$(echo "$stripped" | awk '{print $2}')
            case "$target" in
                \&*)
                    emit_error "$LINENUM" "'log &connection_string' (ODBC logging) is not available in minimal builds (no WITH_ODBC)."
                    ;;
                radius)
                    emit_error "$LINENUM" "'log radius' requires RADIUS support. Not available in minimal builds (NORADIUS)."
                    ;;
            esac
            ;;
        nserver)
            HAS_NSERVER=1
            ;;
        fakeresolve)
            HAS_FAKERESOLVE=1
            ;;
        users)
            # Check for CR: (crypt) passwords which need NOCRYPT warning
            if echo "$stripped" | grep -q ':CR:'; then
                emit_warn "$LINENUM" "CR: (crypt) password hashes are not supported in minimal builds (NOCRYPT). Use CL: or NT: instead."
            fi
            ;;
    esac
}

# Process config file
if [ "$INPUT" = "-" ]; then
    while IFS= read -r line || [ -n "$line" ]; do
        process_line "$line"
    done
else
    while IFS= read -r line || [ -n "$line" ]; do
        process_line "$line"
    done < "$INPUT"
fi

# Post-parse checks
if [ "$HAS_NSERVER" -eq 0 ] && [ "$HAS_FAKERESOLVE" -eq 0 ]; then
    emit_error "-" "No 'nserver' or 'fakeresolve' directive found. Minimal builds have the system resolver disabled (NOSTDRESOLVE) and DNS resolution WILL fail without one of these."
fi

# Summary
echo "" >&2
if [ "$ERRORS" -gt 0 ]; then
    echo "RESULT: $ERRORS error(s), $WARNINGS warning(s) found for minimal build compatibility." >&2
    echo "The config is NOT compatible with the :minimal image." >&2
    exit 1
elif [ "$WARNINGS" -gt 0 ]; then
    echo "RESULT: No errors, but $WARNINGS warning(s) found. Review before deploying to :minimal." >&2
    exit 0
else
    echo "RESULT: Config appears compatible with the :minimal image." >&2
    exit 0
fi
