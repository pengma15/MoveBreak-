# MoveBreak

**[English](README.md) | [简体中文](README.zh-CN.md)**

A lightweight Windows tray app that reminds you when to stand up, step in place and sit back down. It pauses when you step away and runs entirely offline.

The default cycle is **40 minutes sitting → 15 minutes standing → 5 minutes stepping in place**. MoveBreak switches phases automatically. If you need to finish a paragraph, snooze for five minutes. You still get the full next phase.

![MoveBreak dashboard preview in English](docs/MoveBreak-en.png)

## Get started

MoveBreak runs offline on **Windows 10 or 11, x64**. The separate `MoveBreak_Windows_x64_v1.2.zip` package contains the unsigned executable. You can also [build it from source](#build-and-test-offline).

1. Extract the ZIP to a folder you plan to keep. Double-click `MoveBreak.exe` to start the timer.
2. Enable **Start at sign-in** to launch in the tray whenever you sign in to Windows. Smart timing waits for input if the computer is idle at sign-in.
3. In **Settings**, set each phase to 1–99 minutes and preview a reminder. You can mute the sound from the dashboard.
4. Close the window to keep the timer in the tray. Right-click the tray icon to pause, skip a phase, switch modes or exit.

**Upgrading from v1.1?** Choose **退出程序** (Exit app) in v1.1, replace `MoveBreak.exe` in the same folder and launch it again. Your sign-in shortcut will still point to the same file.

## Switch languages

Select **EN** or **中文** in the top-right corner of the dashboard or settings screen. You can also switch languages from the tray menu. The change takes effect immediately and preserves your countdown and any unsaved timer edits.

On a fresh install, v1.2.0 opens in Simplified Chinese if your Windows display language is Chinese. Otherwise it opens in English. If you keep your settings from v1.0 or v1.1, the interface stays in Chinese until you switch.

## How smart timing works

- After **5 minutes without input**, the countdown pauses. Those first five minutes count toward the current phase. Return before 20 minutes of inactivity to resume. After 20 minutes away, your next input starts a fresh sitting phase.
- Locking the screen or putting the PC to sleep pauses the timer immediately. A manual pause stays in effect until you resume.
- You can finish the default stepping break hands-free. MoveBreak still reminds you when it is time to sit down.
- Reading or watching a talk can look like inactivity. Set the idle threshold to **3, 5, 10 or 15 minutes**, or switch off **Smart timer** for continuous timing.

## Privacy and local files

MoveBreak uses the time since the last input in your Windows session. It does not capture keystrokes, pointer paths, screenshots or activity history. It uses the foreground window’s location to choose a monitor for reminders. It cannot detect posture, count steps or control your desk.

Preferences live in `%APPDATA%\MoveBreak\settings.json`. Enabling startup creates `MoveBreak.lnk` in your account’s Startup folder. Windows settings or workplace policy can block startup. Turn off the switch before moving or deleting the app.

## Build and test offline

With **Go 1.25.5** installed, run these commands from the repository root. Dependencies and Windows resources are included.

### Windows x64 · PowerShell

```powershell
$env:GOTOOLCHAIN = "local"
$env:GOPROXY = "off"
$env:CGO_ENABLED = "0"
go test -mod=vendor -buildvcs=false ./...
go vet -mod=vendor -buildvcs=false ./...
go build -mod=vendor -buildvcs=false -trimpath -ldflags="-s -w -H=windowsgui" -o MoveBreak.exe .
```

### Linux · Portable tests and Windows cross-compilation

```sh
export GOTOOLCHAIN=local GOPROXY=off CGO_ENABLED=0
go test -mod=vendor -buildvcs=false ./...
GOOS=windows GOARCH=amd64 go vet -mod=vendor -buildvcs=false ./...
GOOS=windows GOARCH=amd64 go build -mod=vendor -buildvcs=false -trimpath -ldflags="-s -w -H=windowsgui" -o MoveBreak.exe .
```

The Windows shortcut test uses a temporary directory. Check tray behavior, sound and sign-in on a Windows desktop.
