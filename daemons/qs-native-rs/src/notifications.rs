use std::collections::HashSet;
use std::process::Command;
use std::time::Duration;

use serde::Serialize;
use serde_json::Value;

use crate::util::{rish_path, run_command_timeout, shell_quote, spawn_detached, which};

const MONTHS: [&str; 12] = [
    "Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec",
];

/// Single notification entry inside `NotificationsPayload`.
#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
pub struct NotificationItem {
    pub key: String,
    pub pkg: String,
    pub app: String,
    pub title: String,
    pub body: String,
    pub time: String,
}

/// JSON payload emitted by `qs-native notifications list`.
#[derive(Debug, Serialize)]
pub struct NotificationsPayload {
    pub ok: bool,
    pub notifications: Vec<NotificationItem>,
    pub source: String,
}

/// Resolve a friendly display label from an Android package name.
pub fn app_label(pkg: &str) -> String {
    match pkg {
        "com.termux" => return "Termux".to_string(),
        "com.termux.x11" => return "Termux:X11".to_string(),
        "com.android.systemui" => return "System UI".to_string(),
        "com.google.android.gm" => return "Gmail".to_string(),
        "com.google.android.apps.messaging" => return "Messages".to_string(),
        "com.google.android.googlequicksearchbox" => return "Google".to_string(),
        "org.mozilla.firefox" => return "Firefox".to_string(),
        "org.fdroid.fdroid" => return "F-Droid".to_string(),
        "ch.protonmail.android" => return "Proton Mail".to_string(),
        "com.spotify.music" => return "Spotify".to_string(),
        "com.whatsapp" => return "WhatsApp".to_string(),
        "com.discord" => return "Discord".to_string(),
        "org.telegram.messenger" => return "Telegram".to_string(),
        "com.samsung.android.forest" => return "Digital Wellbeing".to_string(),
        "com.osp.app.signin" => return "Samsung Account".to_string(),
        "" => return "Android".to_string(),
        _ => {}
    }

    let candidate = pkg
        .split('.')
        .rfind(|p| {
            !p.is_empty()
                && !matches!(
                    *p,
                    "com" | "org" | "net" | "io" | "android" | "apps" | "app"
                )
        })
        .unwrap_or(pkg);

    candidate
        .replace('_', " ")
        .split_whitespace()
        .map(|w| {
            let mut chars = w.chars();
            match chars.next() {
                Some(first) => {
                    first.to_uppercase().collect::<String>() + &chars.as_str().to_lowercase()
                }
                None => String::new(),
            }
        })
        .collect::<Vec<_>>()
        .join(" ")
}

#[cfg(unix)]
fn local_today_ymd() -> Option<(i32, u32, u32)> {
    #[repr(C)]
    struct Tm {
        tm_sec: i32,
        tm_min: i32,
        tm_hour: i32,
        tm_mday: i32,
        tm_mon: i32,
        tm_year: i32,
        tm_wday: i32,
        tm_yday: i32,
        tm_isdst: i32,
        tm_gmtoff: isize,
        tm_zone: *const i8,
    }
    extern "C" {
        fn time(tloc: *mut i64) -> i64;
        fn localtime_r(timep: *const i64, result: *mut Tm) -> *mut Tm;
    }
    let mut tm = Tm {
        tm_sec: 0,
        tm_min: 0,
        tm_hour: 0,
        tm_mday: 0,
        tm_mon: 0,
        tm_year: 0,
        tm_wday: 0,
        tm_yday: 0,
        tm_isdst: 0,
        tm_gmtoff: 0,
        tm_zone: std::ptr::null(),
    };
    unsafe {
        let now = time(std::ptr::null_mut());
        if localtime_r(&now, &mut tm).is_null() {
            return None;
        }
    }
    Some((tm.tm_year + 1900, (tm.tm_mon + 1) as u32, tm.tm_mday as u32))
}

#[cfg(not(unix))]
fn local_today_ymd() -> Option<(i32, u32, u32)> {
    None
}

fn fmt_when(when_str: &str, today: Option<(i32, u32, u32)>) -> String {
    if when_str.is_empty() {
        return String::new();
    }
    if when_str.len() >= 19 {
        let bytes = when_str.as_bytes();
        if bytes[4] == b'-' && bytes[7] == b'-' && bytes[10] == b' ' && bytes[13] == b':' {
            if let (Ok(year), Ok(month), Ok(day)) = (
                when_str[0..4].parse::<i32>(),
                when_str[5..7].parse::<u32>(),
                when_str[8..10].parse::<u32>(),
            ) {
                if (1..=12).contains(&month) && (1..=31).contains(&day) {
                    let hm = &when_str[11..16];
                    if today == Some((year, month, day)) {
                        return hm.to_string();
                    }
                    let mon_name = MONTHS[(month - 1) as usize];
                    return format!("{day} {mon_name} {hm}");
                }
            }
        }
    }
    when_str.chars().take(16).collect()
}

