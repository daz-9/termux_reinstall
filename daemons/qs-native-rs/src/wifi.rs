use std::collections::{HashMap, HashSet};
use std::process::Command;
use std::time::Duration;

use serde::Serialize;
use serde_json::Value;

use crate::util::{rish_path, run_command_timeout, shell_quote, spawn_detached, which};

/// JSON payload emitted by `qs-native wifi status`.
#[derive(Debug, Serialize)]
pub struct WifiStatusPayload {
    pub ok: bool,
    pub enabled: bool,
    pub ssid: String,
    pub ip: String,
    pub rssi: i32,
    pub rate_mbps: i32,
    pub freq_mhz: u32,
    pub band: String,
}

/// Single Wi-Fi access point entry inside `WifiScanPayload`.
#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
pub struct WifiNetwork {
    pub ssid: String,
    pub rssi: i32,
    pub freq: u32,
    pub band: String,
    pub secure: bool,
    pub sec_type: String,
    pub saved: bool,
}

/// JSON payload emitted by `qs-native wifi scan [--rescan]`.
#[derive(Debug, Serialize)]
pub struct WifiScanPayload {
    pub networks: Vec<WifiNetwork>,
    pub note: String,
    pub source: String,
}

/// Map Wi-Fi channel frequency in MHz to a human-readable band label.
pub fn band_from_freq(freq: u32) -> &'static str {
    if freq >= 5925 {
        "6 GHz"
    } else if freq >= 4900 {
        "5 GHz"
    } else if freq >= 2400 {
        "2.4 GHz"
    } else {
        ""
    }
}

fn empty_status() -> WifiStatusPayload {
    WifiStatusPayload {
        ok: false,
        enabled: false,
        ssid: String::new(),
        ip: String::new(),
        rssi: 0,
        rate_mbps: 0,
        freq_mhz: 0,
        band: String::new(),
    }
}

fn get_status() -> WifiStatusPayload {
    let Some(bin_path) = which("termux-wifi-connectioninfo") else {
        return empty_status();
    };
    let mut cmd = Command::new(bin_path);
    let Ok(out) = run_command_timeout(&mut cmd, Duration::from_secs(2)) else {
        return empty_status();
    };
    let trimmed = out.stdout.trim();
    if !out.success() || trimmed.is_empty() {
        return empty_status();
    }
    let Ok(d) = serde_json::from_str::<Value>(trimmed) else {
        return empty_status();
    };

    let state = d
        .get("supplicant_state")
        .and_then(Value::as_str)
        .unwrap_or("")
        .to_uppercase();
    let ip = d
        .get("ip")
        .and_then(Value::as_str)
        .unwrap_or("")
        .trim()
        .to_string();
    let raw_ssid = d.get("ssid").and_then(Value::as_str).unwrap_or("").trim();
    let ssid = if raw_ssid.is_empty() || raw_ssid == "<unknown ssid>" {
        String::new()
    } else {
        raw_ssid.to_string()
    };
    let rssi = d.get("rssi").and_then(Value::as_i64).unwrap_or(0) as i32;
    let rate = d
        .get("link_speed_mbps")
        .and_then(Value::as_i64)
        .unwrap_or(0) as i32;
    let freq = d.get("frequency_mhz").and_then(Value::as_u64).unwrap_or(0) as u32;
    let enabled = state != "UNINITIALIZED" && state != "INTERFACE_DISABLED";
    let ok = state == "COMPLETED" && !ip.is_empty();

    WifiStatusPayload {
        ok,
        enabled,
        ssid,
        ip,
        rssi,
        rate_mbps: rate,
        freq_mhz: freq,
        band: band_from_freq(freq).to_string(),
    }
}

fn dedup_sort(entries: Vec<WifiNetwork>) -> Vec<WifiNetwork> {
    let mut by_ssid: HashMap<String, WifiNetwork> = HashMap::new();
    for item in entries {
        if item.ssid.is_empty() {
            continue;
        }
        match by_ssid.get(&item.ssid) {
            Some(prev) if prev.rssi >= item.rssi => {}
            _ => {
                by_ssid.insert(item.ssid.clone(), item);
            }
        }
    }
    let mut list: Vec<WifiNetwork> = by_ssid.into_values().collect();
    list.sort_by(|a, b| b.rssi.cmp(&a.rssi).then_with(|| a.ssid.cmp(&b.ssid)));
    list.truncate(12);
    list
}

