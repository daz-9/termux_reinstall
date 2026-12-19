"""Zsh/Starship, Tmux, Termux font/properties, Git/Delta, Neovim, and rish configuration."""

import os
import re
import shutil
import subprocess

from configure_lib.common import (
    _append_rc_block,
    _append_zshrc_block,
    _install_asset,
    failures,
    run,
)

NERD_FONT_BASE = "https://raw.githubusercontent.com/ryanoasis/nerd-fonts/master/patched-fonts/JetBrainsMono/Ligatures"
NERD_FONT_FILES = (
    "JetBrainsMonoNerdFont-Regular.ttf",
    "JetBrainsMonoNerdFont-Bold.ttf",
)

ZSH_PLUGIN_REPOS = {
    "zsh-autosuggestions": "https://github.com/zsh-users/zsh-autosuggestions",
    "zsh-syntax-highlighting": "https://github.com/zsh-users/zsh-syntax-highlighting",  # must stay last in plugins=()
}

ZSH_ALIASES_MARKER = "# >>> termux_reinstall aliases >>>"
ZSH_ALIASES = f"""
{ZSH_ALIASES_MARKER}
# eza instead of ls (only if it's installed)
if command -v eza >/dev/null; then
  alias ls='eza --icons --group-directories-first'
  alias ll='eza -l --icons --git --group-directories-first'
  alias la='eza -la --icons --git --group-directories-first'
  alias tree='eza --tree --icons'
fi
command -v lazygit >/dev/null && alias lg='lazygit'
alias v='nvim'
# compile C with warnings + debug info, e.g. `cc main.c -o main`
alias cc='clang -Wall -Wextra -g'
# compile C with AddressSanitizer + UndefinedBehaviorSanitizer (replaces valgrind on Android)
alias ccsan='clang -Wall -Wextra -g -O1 -fsanitize=address,undefined -fno-omit-frame-pointer'
# generate compile_commands.json for clangd in xmake projects
alias xcc='xmake project -k compile_commands'
# <<< termux_reinstall aliases <<<
"""

ZSH_CLI_TOOLS_MARKER = "# >>> CLI tools (zoxide, fzf, bat) >>>"
ZSH_CLI_TOOLS = f"""
{ZSH_CLI_TOOLS_MARKER}
if command -v zoxide >/dev/null 2>&1; then
  unalias z 2>/dev/null
  eval "$(zoxide init zsh)"
fi

if command -v fzf >/dev/null 2>&1; then
  source <(fzf --zsh)
fi

if command -v bat >/dev/null 2>&1; then
  export BAT_THEME="Catppuccin Mocha"
  alias cat='bat --paging=never'
  export MANPAGER="sh -c 'col -bx | bat -l man -p'"
fi

if command -v yazi >/dev/null 2>&1; then
  function y() {{
    local tmp cwd; tmp="$(mktemp -t "yazi-cwd.XXXXXX")"
    command yazi "$@" --cwd-file="$tmp"
    IFS= read -r -d '' cwd < "$tmp"
    [ "$cwd" != "$PWD" ] && [ -d "$cwd" ] && builtin cd -- "$cwd" || builtin true
    command rm -f -- "$tmp"
  }}
fi

if [ -d "$HOME/.local/bin" ]; then
  export PATH="$HOME/.local/bin:$PATH"
fi

if [ -d "$HOME/.dotnet/tools" ]; then
  export PATH="$HOME/.dotnet/tools:$PATH"
  export DOTNET_ROOT="${{PREFIX:-/data/data/com.termux/files/usr}}/lib/dotnet"
  export DOTNET_ROLL_FORWARD=Major
fi

# Run fastfetch only in top-level interactive shells (not inside tmux splits or Neovim)
[[ -z "$TMUX" && -z "$NVIM" ]] && command -v fastfetch >/dev/null 2>&1 && fastfetch
# <<< CLI tools (zoxide, fzf, bat) <<<
"""

ZSH_STARSHIP_MARKER = "# >>> starship prompt >>>"
ZSH_STARSHIP = f"""
{ZSH_STARSHIP_MARKER}
if command -v starship >/dev/null 2>&1; then
  eval "$(starship init zsh)"
fi
# <<< starship prompt <<<
"""

BASH_LOCAL_PATH_MARKER = "# >>> local bin and dotnet PATH >>>"
BASH_LOCAL_PATH = f"""
{BASH_LOCAL_PATH_MARKER}
if [ -d "$HOME/.local/bin" ]; then
  export PATH="$HOME/.local/bin:$PATH"
fi

if [ -d "$HOME/.dotnet/tools" ]; then
  export PATH="$HOME/.dotnet/tools:$PATH"
  export DOTNET_ROOT="${{PREFIX:-/data/data/com.termux/files/usr}}/lib/dotnet"
  export DOTNET_ROLL_FORWARD=Major
fi
# <<< local bin and dotnet PATH <<<
"""

