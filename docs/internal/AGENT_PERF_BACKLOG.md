# GUI Performance Architecture & Backlog for Agents

> Target environment: Termux ARM64 on Android 16 (Mali-G68 MC5, `2560×1600`, `QT_QUICK_BACKEND=software` Quickshell).
>
> **Active Architectures:** Primary daily-driver stack is **`hypr-android`** ([`daz-9/hyprland-android-native`](https://github.com/daz-9/hyprland-android-native), direct `ANativeWindow` + Android vendor Mali-G68 EGL, 90 Hz / 60 Hz). See [docs/ARCHITECTURE.md](../ARCHITECTURE.md) for the **`swayfx --native-egl`** (`Termux:GUI` + zero-copy `AHardwareBuffer`) stack.

## 1. High-Return Optimizations Already Implemented (Do Not Regress)

| Layer | Implemented Fix | Why It Matters |
| --- | --- | --- |
| **Compositor (`hypr-android`) & Quickshell** | Direct `ANativeWindow` + on-demand VSync (`eglSwapInterval(1)`, 90 Hz / 60 Hz) + consolidated 3-`PanelWindow` `hyprland.qml` (`HyprlandFocusGrab` `844×1524` overlay, native `Quickshell.Hyprland` IPC) in `daz-9/termux-dotfiles` | Eliminates Termux:GUI socket hop and idle compositing, cuts Quickshell RSS from `148 → 74.7 MB` and jank `>33.3ms` from `5–8 → 0–1`, and removes `hyprctl dispatch` fork overhead. |
| **Compositor (`swayfx --native-egl`)** | Isolated Android vendor EGL (`~/.local/lib/android-egl/` -> `/system/lib64/lib{EGL,GLESv2}.so`) + zero-copy `AHardwareBuffer` (`TGUI_HARDWARE_BUFFER_CPU_NEVER` + `EGLImageKHR` + `EGL_ANDROID_native_fence_sync`) (`0008-android-native-egl-ahb.patch`, `0002-android-native-egl-ahb.patch`) | Eliminates `GLES2 -> Zink -> PanVK` translation and `glReadPixels` CPU readback completely on `Termux:GUI`, presenting directly to `HardwareBufferSurfaceView` -> `SurfaceFlinger` while keeping child Wayland clients isolated on Termux Mesa/software. |
| **SceneFX & `wlroots` (`--x11` fallback)** | Damage-clipped `glReadPixels` + **`GL_PACK_ROW_LENGTH_NV` (`0x0D02`) direct-SHM readback** (`0001-fx-renderer-data-ptr-zink.patch`, `0007-gles2-data-ptr-zink.patch`) | Partial-screen updates (such as the `844×1512` left drawer) write directly into `wlr_shm_buffer` without `malloc`/`mmap`/`munmap` (`5.1 MB` Scudo page-fault storm eliminated) or per-row `memcpy`. Uses a persistent `readback_scratch` fallback on GLES2-only drivers. |
| **SceneFX** | Lazy offscreen blur FBOs (`scenefx/types/scene/wlr_scene.c`) & effects stripped to `corner_radius 24` in `termux-dotfiles/wayland/swayfx/config` | Avoids `2560×1600` multi-pass Kawase blur FBO allocations and fragment passes while keeping rounded corners GPU-accelerated. |
| **Quickshell Drawers** | `Theme.colPopupBase = "#1e1e2e"` (opaque) + `layer.enabled: true` (`QSGSoftwareLayer`) on `drawerBg`, `notifsBg`, `menuCard` | Avoids per-pixel alpha-blending of `1.27M` pixels in CPU software, allows compositor occlusion culling behind open drawers, and caches the drawer tree into a single `QImage` blit during slides. |
| **Quickshell Popups** | `900 ms` idle `asynchronous: true` `Loader` pre-warm + persistent `Region`-masked `PanelWindow`s (`dismissBackdrop`, `widgetsPopup`, `notifsPopup`) | Eliminates the cold first-open instantiation freeze, Wayland `configure` tear-down/re-creation hitches, and full-screen `16.4 MB` backdrop spikes mid-animation. `dismissBackdrop` only covers `left: 140, top: 76` and excludes `844px` over open drawers. |
| **Quickshell IPC & Probes** | Zero-fork inline JSON parsing in `swaySub` (`handleSwayEvent`) + `2.2s` background `startupWarmTimer` + persistent `RootProbe` (`qs-native cpu`/`sys-diag`) | Prevents `swaymsg -t get_tree` / `get_workspaces` process storms on every window title change (`nvim`, `foot`, Firefox) and zero-forks kernel CPU/GPU/battery reads via `su` when rooted. |
| **Quickshell Daemon (`qs-native-go`)** | Singular Go D-Bus daemon `~/.local/bin/qs-native-go` (`daemons/qs-native-go`, `org.termux.QsNative`, stripped `9.0 MB` binary) with persistent `rish.Pipe`, event-driven PulseAudio (`AudioUpdated`), and 15s TTL notifications cache | Replaces the removed `qs-native-rs` prototype and Python spawns, eliminating per-call `~800 ms` `rish` JVM startup (resolving B1) and per-event `pactl` fork storms (resolving B2). |
| **Root Scheduler & GPU DVFS** | `apply_root_boost()` / `restore_root_boost()` in `termux-dotfiles/wayland/start-wayland.sh` (`top-app` cgroups, `cpu4–7` big cores `0xf0`, `SCHED_FIFO` + `RESET_ON_FORK` prio `1` on compositor/Termux:X11, `nice -10`, `sched_util_min = 160`, `oom_score_adj -500`, Mali `highspeed_load = 55` & `polling_speed = 16 ms` restored on exit) | Prevents LITTLE-core scheduling, Android background preemption, and Mali idle-to-burst DVFS ramp lag without raising idle clocks. |

---

## 2. Lesser / Diminishing-Return Bottlenecks (Backlog)

These items are **verified bottlenecks** with smaller per-frame impact than the items above, queued here so future agents know what remains worth tackling next—and what **not** to waste time on.

### B1. [Resolved via `qs-native-go`] Fold One-Shot `rish` / `termux-api` Helper Calls into Persistent Pipe
- **Status:** Completed in `daemons/qs-native-go/internal/rish` (`rish.Pipe` persistent actor serving `MediaStatus`, `FocusStatus`, `Calendar`, `Android.Probe`, `Wifi.*`, and `Notifications.*` over `org.termux.QsNative`).

### B2. [Resolved via `qs-native-go`] Event-Driven PulseAudio Watcher Without Extra `pactl` Forks
- **Status:** Completed in `daemons/qs-native-go/internal/audio` (`AudioUpdated` D-Bus signal + `SetVolume`/`AdjustVolume`/`ToggleMute`).

### B3. Multi-Rect Damage Readback in `scenefx` & `wlroots` *(Legacy `--x11` Zink fallback only)*
- **Where:** `patches/scenefx/0001-fx-renderer-data-ptr-zink.patch` (`fx_pass.c`) and `patches/wlroots/0007-gles2-data-ptr-zink.patch` (`pass.c`).
- **Issue:** `pass_mark_dirty()` tracks a single axis-aligned bounding box (`dirty_x1..dirty_x2`, `dirty_y1..dirty_y2`). If two small regions update in the same frame at opposite corners (e.g., top-right clock tick in topbar + left dock workspace indicator), the bounding box expands to nearly `2560×1600` (`16.4 MB` `glReadPixels`).
- **Action:** Replace the single bbox with a small fixed array of up to `4–8` disjoint rects (using `pixman_region32_t` if `#rects <= 8`, falling back to extents if `> 8`) and issue `glReadPixels` with `GL_PACK_ROW_LENGTH_NV` per rect.

### B4. Minor QML Layout & Compositor Shader Trims
- **Hidden measure tree (`termux-dotfiles/quickshell/components/AndroidStatusCard.qml` lines 18–32):** `androidBaseMeasure` maintains an invisible `Column` + `RowLayout` only to compute `baseHeight`. Replace with a direct arithmetic binding to remove ~5 redundant QML item allocations and layout passes.
- **Calendar cell `MouseArea` count (`termux-dotfiles/quickshell/components/CalendarCard.qml`):** 42 day cells each allocate a `Rectangle` + `Text` + `MouseArea` + indicator dot. Switching to a single grid `TapHandler`/`MouseArea` with `(x / cellW, y / cellH)` hit-testing trims ~41 QML `MouseArea` objects.
- **Unconditional `corner_radius 24` shader (`termux-dotfiles/wayland/swayfx/config`):** If single-window workspaces without gaps are ever used, switching `smart_corner_radius` from `disable` to `enable` lets SceneFX skip the rounded-corner fragment shader on fullscreen-single windows. (With `gaps inner 12`, tiled windows still show rounded corners.)

---

## 3. Architectural Boundaries (Known Dead Ends — Do Not Re-Try)

- **Do NOT expose `~/.local/lib/android-egl` to Wayland clients:** Android's `/system/lib64/libEGL.so` lacks `libwayland-egl.so` and `EGL_KHR_platform_wayland`. `LD_LIBRARY_PATH` pointing at `android-egl` must remain strictly scoped to the `swayfx` compositor process and restored before `main()` (via `SWAYFX_ORIG_LD_LIBRARY_PATH` in `tgui_fix.c` and `wlroots/render/egl.c`).
- **Do NOT disable `WLR_GLES2_NO_DMABUF=1` on Mali PanVK:** Android/Termux lacks a `/dev/dri/renderD128` DRM node (`PanVK` wraps Android `AHardwareBuffer`), so `eglDupNativeFenceFDANDROID` fails (`errno` / crash) when exporting DMA-BUFs across Zink→wlroots.
- **Do NOT move PanVK to "kernel space":** Vulkan drivers (`PanVK` / `turnip` / `radv`) are inherently userspace ICDs on top of kernel DRM (`panthor` / ARM `mali_kbase`). Only the kernel GPU scheduler lives in kernel space.
- **Do NOT run Quickshell with Zink / VirGL (`QT_QUICK_BACKEND=rhi`):** `QT_QUICK_BACKEND=software` (with `QSGSoftwareLayer` caching on sliding drawers) starts faster (`~0.35s` Quickshell vs `~1.8s`+), uses far less RAM, and avoids spinning up a second LLVM/Zink Vulkan context inside the shell.
- **Always copy-not-symlink & deploy via `configure.py`:** Never hand-edit `~/.config/`, `~/.local/bin/qs-native*`, or `~/start-wayland.sh` without editing `~/projects/termux-dotfiles` or `~/projects/termux_reinstall` first and running `python3 configure.py --hyprland` (and/or `--wayland`, `--x11`).
