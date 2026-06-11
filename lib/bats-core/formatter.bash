#!/usr/bin/env bash

# reads (extended) bats tap streams from stdin and calls callback functions for each line
#
# Segmenting functions
# ====================
# bats_tap_stream_plan <number of tests>                                      -> when the test plan is encountered
# bats_tap_stream_suite <file name>                                           -> when a new file is begun WARNING: extended only
# bats_tap_stream_begin <test index> <test name>                              -> when a new test is begun WARNING: extended only
#
# Test result functions
# =====================
# If timing was enabled, BATS_FORMATTER_TEST_DURATION will be set to their duration in milliseconds
# bats_tap_stream_ok <test index> <test name>                                 -> when a test was successful
# bats_tap_stream_not_ok <test index> <test name>                             -> when a test has failed. If the failure was due to a timeout,
#                                                                                BATS_FORMATTER_TEST_TIMEOUT is set to the timeout duration in seconds
# bats_tap_stream_skipped <test index> <test name> <skip reason>              -> when a test was skipped
#
# Context functions
# =================
# bats_tap_stream_comment <comment text without leading '# '> <scope>         -> when a comment line was encountered,
#                                                                                scope tells the last encountered of plan, begin, ok, not_ok, skipped, suite
# bats_tap_stream_unknown <full line> <scope>                                 -> when a line is encountered that does not match the previous entries,
#                                                                                scope @see bats_tap_stream_comment
# forwards all input as is, when there is no TAP test plan header
function bats_parse_internal_extended_tap() {
  local header_pattern='[0-9]+\.\.[0-9]+'
  IFS= read -r header

  if [[ "$header" =~ $header_pattern ]]; then
    bats_tap_stream_plan "${header:3}"
  else
    # If the first line isn't a TAP plan, print it and pass the rest through
    printf '%s\n' "$header"
    exec cat
  fi

  ok_line_regexpr="ok ([0-9]+) (.*)"
  skip_line_regexpr="ok ([0-9]+) (.*) # skip( (.*))?$"
  timeout_line_regexpr="not ok ([0-9]+) (.*) # timeout after ([0-9]+)s$"
  not_ok_line_regexpr="not ok ([0-9]+) (.*)"

  timing_expr="in ([0-9]+)ms$"
  local test_name begin_index last_begin_index try_index ok_index not_ok_index index scope
  begin_index=0
  last_begin_index=-1
  try_index=0
  index=0
  scope=plan

  # Per-file timing summary tracking (activated by BATS_TIMING_SUMMARY=1)
  if [[ -n "${BATS_TIMING_SUMMARY:-}" ]]; then
    bats_timing_summary_files=()
    bats_timing_summary_durations=()
    bats_timing_summary_current_file=""
    bats_timing_summary_current_file_idx=-1
  fi
  while IFS= read -r line; do
    unset BATS_FORMATTER_TEST_DURATION BATS_FORMATTER_TEST_TIMEOUT
    case "$line" in
    'begin '*) # this might only be called in extended tap output
      scope=begin
      begin_index=${line#begin }
      begin_index=${begin_index%% *}
      if [[ $begin_index == "$last_begin_index" ]]; then
        (( ++try_index ))
      else
        try_index=0
      fi
      test_name="${line#begin "$begin_index" }"
      bats_tap_stream_begin "$begin_index" "$test_name"
      ;;
    'ok '*)
      ((++index))
      if [[ "$line" =~ $ok_line_regexpr ]]; then
        ok_index="${BASH_REMATCH[1]}"
        test_name="${BASH_REMATCH[2]}"
        if [[ "$line" =~ $skip_line_regexpr ]]; then
          scope=skipped
          test_name="${BASH_REMATCH[2]}" # cut off name before "# skip"
          local skip_reason="${BASH_REMATCH[4]}"
          if [[ "$test_name" =~ $timing_expr ]]; then
            local BATS_FORMATTER_TEST_DURATION="${BASH_REMATCH[1]}"
            test_name="${test_name% in "${BATS_FORMATTER_TEST_DURATION}"ms}"
            bats_tap_stream_skipped "$ok_index" "$test_name" "$skip_reason"
            if [[ -n "${BATS_TIMING_SUMMARY:-}" && -n "${bats_timing_summary_current_file:-}" ]]; then
              local _idx=$bats_timing_summary_current_file_idx
              bats_timing_summary_durations[$_idx]=$(( ${bats_timing_summary_durations[$_idx]} + BATS_FORMATTER_TEST_DURATION ))
            fi
          else
            bats_tap_stream_skipped "$ok_index" "$test_name" "$skip_reason"
          fi
        else
          scope=ok
          if [[ "$line" =~ $timing_expr ]]; then
            local BATS_FORMATTER_TEST_DURATION="${BASH_REMATCH[1]}"
            bats_tap_stream_ok "$ok_index" "${test_name% in "${BASH_REMATCH[1]}"ms}"
            if [[ -n "${BATS_TIMING_SUMMARY:-}" && -n "${bats_timing_summary_current_file:-}" ]]; then
              local _idx=$bats_timing_summary_current_file_idx
              bats_timing_summary_durations[$_idx]=$(( ${bats_timing_summary_durations[$_idx]} + BATS_FORMATTER_TEST_DURATION ))
            fi
          else
            bats_tap_stream_ok "$ok_index" "$test_name"
          fi
        fi
      else
        printf "ERROR: could not match ok line: %s" "$line" >&2
        exit 1
      fi
      ;;
    'not ok '*)
      ((++index))
      scope=not_ok
      if [[ "$line" =~ $not_ok_line_regexpr ]]; then
        not_ok_index="${BASH_REMATCH[1]}"
        test_name="${BASH_REMATCH[2]}"
        if [[ "$line" =~ $timeout_line_regexpr ]]; then
          not_ok_index="${BASH_REMATCH[1]}"
          test_name="${BASH_REMATCH[2]}"
          # shellcheck disable=SC2034 # used in bats_tap_stream_ok
          local BATS_FORMATTER_TEST_TIMEOUT="${BASH_REMATCH[3]}"
        fi
        if [[ "$test_name" =~ $timing_expr ]]; then
          # shellcheck disable=SC2034 # used in bats_tap_stream_ok
          local BATS_FORMATTER_TEST_DURATION="${BASH_REMATCH[1]}"
          test_name="${test_name% in "${BASH_REMATCH[1]}"ms}"
          if [[ -n "${BATS_TIMING_SUMMARY:-}" && -n "${bats_timing_summary_current_file:-}" ]]; then
            local _idx=$bats_timing_summary_current_file_idx
            bats_timing_summary_durations[$_idx]=$(( ${bats_timing_summary_durations[$_idx]} + BATS_FORMATTER_TEST_DURATION ))
          fi
        fi
        bats_tap_stream_not_ok "$not_ok_index" "$test_name"
      else
        printf "ERROR: could not match not ok line: %s" "$line" >&2
        exit 1
      fi
      ;;
    '# '*)
      bats_tap_stream_comment "${line:2}" "$scope"
      ;;
    '#')
      bats_tap_stream_comment "" "$scope"
      ;;
    'suite '*)
      scope=suite
      if [[ -n "${BATS_TIMING_SUMMARY:-}" ]]; then
        bats_timing_summary_current_file="${line:6}"
        # Find or create index for this file
        local _found=-1 _k
        for _k in "${!bats_timing_summary_files[@]}"; do
          if [[ "${bats_timing_summary_files[$_k]}" == "${line:6}" ]]; then
            _found=$_k
            break
          fi
        done
        if (( _found < 0 )); then
          bats_timing_summary_files+=("${line:6}")
          bats_timing_summary_durations+=("0")
          bats_timing_summary_current_file_idx=$(( ${#bats_timing_summary_files[@]} - 1 ))
        else
          bats_timing_summary_current_file_idx=$_found
        fi
      fi
      # pass on the
      bats_tap_stream_suite "${line:6}"
      ;;
    *)
      bats_tap_stream_unknown "$line" "$scope"
      ;;
    esac
  done

  if [[ -n "${BATS_TIMING_SUMMARY:-}" && ${#bats_timing_summary_files[@]} -gt 0 ]]; then
    bats_print_timing_summary
  fi
}

bats_print_timing_summary() {
  local total_ms=0
  local _k
  for _k in "${!bats_timing_summary_files[@]}"; do
    (( total_ms += bats_timing_summary_durations[$_k] )) || true
  done

  # Sort files by duration descending using a simple selection sort on indices
  local -a sorted_indices=("${!bats_timing_summary_files[@]}")
  local i j max_idx n=${#sorted_indices[@]}
  for (( i = 0; i < n - 1; i++ )); do
    max_idx=$i
    for (( j = i + 1; j < n; j++ )); do
      if (( bats_timing_summary_durations[${sorted_indices[$j]}] > bats_timing_summary_durations[${sorted_indices[$max_idx]}] )); then
        max_idx=$j
      fi
    done
    if (( max_idx != i )); then
      local tmp="${sorted_indices[$i]}"
      sorted_indices[$i]="${sorted_indices[$max_idx]}"
      sorted_indices[$max_idx]="$tmp"
    fi
  done

  printf '\nTiming summary (per file, sorted by duration):\n' >&2
  for _k in "${sorted_indices[@]}"; do
    local ms=${bats_timing_summary_durations[$_k]}
    local sec=$(( ms / 1000 ))
    local frac=$(( ms % 1000 ))
    printf '  %6d.%03ds  %s\n' "$sec" "$frac" "${bats_timing_summary_files[$_k]}" >&2
  done
  local total_sec=$(( total_ms / 1000 ))
  local total_frac=$(( total_ms % 1000 ))
  printf '  %6d.%03ds  (total)\n' "$total_sec" "$total_frac" >&2
}

normalize_base_path() { # <target variable> <base path>
  # the relative path root to use for reporting filenames
  # this is mainly intended for suite mode, where this will be the suite root folder
  local base_path="$2"
  # use the containing directory when --base-path is a file
  if [[ ! -d "$base_path" ]]; then
    base_path="$(dirname "$base_path")"
  fi
  # get the absolute path
  base_path="$(cd "$base_path" && pwd)"
  # ensure the path ends with / to strip that later on
  if [[ "${base_path}" != *"/" ]]; then
    base_path="$base_path/"
  fi
  printf -v "$1" "%s" "$base_path"
}
