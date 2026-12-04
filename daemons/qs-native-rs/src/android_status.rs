use std::env;
use std::net::{IpAddr, Ipv4Addr, SocketAddr, TcpStream};
use std::path::PathBuf;
use std::process::Command;
use std::thread;
use std::time::{Duration, Instant};

use serde::Serialize;
use serde_json::Value;

use crate::util::{run_command_timeout, spawn_detached, which};

const API_CLIS: &[&str] = &[
    "termux-battery-status",
    "termux-wifi-connectioninfo",
    "termux-toast",
    "termux-clipboard-get",
    "termux-notification",
    "termux-sensor",
];

/// Combined Termux:API and Shizuku diagnostics payload emitted by `qs-native android-status`.
#[derive(Debug, Serialize)]
pub struct AndroidStatusPayload {
    pub api_ok: bool,
    pub api_state: String,
    pub api_ver: String,
    pub api_ms: u64,
    pub api_detail: String,
    pub bat_power: String,
    pub bat_health: String,
    pub api_cmds: String,
    pub shizuku_ok: bool,
    pub shizuku_state: String,
    pub shizuku_ver: String,
    pub shizuku_uid: i32,
    pub shizuku_pid: u32,
    pub adb_tcp_open: bool,
    pub adb_port: u16,
    pub shizuku_detail: String,
    pub shz_rss_mb: u64,
    pub shz_uptime: String,
    pub adbd_state: String,
    pub adb_wifi: String,
    pub selinux: String,
    pub android_ver: String,
    pub dex_mode: String,
}

struct ApiProbeResult {
    api_ok: bool,
    api_state: String,
    api_ver: String,
    api_ms: u64,
    api_detail: String,
    bat_power: String,
    bat_health: String,
    api_cmds: String,
}

struct ShizukuProbeResult {
    shizuku_ok: bool,
    shizuku_state: String,
    shizuku_ver: String,
    shizuku_uid: i32,
    shizuku_pid: u32,
    adb_tcp_open: bool,
    adb_port: u16,
    shizuku_detail: String,
    shz_rss_mb: u64,
    shz_uptime: String,
    adbd_state: String,
    adb_wifi: String,
    selinux: String,
    android_ver: String,
    dex_mode: String,
    api_ver_pkg: String,
}

fn getprop(name: &str) -> String {
    let mut cmd = Command::new("getprop");
    cmd.arg(name);
    match run_command_timeout(&mut cmd, Duration::from_millis(800)) {
        Ok(out) if !out.timed_out => out.stdout.trim().to_string(),
        _ => String::new(),
    }
}

fn tcp_open(port: u16, timeout: Duration) -> bool {
    let addr = SocketAddr::new(IpAddr::V4(Ipv4Addr::LOCALHOST), port);
    TcpStream::connect_timeout(&addr, timeout).is_ok()
}

