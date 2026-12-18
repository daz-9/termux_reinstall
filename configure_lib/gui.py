"""X11, Wayland, PanVK, SwayFX, and Quickshell GUI configuration."""

import glob
import os
import shutil
import subprocess
import tempfile

from configure_lib.common import (
    HERE,
    _append_rc_block,
    _asset_path,
    _build_c_artifact,
    _install_asset,
    _install_dir_assets,
    failures,
    run,
)
from configure_lib.cursor import _install_touch_cursor_theme
from configure_lib.shell import _install_nerd_font_gui, configure_rish

WALLPAPER_URL = "https://raw.githubusercontent.com/Ahwxorg/Wallpapers/main/aenami/alena-aenami-eternity-1080px.jpg"
SWAYFX_PANVK_REF = os.environ.get("SWAYFX_PANVK_REF", "v0.6.1-panvk4")
SWAYFX_PANVK_RAW = f"https://raw.githubusercontent.com/daz-9/termux-swayfx-panvk/{SWAYFX_PANVK_REF}"
HYPRLAND_ANDROID_REPO = os.environ.get("HYPRLAND_ANDROID_REPO", "daz-9/hyprland-android-native")
HYPRLAND_ANDROID_REF = os.environ.get("HYPRLAND_ANDROID_REF", "main")
HYPRLAND_ANDROID_RAW = f"https://raw.githubusercontent.com/{HYPRLAND_ANDROID_REPO}/{HYPRLAND_ANDROID_REF}"
HYPRLAND_ANDROID_DIR = os.path.expanduser(
    os.environ.get("HYPRLAND_ANDROID_DIR", os.path.join(os.path.dirname(HERE), "hyprland-android-native"))
)

PANVK_ENV_MARKER = "# >>> panvk hardware acceleration >>>"
PANVK_ENV_ZSH = f"""
{PANVK_ENV_MARKER}
# Override oh-my-zsh git plugin's `gpu` alias so ~/.local/bin/gpu is used
unalias gpu 2>/dev/null
if [ -f "${{PREFIX:-/data/data/com.termux/files/usr}}/share/vulkan/icd.d/panfrost_icd.aarch64.json" ]; then
  export VK_DRIVER_FILES="${{PREFIX:-/data/data/com.termux/files/usr}}/share/vulkan/icd.d/panfrost_icd.aarch64.json"
  export VK_ICD_FILENAMES="$VK_DRIVER_FILES"
fi
# <<< panvk hardware acceleration <<<
"""
PANVK_ENV_BASH = f"""
{PANVK_ENV_MARKER}
if [ -f "${{PREFIX:-/data/data/com.termux/files/usr}}/share/vulkan/icd.d/panfrost_icd.aarch64.json" ]; then
  export VK_DRIVER_FILES="${{PREFIX:-/data/data/com.termux/files/usr}}/share/vulkan/icd.d/panfrost_icd.aarch64.json"
  export VK_ICD_FILENAMES="$VK_DRIVER_FILES"
fi
# <<< panvk hardware acceleration <<<
"""


def _run_remote_bash_script(url: str, desc: str, extra_args: tuple[str, ...] = ()) -> bool:
    """Download a remote bash script to a temporary file and execute it without curl | bash."""
    try:
        with tempfile.TemporaryDirectory() as tmp:
            script_path = os.path.join(tmp, "script.sh")
            subprocess.run(["curl", "-fsSL", url, "-o", script_path], check=True)
            subprocess.run(["bash", script_path, *extra_args], check=True)
        return True
    except (subprocess.CalledProcessError, OSError) as e:
        print(f"[-] {desc} failed: {e}")
        failures.append(desc)
        return False


def _install_quickshell_helper_wrapper(out_raw: str = "~/.local/bin/qs-native-rs") -> None:
    """Install the Python helper wrapper for Quickshell until daemons/qs-native-go replaces it."""
    out_path = os.path.expanduser(out_raw)
    os.makedirs(os.path.dirname(out_path), exist_ok=True)

    wrapper = """#!/bin/sh
cmd="$1"; shift
scripts="${XDG_CONFIG_HOME:-$HOME/.config}/quickshell/scripts"
case "$cmd" in
  android-status) exec python3 "$scripts/android_status.py" "$@" ;;
  wifi)           exec python3 "$scripts/wifi.py" "$@" ;;
  notifications)  exec python3 "$scripts/notifications.py" "$@" ;;
  weather)        exec python3 "$scripts/weather.py" "$@" ;;
  *) echo "qs-native helper wrapper: unknown subcommand '$cmd'" >&2; exit 2 ;;
esac
"""
    try:
        if os.path.islink(out_path):
            os.unlink(out_path)
        with open(out_path, "w", encoding="utf-8") as f:
            f.write(wrapper)
        os.chmod(out_path, 0o755)
        print(f"[+] wrote {out_raw} (Python fallback wrapper)")
    except OSError as e:
        print(f"[-] writing {out_raw} failed: {e}")
        failures.append(f"writing {out_raw}")


