use serde::Serialize;

/// Single day forecast entry inside `WeatherPayload`.
#[allow(dead_code)]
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
#[allow(dead_code)]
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

pub fn cmd_weather() -> Result<(), String> {
    // TODO: Port Open-Meteo fetch, `~/.config/quickshell/weather.json` + `WEATHER_*` config
    // precedence, and cache fallback from `daemons/scripts/quickshell/weather.py`.
    Err("weather is not implemented in the Rust rewrite yet".to_string())
}

#[cfg(test)]
mod tests {
    use super::*;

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
