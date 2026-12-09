#!/data/data/com.termux/files/usr/bin/env python3
"""
Vulkan / Wayland / Quickshell performance testing & diagnostic suite.

Built on the existing benchmark harness (profile_quickshell_panel.py &
profile_native_egl.py) to isolate why the new `sway-vulkan` stack is slow.

Features:
  - Preflight checks: `sway-vulkan` binary, PanVK ICD, `vulkaninfo` WSI support
  - Launches the stack via `sway-vulkan` (`--x11` on :9 by default, `--tgui` for
    live Termux:GUI zero-copy AHB, or `--headless` to isolate presentation)
  - Compares Quickshell RHI backends on `sway-vulkan`:
      1. QS `software` (`QT_QUICK_BACKEND=software`)
      2. QS `vulkan` (`QSG_RHI_BACKEND=vulkan`, default render loop)
      3. QS `vulkan` (`QSG_RHI_BACKEND=vulkan`, `QSG_RENDER_LOOP=basic`)
    plus optional baseline (`swayfx` GLES2 Zink/PanVK) with `--include-baseline`
  - Measures both `WidgetHub` and `QuickSettings` drawer animations with
    FPS, avg / p50 / p95 / max frame times, jank counts (>20ms, >33ms),
    per-process CPU%, peak RSS, and compositor/Qt diagnostic log snippets
  - Optional Wayland `foot` 2D scroll throughput test

Usage:
  python3 ~/projects/termux_reinstall/benchmarks/profile_vulkan_wayland.py
  python3 ~/projects/termux_reinstall/benchmarks/profile_vulkan_wayland.py --tgui
  python3 ~/projects/termux_reinstall/benchmarks/profile_vulkan_wayland.py --headless --rhi-info
  python3 ~/projects/termux_reinstall/benchmarks/profile_vulkan_wayland.py --include-baseline --drawer both
"""
import argparse
import json
import os
import re
import shutil
import subprocess
import sys
import time
from pathlib import Path

PREFIX = os.environ.get("PREFIX", "/data/data/com.termux/files/usr")
HOME = os.environ.get("HOME", "/data/data/com.termux/files/home")
TMPDIR = os.environ.get("TMPDIR", f"{PREFIX}/tmp")
PANVK_ICD = f"{PREFIX}/share/vulkan/icd.d/panfrost_icd.aarch64.json"
CLK_TCK = os.sysconf(os.sysconf_names["SC_CLK_TCK"])
DISPLAY_NUM = ":9"
BENCH_DIR = Path(TMPDIR) / "qs_vulkan_wayland_bench"
RESULT_PATH = Path(TMPDIR) / "vulkan_wayland_bench_results.json"


def make_inject_qml(drawer: str, toggles: int = 8) -> str:
    if drawer == "quicksettings":
        toggle_call = "root.toggleQuickSettings();"
    else:
        toggle_call = "root.toggleWidgets();"
    last_tick = toggles + 2
    return f"""
    // --- BENCHMARK HARNESS (auto-injected in temp copy) ---
    property int _benchToggleCount: 0
    property double _benchLastToggleMs: 0
    property bool _benchInAnim: false
    property var _benchAnimFrameMs: []
    property var _benchAllFrameMs: []

    FrameAnimation {{
        id: _benchFrameAnim
        running: true
        onTriggered: {{
            const ms = frameTime * 1000.0;
            if (ms > 0 && ms < 2000) {{
                root._benchAllFrameMs.push(ms);
                const now = Date.now();
                if (root._benchInAnim && (now - root._benchLastToggleMs) <= 350) {{
                    root._benchAnimFrameMs.push(ms);
                }}
            }}
        }}
    }}

    Timer {{
        id: _benchTimer
        interval: 650
        repeat: true
        running: true
        onTriggered: {{
            root._benchToggleCount += 1;
            if (root._benchToggleCount >= 2 && root._benchToggleCount <= {toggles + 1}) {{
                root._benchLastToggleMs = Date.now();
                root._benchInAnim = true;
                {toggle_call}
            }} else if (root._benchToggleCount === {last_tick}) {{
                running = false;
                const a = root._benchAnimFrameMs;
                const all = root._benchAllFrameMs;
                console.log("BENCH_RESULT=" + JSON.stringify({{
                    drawer: "{drawer}",
                    anim_frames: a.length,
                    anim_ms: a,
                    total_frames: all.length,
                    toggles: {toggles}
                }}));
                Qt.quit();
            }}
        }}
    }}
    // --- END BENCHMARK HARNESS ---
"""


