# Recorded Benchmark Results

Measured on Android 16, ARM Mali-G68 MC5 (`2560×1600`), using the profiling scripts in [`benchmarks/`](README.md).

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
