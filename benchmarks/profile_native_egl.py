#!/data/data/com.termux/files/usr/bin/env python3
"""
Path 2A (--native-egl) verification & FPS/throughput benchmark suite.

Compares SwayFX on:
  1. --x11       (Zink + PanVK on termux-x11 :9, 2560x1600)
  2. --native-egl (Android native Mali-G68 EGL on headless by default, or live
                   Termux:GUI zero-copy AHB+fence SurfaceView when --tgui is passed)

Usage:
  python3 ~/termux_reinstall/benchmarks/profile_native_egl.py
  python3 ~/termux_reinstall/benchmarks/profile_native_egl.py --tgui
  python3 ~/termux_reinstall/benchmarks/profile_native_egl.py --only-native-egl
"""
import argparse
import json
import os
import pty
import re
import select
import shutil
import subprocess
import sys
import tempfile
import time
from pathlib import Path

PREFIX = os.environ.get("PREFIX", "/data/data/com.termux/files/usr")
HOME = os.environ.get("HOME", "/data/data/com.termux/files/home")
TMPDIR = os.environ.get("TMPDIR", f"{PREFIX}/tmp")
REPO_ROOT = Path(__file__).resolve().parent.parent
PANVK_ICD = f"{PREFIX}/share/vulkan/icd.d/panfrost_icd.aarch64.json"
CLK_TCK = os.sysconf(os.sysconf_names["SC_CLK_TCK"])
DISPLAY_NUM = ":9"
BENCH_DIR = Path(TMPDIR) / "qs_native_egl_bench"
RESULT_PATH = Path(TMPDIR) / "native_egl_bench_results.json"

INJECT_QML = """
    // --- BENCHMARK HARNESS (auto-injected in temp copy) ---
    property int _benchToggleCount: 0
    property double _benchLastToggleMs: 0
    property bool _benchInAnim: false
    property var _benchAnimFrameMs: []
    property var _benchAllFrameMs: []

    FrameAnimation {
        id: _benchFrameAnim
        running: true
        onTriggered: {
            const ms = frameTime * 1000.0;
            if (ms > 0 && ms < 2000) {
                root._benchAllFrameMs.push(ms);
                const now = Date.now();
                if (root._benchInAnim && (now - root._benchLastToggleMs) <= 300) {
                    root._benchAnimFrameMs.push(ms);
                }
            }
        }
    }

    Timer {
        id: _benchTimer
        interval: 600
        repeat: true
        running: true
        onTriggered: {
            root._benchToggleCount += 1;
            if (root._benchToggleCount >= 2 && root._benchToggleCount <= 9) {
                root._benchLastToggleMs = Date.now();
                root._benchInAnim = true;
                root.toggleWidgets();
            } else if (root._benchToggleCount === 10) {
                running = false;
                const a = root._benchAnimFrameMs;
                const all = root._benchAllFrameMs;
                console.log("BENCH_RESULT=" + JSON.stringify({
                    anim_frames: a.length,
                    anim_ms: a,
                    total_frames: all.length,
                    toggles: 8
                }));
                Qt.quit();
            }
        }
    }
    // --- END BENCHMARK HARNESS ---
"""


def read_proc(pid):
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
        "es2gears_wayland", "es2gears_waylan", "foot", "quickshell",
        "qs-native", "swaybg", "swayfx", "sway", "Xwayland", "termux-x11",
    ]:
        subprocess.run(["pkill", "-x", comm], stderr=subprocess.DEVNULL, stdout=subprocess.DEVNULL)
    subprocess.run(["pkill", "-f", "com\\.termux\\.x11 :9"], stderr=subprocess.DEVNULL, stdout=subprocess.DEVNULL)
    time.sleep(0.35)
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


def base_env():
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
        "WLR_GLES2_NO_DMABUF", "LD_LIBRARY_PATH", "LD_PRELOAD",
        "SWAYFX_NATIVE_EGL", "SWAYFX_ORIG_LD_LIBRARY_PATH",
        "QT_QUICK_BACKEND", "QSG_RHI_BACKEND", "QSG_RENDER_LOOP",
        "VK_DRIVER_FILES", "VK_ICD_FILENAMES", "QT_QPA_PLATFORM",
    ]:
        env.pop(k, None)
    return env


def prepare_bench_qml():
    if BENCH_DIR.exists():
        shutil.rmtree(BENCH_DIR)
    BENCH_DIR.mkdir(parents=True)
    os.symlink(f"{HOME}/.config/quickshell/components", BENCH_DIR / "components")
    src = Path(f"{HOME}/.config/quickshell/wayland.qml").read_text()
    idx = src.rfind("}")
    (BENCH_DIR / "wayland.qml").write_text(src[:idx] + INJECT_QML + "\n}\n")


