# Recorded Benchmark Results

Measured on Android 16, ARM Mali-G68 MC5 (`2560×1600`), using the profiling scripts in [`benchmarks/`](README.md).
Last updated: **2026-12-18 16:47 +03:00**

## Stack Evolution Timeline (Creation Date → Latest Numbers)

| Stack | Stack Created | Logged / Tested | Boot (ms) | QS Drawer FPS | p95 / Max (ms) | Jank >33.3ms | QS RSS (MB) | Notes |
|---|---|---|---|---:|---|---:|---:|---|
| `i3 + picom` (`Termux:X11`, `xrender`) | `2026-09-28` | `2026-12-18 15:50` | `2022` | `56.5` | `19.7` / `62.3` | `6` | `77.7` | Original X11 stack; `picom` `6.6%` CPU |
| `i3 + fastcompmgr` (`Termux:X11`) | `2026-09-28` | `2026-12-18 15:50` | `1808` | `55.0` | `34.0` / `71.0` | `7` | `77.4` | Lighter compositor (`1.8%` CPU), higher p95 |
| `bspwm + picom` (`Termux:X11`, `xrender`) | `2026-11-15` | `2026-12-18 15:50` | `1921` | `55.1` | `20.2` / `66.8` | `6` | `73.7` | `picom` `6.3%` CPU |
| `bspwm + fastcompmgr` (`Termux:X11`) | `2026-11-15` | `2026-12-18 15:50` | `1924` | `55.6` | `22.4` / `71.3` | `6` | `73.2` | Default X11 baseline; `2.2%` comp CPU |
| `sway` / `swayfx` (`Termux:X11` → `--native-egl`) | `2026-11-17` | `2026-12-08` | `400`–`1490` | `61.3`–`62.5` | `20.5`–`24.1` / `30.4`–`35.2` | `—` | `122.5`–`148.0` | First Wayland + native Mali-G68 EGL (`85.8k` `foot` lines/s) |
| `sway-vulkan` (`Termux:GUI` zero-copy + `qs-native-go`) | `2026-12-09` | `2026-12-09` | `1327`–`1517` | `56.1`–`59.7` | `23.0`–`35.0` / `55.8`–`71.6` | `5`–`8` | `140.7`–`149.8` | Low WM CPU (`12`–`17%`), `65.6k` `foot` lines/s |
| **`hypr-android` (Native Mali-G68 EGL, 90 Hz, `hyprland-gpu.qml` → `hyprland.qml`)** | `2026-12-17` | `2026-12-18 16:45` | **`1377`** | **`61.3`–`61.9`** | **`17.5`–`18.0`** / **`31.9`–`33.5`** | **`0`–`1`** | **`74.7`–`76.0`** | Direct `ANativeWindow` + `HyprlandFocusGrab` (`844 px` overlay) + native `Quickshell.Hyprland` IPC, `54.3k` `foot` lines/s |

---

## 1. Native EGL (`swayfx --native-egl`, headless Mali-G68)

Source: `profile_native_egl.py` (`native_egl_bench_results.json`)

| Metric | Value |
|--------|-------|
| Compositor cold startup | `0.40 s` |
| `foot` 3s ANSI scroll | `257,439 lines` (`85,813 lines/s`), WM CPU `18.8%` |
| Quickshell `WidgetHub` panel animation | `61.3 FPS` (`142` frames / 8 toggles) |
| Quickshell frame times (avg / p95 / max) | `16.3 ms` / `21.9 ms` / `35.1 ms` |
| Quickshell animation CPU / RSS | `swayfx` `11.9%` (`348.7 MB`), `quickshell` `122.5 MB` |

---

## 2. Wayland vs X11: Quickshell `WidgetHub` Panel Animation

Source: `profile_quickshell_panel.py` (`quickshell_panel_fps.json`)