def prepare_bench_qml(drawers: list[str]) -> dict[str, Path]:
    if BENCH_DIR.exists():
        shutil.rmtree(BENCH_DIR)
    BENCH_DIR.mkdir(parents=True)
    qs_cfg = Path(HOME) / ".config" / "quickshell"
    os.symlink(qs_cfg / "components", BENCH_DIR / "components")

    src = (qs_cfg / "wayland.qml").read_text()
    idx = src.rfind("}")
    paths: dict[str, Path] = {}
    for drawer in drawers:
        out = BENCH_DIR / f"wayland_{drawer}.qml"
        out.write_text(src[:idx] + make_inject_qml(drawer) + "\n}\n")
        paths[drawer] = out
    return paths


def read_proc(pid: int):
    try:
        stat = Path(f"/proc/{pid}/stat").read_text()
        rp = stat.rfind(")")
        comm = stat[stat.find("(") + 1 : rp]
        fields = stat[rp + 2 :].split()
        ticks = int(fields[11]) + int(fields[12])
        rss_kb = 0
        for line in Path(f"/proc/{pid}/status").read_text().splitlines():
            if line.startswith("VmRSS:"):
                rss_kb = int(line.split()[1])
                break
        return ticks, rss_kb, comm
    except OSError:
        return None


def cleanup():
    for comm in [
        "quickshell", "qs-native", "qs-native-go", "swaybg", "swayfx", "sway",
        "Xwayland", "foot", "termux-x11",
    ]:
        subprocess.run(["pkill", "-x", comm], stderr=subprocess.DEVNULL, stdout=subprocess.DEVNULL)
    subprocess.run(["pkill", "-f", f"com.termux.x11 {DISPLAY_NUM}"], stderr=subprocess.DEVNULL, stdout=subprocess.DEVNULL)
    time.sleep(0.4)
    for pat in [f"{TMPDIR}/.X11-unix/X9", f"{TMPDIR}/.X9-lock"]:
        try:
            os.unlink(pat)
        except OSError:
            pass
    for f in list(Path(TMPDIR).glob("wayland-*")) + list(Path(TMPDIR).glob("sway-ipc.*")):
        try:
            f.unlink()
        except OSError:
            pass


def base_env() -> dict[str, str]:
    env = os.environ.copy()
    env["PATH"] = f"{HOME}/.local/bin:{env.get('PATH', '')}"
    env["DISPLAY"] = DISPLAY_NUM
    env["TERMUX_X11_DISPLAY"] = DISPLAY_NUM
    env["XDG_RUNTIME_DIR"] = TMPDIR
    env["TMPDIR"] = TMPDIR
    env["XDG_CONFIG_HOME"] = f"{HOME}/.config"
    for k in [
        "WAYLAND_DISPLAY", "SWAYSOCK", "GALLIUM_DRIVER", "LIBGL_ALWAYS_SOFTWARE",
        "MESA_LOADER_DRIVER_OVERRIDE", "WLR_RENDERER", "WLR_BACKENDS",
        "WLR_GLES2_NO_DMABUF", "LD_LIBRARY_PATH", "QT_QUICK_BACKEND",
        "QSG_RHI_BACKEND", "QSG_RENDER_LOOP", "QSG_INFO", "VK_DRIVER_FILES",
        "VK_ICD_FILENAMES", "QT_QPA_PLATFORM", "SWAYFX_NATIVE_EGL",
    ]:
        env.pop(k, None)
    return env


def start_x11(env: dict[str, str]):
    p = subprocess.Popen(
        ["termux-x11", DISPLAY_NUM],
        env=env, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
    )
    for _ in range(50):
        if os.path.exists(f"{TMPDIR}/.X11-unix/X9"):
            break
        time.sleep(0.1)
    return p


