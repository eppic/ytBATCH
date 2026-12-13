#!/usr/bin/env bash
# Run ytBATCH under Wine on Linux, for development.
#
# Wine has no working PowerShell and no choice.exe, so this script:
#   - uses its own Wine prefix (your ~/.wine stays untouched),
#   - builds a small choice.exe from dev/linux/choice.c,
#   - downloads the Windows builds of yt-dlp, ffmpeg and deno itself,
#   - creates a portable cfg/ with auto-update turned off, so the installer
#     and the PowerShell-based updater are skipped.
#
# Usage: dev/linux/ytbatch-wine.sh [--setup] [--update] [--window] [--help]

set -euo pipefail

usage() {
    cat <<'EOF'
Usage: dev/linux/ytbatch-wine.sh [options]

  --setup    Prepare everything, but do not start ytBATCH.
  --update   Download yt-dlp, ffmpeg and deno again, and rebuild choice.exe.
  --window   Start ytBATCH in its own Wine console window instead of this terminal.
  -h, --help Show this help.

Environment:
  YTB_DEV_HOME    Shared dev data (prefix, tools, binaries).
                  Default: ${XDG_DATA_HOME:-~/.local/share}/ytbatch-dev
  YTB_WINEPREFIX  Wine prefix to use. Default: $YTB_DEV_HOME/prefix
  WINEDEBUG       Wine debug channels. Default: -all
EOF
}

setup_only=0 update=0 window=0
for arg in "$@"; do
    case $arg in
        --setup) setup_only=1 ;;
        --update) update=1 ;;
        --window) window=1 ;;
        -h | --help) usage; exit 0 ;;
        *) echo "Unknown option: $arg" >&2; usage >&2; exit 2 ;;
    esac
done

repo=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
dev_home=${YTB_DEV_HOME:-${XDG_DATA_HOME:-$HOME/.local/share}/ytbatch-dev}
tools=$dev_home/bin

export WINEPREFIX=${YTB_WINEPREFIX:-$dev_home/prefix}
export WINEDEBUG=${WINEDEBUG:--all}
# No Mono/Gecko install prompts, no menu entries or file associations on the host.
export WINEDLLOVERRIDES="mscoree,mshtml=;winemenubuilder.exe=d${WINEDLLOVERRIDES:+;$WINEDLLOVERRIDES}"

log() { printf '\033[1;34m==>\033[0m %s\n' "$*"; }
die() { printf '\033[1;31merror:\033[0m %s\n' "$*" >&2; exit 1; }

for cmd in wine wineserver curl unzip; do
    command -v "$cmd" >/dev/null || die "'$cmd' is required but not installed."
done

# Download $1 to $2, atomically.
fetch() {
    log "Downloading $(basename "$2")"
    local progress=-sS
    [[ -t 2 ]] && progress=--progress-bar
    curl -fL --retry 3 "$progress" -o "$2.part" "$1"
    mv "$2.part" "$2"
}

mkdir -p "$tools"

# --- Wine prefix -------------------------------------------------------------
if [[ ! -f $WINEPREFIX/system.reg ]]; then
    log "Creating Wine prefix in $WINEPREFIX"
    wineboot --init
    wineserver --wait
fi

# --- choice.exe --------------------------------------------------------------
src=$repo/dev/linux/choice.c
if ((update)) || [[ ! -f $tools/choice.exe || $src -nt $tools/choice.exe ]]; then
    log "Building choice.exe"
    if command -v zig >/dev/null; then
        zig cc -target x86_64-windows-gnu -O2 -o "$tools/choice.exe" "$src"
    elif command -v x86_64-w64-mingw32-gcc >/dev/null; then
        x86_64-w64-mingw32-gcc -O2 -o "$tools/choice.exe" "$src"
    else
        die "Building choice.exe needs zig or x86_64-w64-mingw32-gcc."
    fi
    rm -f "$tools"/choice.pdb "$tools"/choice.lib
fi

# --- yt-dlp, ffmpeg (into exe/) ----------------------------------------------
# exe/ is git-ignored. If it does not exist yet, link it to a shared folder so
# all worktrees use the same binaries.
if [[ ! -e $repo/exe ]]; then
    mkdir -p "$dev_home/exe"
    ln -s "$dev_home/exe" "$repo/exe"
fi
exe=$repo/exe

# The single-file yt-dlp.exe fails under Wine ("Security validation failure"
# from PyInstaller). The folder build (yt-dlp.exe + _internal/) works.
if ((update)) || [[ ! -d $exe/_internal ]]; then
    fetch https://github.com/yt-dlp/yt-dlp/releases/latest/download/yt-dlp_win.zip "$exe/yt-dlp_win.zip"
    rm -rf "$exe/_internal"
    unzip -oq "$exe/yt-dlp_win.zip" -d "$exe"
    rm -f "$exe/yt-dlp_win.zip"
fi

if ((update)) || [[ ! -f $exe/ffmpeg.exe ]]; then
    # Same archive FileDownloader.bat uses on Windows.
    fetch https://raw.githubusercontent.com/eppic/ytBATCH-externals/main/ffmpeg.zip "$exe/ffmpeg.zip"
    unzip -oq "$exe/ffmpeg.zip" -d "$exe"
    rm -f "$exe/ffmpeg.zip"
    [[ -f $exe/ffmpeg.exe ]] || die "ffmpeg.zip did not contain ffmpeg.exe."
fi

# --- deno (on the Wine PATH, like the Windows installer does) ----------------
if ((update)) || [[ ! -f $tools/deno.exe ]]; then
    fetch https://github.com/denoland/deno/releases/latest/download/deno-x86_64-pc-windows-msvc.zip "$tools/deno.zip"
    unzip -oq "$tools/deno.zip" deno.exe -d "$tools"
    rm -f "$tools/deno.zip"
fi

# --- Portable config ---------------------------------------------------------
# Without cfg/UserConfig.bat the launcher runs Installer.bat, which needs
# PowerShell. Auto-update also needs PowerShell, so it is turned off here.
if [[ ! -f $repo/cfg/UserConfig.bat ]]; then
    log "Creating portable cfg/ (auto-update off)"
    mkdir -p "$repo/cfg"
    printf '%s\r\n' \
        ':: Created by dev/linux/ytbatch-wine.sh' \
        ':: Auto-update downloads with PowerShell, which Wine does not have.' \
        'set AUEnb=F' >"$repo/cfg/UserConfig.bat"
    touch "$repo/cfg/youtube-dl.conf"
fi

((setup_only)) && { log "Setup done."; exit 0; }

# --- Run ---------------------------------------------------------------------
# WINEPATH is prepended to the Windows PATH: it makes choice.exe and deno.exe
# visible to cmd.exe and to `where`.
export WINEPATH
WINEPATH=$(winepath -w "$tools")

# Clear setup output so it does not mix with the ytBATCH interface.
[[ -t 1 ]] && printf '\033[H\033[2J\033[3J'
cd "$repo"
if ((window)); then
    exec wine wineconsole cmd /c ytBATCH.bat
else
    exec wine cmd /c ytBATCH.bat
fi
