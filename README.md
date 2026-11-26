<div align="center">

# ◎ G O H O L E

**The Black Hole for Media — Pull anything. From anywhere.**

Built with pure Go & [MyGo](https://github.com/egoist/mygo), TypeScript, and Vite.

![Go](https://img.shields.io/badge/Go-1.27+-00ADD8?style=flat-square&logo=go&logoColor=white)
![MyGo](https://img.shields.io/badge/Framework-MyGo%20v0.10-111111?style=flat-square)
![TypeScript](https://img.shields.io/badge/TypeScript-7.0-3178C6?style=flat-square&logo=typescript&logoColor=white)
![Platform](https://img.shields.io/badge/Platform-Desktop%20%26%20Android-222222?style=flat-square)

</div>

---

## Preview

<p align="center">
  <img src="assets/preview-overview.png" alt="Gohole Interface Overview" width="100%" />
</p>

<p align="center">
  <img src="assets/preview-workflow.png" alt="Gohole Extraction & Download Workflow" width="100%" />
</p>

---

## Features

- **Animated ASCII Black Hole (`src/blackhole.ts`)**
  - **Swallowing Animation:** Submitted URLs spiral into the event horizon character by character.
  - **Hyper-Spin Mode:** The accretion disk accelerates rapidly while active downloads are pulling through.
  - **Gravitational Effects:** Shockwave rings, lensing photon arcs, shooting comets, relativistic sparks, and interactive pointer tilt, backed by offscreen sprite caching for smooth CPU rendering.
- **Multi-Layer Media Extraction (`extractor.go`)**
  - **Desktop (`yt-dlp`):** Supports 1,000+ platforms (YouTube, TikTok, Instagram, X, Twitch, SoundCloud, etc.) with a built-in one-click installer in **Settings**.
  - **Cobalt API (Optional / Mobile):** Configurable Cobalt endpoint for Android or fallback social media extraction.
  - **Pure-Go Universal Extractor:** Works with zero external binaries for direct media URLs, Reddit `.json` posts, and HTML OpenGraph / `<video>` / `<audio>` streams.
- **Live Download Manager (`downloader.go`)**
  - Real-time byte progress, transfer speed, cancellation, **Download All**, **Open File**, and **Show in Folder** via native `mygo.Shell` & `mygo.Dialog` bindings.
- **Desktop & Android Ready (`mygo.config.ts`)**
  - Responsive monochrome UI that adapts from a desktop sidebar layout to a mobile bottom navigation bar on smaller screens.

---

## Project Structure

```text
gohole/
├── main.go             # MyGo app entry point & window setup
├── service.go          # Bound Go service, settings, native dialogs & events
├── extractor.go        # yt-dlp, Cobalt API & Pure-Go media extractor
├── downloader.go       # Concurrent download manager with live progress events
├── dpi_linux.go        # Wayland GDK DPI resolution fix for WebKitGTK
├── mygo.config.ts      # MyGo desktop & Android configuration
├── shell.nix           # Reproducible Nix environment (Go, Bun, GTK3, WebKitGTK, yt-dlp, ffmpeg)
├── index.html          # Application shell
└── src/
    ├── blackhole.ts    # 2D canvas ASCII black hole particle & physics engine
    ├── main.ts         # Frontend state, bindings & event handlers
    ├── style.css       # Monochrome space UI & responsive mobile layout
    └── mygo.ts         # Auto-generated typed TypeScript client (`mygo generate`)
```

---

## Getting Started

### Prerequisites

- **Go** `1.25+` (pure Go, no CGo required)
- **Bun** (for Vite & TypeScript frontend)
- **Linux Desktop:** `gtk3`, `webkit2gtk-4.1` (included automatically via `shell.nix` on NixOS)
- **Optional (Desktop):** `yt-dlp` & `ffmpeg` (can also be installed from inside **Settings**)

### Development (Desktop)

```bash
# Clone the repository
git clone https://github.com/agnogad/gohole.git
cd gohole

# On NixOS (provides Go, Bun, GTK3, WebKitGTK, yt-dlp, ffmpeg):
nix-shell --run "bun run dev"

# Or on standard Linux / macOS / Windows:
bun install
bun run dev
```

### Build Production Binary

```bash
bun run build
```

### Android Development

Requires Android Studio / Android SDK (`ANDROID_HOME` configured):

```bash
bun run dev:android
```

### Run Tests

```bash
go test -v ./...
bun run typecheck
```
