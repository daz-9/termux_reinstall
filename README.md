# 📱 termux_reinstall

> Personal quick Termux config for my CS class.

> [!CAUTION]
> **Not ready to be used yet.** Expect rough edges.

Turns a fresh Termux install into a **C/C++ dev environment** (with Python, C#, and Lua LSP support) and an opinionated **TUI + X11/Wayland GUI setup**: zsh, Neovim, tmux, Nerd Font, Sway/LabWC/bspwm, and Quickshell.

## 📁 Repository Layout

```text
termux_reinstall/
├── main.py            # Interactive Setup/Configure menu & CLI dispatcher
├── setup.py           # Core & X11/Wayland pkg / toolchain installer
├── configure.py       # Builds native binaries/cursors, installs PanVK/SwayFX releases, & deploys assets below
├── daemons/           # Native C helpers (qs_native.c, tgui_fix.c, tgui_evdev_kbd.c, android_egl_probe.c), Go daemon (qs-native-go), wrappers & scripts
├── dotfiles/          # Zsh/Starship, Tmux, Termux, Lazygit, Neovim, Chromium, X11, Wayland (SwayFX/Sway/LabWC), & Quickshell configs
├── docs/              # Stack architecture notes (ARCHITECTURE.md)
├── benchmarks/        # Profiling scripts & recorded results (RESULTS.md)
└── .github/workflows/ # CI validation & aarch64-linux-android Go cross-compilation
```

---

## 🚀 Install

> [!IMPORTANT]
> - **Newcomers:** Install the **GitHub release builds** of both [Termux](https://github.com/termux/termux-app/releases) and [Termux:X11](https://github.com/termux/termux-x11/releases) (do **not** use the Google Play Store builds).
> - **Widgets requirement:** **Shizuku** and **Termux:API** (both the Android app and `termux-api` package) are required for the Quickshell widgets (MediaSession, Focus/DND, Calendar & Agenda, Wi-Fi scan/toggle, system diagnostics, and Android Notifications).
> - **GPU note:** The **PanVK** (`--panvk`) and **SwayFX** (`--swayfx`) options are specific to **ARM Mali GPUs** (tested on Mali-G68 MC5). On Snapdragon/Adreno or other GPUs, skip those two options and use `desktop-wayland sway` (`pixman`) or `desktop` (X11).

Paste this into a fresh Termux session:

```sh
pkg update && pkg upgrade -y && pkg install git jp2a ncurses-utils python-pip wget -y && git clone https://github.com/daz-9/termux_reinstall && cd termux_reinstall && python3 main.py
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
| **Wayland** *(optional in `setup.py`)* | Shared GUI packages above + `sway`, `swaybg`, `labwc`, `foot` |

Then sets **zsh** as the default shell (only if zsh actually installed).

If a step fails, the script prints why, carries on, and lists every failed step at the end.

### Configure

| Option | What it does |
|--------|--------------|
| **Zsh** | Installs [Oh My Zsh](https://ohmyz.sh/), `zsh-autosuggestions` + `zsh-syntax-highlighting` (plus `git`, `colored-man-pages`), wires up `zoxide`/`fzf`/`bat`/`yazi` (`y` wrapper)/`fastfetch` (skipped inside `tmux`/Neovim), prepends `~/.local/bin` to `PATH`, sets `.NET` env (`~/.dotnet/tools`, `DOTNET_ROOT`, `DOTNET_ROLL_FORWARD=Major`), installs [`dotfiles/shell/starship.toml`](dotfiles/shell/starship.toml) (`xmake`, C, Python, etc.), installs `~/.local/bin/rish`, and adds aliases |
| **Neovim** | Installs [AstroNvim](https://astronvim.com/). Existing configs are backed up to `*.bak`. Uses Termux's native `clangd`, `lua-language-server`, `csharp-ls`, `basedpyright`, and `ruff` instead of Mason ([clangd#1944](https://github.com/clangd/clangd/issues/1944)), configures `nvim-dap` with Termux's native `lldb-dap` for C/C++/Rust debugging (including an `xmake` debug-build launch target), disables Mason auto-installs, fixes Termux italic comment clipping (`termux_cursor.lua`), and includes `tokyonight` + Snacks colorscheme preview |
| **Font** | Installs JetBrainsMono Nerd Font (`~/.termux/font.ttf` & `~/.local/share/fonts/`), Catppuccin Mocha colors (`~/.termux/colors.properties`), and Termux app tweaks (`~/.termux/termux.properties`: `bell-character = ignore`, `hide-soft-keyboard-on-startup`, `volume-keys = volume`, `extra-keys = []`, `disable-hardware-keyboard-shortcuts = false`, `back-key=escape`) |
| **Tmux** | Writes `~/.tmux.conf` (Catppuccin Mocha bar, mouse support, `Ctrl-a`/`Ctrl-b` prefix, `\|`/`-` splits, `Alt+Arrow` pane switching, `vi` copy mode with Android clipboard via `termux-clipboard-set`) |
| **Git** | Configures `git-delta` side-by-side diffs with line numbers, `zdiff3` merge conflicts, and `diff.colorMoved` in `~/.gitconfig`, plus `delta` + Nerd Font icons in `~/.config/lazygit/config.yml` |
| **X11** (`--x11`) | Deploys Catppuccin Mocha configs for `bspwm`, `sxhkd`, `polybar`, X11 `quickshell` (`shell.qml` + `launch.sh` + `components/`), `fastcompmgr`, `rofi`, and `xfce4-terminal` (+ GTK3 scrollbar CSS), builds `TouchDot-Mocha` cursor theme, installs touch-scaled Chromium (`~/.local/bin/chromium`, `CHROMIUM_SCALE`) + Firefox `user.js`, compiles `~/.local/bin/qs-native`, installs `~/.local/bin/rish` + Quickshell helpers (`weather.py`, `android_status.py`, `wifi.py`, `notifications.py`), and writes `~/start-x11.sh` (`desktop`) |
| **Wayland** (`--wayland`) | Deploys Catppuccin Mocha configs for `swayfx`, `sway`, `labwc`, `foot`, and **Wayland-only** `quickshell` (`wayland.qml` + `launch-wayland.sh` + `components/`, without X11 `shell.qml`), builds `TouchDot-Mocha` cursor theme, `~/.local/bin/qs-native`, and `~/.local/lib/libtgui_fix.so` (`--tgui` orientation/color shim), installs `rofi` + Chromium/Firefox configs + Quickshell helpers, and writes `~/start-wayland.sh` (`desktop-wayland`, with `--native-egl`, interactive `--touch`/`--mouse` picker, and optional root `tgui-evdev-kbd` hardware keyboard bridge) |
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
python setup.py --core --wayland                               # or --x11 (or both)
python configure.py --zsh --font --tmux --git --astronvim     # also supports --neovim, --termux, --rish, --x11, --wayland, --panvk, --swayfx
desktop                                                        # start X11 (bspwm + Quickshell/Polybar)
desktop-wayland [swayfx|sway|labwc] [--native-egl|--tgui|--x11] [--touch|--mouse] [--renderer=pixman|gles2|vulkan]
gpu --check                                                    # verify PanVK Vulkan & Zink OpenGL
```

---

## 🎮 Hardware Acceleration (ARM Mali GPU Specific)

The **`--panvk`** and **`--swayfx`** configure options are tailored for **ARM Mali GPUs** (Valhall / CSF, tested on **Mali-G68 MC5**) using prebuilt binaries and ICD tooling from [`daz-9/termux-swayfx-panvk`](https://github.com/daz-9/termux-swayfx-panvk):

* **Vulkan + OpenGL (`--panvk`):** Installs `panfrost_icd.aarch64.json` + `$PREFIX/lib/panvk-wsi/` symlinks so Vulkan apps use PanVK directly and OpenGL/GLES apps run through Mesa **Zink** (`GALLIUM_DRIVER=zink`).
* **SwayFX over Zink/PanVK (`--swayfx`):** Uses patched `wlroots 0.20.2` + `scenefx 0.5.0` with `WLR_GLES2_NO_DMABUF=1` (damage-clipped `glReadPixels` readback) to avoid PanVK's AHB DMA-BUF `SYNC_FD` crash while enabling `corner_radius 24` rounded corners (blur and shadows disabled for performance).
* **SwayFX Native EGL on Termux:GUI (default for `desktop-wayland` / `--native-egl`):** Uses isolated Android Mali native EGL + zero-copy `AHardwareBuffer` (`EGLImageKHR` + `EGL_ANDROID_native_fence_sync`) on the `Termux:GUI` backend. Pass `--x11` for legacy Termux:X11 (Zink/PanVK) or `--tgui` for standard Termux:GUI without native EGL.
  * **Input modes:** Prompts interactively (`↑`/`↓` or `j`/`k`) for **Direct Touchscreen** (`--touch`, default `wlr_touch`) vs **Mouse / Touchpad** (`--mouse`), or set `SWAYFX_TGUI_TOUCH_MODE=touch|mouse`.
  * **Hardware keyboard (root):** Because the released `Termux:GUI 0.1.6` APK drops `SurfaceView` physical key events, `configure.py --wayland` builds `~/.local/bin/tgui-evdev-kbd` (from [`daemons/native/tgui_evdev_kbd.c`](daemons/native/tgui_evdev_kbd.c)) and `start-wayland.sh` auto-launches it via `su`, forwarding Linux `evdev` keystrokes over a local Unix socket directly into `wlroots` while Termux:GUI is focused (disable with `SWAYFX_TGUI_EVDEV_KBD=0`).
  * **Details:** See [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md) and [`benchmarks/RESULTS.md`](benchmarks/RESULTS.md).
* **Helper commands:**
  * `gpu --check` — verify PanVK Vulkan device and Zink OpenGL/EGL status
  * `gpu <command>` — launch an app with PanVK + Zink
  * `gpu --virgl <command>` — fallback to legacy VirGL ANGLE (`~/.local/bin/virgl-angle`)

**Not on an ARM Mali GPU (e.g., Snapdragon Adreno, Samsung Xclipse, PowerVR)?**
* **Skip `--panvk` and `--swayfx`** — all other setup/configure options are GPU-agnostic.
* Launch Wayland with the CPU `pixman` renderer (`desktop-wayland sway` or `desktop-wayland labwc`) or use X11 (`desktop`, where Quickshell runs in software mode).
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
