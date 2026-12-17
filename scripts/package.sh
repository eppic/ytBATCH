#!/usr/bin/env bash
# Packs the exes from scripts/build.sh into the release assets in
# dist/release/:
#
#   ytBATCH-Setup-x64.exe, ytBATCH-Setup-arm64.exe     install (same exe)
#   ytBATCH-Portable-x64.zip, ytBATCH-Portable-arm64.zip
#   SHA256SUMS.txt                                      checksums of all
#
# The portable zips hold ytBATCH.exe, the marker file portable.txt (the
# exe then never installs itself) and LICENSE.txt. Needs python3 for zip.
set -euo pipefail
cd "$(dirname "$0")/.."

out=dist/release
rm -rf "$out" build/portable
mkdir -p "$out"

for arch in x64 arm64; do
	exe="dist/ytBATCH-$arch.exe"
	[ -f "$exe" ] || { echo "$exe missing: run scripts/build.sh first" >&2; exit 1; }
	cp "$exe" "$out/ytBATCH-Setup-$arch.exe"

	stage="build/portable/$arch"
	mkdir -p "$stage"
	cp "$exe" "$stage/ytBATCH.exe"
	cp LICENSE "$stage/LICENSE.txt"
	printf '%s\r\n' \
		"This file keeps ytBATCH portable: it stays in this folder and" \
		"does not install itself. Delete this file to let ytBATCH install." \
		>"$stage/portable.txt"
	(cd "$stage" && python3 -m zipfile -c "$OLDPWD/$out/ytBATCH-Portable-$arch.zip" \
		ytBATCH.exe portable.txt LICENSE.txt)
done

(cd "$out" && sha256sum -- * >SHA256SUMS.txt)
ls -l "$out"
