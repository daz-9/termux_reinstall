# `termux_reinstall` Audit Report

> [!NOTE]
> **Historical / Superseded:** Archived point-in-time audit from 2026-12-03 (`GUI` branch, `8b77a9f`). Its actionable findings have since been resolved or superseded by `qs-native-go`, the standalone `termux-dotfiles` extraction, and `hypr-android`. Kept for historical reference only.

**Branch / Commit:** `GUI` (`8b77a9f`)  
**Environment:** Fresh Termux install with every **Setup** (`Core`, `x11`) and **Configure** (`Zsh`, `Neovim`, `Font`, `Tmux`, `Git`, `x11`, `PanVK`, `SwayFX`) option selected.

---

## Overall Verdict

The core dev environment, native C daemons, PanVK GPU stack, SwayFX libraries, and Android bridges (`Termux:API` + `Shizuku`/`rish`) all installed and work out of the box. The main gaps are a few missing packages/helpers that leave deployed launchers or flags broken on a fresh install, an upstream Qt ABI warning in Quickshell, and some config/doc drift.

| Area | Status | Notes |
| :--- | :--- | :--- |
| Core packages & toolchains | ✅ Working | All 69 packages installed (`mandoc` satisfies `man`). |
| Compilers, LSPs & `xmake` | ✅ Working | `clangd`, `lua-language-server`, `csharp-ls`, `basedpyright`, `ruff`, `conan`, and patched `xmake` templates/plugins all run cleanly. |
| Native C binaries (`qs-native`, `libtgui_fix.so`) | ✅ Working | Built cleanly with zero missing shared libraries. |
| PanVK + SwayFX | ⚠️ Partial | Mali-G68 MC5 PanVK Vulkan & `swayfx 0.6.1` work, but `gpu --virgl` crashes on a missing helper script. |
| Android bridges (`Termux:API` & `Shizuku`) | ✅ Working | `rish-shizuku.dex` hardened (`0400`); live media, focus, Wi-Fi, notifications, and weather probes succeed. |
| Quickshell (`0.3.2`) | ⚠️ Upstream warning | Built against Qt `6.12.0` while system Qt is `6.12.1` (crash risk until Termux rebuilds the package). |
| Browsers (`Chromium` / `Firefox`) | ❌ Broken | Rofi launcher & wrapper are deployed, but neither browser package is installed. |
| GUI Fonts (`JetBrainsMono Nerd Font`) | ❌ Broken | Only saved to `~/.termux/font.ttf` (Termux app only); missing from Fontconfig dirs (`~/.local/share/fonts`, `~/.fonts`) and `fontconfig-utils` isn't installed. |
| AstroNvim (`v7`) | ⚠️ Needs polish | Config deployed but not pre-bootstrapped; `clangd.lua` overwrites `opts.servers` instead of extending it. |

---

## High Priority — Things That Are Broken Today

