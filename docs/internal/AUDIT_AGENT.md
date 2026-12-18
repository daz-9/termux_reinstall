# `termux_reinstall` Agent Remediation Spec

> [!NOTE]
> **Historical / Superseded:** Archived point-in-time remediation spec from 2026-12-03 (`GUI` branch, `8b77a9f`). Its actionable findings have since been resolved or superseded by `qs-native-go`, the standalone `termux-dotfiles` extraction, and `hypr-android`. Do not treat this file as an active task list.

- **Target Repo:** `/data/data/com.termux/files/home/termux_reinstall`
- **Audited Ref:** `GUI` (`8b77a9f`)
- **Live Baseline:** Fresh Termux install with `setup.py --core --x11` and `configure.py --zsh --neovim --font --tmux --git --x11 --panvk --swayfx` completed.
- **Mandatory Repo Rule (`GEMINI.md`):** Never hand-edit deployed files in `~/.config/`, `~/.local/`, or `$PREFIX/bin/`. Always edit source files under `dotfiles/`, `daemons/`, `setup.py`, or `configure.py`, then redeploy via `python3 configure.py <flags>`. Never hijack `DISPLAY=:0` or call `am start` during automated tests; use fake `HOME`/`PREFIX` or isolated `DISPLAY=:9` with full cleanup.

---

## Verified Healthy Baseline (Do Not Regress)

- All 69 Termux packages from `setup.py` install cleanly (`man` resolves to `mandoc 1.14.6-8`).
- Native toolchains/LSPs verified working: `clangd 21.1.8`, `lua-language-server 3.19.2`, `csharp-ls 0.16.0` (with `DOTNET_ROOT=$PREFIX/lib/dotnet` + `DOTNET_ROLL_FORWARD=Major`), `basedpyright-langserver`, `ruff`, `rust`, `conan 2.35.0`, `xmake` templates (`$PREFIX/share/xmake/templates/{c,c++}/console/xmake.lua`) + plugins (`br`, `san`, `dbg`).
- Native binaries resolve all `NEEDED` ELF libraries (`missing=[]`): `~/.local/bin/qs-native`, `~/.local/lib/libtgui_fix.so`, `~/.local/bin/swayfx`, `~/.local/lib/libwlroots-0.20.so`, `~/.local/lib/libscenefx-0.5.so`, `$PREFIX/lib/libvulkan_panfrost.so`.
- Live Android bridges verified: `$PREFIX/share/rish-shizuku.dex` mode `0400`; `qs-native media-status`, `qs-native focus-status`, `android_status.py`, `wifi.py`, `notifications.py`, `weather.py`, and `gpu --check` (PanVK Mali-G68 MC5) all succeed.

---

## Actionable Findings

### `[H0]` Nerd Font Not Installed to Fontconfig Paths (Broken Icons/Font in All GUI Apps)
- **Severity:** High
- **Files:**
  - `configure.py:420-432` (`configure_font`)
  - `configure.py:718-779` (`configure_x11`)
  - `setup.py:95-132` (`install_x11`)
- **Root Cause:**
  1. `configure_font()` downloads `JetBrainsMonoNerdFont-Regular.ttf` only to `~/.termux/font.ttf` (used exclusively by the Android Termux terminal app).
  2. `$PREFIX/etc/fonts/fonts.conf` searches `/system/fonts`, `$PREFIX/share/fonts` (only `DejaVu*.ttf` installed), `<dir prefix="xdg">fonts</dir>` (`~/.local/share/fonts`), and `~/.fonts`. Neither `~/.local/share/fonts` nor `~/.fonts` exists on a fresh install, so Fontconfig never discovers `JetBrainsMono Nerd Font`.
  3. `setup.py:install_x11()` does not install `fontconfig-utils`, so `fc-cache`, `fc-match`, and `fc-list` are missing.
  4. `configure_x11()` assumes `JetBrainsMono Nerd Font` is available across Quickshell, Polybar, Rofi, Foot, `xfce4-terminal`, Sway/SwayFX, and LabWC, even if `--font` was not run.
