# Path 2A Plan: Zero-Copy Android Native EGL + `AHardwareBuffer` via `termux-gui`

> **Status:** Phase 0 (Scaffolding & Documentation)
> **Rule #1:** Do **not** break or alter the default `--x11` (Zink + PanVK) or `--tgui` (`pixman` + `libtgui_fix.so`) paths. Every change is strictly opt-in behind `--native-egl` / `SWAYFX_NATIVE_EGL=1`.
> **Rule #2:** **Never** write to read-only partitions (`/system`, `/vendor`, `/apex`, etc.). All code, libs, and configs stay in `~/termux_reinstall`, `~/termux-swayfx-panvk`, `~/src/swayfx-panvk`, `~/.local`, `~/.config`, and `$PREFIX`.

---

## 1. Why Path 2A Exists

On `--x11` (Termux:X11 + Zink + PanVK), every SwayFX frame currently incurs:
1. Vulkan/PanVK command submission through Zink (`GLES2 -> GL -> Zink -> Vulkan -> PanVK -> AHB`).
2. `glReadPixels` (`GL_PACK_ROW_LENGTH_NV`) readback from GPU memory into `wlr_shm_buffer` because Termux:X11 consumes CPU-mapped MIT-SHM buffers (no `DMABUF` / `AHardwareBuffer` sharing without `Surface` / `SurfaceControl`).
3. Software/Surface copy inside Termux:X11.

With **Path 2A**, `swayfx` renders via **Android's native Mali EGL/GLES (`libEGL.so` + `libGLESv2.so`)** directly into **`AHardwareBuffer`s** already allocated by the `termuxgui` backend, and `termux-gui` hands those `AHardwareBuffer`s straight to **SurfaceFlinger** (`tgui_surface_view_set_buffer`) — **zero `glReadPixels` and zero Zink**.

---

## 2. Verified Device Feasibility Probe (Android 16, Mali-G68)

Verified read-only on device from Termux:
- **System/Vendor Libraries (`dlopen(..., RTLD_NOW | RTLD_LOCAL)` succeeds):**
  - `/system/lib64/libEGL.so` (`EGL=1.4 vendor=Android`)
  - `/system/lib64/libGLESv2.so` (`Mali-G68`, `OpenGL ES 3.2 v1.r38p1-01eac0-mbs2v41_0.0b37450fbb12e582df79a7906d0ad856`)
  - `/system/lib64/libnativewindow.so`
  - `/vendor/lib64/egl/libGLES_mali.so`
- **Required EGL Extensions (all present):**
  - `EGL_KHR_no_config_context`
  - `EGL_KHR_image_base`
  - `EGL_ANDROID_image_native_buffer`
  - `EGL_ANDROID_native_fence_sync`
- **Required GLES Extensions (all present):**
  - `GL_EXT_unpack_subimage`
  - `GL_EXT_texture_format_BGRA8888`
  - `GL_EXT_read_format_bgra`
  - `GL_OES_EGL_image`
  - `GL_OES_EGL_image_external`
- **Required Procs & `termux-gui` Support (all present):**
  - `eglGetNativeClientBufferANDROID`
  - `AHardwareBuffer_allocate` / `describe` / `lock` / `unlock` / `getNativeHandle`
  - `$PREFIX/lib/libtermuxgui.so` + `$PREFIX/include/termuxgui/` (`activity.h`, `hardware_buffer.h`, `connection.h`, etc.)

> A standalone C probe (`daemons/native/android_egl_probe.c`) is provided so future sessions can re-verify these extensions in one command without rewriting test snippets.

---

## 3. Existing Codebase Inventory

- **Launcher (`termux_reinstall`):**
  - `dotfiles/wayland/start-wayland.sh` (deployed to `~/start-wayland.sh` by `python3 configure.py --wayland`):
    - Supports `[swayfx|sway|labwc] [--x11|--tgui|--native-egl] [--renderer=pixman|gles2|vulkan]`.
    - `--native-egl` (or `--tgui-egl`) implies `BACKEND="tgui"` and exports `SWAYFX_NATIVE_EGL=1`.
- **Existing `--tgui` preload shim:**
  - `daemons/native/tgui_fix.c` -> `~/.local/lib/libtgui_fix.so` (`configure.py` line ~867).
