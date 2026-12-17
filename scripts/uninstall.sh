#!/usr/bin/env bash
# Removes OpenGrid (installed as "opengrid-uninstall").
#   opengrid-uninstall          remove the program, keep settings, recent files and version history
#   opengrid-uninstall --purge  also remove settings, autosaves and version history
#   opengrid-uninstall --yes    do not ask for confirmation
set -euo pipefail

STATE="${XDG_DATA_HOME:-$HOME/.local/share}/opengrid-installer"
MANIFEST="${STATE}/manifest"

say()  { printf '\033[1;34m==>\033[0m %s\n' "$*"; }
warn() { printf '\033[1;33m!!\033[0m  %s\n' "$*" >&2; }

confirm() {
  [ "${YES}" = 1 ] && return 0
  if [ ! -t 0 ] && [ ! -e /dev/tty ]; then return 0; fi
  printf '%s [y/N] ' "$1" > /dev/tty
  local a
  read -r a < /dev/tty || a=""
  case "${a}" in y|Y|yes|YES) return 0 ;; *) return 1 ;; esac
}

# Paths written by the installer, or the default locations when there is no manifest.
installed_paths() {
  if [ -f "${MANIFEST}" ]; then
    grep '^path=' "${MANIFEST}" | cut -d= -f2-
    return
  fi
  local data="${XDG_DATA_HOME:-$HOME/.local/share}"
  case "$(uname -s)" in
    Darwin)
      printf '%s\n' /Applications/OpenGrid.app "$HOME/Applications/OpenGrid.app" ;;
    *)
      printf '%s\n' "$HOME/.local/opt/opengrid" "${data}/applications/opengrid.desktop" \
        "${data}/icons/hicolor/scalable/apps/opengrid.svg" "${data}/mime/packages/opengrid.xml" ;;
  esac
  printf '%s\n' "$HOME/.local/bin/opengrid" "$HOME/.local/bin/opengrid-update" "$HOME/.local/bin/opengrid-uninstall"
}

user_data_paths() {
  case "$(uname -s)" in
    Darwin)
      printf '%s\n' "$HOME/Library/Application Support/opengrid" "$HOME/Library/Caches/opengrid" ;;
    *)
      printf '%s\n' "${XDG_CONFIG_HOME:-$HOME/.config}/opengrid" "${XDG_CACHE_HOME:-$HOME/.cache}/opengrid" \
        "${XDG_DATA_HOME:-$HOME/.local/share}/opengrid" "${XDG_STATE_HOME:-$HOME/.local/state}/opengrid" ;;
  esac
}

main() {
  PURGE=0; YES=0
  while [ $# -gt 0 ]; do
    case "$1" in
      --purge) PURGE=1; shift ;;
      -y|--yes) YES=1; shift ;;
      -h|--help) sed -n '2,5p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
      *) warn "unknown option: $1"; exit 1 ;;
    esac
  done

  local sudo="" mode=user
  [ -f "${MANIFEST}" ] && mode="$(grep '^mode=' "${MANIFEST}" | head -n1 | cut -d= -f2)"
  if [ "${mode}" = system ] && [ "$(id -u)" != 0 ]; then sudo=sudo; fi

  if pgrep -x opengrid >/dev/null 2>&1; then
    warn "OpenGrid is running. Save your files and close the app."
    confirm "Continue uninstalling?" || exit 1
  fi
  confirm "Uninstall OpenGrid?" || { say "Cancelled"; exit 0; }

  local p removed=0
  while IFS= read -r p; do
    [ -n "${p}" ] || continue
    case "${p}" in /|"$HOME"|/usr|/usr/local|/usr/local/bin|/opt|/Applications) continue ;; esac
    if [ -e "${p}" ] || [ -L "${p}" ]; then
      ${sudo} rm -rf -- "${p}"
      say "Removed: ${p}"
      removed=$((removed + 1))
    fi
  done < <(installed_paths)

  if [ "$(uname -s)" = Linux ]; then
    local data="${XDG_DATA_HOME:-$HOME/.local/share}"
    command -v update-desktop-database >/dev/null 2>&1 && update-desktop-database -q "${data}/applications" 2>/dev/null || true
    command -v update-mime-database >/dev/null 2>&1 && update-mime-database "${data}/mime" >/dev/null 2>&1 || true
  fi
  rm -rf -- "${STATE}"

  if [ "${PURGE}" = 1 ]; then
    if confirm "Also remove settings, autosaves, and file version history?"; then
      while IFS= read -r p; do
        if [ -e "${p}" ]; then rm -rf -- "${p}"; say "Removed: ${p}"; fi
      done < <(user_data_paths)
    fi
  else
    say "Settings and version history kept. To remove them: opengrid-uninstall --purge"
  fi
  [ "${removed}" -gt 0 ] && say "OpenGrid uninstalled. Your spreadsheets were not touched." || warn "Installed OpenGrid not found"
}

main "$@"
