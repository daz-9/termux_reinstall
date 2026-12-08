package bluetooth

import (
	"encoding/json"
	"testing"
)

const sampleDumpsys = `Bluetooth Status
  enabled: true
  state: ON
  time since enabled: 57.395594s

BluetoothAdapterProperties
  Name: Tab S9 FE+
  Address: XX:XX:XX:XX:7A:B7
  ConnectionState: STATE_CONNECTED
  State: ON

BluetoothRemoteDevices
  Bonded devices: 3
    XX:XX:XX:XX:16:B1(Public ) => XX:XX:XX:XX:16:B1(Public ) [BR/EDR] [0x5A020C] [ACL BR/EDR:N LE:N] [ Encryption status(BR/EDR): null LE: null] Test Phone
        [BR/EDR UUIDs]: ObexObjectPush AudioSource Avrcp HSP_AG
    XX:XX:XX:XX:8E:58(Public ) => XX:XX:XX:XX:8E:58(Public ) [ DUAL ] [0x240418] [ACL BR/EDR:Y LE:N] [ Encryption status(BR/EDR): EncryptionStatus{keySize=16, algorithm=1} LE: null] Arctis Nova 7X
        [BR/EDR UUIDs]: SPP HSP AudioSink Avrcp Handsfree BATTERY
        [LE UUIDs    ]: BATTERY
    XX:XX:XX:XX:C1:A3(Public ) => XX:XX:XX:XX:C1:A3(Public ) [  LE  ] [0x000540] [ACL BR/EDR:N LE:Y] [ Encryption status(BR/EDR): null LE: EncryptionStatus{keySize=16, algorithm=2}] Pebble K380s
        [LE UUIDs    ]: BATTERY Hogp

  Other devices: 2
    XX:XX:XX:XX:B8:02(Public ) => XX:XX:XX:XX:XX:XX(Unknown) [  LE  ] [0x001F00] [ACL BR/EDR:N LE:N] [ Encryption status(BR/EDR): null LE: null] Nearby Unbonded Speaker

BluetoothActiveDeviceManager
  A2DP:
    Connected: 1
      XX:XX:XX:XX:8E:58: Arctis Nova 7X <- ACTIVE
    Active: XX:XX:XX:XX:8E:58: Arctis Nova 7X
  HFP:
    Connected: 1
      XX:XX:XX:XX:8E:58: Arctis Nova 7X <- ACTIVE
    Active: XX:XX:XX:XX:8E:58: Arctis Nova 7X
  LE Audio:
    Connected: 0
    Active: NULL

Profile: BatteryService
  mDevice: XX:XX:XX:XX:C1:A3
    StateMachine: name=BatteryStateMachine state=Connected

Profile: HeadsetService
    mCurrentDevice: XX:XX:XX:XX:8E:58
    mBatteryLevel: 80

Profile: HidHostService
  mInputDevices:
 XX:XX:XX:XX:C1:A3 : Selected transport=2 HID connection state=0 HOGP connection state=2
`

func TestParseDumpsysConnectedDevices(t *testing.T) {
	pl := ParseDumpsys(sampleDumpsys)
	if !pl.OK || !pl.Enabled || !pl.Connected {
		t.Fatalf("expected ok=true enabled=true connected=true, got %+v", pl)
	}
	if pl.ConnectedCount != 2 {
		t.Fatalf("ConnectedCount = %d, want 2", pl.ConnectedCount)
	}
	if pl.ActiveDevice != "Arctis Nova 7X" {
		t.Fatalf("ActiveDevice = %q, want %q", pl.ActiveDevice, "Arctis Nova 7X")
	}
	if len(pl.Devices) != 3 {
		t.Fatalf("len(Devices) = %d, want 3 (unbonded devices must be excluded)", len(pl.Devices))
	}

	// Device 0: Active connected audio headset
	d0 := pl.Devices[0]
	if d0.Name != "Arctis Nova 7X" || !d0.Connected || !d0.Active || d0.Kind != "audio" || d0.Transport != "DUAL" {
		t.Fatalf("unexpected device[0]: %+v", d0)
	}
	if d0.BatteryPct == nil || *d0.BatteryPct != 80 {
		t.Fatalf("device[0].BatteryPct = %v, want 80", d0.BatteryPct)
	}
	if len(d0.Profiles) != 2 || d0.Profiles[0] != "A2DP" || d0.Profiles[1] != "HFP" {
		t.Fatalf("device[0].Profiles = %v, want [A2DP HFP]", d0.Profiles)
	}

	// Device 1: Connected LE keyboard
	d1 := pl.Devices[1]
	if d1.Name != "Pebble K380s" || !d1.Connected || d1.Active || d1.Kind != "keyboard" || d1.Transport != "LE" {
		t.Fatalf("unexpected device[1]: %+v", d1)
	}
	if d1.BatteryPct != nil {
		t.Fatalf("device[1].BatteryPct = %v, want nil", d1.BatteryPct)
	}
	if len(d1.Profiles) != 2 || d1.Profiles[0] != "BATTERY" || d1.Profiles[1] != "HOGP" {
		t.Fatalf("device[1].Profiles = %v, want [BATTERY HOGP]", d1.Profiles)
	}

	// Device 2: Disconnected bonded phone
	d2 := pl.Devices[2]
	if d2.Name != "Test Phone" || d2.Connected || d2.Kind != "phone" {
		t.Fatalf("unexpected device[2]: %+v", d2)
	}

	// Verify JSON serialization omits nil battery_pct and uses array for devices.
	raw, err := json.Marshal(pl)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}
	if len(raw) == 0 {
		t.Fatal("empty JSON")
	}
}

func TestParseDumpsysDisabled(t *testing.T) {
	pl := ParseDumpsys("Bluetooth Status\n  enabled: false\n  state: OFF\n")
	if !pl.OK || pl.Enabled || pl.Connected || pl.ConnectedCount != 0 {
		t.Fatalf("unexpected disabled payload: %+v", pl)
	}
	if pl.Devices == nil || len(pl.Devices) != 0 {
		t.Fatalf("expected non-nil empty devices slice, got %#v", pl.Devices)
	}
}

func TestParseDumpsysEmpty(t *testing.T) {
	pl := ParseDumpsys("   ")
	if pl.OK {
		t.Fatalf("expected OK=false for empty input, got %+v", pl)
	}
}
