# Desktop Performance Benchmarks

> Recorded device measurements (Android 16, ARM Mali-G68 MC5) are saved in [`RESULTS.md`](RESULTS.md).

Isolated profiling scripts for comparing X11 (`i3`, `bspwm` + `picom`/`fastcompmgr`) and Wayland (`hyprland`/`hypr-android`, `sway`, `labwc`, `swayfx`, `sway-vulkan`) desktop stacks across CPU (`software` / `pixman`) and GPU (`VirGL ANGLE` / `PanVK + Zink` / Android native EGL) configurations.

> **Note:** Run these from a Termux shell when no desktop session is active — each script launches an isolated `termux-x11 :9` instance and cleans up desktop processes between runs.

## Scripts

1. **`profile_desktops.py`**
   - Measures cold startup latency, steady-state idle CPU% (`/proc/<pid>/stat`), peak RSS (`/proc/<pid>/status`), and active 2D scroll resource usage across all 6 X11 & Wayland configs.
   - Output JSON: `$TMPDIR/desktop_profile_results.json`

2. **`profile_fps_2d.py`**
   - Measures 3D OpenGL FPS (`glxgears` / `es2gears_x11` / `es2gears_wayland`) across CPU `llvmpipe`, VirGL ANGLE (`virpipe`), and PanVK/Zink (`zink`), plus Wayland `foot` 2D ANSI scroll throughput (`lines/s`).
   - Output JSON: `$TMPDIR/desktop_fps_results.json`

3. **`profile_quickshell_panel.py`**
   - Injects a Qt 6 `FrameAnimation` harness into a temporary copy of `shell.qml` / `wayland.qml` in `$TMPDIR` (never modifies `~/.config/quickshell`), toggles the `WidgetHub` side panel 8 times, and reports animation FPS, avg / p95 / max frame times (ms), CPU%, and RSS across all X11 & Wayland backend combinations.
   - Output JSON: `$TMPDIR/quickshell_panel_fps.json`

4. **`profile_realistic.py`**
   - Side-by-side realistic desktop workload comparing **Old Sway (all software)** vs **Current SwayFX (Zink/PanVK damage-clipped)** with `foot + nvim` (1,653-line C file) and **Firefox** tiled side-by-side at `2560×1600`, measuring loaded steady-state CPU/RSS, 30 Hz `nvim` scrolling, and Quickshell `WidgetHub` panel animation FPS with all apps open.
   - Output JSON: `$TMPDIR/realistic_profile_results.json`

5. **`profile_native_egl.py`**
   - Path 2A (`--native-egl`) verification & side-by-side benchmark comparing `swayfx --x11` (Zink + PanVK on `:9`) vs `swayfx --native-egl` (Android native Mali-G68 EGL, headless by default or live zero-copy Termux:GUI `AHardwareBuffer` with `--tgui`).
   - Runs capability/symbol sanity checks (`android-egl` symlinks, `libwlroots`/`libscenefx` AHB symbols, `android_egl_probe.c`, `swayfx -d` native EGL boot), startup latency, `foot` 2D scroll, `es2gears_wayland`, and Quickshell `WidgetHub` panel animation FPS.
   - Output JSON: `$TMPDIR/native_egl_bench_results.json`

6. **`profile_vulkan_wayland.py`**
   - Diagnostic Vulkan / Wayland / Quickshell suite built around `sway-vulkan` (`--x11`, `--tgui`, or `--headless`).
   - Runs preflight checks (`sway-vulkan`, PanVK ICD, `vulkaninfo` `VK_KHR_wayland_surface`), compares Quickshell RHI backends (`software`, `vulkan`, `vulkan` + `QSG_RENDER_LOOP=basic`) plus optional `swayfx` GLES2 baseline (`--include-baseline`), and measures `WidgetHub` and/or `QuickSettings` drawer FPS, avg/p50/p95/max frame times, jank counts (`>20ms`, `>33.3ms`), CPU%, RSS, and optional `foot` 2D scroll (`--with-foot`).
   - Output JSON: `$TMPDIR/vulkan_wayland_bench_results.json`

7. **`profile_hyprland_android.py`**
   - Profiles the native Android EGL Hyprland stack (`hypr-android`) + `qs-native-go` Go D-Bus daemon + Quickshell + `foot`.
   - Supports `--live` (safe, non-destructive attach to the running Hyprland session) and `--headless` (isolated `hypr-android --headless` cold-startup & benchmark run).
   - Measures preflight health, `hyprctl` IPC latency, `qs-native-go` D-Bus RPC latency, steady-state CPU%/RSS, and optional Quickshell drawer FPS (`--with-quickshell`) and `foot` 2D scroll throughput (`--with-foot`).
   - Output JSON: `$TMPDIR/hyprland_android_bench_results.json`

8. **`profile_hyprland_quickshell_gpu.py`**
   - Compares Quickshell RHI backends (`software`, `opengl`, `vulkan`) on `hypr-android` using the consolidated 3-PanelWindow `hyprland-gpu.qml` (plus optional `--include-baseline` for the 7-PanelWindow `hyprland.qml`).
   - Supports `--headless` (isolated `hypr-android --headless`) and `--live` (non-destructive attach to running `hypr-android`), toggling `WidgetHub` and/or `QuickSettings` (`--drawer widgets|quicksettings|both`) and reporting FPS, avg/p50/p95/max frame times, jank counts (`>16.7ms`, `>20ms`, `>33.3ms`), CPU%, and peak RSS.
   - Output JSON: `$TMPDIR/hyprland_quickshell_gpu_results.json`

9. **`profile_x11_compositors.py`**
   - Compares X11 WM × compositor combinations (`i3 + picom`, `i3 + fastcompmgr`, `bspwm + picom`, `bspwm + fastcompmgr`) on an isolated `Termux:X11 :9` instance, measuring cold startup, Quickshell `WidgetHub` animation FPS, avg/p95/max frame times, jank counts, compositor CPU%, and peak RSS.
   - Output JSON: `$TMPDIR/x11_compositors_bench_results.json`

## Usage

```bash
python3 ~/projects/termux_reinstall/benchmarks/profile_desktops.py
python3 ~/projects/termux_reinstall/benchmarks/profile_fps_2d.py
python3 ~/projects/termux_reinstall/benchmarks/profile_quickshell_panel.py
python3 ~/projects/termux_reinstall/benchmarks/profile_realistic.py
python3 ~/projects/termux_reinstall/benchmarks/profile_native_egl.py          # headless comparison
python3 ~/projects/termux_reinstall/benchmarks/profile_native_egl.py --tgui   # live zero-copy Termux:GUI
python3 ~/projects/termux_reinstall/benchmarks/profile_vulkan_wayland.py      # sway-vulkan on :9
python3 ~/projects/termux_reinstall/benchmarks/profile_vulkan_wayland.py --tgui --drawer both --rhi-info
python3 ~/projects/termux_reinstall/benchmarks/profile_hyprland_android.py --live
python3 ~/projects/termux_reinstall/benchmarks/profile_hyprland_android.py --headless --with-quickshell --with-foot
python3 ~/projects/termux_reinstall/benchmarks/profile_hyprland_quickshell_gpu.py --headless
python3 ~/projects/termux_reinstall/benchmarks/profile_hyprland_quickshell_gpu.py --headless --include-baseline --drawer both
python3 ~/projects/termux_reinstall/benchmarks/profile_x11_compositors.py
```