TERMUX_PROPERTIES = {
    "hide-soft-keyboard-on-startup": "true",
    "volume-keys": "volume",
    "extra-keys": "[]",
    "disable-hardware-keyboard-shortcuts": "false",
    "bell-character": "ignore",
    "back-key": "escape",
}


def install_zsh_plugins(omz_dir: str) -> list[str]:
    """Clone the third-party plugins. Returns the ones that are actually present."""
    custom = os.path.join(omz_dir, "custom")
    present = []
    for name, url in ZSH_PLUGIN_REPOS.items():
        dest = os.path.join(custom, "plugins", name)
        if os.path.isdir(dest):
            print(f"[+] {name} already installed")
            present.append(name)
        elif run(f"git clone -q --depth 1 {url} '{dest}'", f"cloning {name}"):
            present.append(name)
    return present


def enable_zsh_plugins(extra: list[str]):
    """Add plugins to the plugins=(...) line in ~/.zshrc."""
    zshrc = os.path.expanduser("~/.zshrc")
    if not os.path.exists(zshrc):
        print("[-] ~/.zshrc not found, can't enable plugins")
        failures.append("enabling zsh plugins (~/.zshrc missing)")
        return
    with open(zshrc) as f:
        text = f.read()
    m = re.search(r"^plugins=\(([^)]*)\)", text, re.M)
    if not m:
        print("[-] no plugins=(...) line in ~/.zshrc, can't enable plugins")
        failures.append("enabling zsh plugins (no plugins= line)")
        return
    current = m.group(1).split()
    wanted = ["git", "colored-man-pages"] + extra
    merged = current + [p for p in wanted if p not in current]
    if "zsh-syntax-highlighting" in merged:
        merged.remove("zsh-syntax-highlighting")
        merged.append("zsh-syntax-highlighting")
    text = text[:m.start()] + f"plugins=({' '.join(merged)})" + text[m.end():]
    with open(zshrc, "w") as f:
        f.write(text)
    print(f"[+] zsh plugins: {' '.join(merged)}")


def configure_starship():
    """Copy dotfiles/shell/starship.toml into ~/.config/starship.toml."""
    _install_asset(("dotfiles", "shell", "starship.toml"), "~/.config/starship.toml")
    if not shutil.which("starship"):
        print("[!] starship not found yet, install starship (run Setup) to enable prompt")


def _disable_omz_theme():
    """Clear ZSH_THEME in ~/.zshrc so Oh My Zsh does not load robbyrussell before Starship."""
    zshrc = os.path.expanduser("~/.zshrc")
    if not os.path.exists(zshrc):
        return
    try:
        with open(zshrc) as f:
            text = f.read()
        updated, count = re.subn(r'^ZSH_THEME="[^"]+"', 'ZSH_THEME=""', text, count=1, flags=re.M)
        if count:
            with open(zshrc, "w") as f:
                f.write(updated)
            print("[+] cleared ZSH_THEME in ~/.zshrc (Starship manages prompt)")
    except OSError as e:
        print(f"[-] updating ZSH_THEME in ~/.zshrc failed: {e}")
        failures.append("updating ZSH_THEME in ~/.zshrc")


def configure_rish() -> int:
    """Install/harden rish-shizuku and write ~/.local/bin/rish wrapper."""
    prefix = os.environ.get("PREFIX", "/data/data/com.termux/files/usr")
    rish_dex = os.path.join(prefix, "share", "rish-shizuku.dex")
    if not os.path.exists(rish_dex):
        run("pkg install rish-shizuku -y", "installing rish-shizuku")

    if os.path.exists(rish_dex):
        try:
            if (os.stat(rish_dex).st_mode & 0o777) & 0o222:
                os.chmod(rish_dex, 0o400)
                print("[+] set read-only 0400 on rish-shizuku.dex")
        except OSError as e:
            print(f"[-] chmod 0400 on rish-shizuku.dex failed: {e}")
            failures.append("hardening rish-shizuku.dex")

    return 0 if _install_asset(("daemons", "bin", "rish"), "~/.local/bin/rish", 0o755) else 1


