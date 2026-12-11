#!/usr/bin/env bash
# OpenGrid installer for macOS and Linux. Installs a ready-made build:
# Go, Node.js and other build tools are NOT needed.
#
#   curl -fsSL https://raw.githubusercontent.com/mrevds/opengrid/main/scripts/install.sh | bash
#
# Options (after "bash -s --" when piped):
#   --version X.Y.Z   install a specific release instead of the latest
#   --system          Linux: install for all users into /opt (asks for sudo)
#   --deps            Linux: also install GTK/WebKit libraries with the package manager (sudo)
#   --help
# Running it again updates OpenGrid; settings and files are kept.

set -euo pipefail

REPO="mrevds/opengrid"
API="https://api.github.com/repos/${REPO}/releases"
RAW="https://raw.githubusercontent.com/${REPO}"

say()  { printf '\033[1;34m==>\033[0m %s\n' "$*"; }
warn() { printf '\033[1;33m!!\033[0m  %s\n' "$*" >&2; }
die()  { printf '\033[1;31mxx\033[0m  %s\n' "$*" >&2; exit 1; }

usage() {
  cat <<'TXT'
OpenGrid installer (macOS, Linux). Go and Node.js are not needed.
  --version X.Y.Z   install this release instead of the latest
  --system          Linux: install for all users into /opt (sudo)
  --deps            Linux: also install GTK 3 / WebKitGTK 4.1 (sudo)
OPENGRID_APP_DIR=~/Applications  macOS: where to put OpenGrid.app
Run it again to update; settings and files are kept.
TXT
}

need() { command -v "$1" >/dev/null 2>&1 || die "нужна программа «$1»"; }

fetch() { # fetch URL FILE
  curl -fL --retry 3 --proto '=https' --tlsv1.2 -o "$2" "$1" 2>/dev/null \
    || die "не удалось скачать $1"
}

sha256() {
  if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1" | awk '{print $1}'
  else shasum -a 256 "$1" | awk '{print $1}'; fi
}

latest_version() {
  local json
  json="$(curl -fsSL --proto '=https' -H 'Accept: application/vnd.github+json' "${API}/latest" 2>/dev/null)" \
    || die "не удалось узнать последнюю версию (нет связи с GitHub или релизов ещё нет)"
  printf '%s' "${json}" | grep -m1 '"tag_name"' | sed -E 's/.*"tag_name"[[:space:]]*:[[:space:]]*"v?([^"]+)".*/\1/'
}

state_dir() { printf '%s/opengrid-installer' "${XDG_DATA_HOME:-$HOME/.local/share}"; }

install_helpers() { # install_helpers BIN_DIR TAG SUDO
  local bin="$1" tag="$2" sudo="$3" tmp f
  tmp="$(mktemp -d)"
  for f in update uninstall; do
    if ! curl -fsSL --proto '=https' -o "${tmp}/${f}.sh" "${RAW}/${tag}/scripts/${f}.sh" 2>/dev/null; then
      curl -fsSL --proto '=https' -o "${tmp}/${f}.sh" "${RAW}/main/scripts/${f}.sh" 2>/dev/null || { warn "не скачан ${f}.sh"; continue; }
    fi
    ${sudo} install -m 0755 "${tmp}/${f}.sh" "${bin}/opengrid-${f}"
  done
  rm -rf "${tmp}"
}

check_linux_deps() {
  local missing=0
  if command -v ldconfig >/dev/null 2>&1; then
    ldconfig -p 2>/dev/null | grep -q 'libwebkit2gtk-4.1' || missing=1
    ldconfig -p 2>/dev/null | grep -q 'libgtk-3' || missing=1
  fi
  [ "${missing}" = 0 ] && return 0
  local cmd=""
  if command -v apt-get >/dev/null 2>&1; then cmd="sudo apt-get install -y libgtk-3-0 libwebkit2gtk-4.1-0"
  elif command -v dnf >/dev/null 2>&1; then cmd="sudo dnf install -y gtk3 webkit2gtk4.1"
  elif command -v pacman >/dev/null 2>&1; then cmd="sudo pacman -S --needed gtk3 webkit2gtk-4.1"
  elif command -v zypper >/dev/null 2>&1; then cmd="sudo zypper install -y gtk3 libwebkit2gtk-4_1-0"
  fi
  if [ "${WITH_DEPS}" = 1 ] && [ -n "${cmd}" ]; then
    say "Ставлю системные библиотеки: ${cmd}"
    eval "${cmd}"
  else
    warn "Не найдены библиотеки GTK 3 / WebKitGTK 4.1 — без них OpenGrid не запустится."
    [ -n "${cmd}" ] && warn "Установите: ${cmd}   (или запустите установщик с --deps)"
  fi
}

