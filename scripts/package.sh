#!/usr/bin/env bash
# Packs the exes from scripts/build.sh into the release assets in
# dist/release/:
#
#   ytBATCH-Setup-x64.exe, ytBATCH-Setup-arm64.exe     install (same exe)
#   ytBATCH-Portable-x64.zip, ytBATCH-Portable-arm64.zip
#   ytBATCH_<VERSION>.zip                              for the 2.x updater
#   SHA256SUMS.txt                                      checksums of all
#
# The portable zips hold ytBATCH.exe, the marker file portable.txt (the
# exe then never installs itself) and LICENSE.txt. The 2.x updater copies
# ytBATCH_<VERSION>.zip over an old install and runs bin\Launcher.bat from
# it (scripts/bridge); the name and that file are fixed by the old
# updater, and the zip must not hold an Updater.bat in its root. It holds
# the x64 exe, which also runs on Windows on ARM. Needs python3 for zip.
#
#   VERSION=3.0.0 scripts/package.sh
set -euo pipefail
cd "$(dirname "$0")/.."

version="${VERSION:-3.0.0-dev}"
out=dist/release
rm -rf "$out" build/portable build/bridge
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

stage=build/bridge
mkdir -p "$stage/bin"
cp dist/ytBATCH-x64.exe "$stage/ytBATCH.exe"
cp scripts/bridge/ytBATCH.bat "$stage/ytBATCH.bat"
cp scripts/bridge/Launcher.bat "$stage/bin/Launcher.bat"
cp LICENSE "$stage/LICENSE.txt"
(cd "$stage" && python3 -m zipfile -c "$OLDPWD/$out/ytBATCH_$version.zip" \
	ytBATCH.exe ytBATCH.bat bin LICENSE.txt)

(cd "$out" && sha256sum -- * >SHA256SUMS.txt)
ls -l "$out"
