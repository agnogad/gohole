<div align="center">

<br />

<img src="assets/logo.png" alt="Gohole Logo" width="112" height="112" />

# G O H O L E

**A black hole for the internet — pull video, audio, and images from anywhere.**

[![Go](https://img.shields.io/badge/Go-1.25%2B-00ADD8?style=for-the-badge&logo=go&logoColor=white)](https://go.dev/)
[![MyGo](https://img.shields.io/badge/MyGo-v0.10-111111?style=for-the-badge)](https://github.com/egoist/mygo)
[![TypeScript](https://img.shields.io/badge/TypeScript-7.0-3178C6?style=for-the-badge&logo=typescript&logoColor=white)](https://www.typescriptlang.org/)
[![Vite](https://img.shields.io/badge/Vite-8-646CFF?style=for-the-badge&logo=vite&logoColor=white)](https://vite.dev/)

[Features](#features) •
[Demo](#demo) •
[Screenshots](#screenshots) •
[Extraction Engines](#extraction-engines) •
[Getting Started](#getting-started) •
[Android](#android) •
[Contributing](#contributing)

<br />

<img src="assets/demo.gif" alt="Gohole Animated Demo" width="100%" />

</div>

---

## Overview

**Gohole** is a cross-platform desktop and mobile media downloader built in pure Go (without CGo) using [MyGo](https://github.com/egoist/mygo) and a hardware-friendly 2D ASCII canvas engine. Paste any link, watch the event horizon swallow it, pick your preferred format, and let the accretion disk spin at full velocity while pulling your media to disk.

---

## Screenshots

<table>
  <tr>
    <td width="72%" align="center">
      <img src="assets/shot-home.png" alt="Gohole Desktop Interface" />
      <br />
      <sub><strong>Desktop</strong> — Monochrome workspace with live ASCII black hole</sub>
    </td>
    <td width="28%" align="center">
      <img src="assets/shot-mobile.png" alt="Gohole Mobile / Android Interface" />
      <br />
      <sub><strong>Mobile / Android</strong> — Responsive bottom navigation</sub>
    </td>
  </tr>
</table>

---

## Features

- **Interactive ASCII Black Hole (`src/blackhole.ts`)**
  - **Swallow Physics:** Submitted URLs break into individual characters that spiral inward past the photon ring into the event horizon.
  - **Hyper-Spin Downloads:** The accretion disk accelerates and emits relativistic sparks while downloads are active.
  - **Gravitational Micro-Effects:** Expanding shockwave rings, shooting comets, lensing arcs, and pointer-driven disk tilt—optimized with offscreen sprite caching for smooth CPU rendering.
- **Multi-Layer Media Extraction (`extractor.go`)**
  - Automatically selects the best available extractor without forcing external dependencies on mobile.
- **Live Download Manager (`downloader.go`)**
  - Concurrent downloads with real-time byte counters, transfer speeds, cancellation, **Download All**, **Open File**, and **Show in Folder** via native `mygo.Shell` and `mygo.Dialog` APIs.
- **Desktop & Android Ready (`mygo.config.ts`)**
  - Adapts from a fixed desktop sidebar (`1080×680`) to a mobile bottom bar (`< 680px`) with safe-area inset support.

---

## Extraction Engines

Gohole chains three extraction strategies in priority order so it works out of the box on both Desktop and Android:

| Engine | Platforms | Capabilities | Requirements |
| :--- | :--- | :--- | :--- |
| **`yt-dlp`** | Linux, macOS, Windows | 1,000+ sites (YouTube, TikTok, Instagram, X, Twitch, SoundCloud) with quality & MP3 audio selection | System `yt-dlp` or 1-click install in **Settings** |
| **Cobalt API** | Desktop & Android | Social media extraction via any user-configured Cobalt instance | Optional endpoint URL in **Settings** |
| **Pure-Go Extractor** | Desktop & Android | Direct media URLs (`.mp4`, `.mp3`, `.jpg`, etc.), Reddit `.json` posts, and HTML OpenGraph / `<video>` / `<audio>` streams | None (built-in) |

---

## Getting Started

### Prerequisites

- **Go** `1.25+`
- **Bun** `1.2+`
- **Linux Desktop:** `gtk3` and `webkit2gtk-4.1` (handled automatically on NixOS via `shell.nix`)
- **Optional (Desktop):** `yt-dlp` and `ffmpeg` for full social media format merging

### NixOS (Recommended)

`shell.nix` provisions Go, Bun, GTK 3, WebKitGTK 4.1, `yt-dlp`, `ffmpeg`, and Wayland rendering environment variables:

```bash
git clone https://github.com/agnogad/gohole.git
cd gohole
nix-shell --run "bun run dev"
```

### Standard Linux / macOS / Windows

```bash
git clone https://github.com/agnogad/gohole.git
cd gohole
bun install
bun run dev
```

### Production Build

```bash
bun run build
```

---

## Android

MyGo supports building and running on Android devices and emulators (requires Android Studio / Android SDK with `ANDROID_HOME` configured):

```bash
bun run dev:android
```

Permissions (`INTERNET`, `ACCESS_NETWORK_STATE`, `READ_EXTERNAL_STORAGE`, `WRITE_EXTERNAL_STORAGE`) are pre-configured in `mygo.config.ts`.

---

## Architecture

```text
gohole/
├── main.go             # MyGo entry point, window setup & Wayland DPI guard
├── service.go          # Bound Go service, settings persistence, dialogs & events
├── extractor.go        # yt-dlp, Cobalt API & Pure-Go media extraction pipeline
├── downloader.go       # Background download manager with throttled progress events
├── dpi_linux.go        # GdkScreen 96 DPI fallback for Wayland compositors (Niri, etc.)
├── mygo.config.ts      # Desktop & Android bundle configuration
├── shell.nix           # Reproducible Nix development shell
└── src/
    ├── blackhole.ts    # 2D canvas ASCII black hole engine with offscreen sprite cache
    ├── main.ts         # UI state machine, clipboard paste & event bindings
    ├── style.css       # Monochrome theme & responsive mobile layout
    └── mygo.ts         # Typed TypeScript client generated by `mygo generate`
```

---

## Testing & Verification

```bash
go test -v ./...
bun run typecheck
```

---

## Roadmap

- [x] Animated ASCII black hole with swallow & hyper-spin modes
- [x] `yt-dlp` integration with 1-click desktop installer
- [x] Pure-Go fallback & Cobalt API support
- [x] Responsive Android / mobile layout
- [ ] Download history persistence across restarts
- [ ] Playlist / batch URL queue support

---

## Contributing

Contributions are welcome!

1. Fork the repository
2. Create your feature branch (`git checkout -b feat/amazing-feature`)
3. Commit your changes (`git commit -m "feat: add amazing feature"`)
4. Push to the branch (`git push origin feat/amazing-feature`)
5. Open a Pull Request

---

## Acknowledgements

- [egoist/mygo](https://github.com/egoist/mygo) — Pure-Go cross-platform desktop & mobile framework
- [yt-dlp](https://github.com/yt-dlp/yt-dlp) — Media extraction engine
