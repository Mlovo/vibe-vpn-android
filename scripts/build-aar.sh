#!/usr/bin/env bash
# Builds android/libs/libvibe.aar: libbox (sing-box-lx) + vibe-go/mobile in ONE gomobile bind,
# so the app has a single Go runtime. Toolchain versions are pinned in mobile/go.mod
# (sagernet/gomobile as a `tool`, sing-box-lx via `replace`). See docs/android-core.md.
set -euo pipefail
cd "$(dirname "$0")/.."
ROOT=$PWD

NDK_VERSION=28.0.13004108 # same as sing-box-lx build_libbox
export ANDROID_HOME="${ANDROID_HOME:-$HOME/Android/Sdk}"
export ANDROID_NDK_HOME="${ANDROID_NDK_HOME:-$ANDROID_HOME/ndk/$NDK_VERSION}"
[ -f "$ANDROID_NDK_HOME/source.properties" ] || { echo "NDK not found: $ANDROID_NDK_HOME" >&2; exit 1; }
ls "$ANDROID_HOME"/platforms/android-* >/dev/null 2>&1 || { echo "No Android platform in $ANDROID_HOME/platforms" >&2; exit 1; }

# Minimal tags (docs/android-core.md). No with_clash_api: Android configs do not use it.
TAGS="with_gvisor,with_quic,with_wireguard,with_utls,with_awg,with_xhttp,badlinkname,tfogo_checklinkname0"
CORE_VERSION=$(awk '$1 == "github.com/sagernet/sing-box" && $2 == "=>" {print $NF}' mobile/go.mod)
APP_VERSION=$(git describe --tags --always --dirty 2>/dev/null || echo dev)
OUT="$ROOT/android/libs/libvibe.aar"

BIN=$(mktemp -d)
trap 'rm -rf "$BIN"' EXIT
cd mobile
go build -o "$BIN/" github.com/sagernet/gomobile/cmd/gomobile github.com/sagernet/gomobile/cmd/gobind
export PATH="$BIN:$PATH" # gomobile looks gobind up in PATH

mkdir -p "$(dirname "$OUT")"
gomobile bind -v \
  -target android/arm64,android/arm,android/amd64 \
  -androidapi 26 \
  -javapkg io.github.mlovo.vibevpn.core \
  -libname vibe \
  -o "$OUT" \
  -trimpath -buildvcs=false \
  -tags "$TAGS" \
  -ldflags "-s -w -buildid= -checklinkname=0 \
-X github.com/sagernet/sing-box/constant.Version=${CORE_VERSION#v} \
-X runtime.godebugDefault=multipathtcp=0,tlssha1=1 \
-X vibe-go/mobile.appVersion=$APP_VERSION" \
  github.com/sagernet/sing-box/experimental/libbox vibe-go/mobile

echo "built $OUT"
