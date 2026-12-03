use serde::Serialize;

/// JSON payload emitted by `qs-native wifi status`.
#[allow(dead_code)]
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
#[allow(dead_code)]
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
#[allow(dead_code)]
#[derive(Debug, Serialize)]
pub struct WifiScanPayload {
    pub networks: Vec<WifiNetwork>,
    pub note: String,
    pub source: String,
}

/// Map Wi-Fi channel frequency in MHz to a human-readable band label.
#[allow(dead_code)]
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

pub fn cmd_wifi(args: &[String]) -> Result<(), String> {
    let sub = args.first().map(String::as_str).unwrap_or("status");
    match sub {
        "status" | "scan" | "toggle" | "connect" | "settings" => {
            // TODO: Port status/scan/toggle/connect/settings handlers from
            // `daemons/scripts/quickshell/wifi.py` using `termux-wifi-*` and `rish`.
            Err("wifi is not implemented in the Rust rewrite yet".to_string())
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