fn is_bssid(tok: &str) -> bool {
    if tok.len() != 17 {
        return false;
    }
    for (i, b) in tok.bytes().enumerate() {
        if i % 3 == 2 {
            if b != b':' {
                return false;
            }
        } else if !b.is_ascii_hexdigit() {
            return false;
        }
    }
    true
}

fn parse_saved_network_line(s: &str) -> Option<String> {
    let mut parts = s.split_whitespace();
    let first = parts.next()?;
    if first.parse::<u32>().is_err() {
        return None;
    }
    let rest = s[first.len()..].trim();
    let last_ws = rest.rfind(char::is_whitespace)?;
    let sec = rest[last_ws..].trim().to_ascii_lowercase();
    if sec == "open" || sec == "owe" || sec.starts_with("wpa") || sec.starts_with("wep") {
        let ssid = rest[..last_ws].trim();
        if !ssid.is_empty() {
            return Some(ssid.to_string());
        }
    }
    None
}

fn parse_scan_line(line: &str) -> Option<WifiNetwork> {
    let trimmed = line.trim_start();
    let mut toks = trimmed.split_whitespace();
    let bssid = toks.next()?;
    if !is_bssid(bssid) {
        return None;
    }
    let freq: u32 = toks.next()?.parse().ok()?;
    let rssi: i32 = toks.next()?.parse().ok()?;
    let age = toks.next()?;

    // Locate the remainder of the line after the 4th token (age).
    let mut cursor = trimmed;
    for tok in [bssid, &freq.to_string(), &rssi.to_string(), age] {
        let pos = cursor.find(tok)?;
        cursor = &cursor[pos + tok.len()..];
    }
    let tail = cursor.trim();
    let (ssid, flags) = if let Some(bracket_idx) = tail.find('[') {
        (
            tail[..bracket_idx].trim(),
            tail[bracket_idx..].to_uppercase(),
        )
    } else {
        (tail, String::new())
    };
    if ssid.is_empty() {
        return None;
    }

    let secure = ["WPA", "RSN", "WEP", "EAP", "SAE", "PSK"]
        .iter()
        .any(|tok| flags.contains(tok));
    let sec_type = if !secure {
        if flags.contains("OWE") {
            "owe"
        } else {
            "open"
        }
    } else if flags.contains("SAE") {
        "wpa3"
    } else {
        "wpa2"
    };

    Some(WifiNetwork {
        ssid: ssid.to_string(),
        rssi,
        freq,
        band: band_from_freq(freq).to_string(),
        secure,
        sec_type: sec_type.to_string(),
        saved: false,
    })
}

fn parse_rish_scan_output(combined: &str) -> WifiScanPayload {
    let mut saved: HashSet<String> = HashSet::new();
    let mut raw_items: Vec<WifiNetwork> = Vec::new();

    for line in combined.lines() {
        let s = line.trim();
        if s.is_empty() || s.starts_with("BSSID") || s.starts_with("Network Id") {
            continue;
        }
        if let Some(saved_ssid) = parse_saved_network_line(s) {
            saved.insert(saved_ssid);
            continue;
        }
        if let Some(net) = parse_scan_line(line) {
            raw_items.push(net);
        }
    }

    for item in &mut raw_items {
        item.saved = saved.contains(&item.ssid);
    }

    let networks = dedup_sort(raw_items);
    let note = if networks.is_empty() {
        "No nearby networks found".to_string()
    } else {
        String::new()
    };

    WifiScanPayload {
        networks,
        note,
        source: "rish".to_string(),
    }
}

fn scan_via_rish(rescan: bool) -> Option<WifiScanPayload> {
    let rish = rish_path()?;
    let scan_prefix = if rescan {
        "cmd wifi start-scan >/dev/null 2>&1; "
    } else {
        ""
    };
    let shell_cmd =
        format!("{scan_prefix}cmd wifi list-scan-results; echo __NETS__; cmd wifi list-networks");
    let mut cmd = Command::new(rish);
    cmd.args(["-c", &shell_cmd]);
    let out = run_command_timeout(&mut cmd, Duration::from_secs(4)).ok()?;
    let combined = out.combined();
    if !out.success() || combined.trim().is_empty() {
        return None;
    }
    Some(parse_rish_scan_output(&combined))
}