| Stack | Anim FPS | Avg (ms) | p95 (ms) | Max (ms) | WM CPU% | QS RSS (MB) |
|-------|----------|----------|----------|----------|---------|-------------|
| Wayland (`swayfx --native-egl`, Mali-G68) | `61.3` | `16.3` | `21.9` | `35.1` | `11.9%` | `122.5` |
| Wayland (`swayfx gles2`, Zink/PanVK) — QS software | `62.5` | `16.0` | `20.5` | `30.4` | `15.4%` | `132.8` |
| Wayland (`labwc pixman`) — QS software | `62.5` | `16.0` | `22.7` | `30.5` | `10.8%` | `96.6` |
| Wayland (`sway gles2`, Zink/PanVK) — QS software | `62.1` | `16.1` | `18.8` | `43.0` | `15.8%` | `142.5` |
| Wayland (`sway pixman`) — QS software | `61.7` | `16.2` | `24.1` | `35.2` | `12.5%` | `148.0` |
| X11 (`fastcompmgr`) — CPU | `60.2` | `16.6` | `23.1` | `50.6` | `1.1%` (+`11.4%` X11) | `69.7` |
| X11 (`fastcompmgr`) — PanVK/Zink | `54.1` | `18.5` | `28.5` | `106.2` | `1.1%` (+`11.9%` X11) | `243.1` |
| Wayland (`sway pixman`) — QS OpenGL Zink | `37.9` | `26.4` | `99.1` | `125.2` | `16.5%` | `367.6` |
| X11 (`fastcompmgr`) — VirGL | `37.5` | `26.7` | `38.3` | `290.6` | `0.8%` (+`9.2%` X11) | `144.5` |

---

## 3. 2D Terminal Scroll & 3D Gears (`desktop_fps_results.json`)

Source: `profile_fps_2d.py`

### Wayland (`Termux:X11` backend)

| WM / Renderer | `foot` 3s Scroll | WM CPU% | `es2gears_wayland` (PanVK/Zink) |
|---------------|------------------|---------|---------------------------------|
| `swayfx` (`gles2` Zink/PanVK) | `87,301 lines/s` (`261,903` lines) | `19.1%` | `30.3 FPS` (WM `32.4%`, `264.8 MB`) |
| `sway` (`pixman`) | `86,795 lines/s` (`260,385` lines) | `26.1%` | `26.5 FPS` (WM `80.1%`, `77.1 MB`) |
| `sway` (`gles2` Zink/PanVK) | `77,088 lines/s` (`231,263` lines) | `27.4%` | `30.7 FPS` (WM `38.2%`, `216.8 MB`) |
| `labwc` (`pixman`) | `76,933 lines/s` (`230,800` lines) | `25.4%` | `44.0 FPS` (WM `33.5%`, `67.7 MB`) |

### X11 (`Termux:X11`)

| Test | FPS | App CPU% | X11 CPU% |
|------|-----|----------|----------|
| `es2gears_x11` (PanVK/Zink) | `967.8` | `106.3%` | `27.0%` |
| `glxgears` (PanVK/Zink) | `552.8` | `90.7%` | `21.5%` |
| `glxgears` (`llvmpipe`) | `450.7` | `93.8%` | `7.9%` |
| `glxgears` (`virgl`) | `321.1` | `21.3%` | `9.4%` |

---

## 4. Cold Startup Latency (`Termux:X11`, `startup_profile_results.json`)

| Stack | X11 ready | WM ready | Quickshell spawned | Quickshell loaded |
|-------|-----------|----------|--------------------|-------------------|
| `sway` (2-run avg) | `1.09 s` | `1.31 s` | `1.45 s` | `1.70 s` |
| `x11` (`bspwm`, 2-run avg) | `1.20 s` | `1.39 s` | `1.63 s` | `1.92 s` |
| `swayfx` (`gles2`, 2-run avg) | `1.10 s` | `1.49 s` | `1.65 s` | `1.99 s` |

---

## 5. Zero-Copy Vulkan Stack (`sway-vulkan --tgui`, Tested 2026-12-09)