def configure_zsh() -> int:
    """Install Oh My Zsh, plugins, aliases, CLI tool hooks, Starship prompt, and rish."""
    if not shutil.which("zsh"):
        print("[-] zsh is not installed (run Setup first), skipping Oh My Zsh")
        failures.append("Oh My Zsh skipped: zsh not installed")
        return 1
    omz_dir = os.path.expanduser("~/.oh-my-zsh")
    if os.path.isdir(omz_dir):
        print("[+] Oh My Zsh already installed, skipping install")
    else:
        ok = run(
            "sh -c \"$(curl -fsSL https://raw.githubusercontent.com/ohmyzsh/ohmyzsh/master/tools/install.sh)\" \"\" --unattended",
            "installing Oh My Zsh",
            env={"RUNZSH": "no", "CHSH": "no", "ZSH": omz_dir},
        )
        if not ok:
            return 1

    plugins = install_zsh_plugins(omz_dir)
    enable_zsh_plugins(plugins)
    _append_zshrc_block(ZSH_ALIASES_MARKER, ZSH_ALIASES, "aliases")
    _append_zshrc_block(ZSH_CLI_TOOLS_MARKER, ZSH_CLI_TOOLS, "CLI tools (zoxide, fzf, bat)")
    configure_starship()
    _disable_omz_theme()
    _append_zshrc_block(ZSH_STARSHIP_MARKER, ZSH_STARSHIP, "starship prompt")
    _append_rc_block("~/.bashrc", BASH_LOCAL_PATH_MARKER, BASH_LOCAL_PATH, "local bin and dotnet PATH")
    configure_rish()
    return 0


def configure_tmux() -> int:
    """Install dotfiles/tmux/tmux.conf to ~/.tmux.conf (with .bak backup)."""
    if not _install_asset(("dotfiles", "tmux", "tmux.conf"), "~/.tmux.conf", backup=True):
        return 1
    if not shutil.which("tmux"):
        print("[!] tmux not found yet, install tmux (run Setup) to use it")
    return 0


def _configure_termux_properties(termux_dir: str) -> bool:
    """Enable recommended Termux app properties without clobbering existing comments."""
    props_path = os.path.join(termux_dir, "termux.properties")
    try:
        os.makedirs(termux_dir, exist_ok=True)
        lines = open(props_path).read().splitlines(True) if os.path.exists(props_path) else []
        remaining = dict(TERMUX_PROPERTIES)
        new_lines = []

        for line in lines:
            matched_key = None
            for key, val in remaining.items():
                if re.match(rf"^\s*#?\s*{re.escape(key)}\s*=", line):
                    is_commented = line.lstrip().startswith("#")
                    if is_commented and key in ("bell-character", "back-key") and val not in line:
                        continue
                    matched_key = key
                    break
            if matched_key:
                val = remaining.pop(matched_key)
                sep = "=" if matched_key == "back-key" else " = "
                new_lines.append(f"{matched_key}{sep}{val}\n")
            else:
                new_lines.append(line)

        if remaining:
            if new_lines and not new_lines[-1].endswith("\n"):
                new_lines[-1] += "\n"
            for key, val in remaining.items():
                sep = "=" if key == "back-key" else " = "
                new_lines.append(f"{key}{sep}{val}\n")

        with open(props_path, "w") as f:
            f.writelines(new_lines)
        print("[+] updated ~/.termux/termux.properties")
        return True
    except OSError as e:
        print(f"[-] writing ~/.termux/termux.properties failed: {e}")
        failures.append("writing ~/.termux/termux.properties")
        return False


def _install_nerd_font_gui() -> bool:
    """Ensure JetBrainsMono Nerd Font is available to Fontconfig GUI apps under ~/.local/share/fonts."""
    fonts_dir = os.path.expanduser("~/.local/share/fonts")
    os.makedirs(fonts_dir, exist_ok=True)
    termux_font = os.path.expanduser("~/.termux/font.ttf")
    ok = True
    updated = False
    for fname in NERD_FONT_FILES:
        dest = os.path.join(fonts_dir, fname)
        if os.path.exists(dest):
            print(f"[+] {fname} already in ~/.local/share/fonts")
            continue
        if fname == "JetBrainsMonoNerdFont-Regular.ttf" and os.path.exists(termux_font):
            try:
                shutil.copyfile(termux_font, dest)
                os.chmod(dest, 0o644)
                print(f"[+] copied ~/.termux/font.ttf -> ~/.local/share/fonts/{fname}")
                updated = True
                continue
            except OSError as e:
                print(f"[-] copying ~/.termux/font.ttf failed: {e}")
        url = f"{NERD_FONT_BASE}/{fname}"
        if run(f"curl -fsSL '{url}' -o '{dest}.tmp' && mv '{dest}.tmp' '{dest}'", f"downloading {fname}"):
            os.chmod(dest, 0o644)
            updated = True
        else:
            ok = False
    if updated and shutil.which("fc-cache"):
        run("fc-cache", "refreshing Fontconfig cache")
    return ok


