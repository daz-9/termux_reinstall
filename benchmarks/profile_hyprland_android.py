#!/data/data/com.termux/files/usr/bin/env python3
"""
Hyprland Android Native + qs-native-go + Quickshell benchmark suite.

Profiles the native Android EGL Hyprland stack (`hypr-android`) on
Samsung Galaxy Tab S9 FE+ (Exynos 1380 / ARM Mali-G68 MC5):
  - Preflight checks (hypr-android, hyprctl, vendor EGL symlinks, APK perms, qs-native-go)
  - Compositor cold startup latency (in --headless mode)
  - `hyprctl` IPC latency (avg / p95 / max ms)
  - `qs-native-go` D-Bus daemon RPC latency (avg / p95 / max ms)
  - Steady-state CPU% and RSS for HyprLauncher, qs-native-go, quickshell, swaybg
  - Optional Quickshell WidgetHub / QuickSettings drawer animation FPS (--with-quickshell)
  - Optional Wayland `foot` 2D ANSI scroll throughput (--with-foot)

Modes:
  --live      Attach to the currently running Hyprland session (safe, never kills it)
  --headless  Launch an isolated `hypr-android --headless` session (default if not --live)

Usage:
  python3 ~/projects/termux_reinstall/benchmarks/profile_hyprland_android.py --live
  python3 ~/projects/termux_reinstall/benchmarks/profile_hyprland_android.py --headless --with-quickshell --with-foot
"""
import argparse
import json
import os
import re
import shutil
import statistics
import subprocess
import sys
import time
from pathlib import Path

PREFIX = os.environ.get("PREFIX", "/data/data/com.termux/files/usr")
HOME = os.environ.get("HOME", "/data/data/com.termux/files/home")
TMPDIR = os.environ.get("TMPDIR", f"{PREFIX}/tmp")
HYPR_RUNTIME = os.environ.get("XDG_RUNTIME_DIR", f"{PREFIX}/tmp/h")
CLK_TCK = os.sysconf(os.sysconf_names["SC_CLK_TCK"])

BENCH_DIR = Path(TMPDIR) / "qs_hyprland_bench"
RESULT_PATH = Path(TMPDIR) / "hyprland_android_bench_results.json"


def pct(vals: list[float], p: float) -> float:
    if not vals:
        return 0.0
    s = sorted(vals)
    idx = min(len(s) - 1, max(0, int(round((p / 100.0) * (len(s) - 1)))))
    return s[idx]


def summarize_ms(samples: list[float]) -> dict:
    if not samples:
        return {"count": 0, "avg_ms": 0.0, "p50_ms": 0.0, "p95_ms": 0.0, "max_ms": 0.0}
    return {
        "count": len(samples),
        "avg_ms": round(statistics.mean(samples), 2),
        "p50_ms": round(pct(samples, 50), 2),
        "p95_ms": round(pct(samples, 95), 2),
        "max_ms": round(max(samples), 2),
    }


def read_proc_stat(pid: int) -> float | None:
    try:
        data = Path(f"/proc/{pid}/stat").read_text()
        rparen = data.rfind(")")
        fields = data[rparen + 2 :].split()
        utime = int(fields[11])
        stime = int(fields[12])
        return (utime + stime) / CLK_TCK
    except Exception:
        return None


def read_proc_rss_mb(pid: int) -> float:
    try:
        for line in Path(f"/proc/{pid}/status").read_text().splitlines():
            if line.startswith("VmRSS:"):
                kb = int(line.split()[1])
                return round(kb / 1024.0, 2)
    except Exception:
        pass
    return 0.0


def find_pids(pattern: str) -> list[int]:
    try:
        out = subprocess.check_output(["pgrep", "-f", pattern], text=True, stderr=subprocess.DEVNULL)
        return [int(x) for x in out.split() if x.strip().isdigit()]
    except Exception:
        return []


