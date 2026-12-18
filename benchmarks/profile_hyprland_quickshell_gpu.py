#!/data/data/com.termux/files/usr/bin/env python3
"""
Hyprland Android Native — Quickshell GPU backend benchmark suite.

Compares Quickshell RHI backends (`software`, `opengl`, `vulkan`) on Hyprland
(`hypr-android`) using the consolidated 3-PanelWindow `hyprland-gpu.qml`
(and optionally the original 7-PanelWindow `hyprland.qml` baseline).

Injects a Qt 6 `FrameAnimation` harness into a temporary copy of the QML in
`$TMPDIR` (never modifies `~/.config/quickshell`), toggles `WidgetHub` and/or
`QuickSettings`, and reports:
  - Animation FPS, avg / p50 / p95 / max frame times (ms)
  - Jank counts (>16.7ms, >20ms, >33.3ms)
  - Quickshell CPU% and peak RSS (MB) during animation

Modes:
  --headless          Launch an isolated `hypr-android --headless` session (default if not running)
  --live              Attach to the currently running `hypr-android` session (never kills it)

Usage:
  python3 ~/projects/termux_reinstall/benchmarks/profile_hyprland_quickshell_gpu.py --headless
  python3 ~/projects/termux_reinstall/benchmarks/profile_hyprland_quickshell_gpu.py --headless --include-baseline --drawer both
  python3 ~/projects/termux_reinstall/benchmarks/profile_hyprland_quickshell_gpu.py --live --backends software,opengl,vulkan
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
PANVK_ICD = f"{PREFIX}/share/vulkan/icd.d/panfrost_icd.aarch64.json"
CLK_TCK = os.sysconf(os.sysconf_names["SC_CLK_TCK"])

BENCH_DIR = Path(TMPDIR) / "qs_hyprland_gpu_bench"
RESULT_PATH = Path(TMPDIR) / "hyprland_quickshell_gpu_results.json"

ALL_BACKENDS = ("software", "opengl", "vulkan")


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


def read_proc_cpu(pid: int) -> float | None:
    try:
        data = Path(f"/proc/{pid}/stat").read_text()
        rparen = data.rfind(")")
        fields = data[rparen + 2 :].split()
        return (int(fields[11]) + int(fields[12])) / CLK_TCK
    except Exception:
        return None


def read_proc_rss_mb(pid: int) -> float:
    try:
        for line in Path(f"/proc/{pid}/status").read_text().splitlines():
            if line.startswith("VmRSS:"):
                return round(int(line.split()[1]) / 1024.0, 2)
    except Exception:
        pass
    return 0.0


def find_pids(pattern: str) -> list[int]:
    try:
        out = subprocess.check_output(["pgrep", "-f", pattern], text=True, stderr=subprocess.DEVNULL)
        return [int(x) for x in out.split() if x.strip().isdigit()]
    except Exception:
        return []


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


def make_inject_qml(drawer: str, toggles: int = 8) -> str:
    toggle_call = "root.toggleQuickSettings();" if drawer == "quicksettings" else "root.toggleWidgets();"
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
                console.log("BENCH_RESULT=" + JSON.stringify({{
                    drawer: "{drawer}",
                    anim_ms: root._benchAnimFrameMs,
                    total_frames: root._benchAllFrameMs.length,
                    toggles: {toggles}
                }}));
                Qt.quit();
            }}
        }}
    }}
    // --- END BENCHMARK HARNESS ---
"""


def build_backend_env(base_env: dict, backend: str, rhi_info: bool = False) -> dict:
    qenv = dict(base_env)
    qenv["QT_QPA_PLATFORM"] = "wayland"
    qenv["QSG_RENDER_LOOP"] = "basic"
    for k in ("QT_QUICK_BACKEND", "QSG_RHI_BACKEND", "GALLIUM_DRIVER", "VK_DRIVER_FILES", "VK_ICD_FILENAMES", "LD_LIBRARY_PATH"):
        qenv.pop(k, None)

    if backend == "vulkan":
        qenv["QSG_RHI_BACKEND"] = "vulkan"
        qenv["VK_ICD_FILENAMES"] = os.environ.get("VK_ICD_FILENAMES", PANVK_ICD)
    elif backend == "opengl":
        qenv["QSG_RHI_BACKEND"] = "opengl"
    elif backend == "software":
        qenv["QT_QUICK_BACKEND"] = "software"
    else:
        raise ValueError(f"Unknown backend: {backend}")

    if rhi_info:
        qenv["QSG_INFO"] = "1"
    return qenv