fn scan_via_termux_api() -> WifiScanPayload {
    let Some(bin_path) = which("termux-wifi-scaninfo") else {
        return WifiScanPayload {
            networks: Vec::new(),
            note: "Install Termux:API or start Shizuku".to_string(),
            source: "none".to_string(),
        };
    };
    let mut cmd = Command::new(bin_path);
    let Ok(out) = run_command_timeout(&mut cmd, Duration::from_millis(3500)) else {
        return WifiScanPayload {
            networks: Vec::new(),
            note: "Wi-Fi scan failed".to_string(),
            source: "none".to_string(),
        };
    };
    let Ok(data) = serde_json::from_str::<Value>(if out.stdout.trim().is_empty() {
        "[]"
    } else {
        out.stdout.trim()
    }) else {
        return WifiScanPayload {
            networks: Vec::new(),
            note: "Wi-Fi scan failed".to_string(),
            source: "none".to_string(),
        };
    };

    if let Some(err) = data.get("API_ERROR").and_then(Value::as_str) {
        return WifiScanPayload {
            networks: Vec::new(),
            note: err.to_string(),
            source: "termux-api".to_string(),
        };
    }
    let Some(arr) = data.as_array() else {
        return WifiScanPayload {
            networks: Vec::new(),
            note: "No nearby networks found".to_string(),
            source: "termux-api".to_string(),
        };
    };

    let mut raw_items = Vec::new();
    for ap in arr {
        let Some(obj) = ap.as_object() else {
            continue;
        };
        let ssid = obj.get("ssid").and_then(Value::as_str).unwrap_or("").trim();
        if ssid.is_empty() || ssid == "<unknown ssid>" {
            continue;
        }
        let freq = obj
            .get("frequency_mhz")
            .and_then(Value::as_u64)
            .unwrap_or(0) as u32;
        let rssi = obj.get("rssi").and_then(Value::as_i64).unwrap_or(-99) as i32;
        let caps = obj
            .get("capabilities")
            .and_then(Value::as_str)
            .unwrap_or("")
            .to_uppercase();
        let secure = ["WPA", "RSN", "WEP", "EAP", "SAE", "PSK"]
            .iter()
            .any(|tok| caps.contains(tok));
        let sec_type = if !secure && caps.contains("OWE") {
            "owe"
        } else if !secure {
            "open"
        } else {
            "wpa2"
        };
        raw_items.push(WifiNetwork {
            ssid: ssid.to_string(),
            rssi,
            freq,
            band: band_from_freq(freq).to_string(),
            secure,
            sec_type: sec_type.to_string(),
            saved: false,
        });
    }

    let networks = dedup_sort(raw_items);
    let note = if networks.is_empty() {
        "No nearby networks found".to_string()
    } else {
        String::new()
    };
    WifiScanPayload {
        networks,
        note,
        source: "termux-api".to_string(),
    }
}

fn toggle_wifi(target: &str) -> Result<(), String> {
    let enable = target == "on";
    if let Some(rish) = rish_path() {
        let arg = if enable { "enabled" } else { "disabled" };
        let mut cmd = Command::new(rish);
        cmd.args(["-c", &format!("cmd wifi set-wifi-enabled {arg}")]);
        if let Ok(out) = run_command_timeout(&mut cmd, Duration::from_secs(3)) {
            if out.success() {
                return Ok(());
            }
        }
    }
    if let Some(bin) = which("termux-wifi-enable") {
        let mut cmd = Command::new(bin);
        cmd.arg(if enable { "true" } else { "false" });
        if run_command_timeout(&mut cmd, Duration::from_millis(2500)).is_ok() {
            return Ok(());
        }
    }
    Err("failed to toggle Wi-Fi".to_string())
}

fn open_settings() -> Result<(), String> {
    let am_bin = which("am")
        .map(|p| p.to_string_lossy().into_owned())
        .unwrap_or_else(|| "/system/bin/am".to_string());
    spawn_detached(&am_bin, &["start", "-a", "android.settings.WIFI_SETTINGS"])
}