def sample_processes(duration_s: float = 3.0) -> dict:
    targets = {
        "hyprland": r"dev\.hyprandroid\.bridge\.HyprLauncher",
        "qs-native-go": r"qs-native-go daemon",
        "quickshell": r"quickshell",
        "swaybg": r"swaybg",
    }
    t0 = time.monotonic()
    start_cpu: dict[str, dict[int, float]] = {}
    for name, pat in targets.items():
        pids = find_pids(pat)
        start_cpu[name] = {}
        for pid in pids:
            c = read_proc_stat(pid)
            if c is not None:
                start_cpu[name][pid] = c

    time.sleep(duration_s)
    dt = max(0.1, time.monotonic() - t0)

    report = {}
    for name, pid_map in start_cpu.items():
        if not pid_map:
            report[name] = {"running": False, "pids": [], "cpu_pct": 0.0, "rss_mb": 0.0}
            continue
        cpu_total = 0.0
        rss_total = 0.0
        alive = []
        for pid, c0 in pid_map.items():
            c1 = read_proc_stat(pid)
            if c1 is not None:
                alive.append(pid)
                cpu_total += max(0.0, (c1 - c0) / dt * 100.0)
                rss_total += read_proc_rss_mb(pid)
        report[name] = {
            "running": bool(alive),
            "pids": alive,
            "cpu_pct": round(cpu_total, 2),
            "rss_mb": round(rss_total, 2),
        }
    return report


def run_preflight() -> dict:
    bins = {
        "hypr-android": f"{HOME}/.local/bin/hypr-android",
        "hyprctl": f"{HOME}/.local/bin/hyprctl",
        "qs-native-go": f"{HOME}/.local/bin/qs-native-go",
        "quickshell": shutil.which("quickshell") or "",
        "foot": shutil.which("foot") or "",
        "swaybg": shutil.which("swaybg") or "",
    }
    egl_dir = Path(HOME) / ".local/lib/android-egl"
    apk = Path(HOME) / ".local/hyprland/share/hyprland-android-bridge.apk"
    return {
        "binaries": {k: bool(v and os.path.exists(v)) for k, v in bins.items()},
        "android_egl_symlinks": {
            "libEGL.so.1": (egl_dir / "libEGL.so.1").exists(),
            "libGLESv2.so.2": (egl_dir / "libGLESv2.so.2").exists(),
        },
        "bridge_apk_exists": apk.exists(),
        "bridge_apk_readonly": apk.exists() and not os.access(apk, os.W_OK),
        "dbus_session": bool(os.environ.get("DBUS_SESSION_BUS_ADDRESS")),
    }


