load test_helper
fixtures run
bats_require_minimum_version 1.5.0

setup() {
  emulate_bats_env
}

@test "run --keep-empty-lines preserves leading empty lines" {
  run --keep-empty-lines -- echo -n $'\na'
  printf "'%s'\n" "${lines[@]}"
  [ "${lines[0]}" == '' ]
  [ "${lines[1]}" == a ]
  [ ${#lines[@]} -eq 2 ]
}

@test "run --keep-empty-lines preserves inner empty lines" {
  run --keep-empty-lines -- echo -n $'a\n\nb'
  printf "'%s'\n" "${lines[@]}"
  [ "${lines[0]}" == a ]
  [ "${lines[1]}" == '' ]
  [ "${lines[2]}" == b ]
  [ ${#lines[@]} -eq 3 ]
}

@test "run --keep-empty-lines does not count trailing newline as extra line (see #708)" {
  run --keep-empty-lines -- echo -n $'a\n'
  printf "'%s'\n" "${lines[@]}"
  [ "${lines[0]}" == a ]
  [ ${#lines[@]} -eq 1 ]
}

@test "run --keep-empty-lines preserves trailing empty line" {
  run --keep-empty-lines -- echo -n $'a\n\n'
  printf "'%s'\n" "${lines[@]}"
  [ "${lines[0]}" == a ]
  [ "${lines[1]}" == '' ]
  [ ${#lines[@]} -eq 2 ]
}

@test "run --keep-empty-lines preserves non-empty trailing line" {
  run --keep-empty-lines -- echo -n $'a\nb'
  printf "'%s'\n" "${lines[@]}"
  [ "${lines[0]}" == a ]
  [ "${lines[1]}" == b ]
  [ ${#lines[@]} -eq 2 ]
}

@test "--keep-empty-lines has zero lines for empty output (see #573)" {
  run --keep-empty-lines true
  printf "'%s'\n" "${lines[@]}"
  [ ${#lines[@]} -eq 0 ]
}

print-stderr-stdout() {
  printf stdout
  printf stderr >&2
}

@test "run --separate-stderr splits output" {
  local stderr stderr_lines # silence shellcheck
  run --separate-stderr -- print-stderr-stdout
  echo "output='$output' stderr='$stderr'"
  [ "$output" = stdout ]
  [ ${#lines[@]} -eq 1 ]

  [ "$stderr" = stderr ]
  [ ${#stderr_lines[@]} -eq 1 ]
}

@test "run does not change set flags" {
  old_flags="$-"
  run true
  echo -- "$-" == "$old_flags"
  [ "$-" == "$old_flags" ]
}

# Positive assertions: each of these should succeed
@test "basic return-code checking" {
  run true
  run -0 true
  run '!' false
  run -1 false
  run -3 exit 3
  run -5 exit 5
  run -111 exit 111
  run -255 exit 255
  run -127 /no/such/command
}

@test "run exit code check output " {
  reentrant_run ! bats --no-tempdir-cleanup --tap "${FIXTURE_ROOT}/failing.bats"
  echo "$output"
  [ "${lines[0]}" == 1..5 ]
  [ "${lines[1]}" == "not ok 1 run -0 false" ]
  [ "${lines[2]}" == "# (in test file ${RELATIVE_FIXTURE_ROOT}/failing.bats, line 3)" ]
  [ "${lines[3]}" == "#   \`run -0 false' failed, expected exit code 0, got 1" ]
  [ "${lines[4]}" == "not ok 2 run -1 echo hi" ]
  [ "${lines[5]}" == "# (in test file ${RELATIVE_FIXTURE_ROOT}/failing.bats, line 7)" ]
  [ "${lines[6]}" == "#   \`run -1 echo hi' failed, expected exit code 1, got 0" ]
  [ "${lines[7]}" == "# hi" ]
  [ "${lines[8]}" == "not ok 3 run -2 exit 3" ]
  [ "${lines[9]}" == "# (in test file ${RELATIVE_FIXTURE_ROOT}/failing.bats, line 11)" ]
  [ "${lines[10]}" == "#   \`run -2 exit 3' failed, expected exit code 2, got 3" ]
  [ "${lines[11]}" == "not ok 4 run ! true" ]
  [ "${lines[12]}" == "# (in test file ${RELATIVE_FIXTURE_ROOT}/failing.bats, line 15)" ]
  [ "${lines[13]}" == "#   \`run ! true' failed, expected nonzero exit code!" ]
  [ "${lines[14]}" == "not ok 5 run multiple pass/fails" ]
  [ "${lines[15]}" == "# (in test file ${RELATIVE_FIXTURE_ROOT}/failing.bats, line 22)" ]
  [ "${lines[16]}" == "#   \`run -1 /etc' failed, expected exit code 1, got 126" ]
}

@test "run invalid exit code check error message" {
  reentrant_run ! bats --tap "${FIXTURE_ROOT}/invalid.bats"
  echo "$output"
  [ "${lines[0]}" == 1..2 ]
  [ "${lines[1]}" == "not ok 1 run '-4evah' echo hi" ]
  [ "${lines[2]}" == "# (in test file ${RELATIVE_FIXTURE_ROOT}/invalid.bats, line 2)" ]
  [ "${lines[3]}" == "#   \`run '-4evah' echo hi' failed" ]
  [ "${lines[4]}" == "# Usage error: run: '-NNN' requires numeric NNN (got: 4evah)" ]
  [ "${lines[5]}" == "not ok 2 run -256 echo hi" ]
  [ "${lines[6]}" == "# (in test file ${RELATIVE_FIXTURE_ROOT}/invalid.bats, line 6)" ]
  [ "${lines[7]}" == "#   \`run -256 echo hi' failed" ]
  [ "${lines[8]}" == "# Usage error: run: '-NNN': NNN must be <= 255 (got: 256)" ]
}

@test "run is not affected by IFS" {
  IFS=_
  run true
  [ "$status" -eq 0 ]
  IFS=0
  run true
  [ "$status" -eq 0 ]
}

@test "run does not change IFS" {
  local IFS=_
  run true
  [ "$IFS" = _ ]
  unset IFS
  run true
  [ "${IFS-(unset)}" = '(unset)' ]
}

failing_function() {
  echo "first line"
  echo ""
  echo "before failure"
  false
  echo "after failure"
}

@test "run without BATS_RUN_ERREXIT=1 allows function to continue after failure" {
  run failing_function
  [ $status -eq 0 ]
  [[ "$output" =~ "before failure" ]]
  [[ "$output" =~ "after failure" ]]
}

@test "run with BATS_RUN_ERREXIT=1 exits functions after failure" {
  # shellcheck disable=SC2034
  local BATS_RUN_ERREXIT=1
  run failing_function
  [ $status -ne 0 ]
  [ "${#lines[@]}" -eq 2 ]
  [ "${lines[0]}" = "first line" ]
  [ "${lines[1]}" = "before failure" ]
}

@test "run with BATS_RUN_ERREXIT=1 and --keep-empty-lines preserves empty lines" {
  # shellcheck disable=SC2034
  local BATS_RUN_ERREXIT=1
  run --keep-empty-lines failing_function
  [ $status -ne 0 ]
  [ "${#lines[@]}" -eq 3 ]
  [ "${lines[0]}" = "first line" ]
  [ "${lines[1]}" = "" ]
  [ "${lines[2]}" = "before failure" ]
}

function fail_with_set_e() {
  set -e
  echo before
  false
  echo after
}

suppress_errexit() { # <command with args...>
  "$@" || return $?
}

@test "run allows for set -e in command" {
  unset BATS_RUN_ERREXIT
  run ! fail_with_set_e
  [ "${lines[0]}" = before ]
  [ "${#lines[@]}" -eq 1 ]
}

@test "recreate old run set -e behavior" {
  unset BATS_RUN_ERREXIT
  run -0 suppress_errexit fail_with_set_e
  [ "${lines[0]}" = before ]
  [ "${lines[1]}" = after ]
  [ "${#lines[@]}" -eq 2 ]
}

print-long-stdout-stderr() {
  printf '%s' OUTOUTOUTOUT     # 12 characters on stdout
  printf '%s' ERRERRERRERR >&2 # 12 characters on stderr
}

@test "run --max-output-length leaves output untouched when under the limit" {
  run --max-output-length 100 -- printf 'short'
  [ "$status" -eq 0 ]
  [ "$output" = short ]
  [ "${#lines[@]}" -eq 1 ]
}

@test "run --max-output-length leaves output untouched at exactly the limit" {
  run --max-output-length 5 -- printf '12345'
  [ "$status" -eq 0 ]
  [ "$output" = 12345 ]
  [ "${#lines[@]}" -eq 1 ]
}

@test "run --max-output-length truncates oversized output and keeps a diagnostic note" {
  run --max-output-length 10 -- printf '0123456789ABCDEF'
  printf "'%s'\n" "${lines[@]}"
  [ "$status" -eq 0 ]
  [ "${lines[0]}" = 0123456789 ]
  [ "${lines[1]}" = "[output truncated: kept 10 of 16 characters]" ]
  [ "${#lines[@]}" -eq 2 ]
}

@test "run --max-output-length=N form truncates as well" {
  run --max-output-length=4 -- printf '0123456789'
  [ "$status" -eq 0 ]
  [ "${lines[0]}" = 0123 ]
  [ "${lines[1]}" = "[output truncated: kept 4 of 10 characters]" ]
  [ "${#lines[@]}" -eq 2 ]
}

@test "run --max-output-length does not alter the command exit code" {
  run --max-output-length 4 -- bash -c 'printf 0123456789; exit 7'
  [ "$status" -eq 7 ]
  [ "${lines[0]}" = 0123 ]
  [ "${lines[1]}" = "[output truncated: kept 4 of 10 characters]" ]
}

@test "run -N works together with --max-output-length" {
  run -7 --max-output-length 4 -- bash -c 'printf 0123456789; exit 7'
  [ "${lines[0]}" = 0123 ]
  [ "${lines[1]}" = "[output truncated: kept 4 of 10 characters]" ]
}

@test "run --separate-stderr --max-output-length truncates stdout and stderr independently" {
  local stderr stderr_lines # silence shellcheck
  run --separate-stderr --max-output-length 4 -- print-long-stdout-stderr
  echo "output='$output' stderr='$stderr'"
  [ "$status" -eq 0 ]
  # stdout is truncated and contains only stdout content
  [ "${lines[0]}" = OUTO ]
  [ "${lines[1]}" = "[output truncated: kept 4 of 12 characters]" ]
  [ "${#lines[@]}" -eq 2 ]
  # stderr is truncated independently and contains only stderr content
  [ "${stderr_lines[0]}" = ERRE ]
  [ "${stderr_lines[1]}" = "[output truncated: kept 4 of 12 characters]" ]
  [ "${#stderr_lines[@]}" -eq 2 ]
}

@test "run --keep-empty-lines --max-output-length keeps empty lines when under the limit" {
  run --keep-empty-lines --max-output-length 100 -- printf 'a\n\nb'
  printf "'%s'\n" "${lines[@]}"
  [ "$status" -eq 0 ]
  [ "${lines[0]}" = a ]
  [ "${lines[1]}" = "" ]
  [ "${lines[2]}" = b ]
  [ "${#lines[@]}" -eq 3 ]
}

@test "run --keep-empty-lines --max-output-length truncates yet preserves earlier empty lines" {
  # the 8-character output 'a\n\nbXXXX' is cut to its first 4 characters 'a\n\nb'
  run --keep-empty-lines --max-output-length 4 -- printf 'a\n\nbXXXX'
  printf "'%s'\n" "${lines[@]}"
  [ "$status" -eq 0 ]
  [ "${lines[0]}" = a ]
  [ "${lines[1]}" = "" ]
  [ "${lines[2]}" = b ]
  [ "${lines[3]}" = "[output truncated: kept 4 of 8 characters]" ]
  [ "${#lines[@]}" -eq 4 ]
}

@test "run --max-output-length 0 truncates everything but keeps the note" {
  run --max-output-length 0 -- printf 'anything'
  [ "$status" -eq 0 ]
  [[ "$output" == *"[output truncated: kept 0 of 8 characters]"* ]]
}

@test "run --max-output-length adds no note for empty output" {
  run --max-output-length 5 -- true
  [ "$status" -eq 0 ]
  [ "$output" = "" ]
}

@test "run --max-output-length invalid value error message" {
  reentrant_run ! bats --tap "${FIXTURE_ROOT}/invalid_max_output_length.bats"
  echo "$output"
  [ "${lines[0]}" == 1..2 ]
  [ "${lines[1]}" == "not ok 1 run --max-output-length abc echo hi" ]
  [ "${lines[2]}" == "# (in test file ${RELATIVE_FIXTURE_ROOT}/invalid_max_output_length.bats, line 2)" ]
  [ "${lines[3]}" == "#   \`run --max-output-length abc echo hi' failed" ]
  [ "${lines[4]}" == "# Usage error: run: '--max-output-length' requires a non-negative integer (got: abc)" ]
  [ "${lines[5]}" == "not ok 2 run --max-output-length= echo hi" ]
  [ "${lines[6]}" == "# (in test file ${RELATIVE_FIXTURE_ROOT}/invalid_max_output_length.bats, line 6)" ]
  [ "${lines[7]}" == "#   \`run --max-output-length= echo hi' failed" ]
  [ "${lines[8]}" == "# Usage error: run: '--max-output-length' requires a non-negative integer (got: )" ]
}
