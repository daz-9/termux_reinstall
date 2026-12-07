package weather

import (
	"github.com/godbus/dbus/v5"

	"github.com/termux-reinstall/qs-native-go/internal/bus"
)

// Service implements org.termux.QsNative.Weather on the singular D-Bus socket.
type Service struct {
	// TODO(exercise): Optional in-memory cache + TTL on top of disk cache.
}

// New returns a scaffolded Weather service.
func New() *Service {
	return &Service{}
}

// Current is exposed as org.termux.QsNative.Weather.Current.
func (s *Service) Current() (string, *dbus.Error) {
	// TODO(exercise): Port Open-Meteo fetch (net/http), config precedence, WMO mapping,
	// and cache fallback from daemons/qs-native-rs/src/weather.rs, returning types.WeatherPayload JSON.
	return "", bus.NotImplemented("Weather.Current")
}
