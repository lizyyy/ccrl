#shellcheck shell=sh

shellspec_syntax 'shellspec_modifier_basename'

shellspec_modifier_basename() {
  # shellcheck disable=SC2034
  SHELLSPEC_META='path'
  if [ "${SHELLSPEC_SUBJECT+x}" ]; then
    case $SHELLSPEC_SUBJECT in
      '') ;;
      *[!/]*)
        SHELLSPEC_SUBJECT=${SHELLSPEC_SUBJECT%"${SHELLSPEC_SUBJECT##*[!/]}"}
        SHELLSPEC_SUBJECT=${SHELLSPEC_SUBJECT##*/}
        ;;
      *) SHELLSPEC_SUBJECT='/' ;;
    esac
  else
    unset SHELLSPEC_SUBJECT ||:
  fi

  case $# in
    0) shellspec_syntax_dispatch modifier ;;
    *) shellspec_syntax_dispatch modifier "$@" ;;
  esac
}
