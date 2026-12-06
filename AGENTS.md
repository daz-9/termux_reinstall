# Agent Instructions (`termux_reinstall`)

Read these repository docs before making changes:

1. **[GEMINI.md](GEMINI.md)** — Core project rules: Catppuccin Mocha palette, copy-not-symlink deployment (`dotfiles/`, `daemons/` -> `python3 configure.py`), Termux/Android runtime constraints, safe `:9` testing, and `audits/` exclusion.
2. **[AGENT_PERF_BACKLOG.md](AGENT_PERF_BACKLOG.md)** — Implemented GUI/compositor optimizations (do not regress), remaining backlog (`B1–B4`), and known architectural dead ends.
3. **[PATH_2A_NATIVE_EGL_PLAN.md](PATH_2A_NATIVE_EGL_PLAN.md)** — Active progressive plan for Path 2A (opt-in `--native-egl` `termux-gui` + Android `libEGL.so` + `AHardwareBuffer` zero-copy swapchain).

## Hard Guardrails
- **Never write to read-only Android partitions** (`/system`, `/vendor`, `/apex`, etc.).
- **Never break existing `--x11` (Zink+PanVK) or `--tgui` (`pixman`) defaults**; gate experimental Path 2A work behind `--native-egl` / `SWAYFX_NATIVE_EGL=1`.
- **Always validate** edited scripts/code (`bash -n`, `cargo check`, `python3 configure.py --wayland`, etc.) and **never stage `audits/`**.
