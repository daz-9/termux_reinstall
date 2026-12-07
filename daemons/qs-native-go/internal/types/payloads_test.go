package types

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSysDiagPayloadJSON(t *testing.T) {
	temp := 31.4
	p := SysDiagPayload{
		CPU:       12,
		MemUsed:   "3.2",
		MemTotal:  "8.0",
		MemPct:    40,
		BatPct:    85,
		BatStatus: "DISCHARGING",
		TempC:     &temp,
		Watts:     "-2.1W",
		WifiOK:    true,
		WifiRate:  866,
		WifiRSSI:  -52,
		IP:        "192.168.1.42",
	}
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}
	s := string(raw)
	if !strings.Contains(s, `"mem_used":"3.2"`) || !strings.Contains(s, `"wifi_ok":true`) {
		t.Fatalf("unexpected JSON: %s", s)
	}
}