def run_single_case(
    base_env: dict,
    qml_name: str,
    backend: str,
    drawer: str,
    toggles: int,
    rhi_info: bool,
) -> dict:
    qs_bin = shutil.which("quickshell")
    qs_cfg = Path(HOME) / ".config/quickshell"
    src_path = qs_cfg / qml_name
    if not qs_bin or not src_path.exists():
        return {"error": f"quickshell or {qml_name} not found"}

    if BENCH_DIR.exists():
        shutil.rmtree(BENCH_DIR)
    BENCH_DIR.mkdir(parents=True)
    os.symlink(qs_cfg / "components", BENCH_DIR / "components")

    src = src_path.read_text()
    idx = src.rfind("}")
    qml_path = BENCH_DIR / f"{src_path.stem}_{backend}_{drawer}.qml"
    qml_path.write_text(src[:idx] + make_inject_qml(drawer, toggles) + "\n}\n")

    qenv = build_backend_env(base_env, backend, rhi_info=rhi_info)

    t0 = time.monotonic()
    proc = subprocess.Popen(
        [qs_bin, "-p", str(qml_path)],
        env=qenv,
        stdout=subprocess.PIPE,
        stderr=subprocess.STDOUT,
        text=True,
    )

    peak_rss_mb = 0.0
    last_cpu = 0.0
    deadline = t0 + 30.0
    while proc.poll() is None and time.monotonic() < deadline:
        rss = read_proc_rss_mb(proc.pid)
        if rss > peak_rss_mb:
            peak_rss_mb = rss
        c = read_proc_cpu(proc.pid)
        if c is not None:
            last_cpu = c
        time.sleep(0.15)

    timed_out = proc.poll() is None
    if timed_out:
        proc.kill()
    out, _ = proc.communicate()
    elapsed_s = max(0.1, time.monotonic() - t0)
    cpu_pct = round((last_cpu / elapsed_s) * 100.0, 1)

    if timed_out:
        return {
            "qml": qml_name,
            "backend": backend,
            "drawer": drawer,
            "error": "timed out",
            "peak_rss_mb": peak_rss_mb,
            "cpu_pct": cpu_pct,
            "tail": out[-400:],
        }

    m = re.search(r"BENCH_RESULT=(\{.*\})", out)
    if not m:
        return {
            "qml": qml_name,
            "backend": backend,
            "drawer": drawer,
            "error": "no BENCH_RESULT found",
            "returncode": proc.returncode,
            "peak_rss_mb": peak_rss_mb,
            "cpu_pct": cpu_pct,
            "tail": out[-400:],
        }

    data = json.loads(m.group(1))
    ms = [float(x) for x in data.get("anim_ms", [])]
    stats = summarize_ms(ms)
    fps = round(1000.0 / stats["avg_ms"], 1) if stats["avg_ms"] > 0 else 0.0

    res = {
        "qml": qml_name,
        "backend": backend,
        "drawer": drawer,
        "fps": fps,
        **stats,
        "total_frames": int(data.get("total_frames", 0)),
        "jank_gt_16ms": sum(1 for x in ms if x > 16.7),
        "jank_gt_20ms": sum(1 for x in ms if x > 20.0),
        "jank_gt_33ms": sum(1 for x in ms if x > 33.3),
        "peak_rss_mb": peak_rss_mb,
        "cpu_pct": cpu_pct,
        "elapsed_s": round(elapsed_s, 2),
    }
    if rhi_info:
        rhi_lines = [ln.strip() for ln in out.splitlines() if "RHI" in ln or "QRhi" in ln or "Vulkan" in ln or "OpenGL" in ln]
        res["rhi_info"] = rhi_lines[:6]
    return res