fn probe_termux_api() -> ApiProbeResult {
    let bat_bin = which("termux-battery-status");
    let ver = env::var("TERMUX_API_VERSION").unwrap_or_default();
    let cli_count = API_CLIS.iter().filter(|c| which(c).is_some()).count();
    let api_cmds = format!("{cli_count}/{} CLIs", API_CLIS.len());

    let Some(bat_path) = bat_bin else {
        return ApiProbeResult {
            api_ok: false,
            api_state: "Missing".to_string(),
            api_ver: ver,
            api_ms: 0,
            api_detail: "Install termux-api pkg".to_string(),
            bat_power: String::new(),
            bat_health: String::new(),
            api_cmds,
        };
    };

    let t0 = Instant::now();
    let mut cmd = Command::new(bat_path);
    match run_command_timeout(&mut cmd, Duration::from_millis(2500)) {
        Ok(out) if out.timed_out => ApiProbeResult {
            api_ok: false,
            api_state: "Timeout".to_string(),
            api_ver: ver,
            api_ms: 2500,
            api_detail: "Bridge timed out (>2.5s)".to_string(),
            bat_power: String::new(),
            bat_health: String::new(),
            api_cmds,
        },
        Ok(out) => {
            let ms = t0.elapsed().as_millis() as u64;
            let trimmed = out.stdout.trim();
            if out.success() && !trimmed.is_empty() {
                if let Ok(data) = serde_json::from_str::<Value>(trimmed) {
                    let mut parts = Vec::new();
                    if let Some(pct) = data.get("percentage").and_then(Value::as_f64) {
                        parts.push(format!("Bat {}%", pct as i64));
                    }
                    if let Some(temp) = data.get("temperature").and_then(Value::as_f64) {
                        parts.push(format!("{temp:.1}°C"));
                    }
                    parts.push(format!("{ms}ms"));

                    let mut power_parts = Vec::new();
                    let mv = data.get("voltage").and_then(Value::as_f64).unwrap_or(0.0);
                    let ua = data.get("current").and_then(Value::as_f64).unwrap_or(0.0);
                    if mv > 0.0 {
                        let w = (mv / 1000.0) * (ua / 1_000_000.0);
                        let ma = (ua / 1000.0).round() as i64;
                        power_parts.push(format!("{w:+.1}W"));
                        power_parts.push(format!("{:.2}V", mv / 1000.0));
                        power_parts.push(format!("{ma:+}mA"));
                    }

                    let health = data
                        .get("health")
                        .and_then(Value::as_str)
                        .unwrap_or("")
                        .to_uppercase();
                    let plugged = data
                        .get("plugged")
                        .and_then(Value::as_str)
                        .unwrap_or("")
                        .to_uppercase();
                    let health_parts: Vec<&str> = [health.as_str(), plugged.as_str()]
                        .into_iter()
                        .filter(|p| !p.is_empty())
                        .collect();

                    return ApiProbeResult {
                        api_ok: true,
                        api_state: "Ready".to_string(),
                        api_ver: ver,
                        api_ms: ms,
                        api_detail: parts.join(" · "),
                        bat_power: power_parts.join(" · "),
                        bat_health: health_parts.join(" · "),
                        api_cmds,
                    };
                }
            }
            ApiProbeResult {
                api_ok: false,
                api_state: "Offline".to_string(),
                api_ver: ver,
                api_ms: ms,
                api_detail: "Open Termux:API app".to_string(),
                bat_power: String::new(),
                bat_health: String::new(),
                api_cmds,
            }
        }
        Err(_) => ApiProbeResult {
            api_ok: false,
            api_state: "Offline".to_string(),
            api_ver: ver,
            api_ms: 0,
            api_detail: "Bridge error".to_string(),
            bat_power: String::new(),
            bat_health: String::new(),
            api_cmds,
        },
    }
}

fn ensure_dex_readonly(dex_path: &PathBuf) -> String {
    #[cfg(unix)]
    {
        use std::fs;
        use std::os::unix::fs::PermissionsExt;
        let Ok(meta) = fs::metadata(dex_path) else {
            return String::new();
        };
        let mut mode = meta.permissions().mode() & 0o777;
        if mode & 0o222 != 0
            && fs::set_permissions(dex_path, fs::Permissions::from_mode(0o400)).is_ok()
        {
            mode = 0o400;
        }
        format!("{mode:04o}")
    }
    #[cfg(not(unix))]
    {
        let _ = dex_path;
        String::new()
    }
}