def summarize_frames(ms_list: list[float]) -> dict:
    if not ms_list:
        return {
            "frames": 0, "avg_fps": 0.0, "avg_ms": None,
            "p50_ms": None, "p95_ms": None, "max_ms": None,
            "jank_20ms": 0, "jank_33ms": 0,
        }
    s = sorted(ms_list)
    n = len(s)
    avg_ms = sum(s) / n
    p50 = s[min(n - 1, int(n * 0.50))]
    p95 = s[min(n - 1, int(n * 0.95))]
    return {
        "frames": n,
        "avg_fps": round(1000.0 / avg_ms, 1) if avg_ms > 0 else 0.0,
        "avg_ms": round(avg_ms, 1),
        "p50_ms": round(p50, 1),
        "p95_ms": round(p95, 1),
        "max_ms": round(s[-1], 1),
        "jank_20ms": sum(1 for x in s if x > 20.0),
        "jank_33ms": sum(1 for x in s if x > 33.3),
    }


def preflight_checks() -> dict:
    checks = {}
    sway_vk = shutil.which("sway-vulkan") or (
        f"{HOME}/.local/bin/sway-vulkan" if os.path.isfile(f"{HOME}/.local/bin/sway-vulkan") else None
    )
    checks["sway_vulkan_path"] = sway_vk
    checks["panvk_icd_exists"] = os.path.exists(PANVK_ICD)

    if shutil.which("vulkaninfo") and checks["panvk_icd_exists"]:
        env = base_env()
        env["VK_ICD_FILENAMES"] = PANVK_ICD
        p = subprocess.run(
            ["vulkaninfo", "--summary"],
            env=env, capture_output=True, text=True, timeout=15,
        )
        out = p.stdout + "\n" + p.stderr
        dev = re.search(r"deviceName\s*=\s*(.+)", out)
        checks["vulkan_device"] = dev.group(1).strip() if dev else None
        checks["vk_khr_wayland_surface"] = "VK_KHR_wayland_surface" in out
        checks["vk_khr_xcb_surface"] = "VK_KHR_xcb_surface" in out
    else:
        checks["vulkan_device"] = None
        checks["vk_khr_wayland_surface"] = False
        checks["vk_khr_xcb_surface"] = False
    return checks


def make_clean_sway_config(src_cfg: Path, out_cfg: Path, backend: str) -> Path:
    lines = []
    if src_cfg.exists():
        for l in src_cfg.read_text().splitlines():
            if "launch-wayland.sh" in l or "quickshell" in l:
                continue
            lines.append(l)
    if backend == "tgui" and not any("TGUI-1" in l and "flipped-180" in l for l in lines):
        lines.append("output TGUI-1 transform flipped-180")
    out_cfg.write_text("\n".join(lines) + "\n")
    return out_cfg