def configure_panvk() -> int:
    """Install PanVK Vulkan ICD + WSI symlinks and gpu wrapper from daz-9/termux-swayfx-panvk."""
    ok = _run_remote_bash_script(
        f"{SWAYFX_PANVK_RAW}/scripts/install-panvk.sh",
        "installing PanVK Vulkan ICD and WSI symlinks",
    )
    gpu_dest = os.path.expanduser("~/.local/bin/gpu")
    os.makedirs(os.path.dirname(gpu_dest), exist_ok=True)
    ok = run(
        f"curl -fsSL '{SWAYFX_PANVK_RAW}/bin/gpu' -o '{gpu_dest}.tmp' && chmod 0755 '{gpu_dest}.tmp' && mv '{gpu_dest}.tmp' '{gpu_dest}'",
        "installing ~/.local/bin/gpu",
    ) and ok
    virgl_dest = os.path.expanduser("~/.local/bin/virgl-angle")
    ok = run(
        f"curl -fsSL '{SWAYFX_PANVK_RAW}/bin/virgl-angle' -o '{virgl_dest}.tmp' && chmod 0755 '{virgl_dest}.tmp' && mv '{virgl_dest}.tmp' '{virgl_dest}'",
        "installing ~/.local/bin/virgl-angle",
    ) and ok
    _append_rc_block("~/.zshrc", PANVK_ENV_MARKER, PANVK_ENV_ZSH, "panvk hardware acceleration")
    _append_rc_block("~/.bashrc", PANVK_ENV_MARKER, PANVK_ENV_BASH, "panvk hardware acceleration")
    return 0 if ok else 1


def configure_swayfx() -> int:
    """Install prebuilt patched wlroots/scenefx/swayfx release from daz-9/termux-swayfx-panvk and deploy config."""
    extra_args = (f"--tag={SWAYFX_PANVK_REF}",) if SWAYFX_PANVK_REF.startswith("v") else ()
    ok = _run_remote_bash_script(
        f"{SWAYFX_PANVK_RAW}/scripts/install-release.sh",
        "installing prebuilt SwayFX/SceneFX/wlroots release",
        extra_args=extra_args,
    )
    prefix = os.environ.get("PREFIX", "/data/data/com.termux/files/usr")
    prefix_bin = os.path.join(prefix, "bin")
    ok = _install_asset(("dotfiles", "wayland", "swayfx", "config"), "~/.config/swayfx/config", 0o644) and ok
    ok = _install_asset(("dotfiles", "wayland", "start-wayland.sh"), "~/start-wayland.sh", 0o755) and ok
    ok = _install_asset(("dotfiles", "wayland", "start-wayland.sh"), os.path.join(prefix_bin, "desktop-wayland"), 0o755) and ok
    return 0 if ok else 1


def _build_go_artifact(src_dir_parts: tuple[str, ...], pkg_target: str, dest_raw: str, mode: int = 0o755) -> bool:
    """Build a Go binary in REPO_ROOT/src_dir_parts and atomically install it to dest_raw."""
    go_bin = shutil.which("go")
    if not go_bin:
        print(f"[-] building {pkg_target} failed: 'go' not found in PATH")
        failures.append(f"building {pkg_target}")
        return False

    src_dir = _asset_path(*src_dir_parts)
    dest = os.path.expanduser(dest_raw)
    tmp_dest = f"{dest}.tmp"
    os.makedirs(os.path.dirname(dest), exist_ok=True)
    try:
        subprocess.run([go_bin, "build", "-o", tmp_dest, pkg_target], cwd=src_dir, check=True)
        os.chmod(tmp_dest, mode)
        os.replace(tmp_dest, dest)
        print(f"[+] built {dest_raw}")
        return True
    except (subprocess.CalledProcessError, OSError) as e:
        if os.path.exists(tmp_dest):
            try:
                os.unlink(tmp_dest)
            except OSError:
                pass
        print(f"[-] building {pkg_target} failed: {e}")
        failures.append(f"building {pkg_target}")
        return False


