#!/usr/bin/env bats

load test_helper

create_command() {
  bin="${NODENV_TEST_DIR}/bin"
  mkdir -p "$bin"
  echo "$2" > "${bin}/$1"
  chmod +x "${bin}/$1"
}

create_plugin_command() {
  local plugin="$1" cmd="$2" content="$3"
  local bin="${NODENV_ROOT}/plugins/${plugin}/bin"
  mkdir -p "$bin"
  echo "$content" > "${bin}/${cmd}"
  chmod +x "${bin}/${cmd}"
  export PATH="${bin}:${PATH}"
}

# ── default mode (backward-compatible) ──────────────────────────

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

@test "plugin command completions" {
  create_plugin_command "node-foo" "nodenv-foo" "#!$BASH
# Provide nodenv completions
if [[ \$1 = --complete ]]; then
  echo --bar
  echo --baz
else
  exit 1
fi"
  run nodenv-completions foo
  assert_success
  assert_output - <<OUT
--help
--bar
--baz
OUT
}

@test "plugin command forwards extra arguments" {
  create_plugin_command "node-foo" "nodenv-foo" "#!$BASH
# Provide nodenv completions
if [[ \$1 = --complete ]]; then
  shift 1
  for arg; do echo \$arg; done
else
  exit 1
fi"
  run nodenv-completions foo one two
  assert_success
  assert_output - <<OUT
--help
one
two
OUT
}

@test "plugin command with no completion support" {
  create_plugin_command "node-foo" "nodenv-foo" "#!$BASH
echo foo"
  run nodenv-completions foo
  assert_success
  assert_output "--help"
}

@test "--complete includes --debug" {
  run nodenv-completions --complete
  assert_success
  assert_line --index 0 "--debug"
}

# ── --debug mode ────────────────────────────────────────────────

@test "--debug: builtin command with completions" {
  run nodenv-completions --debug commands
  assert_success
  assert_line "command: commands"
  assert_line --partial "command_path:"
  assert_line "source: builtin"
  assert_line "has_completions: yes"
}

@test "--debug: builtin command without completions" {
  run nodenv-completions --debug root
  assert_success
  assert_line "command: root"
  assert_line "source: builtin"
  assert_line "has_completions: no"
  assert_line --partial "does not contain"
}

@test "--debug: external command without completions" {
  create_command "nodenv-hello" "#!$BASH
    echo hello"
  run nodenv-completions --debug hello
  assert_success
  assert_line "command: hello"
  assert_line "has_completions: no"
  assert_line --partial "does not contain"
  assert_line --partial "source: external"
}

@test "--debug: external command with completions" {
  create_command "nodenv-hello" "#!$BASH
# Provide nodenv completions
if [[ \$1 = --complete ]]; then
  echo hi
fi"
  run nodenv-completions --debug hello
  assert_success
  assert_line "command: hello"
  assert_line "has_completions: yes"
  assert_line --partial "source: external"
}

@test "--debug: plugin command" {
  create_plugin_command "node-foo" "nodenv-foo" "#!$BASH
# Provide nodenv completions
if [[ \$1 = --complete ]]; then
  echo --bar
fi"
  run nodenv-completions --debug foo
  assert_success
  assert_line "command: foo"
  assert_line "source: plugin (node-foo)"
  assert_line "has_completions: yes"
}

@test "--debug: plugin command without completions" {
  create_plugin_command "node-foo" "nodenv-foo" "#!$BASH
echo foo"
  run nodenv-completions --debug foo
  assert_success
  assert_line "command: foo"
  assert_line "source: plugin (node-foo)"
  assert_line "has_completions: no"
  assert_line --partial "does not contain"
}

@test "--debug: unknown command" {
  run nodenv-completions --debug nonexistent
  assert_failure
  assert_line "command: nonexistent"
  assert_line "error: command not found"
}

@test "--debug does not output --help" {
  create_command "nodenv-hello" "#!$BASH
# Provide nodenv completions
if [[ \$1 = --complete ]]; then
  echo hi
fi"
  run nodenv-completions --debug hello
  assert_success
  refute_line "--help"
}