def prepare_swayfx_bench_config(dst_path):
    lines = [
        l for l in Path(f"{HOME}/.config/swayfx/config").read_text().splitlines()
        if "launch-wayland.sh" not in l and "swaybg" not in l
    ]
    dst_path.write_text("\n".join(lines) + "\n")
    return dst_path


def run_sanity_checks():
    print("=== [1/3] Path 2A Sanity & Capability Checks ===", flush=True)
    checks = {}

    # 1. android-egl symlinks
    android_egl_dir = Path(HOME) / ".local" / "lib" / "android-egl"
    egl_link = android_egl_dir / "libEGL.so.1"
    gles_link = android_egl_dir / "libGLESv2.so.2"
    checks["android_egl_symlinks"] = (
        egl_link.exists() and gles_link.exists()
        and os.access("/system/lib64/libEGL.so", os.R_OK)
        and os.access("/system/lib64/libGLESv2.so", os.R_OK)
    )
    if not checks["android_egl_symlinks"]:
        raise RuntimeError(f"Missing android-egl symlinks in {android_egl_dir}")

    # 2. Built library symbols
    wlr_so = Path(HOME) / ".local" / "lib" / "libwlroots-0.20.so"
    sfx_so = Path(HOME) / ".local" / "lib" / "libscenefx-0.5.so"
    wlr_syms = subprocess.check_output(["nm", "-D", str(wlr_so)], text=True)
    sfx_syms = subprocess.check_output(["nm", "-D", str(sfx_so)], text=True)
    for sym in (
        "wlr_egl_create_image_from_ahb",
        "wlr_tgui_buffer_get_ahb",
        "wlr_tgui_buffer_get_format",
        "wlr_tgui_buffer_set_acquire_fence",
    ):
        if sym not in wlr_syms:
            raise RuntimeError(f"Missing symbol {sym} in {wlr_so}")
    if "wlr_egl_create_image_from_ahb" not in sfx_syms:
        raise RuntimeError(f"Missing symbol wlr_egl_create_image_from_ahb in {sfx_so}")
    checks["library_symbols"] = True

    # 3. Hardware probe (android_egl_probe.c)
    probe_src = REPO_ROOT / "daemons" / "native" / "android_egl_probe.c"
    probe_bin = Path(TMPDIR) / "android_egl_probe_bench"
    try:
        subprocess.check_call(["cc", "-O2", "-Wall", "-Wextra", str(probe_src), "-ldl", "-o", str(probe_bin)])
        probe_out = subprocess.check_output([str(probe_bin)], text=True)
    finally:
        probe_bin.unlink(missing_ok=True)
    checks["probe_output"] = [line.strip() for line in probe_out.splitlines() if line.strip()]
    if "vendor=Android" not in probe_out or "no_config=1 img_base=1 ahb=1 fence=1" not in probe_out:
        raise RuntimeError(f"Unexpected android_egl_probe output:\n{probe_out}")

    # 4. swayfx -d headless native EGL startup check
    with tempfile.TemporaryDirectory(prefix="swayfx_sanity_") as td:
        cfg = prepare_swayfx_bench_config(Path(td) / "swayfx.conf")
        env = base_env()
        env["XDG_RUNTIME_DIR"] = td
        env["WLR_BACKENDS"] = "headless"
        env["WLR_RENDERER"] = "gles2"
        env["WLR_GLES2_NO_DMABUF"] = "1"
        env["SWAYFX_NATIVE_EGL"] = "1"
        env["LD_LIBRARY_PATH"] = str(android_egl_dir)
        env["SWAYFX_ORIG_LD_LIBRARY_PATH"] = "__UNSET__"
        proc = subprocess.run(
            ["timeout", "2.5", f"{HOME}/.local/bin/swayfx", "-d", "-c", str(cfg)],
            env=env, capture_output=True, text=True,
        )
        log = proc.stderr + proc.stdout
        for needle in (
            "EGL vendor: Android",
            "Using Android native EGL (EGL_DEFAULT_DISPLAY)",
            "GL renderer: Mali-G68",
            "FX RENDERER: Shaders Initialized Successfully",
        ):
            if needle not in log:
                raise RuntimeError(f"swayfx native EGL sanity check missing '{needle}':\n{log[-1200:]}")
    checks["swayfx_native_egl_boot"] = True
    print("[+] Sanity checks passed: Android EGL, Mali-G68, AHB/Fence procs, FX shaders OK", flush=True)
    return checks