### 1. Nerd Font does not work in X11 / Wayland GUI apps
- **Files:** `configure.py` (`configure_font`, `configure_x11`), `setup.py` (`install_x11`)
- **What happens:** `configure_font()` only downloads `JetBrainsMonoNerdFont-Regular.ttf` to `~/.termux/font.ttf`, which is read exclusively by the Termux Android terminal app. Fontconfig (`$PREFIX/etc/fonts/fonts.conf`) only searches `/system/fonts`, `$PREFIX/share/fonts` (currently `DejaVu*.ttf` only), `~/.local/share/fonts`, and `~/.fonts`—none of which contain the Nerd Font (neither `~/.local/share/fonts` nor `~/.fonts` even exists). Additionally, `fontconfig-utils` (`fc-cache`, `fc-match`, `fc-list`) is not installed by `setup.py`.
- **Impact:** Every GUI surface configured for `JetBrainsMono Nerd Font` (Quickshell dock/topbar/widgets, Polybar, Rofi, Foot, `xfce4-terminal`, Sway/SwayFX, LabWC) falls back to `DejaVu` / system fonts and renders missing-glyph boxes for Nerd Font icons.
- **Recommendation:** Copy/install `JetBrainsMonoNerdFont-Regular.ttf` (and `JetBrainsMonoNerdFont-Bold.ttf` for bold UI labels) into `~/.local/share/fonts/` during `configure_font()` (and ensure `configure_x11()` also populates it if `--font` wasn't run), add `fontconfig-utils` to `setup.py --x11`, and run `fc-cache -f`.

### 2. Chromium is advertised and put in Rofi, but never installed
- **Files:** `setup.py`, `configure.py`, `README.md`
- **What happens:** `configure.py --x11` installs `~/.local/bin/chromium`, `~/.local/bin/chromium-browser`, `~/.config/chromium-flags.conf`, and `~/.local/share/applications/chromium.desktop`, and `README.md` says `--x11` *"installs touch-scaled Chromium"*. However, `setup.py` never installs the `chromium` package (nor `firefox`, which `benchmarks/profile_realistic.py` uses).
- **Impact:** Tapping Chromium in Rofi silently fails (`exit 127`), and `~/.local/bin/chromium` fools `command -v chromium` into thinking a browser exists.
- **Recommendation:** Either add `chromium` to `setup.py`'s `x11` package list, or only deploy `chromium.desktop` when `$PREFIX/bin/chromium` / `chromium-browser` is actually installed.

### 3. `gpu --virgl` crashes because `virgl-angle` isn't installed
- **Files:** `configure.py` (`configure_panvk`), `~/.local/bin/gpu`
- **What happens:** `configure_panvk()` downloads `bin/gpu` from `daz-9/termux-swayfx-panvk`, which calls `"$SCRIPT_DIR/virgl-angle" start` when run with `--virgl`. `virgl-angle` is never downloaded.
- **Impact:** `gpu --virgl <cmd>` immediately aborts with `No such file or directory`.
- **Recommendation:** Download `bin/virgl-angle` into `~/.local/bin/virgl-angle` inside `configure_panvk()`.

### 4. Quickshell Qt 6.12.0 vs Qt 6.12.1 ABI mismatch
- **Where seen:** `$TMPDIR/quickshell-wayland.log`
- **What happens:** `quickshell 0.3.2` from Termux `x11-repo` was compiled against Qt `6.12.0`, while `qt6-qtbase` / `qt6-qtdeclarative` / `qt6-qtwayland` are now `6.12.1`. Quickshell logs a crash warning on every launch.
- **Recommendation:** Not a bug in your repo—watch for a `quickshell` package rebuild via `pkg upgrade` (or rebuild locally if you hit surface crashes).

### 5. `README.md` install one-liner clones `main` instead of `GUI`
- **File:** `README.md`
- **What happens:** `git clone https://github.com/daz-9/termux_reinstall` checks out `main` (`36a23e3`), which is 18 commits behind `GUI` and doesn't have the Quickshell/Wayland/SwayFX/PanVK setup documented in `README.md`.
- **Recommendation:** Merge `GUI` into `main` when ready, or add `-b GUI` to the clone command in `README.md`.

---

## Medium Priority — Subtle Bugs & Missing Utilities

### 5. `~/.Xresources` is never loaded (`xorg-xrdb` missing)
- **Files:** `setup.py`, `dotfiles/x11/bspwm/bspwmrc`
- **Why:** `bspwmrc` runs `xrdb -merge ~/.Xresources` if `xrdb` exists, but `setup.py` never installs `xorg-xrdb`.
- **Fix:** Add `xorg-xrdb` to `install_x11()`.

### 6. AstroNvim LSP spec bug & Mason friction
- **Files:** `dotfiles/nvim/astronvim/clangd.lua`, `dotfiles/nvim/astronvim/community.lua`, `configure.py`
- **Why:**
  - `clangd.lua` sets `opts = { servers = { "clangd" } }` as a plain table instead of extending `opts.servers` with `vim.list_extend(...)` like `lua_ls.lua`, `csharp_ls.lua`, and `python_lsp.lua`. That overwrites any servers added earlier (e.g., from `community.lua`) and only spares the other three files by alphabetical filename order.
  - `community.lua` imports `astrocommunity.pack.lua`, which registers glibc Mason tools (`lua-language-server`, `stylua`) in `ensure_installed`.
  - `configure.py` doesn't pre-sync Lazy plugins, so the first `nvim` launch downloads everything live.
  - `wl-clipboard` is not installed in `setup.py` for native Wayland clipboard integration in `foot` / Neovim.

### 7. `start-wayland.sh` hardcodes `:0` and cleans all sockets with wildcards
- **File:** `dotfiles/wayland/start-wayland.sh`
- **Why:** The script reads `DISPLAY="${DISPLAY:-:0}"` at the top, but still launches `termux-x11 :0` at the bottom and deletes `.X11-unix/X*` and `wayland-*` on startup/exit—which can interfere with isolated `:9` test/benchmark sessions.

### 8. Shell & `PATH` ergonomics
- **Files:** `configure.py`, `~/.zshrc`
- **Why:**
  - `configure_zsh()` appends PanVK env vars even when `--panvk` wasn't selected.
  - `~/.local/bin` and `~/.dotnet/tools` are only added to `~/.zshrc`, not `~/.bashrc`—so right after `main.py` finishes in the initial `bash` session, `~/.local/bin` tools aren't on `PATH` until you restart Termux into `zsh`.
  - `~/.zshrc` still loads `ZSH_THEME="robbyrussell"` before Starship immediately replaces the prompt.

### 9. Wayland topbar badge & `GEMINI.md` drift
- **Files:** `dotfiles/quickshell/wayland.qml`, `GEMINI.md`
- **Why:** The Wayland topbar always shows `SWAY` under SwayFX (because both set `SWAYSOCK`), and the Wayland topbar/dock layout has evolved past `GEMINI.md` Rule 4 (extra WM badge, centered clock, topbar volume pill, `margins.top: 12` on dock).

---

## Low Priority — Cleanup, Polish & Maintainability

- **Unpinned remote scripts:** `configure.py` runs `curl ... | bash` against floating `main`/`master` branches for PanVK, SwayFX, Oh My Zsh, and Nerd Font.
- **Leftover C files & missing `-Werror`:** `_build_c_artifact()` leaves `qs_native.c` and `tgui_fix.c` inside `~/.local/lib/`, and compiles `tgui_fix.c` without `-Wall -Wextra -Werror` (unlike CI).
- **Dead QML component:** `dotfiles/quickshell/components/AgendaCard.qml` (129 lines) is unused now that Agenda is merged into `CalendarCard.qml`.
- **Unused `rich` package & noisy banner:** `setup.py` installs `rich` via pip without ever importing it, and `welcome_message()` prints `"[+] Installed"` before installation starts and sleeps 4 seconds.
- **Minor UI/widget polish:** `MediaCard.qml` loops its progress bar every 240s (no track duration parsed in `qs_native.c`), and `notifications.py` labels `app.morphe.android.apps.youtube.music` as `"Music"` and `com.samsung.android.lool` as `"Lool"`.
- **Rust scaffold in Releases:** `.github/workflows/build-qs-native.yml` attaches `qs-native-aarch64-android` to GitHub Releases even though 9/10 subcommands in `daemons/qs-native-rs/` are still stubs.
- **CI gaps:** `.github/workflows/ci.yml` doesn't `py_compile` `benchmarks/*.py` and skips `--zsh`, `--astronvim`, and `--font` in the fake-`HOME` test.
- **Personal cleanup in `$HOME`:** You can delete `~/.basrc` (a manual typo file created when adding Antigravity CLI to `PATH`; `~/.bashrc` already has the export).

---

## Suggested Action Checklist

- [ ] Install `JetBrainsMonoNerdFont-Regular.ttf` (and `-Bold.ttf`) into `~/.local/share/fonts/`, add `fontconfig-utils` to `setup.py --x11`, and run `fc-cache -f`
- [ ] Decide whether `setup.py --x11` should install `chromium` (and `firefox`) or guard `chromium.desktop` deployment in `configure.py`
- [ ] Download `virgl-angle` in `configure_panvk()` so `gpu --virgl` works
- [ ] Add `xorg-xrdb` (and optionally `wl-clipboard`) to `setup.py --x11`
- [ ] Fix `clangd.lua` to use `vim.list_extend(...)`
- [ ] Fix `start-wayland.sh` to use `"$DISPLAY"` and scoped socket cleanup
- [ ] Remove dead `AgendaCard.qml`, unused `rich` pip install, and leftover `~/.local/lib/*.c` copies
- [ ] Sync `README.md` clone branch (`-b GUI` or merge `GUI` -> `main`) and update `GEMINI.md` Rule 4
- [ ] Remove stray `~/.basrc` in your home directory
