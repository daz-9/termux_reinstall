package types

// JSON DTOs matching the existing Quickshell / Polybar / C / Rust contracts.
// Returning JSON strings over D-Bus keeps QML and CLI consumers 1:1 compatible.

type SysDiagPayload struct {
	CPU       uint8    `json:"cpu"`
	GPU       int      `json:"gpu"`
	MemUsed   string   `json:"mem_used"`
	MemTotal  string   `json:"mem_total"`
	MemPct    uint8    `json:"mem_pct"`
	BatPct    int      `json:"bat_pct"`
	BatStatus string   `json:"bat_status"`
	TempC     *float64 `json:"temp_c"`
	Watts     string   `json:"watts"`
	WifiOK    bool     `json:"wifi_ok"`
	WifiRate  int      `json:"wifi_rate"`
	WifiRSSI  int      `json:"wifi_rssi"`
	IP        string   `json:"ip"`
}

type CalendarEvent struct {
	Title   string `json:"title"`
	BeginMs int64  `json:"begin_ms"`
	EndMs   int64  `json:"end_ms"`
	AllDay  bool   `json:"all_day"`
	CalID   int    `json:"cal_id"`
}

type CalendarPayload struct {
	Kind    string          `json:"kind"`
	OK      bool            `json:"ok"`
	StartMs int64           `json:"start_ms,omitempty"`
	EndMs   int64           `json:"end_ms,omitempty"`
	Events  []CalendarEvent `json:"events"`
}

type MediaPayload struct {
	Kind        string `json:"kind"`
	Available   bool   `json:"available"`
	Playing     bool   `json:"playing"`
	State       string `json:"state"`
	Package     string `json:"package"`
	App         string `json:"app"`
	Tag         string `json:"tag"`
	Title       string `json:"title"`
	Artist      string `json:"artist"`
	Album       string `json:"album"`
	PosSec      int64  `json:"pos_sec"`
	PosText     string `json:"pos_text"`
	DurationSec int64  `json:"duration_sec,omitempty"`
	ArtPath     string `json:"art_path,omitempty"`
}

type FocusPayload struct {
	Kind       string `json:"kind"`
	Available  bool   `json:"available"`
	Zen        int    `json:"zen"`
	DND        bool   `json:"dnd"`
	NotifCount int    `json:"notif_count"`
	Label      string `json:"label"`
}

type AndroidStatusPayload struct {
	APIOK         bool   `json:"api_ok"`
	APIState      string `json:"api_state"`
	APIVer        string `json:"api_ver"`
	APIMs         uint64 `json:"api_ms"`
	APIDetail     string `json:"api_detail"`
	BatPower      string `json:"bat_power"`
	BatHealth     string `json:"bat_health"`
	APICmds       string `json:"api_cmds"`
	ShizukuOK     bool   `json:"shizuku_ok"`
	ShizukuState  string `json:"shizuku_state"`
	ShizukuVer    string `json:"shizuku_ver"`
	ShizukuUID    int    `json:"shizuku_uid"`
	ShizukuPID    uint32 `json:"shizuku_pid"`
	ADBTCPOpen    bool   `json:"adb_tcp_open"`
	ADBPort       uint16 `json:"adb_port"`
	ShizukuDetail string `json:"shizuku_detail"`
	ShzRSSMB      uint64 `json:"shz_rss_mb"`
	ShzUptime     string `json:"shz_uptime"`
	ADBDState     string `json:"adbd_state"`
	ADBWifi       string `json:"adb_wifi"`
	SELinux       string `json:"selinux"`
	AndroidVer    string `json:"android_ver"`
	DexMode       string `json:"dex_mode"`
}

type WifiStatusPayload struct {
	OK       bool   `json:"ok"`
	Enabled  bool   `json:"enabled"`
	SSID     string `json:"ssid"`
	IP       string `json:"ip"`
	RSSI     int    `json:"rssi"`
	RateMbps int    `json:"rate_mbps"`
	FreqMHz  uint32 `json:"freq_mhz"`
	Band     string `json:"band"`
}

