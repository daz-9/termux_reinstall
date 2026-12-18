#!/data/data/com.termux/files/usr/bin/env python3
"""
X11 WM × Compositor benchmark suite (`Termux:X11 :9`).

Compares:
  - i3 + picom
  - i3 + fastcompmgr
  - bspwm + picom
  - bspwm + fastcompmgr

For each combination, launches an isolated `termux-x11 :9` session, measures
WM+compositor cold startup latency, injects the Qt 6 `FrameAnimation` harness
into a temporary copy of `~/.config/quickshell/shell.qml` (never modifies user
configs), toggles `WidgetHub`, and reports FPS, avg/p95/max frame times, jank
counts, CPU%, and peak RSS.

Usage:
  python3 ~/projects/termux_reinstall/benchmarks/profile_x11_compositors.py
  python3 ~/projects/termux_reinstall/benchmarks/profile_x11_compositors.py --cases i3-picom,i3-fastcompmgr,bspwm-picom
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
CLK_TCK = os.sysconf(os.sysconf_names["SC_CLK_TCK"])
DISPLAY_NUM = ":9"

BENCH_DIR = Path(TMPDIR) / "qs_x11_comp_bench"
RESULT_PATH = Path(TMPDIR) / "x11_compositors_bench_results.json"

ALL_CASES = [
    ("i3-picom", "i3", "picom"),
    ("i3-fastcompmgr", "i3", "fastcompmgr"),
    ("bspwm-picom", "bspwm", "picom"),
    ("bspwm-fastcompmgr", "bspwm", "fastcompmgr"),
]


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


def make_inject_qml(toggles: int = 8) -> str:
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
                root.toggleWidgets();
            }} else if (root._benchToggleCount === {last_tick}) {{
                running = false;
                console.log("BENCH_RESULT=" + JSON.stringify({{
                    anim_ms: root._benchAnimFrameMs,
                    toggles: {toggles}
                }}));
                Qt.quit();
            }}
        }}
    }}
    // --- END BENCHMARK HARNESS ---
"""


def prepare_qml(toggles: int) -> Path:
    qs_cfg = Path(HOME) / ".config/quickshell"
    src = (qs_cfg / "shell.qml").read_text()
    if BENCH_DIR.exists():
        shutil.rmtree(BENCH_DIR)
    BENCH_DIR.mkdir(parents=True)
    os.symlink(qs_cfg / "components", BENCH_DIR / "components")
    idx = src.rfind("}")
    out = BENCH_DIR / "shell.qml"
    out.write_text(src[:idx] + make_inject_qml(toggles) + "\n}\n")
    return out