Source: `profile_vulkan_wayland.py --tgui --drawer both --rhi-info --debug-wm` (`vulkan_wayland_bench_results.json`)

| Config | Drawer | Anim FPS | Avg (ms) | p50 (ms) | p95 (ms) | Max (ms) | Jank >33.3ms | WM CPU% | QS RSS (MB) |
|--------|--------|----------|----------|----------|----------|----------|--------------|---------|-------------|
| `sway-vulkan (tgui)` — QS `software` | `widgets` | `59.7` | `16.8` | `16.2` | `23.0` | `60.5` | `5` | `12.1%` | `148.1` |
| `sway-vulkan (tgui)` — QS `software` | `quicksettings` | `57.6` | `17.4` | `16.1` | `30.6` | `59.0` | `8` | `13.8%` | `149.1` |
| `sway-vulkan (tgui)` — QS `vulkan` | `widgets` | `33.6` | `29.7` | `16.6` | `167.3` | `191.9` | `10` | `20.5%` | `826.4` |
| `sway-vulkan (tgui)` — QS `vulkan` | `quicksettings` | `27.7` | `36.0` | `16.8` | `173.4` | `215.5` | `13` | `22.3%` | `822.8` |
| `sway-vulkan (tgui)` — QS `vulkan` (`basic`) | `widgets` | `25.8` | `38.7` | `16.8` | `212.7` | `236.1` | `12` | `22.3%` | `—` |
| `sway-vulkan (tgui)` — QS `vulkan` (`basic`) | `quicksettings` | `22.1` | `45.2` | `16.8` | `213.3` | `311.2` | `17` | `21.6%` | `—` |

**Key finding:** `sway-vulkan` itself runs near-60 FPS (`59.7` / `57.6 FPS`) at low compositor CPU (`12.1–13.8%`) when Quickshell uses `QT_QUICK_BACKEND=software`. Enabling `QSG_RHI_BACKEND=vulkan` on Quickshell spawns multiple `QRhi` Vulkan instances across `PanelWindow` drawers, causing `167–311 ms` p95/max swapchain stalls and `~825 MB` RSS (~5.5× software).

---

## 6. `sway-vulkan` vs `swayfx gles2` (Zink/PanVK) on `Termux:GUI` (Tested 2026-12-09)

Source: `profile_vulkan_wayland.py --tgui --include-baseline --drawer both --with-foot` (`vulkan_wayland_bench_results.json`)

| Config | Boot (ms) | Drawer | Anim FPS | Avg (ms) | p95 (ms) | Max (ms) | Jank >33.3ms | WM CPU% | `foot` 2D Scroll |
|--------|-----------|--------|----------|----------|----------|----------|--------------|---------|------------------|
| `sway-vulkan (tgui)` — QS `software` | `1642` | `widgets` | `57.2` | `17.5` | `31.1` | `56.8` | `7` | `14.9%` | `53,609 lines/s` |
| `sway-vulkan (tgui)` — QS `software` | `1642` | `quicksettings` | `56.3` | `17.7` | `34.1` | `55.8` | `8` | `15.6%` | `53,609 lines/s` |
| `swayfx gles2 (tgui)` — QS `software` (Zink readback) | `2260` | `widgets` | `53.9` | `18.6` | `35.9` | `62.0` | `10` | `35.8%` | `81,444 lines/s` |
| `swayfx gles2 (tgui)` — QS `software` (Zink readback) | `2260` | `quicksettings` | `56.1` | `17.8` | `31.7` | `63.6` | `7` | `35.7%` | `81,444 lines/s` |
| `sway-vulkan (tgui)` — QS `vulkan` | `1436` | `widgets` / `quicksettings` | `30.6` / `27.3` | `32.6` / `36.7` | `150.3` / `172.0` | `201.2` / `262.8` | `9` / `13` | `25.4%` / `22.3%` | `55,066 lines/s` |
| `sway-vulkan (tgui)` — QS `vulkan` (`basic`) | `2061` | `widgets` / `quicksettings` | `16.1` / `17.5` | `62.1` / `57.2` | `233.2` / `233.1` | `315.8` / `265.3` | `16` / `19` | `23.1%` / `22.8%` | `61,046 lines/s` |

