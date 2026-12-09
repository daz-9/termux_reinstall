package wifi

import "testing"

func TestParseCmdWifiStatus(t *testing.T) {
	raw := `Wifi is enabled
Wifi is connected to "Cosmos_MLO"
WifiInfo: SSID: "Cosmos_MLO", BSSID: 76:7f:f0:18:c7:4a, IP: /192.168.0.79, Security type: 4, Supplicant state: COMPLETED, RSSI: -46, Link speed: 1200Mbps, Frequency: 5200MHz
`
	pl, ok := parseCmdWifiStatus(raw)
	if !ok {
		t.Fatalf("expected ok=true")
	}
	if !pl.OK || !pl.Enabled || pl.SSID != "Cosmos_MLO" || pl.IP != "192.168.0.79" || pl.RSSI != -46 || pl.RateMbps != 1200 || pl.FreqMHz != 5200 || pl.Band != "5 GHz" {
		t.Fatalf("unexpected payload: %+v", pl)
	}

	pl, ok = parseCmdWifiStatus("Wifi is disabled\n")
	if !ok || pl.OK || pl.Enabled {
		t.Fatalf("expected disabled payload, got ok=%v pl=%+v", ok, pl)
	}

	pl, ok = parseCmdWifiStatus("Wifi is enabled\nWifi is not connected\n")
	if !ok || pl.OK || !pl.Enabled {
		t.Fatalf("expected enabled-not-connected payload, got ok=%v pl=%+v", ok, pl)
	}
}