def run_gears_pty(cmd, env, watch_pids, duration_s=6.5):
    master, slave = pty.openpty()
    p = subprocess.Popen(cmd, env=env, stdin=slave, stdout=slave, stderr=slave, close_fds=True)
    os.close(slave)

    all_pids = list(watch_pids) + [p.pid]
    time.sleep(0.6)
    t0 = time.monotonic()
    s0 = {pid: read_proc(pid) for pid in all_pids}
    chunks = []
    peak_rss = {}
    while time.monotonic() - t0 < duration_s:
        r, _, _ = select.select([master], [], [], 0.25)
        if r:
            try:
                data = os.read(master, 4096)
                if data:
                    chunks.append(data.decode("utf-8", errors="ignore"))
            except OSError:
                break
        for pid in all_pids:
            m = read_proc(pid)
            if m:
                peak_rss[m[2]] = max(peak_rss.get(m[2], 0), m[1])
        if p.poll() is not None:
            break

    t1 = time.monotonic()
    s1 = {pid: read_proc(pid) for pid in all_pids}
    try:
        p.terminate()
        p.wait(timeout=1.5)
    except Exception:
        p.kill()
    while True:
        r, _, _ = select.select([master], [], [], 0.1)
        if not r:
            break
        try:
            data = os.read(master, 4096)
            if not data:
                break
            chunks.append(data.decode("utf-8", errors="ignore"))
        except OSError:
            break
    os.close(master)

    txt = "".join(chunks)
    fps_vals = [float(m.group(1)) for m in re.finditer(r"=\s*([0-9]+\.[0-9]+)\s*FPS", txt)]
    dt = max(t1 - t0, 0.001)
    cpu = {}
    for pid in all_pids:
        if s0.get(pid) and s1.get(pid):
            dticks = max(0, s1[pid][0] - s0[pid][0])
            comm = s1[pid][2]
            cpu[comm] = round(cpu.get(comm, 0.0) + (dticks / CLK_TCK) / dt * 100.0, 1)
    return {
        "fps": round(sum(fps_vals) / len(fps_vals), 1) if fps_vals else None,
        "cpu_by_proc": cpu,
        "rss_mb_by_proc": {k: round(v / 1024.0, 1) for k, v in peak_rss.items()},
        "tail": " | ".join([l.strip() for l in txt.splitlines() if l.strip()][-3:]),
    }


def summarize_frames(ms_list):
    if not ms_list:
        return {"frames": 0, "avg_fps": 0.0, "avg_ms": None, "p95_ms": None, "max_ms": None}
    s = sorted(ms_list)
    avg_ms = sum(s) / len(s)
    p95 = s[min(len(s) - 1, int(len(s) * 0.95))]
    return {
        "frames": len(s),
        "avg_fps": round(1000.0 / avg_ms, 1) if avg_ms > 0 else 0.0,
        "avg_ms": round(avg_ms, 1),
        "p95_ms": round(p95, 1),
        "max_ms": round(s[-1], 1),
    }


def run_qs_bench(qml_path, qs_env, watch_pids):
    log_path = Path(TMPDIR) / "qs_native_egl_run.log"
    with open(log_path, "w") as lf:
        p = subprocess.Popen(
            ["quickshell", "-p", str(qml_path)],
            env=qs_env, stdout=lf, stderr=subprocess.STDOUT,
        )
    all_pids = list(watch_pids) + [p.pid]
    time.sleep(0.6)
    t0 = time.monotonic()
    s0 = {pid: read_proc(pid) for pid in all_pids}
    peak_rss = {}
    while time.monotonic() - t0 < 12.0:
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
    cpu = {}
    for pid in all_pids:
        if s0.get(pid) and s1.get(pid):
            dticks = max(0, s1[pid][0] - s0[pid][0])
            comm = s1[pid][2]
            cpu[comm] = round(cpu.get(comm, 0.0) + (dticks / CLK_TCK) / dt * 100.0, 1)

    txt = log_path.read_text(errors="ignore")
    m = re.search(r"BENCH_RESULT=(\{.*\})", txt)
    if not m:
        return {
            "error": "no BENCH_RESULT",
            "cpu_by_proc": cpu,
            "rss_mb": {k: round(v / 1024.0, 1) for k, v in peak_rss.items()},
            "log_tail": "\n".join(txt.splitlines()[-8:]),
        }
    data = json.loads(m.group(1))
    anim = summarize_frames(data["anim_ms"])
    return {
        "anim_fps": anim["avg_fps"],
        "anim_frames": anim["frames"],
        "anim_frames_per_toggle": round(anim["frames"] / 8.0, 1),
        "frame_avg_ms": anim["avg_ms"],
        "frame_p95_ms": anim["p95_ms"],
        "frame_max_ms": anim["max_ms"],
        "cpu_by_proc": cpu,
        "rss_mb": {k: round(v / 1024.0, 1) for k, v in peak_rss.items()},
    }


