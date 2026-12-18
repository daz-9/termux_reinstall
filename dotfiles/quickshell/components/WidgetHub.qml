import Quickshell
import Quickshell.Io
import QtQuick

Scope {
    id: hub

    readonly property string qsGoBin: Quickshell.env("HOME") + "/.local/bin/qs-native-go"

    property bool widgetsOpen: false
    property bool notifsOpen: false
    property bool quickSettingsOpen: false
    property bool externalStreams: false

    // Brightness state
    property bool brightnessOk: false
    property int brightnessPct: 50
    property bool brightnessAuto: false
    property int _pendingBrightness: -1
    property real _lastBrightnessMs: 0

    // Bluetooth state
    property bool bluetoothProbing: false
    property bool bluetoothOk: false
    property bool bluetoothEnabled: false
    property bool bluetoothConnected: false
    property int bluetoothConnectedCount: 0
    property string bluetoothActiveDevice: ""
    property var bluetoothDevices: []
    property var bluetoothConnectedDevices: []
    property var bluetoothPairedDevices: []
    property real _lastBluetoothMs: 0

    // Android / Termux:API / Shizuku state
    property bool androidProbing: false
    property bool termuxApiOk: false
    property string termuxApiState: "Checking..."
    property string termuxApiVer: ""
    property string termuxApiDetail: "Probing Termux:API..."
    property string apiBatPower: ""
    property string apiBatHealth: ""
    property string apiCmds: ""
    property bool shizukuOk: false
    property string shizukuState: "Checking..."
    property string shizukuVer: ""
    property string shizukuDetail: "Probing Shizuku..."
    property int shzRssMb: 0
    property string shzUptime: ""
    property string shzAdbd: ""
    property bool shzAdbTcpOpen: false
    property int shzAdbPort: 5555
    property string shzAdbWifi: ""
    property string shzSelinux: ""
    property string androidSysVer: ""
    property string shzDexMode: ""

    // MediaSession state
    property bool mediaAvailable: false
    property bool mediaPlaying: false
    property string mediaState: "IDLE"
    property string mediaPackage: ""
    property string mediaApp: "Media Control"
    property string mediaTag: ""
    property string mediaTitle: "Nothing Playing"
    property string mediaArtist: "Checking MediaSession..."
    property string mediaAlbum: ""
    property int mediaPosSec: 0
    property string mediaPosText: "0:00"
    property string mediaArtPath: ""

    // Weather state
    property string weatherTemp: "--°C"
    property string weatherDetail: "Loading weather..."
    property string weatherLocation: "Weather"
    property string weatherIcon: "󰖙"
    property string weatherTone: "peach"
    property var weatherForecast: []
    property real lastWeatherMs: 0

    // Focus / DND state
    property bool focusAvailable: false
    property bool focusDnd: false
    property int focusZen: 0
    property int focusNotifCount: 0
    property string focusLabel: "Checking..."

    // Wi-Fi state
    property bool wifiProbing: false
    property bool wifiOk: false
    property bool wifiEnabled: true
    property string wifiSsid: ""
    property string wifiIp: ""
    property int wifiRssi: 0
    property int wifiRate: 0
    property string wifiBand: ""
    property bool wifiScanning: false
    property var wifiNetworks: []
    property string wifiScanNote: "Tap Scan to search nearby networks"
    property real _lastWifiMs: 0
    property real _lastWifiScanMs: 0

    // Notifications state
    property bool notifProbing: false
    property var notifItems: []
    property real _lastNotifMs: 0

    // Calendar & Agenda state
    readonly property var calendarHeaders: ["Mo", "Tu", "We", "Th", "Fr", "Sa", "Su"]
    readonly property var monthNames: [
        "January", "February", "March", "April", "May", "June",
        "July", "August", "September", "October", "November", "December"
    ]
    readonly property var monthShort: ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"]
    property int calViewYear: (new Date()).getFullYear()
    property int calViewMonth: (new Date()).getMonth()
    property string calMonthTitle: monthNames[calViewMonth] + " " + calViewYear
    property string calSelectedDateKey: ""
    property var calGridCells: []
    property string _calGridSig: ""
    property real _lastAndroidMs: 0
    property real _lastCalendarMs: 0
    property bool calendarOk: false
    property var agendaEvents: []

    Timer {
        id: openRefreshTimer
        interval: 280
        repeat: false
        onTriggered: {
            if (!hub.widgetsOpen) return;
            hub.refreshAndroidStatusIfStale();
            hub.refreshWifiIfStale();
            if (!hub.externalStreams) hub.refreshMedia();
            hub.refreshFocus();
            hub.rebuildCalendarGrid(false);
            hub.queryCalendarMonthIfStale(hub.calViewYear, hub.calViewMonth);
            hub.refreshWeatherIfStale();
        }
    }

    Timer {
        id: qsOpenRefreshTimer
        interval: 240
        repeat: false
        onTriggered: {
            if (!hub.quickSettingsOpen) return;
            hub.refreshBrightness();
            hub.refreshWifiIfStale();
            hub.refreshFocus();
            if (!hub.externalStreams) {
                hub.refreshBluetooth();
                hub.refreshMedia();
            }
        }
    }

    Timer {
        id: startupWarmTimer
        interval: 3000
        running: true
        repeat: false
        onTriggered: {
            hub.rebuildCalendarGrid(false);
            hub.refreshWifiIfStale();
            hub.refreshAndroidStatusIfStale();
        }
    }

    Timer {
        id: startupWarmTimer2
        interval: 5000
        running: true
        repeat: false
        onTriggered: {
            hub.queryCalendarMonthIfStale(hub.calViewYear, hub.calViewMonth);
            hub.refreshWeatherIfStale();
        }
    }

    function onWidgetsOpened() {
        openRefreshTimer.restart();
    }

    function onNotifsOpened() {
        notifOpenRefreshTimer.restart();
    }

    function onQuickSettingsOpened() {
        qsOpenRefreshTimer.restart();
    }

    function refreshBrightness() {
        if (!brightnessStatusProc.running) {
            hub._lastBrightnessMs = Date.now();
            brightnessStatusProc.running = true;
        }
    }

    function setBrightness(pct) {
        const clamped = Math.max(1, Math.min(100, Math.round(pct)));
        hub.brightnessPct = clamped;
        hub.brightnessOk = true;
        hub._pendingBrightness = clamped;
        brightnessApplyTimer.restart();
    }

    function setBrightnessAuto(enabled) {
        const next = Boolean(enabled);
        hub.brightnessAuto = next;
        Quickshell.execDetached([hub.qsGoBin, "brightness", "auto", next ? "on" : "off"]);
        brightnessDelayTimer.restart();
    }

    function applyBluetoothPayload(d) {
        if (!d || typeof d !== "object") return;
        if (d.ok !== undefined) hub.bluetoothOk = Boolean(d.ok);
        if (d.enabled !== undefined) hub.bluetoothEnabled = Boolean(d.enabled);
        if (d.connected !== undefined) hub.bluetoothConnected = Boolean(d.connected);
        if (d.connected_count !== undefined) hub.bluetoothConnectedCount = Number(d.connected_count) || 0;
        if (d.active_device !== undefined) hub.bluetoothActiveDevice = String(d.active_device || "");
        else hub.bluetoothActiveDevice = "";
        if (Array.isArray(d.devices)) {
            hub.bluetoothDevices = d.devices;
            const conn = [];
            const paired = [];
            for (let i = 0; i < d.devices.length; i++) {
                const dev = d.devices[i];
                if (dev && dev.connected) conn.push(dev);
                else if (dev) paired.push(dev);
            }
            hub.bluetoothConnectedDevices = conn;
            hub.bluetoothPairedDevices = paired;
        }
    }

    function bluetoothKindIcon(kind) {
        const k = String(kind || "").toLowerCase();
        if (k === "audio") return "󰋋";
        if (k === "keyboard") return "󰌌";
        if (k === "mouse") return "󰍽";
        if (k === "input") return "󰊴";
        if (k === "phone") return "󰏲";
        if (k === "wearable") return "󰢗";
        if (k === "computer") return "󰌢";
        return "󰂯";
    }

    function refreshBluetooth() {
        if (!bluetoothStatusProc.running) {
            hub._lastBluetoothMs = Date.now();
            hub.bluetoothProbing = true;
            bluetoothStatusProc.running = true;
        }
    }

    function toggleBluetooth() {
        const target = hub.bluetoothEnabled ? "off" : "on";
        hub.bluetoothEnabled = !hub.bluetoothEnabled;
        if (!hub.bluetoothEnabled) {
            hub.bluetoothConnected = false;
            hub.bluetoothConnectedCount = 0;
            hub.bluetoothActiveDevice = "";
            hub.bluetoothDevices = [];
            hub.bluetoothConnectedDevices = [];
            hub.bluetoothPairedDevices = [];
        }
        Quickshell.execDetached([hub.qsGoBin, "bluetooth", "toggle", target]);
        btDelayTimer.restart();
    }

    function openBluetoothSettings() {
        Quickshell.execDetached([hub.qsGoBin, "bluetooth", "settings"]);
    }

    function runPowerAction(action) {
        if (!action) return;
        Quickshell.execDetached([hub.qsGoBin, "power", String(action)]);
    }

    function refreshNotificationsIfStale() {
        const now = Date.now();
        if (hub._lastNotifMs === 0 || (now - hub._lastNotifMs) > 5000) {
            hub.refreshNotifications();
        }
    }

    function refreshNotifications() {
        if (!notifProc.running) {
            hub._lastNotifMs = Date.now();
            hub.notifProbing = true;
            notifProc.running = true;
        }
    }

    function snoozeNotification(key) {
        if (!key) return;
        const next = [];
        for (let i = 0; i < hub.notifItems.length; i++) {
            if (hub.notifItems[i].key !== key) next.push(hub.notifItems[i]);
        }
        hub.notifItems = next;
        Quickshell.execDetached([hub.qsGoBin, "notifications", "snooze", key]);
    }

    function openNotificationApp(pkg) {
        if (!pkg) return;
        Quickshell.execDetached([hub.qsGoBin, "notifications", "open", pkg]);
    }

    function refreshAndroidStatusIfStale() {
        const now = Date.now();
        if (hub._lastAndroidMs === 0 || (now - hub._lastAndroidMs) > 180000) {
            hub.refreshAndroidStatus();
        }
    }

    function refreshAndroidStatus() {
        if (!androidStatusProc.running) {
            hub._lastAndroidMs = Date.now();
            hub.androidProbing = true;
            androidStatusProc.running = true;
        }
    }

    function startTermuxApi() {
        Quickshell.execDetached(["sh", "-c", "termux-api-start >/dev/null 2>&1"]);
        androidDelayTimer.restart();
    }

    function openShizukuApp() {
        Quickshell.execDetached([hub.qsGoBin, "android-status", "open-shizuku"]);
    }

    function openDevSettings() {
        Quickshell.execDetached([hub.qsGoBin, "android-status", "dev-settings"]);
    }

    function refreshWifiIfStale() {
        const now = Date.now();
        if (hub._lastWifiMs === 0 || (now - hub._lastWifiMs) > 45000) {
            hub.refreshWifi();
        }
    }

    function refreshWifi() {
        if (!wifiStatusProc.running) {
            hub._lastWifiMs = Date.now();
            hub.wifiProbing = true;
            wifiStatusProc.running = true;
        }
    }

    function toggleWifi() {
        const target = hub.wifiEnabled ? "off" : "on";
        hub.wifiEnabled = !hub.wifiEnabled;
        if (!hub.wifiEnabled) hub.wifiOk = false;
        Quickshell.execDetached([hub.qsGoBin, "wifi", "toggle", target]);
        wifiDelayTimer.restart();
    }

    function openWifiSettings() {
        Quickshell.execDetached([hub.qsGoBin, "wifi", "settings"]);
    }

    function scanWifiIfStale() {
        const now = Date.now();
        if (hub._lastWifiScanMs === 0 || (now - hub._lastWifiScanMs) > 20000) {
            hub.scanWifi(false);
        }
    }

    function scanWifi(rescan) {
        if (!wifiScanProc.running) {
            hub._lastWifiScanMs = Date.now();
            hub.wifiScanning = true;
            wifiScanProc.command = rescan
                ? [hub.qsGoBin, "wifi", "scan", "--rescan"]
                : [hub.qsGoBin, "wifi", "scan"];
            wifiScanProc.running = true;
        }
    }

    function connectWifiNetwork(net) {
        if (!net) return;
        if (!net.secure) {
            Quickshell.execDetached([
                hub.qsGoBin,
                "wifi",
                "connect",
                String(net.ssid || ""),
                String(net.sec_type || "open")
            ]);
            wifiDelayTimer.restart();
        } else {
            hub.openWifiSettings();
        }
    }

    function wifiRssiIcon(rssi) {
        if (rssi >= -55) return "󰤨";
        if (rssi >= -67) return "󰤥";
        if (rssi >= -78) return "󰤢";
        return "󰤟";
    }

    function wifiIcon() {
        if (!hub.wifiEnabled || !hub.wifiOk) return "󰤭";
        return hub.wifiRssiIcon(hub.wifiRssi);
    }

    function fmtMediaSec(sec) {
        const s = Math.max(0, Math.floor(sec));
        const m = Math.floor(s / 60);
        const rem = s % 60;
        return m + ":" + (rem < 10 ? "0" + rem : rem);
    }

    function mediaPlatformIcon(pkg, app) {
        const s = (String(pkg || "") + " " + String(app || "")).toLowerCase();
        if (s.indexOf("spotify") >= 0) return "󰓇";
        if (s.indexOf("youtube") >= 0 || s.indexOf("revanced") >= 0 || s.indexOf("newpipe") >= 0 || s.indexOf("metrolist") >= 0 || s.indexOf("innertune") >= 0 || s.indexOf("rimusic") >= 0 || s.indexOf("vanced") >= 0) return "󰗃";
        if (s.indexOf("soundcloud") >= 0) return "󰓀";
        if (s.indexOf("apple") >= 0 && s.indexOf("music") >= 0) return "󰎆";
        if (s.indexOf("twitch") >= 0) return "󰕃";
        if (s.indexOf("discord") >= 0) return "󰙯";
        if (s.indexOf("vlc") >= 0) return "󰕼";
        if (s.indexOf("firefox") >= 0) return "󰈹";
        if (s.indexOf("chrome") >= 0 || s.indexOf("chromium") >= 0 || s.indexOf("brave") >= 0 || s.indexOf("vivaldi") >= 0 || s.indexOf("edge") >= 0) return "󰊯";
        if (s.indexOf("podcast") >= 0 || s.indexOf("pocketcasts") >= 0 || s.indexOf("antennapod") >= 0) return "󰦔";
        if (s.indexOf("plex") >= 0 || s.indexOf("jellyfin") >= 0) return "󰚺";
        return "󰎈";
    }

    function mediaPlatformColor(pkg, app) {
        const s = (String(pkg || "") + " " + String(app || "")).toLowerCase();
        if (s.indexOf("spotify") >= 0) return Theme.colGreen;
        if (s.indexOf("youtube") >= 0 || s.indexOf("revanced") >= 0 || s.indexOf("newpipe") >= 0 || s.indexOf("metrolist") >= 0 || s.indexOf("innertune") >= 0 || s.indexOf("rimusic") >= 0 || s.indexOf("vanced") >= 0) return Theme.colRed;
        if (s.indexOf("soundcloud") >= 0 || s.indexOf("vlc") >= 0 || s.indexOf("plex") >= 0 || s.indexOf("jellyfin") >= 0) return Theme.colPeach;
        if (s.indexOf("apple") >= 0 && s.indexOf("music") >= 0) return Theme.colRed;
        if (s.indexOf("twitch") >= 0 || s.indexOf("podcast") >= 0 || s.indexOf("pocketcasts") >= 0) return Theme.colMauve;
        if (s.indexOf("discord") >= 0 || s.indexOf("chrome") >= 0 || s.indexOf("chromium") >= 0 || s.indexOf("firefox") >= 0 || s.indexOf("brave") >= 0) return Theme.colBlue;
        return Theme.colMauve;
    }

    function refreshMedia() {
        if (!mediaStatusProc.running) {
            mediaStatusProc.running = true;
        }
    }

    function sendMediaAction(act) {
        if (act === "play-pause") {
            hub.mediaPlaying = !hub.mediaPlaying;
            hub.mediaState = hub.mediaPlaying ? "PLAYING" : "PAUSED";
        }
        mediaPollTimer.restart();
        Quickshell.execDetached([hub.qsGoBin, "media-action", act]);
    }

    function refreshFocus() {
        if (!focusStatusProc.running) {
            focusStatusProc.running = true;
        }
    }

    function toggleFocusDnd() {
        hub.focusDnd = !hub.focusDnd;
        hub.focusLabel = hub.focusDnd ? "Priority Only" : "Off";
        if (!focusToggleProc.running) {
            focusToggleProc.running = true;
        }
    }

    function handleHubMessage(d) {
        const kind = d.kind || "media";
        if (kind === "media") {
            if (d.available !== undefined) hub.mediaAvailable = Boolean(d.available);
            if (d.playing !== undefined) hub.mediaPlaying = Boolean(d.playing);
            if (d.state !== undefined) hub.mediaState = String(d.state);
            if (d.package !== undefined) hub.mediaPackage = String(d.package);
            if (d.app !== undefined) hub.mediaApp = String(d.app);
            if (d.tag !== undefined) hub.mediaTag = String(d.tag);
            if (d.title !== undefined) hub.mediaTitle = String(d.title);
            if (d.artist !== undefined) hub.mediaArtist = String(d.artist);
            if (d.album !== undefined) hub.mediaAlbum = String(d.album);
            if (d.pos_sec !== undefined) hub.mediaPosSec = Number(d.pos_sec) || 0;
            if (d.pos_text !== undefined) hub.mediaPosText = String(d.pos_text);
            hub.mediaArtPath = (d.art_path !== undefined && d.art_path !== null) ? String(d.art_path) : "";
        } else if (kind === "focus") {
            if (d.available !== undefined) hub.focusAvailable = Boolean(d.available);
            if (d.zen !== undefined) hub.focusZen = Number(d.zen) || 0;
            if (d.dnd !== undefined) hub.focusDnd = Boolean(d.dnd);
            if (d.notif_count !== undefined) hub.focusNotifCount = Number(d.notif_count) || 0;
            if (d.label !== undefined) hub.focusLabel = String(d.label);
        } else if (kind === "calendar") {
            if (d.ok !== undefined) hub.calendarOk = Boolean(d.ok);
            if (Array.isArray(d.events)) hub.agendaEvents = d.events;
            hub.rebuildCalendarGrid(true);
        }
    }

    function weatherColor(tone) {
        if (tone === "blue") return Theme.colBlue;
        if (tone === "teal") return Theme.colTeal;
        if (tone === "mauve") return Theme.colMauve;
        if (tone === "red") return Theme.colRed;
        if (tone === "text") return Theme.colText;
        if (tone === "subtext") return Theme.colSubtext;
        return Theme.colPeach;
    }

    function refreshWeather() {
        if (!weatherProc.running) {
            weatherProc.running = true;
        }
    }

    function refreshWeatherIfStale() {
        const now = Date.now();
        if (hub.lastWeatherMs === 0 || (now - hub.lastWeatherMs) > 300000) {
            hub.refreshWeather();
        }
    }

    function dateKey(y, m, d) {
        return y + "-" + (m + 1) + "-" + d;
    }

    function eventDateParts(ev) {
        const dt = new Date(Number(ev.begin_ms) || 0);
        if (ev.all_day) {
            return { y: dt.getUTCFullYear(), m: dt.getUTCMonth(), d: dt.getUTCDate(), hh: 0, mm: 0 };
        }
        return { y: dt.getFullYear(), m: dt.getMonth(), d: dt.getDate(), hh: dt.getHours(), mm: dt.getMinutes() };
    }

    function eventDateKey(ev) {
        const p = eventDateParts(ev);
        return dateKey(p.y, p.m, p.d);
    }

    function rebuildCalendarGrid(force) {
        const y = hub.calViewYear;
        const m = hub.calViewMonth;
        const now = new Date();
        const todayKey = dateKey(now.getFullYear(), now.getMonth(), now.getDate());
        const evs = hub.agendaEvents || [];
        const eventMap = {};
        const eventKeys = [];
        for (let i = 0; i < evs.length; i++) {
            const dk = eventDateKey(evs[i]);
            if (!eventMap[dk]) {
                eventMap[dk] = true;
                eventKeys.push(dk);
            }
        }
        eventKeys.sort();
        const sig = y + ":" + m + ":" + todayKey + ":" + eventKeys.join(",");
        if (hub._calGridSig === sig && hub.calGridCells.length > 0) {
            return;
        }
        hub._calGridSig = sig;
        hub.calMonthTitle = hub.monthNames[m] + " " + y;

        const first = new Date(y, m, 1);
        const startOffset = (first.getDay() + 6) % 7; // Monday = 0
        const daysInMonth = new Date(y, m + 1, 0).getDate();
        const prevDays = new Date(y, m, 0).getDate();
        const totalCells = (startOffset + daysInMonth) > 35 ? 42 : 35;

        const cells = [];
        for (let idx = 0; idx < totalCells; idx++) {
            const col = idx % 7;
            const isWknd = (col === 5 || col === 6);
            if (idx < startOffset) {
                const d = prevDays - startOffset + 1 + idx;
                const pm = m === 0 ? 11 : m - 1;
                const py = m === 0 ? y - 1 : y;
                const k = dateKey(py, pm, d);
                cells.push({ d: String(d), key: k, cls: "muted", hasEvent: Boolean(eventMap[k]) });
            } else if (idx < startOffset + daysInMonth) {
                const d = idx - startOffset + 1;
                const k = dateKey(y, m, d);
                const cls = (k === todayKey) ? "today" : (isWknd ? "wknd" : "");
                cells.push({ d: String(d), key: k, cls: cls, hasEvent: Boolean(eventMap[k]) });
            } else {
                const d = idx - (startOffset + daysInMonth) + 1;
                const nm = m === 11 ? 0 : m + 1;
                const ny = m === 11 ? y + 1 : y;
                const k = dateKey(ny, nm, d);
                cells.push({ d: String(d), key: k, cls: "muted", hasEvent: Boolean(eventMap[k]) });
            }
        }
        hub.calGridCells = cells;
    }

    function queryCalendarMonth(y, m) {
        hub._lastCalendarMs = Date.now();
        const startMs = new Date(y, m, -6).getTime();
        const endMs = new Date(y, m + 2, 15).getTime();
        calendarProc.command = [hub.qsGoBin, "calendar", String(startMs), String(endMs)];
        if (!calendarProc.running) {
            calendarProc.running = true;
        }
    }

    function queryCalendarMonthIfStale(y, m) {
        const now = Date.now();
        if (hub._lastCalendarMs === 0 || (now - hub._lastCalendarMs) > 60000) {
            hub.queryCalendarMonth(y, m);
        }
    }

    function stepCalendarMonth(delta) {
        let m = hub.calViewMonth + delta;
        let y = hub.calViewYear;
        while (m < 0) { m += 12; y -= 1; }
        while (m > 11) { m -= 12; y += 1; }
        hub.calViewYear = y;
        hub.calViewMonth = m;
        hub.rebuildCalendarGrid();
        hub.queryCalendarMonth(y, m);
    }

    function resetCalendarToday() {
        const now = new Date();
        hub.calViewYear = now.getFullYear();
        hub.calViewMonth = now.getMonth();
        hub.calSelectedDateKey = "";
        hub.rebuildCalendarGrid();
        hub.queryCalendarMonth(hub.calViewYear, hub.calViewMonth);
    }

    function toggleCalendarDay(cell) {
        if (!cell || cell.cls === "muted") return;
        hub.calSelectedDateKey = (hub.calSelectedDateKey === cell.key) ? "" : cell.key;
    }

    function filteredAgendaEvents() {
        const evs = hub.agendaEvents || [];
        const sel = hub.calSelectedDateKey;
        const out = [];
        const now = new Date();
        const todayStartMs = new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime();

        for (let i = 0; i < evs.length; i++) {
            const ev = evs[i];
            if (sel.length > 0) {
                if (eventDateKey(ev) === sel) out.push(ev);
            } else {
                const cmpMs = (ev.end_ms && ev.end_ms > 0) ? ev.end_ms : ev.begin_ms;
                if (cmpMs >= todayStartMs) out.push(ev);
            }
        }
        return out.slice(0, 5);
    }

    function formatEventWhen(ev) {
        const p = eventDateParts(ev);
        const now = new Date();
        const isToday = (p.y === now.getFullYear() && p.m === now.getMonth() && p.d === now.getDate());
        const dStr = p.d + " " + hub.monthShort[p.m];
        if (ev.all_day) {
            return isToday ? "Today" : dStr;
        }
        const hh = p.hh < 10 ? "0" + p.hh : String(p.hh);
        const mm = p.mm < 10 ? "0" + p.mm : String(p.mm);
        return (isToday || hub.calSelectedDateKey.length > 0) ? (hh + ":" + mm) : (dStr + " " + hh + ":" + mm);
    }

    function eventColor(ev) {
        const cid = Number(ev.cal_id) || 0;
        if (cid % 4 === 1) return Theme.colBlue;
        if (cid % 4 === 2) return Theme.colMauve;
        if (cid % 4 === 3) return Theme.colTeal;
        return Theme.colPeach;
    }

    Component.onCompleted: hub.rebuildCalendarGrid(true)

    Timer {
        id: notifOpenRefreshTimer
        interval: 220
        repeat: false
        onTriggered: {
            if (!hub.notifsOpen) return;
            hub.refreshNotificationsIfStale();
            hub.refreshFocus();
        }
    }

    Process {
        id: notifProc
        command: [hub.qsGoBin, "notifications", "list"]
        running: false
        onRunningChanged: {
            if (!running) hub.notifProbing = false;
        }
        stdout: StdioCollector {
            onStreamFinished: {
                hub.notifProbing = false;
                try {
                    const d = JSON.parse((this.text || "").trim() || "{}");
                    if (Array.isArray(d.notifications)) hub.notifItems = d.notifications;
                } catch (e) {}
            }
        }
    }

    Process {
        id: androidStatusProc
        command: [hub.qsGoBin, "android-status", "probe"]
        running: false
        onRunningChanged: {
            if (!running) hub.androidProbing = false;
        }
        stdout: StdioCollector {
            onStreamFinished: {
                hub.androidProbing = false;
                try {
                    const d = JSON.parse((this.text || "").trim() || "{}");
                    if (d.api_ok !== undefined) hub.termuxApiOk = Boolean(d.api_ok);
                    if (d.api_state !== undefined) hub.termuxApiState = String(d.api_state);
                    if (d.api_ver !== undefined) hub.termuxApiVer = String(d.api_ver);
                    if (d.api_detail !== undefined) hub.termuxApiDetail = String(d.api_detail);
                    if (d.bat_power !== undefined) hub.apiBatPower = String(d.bat_power);
                    if (d.bat_health !== undefined) hub.apiBatHealth = String(d.bat_health);
                    if (d.api_cmds !== undefined) hub.apiCmds = String(d.api_cmds);
                    if (d.shizuku_ok !== undefined) hub.shizukuOk = Boolean(d.shizuku_ok);
                    if (d.shizuku_state !== undefined) hub.shizukuState = String(d.shizuku_state);
                    if (d.shizuku_ver !== undefined) hub.shizukuVer = String(d.shizuku_ver);
                    if (d.shizuku_detail !== undefined) hub.shizukuDetail = String(d.shizuku_detail);
                    if (d.shz_rss_mb !== undefined) hub.shzRssMb = Number(d.shz_rss_mb) || 0;
                    if (d.shz_uptime !== undefined) hub.shzUptime = String(d.shz_uptime);
                    if (d.adbd_state !== undefined) hub.shzAdbd = String(d.adbd_state);
                    if (d.adb_tcp_open !== undefined) hub.shzAdbTcpOpen = Boolean(d.adb_tcp_open);
                    if (d.adb_port !== undefined) hub.shzAdbPort = Number(d.adb_port) || 5555;
                    if (d.adb_wifi !== undefined) hub.shzAdbWifi = String(d.adb_wifi);
                    if (d.selinux !== undefined) hub.shzSelinux = String(d.selinux);
                    if (d.android_ver !== undefined) hub.androidSysVer = String(d.android_ver);
                    if (d.dex_mode !== undefined) hub.shzDexMode = String(d.dex_mode);
                } catch (e) {}
            }
        }
    }

    Process {
        id: wifiScanProc
        command: [hub.qsGoBin, "wifi", "scan"]
        running: false
        onRunningChanged: {
            if (!running) hub.wifiScanning = false;
        }
        stdout: StdioCollector {
            onStreamFinished: {
                hub.wifiScanning = false;
                try {
                    const d = JSON.parse((this.text || "").trim() || "{}");
                    if (Array.isArray(d.networks)) hub.wifiNetworks = d.networks;
                    if (d.note !== undefined) hub.wifiScanNote = String(d.note);
                } catch (e) {}
            }
        }
    }

    Process {
        id: mediaStreamProc
        command: [hub.qsGoBin, "media-stream"]
        running: !hub.externalStreams
        stdout: SplitParser {
            onRead: line => {
                try {
                    const d = JSON.parse((line || "").trim() || "{}");
                    hub.handleHubMessage(d);
                } catch (e) {}
            }
        }
    }

    Process {
        id: mediaStatusProc
        command: [hub.qsGoBin, "media-status"]
        running: false
        stdout: StdioCollector {
            onStreamFinished: {
                try {
                    const d = JSON.parse((this.text || "").trim() || "{}");
                    hub.handleHubMessage(d);
                } catch (e) {}
            }
        }
    }

    Process {
        id: focusStatusProc
        command: [hub.qsGoBin, "focus-status"]
        running: false
        stdout: StdioCollector {
            onStreamFinished: {
                try {
                    const d = JSON.parse((this.text || "").trim() || "{}");
                    hub.handleHubMessage(d);
                } catch (e) {}
            }
        }
    }

    Process {
        id: focusToggleProc
        command: [hub.qsGoBin, "focus-toggle"]
        running: false
        stdout: StdioCollector {
            onStreamFinished: {
                try {
                    const d = JSON.parse((this.text || "").trim() || "{}");
                    hub.handleHubMessage(d);
                } catch (e) {}
            }
        }
    }

    Process {
        id: calendarProc
        command: [hub.qsGoBin, "calendar", "60"]
        running: false
        stdout: StdioCollector {
            onStreamFinished: {
                try {
                    const d = JSON.parse((this.text || "").trim() || "{}");
                    hub.handleHubMessage(d);
                } catch (e) {}
            }
        }
    }

    Process {
        id: weatherProc
        command: [hub.qsGoBin, "weather"]
        running: false
        stdout: StdioCollector {
            onStreamFinished: {
                try {
                    const d = JSON.parse((this.text || "").trim() || "{}");
                    if (d.temp !== undefined) hub.weatherTemp = String(d.temp);
                    if (d.detail !== undefined) hub.weatherDetail = String(d.detail);
                    if (d.location !== undefined) hub.weatherLocation = String(d.location);
                    if (d.icon !== undefined) hub.weatherIcon = String(d.icon);
                    if (d.tone !== undefined) hub.weatherTone = String(d.tone);
                    if (Array.isArray(d.forecast)) hub.weatherForecast = d.forecast;
                    if (d.ok) hub.lastWeatherMs = Date.now();
                } catch (e) {}
            }
        }
    }

    Process {
        id: wifiStatusProc
        command: [hub.qsGoBin, "wifi", "status"]
        running: false
        onRunningChanged: {
            if (!running) hub.wifiProbing = false;
        }
        stdout: StdioCollector {
            onStreamFinished: {
                hub.wifiProbing = false;
                try {
                    const d = JSON.parse((this.text || "").trim() || "{}");
                    if (d.ok !== undefined) hub.wifiOk = Boolean(d.ok);
                    if (d.enabled !== undefined) hub.wifiEnabled = Boolean(d.enabled);
                    if (d.ssid !== undefined) hub.wifiSsid = String(d.ssid);
                    if (d.ip !== undefined) hub.wifiIp = String(d.ip);
                    if (d.rssi !== undefined) hub.wifiRssi = Number(d.rssi) || 0;
                    if (d.rate_mbps !== undefined) hub.wifiRate = Number(d.rate_mbps) || 0;
                    if (d.band !== undefined) hub.wifiBand = String(d.band);
                } catch (e) {}
            }
        }
    }

    Process {
        id: brightnessStatusProc
        command: [hub.qsGoBin, "brightness", "status"]
        running: false
        stdout: StdioCollector {
            onStreamFinished: {
                try {
                    const d = JSON.parse((this.text || "").trim() || "{}");
                    if (d.ok !== undefined) hub.brightnessOk = Boolean(d.ok);
                    if (d.pct !== undefined && !brightnessApplyTimer.running) {
                        hub.brightnessPct = Number(d.pct) || 0;
                    }
                    if (d.auto !== undefined) hub.brightnessAuto = Boolean(d.auto);
                } catch (e) {}
            }
        }
    }

    Process {
        id: bluetoothStatusProc
        command: [hub.qsGoBin, "bluetooth", "status"]
        running: false
        onRunningChanged: {
            if (!running) hub.bluetoothProbing = false;
        }
        stdout: StdioCollector {
            onStreamFinished: {
                hub.bluetoothProbing = false;
                try {
                    const d = JSON.parse((this.text || "").trim() || "{}");
                    hub.applyBluetoothPayload(d);
                } catch (e) {}
            }
        }
    }

    Process {
        id: bluetoothStreamProc
        command: [hub.qsGoBin, "bluetooth", "stream"]
        running: !hub.externalStreams && hub.quickSettingsOpen
        stdout: SplitParser {
            onRead: line => {
                try {
                    const d = JSON.parse((line || "").trim() || "{}");
                    hub.applyBluetoothPayload(d);
                } catch (e) {}
            }
        }
    }

    Timer {
        id: brightnessApplyTimer
        interval: 120
        repeat: false
        onTriggered: {
            if (hub._pendingBrightness >= 1) {
                Quickshell.execDetached([hub.qsGoBin, "brightness", "set", String(hub._pendingBrightness)]);
            }
        }
    }

    Timer {
        id: brightnessDelayTimer
        interval: 700
        repeat: false
        onTriggered: hub.refreshBrightness()
    }

    Timer {
        id: btDelayTimer
        interval: 1200
        repeat: false
        onTriggered: hub.refreshBluetooth()
    }

    Timer {
        interval: 60000
        running: hub.widgetsOpen
        repeat: true
        onTriggered: hub.refreshAndroidStatus()
    }

    Timer {
        id: androidDelayTimer
        interval: 700
        repeat: false
        onTriggered: hub.refreshAndroidStatus()
    }

    Timer {
        interval: 20000
        running: hub.widgetsOpen
        repeat: true
        onTriggered: hub.refreshWifi()
    }

    Timer {
        id: wifiDelayTimer
        interval: 900
        repeat: false
        onTriggered: hub.refreshWifi()
    }

    Timer {
        id: mediaPollTimer
        interval: 5000
        running: !hub.externalStreams && (hub.widgetsOpen || hub.quickSettingsOpen)
        repeat: true
        onTriggered: hub.refreshMedia()
    }

    Timer {
        interval: 15000
        running: hub.widgetsOpen || hub.notifsOpen || hub.quickSettingsOpen
        repeat: true
        onTriggered: hub.refreshFocus()
    }

    Timer {
        interval: 15000
        running: hub.notifsOpen
        repeat: true
        onTriggered: hub.refreshNotifications()
    }

    Timer {
        interval: 1000
        running: (hub.widgetsOpen || hub.quickSettingsOpen) && hub.mediaPlaying
        repeat: true
        onTriggered: {
            hub.mediaPosSec += 1;
            hub.mediaPosText = hub.fmtMediaSec(hub.mediaPosSec);
        }
    }

    Timer {
        interval: 900000
        running: hub.widgetsOpen
        repeat: true
        onTriggered: hub.refreshWeather()
    }
}
