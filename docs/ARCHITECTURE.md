# Wayland Native EGL + Termux:GUI Architecture

Architecture notes for the default `desktop-wayland` (`swayfx` + `Termux:GUI` + `--native-egl`) stack on Android (tested on Android 16, ARM Mali-G68 MC5).

## Overview

```mermaid
flowchart TD
    subgraph Clients["Wayland Clients (Mesa / Software / PanVK+Zink)"]
        Apps["foot, firefox, rofi, quickshell"]
    end

    subgraph Compositor["swayfx (scenefx 0.5.0 + wlroots 0.20.2)"]
        Renderer["FX / GLES2 Renderer\nScoped Android Mali EGL"]
        TguiBackend["wlroots termuxgui Backend\n(allocator, output, input)"]
    end

    subgraph AndroidGPU["Android Display Pipeline (Zero-Copy)"]
        Mali["/system/lib64/libEGL.so + libGLESv2.so\n(Mali-G68, EGLImageKHR + Native Fence)"]
        AHB["AHardwareBuffer\n(TGUI_HARDWARE_BUFFER_CPU_NEVER)"]
        TguiApp["Termux:GUI APK\nHardwareBufferSurfaceView"]
        SF["Android SurfaceFlinger"]
    end

    subgraph Input["Input Sources"]
        Touch["Touchscreen / Touchpad\n(TGUI_EVENT_TOUCH -> wlr_touch / wlr_pointer)"]
        Evdev["Hardware / BT Keyboard\n(/dev/input/event*)"]
        Bridge["tgui-evdev-kbd (su)\nAF_UNIX SOCK_DGRAM"]
    end

    Apps -->|"Wayland buffers"| Compositor
    Renderer -->|"Render to EGLImageKHR"| Mali
    Mali -->|"Direct GPU write + acquire_fence_fd"| AHB
    TguiBackend -->|"poll(fence) -> tgui_surface_view_set_buffer"| TguiApp
    AHB --> TguiApp
    TguiApp --> SF

    TguiApp -->|"Touch events"| Touch
    Touch --> TguiBackend
    Evdev --> Bridge
    Bridge -->|"EV_KEY -> wlr_keyboard_notify_key"| TguiBackend
```

By contrast, the legacy `--x11` stack renders `GLES2 -> GL -> Zink -> Vulkan -> PanVK`, copies pixels back to CPU via `glReadPixels` into MIT-SHM, and copies again inside Termux:X11.

---

## 1. Isolated Android Native EGL Loader

- `configure.py --wayland` and `start-wayland.sh` create `~/.local/lib/android-egl/{libEGL.so.1,libGLESv2.so.2}` symlinks pointing to `/system/lib64/lib{EGL,GLESv2}.so` (never writing to `/system` or `/vendor`).
- `start-wayland.sh` passes `LD_LIBRARY_PATH=~/.local/lib/android-egl:...` and `SWAYFX_ORIG_LD_LIBRARY_PATH` only to the `swayfx` process.
- Constructors in `wlroots/render/egl.c` and `daemons/native/tgui_fix.c` immediately restore/unset `LD_LIBRARY_PATH` before `main()`, so child apps (`quickshell`, `foot`, `firefox`, etc.) continue loading Termux's Mesa libraries.
- When `SWAYFX_NATIVE_EGL=1`, `wlroots` and `scenefx` initialize `eglGetDisplay(EGL_DEFAULT_DISPLAY)` (`egl_init_android`), verified on Mali-G68 (`EGL 1.4`, `OpenGL ES 3.2`).
- `daemons/native/android_egl_probe.c` provides a standalone read-only capability probe for the required EGL/GLES extensions (`EGL_KHR_no_config_context`, `EGL_KHR_image_base`, `EGL_ANDROID_image_native_buffer`, `EGL_ANDROID_native_fence_sync`, `GL_OES_EGL_image`, `GL_OES_EGL_image_external`, `GL_EXT_texture_format_BGRA8888`, `GL_EXT_unpack_subimage`).

---

## 2. Zero-Copy `AHardwareBuffer` Render Target & Sync

