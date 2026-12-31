<div align="center">

<img src="website/public/appicon.png" alt="SSHPanel" width="96" height="96" />

# SSHPanel

**Your servers, organized by what they run.**

A native, local-first visual server workbench, encrypted SSH Vault, and zero-leak AI Agent gateway for **macOS** *(with experimental **Windows** builds)*.

[![License: AGPL v3](https://img.shields.io/badge/License-AGPLv3-blue.svg)](LICENSE)
[![Release](https://img.shields.io/github/v/release/dannykkg/SSHPanel?include_prereleases)](https://github.com/dannykkg/SSHPanel/releases)
[![Platforms](https://img.shields.io/badge/Platform-macOS%20%7C%20Windows%20(Preview)-lightgrey)](#download--installation)
[![Website](https://img.shields.io/badge/Website-SSHPanel-6c5cf6)](https://dannykkg.github.io/SSHPanel/en/)

**English** · [简体中文](README.zh-CN.md) · [Website](https://dannykkg.github.io/SSHPanel/en/) · [Releases](https://github.com/dannykkg/SSHPanel/releases/latest)

<br />

<img src="docs/images/hero-en.png" alt="SSHPanel Workbench Preview" width="100%" />

</div>

---

## Why SSHPanel?

Most SSH clients organize your world by raw IP addresses and open blank terminals. **SSHPanel** organizes your servers by the services actually running on them — **Nginx, PM2, Systemd, Git repos, Docker containers, databases, and custom scripts** — over plain SSH with **zero server-side agents required**.

At the same time, it keeps all passwords, SSH private keys, and Git tokens inside a standalone encrypted local Vault (`Argon2id + AES-256-GCM`), and lets AI coding agents (**Claude Code, Cursor, Codex**, etc.) run `sp ssh` / `sp scp` / `rsync` through human-approved, short-lived sockets without ever exposing a single credential.

---

## Core Capabilities

- **Workbench & Service Groups** — Cross-host card board grouping Nginx, PM2, Systemd, Git, and custom services by project (e.g. *Production*, *Blog*, *Workers*) with live status checks, one-click actions, and smart directory scanning.
- **Standalone Encrypted Vault** — Master password stretched with `Argon2id`, sealing passwords, SSH private keys, database credentials, and Git tokens into a local `vault.enc` with `AES-256-GCM`. Completely decoupled from `~/.ssh` and OS keychains; auto-locks after 15 minutes of inactivity and wipes key bytes from memory.
- **AI Agent Zero-Leak Gateway (`sp` CLI)** — Let AI agents connect to approved hosts via `sp ssh`, `sp scp`, or `rsync -e "sp ssh"`:
  - Explicit desktop approval prompt per host/session
  - Ephemeral `ag-*.sock` agent sockets (max 2 signatures / 15-second TTL)
  - 5-second one-time `SSH_ASKPASS` tickets & zero-temp-file `KnownHostsCommand` verification
- **Visual Server Ops + Contextual Terminal**:
  - **SFTP File Manager** — Drag-and-drop transfers, bookmarks, safe 2 MB / binary guards, and tail viewing for huge logs
  - **Block-Based Nginx Editor** — Lexer-safe in-place block editing, source/block dual view, `/tmp` backup, and automatic rollback if `nginx -t` fails
  - **Systemd, PM2, Caddy, Supervisor, Firewall & Crontab** — Visual status controls, unit block inspection, and live log streaming
  - **Git Deployments** — Pull using Vault SSH keys via ephemeral agent forwarding or stdin-only token injection (keys are never written to remote servers), with post-pull service restarts
  - **Built-in Database Clients** — MySQL, PostgreSQL, MongoDB, and Redis over the same SSH tunnel
  - **Docker & Compose** — Inspect containers, images, stacks, logs, and exec shells
  - **Local & Windows/WSL Dev Monitor** — Real-time CPU, memory, disk, network, and GPU metrics
  - **`⌘K` / `Ctrl+K` Command Palette & `xterm.js` Drawer** — Opens directly in the context directory of any service or folder
- **Bypass Local TUN on macOS** — Reads the Darwin routing table to detect your active physical NIC (`en0`/`en1`), binding outbound SSH sockets with `IP_BOUND_IF` and independent DNS resolution so Clash, Surge, or other `utun` Fake-IP proxies don't break direct server access.
- **End-to-End Encrypted Self-Hosted Relay** — One-click deploy `sp-relay` / `sp-node` to your own server to reach private home NAS or office machines without a public IP. The relay only forwards ciphertext.

---

## Download & Installation

Download the latest prebuilt binaries from **[GitHub Releases](https://github.com/dannykkg/SSHPanel/releases/latest)**:

### macOS (Apple Silicon & Intel)

1. Download `SSHPanel-macOS-arm64.dmg` (Apple Silicon) or `SSHPanel-macOS-amd64.dmg` (Intel).
2. Open the `.dmg` and drag `SSHPanel.app` into `Applications`.
3. Because open-source releases are currently unsigned, macOS Gatekeeper may display *"SSHPanel.app is damaged and can't be opened"*. Clear the quarantine attribute once:
   ```bash
   xattr -cr /Applications/SSHPanel.app
   ```
4. *(Optional)* Inside SSHPanel → **AI Agent**, click **Install `sp` CLI** (or symlink `/Applications/SSHPanel.app/Contents/MacOS/sp` into your `PATH`).

### Windows (x64 & ARM64) — Preview

> **Experimental Status**: macOS is the primary development and daily-driver platform. Windows builds are compiled via GitHub Actions and have not been deeply tested on real Windows hardware yet. Bug reports and test feedback are very welcome!
>
> **Current platform differences**: Local terminal PTY, Touch ID unlock, and local TUN bypass are currently macOS-only.

1. Download `SSHPanel-Windows-x64.zip` (or `SSHPanel-Windows-arm64.zip`).
2. Extract the archive (keep `SSHPanel.exe`, `sp.exe`, and the `relay/` folder together) and run `SSHPanel.exe`.
3. If Windows SmartScreen warns about an unrecognized app, click **More info → Run anyway** (or build from source below).

---

## Build from Source

### Prerequisites

- **Go** `1.26+`
- **Node.js** `22+`
- **Wails v2 CLI**: `go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.3`

### macOS

```bash
# Development mode (hot reload)
./start.sh dev

# Run Go tests & frontend TypeScript check
./start.sh test

# Production build (SSHPanel.app + sp CLI + embedded Linux relay assets)
./start.sh build

# Install to /Applications and symlink sp CLI
./start.sh install
```

### Windows (PowerShell)

```powershell
# Production build (amd64; pass -Arch arm64 for ARM64, -NSIS for installer)
.\build-windows.ps1

# Run tests
.\build-windows.ps1 -Action test
```

See [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) and [docs/DEV_SPEC.md](docs/DEV_SPEC.md) for architecture details and engineering conventions.

---

## Security Model

- **Zero Telemetry & Zero Cloud Accounts** — SSHPanel never phones home and stores no user data on third-party servers.
- **Local-Only Secrets** — All credentials live inside `vault.enc` under your OS app-support directory, encrypted with `Argon2id` + `AES-256-GCM`.
- **Auditable Codebase** — Because an SSH client handles your most sensitive keys, every line of the Vault, SSH pool, AI Agent gateway, and Relay is open-source and auditable.

---

## License

SSHPanel is licensed under the **[GNU Affero General Public License v3.0 (AGPL-3.0)](LICENSE)**.

> Free for personal and commercial daily use. AGPL-3.0 only requires sharing your source modifications if you redistribute modified versions or offer a modified version as a network service.