def start_compositor(stack: str, backend: str, env: dict[str, str], debug_wm: bool = False):
    watch_pids = []
    if backend == "x11":
        p_x11 = start_x11(env)
        watch_pids.append(p_x11.pid)

    wm_log = Path(TMPDIR) / f"wm_{stack}_{backend}.log"
    if stack == "sway-vulkan":
        cfg = make_clean_sway_config(
            Path(HOME) / ".config" / "sway" / "config",
            Path(TMPDIR) / "sway_vulkan_bench.conf",
            backend,
        )
        sway_vk_bin = shutil.which("sway-vulkan") or f"{HOME}/.local/bin/sway-vulkan"
        cmd = [sway_vk_bin]
        if backend == "x11":
            cmd.append("--x11")
        elif backend == "tgui":
            cmd.append("--tgui")
        else:
            env["WLR_BACKENDS"] = "headless"
        if debug_wm:
            cmd.append("-d")
        cmd += ["-c", str(cfg)]
    elif stack == "swayfx-gles2":
        cfg = make_clean_sway_config(
            Path(HOME) / ".config" / "swayfx" / "config",
            Path(TMPDIR) / "swayfx_baseline_bench.conf",
            backend,
        )
        env["XDG_SESSION_TYPE"] = "wayland"
        env["WLR_BACKENDS"] = "headless" if backend == "headless" else backend
        env["WLR_RENDERER"] = "gles2"
        env["WLR_NO_HARDWARE_CURSORS"] = "1"
        env["WLR_GLES2_NO_DMABUF"] = "1"
        env["GALLIUM_DRIVER"] = "zink"
        env["VK_DRIVER_FILES"] = PANVK_ICD
        env["VK_ICD_FILENAMES"] = PANVK_ICD
        cmd = [f"{HOME}/.local/bin/swayfx", "-c", str(cfg)]
    elif stack == "swayfx-native-egl":
        cfg = make_clean_sway_config(
            Path(HOME) / ".config" / "swayfx" / "config",
            Path(TMPDIR) / "swayfx_native_egl_bench.conf",
            backend,
        )
        env["XDG_SESSION_TYPE"] = "wayland"
        env["WLR_BACKENDS"] = "headless" if backend == "headless" else backend
        env["WLR_RENDERER"] = "gles2"
        env["WLR_NO_HARDWARE_CURSORS"] = "1"
        env["WLR_GLES2_NO_DMABUF"] = "1"
        env["SWAYFX_NATIVE_EGL"] = "1"
        env["SWAYFX_ORIG_LD_LIBRARY_PATH"] = env.get("LD_LIBRARY_PATH", "__UNSET__")
        env["LD_LIBRARY_PATH"] = f"{HOME}/.local/lib/android-egl"
        cmd = [f"{HOME}/.local/bin/swayfx", "-c", str(cfg)]
    else:
        raise ValueError(f"Unknown stack: {stack}")

    t_start = time.monotonic()
    with open(wm_log, "w") as lf:
        p_wm = subprocess.Popen(cmd, env=env, stdout=lf, stderr=subprocess.STDOUT)
    watch_pids.append(p_wm.pid)

    wl_sock = None
    sway_sock = None
    for _ in range(100):
        if p_wm.poll() is not None:
            break
        if not wl_sock:
            for p in sorted(Path(TMPDIR).glob("wayland-*")):
                if not p.name.endswith(".lock"):
                    wl_sock = p.name
                    break
        if not sway_sock:
            socks = sorted(Path(TMPDIR).glob("sway-ipc.*.sock"))
            if socks:
                sway_sock = str(socks[0])
        if wl_sock and sway_sock:
            break
        time.sleep(0.1)

    startup_ms = round((time.monotonic() - t_start) * 1000.0, 1)

    if wl_sock and sway_sock and backend in ("x11", "headless"):
        out_name = "X11-1" if backend == "x11" else "HEADLESS-1"
        msg_env = env.copy()
        msg_env["WAYLAND_DISPLAY"] = wl_sock
        msg_env["SWAYSOCK"] = sway_sock
        swaymsg = (
            f"{HOME}/.local/sway-vulkan/bin/swaymsg"
            if stack == "sway-vulkan" and os.path.exists(f"{HOME}/.local/sway-vulkan/bin/swaymsg")
            else "swaymsg"
        )
        subprocess.run(
            [swaymsg, "-s", sway_sock, "output", out_name, "resolution", "2560x1600"],
            env=msg_env, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
        )

    return p_wm, watch_pids, wl_sock, sway_sock, startup_ms, wm_log


