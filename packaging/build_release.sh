#!/usr/bin/env bash
# Builds release archives for the current OS into dist/.
#   VERSION=1.2.3 bash packaging/build_release.sh
# macOS: universal OpenGrid.app as .zip and .dmg
# Linux: .tar.gz (and .deb/.rpm when nfpm is installed); GOARCH picks the architecture
# Windows (Git Bash): .zip with opengrid.exe (and .msi when wix is installed)
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
GIT_TAG="$(git -C "${ROOT_DIR}" describe --tags --abbrev=0 2>/dev/null || true)"
VERSION="${VERSION:-${GIT_TAG:-0.0.0}}"
VERSION="${VERSION#v}"
DIST="${ROOT_DIR}/dist"
LDFLAGS="-s -w -X opengrid/internal/app.appVersion=${VERSION}"
mkdir -p "${DIST}"

build_frontend() {
  if [ ! -d "${ROOT_DIR}/frontend/node_modules" ]; then
    npm --prefix "${ROOT_DIR}/frontend" ci
  fi
  npm --prefix "${ROOT_DIR}/frontend" run build
}

case "$(uname -s)" in
  Darwin)
    OPENGRID_VERSION="${VERSION}" OPENGRID_UNIVERSAL=1 bash "${ROOT_DIR}/packaging/macos/build_app.sh"
    APP="${ROOT_DIR}/build/bin/OpenGrid.app"
    NAME="opengrid_${VERSION}_macos_universal"
    rm -f "${DIST}/${NAME}.zip" "${DIST}/${NAME}.dmg"
    ditto -c -k --sequesterRsrc --keepParent "${APP}" "${DIST}/${NAME}.zip"
    STAGE="$(mktemp -d)"
    trap 'rm -rf "${STAGE}"' EXIT
    cp -R "${APP}" "${STAGE}/"
    ln -s /Applications "${STAGE}/Applications"
    hdiutil create -quiet -volname "OpenGrid ${VERSION}" -srcfolder "${STAGE}" -ov -format UDZO "${DIST}/${NAME}.dmg"
    ;;
  Linux)
    ARCH="${GOARCH:-$(go env GOARCH)}"
    build_frontend
    mkdir -p "${ROOT_DIR}/build/bin"
    (cd "${ROOT_DIR}" && CGO_ENABLED=1 GOARCH="${ARCH}" go build -tags production,webkit2_41 -ldflags "${LDFLAGS}" -o build/bin/opengrid ./cmd/opengrid)
    NAME="opengrid_${VERSION}_linux_${ARCH}"
    STAGE="$(mktemp -d)"
    trap 'rm -rf "${STAGE}"' EXIT
    mkdir -p "${STAGE}/opengrid"
    cp "${ROOT_DIR}/build/bin/opengrid" "${STAGE}/opengrid/opengrid"
    cp "${ROOT_DIR}/packaging/linux/opengrid.desktop" "${ROOT_DIR}/packaging/linux/opengrid-mime.xml" \
       "${ROOT_DIR}/packaging/linux/icons/opengrid.svg" "${ROOT_DIR}/LICENSE" "${STAGE}/opengrid/"
    echo "${VERSION}" > "${STAGE}/opengrid/VERSION"
    tar -C "${STAGE}" -czf "${DIST}/${NAME}.tar.gz" opengrid
    if command -v nfpm >/dev/null 2>&1; then
      export NFPM_VERSION="${VERSION}" NFPM_ARCH="${ARCH}"
      (cd "${ROOT_DIR}" && nfpm package -f packaging/linux/nfpm.yaml -p deb -t "${DIST}/opengrid_${VERSION}_${ARCH}.deb")
      (cd "${ROOT_DIR}" && nfpm package -f packaging/linux/nfpm.yaml -p rpm -t "${DIST}/opengrid_${VERSION}_${ARCH}.rpm")
    else
      echo "nfpm not found: .deb/.rpm skipped (go install github.com/goreleaser/nfpm/v2/cmd/nfpm@latest)"
    fi
    ;;
  MINGW*|MSYS*|CYGWIN*)
    build_frontend
    mkdir -p "${ROOT_DIR}/build/bin"
    (cd "${ROOT_DIR}" && CGO_ENABLED=0 go build -tags production -ldflags "${LDFLAGS} -H windowsgui" -o build/bin/opengrid.exe ./cmd/opengrid)
    NAME="opengrid_${VERSION}_windows_amd64"
    STAGE="$(mktemp -d)"
    trap 'rm -rf "${STAGE}"' EXIT
    mkdir -p "${STAGE}/OpenGrid"
    cp "${ROOT_DIR}/build/bin/opengrid.exe" "${ROOT_DIR}/LICENSE" "${ROOT_DIR}/scripts/uninstall.ps1" "${STAGE}/OpenGrid/"
    echo "${VERSION}" > "${STAGE}/OpenGrid/VERSION"
    rm -f "${DIST}/${NAME}.zip"
    (cd "${STAGE}" && powershell.exe -NoProfile -Command "Compress-Archive -Path OpenGrid -DestinationPath '$(cygpath -w "${DIST}/${NAME}.zip")'")
    if command -v wix >/dev/null 2>&1; then
      rm -f "${DIST}/${NAME}.msi"
      (cd "${ROOT_DIR}" && wix build -arch x64 packaging/windows/opengrid.wxs -d "Version=${VERSION%%-*}" -o "$(cygpath -w "${DIST}/${NAME}.msi")")
    else
      echo "wix not found: .msi skipped (dotnet tool install --global wix --version 5.*)"
    fi
    ;;
  *)
    echo "unsupported OS: $(uname -s)" >&2
    exit 1
    ;;
esac

echo "==> Built:"
ls -lh "${DIST}"