- `backend/termuxgui/allocator.c` allocates `TGUI_HARDWARE_BUFFER_CPU_NEVER` `AHardwareBuffer`s when `SWAYFX_NATIVE_EGL=1` (with `CPU_OFTEN` fallback) and exposes `wlr_tgui_buffer_get_ahb()`, `wlr_tgui_buffer_get_format()`, and `wlr_tgui_buffer_set_acquire_fence()`.
- `wlroots` (`render/gles2/{renderer,pass}.c`) and `scenefx` (`render/fx_renderer/{fx_framebuffer,fx_pass,fx_texture}.c`) import the `AHardwareBuffer *` directly via `wlr_egl_create_image_from_ahb()` (`eglGetNativeClientBufferANDROID` + `EGL_NATIVE_BUFFER_ANDROID`), bypassing `glReadPixels`.
- On pass submit, the renderer creates an `EGL_ANDROID_native_fence_sync` (`wlr_egl_create_sync` + `glFlush()` + `wlr_egl_dup_fence_fd`, with `glFinish()` fallback).
- `backend/termuxgui/output.c` `poll()`s `acquire_fence_fd` on `present_queue_thread` before calling `tgui_surface_view_set_buffer()` and drives frame pacing via `TGUI_EVENT_FRAME_COMPLETE`.
- Patches live in `~/termux-swayfx-panvk/patches/wlroots/0008-android-native-egl-ahb.patch`, `~/termux-swayfx-panvk/patches/scenefx/0002-android-native-egl-ahb.patch`, and `~/termux-swayfx-panvk/patches/wlroots/termuxgui-src/`.

---

## 3. Input Architecture (Touch, Mouse, Hardware Keyboard)

- **Touch / Mouse modes (`backend/termuxgui/input.c`):**
  - Default **Direct Touchscreen** (`SWAYFX_TGUI_TOUCH_MODE=touch`, `--touch`): emits native `wlr_touch` multi-touch events (`down`, `motion`, `up`, `cancel`, `frame`), compensating for `WL_OUTPUT_TRANSFORM_FLIPPED_180` in `map_touch_y()`.
  - **Mouse / Touchpad** (`SWAYFX_TGUI_TOUCH_MODE=mouse`, `--mouse`): relative touchpad cursor movement, tap-to-click, two-finger right-click and scroll, with `WL_OUTPUT_TRANSFORM_FLIPPED_180` Y compensation in `send_pointer_position()`.
  - `start-wayland.sh` prompts interactively (`↑`/`↓` or `j`/`k`) when no mode flag or env var is passed.
- **Hardware Keyboard Bridge (`daemons/native/tgui_evdev_kbd.c` + `backend/termuxgui/backend.c`):**
  - Because the latest released `Termux:GUI` APK (`0.1.6`) does not attach `OnKeyListener` / `isFocusableInTouchMode` on `HardwareBufferSurfaceView`, `configure.py --wayland` compiles `~/.local/bin/tgui-evdev-kbd`.
  - `start-wayland.sh` launches `tgui-evdev-kbd` via `su` for `tgui` sessions (disable with `SWAYFX_TGUI_EVDEV_KBD=0`). It scans `/dev/input/event*` for hardware keyboards (`EV_KEY` + `KEY_A`/`KEY_Z`/`KEY_ENTER`), supports hotplug/reconnect, does not grab devices (`EVIOCGRAB` off), and auto-exits when the compositor exits.
  - Key events are sent as 8-byte `{keycode, value}` datagrams over `$SWAYFX_TGUI_EVDEV_SOCK` (`AF_UNIX`, `SOCK_DGRAM`) to `backend/termuxgui/backend.c`, which feeds `wlr_keyboard_notify_key()` while a Termux:GUI output is in the foreground (always forwarding releases so keys never stick).

---

## 4. Fallbacks

- `desktop-wayland --x11` — legacy `Termux:X11` backend (Zink + PanVK for `swayfx`, `pixman` for `sway`/`labwc`).
- `desktop-wayland --tgui` — standard `Termux:GUI` backend without `--native-egl` (`pixman` + `libtgui_fix.so`).
- If `/system/lib64/lib{EGL,GLESv2}.so` or the patched `libwlroots` runtime is unavailable, `start-wayland.sh` automatically falls back from `--native-egl` to standard `--tgui`.
