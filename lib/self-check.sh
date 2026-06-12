# shellcheck shell=sh disable=SC2004

# Installation self-check functions
# Verifies that the shellspec installation tree is complete and functional.
# Sourced by the main shellspec script when --self-check is specified.

# Entry point: run all self-checks and return 0 on success, 1 on failure
run_self_check() {
  _self_check_total=0
  _self_check_pass=0
  _self_check_fail=0
  _self_check_failed=0

  # Detect the shell for the smoke test if not already set
  _self_check_shell="${SHELLSPEC_SHELL:-sh}"
  if [ ! "$_self_check_shell" ]; then
    _self_check_shell="sh"
  fi

  _self_check_header
  _self_check_main_script || _self_check_failed=1
  _self_check_stub || _self_check_failed=1
  _self_check_libexec || _self_check_failed=1
  _self_check_lib || _self_check_failed=1
  _self_check_support_bin || _self_check_failed=1
  _self_check_smoke_test || _self_check_failed=1
  _self_check_summary

  [ "$_self_check_failed" -eq 0 ]
}

_self_check_header() {
  "${SHELLSPEC_PRINTF:-printf}" 'ShellSpec self-check (version %s)\n' "$SHELLSPEC_VERSION"
  "${SHELLSPEC_PRINTF:-printf}" 'Root: %s\n\n' "$SHELLSPEC_ROOT"
}

_self_check_ok() {
  _self_check_total=$((_self_check_total + 1))
  _self_check_pass=$((_self_check_pass + 1))
  "${SHELLSPEC_PRINTF:-printf}" '  [OK]   %s\n' "$1"
}

_self_check_ng() {
  _self_check_total=$((_self_check_total + 1))
  _self_check_fail=$((_self_check_fail + 1))
  "${SHELLSPEC_PRINTF:-printf}" '  [FAIL] %s\n' "$1"
}

_self_check_main_script() {
  "${SHELLSPEC_PRINTF:-printf}" 'Main script:\n'
  if [ -f "$SHELLSPEC_SELF" ]; then
    _self_check_ok "main script exists"
  else
    _self_check_ng "main script not found: $SHELLSPEC_SELF"
    return 1
  fi
  if [ -x "$SHELLSPEC_SELF" ]; then
    _self_check_ok "main script is executable"
  else
    _self_check_ng "main script is not executable: $SHELLSPEC_SELF"
  fi
}

_self_check_stub() {
  "${SHELLSPEC_PRINTF:-printf}" '\nStub resolution:\n'
  # Look for the stub at two candidate locations:
  #   1. $SHELLSPEC_ROOT/../bin/shellspec       (source tree layout)
  #   2. $SHELLSPEC_ROOT/../../bin/shellspec     (installed: $PREFIX/lib/shellspec -> $PREFIX/bin)
  _stub_file=""
  for _stub_dir in "${SHELLSPEC_ROOT%/*}/bin" "${SHELLSPEC_ROOT%/*/*}/bin"; do
    if [ -f "$_stub_dir/shellspec" ] && [ "$_stub_dir/shellspec" != "$SHELLSPEC_SELF" ]; then
      _stub_file="$_stub_dir/shellspec"
      break
    fi
  done

  if [ "$_stub_file" ]; then
    _self_check_ok "stub found at $_stub_file"
    # Verify the stub actually works by running --version through it
    _stub_version=$("$_self_check_shell" "$_stub_file" --version 2>&1) || _stub_version=""
    if [ "$_stub_version" = "$SHELLSPEC_VERSION" ]; then
      _self_check_ok "stub executes correctly (version: $_stub_version)"
    elif [ "$_stub_version" ]; then
      _self_check_ng "stub version mismatch: expected '$SHELLSPEC_VERSION', got '$_stub_version'"
    else
      _self_check_ng "stub failed to execute"
    fi
  else
    # No stub found - this is expected when running from source tree
    "${SHELLSPEC_PRINTF:-printf}" '  [SKIP] no stub found (expected in installed tree only)\n'
  fi
}