def bench_hyprctl(env: dict, iterations: int = 20) -> dict:
    hyprctl = f"{HOME}/.local/bin/hyprctl"
    if not os.path.exists(hyprctl):
        return {"error": "hyprctl not found"}

    monitors_info = {}
    try:
        raw = subprocess.check_output([hyprctl, "monitors", "-j"], env=env, text=True, stderr=subprocess.DEVNULL)
        mons = json.loads(raw)
        if mons:
            m = mons[0]
            monitors_info = {
                "name": m.get("name"),
                "width": m.get("width"),
                "height": m.get("height"),
                "refreshRate": m.get("refreshRate"),
                "scale": m.get("scale"),
            }
    except Exception as e:
        monitors_info = {"error": str(e)}

    results = {"monitor": monitors_info, "commands": {}}
    for cmd in (["monitors", "-j"], ["clients", "-j"], ["activewindow", "-j"]):
        samples = []
        for _ in range(iterations):
            t0 = time.perf_counter()
            r = subprocess.run([hyprctl, *cmd], env=env, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
            dt_ms = (time.perf_counter() - t0) * 1000.0
            if r.returncode == 0:
                samples.append(dt_ms)
        results["commands"][" ".join(cmd)] = summarize_ms(samples)
    return results


def bench_qs_native_go(env: dict, iterations: int = 10) -> dict:
    bin_path = f"{HOME}/.local/bin/qs-native-go"
    if not os.path.exists(bin_path):
        return {"error": "qs-native-go not found"}
    if not env.get("DBUS_SESSION_BUS_ADDRESS") and not env.get("QS_NATIVE_DBUS_ADDR"):
        return {"skipped": "DBUS_SESSION_BUS_ADDRESS not set"}

    out = {}
    for subcmd in ("cpu", "audio", "wifi", "notifications"):
        samples = []
        ok_count = 0
        for _ in range(iterations):
            t0 = time.perf_counter()
            r = subprocess.run(
                [bin_path, subcmd],
                env=env,
                stdout=subprocess.DEVNULL,
                stderr=subprocess.DEVNULL,
                timeout=5,
            )
            dt_ms = (time.perf_counter() - t0) * 1000.0
            if r.returncode == 0:
                ok_count += 1
                samples.append(dt_ms)
        out[subcmd] = {**summarize_ms(samples), "ok": ok_count, "total": iterations}
    return out


def make_inject_qml(drawer: str, toggles: int = 8) -> str:
    toggle_call = "root.toggleQuickSettings();" if drawer == "quicksettings" else "root.toggleWidgets();"
    last_tick = toggles + 2
    return f"""
    // --- BENCHMARK HARNESS (auto-injected in temp copy) ---
    property int _benchToggleCount: 0
    property double _benchLastToggleMs: 0
    property bool _benchInAnim: false
    property var _benchAnimFrameMs: []

    FrameAnimation {{
        id: _benchFrameAnim
        running: true
        onTriggered: {{
            const ms = frameTime * 1000.0;
            if (ms > 0 && ms < 2000) {{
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
                console.log("BENCH_RESULT=" + JSON.stringify({{
                    drawer: "{drawer}",
                    anim_ms: root._benchAnimFrameMs,
                    toggles: {toggles}
                }}));
                Qt.quit();
            }}
        }}
    }}
    // --- END BENCHMARK HARNESS ---
"""


def bench_quickshell_drawer(env: dict, drawer: str = "widgets", toggles: int = 8) -> dict:
    qs_bin = shutil.which("quickshell")
    qs_cfg = Path(HOME) / ".config/quickshell"
    src_qml = qs_cfg / "hyprland.qml"
    if not src_qml.exists():
        src_qml = qs_cfg / "wayland.qml"
    if not qs_bin or not src_qml.exists():
        return {"skipped": "quickshell or hyprland.qml/wayland.qml not found"}

    if BENCH_DIR.exists():
        shutil.rmtree(BENCH_DIR)
    BENCH_DIR.mkdir(parents=True)
    os.symlink(qs_cfg / "components", BENCH_DIR / "components")

    src = src_qml.read_text()
    idx = src.rfind("}")
    qml_path = BENCH_DIR / f"{src_qml.stem}_{drawer}.qml"
    qml_path.write_text(src[:idx] + make_inject_qml(drawer, toggles) + "\n}\n")

    qenv = dict(env)
    qenv["QT_QPA_PLATFORM"] = "wayland"
    qenv["QT_QUICK_BACKEND"] = "software"
    for k in ("GALLIUM_DRIVER", "VK_DRIVER_FILES", "VK_ICD_FILENAMES", "LD_LIBRARY_PATH", "QSG_RHI_BACKEND"):
        qenv.pop(k, None)

    proc = subprocess.Popen(
        [qs_bin, "-p", str(qml_path)],
        env=qenv,
        stdout=subprocess.PIPE,
        stderr=subprocess.STDOUT,
        text=True,
    )
    try:
        out, _ = proc.communicate(timeout=25)
    except subprocess.TimeoutExpired:
        proc.kill()
        out, _ = proc.communicate()
        return {"error": "quickshell benchmark timed out"}

    m = re.search(r"BENCH_RESULT=(\{.*\})", out)
    if not m:
        return {"error": "no BENCH_RESULT found", "tail": out[-400:]}
    data = json.loads(m.group(1))
    ms = [float(x) for x in data.get("anim_ms", [])]
    stats = summarize_ms(ms)
    fps = round(1000.0 / stats["avg_ms"], 1) if stats["avg_ms"] > 0 else 0.0
    return {
        "drawer": drawer,
        "fps": fps,
        **stats,
        "jank_gt_20ms": sum(1 for x in ms if x > 20.0),
        "jank_gt_33ms": sum(1 for x in ms if x > 33.3),
    }


def bench_foot_scroll(env: dict, lines: int = 20000) -> dict:
    foot = shutil.which("foot")
    if not foot:
        return {"skipped": "foot not found"}
    script = f"seq 1 {lines} | awk '{{printf \"\\033[36m[%06d]\\033[0m Hyprland Android Mali-G68 2D scroll benchmark line\\n\", $1}}'"
    t0 = time.perf_counter()
    r = subprocess.run([foot, "-e", "sh", "-c", script], env=env, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, timeout=30)
    dt = max(0.001, time.perf_counter() - t0)
    return {
        "ok": r.returncode == 0,
        "lines": lines,
        "elapsed_s": round(dt, 3),
        "lines_per_sec": round(lines / dt, 1),
    }


def detect_hypr_signature(runtime_dir: str) -> str | None:
    p = Path(runtime_dir) / "hypr"
    if p.exists():
        for sock in sorted(p.glob("*/.socket.sock")):
            return sock.parent.name
    return None


def detect_wayland_display(runtime_dir: str) -> str:
    p = Path(runtime_dir)
    if p.exists():
        for sock in sorted(p.glob("wayland-*")):
            if not sock.name.endswith(".lock"):
                return sock.name
    return "wayland-1"


def main() -> None:
    ap = argparse.ArgumentParser(description="Hyprland Android Native benchmark suite")
    mode = ap.add_mutually_exclusive_group()
    mode.add_argument("--live", action="store_true", help="Attach to running Hyprland session (safe, non-destructive)")
    mode.add_argument("--headless", action="store_true", help="Launch isolated hypr-android --headless session")
    ap.add_argument("--with-quickshell", action="store_true", help="Run Quickshell drawer animation FPS harness")
    ap.add_argument("--drawer", choices=["widgets", "quicksettings"], default="widgets")
    ap.add_argument("--with-foot", action="store_true", help="Run Wayland foot 2D ANSI scroll benchmark")
    ap.add_argument("--sample-sec", type=float, default=3.0, help="Steady-state CPU/RSS sampling window")
    args = ap.parse_args()

    if not args.live and not args.headless:
        args.live = bool(find_pids(r"dev\.hyprandroid\.bridge\.HyprLauncher"))
        args.headless = not args.live

    env = dict(os.environ)
    env["XDG_RUNTIME_DIR"] = f"{PREFIX}/tmp/h"
    if args.headless:
        env.pop("HYPRLAND_INSTANCE_SIGNATURE", None)

    results = {
        "timestamp": time.strftime("%Y-%m-%d %H:%M:%S"),
        "mode": "live" if args.live else "headless",
        "preflight": run_preflight(),
    }

    hypr_proc = None
    try:
        if args.headless:
            t0 = time.perf_counter()
            hypr_proc = subprocess.Popen(
                [f"{HOME}/.local/bin/hypr-android", "--headless"],
                stdout=subprocess.DEVNULL,
                stderr=subprocess.DEVNULL,
            )
            ready = False
            for _ in range(100):
                time.sleep(0.1)
                sig = detect_hypr_signature(env["XDG_RUNTIME_DIR"])
                if not sig:
                    continue
                env["HYPRLAND_INSTANCE_SIGNATURE"] = sig
                r = subprocess.run(
                    [f"{HOME}/.local/bin/hyprctl", "monitors"],
                    env=env,
                    stdout=subprocess.DEVNULL,
                    stderr=subprocess.DEVNULL,
                )
                if r.returncode == 0:
                    ready = True
                    break
            results["cold_startup_s"] = round(time.perf_counter() - t0, 3) if ready else None
            if not ready:
                print("ERROR: headless Hyprland did not become ready", file=sys.stderr)
                sys.exit(1)

        env["WAYLAND_DISPLAY"] = detect_wayland_display(env["XDG_RUNTIME_DIR"])
        results["wayland_display"] = env["WAYLAND_DISPLAY"]

        results["hyprctl"] = bench_hyprctl(env)
        results["processes"] = sample_processes(args.sample_sec)
        results["qs_native_go"] = bench_qs_native_go(env)

        if args.with_quickshell:
            results["quickshell_drawer"] = bench_quickshell_drawer(env, drawer=args.drawer)
        if args.with_foot:
            results["foot_scroll"] = bench_foot_scroll(env)

    finally:
        if hypr_proc is not None:
            hypr_proc.terminate()
            try:
                hypr_proc.wait(timeout=3)
            except subprocess.TimeoutExpired:
                hypr_proc.kill()

    RESULT_PATH.write_text(json.dumps(results, indent=2) + "\n")
    print(json.dumps(results, indent=2))
    print(f"\nSaved results to {RESULT_PATH}")


if __name__ == "__main__":
    main()