fn parse_shizuku_probe_output(
    out: &str,
    ok_exit: bool,
    adbd_svc: String,
    adb_port: u16,
    adb_tcp_open: bool,
    android_ver: String,
    dex_mode: String,
) -> ShizukuProbeResult {
    let mut uid: i32 = -1;
    let mut pid: u32 = 0;
    let mut shz_rss_mb: u64 = 0;
    let mut shz_uptime = String::new();
    let mut shizuku_ver = String::new();
    let mut api_ver_pkg = String::new();
    let mut selinux = String::new();
    let mut adb_wifi = String::new();

    for raw_line in out.lines() {
        let line = raw_line.trim();
        if let Some(val) = line.strip_prefix("UID:") {
            if let Ok(parsed) = val.trim().parse::<i32>() {
                uid = parsed;
            }
        } else if let Some(rest) = line.strip_prefix("SHZ_PS:") {
            if line.contains("shizuku_server") {
                let toks: Vec<&str> = rest.split_whitespace().collect();
                if let Some(p) = toks.first().and_then(|t| t.parse::<u32>().ok()) {
                    pid = p;
                }
                if let Some(kb) = toks.get(1).and_then(|t| t.parse::<f64>().ok()) {
                    shz_rss_mb = (kb / 1024.0).round() as u64;
                }
                if let Some(et) = toks.get(2) {
                    shz_uptime = (*et).to_string();
                }
            }
        } else if line.starts_with("SHZ_VER:") {
            if let Some((_, ver)) = line.split_once("versionName=") {
                shizuku_ver = ver.trim().to_string();
            }
        } else if line.starts_with("API_VER:") {
            if let Some((_, ver)) = line.split_once("versionName=") {
                api_ver_pkg = ver.trim().to_string();
            }
        } else if let Some(val) = line.strip_prefix("SE:") {
            selinux = val.trim().to_string();
        } else if let Some(val) = line.strip_prefix("ADBW:") {
            match val.trim() {
                "1" => adb_wifi = "On".to_string(),
                "0" => adb_wifi = "Off".to_string(),
                _ => {}
            }
        }
    }

    if ok_exit && (uid == 0 || uid == 2000) {
        let mode_lbl = if uid == 0 { "Root" } else { "ADB" };
        let mut detail_parts = vec![format!("UID {uid}")];
        if pid > 0 {
            detail_parts.push(format!("PID {pid}"));
        }
        if adb_tcp_open {
            detail_parts.push(format!("TCP :{adb_port}"));
        }
        return ShizukuProbeResult {
            shizuku_ok: true,
            shizuku_state: format!("Active · {mode_lbl}"),
            shizuku_ver,
            shizuku_uid: uid,
            shizuku_pid: pid,
            adb_tcp_open,
            adb_port,
            shizuku_detail: detail_parts.join(" · "),
            shz_rss_mb,
            shz_uptime,
            adbd_state: adbd_svc,
            adb_wifi,
            selinux,
            android_ver,
            dex_mode,
            api_ver_pkg,
        };
    }

    let low = out.to_lowercase();
    let (state, detail) =
        if low.contains("permission") || low.contains("denied") || low.contains("unauthorized") {
            ("Denied".to_string(), "Grant Termux in Shizuku".to_string())
        } else {
            let suffix = if adb_tcp_open {
                format!(" · :{adb_port} open")
            } else {
                String::new()
            };
            ("Stopped".to_string(), format!("adbd {adbd_svc}{suffix}"))
        };

    ShizukuProbeResult {
        shizuku_ok: false,
        shizuku_state: state,
        shizuku_ver,
        shizuku_uid: uid,
        shizuku_pid: pid,
        adb_tcp_open,
        adb_port,
        shizuku_detail: detail,
        shz_rss_mb,
        shz_uptime,
        adbd_state: adbd_svc,
        adb_wifi,
        selinux,
        android_ver,
        dex_mode,
        api_ver_pkg,
    }
}

