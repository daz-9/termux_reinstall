#!/usr/bin/env python3
"""Install Termux packages, toolchains, xmake plugins, and native LSP servers."""

import os
import shutil
import subprocess
import sys

from configure_lib.common import SETUP_MENU, render_progress

# Everything that failed gets collected here and printed at the end
failures: list[str] = []
_repos_updated = False
_x11_repo_ready = False

DPKG_OPTS = ["-o", "Dpkg::Options::=--force-confdef", "-o", "Dpkg::Options::=--force-confold"]
NONINTERACTIVE_ENV = {**os.environ, "DEBIAN_FRONTEND": "noninteractive"}


def run(cmd, desc: str) -> bool:
    """Run a command, report failure to the user and keep going. Returns True on success."""
    try:
        subprocess.run(cmd, shell=isinstance(cmd, str), check=True, env=NONINTERACTIVE_ENV)
        return True
    except (subprocess.CalledProcessError, OSError) as e:
        print(f"[-] {desc} failed: {e}")
        failures.append(desc)
        return False


def print_summary():
    """Print a final report of any steps that failed during setup."""
    if not failures:
        print("\n[+] Setup finished with no errors")
        return
    print(f"\n[!] Setup finished with {len(failures)} problem(s):")
    for f in failures:
        print(f"    - {f}")


# --- Package Installation ----------------------------------------------------

def _ensure_repos(gui: bool = False) -> None:
    """Enable required Termux repos and run pkg update/upgrade at most once per run."""
    global _repos_updated, _x11_repo_ready
    if gui and not _x11_repo_ready:
        repos = "x11-repo tur-repo" if not _repos_updated else "x11-repo"
        run(f"pkg install {repos} -y", f"installing {repos}")
        _x11_repo_ready = True
    elif not _repos_updated:
        run("pkg install tur-repo -y", "installing tur-repo")
    if not _repos_updated:
        run(["pkg", "update", "-y"], "pkg update")
        run(["pkg", "upgrade", "-y", *DPKG_OPTS], "pkg upgrade")
        _repos_updated = True


def initialize_pkg():
    """Enable repos and update Termux package lists once."""
    _ensure_repos(gui=False)


def _install_packages(packages: list[str]):
    """Bulk-install apt packages, falling back to per-package pkg installs on failure."""
    packages = list(dict.fromkeys(packages))  # dedupe, keep order
    packages_str = " ".join(packages)

    # pkg takes much longer than apt for bulk installs, so try apt first
    try:
        subprocess.run(["apt", "install", "-y", *DPKG_OPTS, *packages], check=True, env=NONINTERACTIVE_ENV)
        return
    except (subprocess.CalledProcessError, OSError):
        print("[-] apt install failed, falling back to installing one by one with pkg...")

    # One bad package makes bulk install fail; install individually to isolate failures
    for pkg in packages:
        run(f"pkg install {pkg} -y", f"installing {pkg}")


def install_required_apps():
    """Install core CLI, C/C++ toolchain, Neovim, and GitHub packages."""
    _ensure_repos(gui=False)

    _install_packages([
        # Base / shell
        "curl", "wget", "ncurses-utils",
        "fastfetch", "zip", "git", "zsh", "starship", "eza", "yazi", "zoxide",
        "bat", "glow", "tmux", "man", "manpages", "termux-api", "rish-shizuku",
        # C/C++ toolchain
        "clang", "lldb", "gdb", "make", "bear", "xmake",
        # Neovim + pickers + native LSP runtimes
        "neovim", "lua55", "luarocks", "lua-language-server", "tree-sitter",
        "ruff", "ripgrep", "fd", "fzf", "lazygit",
        # GitHub / Git
        "git-delta", "openssh", "gh",
    ])


GUI_COMMON_PACKAGES = [
    "clang",
    "golang",
    "ecj",
    "dx",
    "dbus",
    "pulseaudio",
    "termux-api",
    "rish-shizuku",
    "quickshell",
    "rofi",
    "mesa",
    "vulkan-loader-generic",
    "vulkan-tools",
    "patchelf",
    "fontconfig-utils",
    "xorg-xcursorgen",
]


def _install_gui_packages(extra: list[str]) -> int:
    """Enable x11-repo/tur-repo (once per run) and install common GUI dependencies plus stack-specific packages."""
    _ensure_repos(gui=True)
    _install_packages(GUI_COMMON_PACKAGES + extra)
    return 0


def install_wayland() -> int:
    """Install Termux Wayland (sway, swaybg, foot) and Quickshell stack."""
    return _install_gui_packages([
        "sway",
        "swaybg",
        "foot",
    ])