_self_check_libexec() {
  "${SHELLSPEC_PRINTF:-printf}" '\nLibexec scripts:\n'
  _libexec_count=0
  _libexec_missing=0

  # Collect libexec file list using find (set -f disables glob)
  _libexec_files=$("${SHELLSPEC_FIND:-find}" "$SHELLSPEC_LIBEXEC" -maxdepth 1 \
    -name 'shellspec-*' -type f 2>/dev/null | "${SHELLSPEC_SORT:-sort}") ||:

  if [ ! "$_libexec_files" ]; then
    _self_check_ng "no libexec scripts found in $SHELLSPEC_LIBEXEC"
    return 1
  fi

  _saved_IFS=$IFS
  IFS='
'
  for _f in $_libexec_files; do
    IFS=$_saved_IFS
    _libexec_count=$((_libexec_count + 1))
    _name=${_f#"$SHELLSPEC_LIBEXEC"/}
    if [ -x "$_f" ]; then
      _self_check_ok "$_name"
    else
      _self_check_ng "$_name (not executable)"
      _libexec_missing=1
    fi
  done
  IFS=$_saved_IFS

  "${SHELLSPEC_PRINTF:-printf}" '  (%d file(s) checked)\n' "$_libexec_count"
  [ "$_libexec_missing" -eq 0 ]
}

_self_check_lib() {
  "${SHELLSPEC_PRINTF:-printf}" '\nLibrary files:\n'
  _lib_missing=0

  # Check LICENSE in root
  if [ -f "$SHELLSPEC_ROOT/LICENSE" ]; then
    _self_check_ok "LICENSE"
  else
    _self_check_ng "LICENSE not found"
    _lib_missing=1
  fi

  # Check support-bin.sh
  if [ -f "$SHELLSPEC_LIB/support-bin.sh" ]; then
    _self_check_ok "lib/support-bin.sh"
  else
    _self_check_ng "lib/support-bin.sh not found"
    _lib_missing=1
  fi

  # Count all files under lib/
  _lib_count=$("${SHELLSPEC_FIND:-find}" "$SHELLSPEC_LIB" -type f 2>/dev/null | wc -l)
  _lib_count=${_lib_count##* }
  _lib_count=${_lib_count:-0}
  if [ "$_lib_count" -gt 0 ]; then
    _self_check_ok "lib/ contains $_lib_count file(s)"
  else
    _self_check_ng "lib/ is empty or not found"
    _lib_missing=1
  fi

  [ "$_lib_missing" -eq 0 ]
}

_self_check_support_bin() {
  "${SHELLSPEC_PRINTF:-printf}" '\nSupport-bin:\n'
  if [ -f "$SHELLSPEC_SUPPORT_BIN" ]; then
    _self_check_ok "support-bin.sh available at $SHELLSPEC_SUPPORT_BIN"
  else
    _self_check_ng "support-bin.sh not found: $SHELLSPEC_SUPPORT_BIN"
    return 1
  fi
}

_self_check_smoke_test() {
  "${SHELLSPEC_PRINTF:-printf}" '\nSmoke test:\n'

  # Run --version in a subshell to avoid disturbing current state
  _smoke_output=$("$_self_check_shell" "$SHELLSPEC_SELF" --version 2>&1) || {
    _self_check_ng "shellspec --version failed"
    return 1
  }

  case $_smoke_output in
    *"$SHELLSPEC_VERSION"*)
      _self_check_ok "shellspec --version outputs '$_smoke_output'"
      ;;
    *)
      _self_check_ng "shellspec --version output unexpected: '$_smoke_output'"
      return 1
      ;;
  esac

  # Verify the shell can source the core library
  if "$_self_check_shell" -c ". \"\$1\"" -- "$SHELLSPEC_LIB/libexec/shellspec.sh" 2>/dev/null; then
    _self_check_ok "shell ($_self_check_shell) can source core library"
  else
    _self_check_ng "shell ($_self_check_shell) cannot source core library"
    return 1
  fi
}

_self_check_summary() {
  "${SHELLSPEC_PRINTF:-printf}" '\n---\n'
  "${SHELLSPEC_PRINTF:-printf}" 'Result: %d/%d passed' "$_self_check_pass" "$_self_check_total"
  if [ "$_self_check_fail" -gt 0 ]; then
    "${SHELLSPEC_PRINTF:-printf}" ' (%d FAILED)\n' "$_self_check_fail"
  else
    "${SHELLSPEC_PRINTF:-printf}" '\n'
  fi
}