def cleanup() -> None:
    for comm in ("quickshell", "i3", "bspwm", "picom", "fastcompmgr", "sxhkd", "polybar"):
        subprocess.run(["pkill", "-x", comm], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    subprocess.run(["pkill", "-f", f"com.termux.x11 {DISPLAY_NUM}"], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    subprocess.run(["pkill", "-f", f"termux-x11 {DISPLAY_NUM}"], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    time.sleep(0.3)
    for p in (f"{TMPDIR}/.X11-unix/X9", f"{TMPDIR}/.X9-lock", f"{TMPDIR}/bspwm_prof_sock"):
        try:
            os.unlink(p)
        except OSError:
            pass


def base_env() -> dict:
    env = os.environ.copy()
    env["PATH"] = f"{HOME}/.local/bin:{env.get('PATH', '')}"
    env["DISPLAY"] = DISPLAY_NUM
    env["TERMUX_X11_DISPLAY"] = DISPLAY_NUM
    env["XDG_RUNTIME_DIR"] = TMPDIR
    env["TMPDIR"] = TMPDIR
    env["XDG_CONFIG_HOME"] = f"{HOME}/.config"
    for k in (
        "WAYLAND_DISPLAY", "SWAYSOCK", "GALLIUM_DRIVER", "LIBGL_ALWAYS_SOFTWARE",
        "MESA_LOADER_DRIVER_OVERRIDE", "WLR_RENDERER", "WLR_BACKENDS",
        "LD_LIBRARY_PATH", "QT_QUICK_BACKEND", "QSG_RHI_BACKEND", "QSG_RENDER_LOOP",
        "VK_DRIVER_FILES", "VK_ICD_FILENAMES", "QT_QPA_PLATFORM",
    ):
        env.pop(k, None)
    return env


def start_x11(env: dict):
    p = subprocess.Popen(["termux-x11", DISPLAY_NUM], env=env, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    for _ in range(50):
        if os.path.exists(f"{TMPDIR}/.X11-unix/X9"):
            break
        time.sleep(0.1)
    return p


def start_wm(wm: str, env: dict):
    if wm == "i3":
        cfg = Path(HOME) / ".config/i3/config"
        cmd = ["i3", "-c", str(cfg)] if cfg.exists() else ["i3"]
        return subprocess.Popen(cmd, env=env, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    if wm == "bspwm":
        benv = dict(env)
        benv["BSPWM_SOCKET"] = f"{TMPDIR}/bspwm_prof_sock"
        return subprocess.Popen(["bspwm", "-c", "/dev/null"], env=benv, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    raise ValueError(f"Unknown WM: {wm}")


def start_compositor(comp: str, env: dict):
    if comp == "picom":
        cfg = Path(HOME) / ".config/picom/picom.conf"
        cmd = ["picom", "--backend", "xrender"]
        if cfg.exists():
            cmd.extend(["--config", str(cfg)])
        return subprocess.Popen(cmd, env=env, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    if comp == "fastcompmgr":
        return subprocess.Popen(["fastcompmgr", "-o", "0.4", "-r", "12", "-c"], env=env, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    raise ValueError(f"Unknown compositor: {comp}")


def run_case(name: str, wm: str, comp: str, qml_path: Path) -> dict:
    cleanup()
    env = base_env()

    t_boot = time.perf_counter()
    x11_p = start_x11(env)
    wm_p = start_wm(wm, env)
    time.sleep(0.4)
    comp_p = start_compositor(comp, env)
    time.sleep(0.4)
    boot_ms = round((time.perf_counter() - t_boot) * 1000.0, 1)

    qs_env = dict(env)
    qs_env["QT_QPA_PLATFORM"] = "xcb"
    qs_env["QT_QUICK_BACKEND"] = "software"

    log_path = Path(TMPDIR) / f"qs_x11_{name}.log"
    with open(log_path, "w") as lf:
        qs_p = subprocess.Popen(["quickshell", "-p", str(qml_path)], env=qs_env, stdout=lf, stderr=subprocess.STDOUT)

    watch = [wm_p.pid, comp_p.pid, qs_p.pid]
    time.sleep(0.5)
    t0 = time.monotonic()
    s0 = {pid: read_proc(pid) for pid in watch}
    peak_rss: dict[str, float] = {}

    while time.monotonic() - t0 < 20.0:
        if qs_p.poll() is not None:
            break
        for pid in watch:
            m = read_proc(pid)
            if m:
                peak_rss[m[2]] = max(peak_rss.get(m[2], 0.0), round(m[1] / 1024.0, 2))
        time.sleep(0.15)

    t1 = time.monotonic()
    s1 = {pid: read_proc(pid) for pid in watch}
    timed_out = qs_p.poll() is None

    for p in (qs_p, comp_p, wm_p, x11_p):
        if p.poll() is None:
            p.terminate()
            try:
                p.wait(timeout=2)
            except subprocess.TimeoutExpired:
                p.kill()

    dt = max(0.1, t1 - t0)
    cpu: dict[str, float] = {}
    for pid in watch:
        if s0.get(pid) and s1.get(pid):
            dticks = max(0, s1[pid][0] - s0[pid][0])
            comm = s1[pid][2]
            cpu[comm] = round(cpu.get(comm, 0.0) + (dticks / CLK_TCK) / dt * 100.0, 1)

    txt = log_path.read_text(errors="ignore")
    m = re.search(r"BENCH_RESULT=(\{.*\})", txt)
    if timed_out or not m:
        return {
            "case": name,
            "wm": wm,
            "compositor": comp,
            "boot_ms": boot_ms,
            "error": "timed out" if timed_out else "no BENCH_RESULT found",
            "cpu": cpu,
            "peak_rss_mb": peak_rss,
            "tail": txt[-300:],
        }

    data = json.loads(m.group(1))
    ms = [float(x) for x in data.get("anim_ms", [])]
    stats = summarize_ms(ms)
    fps = round(1000.0 / stats["avg_ms"], 1) if stats["avg_ms"] > 0 else 0.0

    return {
        "case": name,
        "wm": wm,
        "compositor": comp,
        "boot_ms": boot_ms,
        "fps": fps,
        **stats,
        "jank_gt_20ms": sum(1 for x in ms if x > 20.0),
        "jank_gt_33ms": sum(1 for x in ms if x > 33.3),
        "cpu": cpu,
        "peak_rss_mb": peak_rss,
    }


def print_table(cases: list[dict]) -> None:
    hdr = f"{'Case':<18} {'Boot':>7} {'FPS':>6} {'Avg':>7} {'p95':>7} {'Max':>7} {'>20ms':>6} {'>33ms':>6} {'Comp CPU%':>9} {'QS RSS':>8}"
    print("\n" + hdr)
    print("-" * len(hdr))
    for c in cases:
        if "error" in c:
            print(f"{c['case']:<18} {c['boot_ms']:>6.0f}m  ERROR: {c['error']}")
            continue
        comp_cpu = c["cpu"].get(c["compositor"], 0.0)
        qs_rss = c["peak_rss_mb"].get("quickshell", 0.0)
        print(
            f"{c['case']:<18} {c['boot_ms']:>6.0f}m {c['fps']:>6.1f} "
            f"{c['avg_ms']:>6.1f}m {c['p95_ms']:>6.1f}m {c['max_ms']:>6.1f}m "
            f"{c['jank_gt_20ms']:>6d} {c['jank_gt_33ms']:>6d} {comp_cpu:>8.1f}% {qs_rss:>7.1f}M"
        )


def main() -> None:
    ap = argparse.ArgumentParser(description="X11 WM x Compositor benchmark suite (i3/bspwm x picom/fastcompmgr)")
    ap.add_argument(
        "--cases",
        default="i3-picom,i3-fastcompmgr,bspwm-picom,bspwm-fastcompmgr",
        help="Comma-separated cases to run",
    )
    ap.add_argument("--toggles", type=int, default=6, help="Number of WidgetHub toggles per case")
    args = ap.parse_args()

    wanted = {c.strip() for c in args.cases.split(",") if c.strip()}
    selected = [t for t in ALL_CASES if t[0] in wanted]
    if not selected:
        print("No valid cases selected.", file=sys.stderr)
        sys.exit(2)

    qml_path = prepare_qml(args.toggles)
    results = {
        "timestamp": time.strftime("%Y-%m-%d %H:%M:%S"),
        "display": DISPLAY_NUM,
        "toggles": args.toggles,
        "cases": [],
    }

    try:
        for name, wm, comp in selected:
            print(f"[bench] {name} ({wm} + {comp}) ...", flush=True)
            res = run_case(name, wm, comp, qml_path)
            results["cases"].append(res)
    finally:
        cleanup()

    print_table(results["cases"])
    RESULT_PATH.write_text(json.dumps(results, indent=2) + "\n")
    print(f"\nSaved results to {RESULT_PATH}")


if __name__ == "__main__":
    main()