def install_hyprland() -> int:
    """Install Termux runtime packages for native Hyprland (hyprland-android-native) + Quickshell."""
    return _install_gui_packages([
        "swaybg",
        "foot",
        "dbus",
        "xorg-xwayland",
        "libxkbcommon",
        "pixman",
        "cairo",
        "pango",
        "libdrm",
        "libinput",
        "libseat",
        "libzip",
        "librsvg",
        "libdisplay-info",
        "mesa",
        "wayland",
        "wayland-protocols",
        "readline",
        "gh",
    ])


# --- Xmake & LSP Tooling -----------------------------------------------------

XMAKE_PLUGINS = {
    "br": """task("br")
    set_category("plugin")
    on_run(function ()
        import("core.base.option")
        import("core.project.config")
        config.load()
        local cur_policies = config.get("policies") or ""
        if cur_policies:find("sanitizer") then
            os.exec("xmake f -q --policies=")
        end
        os.exec("xmake build")
        local args = {"run"}
        for _, a in ipairs(option.get("arguments") or {}) do
            table.insert(args, a)
        end
        os.execv("xmake", args)
    end)
    set_menu {
        usage = "xmake br [arguments...]",
        description = "Build and run the target in one step (like cargo run).",
        options = {
            {nil, "arguments", "vs", nil, "Arguments passed to the target binary."}
        }
    }
""",
    "san": """task("san")
    set_category("plugin")
    on_run(function ()
        import("core.base.option")
        import("core.project.config")
        config.load()
        local cur_policies = config.get("policies") or ""
        if config.get("mode") ~= "debug" or not cur_policies:find("sanitizer%.address") then
            os.exec("xmake f -q -m debug --policies=build.sanitizer.address,build.sanitizer.undefined")
        end
        os.exec("xmake build")
        local args = {"run"}
        for _, a in ipairs(option.get("arguments") or {}) do
            table.insert(args, a)
        end
        os.execv("xmake", args)
    end)
    set_menu {
        usage = "xmake san [arguments...]",
        description = "Build and run with AddressSanitizer + UndefinedBehaviorSanitizer.",
        options = {
            {nil, "arguments", "vs", nil, "Arguments passed to the target binary."}
        }
    }
""",
    "dbg": """task("dbg")
    set_category("plugin")
    on_run(function ()
        import("core.base.option")
        import("core.project.config")
        config.load()
        if config.get("mode") ~= "debug" or (config.get("policies") and config.get("policies") ~= "") then
            os.exec("xmake f -q -m debug --policies=")
        end
        os.exec("xmake build")
        local args = {"run", "-d"}
        for _, a in ipairs(option.get("arguments") or {}) do
            table.insert(args, a)
        end
        os.execv("xmake", args)
    end)
    set_menu {
        usage = "xmake dbg [arguments...]",
        description = "Build in debug mode and launch interactive debugger (lldb).",
        options = {
            {nil, "arguments", "vs", nil, "Arguments passed to the target binary."}
        }
    }
""",
}


def install_xmake():
    """Install xmake, patch C/C++ console templates, and install custom plugins."""
    if shutil.which("xmake"):
        print("[+] xmake already installed, skipping")
    else:
        print("[*] xmake not found, installing...")
        run("pkg install xmake -y", "installing xmake")

    # Patch xmake's default C/C++ console templates so `xmake create` auto-updates compile_commands.json & enables warnings
    prefix = os.environ.get("PREFIX", "/data/data/com.termux/files/usr")
    rule = 'add_rules("plugin.compile_commands.autoupdate", {outputdir = "."})\nset_warnings("all", "extra")'
    for lang in ("c", "c++"):
        tpl = os.path.join(prefix, f"share/xmake/templates/{lang}/console/xmake.lua")
        if os.path.exists(tpl):
            try:
                text = open(tpl).read()
                if "plugin.compile_commands.autoupdate" not in text:
                    text = text.replace(
                        'add_rules("mode.debug", "mode.release")',
                        f'add_rules("mode.debug", "mode.release")\n{rule}',
                        1,
                    )
                    with open(tpl, "w") as f:
                        f.write(text)
                    print(f"[+] patched xmake {lang} template (compile_commands + warnings)")
            except OSError as e:
                print(f"[-] patching xmake {lang} template failed: {e}")

    # Install custom xmake plugins (xmake br, xmake san, xmake dbg)
    plugins_root = os.path.expanduser("~/.xmake/plugins")
    for name, code in XMAKE_PLUGINS.items():
        try:
            pdir = os.path.join(plugins_root, name)
            os.makedirs(pdir, exist_ok=True)
            with open(os.path.join(pdir, "xmake.lua"), "w") as f:
                f.write(code)
            print(f"[+] installed xmake plugin: xmake {name}")
        except OSError as e:
            print(f"[-] installing xmake plugin {name} failed: {e}")
            failures.append(f"installing xmake {name} plugin")


