#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
SDK_DIR="${ANDROID_SDK_ROOT:-${ANDROID_HOME:-$HOME/Library/Android/sdk}}"
ANDROID_NDK_HOME="${ANDROID_NDK_HOME:-${ANDROID_NDK:-}}"

if [[ -z "${ANDROID_NDK_HOME:-}" ]]; then
  if [[ -d "$SDK_DIR/ndk" ]]; then
    ANDROID_NDK_HOME="$(ls -d "$SDK_DIR/ndk/"* 2>/dev/null | sort -V | tail -n 1 || true)"
  fi
fi

if [[ -z "${ANDROID_NDK_HOME:-}" || ! -d "$ANDROID_NDK_HOME" ]]; then
  echo "error: Android NDK not found. Set ANDROID_NDK_HOME or install NDK via Android SDK." >&2
  exit 1
fi

HOST_OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
HOST_ARCH="$(uname -m)"
case "$HOST_OS" in
  darwin) PREBUILT_HOST="darwin-x86_64" ;;
  linux)  PREBUILT_HOST="linux-x86_64" ;;
  *) echo "error: unsupported host OS: $HOST_OS" >&2; exit 1 ;;
esac

TOOLCHAIN="$ANDROID_NDK_HOME/toolchains/llvm/prebuilt/$PREBUILT_HOST/bin"
if [[ ! -d "$TOOLCHAIN" ]]; then
  echo "error: NDK LLVM toolchain not found at $TOOLCHAIN" >&2
  exit 1
fi

MIN_SDK="${ANDROID_MIN_SDK:-26}"
OUT_BASE="$ROOT_DIR/android/app/src/main/jniLibs"
ABIS="${ANDROID_ABIS:-arm64-v8a x86_64}"

cd "$ROOT_DIR"

for ABI in $ABIS; do
  case "$ABI" in
    arm64-v8a)
      GOARCH="arm64"
      CC="$TOOLCHAIN/aarch64-linux-android${MIN_SDK}-clang"
      ;;
    x86_64)
      GOARCH="amd64"
      CC="$TOOLCHAIN/x86_64-linux-android${MIN_SDK}-clang"
      ;;
    armeabi-v7a)
      GOARCH="arm"
      CC="$TOOLCHAIN/armv7a-linux-androideabi${MIN_SDK}-clang"
      ;;
    *)
      echo "error: unsupported ABI $ABI" >&2
      exit 1
      ;;
  esac

  if [[ ! -x "$CC" ]]; then
    echo "error: compiler not found: $CC" >&2
    exit 1
  fi

  OUT_DIR="$OUT_BASE/$ABI"
  mkdir -p "$OUT_DIR"
  echo "Building libmahpastes.so for $ABI (GOOS=android GOARCH=$GOARCH)..."
  CGO_ENABLED=1 \
  GOOS=android \
  GOARCH="$GOARCH" \
  CC="$CC" \
  CGO_LDFLAGS="-Wl,-z,max-page-size=16384 -Wl,--build-id=none" \
  "${GO:-go}" build -buildmode=c-shared -trimpath -buildvcs=false \
    -ldflags="-s -w -buildid= -checklinkname=0" \
    -o "$OUT_DIR/libmahpastes.so" \
    ./mobile/androidbridge

  # go build -buildmode=c-shared emits a .h beside the .so; clean it from jniLibs
  rm -f "$OUT_DIR/libmahpastes.h"
  ls -lh "$OUT_DIR/libmahpastes.so"
done

echo "Done building Android native Go libraries."