def _build_dex_artifact(src_parts: tuple[str, ...], dest_raw: str, mode: int = 0o400) -> bool:
    """Compile a Java source file to an Android DEX via ecj + dx and atomically install it."""
    ecj_bin = shutil.which("ecj")
    dx_bin = shutil.which("dx")
    if not ecj_bin or not dx_bin:
        print(f"[!] skipping {dest_raw}: ecj/dx not installed (run setup.py)")
        return False

    src_path = _asset_path(*src_parts)
    dest = os.path.expanduser(dest_raw)
    tmp_dest = f"{dest}.tmp"
    os.makedirs(os.path.dirname(dest), exist_ok=True)
    try:
        with tempfile.TemporaryDirectory() as tmp:
            classes_dir = os.path.join(tmp, "classes")
            dex_tmp = os.path.join(tmp, "out.dex")
            os.makedirs(classes_dir, exist_ok=True)
            subprocess.run([ecj_bin, "-d", classes_dir, src_path], check=True)
            subprocess.run([dx_bin, "--dex", f"--output={dex_tmp}", classes_dir], check=True)
            shutil.copyfile(dex_tmp, tmp_dest)
        os.chmod(tmp_dest, mode)
        os.replace(tmp_dest, dest)
        print(f"[+] built {dest_raw}")
        return True
    except (subprocess.CalledProcessError, OSError) as e:
        if os.path.exists(tmp_dest):
            try:
                os.unlink(tmp_dest)
            except OSError:
                pass
        print(f"[-] building {dest_raw} failed: {e}")
        failures.append(f"building {dest_raw}")
        return False


def _configure_gui_common() -> None:
    """Install shared GUI assets: wallpaper, Nerd Fonts, cursor theme, qs-native, qs-native-go, Quickshell components/scripts, rofi, and browser wrappers."""
    wall_dir = os.path.expanduser("~/.local/share/wallpapers")
    wall_path = os.path.join(wall_dir, "wallpaper.jpg")
    if not os.path.exists(wall_path):
        os.makedirs(wall_dir, exist_ok=True)
        run(
            f"curl -fsSL '{WALLPAPER_URL}' -o '{wall_path}.tmp' && mv '{wall_path}.tmp' '{wall_path}'",
            "downloading wallpaper",
        )

    _install_nerd_font_gui()
    _install_touch_cursor_theme()
    _build_c_artifact(("daemons", "native", "qs_native.c"), "qs_native.c", "~/.local/bin/qs-native", ["-O2", "-Wall", "-Wextra", "-Werror", "-lm", "-lX11", "-lXi", "-lXfixes"], 0o755)
    _build_go_artifact(("daemons", "qs-native-go"), "./cmd/qs-native", "~/.local/bin/qs-native-go", 0o755)
    _build_dex_artifact(("daemons", "native", "MediaArtHelper.java"), "~/.local/share/qs-media-art.dex", 0o400)
    _install_quickshell_helper_wrapper("~/.local/bin/qs-native-rs")
    configure_rish()

    prefix = os.environ.get("PREFIX", "/data/data/com.termux/files/usr")
    common_assets = [
        (("daemons", "scripts", "quickshell", "android_status.py"), "~/.config/quickshell/scripts/android_status.py", 0o755),
        (("daemons", "scripts", "quickshell", "weather.py"), "~/.config/quickshell/scripts/weather.py", 0o755),
        (("daemons", "scripts", "quickshell", "wifi.py"), "~/.config/quickshell/scripts/wifi.py", 0o755),
        (("daemons", "scripts", "quickshell", "notifications.py"), "~/.config/quickshell/scripts/notifications.py", 0o755),
        (("dotfiles", "x11", "rofi", "config.rasi"), "~/.config/rofi/config.rasi", 0o644),
        (("dotfiles", "x11", "chromium", "chromium-flags.conf"), "~/.config/chromium-flags.conf", 0o644),
        (("dotfiles", "x11", "chromium", "chromium.desktop"), "~/.local/share/applications/chromium.desktop", 0o644),
        (("dotfiles", "x11", "chromium-default.conf"), os.path.join(prefix, "etc", "chromium", "default.conf"), 0o644),
        (("daemons", "bin", "chromium"), "~/.local/bin/chromium", 0o755),
        (("daemons", "bin", "chromium"), "~/.local/bin/chromium-browser", 0o755),
    ]

    _install_dir_assets(("dotfiles", "quickshell", "components"), "~/.config/quickshell/components", 0o644)
    for src_parts, dest_raw, mode in common_assets:
        _install_asset(src_parts, dest_raw, mode)

    for profile_dir in sorted(glob.glob(os.path.expanduser("~/.config/mozilla/firefox/*.default*"))):
        if os.path.isdir(profile_dir):
            _install_asset(("dotfiles", "x11", "firefox-user.js"), os.path.join(profile_dir, "user.js"), 0o644)