def install_csharp_ls():
    """Install csharp-ls 0.16.0 as a .NET global tool (compatible with Termux .NET 9)."""
    tool_bin = os.path.expanduser("~/.dotnet/tools/csharp-ls")
    if shutil.which("csharp-ls") or os.path.exists(tool_bin):
        print("[+] csharp-ls already installed, skipping")
        return
    if not shutil.which("dotnet"):
        print("[-] dotnet not found, skipping csharp-ls install")
        failures.append("csharp-ls skipped: dotnet not installed")
        return
    print("[*] csharp-ls not found, installing via dotnet tool...")
    run("dotnet tool install --global csharp-ls --version 0.16.0", "installing csharp-ls")


def install_rust() -> int:
    """Install the Rust toolchain (optional)."""
    _install_packages(["rust"])
    return 0


def install_dotnet() -> int:
    """Install .NET 9 SDK and csharp-ls 0.16.0 (optional)."""
    _install_packages(["dotnet-sdk-9.0"])
    install_csharp_ls()
    return 0


def install_chromium() -> int:
    """Install Chromium from tur-repo (optional)."""
    _ensure_repos(gui=False)
    _install_packages(["chromium"])
    return 0


def install_basedpyright():
    """Install basedpyright via pip for Python type checking in Neovim."""
    if shutil.which("basedpyright-langserver"):
        print("[+] basedpyright already installed, skipping")
        return
    print("[*] basedpyright not found, installing via pip...")
    run("python -m pip install basedpyright", "installing basedpyright")


def install_conan() -> int:
    """Install Conan C/C++ package manager via pip (optional)."""
    if shutil.which("conan"):
        print("[+] conan already installed, skipping")
        return 0
    print("[*] conan not found, installing via pip...")
    return 0 if run("python -m pip install conan", "installing conan") else 1


def clean_up():
    """Reload Termux settings and set zsh as the default login shell."""
    run("termux-reload-settings", "termux-reload-settings")
    # Only switch shell if zsh actually got installed, otherwise the user gets locked into a missing shell
    if shutil.which("zsh"):
        run("chsh -s zsh", "setting zsh as default shell")  # from official Termux zsh docs
    else:
        print("[-] zsh is not installed, not changing the default shell")
        failures.append("zsh missing, default shell not changed")


# --- Entry Point -------------------------------------------------------------

def setup_core() -> int:
    """Run core Termux package, toolchain, xmake, and LSP setup."""
    initialize_pkg()

    install_required_apps()
    install_xmake()
    install_basedpyright()
    clean_up()
    return 0


def dispatch(choices: tuple[str, ...]) -> int:
    """Dispatch setup choices from menu entries or CLI flags."""
    handlers = {
        "core": lambda: setup_core(),
        "wayland": lambda: install_wayland(),
        "hyprland": lambda: install_hyprland(),
        "hypr-android": lambda: install_hyprland(),
        "rust": lambda: install_rust(),
        "dotnet": lambda: install_dotnet(),
        "chromium": lambda: install_chromium(),
        "conan": lambda: install_conan(),
    }
    rc = 0
    total = len(choices)
    for idx, choice in enumerate(choices, start=1):
        handler = handlers.get(choice.lower())
        if handler is None:
            print(f"\n{render_progress(idx - 1, total, f'Invalid: {choice!r}')}")
            print(f"[!] Invalid choice: {choice!r}")
            rc = 1
            continue
        print(f"\n{render_progress(idx - 1, total, f'Starting {choice}...')}")
        try:
            result = handler()
        except Exception as e:  # never let one step kill the rest
            print(f"[-] {choice} failed: {e}")
            failures.append(choice)
            result = 1
        if result != 0:
            rc = result
        status = "done" if result == 0 else "failed"
        print(render_progress(idx, total, f"{choice} ({status})"))
    return rc


def main() -> int:
    """Parse CLI flags or show the interactive setup menu."""
    args = sys.argv[1:]
    if args:
        rc = dispatch(tuple(arg.lstrip("-") for arg in args))
        print_summary()
        return 1 if (failures or rc != 0) else 0

    if not shutil.which("tput"):
        run("pkg install ncurses-utils -y", "installing ncurses-utils")

    try:
        from simple_term_menu import TerminalMenu
    except ImportError:
        run("python -m pip install simple-term-menu==1.6.6", "pip install simple-term-menu")
        try:
            from simple_term_menu import TerminalMenu
        except ImportError:
            print("[-] simple-term-menu is missing. Run with flags instead: python setup.py --core --wayland --hyprland [--rust --dotnet --chromium --conan]")
            return 1

    terminal_menu = TerminalMenu(
        SETUP_MENU,
        multi_select=True,
        show_multi_select_hint=True,
        title="Select what to set up (use space to select, enter to confirm):",
    )
    menu_entry_indices = terminal_menu.show()

    if not menu_entry_indices:
        print("[!] No menu entry selected. Exiting.")
        return 1
    rc = dispatch(terminal_menu.chosen_menu_entries)
    print_summary()
    return 1 if (failures or rc != 0) else 0


if __name__ == "__main__":
    raise SystemExit(main())
