# Wayland Native EGL (`--native-egl`) + Termux:GUI Architecture

> [!NOTE]
> This document covers the **`swayfx --native-egl` + `Termux:GUI`** Wayland stack. For the newer direct `ANativeWindow` + Kotlin/AIDL companion bridge stack (`hypr-android`, 90 Hz / 60 Hz), see [`daz-9/hyprland-android-native`](https://github.com/daz-9/hyprland-android-native).

Technical reference and troubleshooting guide for the default `desktop-wayland` (`swayfx` + `Termux:GUI` + `--native-egl`) stack on Android (tested on Android 16, ARM Mali-G68 MC5, `2560×1600 @ 60 Hz`).

---

## Overview

`--native-egl` lets the `swayfx` compositor (`wlroots 0.20.2` + `scenefx 0.5.0`) render directly on Android's vendor GPU driver (`/system/lib64/libEGL.so` + `libGLESv2.so`) into zero-copy `AHardwareBuffer`s presented through `Termux:GUI`'s `HardwareBufferSurfaceView`, while keeping all child Wayland clients isolated on Termux's Mesa/software libraries.

```mermaid
flowchart TD
    subgraph Clients["Wayland Clients (Isolated on Termux Mesa / Software)"]
        Apps["foot, firefox, rofi, quickshell, shoji-bar-4"]
    end

    subgraph Compositor["swayfx Process (LD_LIBRARY_PATH -> ~/.local/lib/android-egl)"]
        Init["Constructor (_tgui_fix_init / egl.c)\nRestores LD_LIBRARY_PATH & unsets LD_PRELOAD"]
        Renderer["FX / GLES2 Renderer\nAndroid Native EGL (egl_init_android)"]
        TguiBackend["wlroots termuxgui Backend\n(allocator, output, input)"]
    end

    subgraph AndroidGPU["Android Display Pipeline (Zero-Copy)"]
        VendorEGL["/system/lib64/libEGL.so + libGLESv2.so\n(EGLImageKHR + EGL_ANDROID_native_fence_sync)"]
        AHB["AHardwareBuffer\n(TGUI_HARDWARE_BUFFER_CPU_NEVER)"]
        TguiApp["Termux:GUI APK\nHardwareBufferSurfaceView"]
        SF["Android SurfaceFlinger"]
    end

    subgraph Input["Input Sources"]
        Touch["Touchscreen / Touchpad\n(TGUI_EVENT_TOUCH -> wlr_touch / wlr_pointer)"]
        Evdev["Hardware / BT Keyboard\n(/dev/input/event*)"]
        Bridge["tgui-evdev-kbd (su)\nAF_UNIX SOCK_DGRAM"]
    end

    Apps -->|"Wayland SHM / client buffers"| Compositor
    Init -.->|"env clean before fork/exec"| Apps
    Renderer -->|"Render directly to EGLImageKHR FBO"| VendorEGL
    VendorEGL -->|"Direct GPU write + acquire_fence_fd"| AHB
    TguiBackend -->|"poll(fence) -> tgui_surface_view_set_buffer"| TguiApp
    AHB --> TguiApp
    TguiApp --> SF

    TguiApp -->|"Touch events"| Touch
    Touch --> TguiBackend
    Evdev --> Bridge
    Bridge -->|"EV_KEY -> wlr_keyboard_notify_key"| TguiBackend
```

### Backend Comparison (`--native-egl` vs `--tgui` vs `--x11`)

| Mode | Display Host | Compositor Renderer | GPU Path | Frame Copies / Readback | GPU Compatibility |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **`--native-egl`** *(default for `swayfx`)* | `Termux:GUI` | `gles2` (SceneFX) | Android vendor `/system/lib64/lib{EGL,GLESv2}.so` | **Zero-copy** (`AHardwareBuffer` -> `EGLImageKHR` -> `SurfaceFlinger`) | Any ARM64 Android GPU exposing the required EGL/GLES extensions (tested on Mali-G68) |
| **`--tgui`** | `Termux:GUI` | `pixman` *(or Zink/PanVK if `swayfx`)* | CPU software *(or Zink/PanVK)* | CPU render / `glReadPixels` -> `AHardwareBuffer` lock/upload | Any GPU (`pixman`); Mali-only for PanVK |
| **`--x11`** | `Termux:X11` | `gles2` (`swayfx`) / `pixman` (`sway`) | Mesa Zink -> PanVK Vulkan | `GLES2 -> GL -> Zink -> PanVK` -> damage-clipped `glReadPixels` -> MIT-SHM -> Termux:X11 copy | Mali-only for PanVK/Zink; any GPU for `pixman` |

---

## Prerequisites & Compatibility

1. **Android 64-bit vendor EGL/GLES libraries:** Readable `/system/lib64/libEGL.so` and `/system/lib64/libGLESv2.so` (standard on ARM64 Android; never modified).
2. **Termux:GUI APK (`0.1.6+`):** Install the GitHub release APK of `Termux:GUI` (`com.termux.gui/.GUIActivity`).
3. **Patched `wlroots` / `scenefx` / `swayfx` in `~/.local`:** Installed via `python3 configure.py --swayfx` (from [`daz-9/termux-swayfx-panvk`](https://github.com/daz-9/termux-swayfx-panvk)). Must include the `SWAYFX_NATIVE_EGL` runtime (`libwlroots` + `libscenefx` AHB patches).
4. **Wayland assets & shims:** Installed via `python3 configure.py --wayland`, which builds `~/.local/lib/libtgui_fix.so`, `~/.local/bin/tgui-evdev-kbd`, and creates `~/.local/lib/android-egl/` symlinks.
5. **Root (`su`, optional):** Only required for `tgui-evdev-kbd` (physical/Bluetooth keyboard input on `Termux:GUI 0.1.6`). Touch/mouse rendering and `--native-egl` itself work without root.
6. **GPU agnosticism:** Unlike `--panvk` (which is specific to ARM Mali GPUs), `--native-egl` uses the device's own Android vendor EGL/GLES driver and does **not** require PanVK or Zink for the compositor.

---

## 1. Isolated Android Native EGL Loader (Compositor-Only)

### How `LD_LIBRARY_PATH` Isolation Works

Android's vendor EGL libraries cannot be placed in the global `LD_LIBRARY_PATH`, because Termux Wayland clients expect Mesa's `libEGL.so.1` / `libGLESv2.so.2`. Isolation happens in three stages:

1. **Symlink directory (`configure.py --wayland` and `start-wayland.sh`):**
   Creates `~/.local/lib/android-egl/` containing:
   - `libEGL.so.1` -> `/system/lib64/libEGL.so`
   - `libGLESv2.so.2` -> `/system/lib64/libGLESv2.so`
   *(No files under `/system`, `/vendor`, `/apex`, or `/product` are ever modified.)*
2. **Scoped launch (`start-wayland.sh`):**
   Passes `LD_LIBRARY_PATH="$HOME/.local/lib/android-egl:${LD_LIBRARY_PATH}"`, `SWAYFX_ORIG_LD_LIBRARY_PATH`, and `LD_PRELOAD="$HOME/.local/lib/libtgui_fix.so"` **only** to the `swayfx` invocation via `env`. It also unsets `GALLIUM_DRIVER`, `VK_DRIVER_FILES`, `VK_ICD_FILENAMES`, and `MESA_LOADER_DRIVER_OVERRIDE` for the compositor.
3. **Constructor-time cleanup (before `main()`):**
   Both `daemons/native/tgui_fix.c` (`_tgui_fix_init`) and `wlroots/render/egl.c` run `__attribute__((constructor))` hooks at process startup to:
   - Restore `LD_LIBRARY_PATH` from `SWAYFX_ORIG_LD_LIBRARY_PATH` (or `unsetenv("LD_LIBRARY_PATH")` if `__UNSET__`).
   - `unsetenv("SWAYFX_ORIG_LD_LIBRARY_PATH")` and `unsetenv("LD_PRELOAD")`.

   By the time `swayfx` spawns any child process (`quickshell`, `foot`, `firefox`, `rofi`, `shoji-bar-4`), the environment is completely clean and every client loads Termux's Mesa/software stack normally.

### Why Clients Cannot Use `--native-egl` Directly

Android's `/system/lib64/libEGL.so` is built for Android `ANativeWindow` / `SurfaceFlinger`—it does **not** provide `libwayland-egl.so` or `EGL_KHR_platform_wayland`, and `swayfx --native-egl` does not expose Linux DRM/GBM DMA-BUF render nodes (`/dev/dri/renderD128`).

Consequently:
- **Compositor (`swayfx`):** Uses Android native EGL (`EGL_DEFAULT_DISPLAY` + `AHardwareBuffer` `EGLImageKHR`).
- **Wayland clients:** Use `wl_shm` (software) or Termux Mesa (`WGPU_BACKEND=gl` / Zink / PanVK) and upload frames to the compositor over Wayland.
- Never manually export `LD_LIBRARY_PATH=~/.local/lib/android-egl` in your shell or for client apps; Wayland clients will fail to initialize EGL.

### Required Vendor EGL & GLES Extensions

When `SWAYFX_NATIVE_EGL=1`, `wlroots` and `scenefx` initialize `eglGetDisplay(EGL_DEFAULT_DISPLAY)` (`egl_init_android`, verified on Mali-G68 as `EGL 1.4` / `OpenGL ES 3.2`).

| Extension | Type | Purpose | Fallback if Missing |
| :--- | :--- | :--- | :--- |
| `EGL_KHR_image_base` | EGL | Base `EGLImageKHR` creation/destruction | Required for AHB zero-copy |
| `EGL_ANDROID_image_native_buffer` | EGL | Import `AHardwareBuffer` via `eglGetNativeClientBufferANDROID` + `EGL_NATIVE_BUFFER_ANDROID` | Required for AHB zero-copy |
| `EGL_ANDROID_native_fence_sync` | EGL | Explicit GPU-to-display sync fence (`acquire_fence_fd`) | Falls back to synchronous `glFinish()` |
| `EGL_KHR_no_config_context` | EGL | Surfaceless config-less context creation | Falls back to `eglChooseConfig` (`EGL_OPENGL_ES2_BIT`) |
| `GL_OES_EGL_image` | GLES | Bind `EGLImageKHR` to renderbuffer/texture FBO | Required for AHB render targets |
| `GL_OES_EGL_image_external` | GLES | Sample external `EGLImage` textures | Used for external image sampling |
| `GL_EXT_texture_format_BGRA8888` | GLES | Upload Wayland `XRGB8888` / `ARGB8888` client buffers without CPU swizzle | Required by `wlroots` GLES2 |
| `GL_EXT_unpack_subimage` | GLES | Sub-rect client damage texture uploads | Required for partial buffer updates |

---

## 2. Zero-Copy `AHardwareBuffer` Frame Lifecycle & Sync

Every composited frame follows this pipeline with zero CPU pixel readback (`glReadPixels` is completely bypassed):

1. **Allocation (`backend/termuxgui/allocator.c`):**
   When `SWAYFX_NATIVE_EGL=1`, allocates `AHardwareBuffer`s with `TGUI_HARDWARE_BUFFER_CPU_NEVER` usage flags (allowing GPU-optimal tiled/compressed layouts such as AFBC on Mali), falling back to `TGUI_HARDWARE_BUFFER_CPU_OFTEN` if the device rejects `CPU_NEVER`. Exposes `wlr_tgui_buffer_get_ahb()`, `wlr_tgui_buffer_get_format()`, and `wlr_tgui_buffer_set_acquire_fence()`.
2. **Format & orientation shim (`daemons/native/tgui_fix.c`):**
   Intercepts `wlr_output_state_set_render_format()` (mapping `DRM_FORMAT_XRGB8888` / `ARGB8888` -> `DRM_FORMAT_ABGR8888` to match Android's `AHARDWAREBUFFER_FORMAT_R8G8B8A8_UNORM` channel order) and `wlr_output_state_set_transform()` (mapping `WL_OUTPUT_TRANSFORM_NORMAL` -> `WL_OUTPUT_TRANSFORM_FLIPPED_180` to compensate for `HardwareBufferSurfaceView`'s inverted Y axis; disable with `SWAYFX_TGUI_NO_FLIP=1`).
3. **Render target import (`wlroots` `render/gles2/{renderer,pass}.c`, `scenefx` `render/fx_renderer/{fx_framebuffer,fx_pass,fx_texture}.c`):**
   Imports the output buffer's `AHardwareBuffer *` directly as an `EGLImageKHR` via `wlr_egl_create_image_from_ahb()` and attaches it to the compositor FBO. SceneFX renders rounded corners and client surfaces directly into the `AHardwareBuffer` on the GPU.
4. **Fence creation & handoff:**
   On render pass submit, the renderer creates an `EGL_ANDROID_native_fence_sync` (`wlr_egl_create_sync` + `glFlush()` + `wlr_egl_dup_fence_fd`, falling back to `glFinish()` if unavailable) and attaches the fd to the buffer via `wlr_tgui_buffer_set_acquire_fence()`.
5. **Asynchronous presentation & pacing (`backend/termuxgui/output.c`):**
   `present_queue_thread` `poll()`s `acquire_fence_fd` (so the compositor main loop doesn't stall waiting for GPU completion), closes the fd, calls `tgui_surface_view_set_buffer()`, and paces the next frame off `TGUI_EVENT_FRAME_COMPLETE`.

### Upstream Patch Locations (`daz-9/termux-swayfx-panvk`)

- `patches/wlroots/0008-android-native-egl-ahb.patch` — `egl_init_android`, `SWAYFX_ORIG_LD_LIBRARY_PATH` constructor restore, `wlr_egl_create_image_from_ahb`, native fence sync, GLES2 AHB pass/renderer hooks.
- `patches/scenefx/0002-android-native-egl-ahb.patch` — SceneFX EGL init, AHB FBO binding (`fx_framebuffer.c`, `fx_pass.c`, `fx_texture.c`), and shader compatibility (`quad.frag`, `quad_round.frag`).
- `patches/wlroots/termuxgui-src/` — `backend/termuxgui/{allocator,backend,input,output}.c` (`CPU_NEVER` AHB allocator, `acquire_fence_fd` presentation queue, touch/mouse modes, evdev keyboard socket).

---

## 3. Input Architecture (Touch, Mouse, Hardware Keyboard)

- **Touch / Mouse modes (`backend/termuxgui/input.c`):**
  - **Direct Touchscreen** (`--touch`, `SWAYFX_TGUI_TOUCH_MODE=touch`, default): Emits native `wlr_touch` multi-touch events (`down`, `motion`, `up`, `cancel`, `frame`), compensating for `WL_OUTPUT_TRANSFORM_FLIPPED_180` in `map_touch_y()`.
  - **Mouse / Touchpad** (`--mouse`, `SWAYFX_TGUI_TOUCH_MODE=mouse`): Relative touchpad cursor movement, tap-to-click, two-finger right-click and scroll, with `WL_OUTPUT_TRANSFORM_FLIPPED_180` Y compensation in `send_pointer_position()`.
  - `start-wayland.sh` prompts interactively (`↑`/`↓` or `j`/`k`) when run in a TTY without `--touch`, `--mouse`, or `SWAYFX_TGUI_TOUCH_MODE`.
- **Hardware Keyboard Bridge (`daemons/native/tgui_evdev_kbd.c` + `backend/termuxgui/backend.c`):**
  - Because `Termux:GUI 0.1.6` does not attach `OnKeyListener` / `isFocusableInTouchMode` on `HardwareBufferSurfaceView`, physical/Bluetooth keystrokes are dropped by the APK.
  - `configure.py --wayland` compiles `~/.local/bin/tgui-evdev-kbd`, which `start-wayland.sh` launches via `su` for `tgui` sessions (disable with `SWAYFX_TGUI_EVDEV_KBD=0`).
  - It scans `/dev/input/event*` for hardware keyboards (`EV_KEY` + `KEY_A`/`KEY_Z`/`KEY_ENTER`), supports hotplug/reconnect, does **not** grab devices (`EVIOCGRAB` off), and auto-exits when the parent compositor exits.
  - Key events are sent as 8-byte `{keycode, value}` datagrams over `$SWAYFX_TGUI_EVDEV_SOCK` (`AF_UNIX`, `SOCK_DGRAM`) to `backend/termuxgui/backend.c`, which feeds `wlr_keyboard_notify_key()` while a Termux:GUI output is focused (always forwarding key releases so keys never stick).

---

## 4. CLI Flags & Environment Variables

### `desktop-wayland` (`~/start-wayland.sh`) CLI Flags

```sh
desktop-wayland [swayfx|sway] [--native-egl|--tgui|--x11] [--touch|--mouse] [--shoji|--quickshell] [--renderer=pixman|gles2|vulkan]
```

| Flag | Effect |
| :--- | :--- |
| `--native-egl` / `--tgui-egl` | Force `Termux:GUI` backend + Android Native EGL (`SWAYFX_NATIVE_EGL=1`). Default when launching `swayfx` without `--x11`, `--tgui`, or `--renderer=pixman`. |
| `--tgui` | `Termux:GUI` backend with native EGL disabled (`SWAYFX_NATIVE_EGL=0`). |
| `--x11` | Legacy nested `Termux:X11` backend (`SWAYFX_NATIVE_EGL=0`, Zink/PanVK for `swayfx`). |
| `--touch` / `--mouse` / `--touch-mode=<mode>` | Select Termux:GUI input mode (`touch` or `mouse`) and skip the interactive picker. |
| `--quickshell` / `--shoji` / `--shell=<name>` | Choose desktop shell (`quickshell` default, or `shoji` for `shoji-bar-4`). |
| `--renderer=pixman\|gles2\|vulkan` | Override `WLR_RENDERER`. Passing `--renderer=pixman` automatically disables `--native-egl`. |

### Environment Variables

| Variable | Default | Purpose |
| :--- | :--- | :--- |
| `SWAYFX_NATIVE_EGL` | `1` *(for `swayfx` on `tgui`)* | Enables Android native EGL + zero-copy AHB path in `start-wayland.sh`, `wlroots`, and `scenefx`. |
| `SWAYFX_NATIVE_EGL_FORCE` | `0` | Set to `1` to bypass the `grep -aq SWAYFX_NATIVE_EGL ~/.local/lib/libwlroots*.so*` preflight check. |
| `SWAYFX_ORIG_LD_LIBRARY_PATH` | *(internal)* | Set by `start-wayland.sh` (`__UNSET__` if originally empty) and restored by `_tgui_fix_init` / `wlroots/render/egl.c` so child processes never inherit `android-egl`. |
| `SWAYFX_TGUI_TOUCH_MODE` | `touch` *(or interactive)* | `touch` (direct multi-touch `wlr_touch`) or `mouse` (relative touchpad `wlr_pointer`). |
| `SWAYFX_TGUI_NO_FLIP` | `0` | Set to `1` to disable `libtgui_fix.so`'s automatic `WL_OUTPUT_TRANSFORM_FLIPPED_180` override. |
| `SWAYFX_TGUI_EVDEV_KBD` | `1` | Set to `0` to disable launching `tgui-evdev-kbd` via `su`. |
| `SWAYFX_TGUI_EVDEV_SOCK` | `$XDG_RUNTIME_DIR/swayfx-evdev-kbd.sock` | Unix datagram socket path between `tgui-evdev-kbd` and `wlroots` `termuxgui` backend. |
| `SWAYFX_SHELL` | `quickshell` | Shell launched by `swayfx`/`sway` config (`quickshell` or `shoji`). |
| `WLR_GLES2_NO_DMABUF` | `1` | Disables Linux DRM DMA-BUF import/export in `wlroots`/`scenefx` (required on Android/Termux). |

---

## 5. Verification, Probing & Benchmarking

### 1. Probe Vendor EGL / GLES Capabilities

`daemons/native/android_egl_probe.c` is a standalone, read-only probe that loads `/system/lib64/lib{EGL,GLESv2}.so` via `dlopen` and checks every required extension without touching the display:

```sh
cc -O2 -Wall -Wextra ~/projects/termux_reinstall/daemons/native/android_egl_probe.c -ldl -o "$TMPDIR/android_egl_probe"
"$TMPDIR/android_egl_probe"
```

Expected healthy output (example on Mali-G68):

```text
EGL=1.4 vendor=Android
EGL_EXTS_NEEDED: no_config=1 img_base=1 ahb=1 fence=1
GL=Mali-G68 | OpenGL ES 3.2 v1.r...
GL_EXTS_NEEDED: unpack=1 bgra_tex=1 bgra_read=1 egl_img=1 egl_ext=1
```

### 2. Verify Local Runtime & Symlinks

```sh
ls -la ~/.local/lib/android-egl/
grep -aq "SWAYFX_NATIVE_EGL" ~/.local/lib/libwlroots*.so* && echo "OK: patched wlroots" || echo "MISSING: reinstall --swayfx"
```

### 3. Run the Verification & FPS Benchmark Suite

Run from a Termux shell with no active desktop session (see [`benchmarks/README.md`](../benchmarks/README.md) and [`benchmarks/RESULTS.md`](../benchmarks/RESULTS.md)):

```sh
python3 ~/projects/termux_reinstall/benchmarks/profile_native_egl.py                  # headless --x11 vs --native-egl
python3 ~/projects/termux_reinstall/benchmarks/profile_native_egl.py --only-native-egl
python3 ~/projects/termux_reinstall/benchmarks/profile_native_egl.py --tgui         # live zero-copy Termux:GUI
```

---

## 6. Automatic Fallbacks & Troubleshooting

### Automatic Fallbacks in `start-wayland.sh`

`start-wayland.sh` automatically drops back from `--native-egl` to standard `--tgui` if any of the following hold:
- `/system/lib64/libEGL.so` or `/system/lib64/libGLESv2.so` is unreadable.
- `~/.local/lib/libwlroots*.so*` does not contain the `SWAYFX_NATIVE_EGL` symbol (unless `SWAYFX_NATIVE_EGL_FORCE=1`).
- A non-`swayfx` compositor (`sway`) or `--renderer=pixman` is requested.

Manual escape hatches:
- `desktop-wayland --tgui` — `Termux:GUI` without native EGL.
- `desktop-wayland --x11` — legacy `Termux:X11` backend (Zink + PanVK for `swayfx`, `pixman` for `sway`).

### Common Issues

| Symptom | Likely Cause | Fix |
| :--- | :--- | :--- |
| `[!] --native-egl: /system/lib64/lib{EGL,GLESv2}.so unavailable` | Restricted SELinux policy or 32-bit/non-standard vendor path | Use `desktop-wayland --tgui` or `--x11`. |
| `[!] --native-egl: patched wlroots runtime not found in ~/.local/lib` | Older `libwlroots` release installed | Re-run `python3 ~/projects/termux_reinstall/configure.py --swayfx --wayland`. |
| Display renders upside-down or R/B channels swapped | `~/.local/lib/libtgui_fix.so` missing or not preloaded | Re-run `python3 ~/projects/termux_reinstall/configure.py --wayland` and verify `~/.local/lib/libtgui_fix.so` exists. If a future Termux:GUI APK fixes Y-inversion, set `SWAYFX_TGUI_NO_FLIP=1`. |
| Physical / Bluetooth keyboard doesn't type in `--native-egl` | Device is not rooted (`su` unavailable) or `SWAYFX_TGUI_EVDEV_KBD=0` | `Termux:GUI 0.1.6` drops `SurfaceView` key events; root `su` is required for `tgui-evdev-kbd`, or use `desktop-wayland --x11`. |
| Wayland client crashes on EGL init (`eglGetDisplay` / `wayland-egl`) | `LD_LIBRARY_PATH` leaked `~/.local/lib/android-egl` into client | Ensure `swayfx` is launched via `desktop-wayland` (`start-wayland.sh`), not with a globally exported `LD_LIBRARY_PATH`. |