def bench_stack(mode, use_tgui=False, refresh_hz=60):
    cleanup()
    env = base_env()
    env["XDG_SESSION_TYPE"] = "wayland"
    env["WLR_NO_HARDWARE_CURSORS"] = "1"
    env["WLR_RENDERER"] = "gles2"
    env["WLR_GLES2_NO_DMABUF"] = "1"

    watch_pids = []
    wm_env = env.copy()
    output_name = None

    if mode == "x11":
        label = "swayfx --x11 (Zink+PanVK)"
        wm_env["WLR_BACKENDS"] = "x11"
        wm_env["GALLIUM_DRIVER"] = "zink"
        wm_env["VK_DRIVER_FILES"] = PANVK_ICD
        wm_env["VK_ICD_FILENAMES"] = PANVK_ICD
        p_x11 = subprocess.Popen(["termux-x11", DISPLAY_NUM], env=env, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        for _ in range(50):
            if os.path.exists(f"{TMPDIR}/.X11-unix/X9"):
                break
            time.sleep(0.1)
        watch_pids.append(p_x11.pid)
        output_name = "X11-1"
    elif mode == "native-egl":
        backend = "tgui" if use_tgui else "headless"
        label = f"swayfx --native-egl ({backend}, Mali-G68)"
        wm_env["WLR_BACKENDS"] = backend
        wm_env["SWAYFX_NATIVE_EGL"] = "1"
        wm_env["SWAYFX_ORIG_LD_LIBRARY_PATH"] = "__UNSET__"
        wm_env["LD_LIBRARY_PATH"] = f"{HOME}/.local/lib/android-egl"
        if use_tgui:
            subprocess.run(
                ["am", "start", "--user", "0", "-n", "com.termux.gui/.GUIActivity"],
                stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
            )
            tgui_shim = Path(HOME) / ".local" / "lib" / "libtgui_fix.so"
            if tgui_shim.exists():
                wm_env["LD_PRELOAD"] = str(tgui_shim)
        else:
            output_name = "HEADLESS-1"
    else:
        raise ValueError(f"Unknown mode: {mode}")

    tmp_cfg = prepare_swayfx_bench_config(Path(TMPDIR) / f"swayfx_{mode}_bench.conf")
    try:
        t_start = time.monotonic()
        p_wm = subprocess.Popen(
            [f"{HOME}/.local/bin/swayfx", "-c", str(tmp_cfg)],
            env=wm_env, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
        )
        watch_pids.append(p_wm.pid)

        wl_sock = None
        for _ in range(80):
            for p in sorted(Path(TMPDIR).glob("wayland-*")):
                if not p.name.endswith(".lock"):
                    wl_sock = p.name
                    break
            if wl_sock:
                break
            time.sleep(0.1)

        sway_sock = None
        for _ in range(50):
            socks = sorted(Path(TMPDIR).glob("sway-ipc.*.sock"))
            if socks:
                sway_sock = str(socks[0])
                break
            time.sleep(0.1)

        startup_s = round(time.monotonic() - t_start, 2)
        if not wl_sock or not sway_sock:
            raise RuntimeError(f"{label} failed to initialize sockets (wl={wl_sock}, sway={sway_sock})")

        cenv = env.copy()
        cenv["WAYLAND_DISPLAY"] = wl_sock
        cenv["SWAYSOCK"] = sway_sock
        if output_name:
            subprocess.run(
                ["swaymsg", "-s", sway_sock, "output", output_name, "mode", f"2560x1600@{refresh_hz}Hz"],
                env=cenv, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
            )
        time.sleep(1.0)

        # 1. foot 2D ANSI scroll (3.0s)
        t_log = Path(TMPDIR) / "foot_native_egl_thru.txt"
        t_log.unlink(missing_ok=True)
        script = (
            f"python3 -c 'import sys,time; t0=time.monotonic(); i=0\n"
            f"while time.monotonic()-t0<3.0:\n"
            f" i+=1; sys.stdout.write(f\"\\x1b[38;5;{{(i%200)+16}}m[line {{i:06d}}] \"+\"#\"*80+\"\\x1b[0m\\n\")\n"
            f" if i%20==0: sys.stdout.flush()\n"
            f"open(\"{t_log}\",\"w\").write(str(i))'"
        )
        t0 = time.monotonic()
        s0 = {pid: read_proc(pid) for pid in watch_pids}
        pf = subprocess.Popen(["foot", "-e", "sh", "-c", script], env=cenv, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        pf.wait(timeout=8)
        dt = max(time.monotonic() - t0, 0.001)
        s1 = {pid: read_proc(pid) for pid in watch_pids}
        lines = int(t_log.read_text().strip()) if t_log.exists() else 0
        wm_m0, wm_m1 = s0.get(p_wm.pid), s1.get(p_wm.pid)
        foot_wm_cpu = round(((wm_m1[0] - wm_m0[0]) / CLK_TCK) / dt * 100.0, 1) if wm_m0 and wm_m1 else None

        # 2. es2gears_wayland (5s)
        zenv = cenv.copy()
        zenv["GALLIUM_DRIVER"] = "zink"
        zenv["VK_DRIVER_FILES"] = PANVK_ICD
        zenv["VK_ICD_FILENAMES"] = PANVK_ICD
        gears = run_gears_pty(["es2gears_wayland"], zenv, watch_pids)

        # 3. Quickshell WidgetHub panel FPS (8 toggles)
        qs_env = cenv.copy()
        qs_env["QT_QPA_PLATFORM"] = "wayland"
        qs_env["QT_QUICK_BACKEND"] = "software"
        qs = run_qs_bench(BENCH_DIR / "wayland.qml", qs_env, watch_pids)

        return {
            "config": label,
            "startup_s": startup_s,
            "foot_3s_lines": lines,
            "foot_lines_per_sec": round(lines / 3.0, 0),
            "foot_wm_cpu_pct": foot_wm_cpu,
            "es2gears": gears,
            "quickshell_panel": qs,
        }
    finally:
        cleanup()
        tmp_cfg.unlink(missing_ok=True)


def print_summary(results):
    print("\n=== Path 2A Benchmark Summary ===", flush=True)
    header = f"{'Config':<42} {'Boot':>5} {'Foot L/s':>9} {'Foot WM%':>8} {'Gears FPS':>9} {'QS FPS':>7} {'QS Avg':>7} {'QS p95':>7}"
    print(header)
    print("-" * len(header))
    for r in results["runs"]:
        gears_fps = r["es2gears"]["fps"]
        qs = r["quickshell_panel"]
        print(
            f"{r['config']:<42} "
            f"{r['startup_s']:>4.2f}s "
            f"{int(r['foot_lines_per_sec']):>9,} "
            f"{(str(r['foot_wm_cpu_pct']) + '%') if r['foot_wm_cpu_pct'] is not None else 'n/a':>8} "
            f"{str(gears_fps) if gears_fps is not None else 'n/a':>9} "
            f"{str(qs.get('anim_fps', 'n/a')):>7} "
            f"{(str(qs.get('frame_avg_ms')) + 'ms') if qs.get('frame_avg_ms') is not None else 'n/a':>7} "
            f"{(str(qs.get('frame_p95_ms')) + 'ms') if qs.get('frame_p95_ms') is not None else 'n/a':>7}"
        )


def main():
    parser = argparse.ArgumentParser(description="Path 2A (--native-egl) verification & FPS benchmark suite")
    parser.add_argument("--tgui", action="store_true", help="Benchmark live Termux:GUI (--native-egl) instead of headless")
    parser.add_argument("--only-native-egl", action="store_true", help="Skip --x11 baseline run")
    parser.add_argument("--skip-sanity", action="store_true", help="Skip capability & symbol sanity checks")
    parser.add_argument("--refresh", type=int, default=60, help="Output refresh rate in Hz for X11-1/HEADLESS-1 (default: 60)")
    args = parser.parse_args()

    prepare_bench_qml()
    results = {"sanity": None, "runs": []}
    try:
        if not args.skip_sanity:
            results["sanity"] = run_sanity_checks()
        print("=== [2/3] Running Benchmark Suite ===", flush=True)
        if not args.only_native_egl:
            print("[*] Benchmarking swayfx --x11 (Zink+PanVK)...", flush=True)
            results["runs"].append(bench_stack("x11", refresh_hz=args.refresh))
        print(f"[*] Benchmarking swayfx --native-egl ({'tgui' if args.tgui else 'headless'})...", flush=True)
        results["runs"].append(bench_stack("native-egl", use_tgui=args.tgui, refresh_hz=args.refresh))
    finally:
        cleanup()
        if BENCH_DIR.exists():
            shutil.rmtree(BENCH_DIR, ignore_errors=True)

    RESULT_PATH.write_text(json.dumps(results, indent=2))
    print("=== [3/3] Results written to", RESULT_PATH, "===", flush=True)
    print_summary(results)


if __name__ == "__main__":
    main()
