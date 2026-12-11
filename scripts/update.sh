#!/usr/bin/env bash
# Updates OpenGrid to the latest release (installed as "opengrid-update").
#   opengrid-update            update if a newer version exists
#   opengrid-update --check    only tell whether an update exists
#   opengrid-update --version X.Y.Z   install this version
set -euo pipefail

REPO="mrevds/opengrid"
INSTALLER="https://raw.githubusercontent.com/${REPO}/main/scripts/install.sh"
MANIFEST="${XDG_DATA_HOME:-$HOME/.local/share}/opengrid-installer/manifest"

say()  { printf '\033[1;34m==>\033[0m %s\n' "$*"; }
die()  { printf '\033[1;31mxx\033[0m  %s\n' "$*" >&2; exit 1; }

# newer A B: true when version A is greater than B (numeric, dotted).
newer() {
  [ "$1" = "$2" ] && return 1
  local hi
  hi="$(printf '%s\n%s\n' "$1" "$2" | sort -t. -k1,1n -k2,2n -k3,3n | tail -n1)"
  [ "${hi}" = "$1" ]
}

main() {
  local check=0 want="" current="" mode="user" latest
  while [ $# -gt 0 ]; do
    case "$1" in
      --check) check=1; shift ;;
      --version) want="${2:-}"; shift 2 ;;
      --version=*) want="${1#*=}"; shift ;;
      -h|--help) sed -n '2,6p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
      *) die "неизвестный параметр: $1" ;;
    esac
  done
  if [ -f "${MANIFEST}" ]; then
    current="$(grep '^version=' "${MANIFEST}" | head -n1 | cut -d= -f2)"
    mode="$(grep '^mode=' "${MANIFEST}" | head -n1 | cut -d= -f2)"
  fi
  if [ -n "${want}" ]; then
    latest="${want#v}"
  else
    latest="$(curl -fsSL --proto '=https' -H 'Accept: application/vnd.github+json' \
      "https://api.github.com/repos/${REPO}/releases/latest" 2>/dev/null \
      | grep -m1 '"tag_name"' | sed -E 's/.*"tag_name"[[:space:]]*:[[:space:]]*"v?([^"]+)".*/\1/')" \
      || die "нет связи с GitHub"
    [ -n "${latest}" ] || die "не удалось узнать последнюю версию"
  fi

  if [ -z "${want}" ] && [ -n "${current}" ] && ! newer "${latest}" "${current}"; then
    say "Установлена последняя версия: ${current}"
    exit 0
  fi
  if [ "${check}" = 1 ]; then
    say "Доступна версия ${latest} (установлена ${current:-неизвестно}). Обновить: opengrid-update"
    exit 0
  fi
  say "Обновляю OpenGrid ${current:-?} → ${latest}"
  local args=(--version "${latest}")
  [ "${mode}" = system ] && args+=(--system)
  curl -fsSL --proto '=https' "${INSTALLER}" | bash -s -- "${args[@]}"
}

main "$@"