def run_qs_bench(qml_path: Path, qs_env: dict[str, str], watch_pids: list[int], timeout_s: float = 14.0) -> dict:
    log_path = Path(TMPDIR) / "qs_vulkan_run.log"
    with open(log_path, "w") as lf:
        p = subprocess.Popen(
            ["quickshell", "-p", str(qml_path)],
            env=qs_env, stdout=lf, stderr=subprocess.STDOUT,
        )
    all_pids = list(watch_pids) + [p.pid]
    time.sleep(0.6)
    t0 = time.monotonic()
    s0 = {pid: read_proc(pid) for pid in all_pids}
    peak_rss: dict[str, int] = {}
    while time.monotonic() - t0 < timeout_s:
        if p.poll() is not None:
            break
        for pid in all_pids:
            m = read_proc(pid)
            if m:
                peak_rss[m[2]] = max(peak_rss.get(m[2], 0), m[1])
        time.sleep(0.2)
    t1 = time.monotonic()
    s1 = {pid: read_proc(pid) for pid in all_pids}
    if p.poll() is None:
        p.terminate()
        try:
            p.wait(timeout=2)
        except Exception:
            p.kill()

    dt = max(t1 - t0, 0.001)
    cpu: dict[str, float] = {}
    for pid in all_pids:
        if s0.get(pid) and s1.get(pid):
            dticks = max(0, s1[pid][0] - s0[pid][0])
            comm = s1[pid][2]
            cpu[comm] = round(cpu.get(comm, 0.0) + (dticks / CLK_TCK) / dt * 100.0, 1)

    txt = log_path.read_text(errors="ignore")
    m = re.search(r"BENCH_RESULT=(\{.*\})", txt)
    rhi_lines = [
        l for l in txt.splitlines()
        if any(k in l for k in ("RHI", "Vulkan", "vulkan", "PanVK", "panfrost", "software", "QRhi", "swapchain", "ERROR", "WARN"))
    ][-10:]

    if not m:
        return {
            "error": "no BENCH_RESULT",
            "cpu_by_proc": cpu,
            "rss_mb": {k: round(v / 1024.0, 1) for k, v in peak_rss.items()},
            "rhi_notes": rhi_lines,
            "log_tail": "\n".join(txt.splitlines()[-10:]),
        }

    data = json.loads(m.group(1))
    anim = summarize_frames(data["anim_ms"])
    return {
        "drawer": data.get("drawer"),
        "anim_fps": anim["avg_fps"],
        "anim_frames": anim["frames"],
        "anim_frames_per_toggle": round(anim["frames"] / max(1, data.get("toggles", 8)), 1),
        "frame_avg_ms": anim["avg_ms"],
        "frame_p50_ms": anim["p50_ms"],
        "frame_p95_ms": anim["p95_ms"],
        "frame_max_ms": anim["max_ms"],
        "jank_20ms": anim["jank_20ms"],
        "jank_33ms": anim["jank_33ms"],
        "cpu_by_proc": cpu,
        "rss_mb": {k: round(v / 1024.0, 1) for k, v in peak_rss.items()},
        "rhi_notes": rhi_lines,
    }


def run_foot_scroll_bench(wl_env: dict[str, str], lines_count: int = 8000) -> dict:
    if not shutil.which("foot"):
        return {"skipped": "foot not installed"}
    marker = Path(TMPDIR) / "foot_vk_scroll_done.txt"
    if marker.exists():
        marker.unlink()
    cmd_str = (
        f"python3 -c 'import time; t0=time.monotonic(); "
        f"[print(f\"\\033[38;5;{{i%256}}mLine {{i:05d}} Vulkan Wayland 2D scroll benchmark payload\\033[0m\") for i in range({lines_count})]; "
        f"dt=time.monotonic()-t0; open(\"{marker}\", \"w\").write(str(dt))'"
    )
    p = subprocess.Popen(
        ["foot", "-e", "sh", "-c", cmd_str],
        env=wl_env, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
    )
    t0 = time.monotonic()
    while time.monotonic() - t0 < 20.0:
        if marker.exists():
            break
        time.sleep(0.1)
    if p.poll() is None:
        p.terminate()
    if not marker.exists():
        return {"error": "foot scroll timed out"}
    dt = float(marker.read_text().strip())
    return {
        "lines": lines_count,
        "elapsed_s": round(dt, 3),
        "lines_per_sec": round(lines_count / max(dt, 0.001), 1),
    }