def configure_x11() -> int:
    """Build shared GUI daemons and deploy X11 (bspwm, polybar, sxhkd, xfce4-terminal, X11 Quickshell) configs."""
    _configure_gui_common()

    prefix = os.environ.get("PREFIX", "/data/data/com.termux/files/usr")
    prefix_bin = os.path.join(prefix, "bin")
    x11_assets = [
        (("dotfiles", "x11", "Xresources"), "~/.Xresources", 0o644),
        (("dotfiles", "x11", "bspwm", "bspwmrc"), "~/.config/bspwm/bspwmrc", 0o755),
        (("dotfiles", "x11", "sxhkd", "sxhkdrc"), "~/.config/sxhkd/sxhkdrc", 0o644),
        (("dotfiles", "x11", "polybar", "config.ini"), "~/.config/polybar/config.ini", 0o644),
        (("dotfiles", "x11", "polybar", "battery.sh"), "~/.config/polybar/battery.sh", 0o755),
        (("dotfiles", "x11", "polybar", "launch.sh"), "~/.config/polybar/launch.sh", 0o755),
        (("dotfiles", "quickshell", "shell.qml"), "~/.config/quickshell/shell.qml", 0o644),
        (("dotfiles", "quickshell", "launch.sh"), "~/.config/quickshell/launch.sh", 0o755),
        (("dotfiles", "x11", "xfce4", "terminalrc"), "~/.config/xfce4/terminal/terminalrc", 0o644),
        (("dotfiles", "x11", "xfce4", "xfce4-terminal.xml"), "~/.config/xfce4/xfconf/xfce-perchannel-xml/xfce4-terminal.xml", 0o644),
        (("dotfiles", "x11", "gtk-3.0", "gtk.css"), "~/.config/gtk-3.0/gtk.css", 0o644),
        (("dotfiles", "x11", "start-x11.sh"), "~/start-x11.sh", 0o755),
        (("dotfiles", "x11", "start-x11.sh"), os.path.join(prefix_bin, "desktop"), 0o755),
    ]
    for src_parts, dest_raw, mode in x11_assets:
        _install_asset(src_parts, dest_raw, mode)
    return 0


def configure_wayland() -> int:
    """Build shared GUI daemons + tgui shim and deploy Wayland (sway, swayfx, foot, Wayland-only Quickshell) configs."""
    _configure_gui_common()
    _build_c_artifact(("daemons", "native", "tgui_fix.c"), "tgui_fix.c", "~/.local/lib/libtgui_fix.so", ["-shared", "-fPIC", "-O2", "-ldl"], 0o755)
    _build_c_artifact(("daemons", "native", "tgui_evdev_kbd.c"), "tgui_evdev_kbd.c", "~/.local/bin/tgui-evdev-kbd", ["-O2", "-Wall", "-Wextra"], 0o755)
    if os.access("/system/lib64/libEGL.so", os.R_OK) and os.access("/system/lib64/libGLESv2.so", os.R_OK):
        android_egl_dir = os.path.expanduser("~/.local/lib/android-egl")
        os.makedirs(android_egl_dir, exist_ok=True)
        for soname, target in (
            ("libEGL.so.1", "/system/lib64/libEGL.so"),
            ("libGLESv2.so.2", "/system/lib64/libGLESv2.so"),
        ):
            link_path = os.path.join(android_egl_dir, soname)
            if os.path.lexists(link_path):
                os.unlink(link_path)
            os.symlink(target, link_path)

    prefix = os.environ.get("PREFIX", "/data/data/com.termux/files/usr")
    prefix_bin = os.path.join(prefix, "bin")
    wayland_assets = [
        (("dotfiles", "quickshell", "wayland.qml"), "~/.config/quickshell/wayland.qml", 0o644),
        (("dotfiles", "quickshell", "launch-wayland.sh"), "~/.config/quickshell/launch-wayland.sh", 0o755),
        (("dotfiles", "wayland", "quit-wayland.sh"), "~/.config/quickshell/quit-wayland.sh", 0o755),
        (("dotfiles", "wayland", "sway", "config"), "~/.config/sway/config", 0o644),
        (("dotfiles", "wayland", "swayfx", "config"), "~/.config/swayfx/config", 0o644),
        (("dotfiles", "wayland", "foot", "foot.ini"), "~/.config/foot/foot.ini", 0o644),
        (("dotfiles", "wayland", "start-wayland.sh"), "~/start-wayland.sh", 0o755),
        (("dotfiles", "wayland", "start-wayland.sh"), os.path.join(prefix_bin, "desktop-wayland"), 0o755),
    ]
    for src_parts, dest_raw, mode in wayland_assets:
        _install_asset(src_parts, dest_raw, mode)
    return 0