- **Action:**
  1. Add `"fontconfig-utils"` to `_install_packages([...])` in `setup.py:install_x11()`.
  2. Extract a shared helper (e.g. `_install_nerd_font_gui()`) called by both `configure_font()` and `configure_x11()` that copies/downloads `JetBrainsMonoNerdFont-Regular.ttf` (and optionally `JetBrainsMonoNerdFont-Bold.ttf` for bold UI elements) into `~/.local/share/fonts/`, then runs `fc-cache -f` if `shutil.which("fc-cache")` is available.
  3. Update `README.md` (`Font` / `X11`) and Fake-HOME CI checks if needed (skipping network download when font already exists in fake `HOME`).
- **Acceptance Criteria:** `fc-match "JetBrainsMono Nerd Font"` resolves to `JetBrainsMonoNerdFont-Regular.ttf` under `~/.local/share/fonts/`; Nerd Font glyphs render in Quickshell, Polybar, Rofi, Foot, and `xfce4-terminal`.

### `[H1]` Missing Browser Package vs Deployed Chromium Wrapper & `.desktop`
- **Severity:** High
- **Files:**
  - `setup.py:95-132` (`install_x11`)
  - `configure.py:761-765` (`configure_x11`)
  - `daemons/bin/chromium:7-17`
  - `README.md:68`
- **Root Cause:** `configure_x11()` unconditionally deploys `~/.local/bin/chromium`, `~/.local/bin/chromium-browser`, `~/.config/chromium-flags.conf`, `$PREFIX/etc/chromium/default.conf`, and `~/.local/share/applications/chromium.desktop`, while `setup.py` never installs `chromium` (or `firefox`, referenced in `benchmarks/profile_realistic.py`). `~/.local/bin/chromium` exits `127` at runtime and shadows `command -v chromium`.
- **Action:**
  - **Option A (preferred if browser is desired by default):** Add `"chromium"` to `_install_packages([...])` in `setup.py:install_x11()`.
  - **Option B (optional browser):** Keep `chromium` optional, guard `chromium.desktop` deployment in `configure.py` behind checking `$PREFIX/bin/chromium-browser` / `$PREFIX/bin/chromium`, and update `README.md:68` wording from *"installs touch-scaled Chromium"* to *"configures touch-scaled Chromium wrapper (when installed)"*.
- **Acceptance Criteria:** Tapping any Rofi `.desktop` entry deployed by `configure.py` launches an installed binary; `README.md` matches actual behavior.

### `[H2]` `gpu --virgl` Fails Due to Missing `~/.local/bin/virgl-angle`
- **Severity:** High
- **Files:**
  - `configure.py:687-701` (`configure_panvk`)
  - Upstream script installed at `~/.local/bin/gpu:76-88`
- **Root Cause:** `configure_panvk()` downloads `bin/gpu` from `daz-9/termux-swayfx-panvk` but not `bin/virgl-angle`. `gpu --virgl <cmd>` runs `"$SCRIPT_DIR/virgl-angle" start` under `set -euo pipefail` and fails with `No such file or directory`.
- **Action:** In `configure.py:configure_panvk()`, also download `{SWAYFX_PANVK_RAW}/bin/virgl-angle` to `~/.local/bin/virgl-angle` (`chmod 0755`, atomic `.tmp` + `mv`) if present upstream, or verify/fix upstream `bin/gpu`.
- **Acceptance Criteria:** `~/.local/bin/virgl-angle` exists and is executable (`0755`), or `gpu --virgl` works without missing-file errors.

### `[H3]` Upstream Quickshell Qt ABI Mismatch (External / Monitor Only)
- **Severity:** High (External)
- **Evidence:** `$TMPDIR/quickshell-wayland.log:1` — `Quickshell was built against Qt 6.12.0 but the system has updated to Qt 6.12.1 without rebuilding the package.`
- **Action:** Do not hack around in QML. Track upstream `x11-repo` rebuild of `quickshell` against Qt `6.12.1`, or document local rebuild fallback if segfaults occur.

