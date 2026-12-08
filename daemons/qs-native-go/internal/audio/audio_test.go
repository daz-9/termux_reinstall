package audio

import "testing"

func TestParseDumpsysAudioSamsungFine(t *testing.T) {
	raw := `   Muted: false
   Muted Internally: false
   Min: 0
   Max: 15
   streamVolume:5
   Current: 1 (earpiece): 3\24, 2 (speaker): 3\24, 4 (headset): 8\80, 8 (headphone): 8\80, 10 (bt_sco): 2\20, 80 (bt_a2dp): 5\47, 8000 (remote_submix): 15\150, 4000000 (usb_headset): 9\90, 40000000 (default): 7\70
   Devices: bt_a2dp(80)
   Volume Group: AUDIO_STREAM_MUSIC
`
	got, ok := ParseDumpsysAudio(raw)
	if !ok {
		t.Fatalf("expected ok=true")
	}
	if !got.HasFine {
		t.Fatalf("expected HasFine=true")
	}
	if got.MaxIdx != 15 {
		t.Fatalf("expected MaxIdx=15, got %d", got.MaxIdx)
	}
	// round(47 * 100 / 150) = round(31.333) = 31
	if got.VolumePct != 31 {
		t.Fatalf("expected VolumePct=31, got %d", got.VolumePct)
	}
	if got.Muted {
		t.Fatalf("expected Muted=false")
	}
	if got.Sink != "bt_a2dp" {
		t.Fatalf("expected Sink=bt_a2dp, got %q", got.Sink)
	}
}

func TestParseDumpsysAudioCoarseAndMuted(t *testing.T) {
	raw := `   Muted: true
   Min: 0
   Max: 15
   streamVolume:6
   Current: 2 (speaker): 6, 40000000 (default): 7
   Devices: speaker(2)
`
	got, ok := ParseDumpsysAudio(raw)
	if !ok {
		t.Fatalf("expected ok=true")
	}
	if got.HasFine {
		t.Fatalf("expected HasFine=false")
	}
	if got.VolumePct != 40 {
		t.Fatalf("expected VolumePct=40, got %d", got.VolumePct)
	}
	if !got.Muted {
		t.Fatalf("expected Muted=true")
	}
	if got.Sink != "speaker" {
		t.Fatalf("expected Sink=speaker, got %q", got.Sink)
	}
}

func TestParseDumpsysAudioZeroImpliesMuted(t *testing.T) {
	raw := `   Muted: false
   Min: 0
   Max: 15
   streamVolume:0
   Current: 2 (speaker): 0\0
   Devices: speaker(2)
`
	got, ok := ParseDumpsysAudio(raw)
	if !ok {
		t.Fatalf("expected ok=true")
	}
	if got.VolumePct != 0 || !got.Muted {
		t.Fatalf("expected 0%% and Muted=true, got %+v", got)
	}
}