def print_table(cases: list[dict]) -> None:
    hdr = f"{'QML':<18} {'Backend':<9} {'Drawer':<13} {'FPS':>6} {'Avg':>7} {'p95':>7} {'Max':>7} {'>20ms':>6} {'RSS MB':>8} {'CPU%':>6}"
    print("\n" + hdr)
    print("-" * len(hdr))
    for c in cases:
        if "error" in c:
            print(f"{c['qml']:<18} {c['backend']:<9} {c['drawer']:<13}  ERROR: {c['error']} (RSS {c.get('peak_rss_mb', 0):.1f} MB)")
            continue
        print(
            f"{c['qml']:<18} {c['backend']:<9} {c['drawer']:<13} "
            f"{c['fps']:>6.1f} {c['avg_ms']:>6.1f}m {c['p95_ms']:>6.1f}m {c['max_ms']:>6.1f}m "
            f"{c['jank_gt_20ms']:>6d} {c['peak_rss_mb']:>8.1f} {c['cpu_pct']:>6.1f}"
        )


def main() -> None:
    ap = argparse.ArgumentParser(description="Hyprland Quickshell GPU backend benchmark suite")
    mode = ap.add_mutually_exclusive_group()
    mode.add_argument("--live", action="store_true", help="Attach to running Hyprland session (safe, non-destructive)")
    mode.add_argument("--headless", action="store_true", help="Launch isolated hypr-android --headless session")
    ap.add_argument("--backends", default="software,opengl,vulkan", help="Comma-separated backends (software,opengl,vulkan)")
    ap.add_argument("--qml", default="hyprland-gpu.qml", help="Primary QML file in ~/.config/quickshell")
    ap.add_argument("--include-baseline", action="store_true", help="Also benchmark hyprland.qml (7-PanelWindow baseline)")
    ap.add_argument("--drawer", choices=["widgets", "quicksettings", "both"], default="widgets")
    ap.add_argument("--toggles", type=int, default=8, help="Number of drawer toggles per case")
    ap.add_argument("--rhi-info", action="store_true", help="Capture QSG_INFO=1 RHI adapter details")
    args = ap.parse_args()

    backends = [b.strip() for b in args.backends.split(",") if b.strip()]
    for b in backends:
        if b not in ALL_BACKENDS:
            print(f"Invalid backend '{b}'. Choose from: {', '.join(ALL_BACKENDS)}", file=sys.stderr)
            sys.exit(2)

    qmls = [args.qml]
    if args.include_baseline and "hyprland.qml" not in qmls:
        qmls.insert(0, "hyprland.qml")

    drawers = ["widgets", "quicksettings"] if args.drawer == "both" else [args.drawer]

    if not args.live and not args.headless:
        args.live = bool(find_pids(r"dev\.hyprandroid\.bridge\.HyprLauncher"))
        args.headless = not args.live

    env = dict(os.environ)
    env["XDG_RUNTIME_DIR"] = f"{PREFIX}/tmp/h"
    if args.headless:
        env.pop("HYPRLAND_INSTANCE_SIGNATURE", None)

    hypr_proc = None
    results = {
        "timestamp": time.strftime("%Y-%m-%d %H:%M:%S"),
        "mode": "live" if args.live else "headless",
        "toggles": args.toggles,
        "cases": [],
    }

    try:
        if args.headless:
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
            if not ready:
                print("ERROR: headless Hyprland did not become ready", file=sys.stderr)
                sys.exit(1)

        env["WAYLAND_DISPLAY"] = detect_wayland_display(env["XDG_RUNTIME_DIR"])
        results["wayland_display"] = env["WAYLAND_DISPLAY"]

        for qml_name in qmls:
            for backend in backends:
                for drawer in drawers:
                    print(f"[bench] {qml_name} | backend={backend} | drawer={drawer} ...", flush=True)
                    res = run_single_case(
                        env,
                        qml_name=qml_name,
                        backend=backend,
                        drawer=drawer,
                        toggles=args.toggles,
                        rhi_info=args.rhi_info,
                    )
                    results["cases"].append(res)
                    time.sleep(0.3)

    finally:
        if hypr_proc is not None:
            hypr_proc.terminate()
            try:
                hypr_proc.wait(timeout=3)
            except subprocess.TimeoutExpired:
                hypr_proc.kill()

    print_table(results["cases"])
    RESULT_PATH.write_text(json.dumps(results, indent=2) + "\n")
    print(f"\nSaved results to {RESULT_PATH}")


if __name__ == "__main__":
    main()
