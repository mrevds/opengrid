#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
APP_DIR="${ROOT_DIR}/build/bin/OpenGrid.app"
CONTENTS_DIR="${APP_DIR}/Contents"
MACOS_DIR="${CONTENTS_DIR}/MacOS"
RES_DIR="${CONTENTS_DIR}/Resources"

echo "==> Building frontend bundle"
npm --prefix "${ROOT_DIR}/frontend" run build

echo "==> Preparing OpenGrid.app bundle structure"
rm -rf "${APP_DIR}"
mkdir -p "${MACOS_DIR}" "${RES_DIR}"

# OPENGRID_VERSION sets the version shown in the app and in Info.plist.
# OPENGRID_UNIVERSAL=1 builds one binary for Apple Silicon and Intel.
VERSION="${OPENGRID_VERSION:-0.1.0}"
LDFLAGS="-s -w -X opengrid/internal/app.appVersion=${VERSION}"

echo "==> Compiling native macOS Go binary (version ${VERSION})"
(
  cd "${ROOT_DIR}"
  if [ "${OPENGRID_UNIVERSAL:-0}" = "1" ]; then
    CGO_ENABLED=1 GOARCH=arm64 go build -tags production -ldflags "${LDFLAGS}" -o "${MACOS_DIR}/opengrid-arm64" ./cmd/opengrid
    CGO_ENABLED=1 GOARCH=amd64 go build -tags production -ldflags "${LDFLAGS}" -o "${MACOS_DIR}/opengrid-amd64" ./cmd/opengrid
    lipo -create -output "${MACOS_DIR}/opengrid" "${MACOS_DIR}/opengrid-arm64" "${MACOS_DIR}/opengrid-amd64"
    rm -f "${MACOS_DIR}/opengrid-arm64" "${MACOS_DIR}/opengrid-amd64"
  else
    CGO_ENABLED=1 go build -tags production -ldflags "${LDFLAGS}" -o "${MACOS_DIR}/opengrid" ./cmd/opengrid
  fi
)

cp "${ROOT_DIR}/packaging/macos/Info.plist" "${CONTENTS_DIR}/Info.plist"
/usr/libexec/PlistBuddy -c "Set :CFBundleShortVersionString ${VERSION%%-*}" "${CONTENTS_DIR}/Info.plist"
/usr/libexec/PlistBuddy -c "Set :CFBundleVersion ${VERSION%%-*}" "${CONTENTS_DIR}/Info.plist"

echo "==> Generating Retina AppIcon.icns"
TMP_ICON_DIR="$(mktemp -d)"
trap 'rm -rf "${TMP_ICON_DIR}"' EXIT

BASE_PNG="${TMP_ICON_DIR}/icon_1024.png"
if command -v qlmanage >/dev/null 2>&1; then
  qlmanage -t -s 1024 -o "${TMP_ICON_DIR}" "${ROOT_DIR}/packaging/linux/icons/opengrid.svg" >/dev/null 2>&1 || true
  if [ -f "${TMP_ICON_DIR}/opengrid.svg.png" ]; then
    mv "${TMP_ICON_DIR}/opengrid.svg.png" "${BASE_PNG}"
  fi
fi

# Fallback deterministic Go PNG generator if QuickLook thumbnailer is unavailable.
if [ ! -f "${BASE_PNG}" ]; then
  cat > "${TMP_ICON_DIR}/genicon.go" <<'EOF'
package main

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
)

func main() {
	const sz = 1024
	img := image.NewRGBA(image.Rect(0, 0, sz, sz))
	pad := 64.0
	rad := 196.0
	for y := 0; y < sz; y++ {
		for x := 0; x < sz; x++ {
			dx := math.Max(0, math.Max(pad+rad-float64(x), float64(x)-(sz-pad-rad)))
			dy := math.Max(0, math.Max(pad+rad-float64(y), float64(y)-(sz-pad-rad)))
			if math.Hypot(dx, dy) > rad {
				continue
			}
			t := (float64(x) + float64(y)) / (2.0 * sz)
			r := uint8(245*(1-t) + 120*t)
			g := uint8(158*(1-t) + 53*t)
			b := uint8(11*(1-t) + 15*t)
			img.SetRGBA(x, y, color.RGBA{R: r, G: g, B: b, A: 255})
		}
	}
	// Draw clean white spreadsheet grid lines
	drawRect := func(x1, y1, x2, y2 int, c color.RGBA) {
		for y := y1; y <= y2; y++ {
			for x := x1; x <= x2; x++ {
				img.SetRGBA(x, y, c)
			}
		}
	}
	white := color.RGBA{R: 255, G: 255, B: 255, A: 245}
	t := 26
	// Outer grid frame
	drawRect(220, 240, 804, 240+t, white)
	drawRect(220, 784-t, 804, 784, white)
	drawRect(220, 240, 220+t, 784, white)
	drawRect(804-t, 240, 804, 784, white)
	// Inner horizontal lines
	drawRect(220, 415, 804, 415+t, white)
	drawRect(220, 598, 804, 598+t, white)
	// Inner vertical lines
	drawRect(440, 240, 440+t, 784, white)
	drawRect(622, 240, 622+t, 784, white)

	f, err := os.Create(os.Args[1])
	if err != nil {
		panic(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		panic(err)
	}
}
EOF
  go run "${TMP_ICON_DIR}/genicon.go" "${BASE_PNG}"
fi

ICONSET_DIR="${TMP_ICON_DIR}/AppIcon.iconset"
mkdir -p "${ICONSET_DIR}"
for size in 16 32 128 256 512; do
  sips -z "${size}" "${size}" "${BASE_PNG}" --out "${ICONSET_DIR}/icon_${size}x${size}.png" >/dev/null
  size2=$((size * 2))
  sips -z "${size2}" "${size2}" "${BASE_PNG}" --out "${ICONSET_DIR}/icon_${size}x${size}@2x.png" >/dev/null
done
iconutil -c icns "${ICONSET_DIR}" -o "${RES_DIR}/AppIcon.icns"

echo "==> Ad-hoc code signing OpenGrid.app for local macOS execution"
codesign --force --deep --sign - "${APP_DIR}"
codesign --verify --deep --strict --verbose=2 "${APP_DIR}"

echo "==> Built successfully: ${APP_DIR}"
