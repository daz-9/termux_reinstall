package sysdiag

import "testing"

func TestParseDumpsysBattery(t *testing.T) {
	raw := `Current Battery Service state:
  AC powered: true
  USB powered: false
  status: 4
  health: 2
  present: true
  level: 80
  scale: 100
  voltage: 4138
  temperature: 282
  current now: -3000
`
	pct, status, tempC, watts, ok := parseDumpsysBattery(raw)
	if !ok {
		t.Fatalf("expected ok=true")
	}
	if pct != 80 {
		t.Fatalf("pct=%d, want 80", pct)
	}
	if status != "NOT_CHARGING" {
		t.Fatalf("status=%q, want NOT_CHARGING", status)
	}
	if tempC == nil || *tempC != 28.2 {
		t.Fatalf("tempC=%v, want 28.2", tempC)
	}
	if watts != "" {
		t.Fatalf("watts=%q, want empty for tiny current", watts)
	}

	charging := `  status: 2
  level: 50
  scale: 100
  voltage: 4200
  temperature: 330
  current now: 5000000
`
	pct, status, tempC, watts, ok = parseDumpsysBattery(charging)
	if !ok || pct != 50 || status != "CHARGING" || tempC == nil || *tempC != 33.0 || watts != "+21.0W" {
		t.Fatalf("charging parse mismatch: ok=%v pct=%d status=%q tempC=%v watts=%q", ok, pct, status, tempC, watts)
	}
}

func TestParseCmdWifiStatusQuick(t *testing.T) {
	raw := `Wifi is enabled
==== ClientModeManager instance ====
Wifi is connected to "Cosmos_MLO"
WifiInfo: SSID: "Cosmos_MLO", BSSID: 76:7f:f0:18:c7:4a, IP: /192.168.0.79, Security type: 4, Supplicant state: COMPLETED, Wi-Fi standard: 11ax, RSSI: -46, Link speed: 1200Mbps, Frequency: 5200MHz
NetworkCapabilities: [ TransportInfo: <SSID: <unknown ssid>, IP: /192.168.0.79, RSSI: -44, Link speed: 1020Mbps> ]
`
	ok, rate, rssi, ip, parsed := parseCmdWifiStatusQuick(raw)
	if !parsed || !ok {
		t.Fatalf("expected parsed=true ok=true, got parsed=%v ok=%v", parsed, ok)
	}
	if rate != 1200 || rssi != -46 || ip != "192.168.0.79" {
		t.Fatalf("got rate=%d rssi=%d ip=%q, want 1200 -46 192.168.0.79", rate, rssi, ip)
	}

	ok, rate, rssi, ip, parsed = parseCmdWifiStatusQuick("Wifi is disabled\n")
	if !parsed || ok || rate != 0 || rssi != 0 || ip != "" {
		t.Fatalf("disabled parse mismatch: ok=%v rate=%d rssi=%d ip=%q parsed=%v", ok, rate, rssi, ip, parsed)
	}
}
