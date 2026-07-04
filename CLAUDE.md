# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## What this is

A small Go library (`github.com/ikascrew/powermate`) for handling input events from a Griffin PowerMate USB knob, on Linux and Windows. It was derived from https://github.com/awly/pmd, but instead of being hardwired to volume control, it exposes a callback-based API: register a handler with `HandleFunc`, then call `Listen`.

Pure stdlib — no dependencies, no cgo, no tests.

## Commands

- Build everything: `go build ./...`
- Vet: `go vet ./...`
- Cross-check the Linux implementation from Windows: `$env:GOOS='linux'; go build ./...; Remove-Item env:GOOS`

Running the sample requires an actual PowerMate device attached.

## Architecture

- `action.go` — platform-independent core: `Event{Type, Value}`, the package-level handler, and `HandleFunc`. Event semantics: `Type` is `Rotation` (1) or `Press` (-1); `Value` is `Left`/`Up` (0) or `Right`/`Down` (-1) — knob turns and button press/release.
- `listen_linux.go` — `Listen(fname)` opens the evdev node (e.g. `/dev/input/powermate`) read-only and loops forever. It extracts the event type from bytes 16–20 and the value from bytes 20–24 (via `binary.Varint`) and dispatches to the handler. Any handler error terminates the loop and is returned.
- `listen_windows.go` — `Listen(fname)` ignores `fname` (kept for API compatibility): it auto-discovers the device by USB VID/PID (0x077D/0x0410) via raw `setupapi.dll`/`hid.dll` calls (`syscall.NewLazyDLL`, no cgo), then reads HID input reports (`[report ID, button, rotation delta, ...]`) in a loop. Rotation deltas and button-state *changes* are translated into the same `Event` values the Linux path produces (clockwise → `Right`, press → `Down`).
- Both `Listen` implementations block forever; a handler error is the only clean exit.
- `sample/main.go` — usage example: registers a handler, runs `Listen` in a goroutine, and blocks on stdin. Works unchanged on both platforms since the Windows `Listen` ignores the path argument.

## Device setup on Linux (from README)

The device node is created via a udev rule:

```
ACTION=="add", ENV{ID_USB_DRIVER}=="powermate", SYMLINK+="input/powermate", MODE="0666"
```
