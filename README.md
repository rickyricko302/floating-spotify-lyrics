# Floating Spotify Lyrics

[![Go Version](https://img.shields.io/badge/Go-1.27.3%2B-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![macOS](https://img.shields.io/badge/macOS-13%2B-lightgrey)](#requirements)
[![Windows](https://img.shields.io/badge/Windows-Beta-f59e0b)](#requirements)
[![UI](https://img.shields.io/badge/UI-MyGo%20Native-111827)](https://github.com/egoist/mygo)
[![License: MIT](https://img.shields.io/badge/License-MIT-green.svg)](./LICENSE)

A lightweight, native floating lyrics **Island** for Spotify on macOS and Windows (Beta), built with Go and [MyGo Native UI](https://github.com/egoist/mygo) — no Electron, HTML, JavaScript, or WebView.

<p align="center">
  <img src="./assets/full_screenshot.png" alt="Floating Spotify Lyrics on macOS desktop" width="830" />
</p>
<p align="center">
  <img src="./assets/island-compact.png" alt="Floating Spotify Lyrics — Compact Island" width="410" />
  &nbsp;
  <img src="./assets/island-controls.png" alt="Floating Spotify Lyrics — Island with Playback Controls" width="410" />
</p>
<p align="center">
  <em>Top: Floating Island on macOS desktop &nbsp;·&nbsp; Bottom: Compact Island (340×78) &amp; Expanded with Playback Controls (340×108)</em>
</p>

## Features

- **Zero-config Spotify integration** (no OAuth, Spotify Developer keys, or Premium required):
  - **macOS**: Polls Spotify Desktop and sends playback commands via AppleScript (`osascript`).
  - **Windows (Beta)**: Reads Spotify playback and controls transport via pure-Go WinRT System Media Transport Controls (SMTC), filtered to Spotify (`Spotify.exe` / Microsoft Store Spotify) with local timeline interpolation.
- **Synchronized 2-line lyrics**: Displays the active line and upcoming line with LRC timestamp parsing, including `[offset:±ms]`.
- **Three-tier lyrics resolution**: Checks local **Manual Override** `.lrc` files first, then a TTL-bounded **Lyrics Cache**, then [LRCLIB](https://lrclib.net/).
- **Compact floating Island**: Draggable and horizontally resizable (`240–800 × 78` px compact, `108` px with controls, default `340` px width; `16` px corner radius on macOS, `8` px on Windows).
- **Non-focus-stealing overlay**: Uses a non-activating `NSPanel` on macOS and `DisableFocus` on Windows so interacting with controls never steals focus from your active app.
- **System tray & context menu**: Monochrome template tray icon and right-click context menu for toggling controls, resetting position, hiding/showing the **Island**, and quitting.
- **Single-instance lock**: Relaunching the app brings the existing **Island** back into view instead of spawning duplicates.

## Requirements

| Requirement | Details |
|---|---|
| **macOS** | macOS 13+ on Apple Silicon (`arm64`) |
| **Windows (Beta)** | Windows 10 or Windows 11 (`amd64` or `arm64`) |
| **Go** | Go `1.27.3` or newer |
| **MyGo** | `v1.0.0-beta.13` (pinned in `go.mod`) |
| **Spotify** | Spotify Desktop app (classic installer or Microsoft Store on Windows) |
| **NSIS** *(optional)* | `makensis` (`brew install makensis`) to package Windows installers when cross-compiling from macOS/Linux |

## Getting Started

Download prebuilt binaries for macOS and Windows (Beta) from the [Releases](https://github.com/rickyricko302/floating-spotify-lyrics/releases) page, or run directly from source:

```bash
go mod tidy
go run -tags=mygo_nowebview ./cmd/floating-spotify-lyrics
```

### First-run notes

- **macOS**: The first Spotify query triggers a macOS Automation prompt. Allow **Floating Spotify Lyrics** to control Spotify under **System Settings → Privacy & Security → Automation**.
- **Windows (Beta)**: SMTC integration works automatically with local Spotify Desktop playback without additional permissions or configuration.

#### macOS Gatekeeper (unsigned builds)

Prebuilt macOS releases are currently ad-hoc signed without an Apple Developer certificate or notarization, so macOS may display `"Floating Spotify Lyrics" Not Opened` on first launch. Open it using either method:

1. **Via System Settings (macOS Sequoia 15+)**:
   - Click **Done** on the warning dialog (do not click **Move to Trash**).
   - Open **System Settings → Privacy & Security**, scroll to **Security**.
   - Click **Open Anyway** next to `"Floating Spotify Lyrics" was blocked`, then confirm with Touch ID or your password.
2. **Via Terminal** (after copying the app to `/Applications`):
   ```bash
   xattr -dr com.apple.quarantine "/Applications/Floating Spotify Lyrics.app"
   ```

## Usage & Controls

| Action | How |
|---|---|
| **Reposition** | Drag anywhere on the **Island** (`position.json` persists coordinates) |
| **Resize width** | Drag the left or right edge (`240–800 px`; height stays compact) |
| **Reset position** | Double-click the **Island**, or select **Reset to Top Center** from the tray/context menu |
| **Playback Controls** | Click the top-right chevron button, or select **Show/Hide Controls** from the tray/context menu (`340×78` → `340×108`) |
| **Hide / Show / Quit** | Use the tray icon or right-click the **Island** |
| **Relaunch** | Launching a second instance reveals the running **Island** if hidden |

By default, the **Island** anchors to top-center (`WorkArea.Y`) on the primary display—safe below the menu bar on notched MacBooks and multi-monitor setups.

## Lyrics Resolution & Local Overrides

**Synced Lyrics** are resolved in strict priority order:

1. **Manual Override**: Searches local `.lrc` files in the user music directories (`Artist - Title.lrc`, `Title.lrc`, and normalized Unicode fallbacks).
2. **Lyrics Cache**: Reads/writes JSON cache entries (including TTL-bounded `Not Found` and `Instrumental` results to avoid redundant lookups).
3. **Lyrics Provider**: Queries LRCLIB (`GET /api/get`, falling back to `GET /api/search` with cleaned metadata and ±2 s duration validation).

Optionally set `FLOATING_SPOTIFY_LYRICS_USER_AGENT` to customize the HTTP `User-Agent` header sent to LRCLIB.

### Platform Data Paths

| Purpose | macOS | Windows (Beta) |
|---|---|---|
| **Manual Override** (`.lrc`) | `~/Music/Lyrics/`, `~/Music/` | `%USERPROFILE%\Music\Lyrics\`, `%USERPROFILE%\Music\` |
| **Lyrics Cache** | `~/Library/Caches/floating-spotify-lyrics/lyrics/` | `%LocalAppData%\floating-spotify-lyrics\lyrics\` |
| **Island Position** | `~/Library/Application Support/floating-spotify-lyrics/position.json` | `%AppData%\floating-spotify-lyrics\position.json` |

### Example `.lrc` file

```lrc
[offset:0]
[00:12.30] First lyric line
[00:15.40] Second lyric line
[00:18.20] Third lyric line
```

## Building & Packaging

The included `Makefile` wraps tests, static checks, and cross-platform MyGo builds (`CGO_ENABLED=0` for Windows):

```bash
# Run unit tests
make test

# Run go vet (host + windows/amd64 + windows/arm64) and mygo vet
make vet

# Build macOS app bundle & DMG (build/darwin-arm64/)
make build-macos

# Build Windows (Beta) binaries (build/windows-amd64/ & build/windows-arm64/)
# Uses -skip-installer automatically if makensis is not installed
make build-windows

# Build all platforms
make build-all
```

For public distribution, configure macOS code signing/notarization and Windows code signing in `mygo.json` before release.

## Project Structure

```text
.
├── assets/                        # README screenshots
├── cmd/floating-spotify-lyrics/   # Application entrypoint, Native UI Island, tray & tests
├── internal/
│   ├── island/                    # Geometry bounds, display visibility, placement persistence
│   ├── lyrics/                    # LRC parser, sync engine, disk cache, LRCLIB provider
│   └── spotify/                   # Platform Spotify clients (AppleScript on macOS, WinRT SMTC on Windows)
├── resources/                     # App icons (icon.png, icon.icns)
├── GLOSSARY.md                    # Domain terminology
├── Makefile                       # Test, vet, and multi-platform build targets
└── mygo.json                      # MyGo bundle & platform packaging configuration
```

See [GLOSSARY.md](./GLOSSARY.md) for canonical domain terms (**Track**, **Synced Lyrics**, **Manual Override**, **Island**, **Playback Controls**).

## Current Limitations

- Only line-synced LRC lyrics are displayed; plain/unsynced lyrics are skipped.
- Track artwork is not yet fetched or rendered in the **Island**.
- **macOS**: Requires Automation permission for Spotify metadata and transport controls.
- **Windows (Beta)**: SMTC tracks local Spotify Desktop playback only (browser web players and remote Spotify Connect devices are excluded), and runtime testing on physical Windows machines is still ongoing.

## Contributing

Contributions are welcome. Before opening a pull request, please ensure all tests and static checks pass:

```bash
make test
make vet
```

## License

Licensed under the [MIT License](./LICENSE).