path_hint() {
  case ":${PATH}:" in *":$1:"*) ;; *)
    warn "Папки $1 нет в PATH. Добавьте в ~/.bashrc или ~/.zshrc:"
    printf '      export PATH="%s:$PATH"\n' "$1" >&2 ;;
  esac
}

install_macos() {
  local ver="$1" tmp="${WORK}" app_dir bin manifest
  local name="opengrid_${ver}_macos_universal.zip"
  say "Скачиваю OpenGrid ${ver} для macOS"
  fetch "https://github.com/${REPO}/releases/download/v${ver}/${name}" "${tmp}/${name}"
  verify "${ver}" "${tmp}" "${name}"
  ditto -x -k "${tmp}/${name}" "${tmp}/x"

  if [ -n "${OPENGRID_APP_DIR:-}" ]; then app_dir="${OPENGRID_APP_DIR}"
  elif [ -w /Applications ]; then app_dir=/Applications
  else app_dir="$HOME/Applications"; fi
  mkdir -p "${app_dir}"
  if pgrep -xq opengrid 2>/dev/null; then warn "OpenGrid запущен — новая версия заработает после перезапуска."; fi
  rm -rf "${app_dir}/OpenGrid.app"
  ditto "${tmp}/x/OpenGrid.app" "${app_dir}/OpenGrid.app"
  # The build is ad-hoc signed, not notarized: without this macOS refuses to open
  # an app downloaded by a script. Only this app is affected.
  xattr -dr com.apple.quarantine "${app_dir}/OpenGrid.app" 2>/dev/null || true

  bin="$HOME/.local/bin"
  mkdir -p "${bin}"
  cat > "${bin}/opengrid" <<SHIM
#!/bin/sh
# Opens files in OpenGrid: opengrid report.xlsx
for f in "\$@"; do
  case "\$f" in /*) set -- "\$@" "\$f" ;; *) set -- "\$@" "\$PWD/\$f" ;; esac
  shift
done
exec open -n -a "${app_dir}/OpenGrid.app" --args "\$@"
SHIM
  chmod 0755 "${bin}/opengrid"
  install_helpers "${bin}" "v${ver}" ""

  manifest="$(state_dir)"
  mkdir -p "${manifest}"
  {
    echo "version=${ver}"
    echo "mode=user"
    echo "path=${app_dir}/OpenGrid.app"
    echo "path=${bin}/opengrid"
    echo "path=${bin}/opengrid-update"
    echo "path=${bin}/opengrid-uninstall"
  } > "${manifest}/manifest"
  say "Готово: ${app_dir}/OpenGrid.app"
  path_hint "${bin}"
}

install_linux() {
  local ver="$1" arch tmp="${WORK}" name prefix bin apps icons mime sudo="" mode
  case "$(uname -m)" in
    x86_64|amd64) arch=amd64 ;;
    aarch64|arm64) arch=arm64 ;;
    *) die "архитектура $(uname -m) не поддерживается" ;;
  esac
  name="opengrid_${ver}_linux_${arch}.tar.gz"
  say "Скачиваю OpenGrid ${ver} для Linux ${arch}"
  fetch "https://github.com/${REPO}/releases/download/v${ver}/${name}" "${tmp}/${name}"
  verify "${ver}" "${tmp}" "${name}"
  tar -C "${tmp}" -xzf "${tmp}/${name}"

  if [ "${SYSTEM}" = 1 ]; then
    mode=system
    [ "$(id -u)" = 0 ] || { need sudo; sudo=sudo; }
    prefix=/opt/opengrid; bin=/usr/local/bin
    apps=/usr/share/applications; icons=/usr/share/icons/hicolor/scalable/apps; mime=/usr/share/mime
  else
    mode=user
    local data="${XDG_DATA_HOME:-$HOME/.local/share}"
    prefix="$HOME/.local/opt/opengrid"; bin="$HOME/.local/bin"
    apps="${data}/applications"; icons="${data}/icons/hicolor/scalable/apps"; mime="${data}/mime"
  fi
  ${sudo} mkdir -p "${prefix}" "${bin}" "${apps}" "${icons}" "${mime}/packages"
  ${sudo} rm -rf "${prefix:?}/"*
  ${sudo} cp -R "${tmp}/opengrid/." "${prefix}/"
  ${sudo} chmod 0755 "${prefix}/opengrid"
  ${sudo} ln -sf "${prefix}/opengrid" "${bin}/opengrid"
  sed "s|^Exec=.*|Exec=${prefix}/opengrid %F|" "${tmp}/opengrid/opengrid.desktop" > "${tmp}/opengrid.desktop"
  ${sudo} install -m 0644 "${tmp}/opengrid.desktop" "${apps}/opengrid.desktop"
  ${sudo} install -m 0644 "${tmp}/opengrid/opengrid.svg" "${icons}/opengrid.svg"
  ${sudo} install -m 0644 "${tmp}/opengrid/opengrid-mime.xml" "${mime}/packages/opengrid.xml"
  command -v update-desktop-database >/dev/null 2>&1 && ${sudo} update-desktop-database -q "${apps}" 2>/dev/null || true
  command -v update-mime-database >/dev/null 2>&1 && ${sudo} update-mime-database "${mime}" >/dev/null 2>&1 || true
  install_helpers "${bin}" "v${ver}" "${sudo}"

  local manifest
  manifest="$(state_dir)"
  mkdir -p "${manifest}"
  {
    echo "version=${ver}"
    echo "mode=${mode}"
    echo "path=${prefix}"
    echo "path=${bin}/opengrid"
    echo "path=${bin}/opengrid-update"
    echo "path=${bin}/opengrid-uninstall"
    echo "path=${apps}/opengrid.desktop"
    echo "path=${icons}/opengrid.svg"
    echo "path=${mime}/packages/opengrid.xml"
  } > "${manifest}/manifest"
  check_linux_deps
  say "Готово: ${prefix}/opengrid (в меню приложений — OpenGrid)"
  [ "${mode}" = user ] && path_hint "${bin}"
  return 0
}

verify() { # verify VERSION DIR FILE
  local sums="$2/SHA256SUMS" want got
  if ! curl -fsSL --proto '=https' -o "${sums}" "https://github.com/${REPO}/releases/download/v$1/SHA256SUMS" 2>/dev/null; then
    warn "SHA256SUMS не найден — контрольная сумма не проверена"
    return 0
  fi
  want="$(grep " $3\$" "${sums}" | awk '{print $1}' | head -n1)"
  [ -n "${want}" ] || die "в SHA256SUMS нет $3"
  got="$(sha256 "$2/$3")"
  [ "${want}" = "${got}" ] || die "контрольная сумма $3 не совпала — файл повреждён или подменён"
  say "Контрольная сумма совпала"
}

main() {
  VERSION=""; SYSTEM=0; WITH_DEPS=0
  while [ $# -gt 0 ]; do
    case "$1" in
      --version) VERSION="${2:-}"; shift 2 ;;
      --version=*) VERSION="${1#*=}"; shift ;;
      --system) SYSTEM=1; shift ;;
      --deps) WITH_DEPS=1; shift ;;
      -h|--help) usage; exit 0 ;;
      *) die "неизвестный параметр: $1" ;;
    esac
  done
  need curl; need tar; need uname
  WORK="$(mktemp -d)"
  trap 'rm -rf "${WORK}"' EXIT
  VERSION="${VERSION#v}"
  [ -n "${VERSION}" ] || VERSION="$(latest_version)"
  [ -n "${VERSION}" ] || die "не удалось определить версию"

  case "$(uname -s)" in
    Darwin) install_macos "${VERSION}" ;;
    Linux) install_linux "${VERSION}" ;;
    *) die "для Windows используйте: irm ${RAW}/main/scripts/install.ps1 | iex" ;;
  esac
  say "Обновить: opengrid-update   Удалить: opengrid-uninstall"
}

main "$@"
