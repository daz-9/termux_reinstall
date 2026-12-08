import Quickshell
import Quickshell.Io
import Quickshell.Wayland
import QtQuick
import QtQuick.Layouts
import "./components"

ShellRoot {
    id: root

    readonly property string qsGoBin: Quickshell.env("HOME") + "/.local/bin/qs-native-go"
    readonly property string desktopWm: (Quickshell.env("DESKTOP_WM") || "").toLowerCase()
    ListModel {
        id: desktopModel
        ListElement { num: 1; focused: true; occupied: false; urgent: false }
        ListElement { num: 2; focused: false; occupied: false; urgent: false }
        ListElement { num: 3; focused: false; occupied: false; urgent: false }
        ListElement { num: 4; focused: false; occupied: false; urgent: false }
        ListElement { num: 5; focused: false; occupied: false; urgent: false }
        ListElement { num: 6; focused: false; occupied: false; urgent: false }
    }
    property int volumePct: 50
    property bool muted: false
    property int cpuPct: 0
    property int gpuPct: -1
    property string memUsed: "0.0"
    property string memTotal: "0.0"
    property int memPct: 0
    property int batPct: -1
    property string batStatus: "UNKNOWN"
    property real tempC: -1
    property string batWatts: ""
    property bool wifiOk: false
    property int wifiRate: 0
    property string focusedTitle: swayFocusedTitle
    property string swayFocusedTitle: "Ready"
    property string clockText: Qt.formatDateTime(new Date(), "ddd d MMM  HH:mm")

    property bool sessionOpen: false
    property bool sessionActive: false
    property bool widgetsOpen: false
    property bool widgetsActive: false
    property bool widgetsEverOpened: false
    property bool notifsOpen: false
    property bool notifsActive: false
    property bool notifsEverOpened: false
    property bool quickSettingsOpen: false
    property bool quickSettingsActive: false
    property bool quickSettingsEverOpened: false
    property bool drawersPrewarmed: false
    property bool backdropActive: false
    readonly property alias hub: widgetHub

    function syncDesktopStates(next) {
        if (next.length === desktopModel.count) {
            for (let i = 0; i < next.length; i++) {
                const cur = desktopModel.get(i);
                const nxt = next[i];
                if (cur.num !== nxt.num || cur.focused !== nxt.focused || cur.occupied !== nxt.occupied || cur.urgent !== nxt.urgent) {
                    desktopModel.set(i, nxt);
                }
            }
        } else {
            desktopModel.clear();
            for (let i = 0; i < next.length; i++) {
                desktopModel.append(next[i]);
            }
        }
    }

    function runCmd(cmd) {
        Quickshell.execDetached(cmd);
    }

    function toggleWidgets() {
        if (root.widgetsOpen) {
            closeWidgets();
        } else {
            closeSession();
            closeNotifications();
            closeQuickSettings();
            widgetsCloseTimer.stop();
            if (widgetsLoader.status !== Loader.Ready) widgetsLoader.asynchronous = false;
            root.widgetsEverOpened = true;
            root.widgetsActive = true;
            root.widgetsOpen = true;
            root.backdropActive = true;
            hub.onWidgetsOpened();
        }
    }

    function closeWidgets() {
        if (!root.widgetsOpen && !root.widgetsActive) return;
        root.widgetsOpen = false;
        widgetsCloseTimer.restart();
    }

    function toggleNotifications() {
        if (root.notifsOpen) {
            closeNotifications();
        } else {
            closeSession();
            closeWidgets();
            closeQuickSettings();
            notifsCloseTimer.stop();
            if (notifsLoader.status !== Loader.Ready) notifsLoader.asynchronous = false;
            root.notifsEverOpened = true;
            root.notifsActive = true;
            root.notifsOpen = true;
            root.backdropActive = true;
            hub.onNotifsOpened();
        }
    }

    function closeNotifications() {
        if (!root.notifsOpen && !root.notifsActive) return;
        root.notifsOpen = false;
        notifsCloseTimer.restart();
    }

    function toggleSession() {
        if (root.sessionOpen) {
            closeSession();
        } else {
            closeWidgets();
            closeNotifications();
            closeQuickSettings();
            sessionCloseTimer.stop();
            root.sessionActive = true;
            root.sessionOpen = true;
            root.backdropActive = true;
        }
    }

    function closeSession() {
        if (!root.sessionOpen && !root.sessionActive) return;
        root.sessionOpen = false;
        sessionCloseTimer.restart();
    }

    function toggleQuickSettings() {
        if (root.quickSettingsOpen) {
            closeQuickSettings();
        } else {
            closeWidgets();
            closeNotifications();
            closeSession();
            quickSettingsCloseTimer.stop();
            if (quickSettingsLoader.status !== Loader.Ready) quickSettingsLoader.asynchronous = false;
            root.quickSettingsEverOpened = true;
            root.quickSettingsActive = true;
            root.quickSettingsOpen = true;
            root.backdropActive = true;
            hub.onQuickSettingsOpened();
        }
    }

    function closeQuickSettings() {
        if (!root.quickSettingsOpen && !root.quickSettingsActive) return;
        root.quickSettingsOpen = false;
        quickSettingsCloseTimer.restart();
    }

    function closeAllMenus() {
        closeWidgets();
        closeNotifications();
        closeSession();
        closeQuickSettings();
    }

    WidgetHub {
        id: widgetHub
        externalStreams: true
        widgetsOpen: root.widgetsOpen
        notifsOpen: root.notifsOpen
        quickSettingsOpen: root.quickSettingsOpen
    }

    Timer {
        id: drawerPrewarmTimer
        interval: 900
        running: true
        repeat: false
        onTriggered: {
            root.widgetsEverOpened = true;
            root.notifsEverOpened = true;
            root.quickSettingsEverOpened = true;
            root.drawersPrewarmed = true;
        }
    }

    Timer {
        id: widgetsCloseTimer
        interval: 220
        repeat: false
        onTriggered: {
            if (!root.widgetsOpen) {
                root.widgetsActive = false;
                if (!root.sessionActive && !root.notifsActive && !root.quickSettingsActive) root.backdropActive = false;
            }
        }
    }

    Timer {
        id: notifsCloseTimer
        interval: 220
        repeat: false
        onTriggered: {
            if (!root.notifsOpen) {
                root.notifsActive = false;
                if (!root.sessionActive && !root.widgetsActive && !root.quickSettingsActive) root.backdropActive = false;
            }
        }
    }

    Timer {
        id: sessionCloseTimer
        interval: 190
        repeat: false
        onTriggered: {
            if (!root.sessionOpen) {
                root.sessionActive = false;
                if (!root.widgetsActive && !root.notifsActive && !root.quickSettingsActive) root.backdropActive = false;
            }
        }
    }

    Timer {
        id: quickSettingsCloseTimer
        interval: 220
        repeat: false
        onTriggered: {
            if (!root.quickSettingsOpen) {
                root.quickSettingsActive = false;
                if (!root.widgetsActive && !root.notifsActive && !root.sessionActive) root.backdropActive = false;
            }
        }
    }

    // Single multiplexed D-Bus stream client (replaces 7 separate Go stream processes)
    Process {
        id: allStreamProc
        command: [root.qsGoBin, "stream-all"]
        running: true
        onRunningChanged: {
            if (!running) allStreamRestartTimer.restart();
        }
        stdout: SplitParser {
            onRead: line => {
                try {
                    const msg = JSON.parse((line || "").trim() || "{}");
                    const topic = msg.topic;
                    const d = msg.data;
                    if (!topic || d === undefined || d === null) return;

                    if (topic === "ui") {
                        const act = String(d).trim();
                        if (act === "toggle-quicksettings") root.toggleQuickSettings();
                        else if (act === "toggle-widgets") root.toggleWidgets();
                        else if (act === "toggle-notifications") root.toggleNotifications();
                        else if (act === "close-all") root.closeAllMenus();
                    } else if (topic === "workspaces") {
                        const list = Array.isArray(d.workspaces) ? d.workspaces : [];
                        const byNum = {};
                        for (let i = 0; i < list.length; i++) {
                            const n = parseInt(list[i].name, 10);
                            if (!isNaN(n)) byNum[n] = list[i];
                        }
                        const next = [];
                        for (let n = 1; n <= 6; n++) {
                            const ws = byNum[n];
                            next.push({
                                num: n,
                                focused: ws ? Boolean(ws.active) : false,
                                occupied: Boolean(ws),
                                urgent: ws ? Boolean(ws.urgent) : false
                            });
                        }
                        root.syncDesktopStates(next);
                    } else if (topic === "windows") {
                        const wins = Array.isArray(d.windows) ? d.windows : [];
                        let focusedWin = null;
                        for (let i = 0; i < wins.length; i++) {
                            if (wins[i].focused || (d.focused_id && wins[i].id === d.focused_id)) {
                                focusedWin = wins[i];
                                break;
                            }
                        }
                        root.swayFocusedTitle = (focusedWin && focusedWin.title && String(focusedWin.title).length > 0)
                            ? String(focusedWin.title)
                            : "Ready";
                    } else if (topic === "audio") {
                        if (d.volume_pct !== undefined) root.volumePct = Number(d.volume_pct) || 0;
                        if (d.muted !== undefined) root.muted = Boolean(d.muted);
                    } else if (topic === "sysdiag") {
                        if (d.cpu !== undefined) root.cpuPct = d.cpu;
                        if (d.gpu !== undefined) root.gpuPct = d.gpu;
                        if (d.mem_used !== undefined) root.memUsed = String(d.mem_used);
                        if (d.mem_total !== undefined) root.memTotal = String(d.mem_total);
                        if (d.mem_pct !== undefined) root.memPct = d.mem_pct;
                        if (d.bat_pct !== undefined) root.batPct = d.bat_pct;
                        if (d.bat_status !== undefined) root.batStatus = String(d.bat_status);
                        if (d.temp_c !== null && d.temp_c !== undefined) root.tempC = d.temp_c;
                        if (d.watts !== undefined) root.batWatts = String(d.watts);
                        if (d.wifi_ok !== undefined) root.wifiOk = Boolean(d.wifi_ok);
                        if (d.wifi_rate !== undefined) root.wifiRate = d.wifi_rate;
                    } else if (topic === "media") {
                        widgetHub.handleHubMessage(d);
                    } else if (topic === "bluetooth") {
                        widgetHub.applyBluetoothPayload(d);
                    }
                } catch (e) {}
            }
        }
    }

    Timer {
        id: allStreamRestartTimer
        interval: 1500
        repeat: false
        onTriggered: allStreamProc.running = true
    }

    Timer {
        interval: 1000
        running: true
        repeat: true
        onTriggered: {
            root.clockText = Qt.formatDateTime(new Date(), "ddd d MMM  HH:mm");
        }
    }

    // Top Status Bar (Wayland layer-shell replacement for Polybar)
    PanelWindow {
        id: topBarWindow
        anchors {
            left: true
            top: true
            right: true
        }
        margins {
            left: 12
            right: 12
            top: 10
        }
        implicitHeight: 54
        color: "transparent"
        WlrLayershell.namespace: "qs-bar"
        WlrLayershell.layer: WlrLayer.Top

        Rectangle {
            id: topBarBg
            anchors.fill: parent
            radius: 18
            color: Theme.colBase
            border.color: Theme.colSurface
            border.width: 2

            RowLayout {
                anchors.fill: parent
                anchors.leftMargin: 18
                anchors.rightMargin: 18
                spacing: 12

                Rectangle {
                    id: wmPill
                    radius: 12
                    color: Theme.colSurface
                    implicitHeight: 36
                    implicitWidth: wmRow.implicitWidth + 24
                    Row {
                        id: wmRow
                        anchors.centerIn: parent
                        spacing: 8
                        Text {
                            anchors.verticalCenter: parent.verticalCenter
                            text: "󰍙"
                            color: Theme.colBlue
                            font.family: Theme.uiFont
                            font.pixelSize: 18
                        }
                        Text {
                            anchors.verticalCenter: parent.verticalCenter
                            text: root.desktopWm === "swayfx" ? "SWAYFX" : "SWAY"
                            color: Theme.colText
                            font.family: Theme.uiFont
                            font.pixelSize: 15
                            font.bold: true
                        }
                    }
                }

                // Read-only Now Playing Pill (platform logo + live equalizer + track/artist)
                Rectangle {
                    id: mediaTopPill
                    readonly property bool hasTrack: root.hub.mediaAvailable && root.hub.mediaTitle.length > 0 && root.hub.mediaTitle !== "Nothing Playing"
                    readonly property color platColor: root.hub.mediaPlatformColor(root.hub.mediaPackage, root.hub.mediaApp)
                    visible: hasTrack
                    radius: 12
                    color: Theme.colSurface
                    border.color: root.hub.mediaPlaying ? platColor : Theme.colSurface1
                    border.width: 1
                    implicitHeight: 36
                    implicitWidth: Math.min(340, mediaTopRow.implicitWidth + 24)
                    clip: true

                    Behavior on border.color { ColorAnimation { duration: 180 } }

                    RowLayout {
                        id: mediaTopRow
                        anchors.fill: parent
                        anchors.leftMargin: 12
                        anchors.rightMargin: 12
                        spacing: 8

                        // Platform logo
                        Text {
                            Layout.alignment: Qt.AlignVCenter
                            text: root.hub.mediaPlatformIcon(root.hub.mediaPackage, root.hub.mediaApp)
                            color: mediaTopPill.platColor
                            font.family: Theme.uiFont
                            font.pixelSize: 17
                        }

                        // Static 3-bar equalizer (zero idle CPU cost; highlights when playing)
                        Row {
                            Layout.alignment: Qt.AlignVCenter
                            spacing: 2
                            height: 14

                            Rectangle {
                                anchors.bottom: parent.bottom
                                width: 3
                                height: root.hub.mediaPlaying ? 9 : 4
                                radius: 1.5
                                color: root.hub.mediaPlaying ? mediaTopPill.platColor : Theme.colSubtext
                                Behavior on height { NumberAnimation { duration: 180; easing.type: Easing.OutCubic } }
                            }
                            Rectangle {
                                anchors.bottom: parent.bottom
                                width: 3
                                height: root.hub.mediaPlaying ? 14 : 6
                                radius: 1.5
                                color: root.hub.mediaPlaying ? mediaTopPill.platColor : Theme.colSubtext
                                Behavior on height { NumberAnimation { duration: 180; easing.type: Easing.OutCubic } }
                            }
                            Rectangle {
                                anchors.bottom: parent.bottom
                                width: 3
                                height: root.hub.mediaPlaying ? 7 : 4
                                radius: 1.5
                                color: root.hub.mediaPlaying ? mediaTopPill.platColor : Theme.colSubtext
                                Behavior on height { NumberAnimation { duration: 180; easing.type: Easing.OutCubic } }
                            }
                        }

                        // Track title + optional artist
                        Text {
                            Layout.fillWidth: true
                            Layout.minimumWidth: 0
                            Layout.maximumWidth: 240
                            Layout.alignment: Qt.AlignVCenter
                            elide: Text.ElideRight
                            maximumLineCount: 1
                            text: root.hub.mediaTitle + (root.hub.mediaArtist.length > 0 && root.hub.mediaArtist !== "Checking MediaSession..." ? (" · " + root.hub.mediaArtist) : "")
                            color: root.hub.mediaPlaying ? Theme.colText : Theme.colSubtext
                            font.family: Theme.uiFont
                            font.pixelSize: 14
                            font.bold: root.hub.mediaPlaying
                        }

                        // Subtle paused glyph when paused
                        Text {
                            visible: !root.hub.mediaPlaying
                            Layout.alignment: Qt.AlignVCenter
                            text: "󰏤"
                            color: Theme.colSubtext
                            font.family: Theme.uiFont
                            font.pixelSize: 13
                        }
                    }
                }

                Text {
                    Layout.fillWidth: true
                    Layout.maximumWidth: Math.max(60, topBarBg.width / 2 - wmPill.width - (mediaTopPill.visible ? mediaTopPill.width + 12 : 0) - clockPill.width / 2 - 48)
                    elide: Text.ElideRight
                    text: root.focusedTitle
                    color: root.focusedTitle === "Ready" ? Theme.colSubtext : Theme.colText
                    font.family: Theme.uiFont
                    font.pixelSize: 15
                }

                Item { Layout.fillWidth: true }

                Row {
                    spacing: 8

                    // CPU %
                    Rectangle {
                        radius: 12
                        color: Theme.colSurface
                        implicitHeight: 36
                        implicitWidth: cpuRow.implicitWidth + 22
                        Row {
                            id: cpuRow
                            anchors.centerIn: parent
                            spacing: 7
                            Text {
                                anchors.verticalCenter: parent.verticalCenter
                                text: ""
                                color: root.cpuPct >= 80 ? Theme.colRed : (root.cpuPct >= 50 ? Theme.colPeach : Theme.colTeal)
                                font.family: Theme.uiFont
                                font.pixelSize: 16
                            }
                            Text {
                                anchors.verticalCenter: parent.verticalCenter
                                text: root.cpuPct + "%"
                                color: Theme.colText
                                font.family: Theme.uiFont
                                font.pixelSize: 15
                                font.bold: true
                            }
                        }
                    }

                    // GPU % (Mali utilization via root sysfs)
                    Rectangle {
                        visible: root.gpuPct >= 0
                        radius: 12
                        color: Theme.colSurface
                        implicitHeight: 36
                        implicitWidth: gpuRow.implicitWidth + 22
                        Row {
                            id: gpuRow
                            anchors.centerIn: parent
                            spacing: 7
                            Text {
                                anchors.verticalCenter: parent.verticalCenter
                                text: "󰢮"
                                color: root.gpuPct >= 80 ? Theme.colRed : (root.gpuPct >= 50 ? Theme.colPeach : Theme.colBlue)
                                font.family: Theme.uiFont
                                font.pixelSize: 16
                            }
                            Text {
                                anchors.verticalCenter: parent.verticalCenter
                                text: root.gpuPct + "%"
                                color: Theme.colText
                                font.family: Theme.uiFont
                                font.pixelSize: 15
                                font.bold: true
                            }
                        }
                    }

                    // RAM
                    Rectangle {
                        radius: 12
                        color: Theme.colSurface
                        implicitHeight: 36
                        implicitWidth: memRow.implicitWidth + 22
                        Row {
                            id: memRow
                            anchors.centerIn: parent
                            spacing: 7
                            Text {
                                anchors.verticalCenter: parent.verticalCenter
                                text: "󰍛"
                                color: root.memPct >= 85 ? Theme.colRed : Theme.colMauve
                                font.family: Theme.uiFont
                                font.pixelSize: 16
                            }
                            Text {
                                anchors.verticalCenter: parent.verticalCenter
                                text: root.memUsed + "/" + root.memTotal + "G (" + root.memPct + "%)"
                                color: Theme.colText
                                font.family: Theme.uiFont
                                font.pixelSize: 15
                                font.bold: true
                            }
                        }
                    }

                    // Battery Temperature
                    Rectangle {
                        visible: root.tempC >= 0
                        radius: 12
                        color: Theme.colSurface
                        implicitHeight: 36
                        implicitWidth: tempRow.implicitWidth + 22
                        Row {
                            id: tempRow
                            anchors.centerIn: parent
                            spacing: 6
                            Text {
                                anchors.verticalCenter: parent.verticalCenter
                                text: "󰔏"
                                color: root.tempC >= 43 ? Theme.colRed : (root.tempC >= 38 ? Theme.colPeach : Theme.colTeal)
                                font.family: Theme.uiFont
                                font.pixelSize: 16
                            }
                            Text {
                                anchors.verticalCenter: parent.verticalCenter
                                text: root.tempC.toFixed(1) + "°C"
                                color: Theme.colText
                                font.family: Theme.uiFont
                                font.pixelSize: 15
                                font.bold: true
                            }
                        }
                    }

                    // Wi-Fi
                    Rectangle {
                        radius: 12
                        color: Theme.colSurface
                        implicitHeight: 36
                        implicitWidth: wifiRow.implicitWidth + 22
                        Row {
                            id: wifiRow
                            anchors.centerIn: parent
                            spacing: 7
                            Text {
                                anchors.verticalCenter: parent.verticalCenter
                                text: root.wifiOk ? "󰖩" : "󰖪"
                                color: root.wifiOk ? Theme.colBlue : Theme.colSubtext
                                font.family: Theme.uiFont
                                font.pixelSize: 16
                            }
                            Text {
                                anchors.verticalCenter: parent.verticalCenter
                                text: root.wifiOk ? (root.wifiRate > 0 ? root.wifiRate + "M" : "Wi-Fi") : "Off"
                                color: root.wifiOk ? Theme.colText : Theme.colSubtext
                                font.family: Theme.uiFont
                                font.pixelSize: 15
                                font.bold: true
                            }
                        }
                    }

                    // Volume
                    Rectangle {
                        radius: 12
                        color: Theme.colSurface
                        implicitHeight: 36
                        implicitWidth: volRow.implicitWidth + 22
                        Row {
                            id: volRow
                            anchors.centerIn: parent
                            spacing: 7
                            Text {
                                anchors.verticalCenter: parent.verticalCenter
                                text: root.muted ? "󰝟" : "󰕾"
                                color: root.muted ? Theme.colRed : Theme.colGreen
                                font.family: Theme.uiFont
                                font.pixelSize: 16
                            }
                            Text {
                                anchors.verticalCenter: parent.verticalCenter
                                text: root.muted ? "MUTE" : (root.volumePct + "%")
                                color: Theme.colText
                                font.family: Theme.uiFont
                                font.pixelSize: 15
                                font.bold: true
                            }
                        }
                    }

                    // Battery % + Power Draw
                    Rectangle {
                        radius: 12
                        color: Theme.colSurface
                        implicitHeight: 36
                        implicitWidth: batRow.implicitWidth + 22
                        Row {
                            id: batRow
                            anchors.centerIn: parent
                            spacing: 7
                            Text {
                                anchors.verticalCenter: parent.verticalCenter
                                text: root.batStatus === "CHARGING" ? "" : (root.batPct >= 85 ? "" : (root.batPct >= 60 ? "" : (root.batPct >= 35 ? "" : (root.batPct >= 15 ? "" : ""))))
                                color: root.batStatus === "CHARGING" || root.batPct >= 85 ? Theme.colGreen : (root.batPct >= 35 ? Theme.colText : (root.batPct >= 15 ? Theme.colPeach : Theme.colRed))
                                font.family: Theme.uiFont
                                font.pixelSize: 16
                            }
                            Text {
                                anchors.verticalCenter: parent.verticalCenter
                                text: root.batPct >= 0 ? (root.batPct + "%" + (root.batWatts.length > 0 ? " " + root.batWatts : "")) : "BAT --"
                                color: Theme.colText
                                font.family: Theme.uiFont
                                font.pixelSize: 15
                                font.bold: true
                            }
                        }
                    }
                }
            }

            Rectangle {
                id: clockPill
                anchors.centerIn: parent
                radius: 12
                color: Theme.colSurface
                height: 36
                width: clockRow.implicitWidth + 24
                Row {
                    id: clockRow
                    anchors.centerIn: parent
                    spacing: 8
                    Text {
                        anchors.verticalCenter: parent.verticalCenter
                        text: ""
                        color: Theme.colBlue
                        font.family: Theme.uiFont
                        font.pixelSize: 16
                    }
                    Text {
                        anchors.verticalCenter: parent.verticalCenter
                        text: root.clockText
                        color: Theme.colBlue
                        font.family: Theme.uiFont
                        font.pixelSize: 16
                        font.bold: true
                    }
                }
            }

            MouseArea {
                anchors.fill: parent
                z: 10
                enabled: root.widgetsOpen || root.notifsOpen || root.sessionOpen || root.quickSettingsOpen
                onClicked: root.closeAllMenus()
            }
        }
    }

    // Left Touch Dock
    PanelWindow {
        id: dockWindow
        anchors {
            left: true
            top: true
            bottom: true
        }
        margins {
            left: 0
            top: 12
            bottom: 12
        }
        implicitWidth: 128
        color: "transparent"
        WlrLayershell.namespace: "qs-dock"
        WlrLayershell.layer: WlrLayer.Top

        readonly property bool compactDock: height > 0 && height < 1200

        Rectangle {
            id: barBg
            anchors.fill: parent
            anchors.leftMargin: 12
            radius: 24
            color: Theme.colBase
            border.color: Theme.colSurface
            border.width: 2

            ColumnLayout {
                anchors.fill: parent
                anchors.topMargin: dockWindow.compactDock ? 8 : 14
                anchors.bottomMargin: dockWindow.compactDock ? 8 : 14
                spacing: dockWindow.compactDock ? 4 : 8

                // Top: Touch Launchers
                Column {
                    Layout.alignment: Qt.AlignHCenter
                    spacing: dockWindow.compactDock ? 6 : 12

                    DockButton {
                        iconText: "󰀻"
                        iconColor: Theme.colBlue
                        iconSize: dockWindow.compactDock ? 26 : 34
                        buttonHeight: dockWindow.compactDock ? 44 : 66
                        onClicked: {
                            root.closeAllMenus();
                            root.runCmd(["rofi", "-show", "drun"]);
                        }
                    }
                    DockButton {
                        iconText: ""
                        iconColor: Theme.colTeal
                        iconSize: dockWindow.compactDock ? 24 : 30
                        buttonHeight: dockWindow.compactDock ? 44 : 66
                        onClicked: {
                            root.closeAllMenus();
                            root.runCmd(["sh", "-c", "if command -v foot >/dev/null 2>&1; then exec foot; elif command -v xfce4-terminal >/dev/null 2>&1; then exec xfce4-terminal; else exec alacritty; fi"]);
                        }
                    }
                    DockButton {
                        iconText: ""
                        iconColor: Theme.colMauve
                        iconSize: dockWindow.compactDock ? 24 : 30
                        buttonHeight: dockWindow.compactDock ? 44 : 66
                        onClicked: {
                            root.closeAllMenus();
                            root.runCmd(["rofi", "-show", "window"]);
                        }
                    }
                }

                Rectangle {
                    Layout.alignment: Qt.AlignHCenter
                    width: 60
                    height: 2
                    radius: 1
                    color: Theme.colSurface1
                }

                // Middle: Workspaces (1-6) + Layout Toggle
                Column {
                    Layout.alignment: Qt.AlignHCenter
                    spacing: dockWindow.compactDock ? 5 : 12

                    Repeater {
                        model: desktopModel
                        delegate: Rectangle {
                            required property int num
                            required property bool focused
                            required property bool occupied
                            required property bool urgent
                            width: 92
                            height: dockWindow.compactDock ? 36 : 58
                            radius: 18
                            color: focused
                                ? Theme.colBlue
                                : (urgent
                                    ? Theme.colRed
                                    : (occupied ? Theme.colSurface : "transparent"))
                            border.color: (!focused && occupied) ? Theme.colSurface1 : "transparent"
                            border.width: 1

                            Behavior on color { ColorAnimation { duration: 80 } }

                            Row {
                                anchors.centerIn: parent
                                spacing: 6
                                Text {
                                    text: String(num)
                                    color: (focused || urgent) ? Theme.colDark : (occupied ? Theme.colText : Theme.colSubtext)
                                    font.family: Theme.uiFont
                                    font.pixelSize: dockWindow.compactDock ? 18 : 24
                                    font.bold: focused || occupied
                                }
                                Rectangle {
                                    visible: occupied && !focused
                                    anchors.verticalCenter: parent.verticalCenter
                                    width: 8
                                    height: 8
                                    radius: 4
                                    color: Theme.colBlue
                                }
                            }

                            MouseArea {
                                id: wsArea
                                anchors.fill: parent
                                anchors.leftMargin: -16
                                anchors.rightMargin: -12
                                anchors.topMargin: -4
                                anchors.bottomMargin: -4
                                onClicked: root.runCmd(["swaymsg", "workspace", "number", String(num)])
                            }
                        }
                    }

                    DockButton {
                        buttonHeight: dockWindow.compactDock ? 42 : 56
                        iconText: "󰕳"
                        subText: dockWindow.compactDock ? "" : "LAY"
                        iconColor: Theme.colSubtext
                        iconSize: dockWindow.compactDock ? 20 : 24
                        onClicked: root.runCmd(["swaymsg", "layout", "toggle", "tabbed", "split"])
                    }
                }

                // Empty Dock Spacer -> 1-touch Quick Settings, 2-touch/hold Notifications
                Item {
                    Layout.fillWidth: true
                    Layout.fillHeight: true
                    Layout.minimumHeight: dockWindow.compactDock ? 38 : 68

                    Column {
                        anchors.centerIn: parent
                        spacing: 6
                        Text {
                            anchors.horizontalCenter: parent.horizontalCenter
                            text: (root.quickSettingsOpen || root.widgetsOpen) ? "󰅁" : "󰅂"
                            color: root.quickSettingsOpen ? Theme.colBlue : (root.widgetsOpen ? Theme.colTeal : Theme.colSubtext)
                            font.family: Theme.uiFont
                            font.pixelSize: 22
                            Behavior on color { ColorAnimation { duration: 120 } }
                        }
                        Rectangle {
                            anchors.horizontalCenter: parent.horizontalCenter
                            width: 6
                            height: dockWindow.compactDock ? 18 : 38
                            radius: 3
                            color: root.quickSettingsOpen ? Theme.colBlue : (root.widgetsOpen ? Theme.colTeal : (root.notifsOpen ? Theme.colMauve : Theme.colSurface1))
                            Behavior on color { ColorAnimation { duration: 120 } }
                        }
                        Text {
                            anchors.horizontalCenter: parent.horizontalCenter
                            text: root.notifsOpen ? "󰄽" : "󰄾"
                            color: root.notifsOpen ? Theme.colMauve : Theme.colSubtext
                            font.family: Theme.uiFont
                            font.pixelSize: 20
                            Behavior on color { ColorAnimation { duration: 120 } }
                        }
                    }

                    MultiPointTouchArea {
                        id: drawerToggleArea
                        anchors.fill: parent
                        property bool _twoTouched: false
                        property bool _held: false
                        touchPoints: [ TouchPoint { id: tp1 }, TouchPoint { id: tp2 } ]
                        Timer {
                            id: drawerHoldTimer
                            interval: 380
                            repeat: false
                            onTriggered: {
                                if (tp1.pressed && !tp2.pressed && !drawerToggleArea._twoTouched) {
                                    drawerToggleArea._held = true;
                                    root.toggleNotifications();
                                }
                            }
                        }
                        onPressed: {
                            if (tp1.pressed && tp2.pressed) {
                                drawerHoldTimer.stop();
                                if (!_held) _twoTouched = true;
                            } else if (tp1.pressed && !_twoTouched && !_held) {
                                drawerHoldTimer.restart();
                            }
                        }
                        onReleased: {
                            if (!tp1.pressed && !tp2.pressed) {
                                drawerHoldTimer.stop();
                                if (_twoTouched) {
                                    _twoTouched = false;
                                    _held = false;
                                    root.toggleNotifications();
                                } else if (_held) {
                                    _held = false;
                                } else {
                                    root.toggleQuickSettings();
                                }
                            }
                        }
                        onCanceled: {
                            drawerHoldTimer.stop();
                            _twoTouched = false;
                            _held = false;
                        }
                    }
                }

                Rectangle {
                    Layout.alignment: Qt.AlignHCenter
                    width: 60
                    height: 2
                    radius: 1
                    color: Theme.colSurface1
                }

                // Bottom: Window Controls + Volume + Session Power
                Column {
                    Layout.alignment: Qt.AlignHCenter
                    spacing: dockWindow.compactDock ? 5 : 10

                    DockButton {
                        buttonHeight: dockWindow.compactDock ? 36 : 56
                        iconText: ""
                        iconColor: Theme.colText
                        iconSize: dockWindow.compactDock ? 20 : 26
                        onClicked: root.runCmd(["swaymsg", "floating", "toggle"])
                    }
                    DockButton {
                        buttonHeight: dockWindow.compactDock ? 36 : 56
                        iconText: ""
                        iconColor: Theme.colText
                        iconSize: dockWindow.compactDock ? 20 : 26
                        onClicked: root.runCmd(["swaymsg", "fullscreen", "toggle"])
                    }
                    DockButton {
                        buttonHeight: dockWindow.compactDock ? 36 : 56
                        iconText: ""
                        iconColor: Theme.colRed
                        iconSize: dockWindow.compactDock ? 22 : 28
                        onClicked: root.runCmd(["swaymsg", "kill"])
                    }

                    Rectangle {
                        anchors.horizontalCenter: parent.horizontalCenter
                        width: 60
                        height: 2
                        radius: 1
                        color: Theme.colSurface1
                    }

                    DockButton {
                        buttonHeight: dockWindow.compactDock ? 34 : 50
                        iconText: "󰐕"
                        iconColor: Theme.colText
                        iconSize: dockWindow.compactDock ? 20 : 26
                        onClicked: root.runCmd([root.qsGoBin, "audio", "adjust", "5"])
                    }
                    DockButton {
                        buttonHeight: dockWindow.compactDock ? 46 : 66
                        iconText: root.muted ? "󰝟" : "󰕾"
                        subText: root.muted ? "MUTE" : (root.volumePct + "%")
                        iconColor: root.muted ? Theme.colRed : Theme.colGreen
                        iconSize: dockWindow.compactDock ? 20 : 24
                        onClicked: root.runCmd([root.qsGoBin, "audio", "mute"])
                    }
                    DockButton {
                        buttonHeight: dockWindow.compactDock ? 34 : 50
                        iconText: "󰍴"
                        iconColor: Theme.colText
                        iconSize: dockWindow.compactDock ? 20 : 26
                        onClicked: root.runCmd([root.qsGoBin, "audio", "adjust", "-5"])
                    }

                    DockButton {
                        id: sessionBtn
                        buttonHeight: dockWindow.compactDock ? 42 : 62
                        iconText: ""
                        iconColor: root.sessionOpen ? Theme.colDark : Theme.colRed
                        baseColor: root.sessionOpen ? Theme.colRed : Theme.colSurface
                        iconSize: dockWindow.compactDock ? 22 : 28
                        onClicked: root.toggleSession()
                    }
                }
            }
        }
    }

    // Native Wayland Outside-Click / Escape Dismiss Backdrop (persistent masked surface after warm-up)
    PanelWindow {
        id: dismissBackdrop
        anchors {
            left: true
            right: true
            top: true
            bottom: true
        }
        margins {
            left: 140
            top: 76
        }
        visible: root.drawersPrewarmed || root.backdropActive
        color: "transparent"
        exclusionMode: ExclusionMode.Ignore
        WlrLayershell.namespace: "qs-backdrop"
        WlrLayershell.layer: WlrLayer.Top
        WlrLayershell.keyboardFocus: (root.widgetsOpen || root.notifsOpen || root.sessionOpen || root.quickSettingsOpen) ? WlrKeyboardFocus.OnDemand : WlrKeyboardFocus.None
        mask: Region { item: root.backdropActive ? backdropHit : backdropEmpty }

        Item { id: backdropEmpty; width: 0; height: 0 }
        Item {
            id: backdropHit
            x: (root.widgetsActive || root.notifsActive || root.quickSettingsActive) ? 844 : 0
            y: 0
            width: Math.max(0, dismissBackdrop.width - x)
            height: dismissBackdrop.height
            MouseArea {
                anchors.fill: parent
                onClicked: root.closeAllMenus()
            }
        }
        Shortcut {
            sequence: "Escape"
            onActivated: root.closeAllMenus()
        }
    }

    // Large Readable Widget Drawer (Overlay layer matching dock height)
    PanelWindow {
        id: widgetsPopup
        anchors {
            left: true
            top: true
            bottom: true
        }
        margins {
            left: 140
            top: 76
            bottom: 12
        }
        implicitWidth: 844
        visible: (root.drawersPrewarmed && widgetsLoader.status === Loader.Ready) || root.widgetsActive
        color: "transparent"
        exclusionMode: ExclusionMode.Ignore
        WlrLayershell.namespace: "qs-drawer"
        WlrLayershell.layer: WlrLayer.Overlay
        mask: Region { item: root.widgetsActive ? widgetsHit : widgetsEmpty }

        Item { id: widgetsEmpty; width: 0; height: 0 }
        Item { id: widgetsHit; anchors.fill: parent }

        Loader {
            id: widgetsLoader
            anchors.fill: parent
            active: root.widgetsEverOpened
            asynchronous: true
            sourceComponent: Component {
                WidgetsDrawerContent {
                    hub: root.hub
                    open: root.widgetsOpen
                    onCloseRequested: root.closeWidgets()
                }
            }
        }
    }

    // Android Notifications Drawer (Same size as Widget Hub)
    PanelWindow {
        id: notifsPopup
        anchors {
            left: true
            top: true
            bottom: true
        }
        margins {
            left: 140
            top: 76
            bottom: 12
        }
        implicitWidth: 844
        visible: (root.drawersPrewarmed && notifsLoader.status === Loader.Ready) || root.notifsActive
        color: "transparent"
        exclusionMode: ExclusionMode.Ignore
        WlrLayershell.namespace: "qs-drawer"
        WlrLayershell.layer: WlrLayer.Overlay
        mask: Region { item: root.notifsActive ? notifsHit : notifsEmpty }

        Item { id: notifsEmpty; width: 0; height: 0 }
        Item { id: notifsHit; anchors.fill: parent }

        Loader {
            id: notifsLoader
            anchors.fill: parent
            active: root.notifsEverOpened
            asynchronous: true
            sourceComponent: Component {
                NotificationsDrawerContent {
                    hub: root.hub
                    open: root.notifsOpen
                    onCloseRequested: root.closeNotifications()
                }
            }
        }
    }

    // Quick Settings Drawer (keyboard-toggled, Samsung One UI–inspired, same size as other drawers)
    PanelWindow {
        id: quickSettingsPopup
        anchors {
            left: true
            top: true
            bottom: true
        }
        margins {
            left: 140
            top: 76
            bottom: 12
        }
        implicitWidth: 844
        visible: (root.drawersPrewarmed && quickSettingsLoader.status === Loader.Ready) || root.quickSettingsActive
        color: "transparent"
        exclusionMode: ExclusionMode.Ignore
        WlrLayershell.namespace: "qs-drawer"
        WlrLayershell.layer: WlrLayer.Overlay
        mask: Region { item: root.quickSettingsActive ? quickSettingsHit : quickSettingsEmpty }

        Item { id: quickSettingsEmpty; width: 0; height: 0 }
        Item { id: quickSettingsHit; anchors.fill: parent }

        Loader {
            id: quickSettingsLoader
            anchors.fill: parent
            active: root.quickSettingsEverOpened
            asynchronous: true
            sourceComponent: Component {
                QuickSettingsDrawerContent {
                    hub: root.hub
                    open: root.quickSettingsOpen
                    volumePct: root.volumePct
                    muted: root.muted
                    batPct: root.batPct
                    batStatus: root.batStatus
                    tempC: root.tempC
                    batWatts: root.batWatts
                    clockText: root.clockText
                    onCloseRequested: root.closeQuickSettings()
                    onOpenWidgetsRequested: root.toggleWidgets()
                    onOpenNotifsRequested: root.toggleNotifications()
                    onSetVolumeRequested: pct => root.runCmd([root.qsGoBin, "audio", "set", String(pct)])
                    onToggleMuteRequested: root.runCmd([root.qsGoBin, "audio", "mute"])
                    onActionRequested: cmd => root.runCmd(cmd)
                }
            }
        }
    }

    // Raised Session Menu (Bottom-left overlay)
    PanelWindow {
        id: sessionPopup
        anchors {
            left: true
            bottom: true
        }
        margins {
            left: 140
            bottom: 12
        }
        implicitWidth: 330
        implicitHeight: 330
        visible: root.sessionActive
        color: "transparent"
        exclusionMode: ExclusionMode.Ignore
        WlrLayershell.namespace: "qs-dock"
        WlrLayershell.layer: WlrLayer.Overlay

        SessionMenuContent {
            open: root.sessionOpen
            items: [
                { label: "Reload Shell", icon: "", color: Theme.colBlue, cmd: ["sh", "-c", "$HOME/.config/quickshell/launch-wayland.sh &"] },
                { label: "Reload WM", icon: "", color: Theme.colTeal, cmd: ["swaymsg", "reload"] },
                { label: "Quit Wayland", icon: "", color: Theme.colRed, cmd: ["sh", "-c", "nohup \"$HOME/.config/quickshell/quit-wayland.sh\" >/dev/null 2>&1 &"] }
            ]
            onCloseRequested: root.closeSession()
            onActionTriggered: cmd => {
                root.closeSession();
                root.runCmd(cmd);
            }
        }
    }
}