fn probe_shizuku() -> ShizukuProbeResult {
    let prefix = env::var("PREFIX").unwrap_or_else(|_| "/data/data/com.termux/files/usr".into());
    let dex_path = PathBuf::from(&prefix).join("share/rish-shizuku.dex");
    let adbd_svc = {
        let s = getprop("init.svc.adbd");
        if s.is_empty() {
            "unknown".to_string()
        } else {
            s
        }
    };
    let adb_port = getprop("service.adb.tcp.port")
        .parse::<u16>()
        .ok()
        .filter(|&p| p > 0)
        .unwrap_or(5555);
    let adb_tcp_open = tcp_open(adb_port, Duration::from_millis(200));
    let rel = getprop("ro.build.version.release");
    let sdk = getprop("ro.build.version.sdk");
    let android_ver = if !rel.is_empty() && !sdk.is_empty() {
        format!("Android {rel} (API {sdk})")
    } else if !rel.is_empty() {
        format!("Android {rel}")
    } else {
        String::new()
    };

    if !dex_path.exists() {
        let suffix = if adb_tcp_open {
            format!(" · :{adb_port} open")
        } else {
            String::new()
        };
        return ShizukuProbeResult {
            shizuku_ok: false,
            shizuku_state: "No rish".to_string(),
            shizuku_ver: String::new(),
            shizuku_uid: -1,
            shizuku_pid: 0,
            adb_tcp_open,
            adb_port,
            shizuku_detail: format!("No rish · adbd {adbd_svc}{suffix}"),
            shz_rss_mb: 0,
            shz_uptime: String::new(),
            adbd_state: adbd_svc,
            adb_wifi: String::new(),
            selinux: String::new(),
            android_ver,
            dex_mode: String::new(),
            api_ver_pkg: String::new(),
        };
    }

    let dex_mode = ensure_dex_readonly(&dex_path);
    let probe_cmd = "echo UID:$(id -u); \
        ps -A -o PID,RSS,ETIME,NAME 2>/dev/null | grep -m1 shizuku_server | sed 's/^/SHZ_PS:/'; \
        dumpsys package moe.shizuku.privileged.api 2>/dev/null | grep -m1 versionName= | sed 's/^/SHZ_VER:/'; \
        dumpsys package com.termux.api 2>/dev/null | grep -m1 versionName= | sed 's/^/API_VER:/'; \
        echo SE:$(getenforce 2>/dev/null); \
        echo ADBW:$(settings get global adb_wifi_enabled 2>/dev/null)";

    let app_proc = if PathBuf::from("/system/bin/app_process").exists() {
        "/system/bin/app_process".to_string()
    } else {
        which("app_process")
            .map(|p| p.to_string_lossy().into_owned())
            .unwrap_or_else(|| "app_process".to_string())
    };

    let mut cmd = Command::new(&app_proc);
    cmd.env_remove("LD_LIBRARY_PATH")
        .env_remove("LD_PRELOAD")
        .env("RISH_APPLICATION_ID", "com.termux")
        .arg(format!("-Djava.class.path={}", dex_path.display()))
        .arg("/system/bin")
        .arg("--nice-name=rish")
        .arg("rikka.shizuku.shell.ShizukuShellLoader")
        .arg("-c")
        .arg(probe_cmd);

    match run_command_timeout(&mut cmd, Duration::from_millis(2800)) {
        Ok(out) if out.timed_out => {
            let suffix = if adb_tcp_open {
                format!(" · :{adb_port}")
            } else {
                String::new()
            };
            ShizukuProbeResult {
                shizuku_ok: false,
                shizuku_state: "Stopped".to_string(),
                shizuku_ver: String::new(),
                shizuku_uid: -1,
                shizuku_pid: 0,
                adb_tcp_open,
                adb_port,
                shizuku_detail: format!("Timed out · adbd {adbd_svc}{suffix}"),
                shz_rss_mb: 0,
                shz_uptime: String::new(),
                adbd_state: adbd_svc,
                adb_wifi: String::new(),
                selinux: String::new(),
                android_ver,
                dex_mode,
                api_ver_pkg: String::new(),
            }
        }
        Ok(out) => parse_shizuku_probe_output(
            &out.combined(),
            out.success(),
            adbd_svc,
            adb_port,
            adb_tcp_open,
            android_ver,
            dex_mode,
        ),
        Err(err) => {
            let msg: String = err.to_string().chars().take(42).collect();
            ShizukuProbeResult {
                shizuku_ok: false,
                shizuku_state: "Error".to_string(),
                shizuku_ver: String::new(),
                shizuku_uid: -1,
                shizuku_pid: 0,
                adb_tcp_open,
                adb_port,
                shizuku_detail: msg,
                shz_rss_mb: 0,
                shz_uptime: String::new(),
                adbd_state: adbd_svc,
                adb_wifi: String::new(),
                selinux: String::new(),
                android_ver,
                dex_mode,
                api_ver_pkg: String::new(),
            }
        }
    }
}

