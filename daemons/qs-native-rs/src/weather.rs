use std::env;
use std::fs;
use std::path::PathBuf;
use std::process::Command;
use std::time::{Duration, SystemTime, UNIX_EPOCH};

use serde::Serialize;
use serde_json::{json, Value};

use crate::util::{home_dir, run_command_timeout, which};

const DEFAULT_LATITUDE: f64 = 38.45772;
const DEFAULT_LONGITUDE: f64 = 27.1142;
const DEFAULT_LABEL: &str = "İzmir/Karşıyaka";
const DEFAULT_TIMEZONE: &str = "Europe/Istanbul";

const DAYS: [&str; 7] = ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"];
const MONTHS: [&str; 12] = [
    "Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec",
];

/// Single day forecast entry inside `WeatherPayload`.
#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
pub struct WeatherForecastDay {
    pub day: String,
    pub date: String,
    pub icon: String,
    pub tone: String,
    pub cond: String,
    pub hi: String,
    pub lo: String,
}

/// JSON payload emitted by `qs-native weather`.
#[derive(Debug, Serialize)]
pub struct WeatherPayload {
    pub ok: bool,
    pub location: String,
    pub temp: String,
    pub cond: String,
    pub detail: String,
    pub icon: String,
    pub tone: String,
    pub forecast: Vec<WeatherForecastDay>,
    pub ts: i64,
}

fn wmo_info(
    code: i64,
) -> (
    &'static str,
    &'static str,
    &'static str,
    &'static str,
    &'static str,
) {
    match code {
        0 => ("Clear Sky", "\u{f0599}", "\u{f0594}", "peach", "blue"),
        1 => ("Mostly Clear", "\u{f0595}", "\u{f0594}", "peach", "blue"),
        2 => (
            "Partly Cloudy",
            "\u{f0595}",
            "\u{f0595}",
            "peach",
            "subtext",
        ),
        3 => ("Overcast", "\u{f0590}", "\u{f0590}", "subtext", "subtext"),
        45 => ("Foggy", "\u{f0591}", "\u{f0591}", "subtext", "subtext"),
        48 => ("Rime Fog", "\u{f0591}", "\u{f0591}", "subtext", "subtext"),
        51 => ("Light Drizzle", "\u{f0597}", "\u{f0597}", "blue", "blue"),
        53 => ("Drizzle", "\u{f0597}", "\u{f0597}", "blue", "blue"),
        55 => ("Dense Drizzle", "\u{f0597}", "\u{f0597}", "blue", "blue"),
        56 | 57 => ("Freezing Drizzle", "\u{f0597}", "\u{f0597}", "teal", "teal"),
        61 => ("Light Rain", "\u{f0597}", "\u{f0597}", "blue", "blue"),
        63 => ("Rain", "\u{f0597}", "\u{f0597}", "blue", "blue"),
        65 => ("Heavy Rain", "\u{f0596}", "\u{f0596}", "blue", "blue"),
        66 => ("Freezing Rain", "\u{f0597}", "\u{f0597}", "teal", "teal"),
        67 => (
            "Heavy Freezing Rain",
            "\u{f0596}",
            "\u{f0596}",
            "teal",
            "teal",
        ),
        71 => ("Light Snow", "\u{f0598}", "\u{f0598}", "text", "text"),
        73 => ("Snow", "\u{f0598}", "\u{f0598}", "text", "text"),
        75 => ("Heavy Snow", "\u{f0598}", "\u{f0598}", "text", "text"),
        77 => ("Snow Grains", "\u{f0598}", "\u{f0598}", "text", "text"),
        80 => ("Light Showers", "\u{f0597}", "\u{f0597}", "blue", "blue"),
        81 => ("Showers", "\u{f0597}", "\u{f0597}", "blue", "blue"),
        82 => ("Heavy Showers", "\u{f0596}", "\u{f0596}", "blue", "blue"),
        85 => ("Snow Showers", "\u{f0598}", "\u{f0598}", "text", "text"),
        86 => (
            "Heavy Snow Showers",
            "\u{f0598}",
            "\u{f0598}",
            "text",
            "text",
        ),
        95 => ("Thunderstorm", "\u{f0593}", "\u{f0593}", "mauve", "mauve"),
        96 => (
            "Thunderstorm + Hail",
            "\u{f0593}",
            "\u{f0593}",
            "mauve",
            "mauve",
        ),
        99 => (
            "Severe Thunderstorm",
            "\u{f0593}",
            "\u{f0593}",
            "red",
            "red",
        ),
        _ => ("Cloudy", "\u{f0590}", "\u{f0590}", "subtext", "subtext"),
    }
}