- **`wlroots` `termuxgui` backend (`~/termux-swayfx-panvk/patches/wlroots/termuxgui-src/` & `~/src/swayfx-panvk/wlroots-0.20.2/`):**
  - `backend/termuxgui/allocator.c` (209 LOC): **Already allocates `AHardwareBuffer`s** via `tgui_hardware_buffer_create(..., TGUI_HARDWARE_BUFFER_FORMAT_RGBA8888, ...)` and exposes `WLR_BUFFER_CAP_DMABUF | WLR_BUFFER_CAP_DATA_PTR`.
  - `backend/termuxgui/output.c` (308 LOC): Presents `buffer->buffer` on `present_queue_thread` via `tgui_surface_view_set_buffer(...)` and drives `TGUI_EVENT_FRAME_COMPLETE`.
  - `backend/termuxgui/backend.c` (173 LOC): Manages `tgui_connection`, `wlr_tgui_event` loop, keyboard/pointer registration.
  - `backend/termuxgui/input.c` (241 LOC): Handles Android key/touch events.
  - `include/backend/termuxgui.h` (210 LOC): Internal backend/buffer/queue structs (`wlr_tgui_buffer` holds `struct tgui_hardware_buffer buffer`, `AHardwareBuffer_Desc desc`, `struct wlr_dmabuf_attributes dmabuf`).

---

## 4. Phased Implementation Plan

### Phase 0 — Scaffolding & Documentation (Current)
- [x] `PATH_2A_NATIVE_EGL_PLAN.md` & `AGENTS.md`
- [x] Opt-in `--native-egl` / `--tgui-egl` flag + `SWAYFX_NATIVE_EGL` plumbing in `dotfiles/wayland/start-wayland.sh` (non-breaking; checks availability before enabling)
- [x] `daemons/native/android_egl_probe.c` standalone read-only capability probe

### Phase 1 — Isolated Native Android EGL Loader (`RTLD_LOCAL`)
- **Goal:** Let `wlroots` (`render/egl.c`) optionally bind `/system/lib64/libEGL.so` + `/system/lib64/libGLESv2.so` when `SWAYFX_NATIVE_EGL=1` is set, without altering global `$PREFIX/lib/libEGL.so` (Mesa/Zink) for `--x11` or other Termux apps.
- **Why `RTLD_LOCAL`:** Termux's `$PREFIX/lib` contains Mesa EGL/GLES (Zink). Loading Android's `/system/lib64/libEGL.so` and `/system/lib64/libGLESv2.so` explicitly via `dlopen(..., RTLD_NOW | RTLD_LOCAL)` avoids symbol collisions with Mesa.
- **Verification:** `swayfx` starts with `WLR_RENDERER=gles2` + `SWAYFX_NATIVE_EGL=1` and logs `EGL_VENDOR=Android` / `Mali-G68` without crashing `--x11`.

### Phase 2 — Zero-Copy `AHardwareBuffer` -> `EGLImageKHR` Render Target
- **Goal:** Eliminate `glReadPixels` in `termuxgui` mode.
- **Steps:**
  1. Add a capability/getter on `wlr_tgui_buffer` (or an internal interface/addon) returning `AHardwareBuffer *` (`buffer->buffer.buffer`) and `tgui_hardware_buffer` usage flags (`GPU_SAMPLED_IMAGE | GPU_COLOR_OUTPUT` instead of `CPU_OFTEN` only, when `SWAYFX_NATIVE_EGL=1`).
  2. In `wlroots` `wlr_egl_create_image_from_dmabuf` / Android EGL path (gated on `SWAYFX_NATIVE_EGL=1`), obtain `EGLClientBuffer` via `eglGetNativeClientBufferANDROID(ahb)` and create `EGLImageKHR` with `EGL_NATIVE_BUFFER_ANDROID` (`EGL_ANDROID_image_native_buffer`), rather than `EGL_LINUX_DMA_BUF_EXT`.
  3. Synchronize GPU rendering before `tgui_surface_view_set_buffer` using `EGL_ANDROID_native_fence_sync` (`eglDupNativeFenceFDANDROID` / `glFinish` fallback initially, then fence wait).
  4. Verify `scenefx` (`fx_renderer`) renders straight into the `AHardwareBuffer` FBO with **0 `glReadPixels`** calls.

### Phase 3 — Input, Resize & Benchmarks
- **Goal:** Verify touch/mouse/keyboard, `TGUI_EVENT_SURFACE_CHANGED` resize/orientation, and `present_queue_thread` frame pacing.
- **Benchmark:** Compare frame times, CPU %, and FPS against default `--x11` (Zink+PanVK) using Quickshell drawer open/close and compositor stress tests.

---

## 5. Safety & Rollback Rules
1. **Default `--x11` must always work:** Never change default `BACKEND="x11"` or default `WLR_RENDERER=gles2` Zink+PanVK behavior.
2. **Default `--tgui` must always work:** Plain `--tgui` (without `--native-egl`) must continue using `pixman` + `libtgui_fix.so` until Phase 3 is proven stable.
3. **Never touch read-only partitions:** Do not remount or write `/system`, `/vendor`, `/apex`, or `/product`.
4. **Always edit in `~/termux_reinstall` first** and deploy with `python3 configure.py --wayland` (copy-not-symlink rule in `GEMINI.md`).