fn connect_open(ssid: &str, sec_type: &str) -> Result<(), String> {
    let Some(rish) = rish_path() else {
        return open_settings();
    };
    if ssid.is_empty() {
        return open_settings();
    }
    let sec = if sec_type == "owe" { "owe" } else { "open" };
    let shell_cmd = format!("cmd wifi connect-network {} {sec}", shell_quote(ssid));
    let mut cmd = Command::new(rish);
    cmd.args(["-c", &shell_cmd]);
    match run_command_timeout(&mut cmd, Duration::from_secs(4)) {
        Ok(out) if out.success() => Ok(()),
        _ => Err("failed to connect to network".to_string()),
    }
}

pub fn cmd_wifi(args: &[String]) -> Result<(), String> {
    let sub = args.first().map(String::as_str).unwrap_or("status");
    match sub {
        "toggle" => {
            let target = args.get(1).map(String::as_str).unwrap_or("on");
            toggle_wifi(target)
        }
        "scan" => {
            let rescan = args.iter().skip(1).any(|a| a == "--rescan");
            let payload = scan_via_rish(rescan).unwrap_or_else(scan_via_termux_api);
            let json = serde_json::to_string(&payload).map_err(|e| e.to_string())?;
            println!("{json}");
            Ok(())
        }
        "connect" => {
            let ssid = args.get(1).map(String::as_str).unwrap_or("");
            let sec_type = args.get(2).map(String::as_str).unwrap_or("open");
            connect_open(ssid, sec_type)
        }
        "settings" => open_settings(),
        "status" => {
            let payload = get_status();
            let json = serde_json::to_string(&payload).map_err(|e| e.to_string())?;
            println!("{json}");
            Ok(())
        }
        other => Err(format!("unknown wifi action '{other}'")),
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn maps_wifi_frequency_bands() {
        assert_eq!(band_from_freq(2437), "2.4 GHz");
        assert_eq!(band_from_freq(5180), "5 GHz");
        assert_eq!(band_from_freq(5955), "6 GHz");
        assert_eq!(band_from_freq(0), "");
    }

    #[test]
    fn parses_rish_scan_and_saved_networks() {
        let raw = "\
    BSSID              Frequency      RSSI           Age(sec)     SSID                                 Flags
  aa:bb:cc:dd:ee:01       5180        -52             1.234      Home Net                             [WPA2-PSK-CCMP][ESS]
  aa:bb:cc:dd:ee:02       2437        -68             1.234      Home Net                             [WPA2-PSK-CCMP][ESS]
  aa:bb:cc:dd:ee:03       5745        -61             2.000      Guest Open                           [ESS]
__NETS__
Network Id      SSID                         Security type
0               Home Net                     wpa2
";
        let res = parse_rish_scan_output(raw);
        assert_eq!(res.source, "rish");
        assert_eq!(res.networks.len(), 2);
        assert_eq!(res.networks[0].ssid, "Home Net");
        assert_eq!(res.networks[0].rssi, -52);
        assert_eq!(res.networks[0].band, "5 GHz");
        assert!(res.networks[0].saved);
        assert!(res.networks[0].secure);
        assert_eq!(res.networks[1].ssid, "Guest Open");
        assert!(!res.networks[1].secure);
        assert_eq!(res.networks[1].sec_type, "open");
    }

    #[test]
    fn serializes_status_and_scan_payloads() {
        let status = WifiStatusPayload {
            ok: true,
            enabled: true,
            ssid: "HomeNet".to_string(),
            ip: "192.168.1.42".to_string(),
            rssi: -52,
            rate_mbps: 866,
            freq_mhz: 5180,
            band: band_from_freq(5180).to_string(),
        };
        let status_json = serde_json::to_string(&status).expect("serialize wifi status");
        assert!(status_json.contains("\"rate_mbps\":866"));
        assert!(status_json.contains("\"band\":\"5 GHz\""));

        let scan = WifiScanPayload {
            networks: vec![WifiNetwork {
                ssid: "HomeNet".to_string(),
                rssi: -52,
                freq: 5180,
                band: "5 GHz".to_string(),
                secure: true,
                sec_type: "wpa2".to_string(),
                saved: true,
            }],
            note: String::new(),
            source: "rish".to_string(),
        };
        let scan_json = serde_json::to_string(&scan).expect("serialize wifi scan");
        assert!(scan_json.contains("\"sec_type\":\"wpa2\""));
        assert!(scan_json.contains("\"saved\":true"));
    }
}
