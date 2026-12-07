# GUI Performance Architecture & Backlog for Agents

> Target environment: Termux ARM64 on Android 16 (Mali-G68 MC5, PanVK + Zink, `2560×1600`, `QT_QUICK_BACKEND=software` Quickshell).
>
> **Active Architecture:** See [docs/ARCHITECTURE.md](../ARCHITECTURE.md) for the default `--native-egl` (`Termux:GUI` + isolated Android vendor `libEGL.so` + zero-copy `AHardwareBuffer` + `EGL_ANDROID_native_fence_sync`) stack, env vars, and verification tools.

## 1. High-Return Optimizations Already Implemented (Do Not Regress)

| Layer | Implemented Fix | Why It Matters |
| --- | --- | --- |
| **Compositor (`--native-egl`)** | Isolated Android vendor EGL (`~/.local/lib/android-egl/` -> `/system/lib64/lib{EGL,GLESv2}.so`) + zero-copy `AHardwareBuffer` (`TGUI_HARDWARE_BUFFER_CPU_NEVER` + `EGLImageKHR` + `EGL_ANDROID_native_fence_sync`) (`0008-android-native-egl-ahb.patch`, `0002-android-native-egl-ahb.patch`) | Eliminates `GLES2 -> Zink -> PanVK` translation and `glReadPixels` CPU readback completely on `Termux:GUI`, presenting directly to `HardwareBufferSurfaceView` -> `SurfaceFlinger` while keeping child Wayland clients isolated on Termux Mesa/software. |
| **SceneFX & `wlroots` (`--x11` fallback)** | Damage-clipped `glReadPixels` + **`GL_PACK_ROW_LENGTH_NV` (`0x0D02`) direct-SHM readback** (`0001-fx-renderer-data-ptr-zink.patch`, `0007-gles2-data-ptr-zink.patch`) | Partial-screen updates (such as the `844×1512` left drawer) write directly into `wlr_shm_buffer` without `malloc`/`mmap`/`munmap` (`5.1 MB` Scudo page-fault storm eliminated) or per-row `memcpy`. Uses a persistent `readback_scratch` fallback on GLES2-only drivers. |
| **SceneFX** | Lazy offscreen blur FBOs (`scenefx/types/scene/wlr_scene.c`) & effects stripped to `corner_radius 24` in `dotfiles/wayland/swayfx/config` | Avoids `2560×1600` multi-pass Kawase blur FBO allocations and fragment passes while keeping rounded corners GPU-accelerated. |
| **Quickshell Drawers** | `Theme.colPopupBase = "#1e1e2e"` (opaque) + `layer.enabled: true` (`QSGSoftwareLayer`) on `drawerBg`, `notifsBg`, `menuCard` | Avoids per-pixel alpha-blending of `1.27M` pixels in CPU software, allows SwayFX to occlusion-cull windows behind open drawers, and caches the drawer tree into a single `QImage` blit during slides. |
| **Quickshell Popups** | `900 ms` idle `asynchronous: true` `Loader` pre-warm + persistent `Region`-masked `PanelWindow`s (`dismissBackdrop`, `widgetsPopup`, `notifsPopup`) | Eliminates the cold first-open instantiation freeze, Wayland `configure` tear-down/re-creation hitches, and full-screen `16.4 MB` backdrop spikes mid-animation. `dismissBackdrop` only covers `left: 140, top: 76` and excludes `844px` over open drawers. |
| **Quickshell IPC & Probes** | Zero-fork inline JSON parsing in `swaySub` (`handleSwayEvent`) + `2.2s` background `startupWarmTimer` + persistent `RootProbe` (`qs-native cpu`/`sys-diag`) | Prevents `swaymsg -t get_tree` / `get_workspaces` process storms on every window title change (`nvim`, `foot`, Firefox) and zero-forks kernel CPU/GPU/battery reads via `su` when rooted. |
| **Quickshell Helpers** | Rust helper binary `~/.local/bin/qs-native-rs` (`daemons/qs-native-rs`, `513 KB` LTO binary; Python fallback wrapper when `cargo` is absent) | Replaces `python3` spawns for `android-status`, `wifi`, `notifications`, and `weather` with `<2 ms` native startup and 1:1 JSON parity. |
| **Root Scheduler & GPU DVFS** | `apply_root_boost()` / `restore_root_boost()` in `dotfiles/wayland/start-wayland.sh` (`top-app` cgroups, `cpu4–7` big cores `0xf0`, `SCHED_FIFO` + `RESET_ON_FORK` prio `1` on compositor/Termux:X11, `nice -10`, `sched_util_min = 160`, `oom_score_adj -500`, Mali `highspeed_load = 55` & `polling_speed = 16 ms` restored on exit) | Prevents LITTLE-core scheduling, Android background preemption, and Mali idle-to-burst DVFS ramp lag without raising idle clocks. |

---

## 2. Lesser / Diminishing-Return Bottlenecks (Backlog)

These items are **verified bottlenecks** with smaller per-frame impact than the items above, queued here so future agents know what remains worth tackling next—and what **not** to waste time on.

