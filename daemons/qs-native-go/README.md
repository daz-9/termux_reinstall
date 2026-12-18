# `qs-native-go` (Go + Singular D-Bus Daemon)

Active Go daemon replacing the removed Rust prototype (`daemons/qs-native-rs`) and consolidating [`daemons/native/qs_native.c`](../native/qs_native.c) + [`daemons/scripts/quickshell/*.py`](../scripts/quickshell/) behind a **single persistent Go daemon** communicating over a **singular D-Bus socket** (built via `.github/workflows/build-qs-native-go.yml` and deployed by `configure_lib/gui.py`).

---

## 1. What Changed from the Rust Migration Path

In the earlier Rust prototype (`daemons/qs-native-rs/`, now removed):
- **Implemented in Rust (5/14):** `cpu`, `android-status`, `wifi`, `notifications`, `weather`.
- **Stubbed in Rust (9/14):** `sys-diag`, `media-stream`, `media-status`, `focus-status`, `focus-toggle`, `calendar`, `wl-workspaces`, `hide-cursor`, `submenu-watch`.
- **Architectural gap (`docs/internal/AGENT_PERF_BACKLOG.md` B1 & B2):** Even with Rust's `<2 ms` startup, every `android-status`, `wifi`, and `notifications` call still spawned a fresh `rish` (`app_process` JVM) or `termux-api` process (`~770–1140 ms` wall latency), and `pactl subscribe` spawned 3 processes per sink event.

### The Go + Singular D-Bus Architecture
Instead of 14 separate CLI invocations / separate long-running helper processes:
1. **One persistent daemon (`qs-native-go daemon`)** started once with the session (`start-wayland.sh` / `start-x11.sh`).
2. **Singular D-Bus socket:**
   - Default: `DBUS_SESSION_BUS_ADDRESS` (already launched by `dbus-launch --exit-with-session` in `start-wayland.sh` and `start-x11.sh`).
   - Optional dedicated private socket: `QS_NATIVE_DBUS_ADDR=unix:path=$XDG_RUNTIME_DIR/qs-native.dbus` or `--dbus-addr`.
   - Bus name: `org.termux.QsNative`
   - Object path: `/org/termux/QsNative`
3. **Shared `rish.Pipe` actor:** One persistent `/system/bin/app_process` (`rish`) child process in `internal/rish` serves `MediaStatus`, `FocusStatus`, `FocusToggle`, `Calendar`, `Android.Probe`, `Wifi.*`, and `Notifications.*` (`<5 ms` instead of `~800 ms` per-call JVM startup).
4. **Backward-compatible thin CLI client:** Running `qs-native-go <subcommand> [args...]` dials the same singular D-Bus socket, invokes the method (or subscribes to the signal), and prints JSON to stdout—so `WidgetHub.qml`, `wayland.qml`, `shell.qml`, and `polybar` keep working while you migrate them to D-Bus directly.

---

## 2. D-Bus Contract (`/org/termux/QsNative` on `org.termux.QsNative`)

| Interface | Methods | Signals | Reference |
| --- | --- | --- | --- |
| `org.termux.QsNative.System` | `CpuSnapshot() -> s`, `SysDiagSnapshot() -> s` | `SysDiagUpdated(s)` | `qs_native.c`, `proc_stats.rs`, `sys_diag.rs` |
| `org.termux.QsNative.Rish` | `MediaStatus() -> s`, `MediaAction(s)`, `MediaSeek(x)`, `FocusStatus() -> s`, `FocusToggle() -> s`, `Calendar(i) -> s` | `MediaUpdated(s)` | `qs_native.c`, `rish.rs` |
| `org.termux.QsNative.Android` | `Probe() -> s`, `OpenShizuku()`, `DevSettings()` | — | `android_status.rs` |
| `org.termux.QsNative.Wifi` | `Status() -> s`, `Scan(b) -> s`, `Toggle(s)`, `Connect(s)`, `OpenSettings()` | — | `wifi.rs` |
| `org.termux.QsNative.Notifications` | `List() -> s`, `Snooze(s)`, `Open(s)`, `DismissAll()` | `NotificationsUpdated(s)` | `internal/notifications` (15s TTL cache + background refresh) |
| `org.termux.QsNative.Weather` | `Current() -> s` | — | `internal/weather` |
| `org.termux.QsNative.Wayland` | `Workspaces() -> s`, `ActivateWorkspace(s)`, `Windows() -> s`, `FocusWindow(s)`, `CloseWindow(s)` | `WorkspacesUpdated(s)`, `WindowsUpdated(s)` | `internal/wlworkspaces` (Hyprland `.socket.sock`/`.socket2.sock`, Sway IPC, `ext_workspace_manager_v1`) |
| `org.termux.QsNative.X11` | `StartHideCursor()`, `StopHideCursor()`, `StartSubmenuWatch(as)`, `StopSubmenuWatch()` | `SubmenuClose()` | `qs_native.c`, `x11.rs` |
| `org.termux.QsNative.Audio` | `Status() -> s`, `SetVolume(i)`, `AdjustVolume(i)`, `ToggleMute()` | `AudioUpdated(s)` | `docs/internal/AGENT_PERF_BACKLOG.md` B2 |
| `org.termux.QsNative.Brightness` | `Status() -> s`, `Set(i)`, `Adjust(i)`, `SetAuto(b)` | `BrightnessUpdated(s)` | `m3e-gtk3-shell` Quick Settings / OSD |
| `org.termux.QsNative.Bluetooth` | `Status() -> s`, `ConnectedDevices() -> s`, `Toggle(s)`, `OpenSettings()` | `BluetoothUpdated(s)` | `QuickSettingsDrawerContent.qml` / Status |
| `org.termux.QsNative.Clipboard` | `List(i) -> s`, `Select(s)`, `Delete(s)`, `Clear()` | `ClipboardUpdated(s)` | `m3e-gtk3-shell` Clipboard panel |
| `org.termux.QsNative.Power` | `Capabilities() -> s`, `Logout()`, `Reboot()`, `Shutdown()`, `Sleep()` | — | `QuickSettingsDrawerContent.qml` / Power |
| `org.termux.QsNative.Ui` | `Trigger(s)` | `UiAction(s)` | Sway/SwayFX keyboard drawer toggles |

