#!/usr/bin/env python3
"""Configure Zsh/Starship, Neovim (AstroNvim + native LSPs), Font/Colors, Tmux, Rish, and X11/Wayland GUIs."""

import shutil
import sys

from configure_lib.common import _run_handlers, failures, print_summary, run
from configure_lib.gui import configure_hyprland, configure_panvk, configure_swayfx, configure_wayland, configure_x11
from configure_lib.shell import (
    configure_font,
    configure_git,
    configure_rish,
    configure_tmux,
    configure_vim_astrovim,
    configure_zsh,
)


def dispatch(choices: tuple[str, ...]) -> int:
    """Dispatch top-level configuration choices (menu entries or CLI flags)."""
    return _run_handlers(choices, {
        "zsh": lambda: configure_zsh(),
        "neovim": lambda: configure_vim_astrovim(),
        "astronvim": lambda: configure_vim_astrovim(),
        "font": lambda: configure_font(),
        "termux": lambda: configure_font(),
        "tmux": lambda: configure_tmux(),
        "git": lambda: configure_git(),
        "x11": lambda: configure_x11(),
        "wayland": lambda: configure_wayland(),
        "hyprland": lambda: configure_hyprland(),
        "hypr-android": lambda: configure_hyprland(),
        "rish": lambda: configure_rish(),
        "panvk": lambda: configure_panvk(),
        "gpu": lambda: configure_panvk(),
        "swayfx": lambda: configure_swayfx(),
    })


def main() -> int:
    """Parse CLI flags or show the interactive configuration menu."""
    args = sys.argv[1:]
    if args:
        rc = dispatch(tuple(arg.lstrip("-") for arg in args))
        print_summary()
        return 1 if (failures or rc != 0) else 0

    if not shutil.which("tput"):
        run("pkg install ncurses-utils -y", "installing ncurses-utils")

    from simple_term_menu import TerminalMenu

    terminal_menu = TerminalMenu(
        ["Zsh", "Neovim", "Font", "Tmux", "Git", "X11", "Wayland", "Hyprland", "PanVK", "SwayFX"],
        multi_select=True,
        show_multi_select_hint=True,
        title="Select what to configure (use space to select, enter to confirm):",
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
