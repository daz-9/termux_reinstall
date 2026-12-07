package weather

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/termux-reinstall/qs-native-go/internal/types"
)

const (
	defaultLat   = 38.45772
	defaultLon   = 27.1142
	defaultLabel = "İzmir/Karşıyaka"
	defaultTZ    = "Europe/Istanbul"
)

type wmoEntry struct {
	cond      string
	iconDay   string
	iconNight string
	toneDay   string
	toneNight string
}

var wmoTable = map[int]wmoEntry{
	0:  {"Clear Sky", "\U000f0599", "\U000f0594", "peach", "blue"},
	1:  {"Mostly Clear", "\U000f0595", "\U000f0594", "peach", "blue"},
	2:  {"Partly Cloudy", "\U000f0595", "\U000f0595", "peach", "subtext"},
	3:  {"Overcast", "\U000f0590", "\U000f0590", "subtext", "subtext"},
	45: {"Foggy", "\U000f0591", "\U000f0591", "subtext", "subtext"},
	48: {"Rime Fog", "\U000f0591", "\U000f0591", "subtext", "subtext"},
	51: {"Light Drizzle", "\U000f0597", "\U000f0597", "blue", "blue"},
	53: {"Drizzle", "\U000f0597", "\U000f0597", "blue", "blue"},
	55: {"Dense Drizzle", "\U000f0597", "\U000f0597", "blue", "blue"},
	56: {"Freezing Drizzle", "\U000f0597", "\U000f0597", "teal", "teal"},
	57: {"Freezing Drizzle", "\U000f0597", "\U000f0597", "teal", "teal"},
	61: {"Light Rain", "\U000f0597", "\U000f0597", "blue", "blue"},
	63: {"Rain", "\U000f0597", "\U000f0597", "blue", "blue"},
	65: {"Heavy Rain", "\U000f0596", "\U000f0596", "blue", "blue"},
	66: {"Freezing Rain", "\U000f0597", "\U000f0597", "teal", "teal"},
	67: {"Heavy Freezing Rain", "\U000f0596", "\U000f0596", "teal", "teal"},
	71: {"Light Snow", "\U000f0598", "\U000f0598", "text", "text"},
	73: {"Snow", "\U000f0598", "\U000f0598", "text", "text"},
	75: {"Heavy Snow", "\U000f0598", "\U000f0598", "text", "text"},
	77: {"Snow Grains", "\U000f0598", "\U000f0598", "text", "text"},
	80: {"Light Showers", "\U000f0597", "\U000f0597", "blue", "blue"},
	81: {"Showers", "\U000f0597", "\U000f0597", "blue", "blue"},
	82: {"Heavy Showers", "\U000f0596", "\U000f0596", "blue", "blue"},
	85: {"Snow Showers", "\U000f0598", "\U000f0598", "text", "text"},
	86: {"Heavy Snow Showers", "\U000f0598", "\U000f0598", "text", "text"},
	95: {"Thunderstorm", "\U000f0593", "\U000f0593", "mauve", "mauve"},
	96: {"Thunderstorm + Hail", "\U000f0593", "\U000f0593", "mauve", "mauve"},
	99: {"Severe Thunderstorm", "\U000f0593", "\U000f0593", "red", "red"},
}

var defaultWMO = wmoEntry{"Cloudy", "\U000f0590", "\U000f0590", "subtext", "subtext"}

type config struct {
	lat   float64
	lon   float64
	label string
	tz    string
}

type openMeteoCurrent struct {
	Temperature2m       *float64 `json:"temperature_2m"`
	ApparentTemperature *float64 `json:"apparent_temperature"`
	RelativeHumidity2m  *float64 `json:"relative_humidity_2m"`
	IsDay               *int     `json:"is_day"`
	WeatherCode         *int     `json:"weather_code"`
	WindSpeed10m        *float64 `json:"wind_speed_10m"`
}

type openMeteoDaily struct {
	Time             []string   `json:"time"`
	WeatherCode      []*int     `json:"weather_code"`
	Temperature2mMax []*float64 `json:"temperature_2m_max"`
	Temperature2mMin []*float64 `json:"temperature_2m_min"`
}

type openMeteoResponse struct {
	Current *openMeteoCurrent `json:"current"`
	Daily   *openMeteoDaily   `json:"daily"`
}

type diskCache struct {
	Latitude  *float64          `json:"latitude"`
	Longitude *float64          `json:"longitude"`
	Label     string            `json:"label"`
	Current   *openMeteoCurrent `json:"current"`
	Daily     *openMeteoDaily   `json:"daily"`
	FetchedAt int64             `json:"fetched_at"`
}