### Bluetooth JSON Contract (`org.termux.QsNative.Bluetooth`)

Both `Status()`, `ConnectedDevices()` (filtered to `connected == true`), and `BluetoothUpdated(s)` emit `BluetoothStatusPayload`:

```json
{
  "ok": true,
  "enabled": true,
  "connected": true,
  "connected_count": 2,
  "active_device": "Arctis Nova 7X",
  "devices": [
    {
      "address": "XX:XX:XX:XX:8E:58",
      "name": "Arctis Nova 7X",
      "connected": true,
      "active": true,
      "battery_pct": 80,
      "kind": "audio",
      "transport": "DUAL",
      "profiles": ["A2DP", "HFP"]
    }
  ]
}
```

- `devices` is always a JSON array (never `null`), sorted with active connected devices first, then other connected devices, then remaining bonded devices.
- `battery_pct` is omitted when unknown (distinguishing unknown from `0`).
- `kind` is one of `"audio"`, `"keyboard"`, `"mouse"`, `"input"`, `"phone"`, `"wearable"`, `"computer"`, `"other"`.

---

## 3. Implemented Packages & Deployment

All interfaces above are implemented under `internal/`:
- **D-Bus & CLI (`internal/bus/`, `internal/types/`, `internal/cmdutil/`):** Session-bus server with `introspect.Node`, signal streaming (`Client.Subscribe`), and shared command helpers with unit tests.
- **System & Weather (`internal/procstats/`, `internal/sysdiag/`, `internal/weather/`):** `/proc/<pid>/stat` + `/proc/meminfo` snapshots, periodic `SysDiagUpdated` emitter, and Open-Meteo HTTP + disk cache fallback.
- **Persistent `rish` & Android Bridges (`internal/rish/`, `internal/androidstatus/`, `internal/wifi/`, `internal/notifications/`):** Single persistent `rish` child-process actor (`Pipe.Exec` with sentinel framing + restart-on-EOF) serving MediaSession, Focus/DND, Calendar, Android probe, Wi-Fi, and Notifications (with 15s TTL cache + background refresh).
- **Compositors & Input (`internal/wlworkspaces/`, `internal/x11/`, `internal/ui/`):** Native Hyprland `.socket.sock`/`.socket2.sock`, Sway IPC, `ext_workspace_manager_v1`, X11 cursor/submenu watchers, and UI drawer action triggers.
- **Audio & Shell Controls (`internal/audio/`, `internal/brightness/`, `internal/bluetooth/`, `internal/clipboard/`, `internal/power/`):** Event-driven PulseAudio watcher (`AudioUpdated`), brightness, Bluetooth status/toggle, clipboard history, and power actions.
- **Deployment & CI:** Cross-compiled for `GOOS=android GOARCH=arm64` (stripped `~9.0 MB` binary) via `.github/workflows/build-qs-native-go.yml` and deployed by `configure_lib/gui.py` for `hypr-android`, `start-wayland.sh`, and `start-x11.sh`.

---

## 4. Quick Commands

```sh
# Build the scaffold
go build ./...

# Run unit tests
go test ./...

# Start the daemon on the session bus
go run ./cmd/qs-native daemon

# Introspect or call via gdbus / CLI client
gdbus call --session -d org.termux.QsNative -o /org/termux/QsNative -m org.termux.QsNative.System.CpuSnapshot
go run ./cmd/qs-native cpu
```
