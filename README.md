# 📱 termux_reinstall

> Personal quick Termux config for my CS class.

> [!CAUTION]
> **Not ready to be used yet.** Expect rough edges.

Turns a fresh Termux install into a **C/C++ dev environment** (with Python, C#, and Lua LSP support) and an opinionated **TUI + X11/Wayland GUI setup**: zsh, Neovim, tmux, Nerd Font, Hyprland/SwayFX/Sway/bspwm, and Quickshell.

## 📁 Repository Layout

```text
termux_reinstall/
├── main.py            # Interactive Setup/Configure menu & CLI dispatcher
├── setup.py           # Core & X11/Wayland/Hyprland pkg / toolchain installer
├── configure.py       # CLI entrypoint for deploying configs, daemons & GPU stacks
├── configure_lib/     # Modular configure helpers (common, shell, cursor, GUI/Hyprland)
├── daemons/           # Native C helpers (qs_native.c, tgui_fix.c, tgui_evdev_kbd.c, android_egl_probe.c), Go daemon (qs-native-go), wrappers & scripts
├── docs/              # Stack architecture notes (ARCHITECTURE.md for --native-egl + Termux:GUI, TERMUX_GUI_WIDGETS.md)
├── benchmarks/        # Profiling scripts & recorded results (RESULTS.md)
└── .github/workflows/ # CI validation & aarch64-linux-android Go cross-compilation
```

> **Dotfiles:** Zsh/Starship, Tmux, Termux, Lazygit, Neovim, Chromium, X11, Wayland (SwayFX/Sway), Hyprland (`hyprland.lua`), and Quickshell configs now live in the standalone [`daz-9/termux-dotfiles`](https://github.com/daz-9/termux-dotfiles) repository (auto-resolved from `~/projects/termux-dotfiles`, or override via `TERMUX_DOTFILES_DIR` / `TERMUX_DOTFILES_REPO`).

---

## 🚀 Install

> [!IMPORTANT]
> - **Newcomers:** Install the **GitHub release builds** of [Termux](https://github.com/termux/termux-app/releases), [Termux:GUI](https://github.com/termux/termux-gui/releases) (`0.1.6+`, default Wayland `--native-egl` host), and [Termux:X11](https://github.com/termux/termux-x11/releases) (X11 / legacy `--x11` fallback) — do **not** use the Google Play Store builds.
> - **Widgets requirement:** **Shizuku** and **Termux:API** (both the Android app and `termux-api` package) are required for the Quickshell widgets (MediaSession, Focus/DND, Calendar & Agenda, Wi-Fi scan/toggle, system diagnostics, and Android Notifications).
> - **GPU note:** **`--panvk`** (Vulkan/Zink) is specific to **ARM Mali GPUs** (tested on Mali-G68 MC5). By contrast, **`desktop-wayland` (`--native-egl`)** uses Android's own vendor `/system/lib64/lib{EGL,GLESv2}.so` driver for the `swayfx` compositor and does not depend on PanVK; on non-Mali GPUs, skip `--panvk` and either test `--native-egl` with `daemons/native/android_egl_probe.c` or use `desktop-wayland sway` (`pixman`) / `desktop` (X11).

Paste this into a fresh Termux session:

```sh
pkg update && pkg upgrade -y && pkg install git jp2a ncurses-utils python-pip wget -y && git clone -b feat/hyprland-android-native https://github.com/daz-9/termux_reinstall && cd termux_reinstall && python3 main.py
```

Use <kbd>Space</kbd> to select items in the menus and <kbd>Enter</kbd> to confirm.

---

## 🧰 What it does

### Setup

Installs the packages:

| Category | Packages |
|----------|----------|
| C/C++ & Rust | `clang`, `lldb`, `gdb`, `make`, `bear`, `rust`, `xmake` (with custom `br`, `san`, `dbg` plugins & `clangd` templates), `conan` (pip) |
| Editor | `neovim`, `lua55`, `luarocks`, `lua-language-server`, `tree-sitter`, `dotnet-sdk-9.0` + `csharp-ls`, `nodejs` + `basedpyright`, `ruff`, `ripgrep`, `fd`, `fzf`, `lazygit` |
| Shell & CLI | `zsh`, `starship`, `git`, `zip`, `eza`, `yazi`, `zoxide`, `bat`, `glow`, `tmux`, `man`, `manpages`, `fastfetch`, `termux-api`, `rish-shizuku` |
| GitHub | `git`, `git-delta`, `openssh`, `gh` |
| **X11** *(optional in `setup.py`)* | Shared GUI (`x11-repo`, `tur-repo`, `clang`, `libx11`, `libxi`, `libxfixes`, `dbus`, `pulseaudio`, `termux-api`, `rish-shizuku`, `termux-x11-nightly`, `quickshell`, `rofi`, `mesa`, `mesa-demos`, `vulkan-loader-generic`, `vulkan-tools`, `patchelf`, `fontconfig-utils`, `chromium`, `xorg-xcursorgen`) + `bspwm`, `polybar`, `sxhkd`, `fastcompmgr`, `feh`, `xfce4-terminal`, `alacritty`, `virglrenderer-android`, `xorg-xsetroot`, `xorg-xrdb` |
| **Wayland** *(optional in `setup.py`)* | Shared GUI packages above + `sway`, `swaybg`, `foot` |
| **Hyprland** *(optional in `setup.py`)* | Shared GUI packages above + `swaybg`, `foot`, `dbus`, `xorg-xwayland`, `libxkbcommon`, `pixman`, `cairo`, `pango`, `libdrm`, `libinput`, `libseat`, `libzip`, `librsvg`, `libdisplay-info`, `mesa`, `wayland`, `wayland-protocols`, `readline`, `gh` |

Then sets **zsh** as the default shell (only if zsh actually installed).

If a step fails, the script prints why, carries on, and lists every failed step at the end.

### Configure

| Option | What it does |
|--------|--------------|
| **Zsh** | Installs [Oh My Zsh](https://ohmyz.sh/), `zsh-autosuggestions` + `zsh-syntax-highlighting` (plus `git`, `colored-man-pages`), wires up `zoxide`/`fzf`/`bat`/`yazi` (`y` wrapper)/`fastfetch` (skipped inside `tmux`/Neovim), prepends `~/.local/bin` to `PATH`, sets `.NET` env (`~/.dotnet/tools`, `DOTNET_ROOT`, `DOTNET_ROLL_FORWARD=Major`), installs `shell/starship.toml` from [`daz-9/termux-dotfiles`](https://github.com/daz-9/termux-dotfiles) (`xmake`, C, Python, etc.), installs `~/.local/bin/rish`, and adds aliases |
| **Neovim** | Installs [AstroNvim](https://astronvim.com/). Existing configs are backed up to `*.bak`. Uses Termux's native `clangd`, `lua-language-server`, `csharp-ls`, `basedpyright`, and `ruff` instead of Mason ([clangd#1944](https://github.com/clangd/clangd/issues/1944)), configures `nvim-dap` with Termux's native `lldb-dap` for C/C++/Rust debugging (including an `xmake` debug-build launch target), disables Mason auto-installs, fixes Termux italic comment clipping (`termux_cursor.lua`), and includes `tokyonight` + Snacks colorscheme preview |
| **Font** | Installs JetBrainsMono Nerd Font (`~/.termux/font.ttf` & `~/.local/share/fonts/`), Catppuccin Mocha colors (`~/.termux/colors.properties`), and Termux app tweaks (`~/.termux/termux.properties`: `bell-character = ignore`, `hide-soft-keyboard-on-startup`, `volume-keys = volume`, `extra-keys = []`, `disable-hardware-keyboard-shortcuts = false`, `back-key=escape`) |
| **Tmux** | Writes `~/.tmux.conf` (Catppuccin Mocha bar, mouse support, `Ctrl-a`/`Ctrl-b` prefix, `\|`/`-` splits, `Alt+Arrow` pane switching, `vi` copy mode with Android clipboard via `termux-clipboard-set`) |
| **Git** | Configures `git-delta` side-by-side diffs with line numbers, `zdiff3` merge conflicts, and `diff.colorMoved` in `~/.gitconfig`, plus `delta` + Nerd Font icons in `~/.config/lazygit/config.yml` |
| **X11** (`--x11`) | Deploys Catppuccin Mocha configs for `bspwm`, `sxhkd`, `polybar`, X11 `quickshell` (`shell.qml` + `launch.sh` + `components/`), `fastcompmgr`, `rofi`, and `xfce4-terminal` (+ GTK3 scrollbar CSS), builds `TouchDot-Mocha` cursor theme, installs touch-scaled Chromium (`~/.local/bin/chromium`, `CHROMIUM_SCALE`) + Firefox `user.js`, compiles `~/.local/bin/qs-native`, installs `~/.local/bin/rish` + Quickshell helpers (`weather.py`, `android_status.py`, `wifi.py`, `notifications.py`), and writes `~/start-x11.sh` (`desktop`) |
| **Wayland** (`--wayland`) | Deploys Catppuccin Mocha configs for `swayfx`, `sway`, `foot`, and **Wayland-only** `quickshell` (`wayland.qml` + `launch-wayland.sh` + `components/`, without X11 `shell.qml`), builds `TouchDot-Mocha` cursor theme, `~/.local/bin/qs-native`, `~/.local/bin/qs-native-go`, and `~/.local/lib/libtgui_fix.so` (`--tgui` orientation/color shim), installs `rofi` + Chromium/Firefox configs + Quickshell helpers, and writes `~/start-wayland.sh` (`desktop-wayland`, with `--native-egl`, interactive `--touch`/`--mouse` picker, and optional root `tgui-evdev-kbd` hardware keyboard bridge) |
| **Hyprland** (`--hyprland` / `--hypr-android`) | Pulls native Hyprland (`ANativeWindow` + vendor EGL), `hyprctl`, bridge APK, and `hypr-android` launcher from [`daz-9/hyprland-android-native`](https://github.com/daz-9/hyprland-android-native) into `~/.local/hyprland` & `~/.local/bin`, links `/system/lib64/lib{EGL,GLESv2}.so` into `~/.local/lib/android-egl`, and deploys `hyprland.lua`, `hyprland.qml`, and `launch-wayland.sh` from [`daz-9/termux-dotfiles`](https://github.com/daz-9/termux-dotfiles) |
| **PanVK** (`--panvk` / `--gpu`) | *(ARM Mali GPUs only)* Installs Mali PanVK Vulkan ICD + `$PREFIX/lib/panvk-wsi/` symlinks + `~/.local/bin/gpu` & `~/.local/bin/virgl-angle` from [`daz-9/termux-swayfx-panvk`](https://github.com/daz-9/termux-swayfx-panvk) and adds PanVK ICD env exports to `~/.zshrc` and `~/.bashrc` |
| **SwayFX** (`--swayfx`) | *(ARM Mali + PanVK)* Downloads & verifies the prebuilt patched `wlroots 0.20.2` / `scenefx 0.5.0` / `swayfx 0.6.1` release from [`daz-9/termux-swayfx-panvk`](https://github.com/daz-9/termux-swayfx-panvk) into `~/.local` and deploys `~/.config/swayfx/config` & `desktop-wayland` |

#### Custom `xmake` commands

Setup patches `xmake`'s default `c` and `c++` console templates to enable `-Wall -Wextra` and auto-update `compile_commands.json` (for `clangd`), and installs 3 global plugins in `~/.xmake/plugins/`:

| Command | What it does |
|---------|--------------|
| `xmake br [args...]` | Build and run in one step (like `cargo run`) |
| `xmake san [args...]` | Build and run with AddressSanitizer + UndefinedBehaviorSanitizer |
| `xmake dbg [args...]` | Build in debug mode and launch `lldb` |

#### Zsh aliases

| Alias | Runs |
|-------|------|
| `ls` / `ll` / `la` / `tree` | `eza` with icons (`ll`/`la` show git status) |
| `lg` | `lazygit` |
| `v` | `nvim` |
| `cc` | `clang -Wall -Wextra -g` |
| `ccsan` | `clang -Wall -Wextra -g -O1 -fsanitize=address,undefined -fno-omit-frame-pointer` |
| `xcc` | `xmake project -k compile_commands` |

Re-running the Zsh option is safe: nothing gets duplicated in `~/.zshrc`.

---

## ⌨️ Command-line flags

Skip the menus by passing flags (case-insensitive, any number of them):

```sh
python main.py --setup --configure
python setup.py --core --hyprland                              # or --wayland, --x11 (any combination)
python configure.py --zsh --font --tmux --git --astronvim     # also supports --neovim, --termux, --rish, --x11, --wayland, --hyprland, --panvk, --swayfx
hypr-android                                                   # start native Hyprland (ANativeWindow + vendor EGL, 90Hz/60Hz)
desktop                                                        # start X11 (bspwm + Quickshell/Polybar)
desktop-wayland [swayfx|sway] [--native-egl|--tgui|--x11] [--touch|--mouse] [--shoji|--quickshell] [--renderer=pixman|gles2|vulkan]
gpu --check                                                    # verify PanVK Vulkan & Zink OpenGL
```

---

## 🎮 Hardware Acceleration (`--native-egl` & PanVK)

### Wayland `--native-egl` on Termux:GUI *(default for `desktop-wayland`)*

`desktop-wayland` defaults to **`swayfx` + `Termux:GUI` + `--native-egl`**: the compositor renders directly on Android's vendor `/system/lib64/lib{EGL,GLESv2}.so` into zero-copy `AHardwareBuffer`s (`EGLImageKHR` + `EGL_ANDROID_native_fence_sync`) presented via `Termux:GUI`, with zero `glReadPixels` CPU readback.

* **Isolated loader (compositor-only):** `start-wayland.sh` scopes `~/.local/lib/android-egl/` to `swayfx` alone and restores `LD_LIBRARY_PATH` in constructors before `main()`, so Wayland clients (`foot`, `quickshell`, `firefox`, etc.) stay on Termux's Mesa/software stack (Android's `libEGL.so` has no `wayland-egl`).
* **Common launch commands:**
  ```sh
  desktop-wayland                         # default: swayfx --native-egl (prompts touch vs mouse)
  desktop-wayland --native-egl --touch    # direct multi-touch (wlr_touch)
  desktop-wayland --native-egl --mouse    # relative touchpad cursor (wlr_pointer)
  desktop-wayland --tgui                  # Termux:GUI without native EGL
  desktop-wayland --x11                   # legacy nested Termux:X11 (Zink/PanVK)
  ```
* **Hardware keyboard (root):** Because `Termux:GUI 0.1.6` drops `SurfaceView` physical key events, `configure.py --wayland` builds `~/.local/bin/tgui-evdev-kbd` (from [`daemons/native/tgui_evdev_kbd.c`](daemons/native/tgui_evdev_kbd.c)) and `start-wayland.sh` auto-launches it via `su`, forwarding Linux `evdev` keystrokes directly into `wlroots` while Termux:GUI is focused (disable with `SWAYFX_TGUI_EVDEV_KBD=0`).
* **Automatic fallback & verification:** If `/system/lib64/lib{EGL,GLESv2}.so` or the patched `libwlroots` runtime is unavailable, `start-wayland.sh` falls back to `--tgui`. Probe device extensions with `daemons/native/android_egl_probe.c` and benchmark with `benchmarks/profile_native_egl.py`.
* **Full technical reference:** See **[`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md)** (frame lifecycle, env vars, extension table, troubleshooting) and [`benchmarks/RESULTS.md`](benchmarks/RESULTS.md).

### ARM Mali GPU: PanVK + Zink (`--panvk` & `--swayfx`)

The **`--panvk`** and **`--swayfx`** configure options install prebuilt binaries and ICD tooling from [`daz-9/termux-swayfx-panvk`](https://github.com/daz-9/termux-swayfx-panvk) (tested on **Mali-G68 MC5**):

* **Vulkan + OpenGL (`--panvk`):** Installs `panfrost_icd.aarch64.json` + `$PREFIX/lib/panvk-wsi/` symlinks so Vulkan apps use PanVK directly and OpenGL/GLES apps run through Mesa **Zink** (`GALLIUM_DRIVER=zink`).
* **Patched SwayFX (`--swayfx`):** Installs patched `wlroots 0.20.2` + `scenefx 0.5.0` + `swayfx 0.6.1` into `~/.local` supporting both `--native-egl` (zero-copy AHB on Termux:GUI) and `--x11` (`WLR_GLES2_NO_DMABUF=1` damage-clipped `glReadPixels` over Zink/PanVK) with `corner_radius 24` rounded corners.
* **Helper commands:**
  * `gpu --check` — verify PanVK Vulkan device and Zink OpenGL/EGL status
  * `gpu <command>` — launch an app with PanVK + Zink
  * `gpu --virgl <command>` — fallback to legacy VirGL ANGLE (`~/.local/bin/virgl-angle`)

**Not on an ARM Mali GPU (e.g., Snapdragon Adreno, Samsung Xclipse, PowerVR)?**
* **Skip `--panvk`** — all other setup/configure options are GPU-agnostic.
* `--native-egl` uses Android's vendor EGL driver rather than PanVK (verify extension support with `daemons/native/android_egl_probe.c`), or launch Wayland with CPU `pixman` (`desktop-wayland sway`) or X11 (`desktop`).
* On Snapdragon Adreno devices, you can substitute Mesa Turnip (`mesa-vulkan-icd-freedreno` / `freedreno_icd.aarch64.json`) in place of PanVK.

---

## ⚠️ Warning

> [!WARNING]
> Disable the Android physical keyboard shortcuts.

---

## 🧪 Testing in a Fake `HOME`

To test `configure.py` safely without modifying your real dotfiles, point `HOME` to a temporary directory:

```sh
FAKE_HOME=$(mktemp -d)
HOME="$FAKE_HOME" python3 configure.py --zsh --tmux --font --git --astronvim

# Re-run to verify idempotency and check zsh syntax
HOME="$FAKE_HOME" python3 configure.py --zsh
HOME="$FAKE_HOME" zsh -n "$FAKE_HOME/.zshrc"

rm -rf "$FAKE_HOME"
```

**Notes from testing:**
* **Inherited `$ZSH` / `$ZSH_CUSTOM`:** If you run from an active Oh My Zsh session, `$ZSH` is already exported; `configure.py` overrides `ZSH` to `~/.oh-my-zsh` inside the active `HOME` so the installer doesn't abort.
* **`termux-reload-settings`:** Running `--font` still triggers Termux to reload your *real* `~/.termux/` settings, though all downloaded files (`font.ttf`, `colors.properties`) are written into `$FAKE_HOME/.termux/`.
* **`csharp-ls` warning:** Because `.dotnet/tools` lives under `$HOME`, `configure.py` prints a harmless `[!] csharp-ls not found yet` notice in a clean fake `HOME` unless `csharp-ls` is on `PATH`.

---

## 🛠️ Troubleshooting

<details>
<summary><b>Install hangs at "Waiting for headers"</b></summary>

1. Press <kbd>Ctrl</kbd>+<kbd>C</kbd>
2. Run `termux-change-repo` and pick a mirror near you
3. Re-run the installer

</details>