fn config_path() -> PathBuf {
    let base = env::var_os("XDG_CONFIG_HOME")
        .filter(|v| !v.is_empty())
        .map(PathBuf::from)
        .unwrap_or_else(|| home_dir().join(".config"));
    base.join("quickshell/weather.json")
}

fn cache_dir() -> PathBuf {
    let base = env::var_os("XDG_CACHE_HOME")
        .filter(|v| !v.is_empty())
        .map(PathBuf::from)
        .unwrap_or_else(|| home_dir().join(".cache"));
    base.join("quickshell")
}

fn load_config() -> (f64, f64, String, String) {
    let mut lat = DEFAULT_LATITUDE;
    let mut lon = DEFAULT_LONGITUDE;
    let mut label = DEFAULT_LABEL.to_string();
    let mut tz = DEFAULT_TIMEZONE.to_string();

    if let Ok(text) = fs::read_to_string(config_path()) {
        if let Ok(cfg) = serde_json::from_str::<Value>(&text) {
            if let Some(v) = cfg.get("latitude").and_then(Value::as_f64) {
                lat = v;
            }
            if let Some(v) = cfg.get("longitude").and_then(Value::as_f64) {
                lon = v;
            }
            if let Some(v) = cfg
                .get("label")
                .and_then(Value::as_str)
                .filter(|s| !s.is_empty())
            {
                label = v.to_string();
            }
            if let Some(v) = cfg
                .get("timezone")
                .and_then(Value::as_str)
                .filter(|s| !s.is_empty())
            {
                tz = v.to_string();
            }
        }
    }

    if let Ok(v) = env::var("WEATHER_LAT")
        .and_then(|s| s.parse::<f64>().map_err(|_| env::VarError::NotPresent))
    {
        lat = v;
    }
    if let Ok(v) = env::var("WEATHER_LON")
        .and_then(|s| s.parse::<f64>().map_err(|_| env::VarError::NotPresent))
    {
        lon = v;
    }
    if let Ok(v) = env::var("WEATHER_LABEL") {
        if !v.is_empty() {
            label = v;
        }
    }
    if let Ok(v) = env::var("WEATHER_TIMEZONE") {
        if !v.is_empty() {
            tz = v;
        }
    }

    (lat, lon, label, tz)
}

fn url_encode(s: &str) -> String {
    let mut out = String::with_capacity(s.len());
    for b in s.bytes() {
        match b {
            b'A'..=b'Z' | b'a'..=b'z' | b'0'..=b'9' | b'-' | b'_' | b'.' | b'~' => {
                out.push(b as char);
            }
            _ => out.push_str(&format!("%{b:02X}")),
        }
    }
    out
}

fn build_api_url(lat: f64, lon: f64, tz: &str) -> String {
    format!(
        "https://api.open-meteo.com/v1/forecast?latitude={lat}&longitude={lon}\
         &current=temperature_2m,apparent_temperature,relative_humidity_2m,is_day,weather_code,wind_speed_10m\
         &daily=weather_code,temperature_2m_max,temperature_2m_min\
         &forecast_days=4&timezone={}",
        url_encode(tz)
    )
}

/// Format an ISO date (`YYYY-MM-DD`) into `(short_weekday, "d Mon")` via Sakamoto's algorithm.
fn format_iso_date(raw: &str) -> (String, String) {
    let parts: Vec<&str> = raw.split('-').collect();
    if parts.len() == 3 {
        if let (Ok(y), Ok(m), Ok(d)) = (
            parts[0].parse::<i32>(),
            parts[1].parse::<u32>(),
            parts[2].parse::<u32>(),
        ) {
            if (1..=12).contains(&m) && (1..=31).contains(&d) {
                const T: [i32; 12] = [0, 3, 2, 5, 0, 3, 5, 1, 4, 6, 2, 4];
                let adj_y = if m < 3 { y - 1 } else { y };
                let dow = (adj_y + adj_y / 4 - adj_y / 100
                    + adj_y / 400
                    + T[(m - 1) as usize]
                    + d as i32)
                    .rem_euclid(7) as usize;
                let day_lbl = DAYS[dow].to_string();
                let date_lbl = format!("{d} {}", MONTHS[(m - 1) as usize]);
                return (day_lbl, date_lbl);
            }
        }
    }
    (raw.to_string(), String::new())
}