type WifiNetwork struct {
	SSID    string `json:"ssid"`
	RSSI    int    `json:"rssi"`
	Freq    uint32 `json:"freq"`
	Band    string `json:"band"`
	Secure  bool   `json:"secure"`
	SecType string `json:"sec_type"`
	Saved   bool   `json:"saved"`
}

type WifiScanPayload struct {
	Networks []WifiNetwork `json:"networks"`
	Note     string        `json:"note"`
	Source   string        `json:"source"`
}

type NotificationItem struct {
	Key   string `json:"key"`
	Pkg   string `json:"pkg"`
	App   string `json:"app"`
	Title string `json:"title"`
	Body  string `json:"body"`
	Time  string `json:"time"`
}

type NotificationsPayload struct {
	OK            bool               `json:"ok"`
	Notifications []NotificationItem `json:"notifications"`
	Source        string             `json:"source"`
}

type WeatherForecastDay struct {
	Day  string `json:"day"`
	Date string `json:"date"`
	Icon string `json:"icon"`
	Tone string `json:"tone"`
	Cond string `json:"cond"`
	Hi   string `json:"hi"`
	Lo   string `json:"lo"`
}

type WeatherPayload struct {
	OK       bool                 `json:"ok"`
	Location string               `json:"location"`
	Temp     string               `json:"temp"`
	Cond     string               `json:"cond"`
	Detail   string               `json:"detail"`
	Icon     string               `json:"icon"`
	Tone     string               `json:"tone"`
	Forecast []WeatherForecastDay `json:"forecast"`
	TS       int64                `json:"ts"`
}

type WorkspaceItem struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Active  bool   `json:"active"`
	Urgent  bool   `json:"urgent"`
	Hidden  bool   `json:"hidden"`
	Outputs string `json:"outputs,omitempty"`
}

type WorkspacesPayload struct {
	Workspaces []WorkspaceItem `json:"workspaces"`
}

type AudioPayload struct {
	VolumePct int    `json:"volume_pct"`
	Muted     bool   `json:"muted"`
	Sink      string `json:"sink"`
}

type WindowItem struct {
	ID        string `json:"id"`
	AppID     string `json:"app_id"`
	Title     string `json:"title"`
	Workspace string `json:"workspace"`
	Focused   bool   `json:"focused"`
	Urgent    bool   `json:"urgent"`
}

type WindowsPayload struct {
	FocusedID string       `json:"focused_id"`
	Windows   []WindowItem `json:"windows"`
}

type BrightnessPayload struct {
	OK   bool `json:"ok"`
	Pct  int  `json:"pct"`
	Raw  int  `json:"raw"`
	Max  int  `json:"max"`
	Auto bool `json:"auto"`
}

type BluetoothDevice struct {
	Address    string   `json:"address"`
	Name       string   `json:"name"`
	Connected  bool     `json:"connected"`
	Active     bool     `json:"active,omitempty"`
	BatteryPct *int     `json:"battery_pct,omitempty"`
	Kind       string   `json:"kind,omitempty"`
	Transport  string   `json:"transport,omitempty"`
	Profiles   []string `json:"profiles,omitempty"`
}

type BluetoothStatusPayload struct {
	OK             bool              `json:"ok"`
	Enabled        bool              `json:"enabled"`
	Connected      bool              `json:"connected"`
	ConnectedCount int               `json:"connected_count"`
	ActiveDevice   string            `json:"active_device,omitempty"`
	Devices        []BluetoothDevice `json:"devices"`
}

type ClipboardEntry struct {
	ID      string `json:"id"`
	Preview string `json:"preview"`
	MIME    string `json:"mime"`
	IsImage bool   `json:"is_image"`
}

type ClipboardPayload struct {
	OK      bool             `json:"ok"`
	Entries []ClipboardEntry `json:"entries"`
}

type PowerCapabilitiesPayload struct {
	CanLogout   bool `json:"can_logout"`
	CanReboot   bool `json:"can_reboot"`
	CanShutdown bool `json:"can_shutdown"`
	CanSleep    bool `json:"can_sleep"`
}