def start_go_daemon(env: dict[str, str]):
    go_bin = Path(HOME) / ".local" / "bin" / "qs-native-go"
    if not go_bin.is_file() or not os.access(go_bin, os.X_OK):
        return None
    go_log = Path(TMPDIR) / "qs-native-go-bench.log"
    with open(go_log, "w") as lf:
        p = subprocess.Popen([str(go_bin), "daemon"], env=env, stdout=lf, stderr=subprocess.STDOUT)
    for _ in range(30):
        r = subprocess.run([str(go_bin), "cpu"], env=env, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        if r.returncode == 0:
            break
        time.sleep(0.05)
    return p


def bench_case(
    label: str,
    stack: str,
    backend: str,
    qs_mode: str,
    qml_paths: dict[str, Path],
    rhi_info: bool,
    run_foot: bool,
    debug_wm: bool,
    with_go_daemon: bool = False,
) -> dict:
    cleanup()
    env = base_env()
    p_go = start_go_daemon(env) if with_go_daemon else None
    p_wm, watch_pids, wl_sock, sway_sock, startup_ms, wm_log = start_compositor(
        stack, backend, env, debug_wm=debug_wm,
    )
    if p_go is not None:
        watch_pids.append(p_go.pid)
    if not wl_sock:
        wm_tail = wm_log.read_text(errors="ignore").splitlines()[-12:] if wm_log.exists() else []
        cleanup()
        return {
            "config": label,
            "error": "compositor failed to expose WAYLAND_DISPLAY",
            "startup_ms": startup_ms,
            "wm_log_tail": wm_tail,
        }

    qs_env = env.copy()
    qs_env["WAYLAND_DISPLAY"] = wl_sock
    if sway_sock:
        qs_env["SWAYSOCK"] = sway_sock
    qs_env["QT_QPA_PLATFORM"] = "wayland"
    if rhi_info:
        qs_env["QSG_INFO"] = "1"

    if qs_mode == "software":
        qs_env["QT_QUICK_BACKEND"] = "software"
        qs_env.pop("QSG_RHI_BACKEND", None)
        qs_env.pop("QSG_RENDER_LOOP", None)
    elif qs_mode == "vulkan-default":
        qs_env.pop("QT_QUICK_BACKEND", None)
        qs_env["QSG_RHI_BACKEND"] = "vulkan"
        qs_env["VK_ICD_FILENAMES"] = PANVK_ICD
        qs_env["VK_DRIVER_FILES"] = PANVK_ICD
    elif qs_mode == "vulkan-basic":
        qs_env.pop("QT_QUICK_BACKEND", None)
        qs_env["QSG_RHI_BACKEND"] = "vulkan"
        qs_env["QSG_RENDER_LOOP"] = "basic"
        qs_env["VK_ICD_FILENAMES"] = PANVK_ICD
        qs_env["VK_DRIVER_FILES"] = PANVK_ICD
    else:
        raise ValueError(f"Unknown qs_mode: {qs_mode}")

    time.sleep(0.8)
    drawer_results = {}
    for drawer, qml_path in qml_paths.items():
        drawer_results[drawer] = run_qs_bench(qml_path, qs_env, watch_pids)

    foot_res = run_foot_scroll_bench(qs_env) if run_foot else None
    wm_tail = [
        l for l in wm_log.read_text(errors="ignore").splitlines()
        if any(k in l.lower() for k in ("vulkan", "renderer", "error", "fail", "warn", "ahb", "dmabuf", "tgui"))
    ][-10:] if wm_log.exists() else []

    cleanup()
    res = {
        "config": label,
        "stack": stack,
        "backend": backend,
        "qs_mode": qs_mode,
        "startup_ms": startup_ms,
        "drawers": drawer_results,
        "wm_notes": wm_tail,
    }
    if foot_res is not None:
        res["foot_2d_scroll"] = foot_res
    return res


def print_summary(results: list[dict]):
    print("\n=== Vulkan / Wayland / Quickshell Benchmark Summary ===")
    hdr = f"{'Config':<42} {'Boot':>6} {'Drawer':<13} {'FPS':>5} {'Avg':>5} {'P95':>5} {'Max':>6} {'J33':>4} {'WM%':>5} {'QS%':>5}"
    print(hdr)
    print("-" * len(hdr))
    for r in results:
        if "error" in r:
            print(f"{r['config']:<42} {r.get('startup_ms', 0):>6.0f} ERROR: {r['error']}")
            continue
        for dname, d in r["drawers"].items():
            if "error" in d:
                print(f"{r['config']:<42} {r['startup_ms']:>6.0f} {dname:<13} ERROR: {d['error']}")
                continue
            cpu = d.get("cpu_by_proc", {})
            wm_cpu = cpu.get("sway", cpu.get("swayfx", 0.0))
            qs_cpu = cpu.get("quickshell", 0.0)
            print(
                f"{r['config']:<42} {r['startup_ms']:>6.0f} {dname:<13} "
                f"{d['anim_fps']:>5.1f} {str(d['frame_avg_ms']):>5} {str(d['frame_p95_ms']):>5} "
                f"{str(d['frame_max_ms']):>6} {d['jank_33ms']:>4} {wm_cpu:>5.1f} {qs_cpu:>5.1f}"
            )


def main():
    ap = argparse.ArgumentParser(description="Vulkan / Wayland / Quickshell performance suite")
    g = ap.add_mutually_exclusive_group()
    g.add_argument("--x11", action="store_true", help="Run sway-vulkan on nested termux-x11 :9 (default)")
    g.add_argument("--tgui", action="store_true", help="Run sway-vulkan on live Termux:GUI AHardwareBuffer")
    g.add_argument("--headless", action="store_true", help="Run sway-vulkan on WLR_BACKENDS=headless")
    ap.add_argument("--drawer", choices=["widgets", "quicksettings", "both"], default="widgets",
                    help="Which Quickshell drawer(s) to animate (default: widgets)")
    ap.add_argument("--include-baseline", action="store_true",
                    help="Also benchmark swayfx (GLES2 Zink/PanVK) for side-by-side comparison")
    ap.add_argument("--compare-zero-copy", action="store_true",
                    help="Head-to-head zero-copy comparison: sway-vulkan vs swayfx --native-egl (QS software)")
    ap.add_argument("--with-foot", action="store_true", help="Also run foot 2D ANSI scroll throughput test")
    ap.add_argument("--with-go-daemon", action="store_true", help="Start qs-native-go daemon before each run")
    ap.add_argument("--rhi-info", action="store_true", help="Enable QSG_INFO=1 to log Qt RHI backend details")
    ap.add_argument("--debug-wm", action="store_true", help="Pass -d to sway-vulkan for wlroots debug logs")
    ap.add_argument("--skip-checks", action="store_true", help="Skip preflight vulkaninfo/binary checks")
    ap.add_argument("--dry-run", action="store_true", help="Run preflight checks and print planned cases without launching")
    args = ap.parse_args()

    backend = "tgui" if args.tgui else ("headless" if args.headless else "x11")
    drawers = ["widgets", "quicksettings"] if args.drawer == "both" else [args.drawer]

    checks = {} if args.skip_checks else preflight_checks()
    if args.compare_zero_copy:
        cases = [
            (f"sway-vulkan ({backend}) — QS software", "sway-vulkan", backend, "software"),
            (f"swayfx --native-egl ({backend}) — QS software", "swayfx-native-egl", backend, "software"),
        ]
    else:
        cases = [
            (f"sway-vulkan ({backend}) — QS software", "sway-vulkan", backend, "software"),
            (f"sway-vulkan ({backend}) — QS vulkan", "sway-vulkan", backend, "vulkan-default"),
            (f"sway-vulkan ({backend}) — QS vulkan (basic)", "sway-vulkan", backend, "vulkan-basic"),
        ]
        if args.include_baseline:
            cases.append((f"swayfx gles2 ({backend}) — QS software", "swayfx-gles2", backend, "software"))

    if args.dry_run:
        print(json.dumps({"preflight": checks, "backend": backend, "drawers": drawers, "cases": [c[0] for c in cases]}, indent=2))
        return

    qml_paths = prepare_bench_qml(drawers)
    results = []
    for label, stack, be, qs_mode in cases:
        print(f"Running: {label} ...", flush=True)
        results.append(bench_case(label, stack, be, qs_mode, qml_paths, args.rhi_info, args.with_foot, args.debug_wm, args.with_go_daemon))

    payload = {"preflight": checks, "results": results}
    RESULT_PATH.write_text(json.dumps(payload, indent=2))
    print_summary(results)
    print(f"\nFull JSON saved to: {RESULT_PATH}")


if __name__ == "__main__":
    main()
