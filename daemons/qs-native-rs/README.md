# `qs-native` (Rust Rewrite Scaffold)

Incremental Rust rewrite of [`daemons/native/qs_native.c`](../native/qs_native.c), cross-compiled for Termux (`aarch64-linux-android`) via GitHub Actions.

## Commands

```sh
# Run unit tests & lints locally (Windows, Linux, or Termux)
cargo test
cargo clippy --all-targets -- -D warnings

# Try the working `cpu` subcommand
cargo run -- cpu
```

## Porting Roadmap

1. **`cpu`** (`src/proc_stats.rs`) — Done. Reference implementation + unit tests.
2. **`sys-diag`** (`src/sys_diag.rs`) — Reuse `proc_stats` and spawn `termux-battery-status` + `termux-wifi-connectioninfo`.
3. **`media-status` / `focus-*` / `calendar` / `media-stream`** (`src/rish.rs`) — Parsers + unit tests are scaffolded; wire up persistent `rish` child process + stdin reader thread.
4. **`wl-workspaces`** (`src/wl_workspaces.rs`) — Connect to `$XDG_RUNTIME_DIR/$WAYLAND_DISPLAY` over `UnixStream` and bind `ext_workspace_manager_v1`.
5. **`hide-cursor` & `submenu-watch`** (`src/x11.rs`) — Uncomment `x11rb` in `Cargo.toml` and connect via `termux_x11_socket_path()` (`$TMPDIR/.X11-unix/X<num>`).
6. **`android-status`** (`src/android_status.rs`) — Done. Parallel Termux:API (`termux-battery-status`) and Shizuku (`rish` / `adbd`) probe + `open-shizuku` / `dev-settings` launchers + unit tests.
7. **`wifi`** (`src/wifi.rs`) — Done. Wi-Fi status, scan (`rish` + `termux-wifi-scaninfo` fallback), toggle, open-network connect, and settings launcher + unit tests.
8. **`notifications`** (`src/notifications.rs`) — Done. Android notification list (`termux-notification-list` + `rish` `dumpsys` fallback), snooze, and app launcher + unit tests.
9. **`weather`** (`src/weather.rs`) — Done. Open-Meteo current + 3-day forecast via `curl`, config precedence, and cache fallback + unit tests.

## CI Cross-Compilation

`.github/workflows/build-qs-native.yml` runs `rustfmt`, `clippy`, and `cargo test`, then cross-compiles `qs-native-aarch64-android` using the runner's Android NDK (`aarch64-linux-android24-clang`).

- Every push/PR touching `daemons/qs-native-rs/` uploads `qs-native-aarch64-android` as a workflow artifact.
- Creating a GitHub Release automatically builds and attaches `qs-native-aarch64-android` to the release.
