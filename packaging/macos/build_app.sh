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
# Without OPENGRID_VERSION, local builds take the latest git tag (v0.2.1 → 0.2.1).
GIT_TAG="$(git -C "${ROOT_DIR}" describe --tags --abbrev=0 2>/dev/null || true)"
VERSION="${OPENGRID_VERSION:-${GIT_TAG:-0.0.0}}"
VERSION="${VERSION#v}"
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

	roundedCoverage := func(x, y, x0, y0, w, h, r float64) float64 {
		cx := math.Max(x0+r, math.Min(x, x0+w-r))
		cy := math.Max(y0+r, math.Min(y, y0+h-r))
		dist := math.Hypot(x-cx, y-cy) - r
		if dist <= -0.75 {
			return 1
		}
		if dist >= 0.75 {
			return 0
		}
		return (0.75 - dist) / 1.5
	}

	blendRGBA := func(dst, src color.RGBA, alpha float64) color.RGBA {
		if alpha <= 0 {
			return dst
		}
		a := (float64(src.A) / 255.0) * alpha
		if a > 1 {
			a = 1
		}
		inv := 1 - a
		outA := float64(dst.A)/255.0*inv + a
		if outA <= 0 {
			return color.RGBA{}
		}
		r := (float64(dst.R)*(float64(dst.A)/255.0)*inv + float64(src.R)*a) / outA
		g := (float64(dst.G)*(float64(dst.A)/255.0)*inv + float64(src.G)*a) / outA
		b := (float64(dst.B)*(float64(dst.A)/255.0)*inv + float64(src.B)*a) / outA
		return color.RGBA{
			R: uint8(math.Round(math.Min(255, math.Max(0, r)))),
			G: uint8(math.Round(math.Min(255, math.Max(0, g)))),
			B: uint8(math.Round(math.Min(255, math.Max(0, b)))),
			A: uint8(math.Round(math.Min(255, math.Max(0, outA*255.0)))),
		}
	}

	lerpColor := func(c1, c2 color.RGBA, t float64) color.RGBA {
		if t < 0 {
			t = 0
		} else if t > 1 {
			t = 1
		}
		return color.RGBA{
			R: uint8(math.Round(float64(c1.R)*(1-t) + float64(c2.R)*t)),
			G: uint8(math.Round(float64(c1.G)*(1-t) + float64(c2.G)*t)),
			B: uint8(math.Round(float64(c1.B)*(1-t) + float64(c2.B)*t)),
			A: 255,
		}
	}

	// Midnight-navy squircle (matches SVG viewBox 128x128 scaled 8x: x=48, w=928, rx=224)
	bgTop := color.RGBA{R: 0x29, G: 0x3b, B: 0x5f, A: 255}
	bgMid := color.RGBA{R: 0x18, G: 0x22, B: 0x3d, A: 255}
	bgBot := color.RGBA{R: 0x12, G: 0x14, B: 0x2b, A: 255}
	for y := 0; y < sz; y++ {
		for x := 0; x < sz; x++ {
			cov := roundedCoverage(float64(x)+0.5, float64(y)+0.5, 48, 48, 928, 928, 224)
			if cov <= 0 {
				continue
			}
			t := (float64(x) + float64(y)) / (2.0 * sz)
			var c color.RGBA
			if t < 0.52 {
				c = lerpColor(bgTop, bgMid, t/0.52)
			} else {
				c = lerpColor(bgMid, bgBot, (t-0.52)/0.48)
			}
			img.SetRGBA(x, y, blendRGBA(color.RGBA{}, c, cov))
		}
	}

	// Warm halos behind ascending diagonal tiles: (2,0), (1,1), (0,2)
	halos := []struct {
		cx, cy, r float64
		c         color.RGBA
		peak      float64
	}{
		{256, 768, 192, color.RGBA{R: 0xf9, G: 0x73, B: 0x16, A: 255}, 0.45},
		{512, 512, 208, color.RGBA{R: 0xfb, G: 0x92, B: 0x3c, A: 255}, 0.50},
		{768, 256, 192, color.RGBA{R: 0xfb, G: 0xbf, B: 0x24, A: 255}, 0.54},
	}
	for _, h := range halos {
		xMin := int(math.Max(48, h.cx-h.r))
		xMax := int(math.Min(975, h.cx+h.r))
		yMin := int(math.Max(48, h.cy-h.r))
		yMax := int(math.Min(975, h.cy+h.r))
		for y := yMin; y <= yMax; y++ {
			for x := xMin; x <= xMax; x++ {
				d := math.Hypot(float64(x)+0.5-h.cx, float64(y)+0.5-h.cy) / h.r
				if d >= 1 {
					continue
				}
				falloff := math.Pow(1-d, 2) * h.peak
				img.SetRGBA(x, y, blendRGBA(img.RGBAAt(x, y), h.c, falloff))
			}
		}
	}

	// 3x3 rounded tiles (size 192x192, rx=44, centers at 160..352, 416..608, 672..864)
	coords := []float64{160, 416, 672}
	for row := 0; row < 3; row++ {
		for col := 0; col < 3; col++ {
			x0, y0 := coords[col], coords[row]
			var cStart, cEnd color.RGBA
			if row == 2 && col == 0 {
				cStart = color.RGBA{R: 0xff, G: 0xb3, B: 0x47, A: 255}
				cEnd = color.RGBA{R: 0xea, G: 0x58, B: 0x0c, A: 255}
			} else if row == 1 && col == 1 {
				cStart = color.RGBA{R: 0xfd, G: 0xe0, B: 0x47, A: 255}
				cEnd = color.RGBA{R: 0xf5, G: 0x9e, B: 0x0b, A: 255}
			} else if row == 0 && col == 2 {
				cStart = color.RGBA{R: 0xfe, G: 0xf0, B: 0x8a, A: 255}
				cEnd = color.RGBA{R: 0xf5, G: 0x9e, B: 0x0b, A: 255}
			} else {
				cStart = color.RGBA{R: 0x92, G: 0xa3, B: 0xba, A: 255}
				cEnd = color.RGBA{R: 0x68, G: 0x79, B: 0x92, A: 255}
			}
			for y := int(y0) - 2; y <= int(y0+192)+2; y++ {
				for x := int(x0) - 2; x <= int(x0+192)+2; x++ {
					cov := roundedCoverage(float64(x)+0.5, float64(y)+0.5, x0, y0, 192, 192, 44)
					if cov <= 0 {
						continue
					}
					t := ((float64(x) - x0) + (float64(y) - y0)) / (2.0 * 192.0)
					img.SetRGBA(x, y, blendRGBA(img.RGBAAt(x, y), lerpColor(cStart, cEnd, t), cov))
				}
			}
		}
	}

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