def configure_font() -> int:
    """Download JetBrainsMono Nerd Font, install Catppuccin colors, and set termux.properties."""
    termux_dir = os.path.expanduser("~/.termux")
    termux_font = os.path.join(termux_dir, "font.ttf")
    ok = run("mkdir -p ~/.termux/", "creating ~/.termux")
    if ok and not os.path.exists(termux_font):
        ok = run(
            f"curl -fsSL '{NERD_FONT_BASE}/JetBrainsMonoNerdFont-Regular.ttf' -o ~/.termux/font.ttf.tmp && mv ~/.termux/font.ttf.tmp ~/.termux/font.ttf",
            "downloading Nerd Font",
        )
    elif ok:
        print("[+] ~/.termux/font.ttf already exists, skipping download")
    ok = _install_nerd_font_gui() and ok
    ok = _install_asset(("dotfiles", "termux", "colors.properties"), "~/.termux/colors.properties") and ok
    ok = _configure_termux_properties(termux_dir) and ok
    if ok:
        run("termux-reload-settings", "termux-reload-settings")
    return 0 if ok else 1


def configure_git() -> int:
    """Configure git-delta side-by-side diffs, zdiff3 conflicts, and lazygit delta renderer."""
    settings = [
        ("core.pager", "delta"),
        ("interactive.diffFilter", "delta --color-only"),
        ("delta.navigate", "true"),
        ("delta.dark", "true"),
        ("delta.side-by-side", "true"),
        ("delta.line-numbers", "true"),
        ("merge.conflictstyle", "zdiff3"),
        ("diff.colorMoved", "default"),
    ]
    ok = True
    for key, val in settings:
        ok = run(f'git config --global "{key}" "{val}"', f"setting git {key}") and ok

    ok = _install_asset(("dotfiles", "lazygit", "config.yml"), "~/.config/lazygit/config.yml", backup=True) and ok
    if not shutil.which("delta"):
        print("[!] delta not found yet, install git-delta (run Setup) to use it as git pager")
    return 0 if ok else 1


def _backup_nvim_dirs():
    """Move existing Neovim config/data/state/cache directories to *.bak."""
    for p in ["~/.config/nvim", "~/.local/share/nvim", "~/.local/state/nvim", "~/.cache/nvim"]:
        p = os.path.expanduser(p)
        if os.path.exists(p):
            bak = p + ".bak"
            if os.path.exists(bak):
                if os.path.isdir(bak) and not os.path.islink(bak):
                    shutil.rmtree(bak)
                else:
                    os.remove(bak)
            shutil.move(p, bak)


def _restore_nvim_dirs():
    """Undo _backup_nvim_dirs() if the new config couldn't be cloned."""
    for p in ["~/.config/nvim", "~/.local/share/nvim", "~/.local/state/nvim", "~/.cache/nvim"]:
        p = os.path.expanduser(p)
        bak = p + ".bak"
        if os.path.exists(bak):
            if os.path.exists(p):
                shutil.rmtree(p, ignore_errors=True)
            shutil.move(bak, p)
    print("[*] Restored previous Neovim config")


def _write_lsp_spec(distro: str, filename: str, bin_name: str, missing_hint: str):
    """Copy a Neovim plugin spec from dotfiles/nvim/<distro>/ to bypass Mason."""
    if _install_asset(("dotfiles", "nvim", distro, filename), f"~/.config/nvim/lua/plugins/{filename}"):
        print(f"[+] Neovim set to use system {bin_name}")
    if not (shutil.which(bin_name) or os.path.exists(os.path.expanduser(f"~/.dotnet/tools/{bin_name}"))):
        print(f"[!] {bin_name} not found yet, {missing_hint}")


def configure_vim_astrovim() -> int:
    """Install AstroNvim template config and wire up Termux-native LSPs & DAP."""
    _backup_nvim_dirs()
    if not run("git clone --depth 1 https://github.com/AstroNvim/template ~/.config/nvim", "cloning AstroNvim"):
        _restore_nvim_dirs()
        return 1
    subprocess.run("rm -rf ~/.config/nvim/.git", shell=True)
    _write_lsp_spec("astronvim", "clangd.lua", "clangd", "install clang (run Setup) for C completion/diagnostics")
    _write_lsp_spec("astronvim", "dap.lua", "lldb-dap", "install lldb (run Setup) for C/C++/Rust debugging")
    _write_lsp_spec("astronvim", "lua_ls.lua", "lua-language-server", "install lua-language-server (run Setup) for Lua completion/diagnostics")
    _write_lsp_spec("astronvim", "csharp_ls.lua", "csharp-ls", "install dotnet-sdk-9.0 + csharp-ls (run Setup) for C# completion/diagnostics")
    _write_lsp_spec("astronvim", "python_lsp.lua", "basedpyright-langserver", "install nodejs + basedpyright + ruff (run Setup) for Python completion/diagnostics")
    _write_lsp_spec("astronvim", "mason.lua", "nvim", "")
    _write_lsp_spec("astronvim", "termux_cursor.lua", "nvim", "")
    _write_lsp_spec("astronvim", "snacks.lua", "nvim", "")
    _install_asset(("dotfiles", "nvim", "astronvim", "community.lua"), "~/.config/nvim/lua/community.lua")
    return 0
