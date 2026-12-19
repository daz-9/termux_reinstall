"""Shared helpers, asset installers, and failure tracking for configure_lib."""

import os
import shutil
import subprocess

# Everything that failed gets collected here and printed at the end
failures: list[str] = []
HERE = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
SETUP_MENU = ["Core", "Wayland", "Hyprland", "Rust", "DotNet", "Chromium", "Conan"]
CONFIGURE_MENU = ["Zsh", "Neovim", "Font", "Tmux", "Git", "Wayland", "Hyprland", "PanVK", "SwayFX"]
DOTFILES_REPO = os.environ.get("TERMUX_DOTFILES_REPO", "https://github.com/daz-9/termux-dotfiles.git")
DOTFILES_BRANCH = os.environ.get("TERMUX_DOTFILES_BRANCH", "wayland-only")
DOTFILES_DIR = os.path.expanduser(
    os.environ.get("TERMUX_DOTFILES_DIR", os.path.join(os.path.dirname(HERE), "termux-dotfiles"))
)


def ensure_dotfiles_repo() -> str:
    """Ensure the standalone termux-dotfiles repo is present locally, cloning it if needed."""
    if os.path.isdir(DOTFILES_DIR):
        return DOTFILES_DIR
    os.makedirs(os.path.dirname(DOTFILES_DIR), exist_ok=True)
    print(f"[*] Cloning dotfiles repo ({DOTFILES_BRANCH}) into {DOTFILES_DIR} ...")
    subprocess.run(["git", "clone", "--depth", "1", "-b", DOTFILES_BRANCH, DOTFILES_REPO, DOTFILES_DIR], check=True)
    return DOTFILES_DIR


def run(cmd: str, desc: str, env: dict | None = None) -> bool:
    """Run a shell command, report failure to the user and keep going. Returns True on success."""
    try:
        subprocess.run(cmd, shell=True, check=True, env={**os.environ, **(env or {})})
        return True
    except (subprocess.CalledProcessError, OSError) as e:
        print(f"[-] {desc} failed: {e}")
        failures.append(desc)
        return False


def _asset_path(*parts: str) -> str:
    """Return absolute path to an asset inside the installer or standalone dotfiles repo."""
    if parts and parts[0] == "dotfiles":
        local_dir = os.path.join(HERE, "dotfiles")
        if os.path.isdir(local_dir):
            return os.path.join(HERE, *parts)
        return os.path.join(ensure_dotfiles_repo(), *parts[1:])
    return os.path.join(HERE, *parts)


def _install_asset(src_parts: tuple[str, ...], dest_raw: str, mode: int = 0o644, backup: bool = False) -> bool:
    """Install a file from the repo into dest_raw, optionally backing up an existing file."""
    dest = os.path.expanduser(dest_raw)
    try:
        os.makedirs(os.path.dirname(dest), exist_ok=True)
        if backup and os.path.exists(dest):
            shutil.copy2(dest, dest + ".bak")
        if os.path.islink(dest):
            os.unlink(dest)
        shutil.copyfile(_asset_path(*src_parts), dest)
        os.chmod(dest, mode)
        print(f"[+] wrote {dest_raw}")
        return True
    except OSError as e:
        print(f"[-] writing {dest_raw} failed: {e}")
        failures.append(f"writing {dest_raw}")
        return False


def _install_dir_assets(src_parts: tuple[str, ...], dest_dir_raw: str, mode: int = 0o644) -> None:
    """Copy every regular file from a repo asset directory into dest_dir_raw."""
    src_dir = _asset_path(*src_parts)
    for name in sorted(os.listdir(src_dir)):
        if os.path.isfile(os.path.join(src_dir, name)):
            _install_asset((*src_parts, name), f"{dest_dir_raw.rstrip('/')}/{name}", mode)


def _build_c_artifact(src_rel: tuple[str, ...], out_raw: str, cflags: list[str], mode: int) -> None:
    """Compile a C source asset directly from the repo with clang."""
    out_path = os.path.expanduser(out_raw)
    if not shutil.which("clang"):
        print(f"[-] clang not found; skipping {out_raw} build")
        failures.append(f"building {out_raw}")
        return

    os.makedirs(os.path.dirname(out_path), exist_ok=True)
    src_path = _asset_path(*src_rel)
    try:
        subprocess.run(["clang", *cflags, src_path, "-o", out_path], check=True)
        os.chmod(out_path, mode)
        print(f"[+] built {out_raw}")
    except (OSError, subprocess.CalledProcessError) as e:
        print(f"[-] building {out_raw} failed: {e}")
        failures.append(f"building {out_raw}")


def _append_rc_block(rc_raw: str, marker: str, block: str, label: str):
    """Append a marked config block to a shell rc file once (re-running doesn't duplicate it)."""
    rc_path = os.path.expanduser(rc_raw)
    try:
        existing = open(rc_path).read() if os.path.exists(rc_path) else ""
        if marker in existing:
            print(f"[+] {label} already in {rc_raw}")
            return
        with open(rc_path, "a") as f:
            f.write(block)
        print(f"[+] added {label} to {rc_raw}")
    except OSError as e:
        print(f"[-] adding {label} to {rc_raw} failed: {e}")
        failures.append(f"adding {label} to {rc_raw}")


def _append_zshrc_block(marker: str, block: str, label: str):
    """Append a marked config block to ~/.zshrc once (re-running doesn't duplicate it)."""
    _append_rc_block("~/.zshrc", marker, block, label)


def print_summary():
    """Print a final report of any steps that failed during configuration."""
    if not failures:
        print("\n[+] Configure finished with no errors")
        return
    print(f"\n[!] Configure finished with {len(failures)} problem(s):")
    for f in failures:
        print(f"    - {f}")


def render_progress(current: int, total: int, label: str, width: int = 20) -> str:
    """Format a compact step progress bar without external dependencies."""
    total = max(total, 1)
    ratio = min(max(current / total, 0.0), 1.0)
    filled = int(round(width * ratio))
    bar = "█" * filled + "░" * (width - filled)
    pct = int(round(ratio * 100))
    return f"[{bar}] {current}/{total} ({pct:3d}%)  {label}"


def _run_handlers(choices: tuple[str, ...], handlers: dict) -> int:
    """Run each selected handler by name with progress output, isolating exceptions so remaining steps still run."""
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
