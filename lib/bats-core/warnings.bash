#!/usr/bin/env bash

# shellcheck source=lib/bats-core/tracing.bash
source "$BATS_ROOT/$BATS_LIBDIR/bats-core/tracing.bash"

# generate a warning report for the parent call's call site
bats_generate_warning() { # <warning number> [--no-stacktrace] [--source-file <file> --source-line <line>] [<printf args for warning string>...]
  local warning_number="${1-}" padding="00"
  shift
  local no_stacktrace=
  local source_file="" source_line=""
  # parse optional flags
  while [[ $# -gt 0 ]]; do
    case "$1" in
    --no-stacktrace)
      no_stacktrace=1
      shift
      ;;
    --source-file)
      source_file="$2"
      shift 2
      ;;
    --source-line)
      source_line="$2"
      shift 2
      ;;
    *)
      break
      ;;
    esac
  done
  if [[ $warning_number =~ [0-9]+ ]] && ((warning_number < ${#BATS_WARNING_SHORT_DESCS[@]})); then
    local formatted_message
    # shellcheck disable=SC2059
    printf -v formatted_message "BW%s: ${BATS_WARNING_SHORT_DESCS[$warning_number]}" "${padding:${#warning_number}}${warning_number}" "$@"
    {
      printf "%s\n" "$formatted_message"
      if [[ -z "$no_stacktrace" ]]; then
        bats_capture_stack_trace
        BATS_STACK_TRACE_PREFIX='      ' bats_print_stack_trace "${BATS_DEBUG_LAST_STACK_TRACE[@]}"
      fi
    } >>"$BATS_WARNING_FILE" 2>&3
    # write machine-parseable record (US-separated fields, newline-terminated)
    if [[ -n "${BATS_WARNING_MACHINE_FILE:-}" ]]; then
      printf 'BW%s\x1F%s\x1F%s\x1F%s\n' \
        "${padding:${#warning_number}}${warning_number}" \
        "$formatted_message" \
        "${source_file}" \
        "${source_line}" >>"$BATS_WARNING_MACHINE_FILE"
    fi
  else
    printf "Invalid Bats warning number '%s'. It must be an integer between 1 and %d." "$warning_number" "$((${#BATS_WARNING_SHORT_DESCS[@]} - 1))" >&2
    exit 1
  fi
}

# generate a warning if the BATS_GUARANTEED_MINIMUM_VERSION is not high enough
bats_warn_minimum_guaranteed_version() { # <feature> <minimum required version>
  if bats_version_lt "$BATS_GUARANTEED_MINIMUM_VERSION" "$2"; then
    bats_generate_warning 2 --source-file "${BASH_SOURCE[2]}" --source-line "${BASH_LINENO[1]}" "$1" "$2" "$2"
  fi
}

# flush warnings in human-readable text format (the default)
bats_flush_warnings_text() {
  local pre_cat='' post_cat=''
  if [[ ${BATS_FORMATTER:-} == pretty ]]; then
    pre_cat=$'\x1B[31m'
    post_cat=$'\x1B[0m'
  fi
  printf "\nThe following warnings were encountered during tests:\n%s" "$pre_cat"
  cat "$BATS_WARNING_FILE"
  printf "%s" "$post_cat"
}

# flush warnings as GitHub Actions workflow command annotations
bats_flush_warnings_github_actions() {
  local us=$'\x1F'
  while IFS="$us" read -r code message file lineno; do
    # strip the "BW<NN>: " prefix from the message for the annotation title
    local annotation_message="${message#BW[0-9]*: }"
    if [[ -n "$file" && -n "$lineno" ]]; then
      printf '::warning file=%s,line=%s,title=%s::%s\n' "$file" "$lineno" "$code" "$annotation_message"
    elif [[ -n "$file" ]]; then
      printf '::warning file=%s,title=%s::%s\n' "$file" "$code" "$annotation_message"
    else
      printf '::warning title=%s::%s\n' "$code" "$annotation_message"
    fi
  done <"$BATS_WARNING_MACHINE_FILE"
}

# put after functions to avoid line changes in tests when new ones get added
BATS_WARNING_SHORT_DESCS=(
  # to start with 1
  'PADDING'
  # see issue #578 for context
  "\`run\`'s command \`%s\` exited with code 127, indicating 'Command not found'. Use run's return code checks, e.g. \`run -127\`, to fix this message."
  "%s requires at least BATS_VERSION=%s. Use \`bats_require_minimum_version %s\` to fix this message."
  "\`setup_suite\` is visible to test file '%s', but was not executed. It belongs into 'setup_suite.bash' to be picked up automatically."
)
