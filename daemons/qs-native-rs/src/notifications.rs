use serde::Serialize;

/// Single notification entry inside `NotificationsPayload`.
#[allow(dead_code)]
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
#[allow(dead_code)]
#[derive(Debug, Serialize)]
pub struct NotificationsPayload {
    pub ok: bool,
    pub notifications: Vec<NotificationItem>,
    pub source: String,
}

/// Resolve a friendly display label from an Android package name.
#[allow(dead_code)]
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

pub fn cmd_notifications(args: &[String]) -> Result<(), String> {
    let sub = args.first().map(String::as_str).unwrap_or("list");
    match sub {
        "list" | "snooze" | "open" => {
            // TODO: Port notification list (`termux-notification-list` / `rish`),
            // snooze (`cmd notification snooze`), and app launcher (`monkey`) from
            // `daemons/scripts/quickshell/notifications.py`.
            Err("notifications is not implemented in the Rust rewrite yet".to_string())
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
