# Running ytBATCH on Linux (development)

ytBATCH is a Windows batch program. For development you can run it on Linux with
[Wine](https://www.winehq.org/):

```sh
dev/linux/ytbatch-wine.sh            # set up (first run only) and start ytBATCH in this terminal
dev/linux/ytbatch-wine.sh --window   # start it in its own Wine console window
dev/linux/ytbatch-wine.sh --update   # download yt-dlp, ffmpeg and deno again
dev/linux/ytbatch-wine.sh --setup    # set up only, do not start
```

Requirements: `wine`, `curl`, `unzip`, and `zig` or `x86_64-w64-mingw32-gcc`.

## What the script does

| Problem under Wine | Workaround |
|---|---|
| Wine has no `choice.exe`, which every menu uses | Builds a small replacement from [choice.c](choice.c) |
| Wine has no working PowerShell, which the downloader, installer and updater use | Downloads yt-dlp, ffmpeg and deno with `curl` instead |
| The single-file `yt-dlp.exe` fails under Wine (PyInstaller check) | Uses the folder build `yt-dlp_win.zip` (`yt-dlp.exe` + `_internal/`) |
| `Installer.bat` needs PowerShell and `%AppData%` | Creates a portable `cfg/` so the installer is skipped |
| Auto-update needs PowerShell | Sets `AUEnb=F` in `cfg/UserConfig.bat` |

Shared data lives in `~/.local/share/ytbatch-dev` (override with `YTB_DEV_HOME`):
its own Wine prefix (your `~/.wine` is not touched), `choice.exe`, `deno.exe` and the
yt-dlp/ffmpeg binaries. If `exe/` does not exist, it is created as a link to that shared
folder, so all checkouts and worktrees use the same binaries.

Downloads go to `%USERPROFILE%\Downloads\ytBATCH`, which in the Wine prefix is
`~/Downloads/ytBATCH`.

## Limits

Wine is good for working on the scripts, not for final testing: `cmd.exe` under Wine
differs from Windows in edge cases. Anything that calls PowerShell (updater, installer,
shortcuts, `ffmpeg.zip` unpacking in the launcher) still does not work. Test changes to
those parts, and releases, on Windows.
