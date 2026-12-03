use serde::Serialize;

/// Combined Termux:API and Shizuku diagnostics payload emitted by `qs-native android-status`.
#[allow(dead_code)]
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

pub fn cmd_android_status(args: &[String]) -> Result<(), String> {
    let sub = args.first().map(String::as_str).unwrap_or("probe");
    match sub {
        "probe" | "open-shizuku" | "dev-settings" => {
            // TODO: Port `_probe_termux_api`, `_probe_shizuku`, and `am start` launchers
            // from `daemons/scripts/quickshell/android_status.py`.
            Err("android-status is not implemented in the Rust rewrite yet".to_string())
        }
        other => Err(format!("unknown android-status action '{other}'")),
    }
}

#[cfg(test)]
mod tests {
    use super::*;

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
