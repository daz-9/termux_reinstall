package weather

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLookupWMO(t *testing.T) {
	if e := lookupWMO(0); e.cond != "Clear Sky" || e.toneDay != "peach" || e.toneNight != "blue" {
		t.Fatalf("unexpected WMO 0 entry: %+v", e)
	}
	if e := lookupWMO(99); e.cond != "Severe Thunderstorm" || e.toneDay != "red" {
		t.Fatalf("unexpected WMO 99 entry: %+v", e)
	}
	if e := lookupWMO(999); e.cond != "Cloudy" || e.toneDay != "subtext" {
		t.Fatalf("unexpected fallback WMO entry: %+v", e)
	}
}

func TestFormatPayloadAndForecast(t *testing.T) {
	temp := 21.6
	feels := 20.4
	wind := 12.6
	hum := 55.0
	code := 1
	isDay := 0
	cur := &openMeteoCurrent{
		Temperature2m:       &temp,
		ApparentTemperature: &feels,
		RelativeHumidity2m:  &hum,
		IsDay:               &isDay,
		WeatherCode:         &code,
		WindSpeed10m:        &wind,
	}

	c1, c2 := 0, 61
	hi1, hi2 := 24.4, 19.6
	lo1, lo2 := 14.2, 11.8
	daily := &openMeteoDaily{
		Time:             []string{"2026-12-08", "2026-12-09", "2026-12-10"},
		WeatherCode:      []*int{&code, &c1, &c2},
		Temperature2mMax: []*float64{&hi1, &hi1, &hi2},
		Temperature2mMin: []*float64{&lo1, &lo1, &lo2},
	}

	pl := formatPayload(cur, "TestCity", true, daily)
	if !pl.OK || pl.Location != "TestCity" || pl.Temp != "22°C" || pl.Tone != "blue" {
		t.Fatalf("unexpected payload: %+v", pl)
	}
	if !strings.Contains(pl.Detail, "Mostly Clear · Feels 20°C · 13 km/h (cached)") {
		t.Fatalf("unexpected detail: %q", pl.Detail)
	}
	if len(pl.Forecast) != 2 {
		t.Fatalf("expected 2 forecast days, got %d", len(pl.Forecast))
	}
	if pl.Forecast[0].Day != "Wed" || pl.Forecast[0].Date != "9 Dec" || pl.Forecast[0].Hi != "24°" || pl.Forecast[0].Lo != "14°" {
		t.Fatalf("unexpected forecast[0]: %+v", pl.Forecast[0])
	}
	if pl.Forecast[1].Cond != "Light Rain" || pl.Forecast[1].Tone != "blue" {
		t.Fatalf("unexpected forecast[1]: %+v", pl.Forecast[1])
	}
}

func TestLoadConfigPrecedence(t *testing.T) {
	tmp := t.TempDir()
	qsDir := filepath.Join(tmp, "quickshell")
	if err := os.MkdirAll(qsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cfgJSON := `{"latitude": 41.01, "longitude": 28.97, "label": "Istanbul", "timezone": "Europe/Istanbul"}`
	if err := os.WriteFile(filepath.Join(qsDir, "weather.json"), []byte(cfgJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Setenv("XDG_CONFIG_HOME", tmp)
	t.Setenv("WEATHER_LAT", "40.0")
	t.Setenv("WEATHER_LON", "")
	t.Setenv("WEATHER_LABEL", "EnvCity")
	t.Setenv("WEATHER_TIMEZONE", "")

	cfg := loadConfig()
	if cfg.lat != 40.0 || cfg.lon != 28.97 || cfg.label != "EnvCity" || cfg.tz != "Europe/Istanbul" {
		t.Fatalf("unexpected config: %+v", cfg)
	}
}