// Service implements org.termux.QsNative.Weather on the singular D-Bus socket.
type Service struct {
	mu       sync.Mutex
	cached   types.WeatherPayload
	cachedAt time.Time
}

// New returns a Weather service.
func New() *Service {
	return &Service{}
}

func configDir() string {
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "quickshell")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "quickshell")
}

func cacheDir() string {
	if xdg := os.Getenv("XDG_CACHE_HOME"); xdg != "" {
		return filepath.Join(xdg, "quickshell")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".cache", "quickshell")
}

func loadConfig() config {
	cfg := config{
		lat:   defaultLat,
		lon:   defaultLon,
		label: defaultLabel,
		tz:    defaultTZ,
	}

	cfgPath := filepath.Join(configDir(), "weather.json")
	if b, err := os.ReadFile(cfgPath); err == nil {
		var fileCfg struct {
			Latitude  *float64 `json:"latitude"`
			Longitude *float64 `json:"longitude"`
			Label     string   `json:"label"`
			Timezone  string   `json:"timezone"`
		}
		if json.Unmarshal(b, &fileCfg) == nil {
			if fileCfg.Latitude != nil {
				cfg.lat = *fileCfg.Latitude
			}
			if fileCfg.Longitude != nil {
				cfg.lon = *fileCfg.Longitude
			}
			if fileCfg.Label != "" {
				cfg.label = fileCfg.Label
			}
			if fileCfg.Timezone != "" {
				cfg.tz = fileCfg.Timezone
			}
		}
	}

	if v := os.Getenv("WEATHER_LAT"); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			cfg.lat = f
		}
	}
	if v := os.Getenv("WEATHER_LON"); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			cfg.lon = f
		}
	}
	if v := os.Getenv("WEATHER_LABEL"); v != "" {
		cfg.label = v
	}
	if v := os.Getenv("WEATHER_TIMEZONE"); v != "" {
		cfg.tz = v
	}
	return cfg
}

func buildAPIURL(cfg config) string {
	q := url.Values{}
	q.Set("latitude", strconv.FormatFloat(cfg.lat, 'f', -1, 64))
	q.Set("longitude", strconv.FormatFloat(cfg.lon, 'f', -1, 64))
	q.Set("current", "temperature_2m,apparent_temperature,relative_humidity_2m,is_day,weather_code,wind_speed_10m")
	q.Set("daily", "weather_code,temperature_2m_max,temperature_2m_min")
	q.Set("forecast_days", "4")
	q.Set("timezone", cfg.tz)
	return "https://api.open-meteo.com/v1/forecast?" + q.Encode()
}

func lookupWMO(code int) wmoEntry {
	if e, ok := wmoTable[code]; ok {
		return e
	}
	return defaultWMO
}

func formatForecast(daily *openMeteoDaily) []types.WeatherForecastDay {
	if daily == nil || len(daily.Time) <= 1 {
		return []types.WeatherForecastDay{}
	}
	limit := min(4, len(daily.Time))
	out := make([]types.WeatherForecastDay, 0, limit-1)
	for i := 1; i < limit; i++ {
		rawDate := daily.Time[i]
		dayLbl := rawDate
		dateLbl := ""
		if dt, err := time.Parse("2006-01-02", rawDate); err == nil {
			dayLbl = dt.Format("Mon")
			dateLbl = dt.Format("2 Jan")
		}

		code := 0
		if i < len(daily.WeatherCode) && daily.WeatherCode[i] != nil {
			code = *daily.WeatherCode[i]
		}
		wmo := lookupWMO(code)

		hi := "--°"
		if i < len(daily.Temperature2mMax) && daily.Temperature2mMax[i] != nil {
			hi = fmt.Sprintf("%d°", int(math.Round(*daily.Temperature2mMax[i])))
		}
		lo := "--°"
		if i < len(daily.Temperature2mMin) && daily.Temperature2mMin[i] != nil {
			lo = fmt.Sprintf("%d°", int(math.Round(*daily.Temperature2mMin[i])))
		}

		out = append(out, types.WeatherForecastDay{
			Day:  dayLbl,
			Date: dateLbl,
			Icon: wmo.iconDay,
			Tone: wmo.toneDay,
			Cond: wmo.cond,
			Hi:   hi,
			Lo:   lo,
		})
	}
	return out
}