### `[H4]` `README.md` Clone Command Targets Pre-GUI `main` Branch
- **Severity:** High (Docs / Onboarding)
- **Files:** `README.md:34`
- **Root Cause:** `origin/HEAD -> origin/main` (`36a23e3`) is 18 commits behind `GUI` (`8b77a9f`). Copy-pasting `README.md:34` clones the wrong codebase.
- **Action:** Update `README.md:34` to `git clone -b GUI https://github.com/daz-9/termux_reinstall` until `GUI` is merged into `main`.

---

### `[M1]` Missing `xorg-xrdb` Prevents `~/.Xresources` From Loading
- **Severity:** Medium
- **Files:** `setup.py:100-131`, `dotfiles/x11/bspwm/bspwmrc:7`
- **Root Cause:** `bspwmrc` invokes `xrdb -merge "$HOME/.Xresources"`, but `xorg-xrdb` is absent from `install_x11()`.
- **Action:** Add `"xorg-xrdb"` to `install_x11()` in `setup.py` (and optionally `"wl-clipboard"` for Wayland/Neovim clipboard parity).
- **Acceptance Criteria:** `command -v xrdb` succeeds on fresh install.

### `[M2]` AstroNvim `clangd.lua` Overwrites `opts.servers` + `astrocommunity.pack.lua` Mason Conflict
- **Severity:** Medium
- **Files:**
  - `dotfiles/nvim/astronvim/clangd.lua:4-8`
  - `dotfiles/nvim/astronvim/community.lua:8`
  - `configure.py:493-508`
- **Root Cause:**
  1. `clangd.lua` uses static table `opts = { servers = { "clangd" } }`, which replaces `opts.servers` via `vim.tbl_deep_extend("force", ...)` instead of extending it.
  2. `community.lua` imports `astrocommunity.pack.lua`, adding glibc `lua-language-server` and `stylua` to Mason's `ensure_installed`.
  3. `configure_vim_astrovim()` does not bootstrap Lazy plugins.
- **Action:**
  1. Rewrite `dotfiles/nvim/astronvim/clangd.lua` to match `lua_ls.lua`:
     ```lua
     return {
       "AstroNvim/astrolsp",
       ---@type AstroLSPOpts
       opts = function(_, opts)
         opts.servers = vim.list_extend(opts.servers or {}, { "clangd" })
       end,
     }
     ```
  2. Audit `astrocommunity.pack.lua` in `community.lua`: either remove it (since `lua_ls.lua` already enables native `lua_ls`) or override `mason-tool-installer` `ensure_installed` to strip incompatible glibc tools.
  3. Optionally add a headless plugin sync step or document first-launch bootstrap.
- **Acceptance Criteria:** `opts.servers` contains all four native servers (`clangd`, `csharp_ls`, `lua_ls`, `basedpyright`, `ruff`) regardless of spec load order.

### `[M3]` `start-wayland.sh` Hardcodes `:0` and Uses Broad Socket Wildcards
- **Severity:** Medium
- **Files:** `dotfiles/wayland/start-wayland.sh:6,42,56,137,139`
- **Root Cause:** Lines 137 & 139 pass literal `:0` to `termux-x11` instead of `"$DISPLAY"`. Lines 42 & 56 run `rm -f "$XDG_RUNTIME_DIR"/.X11-unix/X*` unconditionally, which deletes sockets of concurrent isolated displays (e.g. `:9`).
- **Action:**
  - Replace `termux-x11 :0` with `termux-x11 "$DISPLAY"`.
  - Scope X11 socket cleanup to `DISP_NUM="${DISPLAY#:}"` (`"$XDG_RUNTIME_DIR/.X11-unix/X${DISP_NUM}"` and `"$XDG_RUNTIME_DIR/.X${DISP_NUM}-lock"`).
- **Acceptance Criteria:** `bash -n` and `shellcheck -S warning` pass; launching with `DISPLAY=:9` does not remove `:0` sockets (and vice versa).