def _download_gh_latest_artifact(repo: str, workflow: str, artifact_name: str, dest_dir: str, desc: str) -> bool:
    """Download the latest successful GitHub Actions artifact for a workflow using `gh`."""
    if not shutil.which("gh"):
        print(f"[-] {desc} skipped: 'gh' CLI not found in PATH")
        failures.append(desc)
        return False
    try:
        res = subprocess.run(
            ["gh", "run", "list", "-R", repo, "-w", workflow, "-s", "success", "-L", "1", "--json", "databaseId", "--jq", ".[0].databaseId"],
            check=True,
            capture_output=True,
            text=True,
        )
        run_id = res.stdout.strip()
        if not run_id:
            print(f"[-] {desc} failed: no successful runs found for {workflow} in {repo}")
            failures.append(desc)
            return False
        subprocess.run(
            ["gh", "run", "download", run_id, "-R", repo, "-n", artifact_name, "-D", dest_dir],
            check=True,
        )
        print(f"[+] downloaded {artifact_name} (run {run_id})")
        return True
    except (subprocess.CalledProcessError, OSError) as e:
        print(f"[-] {desc} failed: {e}")
        failures.append(desc)
        return False


def configure_hyprland() -> int:
    """Install native Hyprland (ANativeWindow + vendor EGL) from daz-9/hyprland-android-native and deploy configs."""
    _configure_gui_common()
    ok = True

    # 1. Android vendor EGL/GLES symlinks (~/.local/lib/android-egl)
    if os.access("/system/lib64/libEGL.so", os.R_OK) and os.access("/system/lib64/libGLESv2.so", os.R_OK):
        android_egl_dir = os.path.expanduser("~/.local/lib/android-egl")
        os.makedirs(android_egl_dir, exist_ok=True)
        for soname, target in (
            ("libEGL.so.1", "/system/lib64/libEGL.so"),
            ("libGLESv2.so.2", "/system/lib64/libGLESv2.so"),
        ):
            link_path = os.path.join(android_egl_dir, soname)
            if os.path.lexists(link_path):
                os.unlink(link_path)
            os.symlink(target, link_path)
        print("[+] linked Android vendor EGL/GLES in ~/.local/lib/android-egl")

    hypr_prefix = os.path.expanduser("~/.local/hyprland")
    local_bin = os.path.expanduser("~/.local/bin")
    for d in (
        os.path.join(hypr_prefix, "bin"),
        os.path.join(hypr_prefix, "lib"),
        os.path.join(hypr_prefix, "share"),
        local_bin,
    ):
        os.makedirs(d, exist_ok=True)

    # 2. Pull prebuilt Aquamarine + Hyprland tarball, hyprctl, and bridge APK from hyprland-android-native CI
    with tempfile.TemporaryDirectory() as tmp:
        if _download_gh_latest_artifact(
            HYPRLAND_ANDROID_REPO,
            "build-aquamarine-hyprland.yml",
            "hyprland-android-native-aarch64",
            tmp,
            "downloading Hyprland + Aquamarine ARM64 tarball",
        ):
            tarball = os.path.join(tmp, "hyprland-android-native-aarch64.tar.gz")
            if os.path.isfile(tarball):
                ok = run(f"tar -xzf '{tarball}' -C '{hypr_prefix}'", "extracting hyprland-android-native tarball") and ok
            else:
                print(f"[-] expected tarball not found: {tarball}")
                failures.append("extracting hyprland-android-native tarball")
                ok = False
        else:
            ok = False

        hyprctl_tmp = os.path.join(tmp, "hyprctl_art")
        os.makedirs(hyprctl_tmp, exist_ok=True)
        if _download_gh_latest_artifact(
            HYPRLAND_ANDROID_REPO,
            "build-hyprctl.yml",
            "hyprctl-aarch64",
            hyprctl_tmp,
            "downloading hyprctl ARM64 binary",
        ):
            src_hyprctl = os.path.join(hyprctl_tmp, "hyprctl")
            if os.path.isfile(src_hyprctl):
                for dest in (os.path.join(hypr_prefix, "bin", "hyprctl"), os.path.join(local_bin, "hyprctl")):
                    shutil.copyfile(src_hyprctl, dest)
                    os.chmod(dest, 0o755)
                print("[+] installed ~/.local/bin/hyprctl")

        apk_dest = os.path.join(hypr_prefix, "share", "hyprland-android-bridge.apk")
        apk_tmp = os.path.join(tmp, "apk_art")
        os.makedirs(apk_tmp, exist_ok=True)
        apk_src = None
        if _download_gh_latest_artifact(
            HYPRLAND_ANDROID_REPO,
            "build-bridge-apk.yml",
            "hyprland-android-bridge-debug-apk",
            apk_tmp,
            "downloading Hyprland Android Bridge APK",
        ):
            cand = os.path.join(apk_tmp, "app-debug.apk")
            if os.path.isfile(cand):
                apk_src = cand
        if apk_src is None:
            local_apk = os.path.join(HYPRLAND_ANDROID_DIR, "hyprland-android-bridge.apk")
            if os.path.isfile(local_apk):
                apk_src = local_apk
                print(f"[+] using local bridge APK: {local_apk}")

        if apk_src:
            if os.path.exists(apk_dest):
                os.chmod(apk_dest, 0o644)
            shutil.copyfile(apk_src, apk_dest)
            # Android 14+ requires APKs in CLASSPATH to be read-only
            os.chmod(apk_dest, 0o444)
            print(f"[+] installed {apk_dest} (chmod 444)")
            if shutil.which("rish"):
                rc = subprocess.run(["rish", "-c", f"pm install -r '{apk_dest}'"]).returncode
                if rc == 0:
                    print("[+] installed dev.hyprandroid.bridge APK via rish")
                else:
                    print(f"[!] rish pm install failed (rc={rc}); install {apk_dest} manually if needed")

    # 3. Install hypr-android launcher (prefer local project checkout, else raw GitHub)
    launcher_dest = os.path.join(local_bin, "hypr-android")
    local_launcher = os.path.join(HYPRLAND_ANDROID_DIR, "scripts", "hypr-android")
    if os.path.isfile(local_launcher):
        shutil.copyfile(local_launcher, launcher_dest)
        os.chmod(launcher_dest, 0o755)
        print(f"[+] installed ~/.local/bin/hypr-android from {local_launcher}")
    else:
        ok = run(
            f"curl -fsSL '{HYPRLAND_ANDROID_RAW}/scripts/hypr-android' -o '{launcher_dest}.tmp' && chmod 0755 '{launcher_dest}.tmp' && mv '{launcher_dest}.tmp' '{launcher_dest}'",
            "installing ~/.local/bin/hypr-android",
        ) and ok

    # 4. Deploy Hyprland + Quickshell dotfiles from termux-dotfiles
    hypr_assets = [
        (("dotfiles", "hypr", "hyprland.lua"), "~/.config/hypr/hyprland.lua", 0o644),
        (("dotfiles", "quickshell", "hyprland.qml"), "~/.config/quickshell/hyprland.qml", 0o644),
        (("dotfiles", "quickshell", "launch-wayland.sh"), "~/.config/quickshell/launch-wayland.sh", 0o755),
        (("dotfiles", "wayland", "quit-wayland.sh"), "~/.config/quickshell/quit-wayland.sh", 0o755),
        (("dotfiles", "wayland", "foot", "foot.ini"), "~/.config/foot/foot.ini", 0o644),
    ]
    for src_parts, dest_raw, mode in hypr_assets:
        ok = _install_asset(src_parts, dest_raw, mode) and ok

    return 0 if ok else 1