func formatPayload(cur *openMeteoCurrent, location string, stale bool, daily *openMeteoDaily) types.WeatherPayload {
	code := 0
	if cur.WeatherCode != nil {
		code = *cur.WeatherCode
	}
	isDay := true
	if cur.IsDay != nil {
		isDay = *cur.IsDay != 0
	}

	wmo := lookupWMO(code)
	icon := wmo.iconNight
	tone := wmo.toneNight
	if isDay {
		icon = wmo.iconDay
		tone = wmo.toneDay
	}

	tempStr := "--°C"
	if cur.Temperature2m != nil {
		tempStr = fmt.Sprintf("%d°C", int(math.Round(*cur.Temperature2m)))
	}

	var extra []string
	if cur.ApparentTemperature != nil {
		extra = append(extra, fmt.Sprintf("Feels %d°C", int(math.Round(*cur.ApparentTemperature))))
	}
	if cur.WindSpeed10m != nil {
		extra = append(extra, fmt.Sprintf("%d km/h", int(math.Round(*cur.WindSpeed10m))))
	}
	if cur.RelativeHumidity2m != nil && len(extra) == 0 {
		extra = append(extra, fmt.Sprintf("%d%%", int(*cur.RelativeHumidity2m)))
	}

	detail := wmo.cond
	if len(extra) > 0 {
		detail = wmo.cond + " · " + strings.Join(extra, " · ")
	}
	if stale {
		detail += " (cached)"
	}

	return types.WeatherPayload{
		OK:       true,
		Location: location,
		Temp:     tempStr,
		Cond:     wmo.cond,
		Detail:   detail,
		Icon:     icon,
		Tone:     tone,
		Forecast: formatForecast(daily),
		TS:       time.Now().Unix(),
	}
}

func loadDiskCache(cfg config) (types.WeatherPayload, bool) {
	cdir := cacheDir()
	paths := []string{
		filepath.Join(cdir, "weather.json"),
		filepath.Join(cdir, "weather-karsiyaka.json"),
	}
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var dc diskCache
		if json.Unmarshal(b, &dc) != nil || dc.Current == nil {
			continue
		}
		if dc.Latitude != nil && dc.Longitude != nil {
			if math.Abs(*dc.Latitude-cfg.lat) > 0.05 || math.Abs(*dc.Longitude-cfg.lon) > 0.05 {
				continue
			}
		}
		return formatPayload(dc.Current, cfg.label, true, dc.Daily), true
	}
	return types.WeatherPayload{}, false
}

func saveDiskCache(cfg config, cur *openMeteoCurrent, daily *openMeteoDaily) {
	cdir := cacheDir()
	if err := os.MkdirAll(cdir, 0o755); err != nil {
		return
	}
	lat, lon := cfg.lat, cfg.lon
	dc := diskCache{
		Latitude:  &lat,
		Longitude: &lon,
		Label:     cfg.label,
		Current:   cur,
		Daily:     daily,
		FetchedAt: time.Now().Unix(),
	}
	b, err := json.Marshal(dc)
	if err != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(cdir, "weather.json"), b, 0o644)
}

func offlinePayload(label string) types.WeatherPayload {
	return types.WeatherPayload{
		OK:       false,
		Location: label,
		Temp:     "--°C",
		Cond:     "Offline",
		Detail:   "Tap to retry Open-Meteo",
		Icon:     "\U000f0590",
		Tone:     "subtext",
		Forecast: []types.WeatherForecastDay{},
		TS:       0,
	}
}

// Current is exposed as org.termux.QsNative.Weather.Current.
func (s *Service) Current() (string, *dbus.Error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.cached.OK && time.Since(s.cachedAt) < 15*time.Minute {
		b, _ := json.Marshal(s.cached)
		return string(b), nil
	}

	cfg := loadConfig()
	req, err := http.NewRequest(http.MethodGet, buildAPIURL(cfg), nil)
	if err == nil {
		req.Header.Set("User-Agent", "quickshell-weather/1.0")
		client := &http.Client{Timeout: 5 * time.Second}
		resp, doErr := client.Do(req)
		if doErr == nil {
			var parsed openMeteoResponse
			decErr := json.NewDecoder(resp.Body).Decode(&parsed)
			_ = resp.Body.Close()
			if decErr == nil && parsed.Current != nil {
				pl := formatPayload(parsed.Current, cfg.label, false, parsed.Daily)
				saveDiskCache(cfg, parsed.Current, parsed.Daily)
				s.cached = pl
				s.cachedAt = time.Now()
				b, _ := json.Marshal(pl)
				return string(b), nil
			}
		}
	}

	if cached, ok := loadDiskCache(cfg); ok {
		b, _ := json.Marshal(cached)
		return string(b), nil
	}

	b, _ := json.Marshal(offlinePayload(cfg.label))
	return string(b), nil
}