### `[M4]` Shell RC Asymmetries (`~/.zshrc` vs `~/.bashrc`)
- **Severity:** Medium
- **Files:** `configure.py:215-257,328-354,699-700`
- **Root Cause:**
  1. `configure_zsh()` unconditionally appends `PANVK_ENV_ZSH` even when `--panvk` was not requested.
  2. `~/.local/bin` and `~/.dotnet/tools` are not added to `~/.bashrc`, leaving tools off `PATH` in the active `bash` session immediately after `main.py` completes.
  3. `ZSH_THEME="robbyrussell"` remains enabled in `~/.zshrc` even though Starship replaces the prompt.
- **Action:**
  1. Remove `_append_zshrc_block(PANVK_ENV_MARKER, ...)` from `configure_zsh()` (keep it only in `configure_panvk()`).
  2. Add a guarded `PATH` block for `~/.local/bin` and `~/.dotnet/tools` to `~/.bashrc` (or print a clear `exec zsh` reminder).
  3. Set `ZSH_THEME=""` in `~/.zshrc` during `configure_zsh()` when Starship is configured.
- **Acceptance Criteria:** `HOME="$FAKE_HOME" zsh -n "$FAKE_HOME/.zshrc"` passes; re-running `configure.py --zsh --panvk` is idempotent.

### `[M5]` Wayland Topbar WM Badge & `GEMINI.md` Rule 4 Drift
- **Severity:** Medium
- **Files:** `dotfiles/quickshell/wayland.qml:376-432,652-666`, `dotfiles/wayland/start-wayland.sh`, `GEMINI.md:59-68`
- **Root Cause:** `wayland.qml:425` hardcodes `root.isSway ? "SWAY" : "LABWC"`, displaying `"SWAY"` under `swayfx`. `GEMINI.md` Rule 4 no longer matches the actual Wayland topbar/dock layout (`wmPill`, centered `clockPill`, topbar volume, `dockWindow.margins.top: 12`, spacer-as-toggle).
- **Action:**
  - Export `DESKTOP_WM="$WM"` (or `SWAYFX=1`) from `start-wayland.sh` and render `"SWAYFX"` in `wayland.qml:425` when running SwayFX.
  - Update `GEMINI.md` Rule 4 to reflect the current Wayland bar and dock design.

---

### `[L1]` Build Hygiene & Remote Script Pinning
- **Severity:** Low
- **Files:** `configure.py:58-77,687-715,730`
- **Action:**
  - In `_build_c_artifact()`, compile directly from `_asset_path(*src_rel)` instead of leaving `qs_native.c` / `tgui_fix.c` copies inside `~/.local/lib/`.
  - Add `"-Wall", "-Wextra", "-Werror"` to `tgui_fix.c` cflags at `configure.py:730` to match `.github/workflows/ci.yml:81`.
  - Pin `SWAYFX_PANVK_RAW` to a release tag or commit SHA rather than floating `main` when stabilizing releases.

### `[L2]` Dead Component `AgendaCard.qml`
- **Severity:** Low
- **Files:** `dotfiles/quickshell/components/AgendaCard.qml`, `dotfiles/quickshell/components/qmldir:11`
- **Action:** Delete `AgendaCard.qml` and remove line 11 (`AgendaCard 1.0 AgendaCard.qml`) from `qmldir` (CI verifies `qmldir` matches `*.qml` 1:1).

### `[L3]` Unused `rich` Install & Premature `setup.py` Banner
- **Severity:** Low
- **Files:** `setup.py:39-50,309`
- **Action:** Remove `rich` from `pip install rich colorama==0.4.6`; remove or move the `"[+] Installed"` banner and `sleep(2)` delays in `welcome_message()`.

### `[L4]` Widget Polish (`MediaCard.qml` Duration & `notifications.py` App Labels)
- **Severity:** Low
- **Files:** `daemons/native/qs_native.c:1084-1353`, `dotfiles/quickshell/components/MediaCard.qml:108-116,328-336`, `daemons/scripts/quickshell/notifications.py:14-39`
- **Action:**
  - Optionally parse duration metadata in `qs_native.c` (if available in `dumpsys media_session`) to replace the hardcoded `240s` modulo progress bar in `MediaCard.qml`.
  - Sync `_APP_NAMES` and filtered tokens (`"music"`, `"vpn"`, `"scloud"`, etc.) in `notifications.py` with `app_label_for()` in `qs_native.c`, adding `app.morphe.android.apps.youtube.music -> "YT Music"`, `com.google.android.apps.youtube.music -> "YT Music"`, and `com.samsung.android.lool -> "Device Care"`.