fn list_via_termux_api() -> Option<Vec<NotificationItem>> {
    let bin_path = which("termux-notification-list")?;
    let mut cmd = Command::new(bin_path);
    let out = run_command_timeout(&mut cmd, Duration::from_secs(3)).ok()?;
    let trimmed = out.stdout.trim();
    if !out.success() || trimmed.is_empty() {
        return None;
    }
    let raw: Value = serde_json::from_str(trimmed).ok()?;
    let arr = raw.as_array()?;

    let today = local_today_ymd();
    let mut seen: HashSet<(String, String, String)> = HashSet::new();
    let mut items: Vec<(String, NotificationItem)> = Vec::new();

    for n in arr {
        let Some(obj) = n.as_object() else {
            continue;
        };
        let pkg = obj
            .get("packageName")
            .and_then(Value::as_str)
            .unwrap_or("")
            .trim()
            .to_string();
        let title = obj
            .get("title")
            .and_then(Value::as_str)
            .unwrap_or("")
            .trim()
            .to_string();
        let body = obj
            .get("content")
            .and_then(Value::as_str)
            .unwrap_or("")
            .trim()
            .to_string();
        if title.is_empty() && body.is_empty() {
            continue;
        }
        let sig = (pkg.clone(), title.clone(), body.clone());
        if !seen.insert(sig) {
            continue;
        }
        let when_raw = obj
            .get("when")
            .and_then(Value::as_str)
            .unwrap_or("")
            .trim()
            .to_string();
        let key = obj
            .get("key")
            .and_then(Value::as_str)
            .unwrap_or("")
            .trim()
            .to_string();
        let app = app_label(&pkg);
        let final_title = if title.is_empty() { app.clone() } else { title };
        let time = fmt_when(&when_raw, today);
        items.push((
            when_raw,
            NotificationItem {
                key,
                pkg,
                app,
                title: final_title,
                body,
                time,
            },
        ));
    }

    items.sort_by(|a, b| b.0.cmp(&a.0));
    items.truncate(25);
    Some(items.into_iter().map(|(_, it)| it).collect())
}

fn extract_paren_value(s: &str) -> Option<&str> {
    let start = s.find('(')?;
    let end = s.rfind(')')?;
    if end <= start {
        return None;
    }
    let inner = &s[start + 1..end];
    if inner == "null" {
        None
    } else {
        Some(inner)
    }
}

fn parse_dumpsys_notifications(out: &str) -> Vec<NotificationItem> {
    let mut items: Vec<NotificationItem> = Vec::new();
    let mut seen: HashSet<(String, String, String)> = HashSet::new();
    let mut cur: Option<(String, String, String, String)> = None; // (pkg, key, title, body)

    let flush = |cur: &mut Option<(String, String, String, String)>,
                 seen: &mut HashSet<(String, String, String)>,
                 items: &mut Vec<NotificationItem>| {
        if let Some((pkg, key, title, body)) = cur.take() {
            if !title.is_empty() || !body.is_empty() {
                let sig = (pkg.clone(), title.clone(), body.clone());
                if seen.insert(sig) {
                    let app = app_label(&pkg);
                    let final_title = if title.is_empty() { app.clone() } else { title };
                    items.push(NotificationItem {
                        key,
                        pkg,
                        app,
                        title: final_title,
                        body,
                        time: String::new(),
                    });
                }
            }
        }
    };

    for line in out.lines() {
        if line.contains("NotificationRecord(") {
            flush(&mut cur, &mut seen, &mut items);
            let pkg = line
                .split_once("pkg=")
                .and_then(|(_, r)| r.split_whitespace().next())
                .unwrap_or("")
                .to_string();
            let key = line
                .split_once("key=")
                .map(|(_, r)| {
                    r.split(|c: char| c.is_whitespace() || c == ':')
                        .next()
                        .unwrap_or("")
                })
                .unwrap_or("")
                .to_string();
            cur = Some((pkg, key, String::new(), String::new()));
        } else if let Some((_, _, title, body)) = cur.as_mut() {
            let s = line.trim();
            if s.starts_with("android.title=") {
                if let Some(val) = extract_paren_value(s) {
                    *title = val.to_string();
                }
            } else if s.starts_with("android.text=") {
                if let Some(val) = extract_paren_value(s) {
                    *body = val.to_string();
                }
            }
        }
    }
    flush(&mut cur, &mut seen, &mut items);
    items.truncate(25);
    items
}