pub fn cmd_android_status(args: &[String]) -> Result<(), String> {
    let sub = args.first().map(String::as_str).unwrap_or("probe");
    let am_bin = which("am")
        .map(|p| p.to_string_lossy().into_owned())
        .unwrap_or_else(|| "/system/bin/am".to_string());

    match sub {
        "open-shizuku" => spawn_detached(
            &am_bin,
            &[
                "start",
                "-n",
                "moe.shizuku.privileged.api/moe.shizuku.manager.MainActivity",
            ],
        ),
        "dev-settings" => spawn_detached(
            &am_bin,
            &[
                "start",
                "-a",
                "android.settings.APPLICATION_DEVELOPMENT_SETTINGS",
            ],
        ),
        "probe" => {
            let (mut api, shz) = thread::scope(|s| {
                let h_api = s.spawn(probe_termux_api);
                let h_shz = s.spawn(probe_shizuku);
                (
                    h_api.join().expect("api probe thread"),
                    h_shz.join().expect("shizuku probe thread"),
                )
            });
            if !shz.api_ver_pkg.is_empty() && api.api_ver.is_empty() {
                api.api_ver = shz.api_ver_pkg;
            }
            let payload = AndroidStatusPayload {
                api_ok: api.api_ok,
                api_state: api.api_state,
                api_ver: api.api_ver,
                api_ms: api.api_ms,
                api_detail: api.api_detail,
                bat_power: api.bat_power,
                bat_health: api.bat_health,
                api_cmds: api.api_cmds,
                shizuku_ok: shz.shizuku_ok,
                shizuku_state: shz.shizuku_state,
                shizuku_ver: shz.shizuku_ver,
                shizuku_uid: shz.shizuku_uid,
                shizuku_pid: shz.shizuku_pid,
                adb_tcp_open: shz.adb_tcp_open,
                adb_port: shz.adb_port,
                shizuku_detail: shz.shizuku_detail,
                shz_rss_mb: shz.shz_rss_mb,
                shz_uptime: shz.shz_uptime,
                adbd_state: shz.adbd_state,
                adb_wifi: shz.adb_wifi,
                selinux: shz.selinux,
                android_ver: shz.android_ver,
                dex_mode: shz.dex_mode,
            };
            let json = serde_json::to_string(&payload).map_err(|e| e.to_string())?;
            println!("{json}");
            Ok(())
        }
        other => Err(format!("unknown android-status action '{other}'")),
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn parses_active_shizuku_probe_output() {
        let sample = "\
UID:0
SHZ_PS:  18596  18432 01:12:04 shizuku_server
SHZ_VER:    versionName=13.5.4
API_VER:    versionName=0.53.0
SE:Enforcing
ADBW:1
";
        let res = parse_shizuku_probe_output(
            sample,
            true,
            "running".into(),
            5555,
            true,
            "Android 16 (API 36)".into(),
            "0400".into(),
        );
        assert!(res.shizuku_ok);
        assert_eq!(res.shizuku_state, "Active · Root");
        assert_eq!(res.shizuku_uid, 0);
        assert_eq!(res.shizuku_pid, 18596);
        assert_eq!(res.shz_rss_mb, 18);
        assert_eq!(res.shz_uptime, "01:12:04");
        assert_eq!(res.shizuku_ver, "13.5.4");
        assert_eq!(res.api_ver_pkg, "0.53.0");
        assert_eq!(res.selinux, "Enforcing");
        assert_eq!(res.adb_wifi, "On");
    }

    #[test]
    fn serializes_expected_json_keys() {
        let payload = AndroidStatusPayload {
            api_ok: true,
            api_state: "Ready".to_string(),
            api_ver: "0.53.0".to_string(),
            api_ms: 42,
            api_detail: "Bat 85% · 31.4°C · 42ms".to_string(),
            bat_power: "-2.1W · 3.95V · -530mA".to_string(),
            bat_health: "GOOD · UNPLUGGED".to_string(),
            api_cmds: "6/6 CLIs".to_string(),
            shizuku_ok: true,
            shizuku_state: "Active · ADB".to_string(),
            shizuku_ver: "13.5.4".to_string(),
            shizuku_uid: 2000,
            shizuku_pid: 1234,
            adb_tcp_open: true,
            adb_port: 5555,
            shizuku_detail: "UID 2000 · PID 1234 · TCP :5555".to_string(),
            shz_rss_mb: 18,
            shz_uptime: "01:23:45".to_string(),
            adbd_state: "running".to_string(),
            adb_wifi: "On".to_string(),
            selinux: "Enforcing".to_string(),
            android_ver: "Android 16 (API 36)".to_string(),
            dex_mode: "0400".to_string(),
        };
        let json = serde_json::to_string(&payload).expect("serialize android-status");
        assert!(json.contains("\"api_ok\":true"));
        assert!(json.contains("\"bat_power\":\"-2.1W · 3.95V · -530mA\""));
        assert!(json.contains("\"shizuku_uid\":2000"));
        assert!(json.contains("\"adb_tcp_open\":true"));
        assert!(json.contains("\"dex_mode\":\"0400\""));
    }
}
