#!/usr/bin/env bash
# Builds ytBATCH.exe for Windows x64 and ARM64 into dist/.
#
#   VERSION=3.0.0 scripts/build.sh
#   GOFLAGS=-tags=trace scripts/build.sh   # logs startup timings
#
# Needs Go and llvm-windres (part of LLVM; WINDRES=... picks another).
set -euo pipefail
cd "$(dirname "$0")/.."

# Debian and Ubuntu ship it as llvm-windres-<n> or in /usr/lib/llvm-<n>/bin.
windres="${WINDRES:-$(command -v llvm-windres ||
	ls /usr/bin/llvm-windres-* /usr/lib/llvm-*/bin/llvm-windres 2>/dev/null | sort -V | tail -n1 || true)}"
if [ -z "$windres" ]; then
	echo "llvm-windres not found (install LLVM or set WINDRES)" >&2
	exit 1
fi

version="${VERSION:-3.0.0-dev}"
numeric="${version%%-*}"                          # 3.0.0-dev -> 3.0.0
IFS=. read -r major minor patch <<<"$numeric"
commas="${major:-0},${minor:-0},${patch:-0},0"

build=build
mkdir -p "$build" dist
cp winres/icon.ico winres/ytbatch.manifest "$build/"
sed -e "s/@VERSION@/$version/g" -e "s/@FILEVERSION_COMMAS@/$commas/g" \
	winres/ytbatch.rc.in >"$build/ytbatch.rc"

for arch in amd64 arm64; do
	case $arch in
	amd64) target=x86_64-w64-mingw32 name=x64 ;;
	arm64) target=aarch64-w64-mingw32 name=arm64 ;;
	esac
	(cd "$build" && "$windres" --no-preprocess --target="$target" \
		-i ytbatch.rc -O coff -o "../cmd/ytbatch/rsrc_windows_$arch.syso")
	GOOS=windows GOARCH=$arch CGO_ENABLED=0 go build -trimpath \
		-ldflags "-H=windowsgui -s -w -X github.com/eppic/ytBATCH/internal/version.Version=$version" \
		-o "dist/ytBATCH-$name.exe" ./cmd/ytbatch
	echo "dist/ytBATCH-$name.exe"
done