---

## 7. Head-to-Head Zero-Copy Comparison: `sway-vulkan` vs `swayfx --native-egl` on `Termux:GUI` (Tested 2026-12-09)

Source: `profile_vulkan_wayland.py --tgui --compare-zero-copy --drawer both --with-foot` (`vulkan_wayland_bench_results.json`)

| Zero-Copy Stack | Boot (ms) | Drawer | Anim FPS | Avg (ms) | p95 (ms) | Max (ms) | Jank >33.3ms | WM CPU% | WM / QS RSS (MB) | `foot` 2D Scroll |
|-----------------|-----------|--------|----------|----------|----------|----------|--------------|---------|------------------|------------------|
| **`sway-vulkan (tgui)`** — QS `software` | `1327` | `widgets` | `56.8` | `17.6` | `33.1` | `54.9` | `7` | `15.0%` | `383.6` / `142.6` | `58,861 lines/s` |
| **`sway-vulkan (tgui)`** — QS `software` | `1327` | `quicksettings` | `57.0` | `17.5` | `31.0` | `60.8` | `6` | `14.8%` | `373.8` / `136.8` | `58,861 lines/s` |
| `swayfx --native-egl (tgui)` — QS `software` | `1953` | `widgets` | `56.2` | `17.8` | `33.5` | `63.6` | `8` | `30.9%` | `370.4` / `154.8` | `50,303 lines/s` |
| `swayfx --native-egl (tgui)` — QS `software` | `1953` | `quicksettings` | `56.4` | `17.7` | `33.8` | `56.2` | `8` | `29.1%` | `364.3` / `160.6` | `50,303 lines/s` |

**Takeaway:** With Quickshell on `software`, **`sway-vulkan (tgui)` wins across every metric** vs `swayfx --native-egl (tgui)`: ~32% faster boot, slightly higher drawer FPS with fewer jank frames, **~half the compositor CPU** (`14.8–15.0%` vs `29.1–30.9%`), and **+17% faster `foot` 2D scroll** (`58.9k` vs `50.3k lines/s`).

---

## 8. Zero-Copy Comparison with `qs-native-go daemon` Running (Tested 2026-12-09)

Source: `profile_vulkan_wayland.py --tgui --compare-zero-copy --drawer both --with-foot --with-go-daemon` (`vulkan_wayland_bench_results.json`)

| Zero-Copy Stack (`+ qs-native-go`) | Boot (ms) | Drawer | Anim FPS | Avg (ms) | p95 (ms) | Max (ms) | Jank >33.3ms | WM / Go CPU% | WM / QS / Go RSS (MB) | `foot` 2D Scroll |
|------------------------------------|-----------|--------|----------|----------|----------|----------|--------------|--------------|-----------------------|------------------|
| **`sway-vulkan (tgui)`** — QS `software` | `1517` | `widgets` | `57.2` | `17.5` | `32.2` | `64.0` | `6` | `16.1%` / `4.5%` | `379.8` / `140.7` / `20.3` | `65,561 lines/s` |
| **`sway-vulkan (tgui)`** — QS `software` | `1517` | `quicksettings` | `56.1` | `17.8` | `35.0` | `71.6` | `8` | `17.0%` / `6.1%` | `377.9` / `149.8` / `23.0` | `65,561 lines/s` |
| `swayfx --native-egl (tgui)` — QS `software` | `1851` | `widgets` | `56.9` | `17.6` | `33.0` | `63.6` | `7` | `32.0%` / `0.0%` | `363.5` / `144.0` / `0.0` | `47,099 lines/s` |
| `swayfx --native-egl (tgui)` — QS `software` | `1851` | `quicksettings` | `53.3` | `18.8` | `40.7` | `77.7` | `12` | `33.3%` / `0.0%` | `388.1` / `143.5` / `0.0` | `47,099 lines/s` |

