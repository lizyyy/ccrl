#!/usr/bin/env bats

load test_helper

create_command() {
  bin="${NODENV_TEST_DIR}/bin"
  mkdir -p "$bin"
  echo "$2" > "${bin}/$1"
  chmod +x "${bin}/$1"
}

create_plugin_command() {
  local plugin_name="$1"
  local cmd_name="$2"
  local content="$3"
  local plugin_bin="${NODENV_ROOT}/plugins/${plugin_name}/bin"
  mkdir -p "$plugin_bin"
  echo "$content" > "${plugin_bin}/${cmd_name}"
  chmod +x "${plugin_bin}/${cmd_name}"
}

# ---------------------------------------------------------------------------
# Default (non-debug) completion output tests
# ---------------------------------------------------------------------------

@test "command with no completion support" {
  create_command "nodenv-hello" "#!$BASH
    echo hello"
  run nodenv-completions hello
  assert_success
  assert_output "--help"
}

@test "command with completion support" {
  create_command "nodenv-hello" "#!$BASH
# Provide nodenv completions
if [[ \$1 = --complete ]]; then
  echo hello
else
  exit 1
fi"
  run nodenv-completions hello
  assert_success
  assert_output - <<OUT
--help
hello
OUT
}

@test "forwards extra arguments" {
  create_command "nodenv-hello" "#!$BASH
# provide nodenv completions
if [[ \$1 = --complete ]]; then
  shift 1
  for arg; do echo \$arg; done
else
  exit 1
fi"
  run nodenv-completions hello happy world
  assert_success
  assert_output - <<OUT
--help
happy
world
OUT
}

# ---------------------------------------------------------------------------
# Plugin command tests
# ---------------------------------------------------------------------------

@test "plugin command with completion support" {
  create_plugin_command "my-plugin" "nodenv-plugcmd" "#!$BASH
# Provide nodenv completions
if [[ \$1 = --complete ]]; then
  echo option-a
  echo option-b
else
  exit 1
fi"
  PATH="${NODENV_ROOT}/plugins/my-plugin/bin:$PATH" \
    run nodenv-completions plugcmd
  assert_success
  assert_output - <<OUT
--help
option-a
option-b
OUT
}

@test "plugin command without completion support" {
  create_plugin_command "my-plugin" "nodenv-plugcmd" "#!$BASH
echo plugcmd"
  PATH="${NODENV_ROOT}/plugins/my-plugin/bin:$PATH" \
    run nodenv-completions plugcmd
  assert_success
  assert_output "--help"
}

@test "forwards extra arguments to plugin command" {
  create_plugin_command "my-plugin" "nodenv-plugcmd" "#!$BASH
# provide nodenv completions
if [[ \$1 = --complete ]]; then
  shift 1
  for arg; do echo \$arg; done
else
  exit 1
fi"
  PATH="${NODENV_ROOT}/plugins/my-plugin/bin:$PATH" \
    run nodenv-completions plugcmd foo bar
  assert_success
  assert_output - <<OUT
--help
foo
bar
OUT
}

# ---------------------------------------------------------------------------
# Command-not-found test
# ---------------------------------------------------------------------------

@test "command not found in PATH" {
  run nodenv-completions nonexistent
  assert_success
  assert_output "--help"
}

# ---------------------------------------------------------------------------
# Debug mode tests (--debug flag)
# ---------------------------------------------------------------------------

@test "--debug shows command path for command with completions" {
  create_command "nodenv-hello" "#!$BASH
# Provide nodenv completions
if [[ \$1 = --complete ]]; then
  echo hello
else
  exit 1
fi"
  mkdir -p "$NODENV_TEST_DIR"
  local stderr_log="${NODENV_TEST_DIR}/stderr.log"
  # Capture stdout and stderr separately.
  exec 5>"$stderr_log"
  stdout="$(nodenv-completions --debug hello 2>&5)"
  exec 5>&-

  # stdout must remain compatible (no debug lines)
  assert_equal "$stdout" "$(printf -- '--help\nhello')"

  local debug_log
  debug_log="$(cat "$stderr_log")"
  assert [ -n "$debug_log" ]
  echo "$debug_log" | grep -F "[debug] command: hello"
  echo "$debug_log" | grep -F "command_path:" | grep -v "(not found)"
  echo "$debug_log" | grep -F "[debug] has_custom_completions: yes"
}

@test "--debug reports missing magic comment" {
  create_command "nodenv-hello" "#!$BASH
echo hello"
  mkdir -p "$NODENV_TEST_DIR"
  local stderr_log="${NODENV_TEST_DIR}/stderr.log"
  exec 5>"$stderr_log"
  stdout="$(nodenv-completions --debug hello 2>&5)"
  exec 5>&-

  assert_equal "$stdout" "--help"

  local debug_log
  debug_log="$(cat "$stderr_log")"
  echo "$debug_log" | grep -F "[debug] command: hello"
  echo "$debug_log" | grep -F "command_path:" | grep -v "(not found)"
  echo "$debug_log" | grep -F "has_custom_completions: no"
  echo "$debug_log" | grep -F "magic comment"
}

@test "--debug reports command not found" {
  mkdir -p "$NODENV_TEST_DIR"
  local stderr_log="${NODENV_TEST_DIR}/stderr.log"
  exec 5>"$stderr_log"
  stdout="$(nodenv-completions --debug nonexistent 2>&5)"
  exec 5>&-

  assert_equal "$stdout" "--help"

  local debug_log
  debug_log="$(cat "$stderr_log")"
  echo "$debug_log" | grep -F "[debug] command: nonexistent"
  echo "$debug_log" | grep -F "command_path: (not found)"
  echo "$debug_log" | grep -F "has_custom_completions: no"
}

@test "--debug reports plugin command path" {
  create_plugin_command "my-plugin" "nodenv-plugcmd" "#!$BASH
# Provide nodenv completions
if [[ \$1 = --complete ]]; then
  echo plug-opt
else
  exit 1
fi"
  mkdir -p "$NODENV_TEST_DIR"
  local stderr_log="${NODENV_TEST_DIR}/stderr.log"
  exec 5>"$stderr_log"
  stdout="$(PATH="${NODENV_ROOT}/plugins/my-plugin/bin:$PATH" \
    nodenv-completions --debug plugcmd 2>&5)"
  exec 5>&-

  assert_equal "$stdout" "$(printf -- '--help\nplug-opt')"

  local debug_log
  debug_log="$(cat "$stderr_log")"
  echo "$debug_log" | grep -F "[debug] command: plugcmd"
  echo "$debug_log" | grep -F "command_path:" | grep "plugins/my-plugin"
  echo "$debug_log" | grep -F "[debug] has_custom_completions: yes"
}

@test "--debug does not pollute stdout" {
  create_command "nodenv-hello" "#!$BASH
# Provide nodenv completions
if [[ \$1 = --complete ]]; then
  echo hello
else
  exit 1
fi"
  stdout="$(nodenv-completions --debug hello 2>/dev/null)"
  assert_equal "$stdout" "$(printf -- '--help\nhello')"
}

@test "--debug without command shows usage" {
  run nodenv-completions --debug
  assert_failure
}
