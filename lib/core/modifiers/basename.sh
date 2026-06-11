#shellcheck shell=sh

shellspec_syntax 'shellspec_modifier_basename'

shellspec_modifier_basename() {
  # shellcheck disable=SC2034
  SHELLSPEC_META='text'
  if [ "${SHELLSPEC_SUBJECT+x}" ]; then
    # Strip trailing slashes (POSIX parameter expansion, no external basename)
    set -- "${SHELLSPEC_SUBJECT%"${SHELLSPEC_SUBJECT##*[!/]}"}"
    # Extract everything after the last slash
    set -- "${1##*/}"
    # If the result is empty the original path was "/" (or all slashes)
    SHELLSPEC_SUBJECT="${1:-/}"
  else
    unset SHELLSPEC_SUBJECT ||:
  fi

  case $# in
    0) shellspec_syntax_dispatch modifier ;;
    *) shellspec_syntax_dispatch modifier "$@" ;;
  esac
}
