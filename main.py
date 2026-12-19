#!/usr/bin/env python3
"""Entry point: pick what to run. No imports from setup/configure."""

import os
import shutil
import subprocess
import sys

from configure_lib.common import CONFIGURE_MENU, SETUP_MENU

HERE = os.path.dirname(os.path.abspath(__file__))
PY = sys.executable  # the same python running this file


def run_script(name: str, extra_args: list[str] | None = None) -> int:
    """Run a sibling script by filename with optional flags and return its exit code."""
    path = os.path.join(HERE, name)
    if not os.path.exists(path):
        print(f"[!] {name} not found next to main.py")
        return 1
    cmd = [PY, path, *(extra_args or [])]
    print(f"[*] Running {name} {' '.join(extra_args or [])}".rstrip() + " ...")
    return subprocess.run(cmd).returncode


def _collect_dependency_warnings(setup_sel: set[str], config_sel: set[str]) -> list[str]:
    """Return human-readable warnings when selected options need unselected packages or steps."""
    warnings: list[str] = []

    def _missing(cmd: str) -> bool:
        return shutil.which(cmd) is None

    if "hyprland" in config_sel and "hyprland" not in setup_sel:
        if _missing("gh") or _missing("foot"):
            warnings.append("Configure 'Hyprland' without Setup 'Hyprland' (runtime deps / gh CLI may be missing).")
    if "wayland" in config_sel and "wayland" not in setup_sel:
        if _missing("sway") or _missing("foot") or _missing("quickshell"):
            warnings.append("Configure 'Wayland' without Setup 'Wayland' (sway / foot / quickshell may be missing).")
    if "swayfx" in config_sel and "panvk" not in config_sel:
        warnings.append("Configure 'SwayFX' without 'PanVK' (SwayFX --x11 fallback uses PanVK/Zink; --native-egl does not).")
    if "swayfx" in config_sel and "wayland" not in config_sel:
        warnings.append("Configure 'SwayFX' without Configure 'Wayland' (Quickshell wayland.qml and tgui shims won't be deployed).")

    core_needed = [
        ("zsh", "zsh", "Zsh"),
        ("neovim", "nvim", "Neovim"),
        ("tmux", "tmux", "Tmux"),
        ("git", "delta", "Git"),
    ]
    if "core" not in setup_sel:
        missing_labels = [label for opt, cmd, label in core_needed if opt in config_sel and _missing(cmd)]
        if missing_labels:
            warnings.append(f"Configure {', '.join(missing_labels)} without Setup 'Core' (missing required binaries).")

    if ("wayland" in config_sel or "swayfx" in config_sel) and _missing("su"):
        warnings.append("Configure 'Wayland'/'SwayFX' without root (su): tgui-evdev-kbd hardware keyboard forwarding and Desktop Boost will be disabled (use Hyprland for root-free physical keyboard input).")

    return warnings


def dispatch(choices: tuple[str, ...]) -> int:
    """Execute selected sub-scripts ('setup', 'configure') in order."""
    # Keys are lowercase so menu entries ("Setup") and flags ("--setup") both match
    handlers = {
        "setup": lambda: run_script("setup.py"),
        "configure": lambda: run_script("configure.py"),
    }

    rc = 0
    for choice in choices:
        handler = handlers.get(choice.lower())
        if handler is None:
            print(f"[!] Invalid choice: {choice!r}")
            rc = 1
            continue
        result = handler()
        if result != 0:
            rc = result
    return rc


def main() -> int:
    """Entry point: parse CLI flags or collect all menu selections up front before running."""
    # Flags for non-interactive use (skip menu dependency installs)
    args = sys.argv[1:]
    if args:
        return dispatch(tuple(arg.lstrip("-") for arg in args))

    if not shutil.which("tput"):
        if subprocess.run("pkg install ncurses-utils -y", shell=True).returncode != 0:
            print("[-] Failed to install ncurses-utils (tput), menus won't work (you can still use flags, e.g. --setup)")

    try:
        from simple_term_menu import TerminalMenu
    except ImportError:
        if subprocess.run("python -m pip install simple-term-menu==1.6.6", shell=True).returncode != 0:
            print("[-] Failed to install simple-term-menu, menus won't work (you can still use flags, e.g. --setup)")
        try:
            from simple_term_menu import TerminalMenu
        except ImportError:
            print("[-] simple-term-menu is missing. Run with flags instead: python main.py --setup --configure")
            return 1

    terminal_menu = TerminalMenu(
        ["Setup", "Configure"],
        multi_select=True,
        show_multi_select_hint=True,
        title="Select what to install (use space to select, enter to confirm):",
    )
    menu_entry_indices = terminal_menu.show()

    if not menu_entry_indices:
        print("[!] No menu entry selected. Exiting.")
        return 1

    chosen = [c.lower() for c in terminal_menu.chosen_menu_entries]
    setup_choices: list[str] = []
    config_choices: list[str] = []

    if "setup" in chosen:
        setup_menu = TerminalMenu(
            SETUP_MENU,
            multi_select=True,
            show_multi_select_hint=True,
            title="Select what to set up (use space to select, enter to confirm):",
        )
        if not setup_menu.show():
            print("[!] No setup items selected. Skipping Setup.")
        else:
            setup_choices = [c.lower() for c in setup_menu.chosen_menu_entries]

    if "configure" in chosen:
        config_menu = TerminalMenu(
            CONFIGURE_MENU,
            multi_select=True,
            show_multi_select_hint=True,
            title="Select what to configure (use space to select, enter to confirm):",
        )
        if not config_menu.show():
            print("[!] No configure items selected. Skipping Configure.")
        else:
            config_choices = [c.lower() for c in config_menu.chosen_menu_entries]

    if not setup_choices and not config_choices:
        print("[!] Nothing selected. Exiting.")
        return 1

    warnings = _collect_dependency_warnings(set(setup_choices), set(config_choices))
    if warnings:
        print("\n[!] Dependency warnings:")
        for w in warnings:
            print(f"    - {w}")
        try:
            ans = input("Continue anyway? [Y/n]: ").strip().lower()
        except EOFError:
            ans = "y"
        if ans in ("n", "no"):
            print("[!] Aborted.")
            return 1

    rc = 0
    if setup_choices:
        rc = run_script("setup.py", [f"--{c}" for c in setup_choices]) or rc
    if config_choices:
        rc = run_script("configure.py", [f"--{c}" for c in config_choices]) or rc
    return rc


if __name__ == "__main__":
    raise SystemExit(main())