fn format_forecast(daily: Option<&Value>) -> Vec<WeatherForecastDay> {
    let Some(daily) = daily.and_then(Value::as_object) else {
        return Vec::new();
    };
    let times = daily
        .get("time")
        .and_then(Value::as_array)
        .map(Vec::as_slice)
        .unwrap_or(&[]);
    let codes = daily
        .get("weather_code")
        .and_then(Value::as_array)
        .map(Vec::as_slice)
        .unwrap_or(&[]);
    let tmax = daily
        .get("temperature_2m_max")
        .and_then(Value::as_array)
        .map(Vec::as_slice)
        .unwrap_or(&[]);
    let tmin = daily
        .get("temperature_2m_min")
        .and_then(Value::as_array)
        .map(Vec::as_slice)
        .unwrap_or(&[]);

    let mut out = Vec::new();
    for (i, time_val) in times.iter().enumerate().take(4).skip(1) {
        let raw_date = time_val.as_str().unwrap_or("");
        let (day_lbl, date_lbl) = format_iso_date(raw_date);
        let code = codes.get(i).and_then(Value::as_i64).unwrap_or(0);
        let (cond, icon_d, _, tone_d, _) = wmo_info(code);
        let hi = tmax
            .get(i)
            .and_then(Value::as_f64)
            .map(|v| format!("{}°", v.round() as i64))
            .unwrap_or_else(|| "--°".to_string());
        let lo = tmin
            .get(i)
            .and_then(Value::as_f64)
            .map(|v| format!("{}°", v.round() as i64))
            .unwrap_or_else(|| "--°".to_string());
        out.push(WeatherForecastDay {
            day: day_lbl,
            date: date_lbl,
            icon: icon_d.to_string(),
            tone: tone_d.to_string(),
            cond: cond.to_string(),
            hi,
            lo,
        });
    }
    out
}

fn now_unix() -> i64 {
    SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .map(|d| d.as_secs() as i64)
        .unwrap_or(0)
}

fn format_payload(
    cur: &Value,
    location_label: &str,
    stale: bool,
    daily: Option<&Value>,
) -> WeatherPayload {
    let temp = cur.get("temperature_2m").and_then(Value::as_f64);
    let feels = cur.get("apparent_temperature").and_then(Value::as_f64);
    let code = cur.get("weather_code").and_then(Value::as_i64).unwrap_or(0);
    let is_day = cur
        .get("is_day")
        .map(|v| {
            v.as_i64()
                .map(|n| n != 0)
                .or_else(|| v.as_bool())
                .unwrap_or(true)
        })
        .unwrap_or(true);
    let hum = cur.get("relative_humidity_2m").and_then(Value::as_f64);
    let wind = cur.get("wind_speed_10m").and_then(Value::as_f64);

    let (cond, icon_d, icon_n, tone_d, tone_n) = wmo_info(code);
    let icon = if is_day { icon_d } else { icon_n };
    let tone = if is_day { tone_d } else { tone_n };

    let temp_str = temp
        .map(|v| format!("{}°C", v.round() as i64))
        .unwrap_or_else(|| "--°C".to_string());

    let mut extra = Vec::new();
    if let Some(f) = feels {
        extra.push(format!("Feels {}°C", f.round() as i64));
    }
    if let Some(w) = wind {
        extra.push(format!("{} km/h", w.round() as i64));
    }
    if let Some(h) = hum {
        if extra.is_empty() {
            extra.push(format!("{}%", h as i64));
        }
    }

    let mut detail = if extra.is_empty() {
        cond.to_string()
    } else {
        format!("{cond} · {}", extra.join(" · "))
    };
    if stale {
        detail.push_str(" (cached)");
    }

    WeatherPayload {
        ok: true,
        location: location_label.to_string(),
        temp: temp_str,
        cond: cond.to_string(),
        detail,
        icon: icon.to_string(),
        tone: tone.to_string(),
        forecast: format_forecast(daily),
        ts: now_unix(),
    }
}