fn list_via_rish() -> Vec<NotificationItem> {
    let Some(rish) = rish_path() else {
        return Vec::new();
    };
    let mut cmd = Command::new(rish);
    cmd.args(["-c", "dumpsys notification --noredact"]);
    let Ok(out) = run_command_timeout(&mut cmd, Duration::from_secs(4)) else {
        return Vec::new();
    };
    parse_dumpsys_notifications(&out.combined())
}

fn snooze(key: &str) -> Result<(), String> {
    if key.is_empty() {
        return Err("missing notification key".to_string());
    }
    let Some(rish) = rish_path() else {
        return Err("rish not found".to_string());
    };
    let shell_cmd = format!("cmd notification snooze --for 3600000 {}", shell_quote(key));
    let mut cmd = Command::new(rish);
    cmd.args(["-c", &shell_cmd]);
    match run_command_timeout(&mut cmd, Duration::from_secs(3)) {
        Ok(out) if out.success() => Ok(()),
        _ => Err("failed to snooze notification".to_string()),
    }
}

fn open_pkg(pkg: &str) -> Result<(), String> {
    if pkg.is_empty() {
        return Err("missing package name".to_string());
    }
    let monkey = which("monkey")
        .map(|p| p.to_string_lossy().into_owned())
        .unwrap_or_else(|| "/system/bin/monkey".to_string());
    spawn_detached(
        &monkey,
        &["-p", pkg, "-c", "android.intent.category.LAUNCHER", "1"],
    )
}

pub fn cmd_notifications(args: &[String]) -> Result<(), String> {
    let sub = args.first().map(String::as_str).unwrap_or("list");
    match sub {
        "snooze" => {
            let key = args.get(1).map(String::as_str).unwrap_or("");
            snooze(key)
        }
        "open" => {
            let pkg = args.get(1).map(String::as_str).unwrap_or("");
            open_pkg(pkg)
        }
        "list" => {
            let (notifications, source) = match list_via_termux_api() {
                Some(items) => (items, "termux-api".to_string()),
                None => (list_via_rish(), "rish".to_string()),
            };
            let payload = NotificationsPayload {
                ok: true,
                notifications,
                source,
            };
            let json = serde_json::to_string(&payload).map_err(|e| e.to_string())?;
            println!("{json}");
            Ok(())
        }
        other => Err(format!("unknown notifications action '{other}'")),
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn resolves_known_and_fallback_app_labels() {
        assert_eq!(app_label("com.termux.x11"), "Termux:X11");
        assert_eq!(app_label("com.example.my_tool"), "My Tool");
        assert_eq!(app_label(""), "Android");
    }

    #[test]
    fn formats_when_timestamps() {
        assert_eq!(
            fmt_when("2026-12-05 09:30:12", Some((2026, 12, 5))),
            "09:30"
        );
        assert_eq!(
            fmt_when("2026-12-04 21:15:00", Some((2026, 12, 5))),
            "4 Dec 21:15"
        );
    }

    #[test]
    fn parses_dumpsys_records() {
        let sample = "\
  NotificationRecord(0x1234 pkg=com.termux user=UserHandle{0} id=1 key=0|com.termux|1|null|1000: Notification)
    android.title=String (Termux)
    android.text=String (1 session running)
";
        let items = parse_dumpsys_notifications(sample);
        assert_eq!(items.len(), 1);
        assert_eq!(items[0].pkg, "com.termux");
        assert_eq!(items[0].key, "0|com.termux|1|null|1000");
        assert_eq!(items[0].title, "Termux");
        assert_eq!(items[0].body, "1 session running");
    }

    #[test]
    fn serializes_expected_json_keys() {
        let payload = NotificationsPayload {
            ok: true,
            notifications: vec![NotificationItem {
                key: "0|com.termux|1|null|1000".to_string(),
                pkg: "com.termux".to_string(),
                app: "Termux".to_string(),
                title: "Session active".to_string(),
                body: "1 session running".to_string(),
                time: "18:00".to_string(),
            }],
            source: "termux-api".to_string(),
        };
        let json = serde_json::to_string(&payload).expect("serialize notifications");
        assert!(json.contains("\"ok\":true"));
        assert!(json.contains("\"source\":\"termux-api\""));
        assert!(json.contains("\"body\":\"1 session running\""));
    }
}