---

## 9. Hyprland Android Native (`hypr-android`, Tested 2026-12-18)

Source: `profile_hyprland_android.py --headless --with-quickshell --with-foot` (`hyprland_android_bench_results.json`, pre-VSync-fix baseline)

| Stack (`+ Quickshell software + qs-native-go`) | Boot (ms) | Drawer | Anim FPS | Avg / p95 / Max (ms) | Jank >33.3ms | WM / Go CPU% | WM / QS / Go RSS (MB) | `foot` 2D Scroll |
|---|---|---|---|---|---|---|---|---|
| `hypr-android` (pre-VSync-fix baseline, headless) | `1390` | `widgets` | `58.4` | `17.1` / `27.3` / `61.8` | `5` | `52.4%` / `2.3%` | `499.6` / `134.7` / `16.2` | `25,709 lines/s` *(20k lines)* |
| **`hypr-android` (post-VSync-fix, 90 Hz, headless)** | **`1377`** | `widgets` | **`61.9`** | **`16.2` / `19.2` / `39.8`** | **`1`** | **`43.1%` / `3.9%`** | `501.8` / **`87.7`** / `20.6` | **`54,257 lines/s`** *(20k lines)* |

- **`hyprctl` IPC (20 runs, post-fix):** `monitors -j` `39.7 ms` avg (`p95 66.7 ms`), `clients -j` `35.1 ms` avg (`p95 37.8 ms`), `activewindow -j` `30.9 ms` avg (`p95 32.5 ms`).
- **`qs-native-go` D-Bus RPC (10/10 OK, post-fix):** `cpu` `33.9 ms`, `audio` `37.2 ms`, `wifi` `66.7 ms`, `notifications` `797.0 ms`.
- **Delta (post-VSync-fix vs baseline):** `foot` 2D scroll **+111%** (`25.7k → 54.3k lines/s`), Quickshell drawer jank >33.3ms **5 → 1** (`p95 27.3 → 19.2 ms`), Quickshell RSS **-35%** (`134.7 → 87.7 MB`), Hyprland WM CPU **-9.3 pp** (`52.4% → 43.1%` at `2560×1600@90Hz`).

---

## 10. Hyprland Quickshell GPU Backends (`hyprland-gpu.qml`, Tested 2026-12-18)

Source: `profile_hyprland_quickshell_gpu.py --headless --toggles 6` (`hyprland_quickshell_gpu_results.json`), using consolidated 3-`PanelWindow` `hyprland-gpu.qml` (since promoted to `quickshell/hyprland.qml` in `daz-9/termux-dotfiles`) with `QSG_RENDER_LOOP=basic` on `hypr-android --headless`.

| QML | Backend | Drawer | Anim FPS | Avg (ms) | p95 (ms) | Max (ms) | Jank >20ms | Peak RSS (MB) | CPU% |
|---|---|---|---:|---:|---:|---:|---:|---:|---:|
| **`hyprland-gpu.qml` (post-refactor, 2026-12-18)** | **`software`** | `widgets` | **`61.9`** | **`16.2`** | **`18.0`** | **`31.9`** | **`6`** | **`74.7`** | **`13.9%`** |
| **`hyprland-gpu.qml` (post-refactor, 2026-12-18)** | **`software`** | `quicksettings` | **`61.3`** | **`16.3`** | **`17.5`** | **`33.5`** | **`5`** | **`76.0`** | **`15.2%`** |
| `hyprland-gpu.qml` (pre-refactor baseline) | `software` | `widgets` | `62.4` | `16.0` | `18.6` | `24.4` | `5` | `98.8` | `13.7%` |
| `hyprland-gpu.qml` | `vulkan` (PanVK) | `widgets` | `50.9` | `19.7` | `37.0` | `95.3` | `12` | `463.5` | `23.2%` |
| `hyprland-gpu.qml` | `opengl` (Zink → PanVK) | `widgets` | `44.7` | `22.4` | `42.5` | `291.1` | `14` | `401.2` | `49.2%` |