### B1. Fold One-Shot `rish` / `termux-api` Helper Calls into Persistent Pipe (`~750–900 ms` Android IPC latency)
- **Where:** `daemons/qs-native-rs/src/{android_status,wifi,notifications}.rs` and `daemons/native/qs_native.c` (`RootProbe` / `RishPipe`).
- **Issue:** Python startup is now eliminated via `qs-native-rs`, so remaining wall latency (`~770–1140 ms`) on `android-status`, `wifi`, and `notifications` is Android `termux-api` / one-shot `rish` (`app_process` JVM) IPC latency rather than CPU burn.
- **Action:** Once `media-stream` is ported to `qs-native-rs` (or via a persistent `su`/`RishPipe` daemon), route `dumpsys wifi` / `dumpsys notification` / `shizuku_server` checks over the persistent pipe (`<5 ms` wall latency, zero per-call JVM startup).

### B2. Event-Driven PulseAudio Watcher Without Extra `pactl` Forks
- **Where:** `dotfiles/quickshell/wayland.qml` & `dotfiles/quickshell/shell.qml` (`audioPollProc` / `pactlSubProc`).
- **Issue:** Every sink event from `pactl subscribe` (and every `+`/`-`/Mute dock tap) runs `sh -c "pactl get-sink-volume ...; pactl get-sink-mute ..."` (spawning 3 short-lived processes).
- **Action:** Add a `qs-native audio-stream` subcommand using `libpulse` (`pa_mainloop` + `pa_context_subscribe_cb` + `pa_context_get_sink_info_by_name`) or a single persistent `pactl` wrapper outputting one JSON line per change.

### B3. Multi-Rect Damage Readback in `scenefx` & `wlroots`
- **Where:** `patches/scenefx/0001-fx-renderer-data-ptr-zink.patch` (`fx_pass.c`) and `patches/wlroots/0007-gles2-data-ptr-zink.patch` (`pass.c`).
- **Issue:** `pass_mark_dirty()` tracks a single axis-aligned bounding box (`dirty_x1..dirty_x2`, `dirty_y1..dirty_y2`). If two small regions update in the same frame at opposite corners (e.g., top-right clock tick in topbar + left dock workspace indicator), the bounding box expands to nearly `2560×1600` (`16.4 MB` `glReadPixels`).
- **Action:** Replace the single bbox with a small fixed array of up to `4–8` disjoint rects (using `pixman_region32_t` if `#rects <= 8`, falling back to extents if `> 8`) and issue `glReadPixels` with `GL_PACK_ROW_LENGTH_NV` per rect.

### B4. Minor QML Layout & Compositor Shader Trims
- **Hidden measure tree (`AndroidStatusCard.qml` lines 18–32):** `androidBaseMeasure` maintains an invisible `Column` + `RowLayout` only to compute `baseHeight`. Replace with a direct arithmetic binding to remove ~5 redundant QML item allocations and layout passes.
- **Calendar cell `MouseArea` count (`CalendarCard.qml`):** 42 day cells each allocate a `Rectangle` + `Text` + `MouseArea` + indicator dot. Switching to a single grid `TapHandler`/`MouseArea` with `(x / cellW, y / cellH)` hit-testing trims ~41 QML `MouseArea` objects.
- **Unconditional `corner_radius 24` shader (`dotfiles/wayland/swayfx/config`):** If single-window workspaces without gaps are ever used, switching `smart_corner_radius` from `disable` to `enable` lets SceneFX skip the rounded-corner fragment shader on fullscreen-single windows. (With `gaps inner 12`, tiled windows still show rounded corners.)

---

## 3. Architectural Boundaries (Known Dead Ends — Do Not Re-Try)

- **Do NOT expose `~/.local/lib/android-egl` to Wayland clients:** Android's `/system/lib64/libEGL.so` lacks `libwayland-egl.so` and `EGL_KHR_platform_wayland`. `LD_LIBRARY_PATH` pointing at `android-egl` must remain strictly scoped to the `swayfx` compositor process and restored before `main()` (via `SWAYFX_ORIG_LD_LIBRARY_PATH` in `tgui_fix.c` and `wlroots/render/egl.c`).
- **Do NOT disable `WLR_GLES2_NO_DMABUF=1` on Mali PanVK:** Android/Termux lacks a `/dev/dri/renderD128` DRM node (`PanVK` wraps Android `AHardwareBuffer`), so `eglDupNativeFenceFDANDROID` fails (`errno` / crash) when exporting DMA-BUFs across Zink→wlroots.
- **Do NOT move PanVK to "kernel space":** Vulkan drivers (`PanVK` / `turnip` / `radv`) are inherently userspace ICDs on top of kernel DRM (`panthor` / ARM `mali_kbase`). Only the kernel GPU scheduler lives in kernel space.
- **Do NOT run Quickshell with Zink / VirGL (`QT_QUICK_BACKEND=rhi`):** `QT_QUICK_BACKEND=software` (with `QSGSoftwareLayer` caching on sliding drawers) starts faster (`~0.35s` Quickshell vs `~1.8s`+), uses far less RAM, and avoids spinning up a second LLVM/Zink Vulkan context inside the shell.
- **Always copy-not-symlink & deploy via `configure.py`:** Never hand-edit `~/.config/`, `~/.local/bin/qs-native`, or `~/start-wayland.sh` without editing `termux_reinstall/` first and running `python3 configure.py --wayland --x11`.