fn load_cached(lat: f64, lon: f64, label: &str) -> Option<WeatherPayload> {
    let dir = cache_dir();
    for name in ["weather.json", "weather-karsiyaka.json"] {
        let path = dir.join(name);
        let Ok(text) = fs::read_to_string(&path) else {
            continue;
        };
        let Ok(cached) = serde_json::from_str::<Value>(&text) else {
            continue;
        };
        let Some(cur) = cached.get("current").filter(|v| v.is_object()) else {
            continue;
        };
        if let (Some(c_lat), Some(c_lon)) = (
            cached.get("latitude").and_then(Value::as_f64),
            cached.get("longitude").and_then(Value::as_f64),
        ) {
            if (c_lat - lat).abs() > 0.05 || (c_lon - lon).abs() > 0.05 {
                continue;
            }
        }
        return Some(format_payload(cur, label, true, cached.get("daily")));
    }
    None
}

fn fetch_open_meteo(url: &str) -> Option<Value> {
    let curl = which("curl")?;
    let mut cmd = Command::new(curl);
    cmd.args([
        "-fsSL",
        "--max-time",
        "5",
        "-A",
        "quickshell-weather/1.0",
        url,
    ]);
    let out = run_command_timeout(&mut cmd, Duration::from_secs(6)).ok()?;
    if !out.success() || out.stdout.trim().is_empty() {
        return None;
    }
    serde_json::from_str(out.stdout.trim()).ok()
}

pub fn cmd_weather() -> Result<(), String> {
    let (lat, lon, label, tz) = load_config();
    let url = build_api_url(lat, lon, &tz);

    if let Some(raw) = fetch_open_meteo(&url) {
        if let Some(cur) = raw.get("current").filter(|v| v.is_object()) {
            let daily = raw.get("daily");
            let payload = format_payload(cur, &label, false, daily);

            let dir = cache_dir();
            if fs::create_dir_all(&dir).is_ok() {
                let cache_obj = json!({
                    "latitude": lat,
                    "longitude": lon,
                    "label": label,
                    "current": cur,
                    "daily": daily.cloned().unwrap_or_else(|| json!({})),
                    "fetched_at": now_unix(),
                });
                let _ = fs::write(dir.join("weather.json"), cache_obj.to_string());
            }

            let out = serde_json::to_string(&payload).map_err(|e| e.to_string())?;
            println!("{out}");
            return Ok(());
        }
    }

    let fallback = load_cached(lat, lon, &label).unwrap_or(WeatherPayload {
        ok: false,
        location: label,
        temp: "--°C".to_string(),
        cond: "Offline".to_string(),
        detail: "Tap to retry Open-Meteo".to_string(),
        icon: "\u{f0590}".to_string(),
        tone: "subtext".to_string(),
        forecast: Vec::new(),
        ts: 0,
    });
    let out = serde_json::to_string(&fallback).map_err(|e| e.to_string())?;
    println!("{out}");
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn formats_iso_dates_accurately() {
        assert_eq!(
            format_iso_date("2026-12-05"),
            ("Sat".to_string(), "5 Dec".to_string())
        );
        assert_eq!(
            format_iso_date("2026-11-25"),
            ("Wed".to_string(), "25 Nov".to_string())
        );
    }

    #[test]
    fn serializes_expected_json_keys() {
        let payload = WeatherPayload {
            ok: true,
            location: "İzmir/Karşıyaka".to_string(),
            temp: "21°C".to_string(),
            cond: "Clear Sky".to_string(),
            detail: "Clear Sky · Feels 20°C · 12 km/h".to_string(),
            icon: "\u{f0599}".to_string(),
            tone: "peach".to_string(),
            forecast: vec![WeatherForecastDay {
                day: "Wed".to_string(),
                date: "25 Nov".to_string(),
                icon: "\u{f0595}".to_string(),
                tone: "peach".to_string(),
                cond: "Mostly Clear".to_string(),
                hi: "22°".to_string(),
                lo: "14°".to_string(),
            }],
            ts: 1_764_000_000,
        };
        let json = serde_json::to_string(&payload).expect("serialize weather");
        assert!(json.contains("\"ok\":true"));
        assert!(json.contains("\"temp\":\"21°C\""));
        assert!(json.contains("\"hi\":\"22°\""));
        assert!(json.contains("\"ts\":1764000000"));
    }
}