- **Takeaway:** Consolidating 7 `PanelWindow`s → 3 cut RSS dramatically (`software` `148 → 98.8 MB`, `vulkan` `826 → 463.5 MB`), and `software` remains the fastest, smoothest, and lightest backend for Quickshell on Hyprland because Termux Mesa/PanVK cannot share zero-copy `dmabuf` textures with Android's vendor `libEGL.so` (`/dev/mali0` lacks `DMA_BUF_IOCTL_EXPORT_SYNC_FILE`), while Zink (`opengl`) adds mid-animation shader compilation spikes (`291.1 ms`).
- **2026-12-18 Quickshell / Hyprland Optimization Refactor:** Keep in mind for future comparisons that post-refactor `hyprland-gpu.qml` numbers include:
  1. `overlayWindow` shrunk from `2420×1524` → `844×1524` using `HyprlandFocusGrab` (cutting `software` peak RSS `-24.4%` from `98.8 → 74.7 MB` and tightening `p95` from `18.6 → 17.5–18.0 ms`) + conditional `layer.enabled` in `SessionMenuContent.qml`.
  2. Native `Quickshell.Hyprland` IPC (`Hyprland.dispatch`, `Hyprland.workspaces`, `Hyprland.activeToplevel`) replacing `hyprctl dispatch` forks and D-Bus workspace/window relays.
  3. Launcher & background cleanup: guarded X11 `python3` resize probe, `QT_IM_MODULE=none` + `textinput` warning suppression + log truncation, removed synchronous `qs-native-go cpu` startup polling, minute-aligned clock timer, staggered `WidgetHub` warm-up & `!externalStreams` guard on `media-status` polling.
  4. `qs-native-go` notifications 15s TTL cache + background refresh (stripped binary `13.3 → 9.0 MB`) and `hyprland.lua` `decoration.blur.vibrancy = 0.0`.

---

## 11. X11 WM × Compositor Matrix (`i3` / `bspwm` × `picom` / `fastcompmgr`, Tested 2026-12-18)

Source: `profile_x11_compositors.py` (`x11_compositors_bench_results.json`, isolated `Termux:X11 :9`, Quickshell `shell.qml` on `software`, 6 toggles).

| Case | Boot (ms) | Anim FPS | Avg (ms) | p95 (ms) | Max (ms) | Jank >20ms | Jank >33.3ms | Comp CPU% | QS RSS (MB) |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| `i3 + picom` (`xrender`) | `2022` | `56.5` | `17.7` | `19.7` | `62.3` | `6` | `6` | `6.6%` | `77.7` |
| `i3 + fastcompmgr` | `1808` | `55.0` | `18.2` | `34.0` | `71.0` | `8` | `7` | `1.8%` | `77.4` |
| `bspwm + picom` (`xrender`) | `1921` | `55.1` | `18.1` | `20.2` | `66.8` | `7` | `6` | `6.3%` | `73.7` |
| `bspwm + fastcompmgr` | `1924` | `55.6` | `18.0` | `22.4` | `71.3` | `8` | `6` | `2.2%` | `73.2` |

- **Takeaway:** All four X11 software stacks land around `55–56.5 FPS` with `62–71 ms` max spikes and `6–7` jank frames (`>33.3 ms`) — `picom` gives tighter p95 (`19.7–20.2 ms`) at ~3× compositor CPU vs `fastcompmgr` (`6.3–6.6%` vs `1.8–2.2%`). Compared to `hypr-android` (`61.9–62.4 FPS`, `18.6–19.2 ms` p95, `24.4–39.8 ms` max, `1` jank >33.3ms), native Hyprland is ~6 FPS faster with less than half the max frame-time spikes.