### `[L5]` Rust Scaffold Release Workflow Prematurely Publishes Stub Binary
- **Severity:** Low
- **Files:** `.github/workflows/build-qs-native.yml:91-95`
- **Action:** Gate the `Attach binary to GitHub Release` step behind completion of the Rust port (or mark artifact name with `-experimental`) until all 10 `qs-native` subcommands are implemented.

### `[L6]` Expand CI Validation Coverage
- **Severity:** Low
- **Files:** `.github/workflows/ci.yml:49,115-151`
- **Action:**
  - Include `glob.glob("benchmarks/*.py")` in the `py_compile` check.
  - Add unit test coverage for `_configure_termux_properties()` and `--zsh` idempotency in the Fake-HOME job.

---

## Verification Commands (Run After Fixes)

```bash
# 1. Python syntax & CLI flag validation
python3 -c '
import glob, py_compile
for f in ["main.py", "setup.py", "configure.py"] + glob.glob("daemons/**/*.py", recursive=True) + glob.glob("benchmarks/*.py"):
    py_compile.compile(f, doraise=True)
print("Python compile OK")
'

# 2. Shell syntax check
for s in daemons/bin/chromium daemons/bin/rish dotfiles/quickshell/launch.sh dotfiles/quickshell/launch-wayland.sh dotfiles/wayland/labwc/autostart dotfiles/wayland/start-wayland.sh dotfiles/x11/bspwm/bspwmrc dotfiles/x11/polybar/battery.sh dotfiles/x11/polybar/launch.sh dotfiles/x11/start-x11.sh; do
  bash -n "$s"
done

# 3. C strict compile check
clang -O2 -Wall -Wextra -Werror daemons/native/qs_native.c -o "$TMPDIR/qs-native-test" -lm -lX11 -lXi -lXfixes
clang -shared -fPIC -O2 -Wall -Wextra -Werror daemons/native/tgui_fix.c -o "$TMPDIR/libtgui_fix_test.so" -ldl
rm -f "$TMPDIR/qs-native-test" "$TMPDIR/libtgui_fix_test.so"

# 4. QML / qmldir consistency check (mirrors CI)
python3 -c '
import glob, os, re
comp_dir = "dotfiles/quickshell/components"
declared = {l.split()[-1] for l in open(f"{comp_dir}/qmldir") if l.strip() and not l.strip().startswith("#")}
actual = {os.path.basename(p) for p in glob.glob(f"{comp_dir}/*.qml")}
assert declared == actual, f"qmldir mismatch: {declared ^ actual}"
for p in glob.glob("dotfiles/quickshell/**/*.qml", recursive=True):
    t = open(p).read()
    assert not re.findall(r"__[A-Z0-9_]+__", t), p
    assert t.count("{") == t.count("}"), p
print("QML & qmldir OK")
'

# 5. Fake-HOME deployment & idempotency test
FAKE_HOME="$(mktemp -d)" && FAKE_PREFIX="$(mktemp -d)"
mkdir -p "$FAKE_HOME/.local/share/wallpapers" "$FAKE_PREFIX/share" "$FAKE_PREFIX/bin"
printf 'stub' > "$FAKE_HOME/.local/share/wallpapers/wallpaper.jpg"
printf 'stub' > "$FAKE_PREFIX/share/rish-shizuku.dex"
HOME="$FAKE_HOME" PREFIX="$FAKE_PREFIX" python3 configure.py --tmux --git --x11
HOME="$FAKE_HOME" PREFIX="$FAKE_PREFIX" python3 configure.py --tmux --git --x11
rm -rf "$FAKE_HOME" "$FAKE_PREFIX"
```
