import QtQuick
import QtQuick.Layouts

Item {
    id: qsRoot
    required property var hub
    property bool open: false
    property int volumePct: 50
    property bool muted: false
    property int batPct: -1
    property string batStatus: "UNKNOWN"
    property real tempC: -1
    property string batWatts: ""
    property string clockText: ""

    // Bluetooth node mode: false = Normal (compact hero pill), true = Expanded (device list & controls)
    property bool btExpanded: true

    signal closeRequested()
    signal openWidgetsRequested()
    signal openNotifsRequested()
    signal setVolumeRequested(int pct)
    signal toggleMuteRequested()
    signal actionRequested(var cmd)

    property int _pendingVol: -1
    property int _lastSentVol: -1

    anchors.fill: parent
    clip: true

    onOpenChanged: {
        if (!open) {
            qsBg.swipeX = 0;
        }
    }

    Timer {
        id: volApplyTimer
        interval: 120
        repeat: false
        onTriggered: {
            if (qsRoot._pendingVol >= 0 && qsRoot._pendingVol !== qsRoot._lastSentVol) {
                qsRoot._lastSentVol = qsRoot._pendingVol;
                volHoldTimer.restart();
                qsRoot.setVolumeRequested(qsRoot._pendingVol);
            }
        }
    }

    Timer {
        id: volHoldTimer
        interval: 800
        repeat: false
        onTriggered: {
            if (!volDragArea.pressed && !volApplyTimer.running) {
                qsRoot._pendingVol = -1;
                qsRoot._lastSentVol = -1;
            }
        }
    }

    function queueVolume(pct) {
        const clamped = Math.max(0, Math.min(100, Math.round(pct)));
        qsRoot._pendingVol = clamped;
        volHoldTimer.restart();
        volApplyTimer.restart();
    }

    function flushVolumeNow() {
        volApplyTimer.stop();
        if (qsRoot._pendingVol >= 0 && qsRoot._pendingVol !== qsRoot._lastSentVol) {
            qsRoot._lastSentVol = qsRoot._pendingVol;
            volHoldTimer.restart();
            qsRoot.setVolumeRequested(qsRoot._pendingVol);
        } else if (qsRoot._pendingVol >= 0) {
            volHoldTimer.restart();
        }
    }

    function formatDeviceMeta(dev) {
        if (!dev) return "";
        const parts = [];
        if (dev.transport && String(dev.transport).length > 0) {
            parts.push(String(dev.transport));
        }
        if (Array.isArray(dev.profiles) && dev.profiles.length > 0) {
            parts.push(dev.profiles.join(" · "));
        } else if (dev.kind && String(dev.kind).length > 0 && String(dev.kind) !== "other") {
            const k = String(dev.kind);
            parts.push(k.charAt(0).toUpperCase() + k.slice(1));
        }
        return parts.join(" · ");
    }

    function btBatteryColor(pct) {
        if (pct >= 60) return Theme.colGreen;
        if (pct >= 25) return Theme.colPeach;
        return Theme.colRed;
    }

    Rectangle {
        id: qsBg
        property real swipeX: 0
        width: parent.width
        height: parent.height
        x: (qsRoot.open ? 0 : -parent.width) + swipeX
        radius: 24
        color: Theme.colPopupBase
        border.color: Theme.colSurface1
        border.width: 2
        layer.enabled: qsSlideAnim.running || qsDrag.active

        Behavior on x {
            enabled: !qsDrag.active
            NumberAnimation { id: qsSlideAnim; duration: 200; easing.type: Easing.OutQuint }
        }

        DragHandler {
            id: qsDrag
            target: null
            xAxis.enabled: true
            yAxis.enabled: false

            function itemContainsPress(item) {
                if (!item || !item.visible) return false;
                const pt = item.mapFromItem(qsBg, centroid.pressPosition.x, centroid.pressPosition.y);
                return pt.x >= 0 && pt.x <= item.width && pt.y >= 0 && pt.y <= item.height;
            }

            function startsOnSlider() {
                return itemContainsPress(brightnessSliderTrack) || itemContainsPress(volumeSliderTrack);
            }

            onTranslationChanged: {
                if (qsRoot.open && !startsOnSlider()) {
                    qsBg.swipeX = Math.min(0, translation.x);
                } else {
                    qsBg.swipeX = 0;
                }
            }

            onActiveChanged: {
                if (!active && qsRoot.open) {
                    if (!startsOnSlider() && qsBg.swipeX < -110) {
                        qsBg.swipeX = 0;
                        qsRoot.closeRequested();
                    } else {
                        qsBg.swipeX = 0;
                    }
                }
            }
        }

        Flickable {
            id: qsFlick
            anchors.fill: parent
            anchors.margins: 26
            contentWidth: width
            contentHeight: qsCol.implicitHeight
            clip: true
            boundsBehavior: Flickable.StopAtBounds
            interactive: contentHeight > height

            ColumnLayout {
                id: qsCol
                width: parent.width
                spacing: 18

                // 1. Header Row (Title + Live Status Chip + Collapse)
                RowLayout {
                    Layout.fillWidth: true
                    spacing: 12

                    Row {
                        spacing: 14
                        Layout.fillWidth: true
                        Text {
                            anchors.verticalCenter: parent.verticalCenter
                            text: "󰒓"
                            color: Theme.colBlue
                            font.family: Theme.uiFont
                            font.pixelSize: 34
                        }
                        Text {
                            anchors.verticalCenter: parent.verticalCenter
                            text: "Quick Settings"
                            color: Theme.colText
                            font.family: Theme.uiFont
                            font.pixelSize: 30
                            font.bold: true
                        }
                    }

                    // Compact Clock & Battery Chip
                    Rectangle {
                        implicitWidth: statusChipRow.implicitWidth + 28
                        implicitHeight: 52
                        radius: 18
                        color: Theme.colSurface
                        border.color: Theme.colSurface1
                        border.width: 1

                        Row {
                            id: statusChipRow
                            anchors.centerIn: parent
                            spacing: 12

                            Text {
                                anchors.verticalCenter: parent.verticalCenter
                                visible: qsRoot.clockText.length > 0
                                text: qsRoot.clockText
                                color: Theme.colBlue
                                font.family: Theme.uiFont
                                font.pixelSize: 16
                                font.bold: true
                            }

                            Rectangle {
                                visible: qsRoot.clockText.length > 0 && qsRoot.batPct >= 0
                                anchors.verticalCenter: parent.verticalCenter
                                width: 1
                                height: 20
                                color: Theme.colSurface1
                            }

                            Row {
                                visible: qsRoot.batPct >= 0
                                anchors.verticalCenter: parent.verticalCenter
                                spacing: 6
                                Text {
                                    anchors.verticalCenter: parent.verticalCenter
                                    text: qsRoot.batStatus === "CHARGING" ? "" : (qsRoot.batPct >= 85 ? "" : (qsRoot.batPct >= 60 ? "" : (qsRoot.batPct >= 35 ? "" : (qsRoot.batPct >= 15 ? "" : ""))))
                                    color: qsRoot.batStatus === "CHARGING" || qsRoot.batPct >= 85 ? Theme.colGreen : (qsRoot.batPct >= 35 ? Theme.colText : (qsRoot.batPct >= 15 ? Theme.colPeach : Theme.colRed))
                                    font.family: Theme.uiFont
                                    font.pixelSize: 18
                                }
                                Text {
                                    anchors.verticalCenter: parent.verticalCenter
                                    text: qsRoot.batPct + "%" + (qsRoot.tempC >= 0 ? (" · " + qsRoot.tempC.toFixed(0) + "°C") : "")
                                    color: Theme.colText
                                    font.family: Theme.uiFont
                                    font.pixelSize: 16
                                    font.bold: true
                                }
                            }
                        }
                    }

                    CollapseButton {
                        implicitHeight: 52
                        onClicked: qsRoot.closeRequested()
                    }
                }

                // 2. Hero 2-Column Connectivity Pills (Wi-Fi & Bluetooth — dark surface + colorful active border)
                RowLayout {
                    Layout.fillWidth: true
                    spacing: 16

                    // Wi-Fi Hero Pill
                    Rectangle {
                        id: wifiHeroTile
                        Layout.fillWidth: true
                        Layout.preferredWidth: 1
                        implicitHeight: 118
                        radius: 24
                        readonly property bool isActive: qsRoot.hub.wifiEnabled
                        color: wifiHeroArea.pressed ? Theme.colBlue : Theme.colSurface
                        border.color: isActive ? Theme.colBlue : Theme.colSurface1
                        border.width: isActive ? 2 : 1
                        scale: wifiHeroArea.pressed ? 0.97 : 1.0

                        Behavior on color { ColorAnimation { duration: 100 } }
                        Behavior on border.color { ColorAnimation { duration: 140 } }
                        Behavior on scale { NumberAnimation { duration: 110; easing.type: Easing.OutCubic } }

                        MouseArea {
                            id: wifiHeroArea
                            anchors.fill: parent
                            anchors.rightMargin: 76
                            onClicked: qsRoot.hub.toggleWifi()
                        }

                        RowLayout {
                            anchors.fill: parent
                            anchors.leftMargin: 20
                            anchors.rightMargin: 16
                            spacing: 16

                            Rectangle {
                                implicitWidth: 64
                                implicitHeight: 64
                                radius: 32
                                color: wifiHeroArea.pressed ? Qt.rgba(0, 0, 0, 0.16) : Theme.colPopupBase
                                border.color: wifiHeroArea.pressed ? Theme.colDark : (wifiHeroTile.isActive ? Theme.colBlue : Theme.colSurface1)
                                border.width: wifiHeroTile.isActive ? 2 : 1
                                Text {
                                    anchors.centerIn: parent
                                    text: wifiHeroTile.isActive ? "󰖩" : "󰖪"
                                    color: wifiHeroArea.pressed ? Theme.colDark : (wifiHeroTile.isActive ? Theme.colBlue : Theme.colSubtext)
                                    font.family: Theme.uiFont
                                    font.pixelSize: 30
                                }
                            }

                            Column {
                                Layout.fillWidth: true
                                spacing: 4
                                Text {
                                    width: parent.width
                                    elide: Text.ElideRight
                                    text: "Wi-Fi"
                                    color: wifiHeroArea.pressed ? Theme.colDark : Theme.colText
                                    font.family: Theme.uiFont
                                    font.pixelSize: 22
                                    font.bold: true
                                }
                                Text {
                                    width: parent.width
                                    elide: Text.ElideRight
                                    text: qsRoot.hub.wifiOk
                                        ? (qsRoot.hub.wifiSsid.length > 0 ? qsRoot.hub.wifiSsid : "Connected")
                                        : (qsRoot.hub.wifiEnabled ? "On" : "Off")
                                    color: wifiHeroArea.pressed ? Theme.colDark : (qsRoot.hub.wifiOk ? Theme.colBlue : Theme.colSubtext)
                                    font.family: Theme.uiFont
                                    font.pixelSize: 16
                                    font.bold: qsRoot.hub.wifiOk
                                }
                            }

                            Rectangle {
                                implicitWidth: 60
                                implicitHeight: 60
                                radius: 18
                                color: wifiGearArea.pressed ? Theme.colBlue : Theme.colPopupBase
                                border.color: wifiGearArea.pressed ? Theme.colBlue : Theme.colSurface1
                                border.width: 1
                                scale: wifiGearArea.pressed ? 0.90 : 1.0
                                Behavior on color { ColorAnimation { duration: 100 } }
                                Behavior on scale { NumberAnimation { duration: 110; easing.type: Easing.OutCubic } }
                                Text {
                                    anchors.centerIn: parent
                                    text: "󰒓"
                                    color: wifiGearArea.pressed ? Theme.colDark : Theme.colSubtext
                                    font.family: Theme.uiFont
                                    font.pixelSize: 24
                                }
                                MouseArea {
                                    id: wifiGearArea
                                    anchors.fill: parent
                                    onClicked: qsRoot.hub.openWifiSettings()
                                }
                            }
                        }
                    }

                    // Bluetooth Hero Pill (Normal mode node; right button toggles Normal <-> Expanded mode)
                    Rectangle {
                        id: btHeroTile
                        Layout.fillWidth: true
                        Layout.preferredWidth: 1
                        implicitHeight: 118
                        radius: 24
                        readonly property bool isActive: qsRoot.hub.bluetoothEnabled
                        color: btHeroArea.pressed ? Theme.colBlue : Theme.colSurface
                        border.color: (isActive || qsRoot.btExpanded) ? Theme.colTeal : Theme.colSurface1
                        border.width: (isActive || qsRoot.btExpanded) ? 2 : 1
                        scale: btHeroArea.pressed ? 0.97 : 1.0

                        Behavior on color { ColorAnimation { duration: 100 } }
                        Behavior on border.color { ColorAnimation { duration: 140 } }
                        Behavior on scale { NumberAnimation { duration: 110; easing.type: Easing.OutCubic } }

                        MouseArea {
                            id: btHeroArea
                            anchors.fill: parent
                            anchors.rightMargin: 76
                            onClicked: qsRoot.hub.toggleBluetooth()
                        }

                        RowLayout {
                            anchors.fill: parent
                            anchors.leftMargin: 20
                            anchors.rightMargin: 16
                            spacing: 16

                            Rectangle {
                                implicitWidth: 64
                                implicitHeight: 64
                                radius: 32
                                color: btHeroArea.pressed ? Qt.rgba(0, 0, 0, 0.16) : Theme.colPopupBase
                                border.color: btHeroArea.pressed ? Theme.colDark : (btHeroTile.isActive ? Theme.colTeal : Theme.colSurface1)
                                border.width: btHeroTile.isActive ? 2 : 1
                                Text {
                                    anchors.centerIn: parent
                                    text: btHeroTile.isActive ? "󰂯" : "󰂲"
                                    color: btHeroArea.pressed ? Theme.colDark : (btHeroTile.isActive ? Theme.colTeal : Theme.colSubtext)
                                    font.family: Theme.uiFont
                                    font.pixelSize: 30
                                }
                            }

                            Column {
                                Layout.fillWidth: true
                                spacing: 4
                                Row {
                                    width: parent.width
                                    spacing: 8
                                    Text {
                                        anchors.verticalCenter: parent.verticalCenter
                                        text: "Bluetooth"
                                        color: btHeroArea.pressed ? Theme.colDark : Theme.colText
                                        font.family: Theme.uiFont
                                        font.pixelSize: 22
                                        font.bold: true
                                    }
                                    Rectangle {
                                        visible: qsRoot.hub.bluetoothConnectedCount > 0
                                        anchors.verticalCenter: parent.verticalCenter
                                        implicitWidth: btCountLbl.implicitWidth + 16
                                        height: 26
                                        radius: 13
                                        color: btHeroArea.pressed ? Qt.rgba(0, 0, 0, 0.18) : Theme.colPopupBase
                                        border.color: btHeroArea.pressed ? Theme.colDark : Theme.colTeal
                                        border.width: 1
                                        Text {
                                            id: btCountLbl
                                            anchors.centerIn: parent
                                            text: String(qsRoot.hub.bluetoothConnectedCount)
                                            color: btHeroArea.pressed ? Theme.colDark : Theme.colTeal
                                            font.family: Theme.uiFont
                                            font.pixelSize: Theme.minFontSize
                                            font.bold: true
                                        }
                                    }
                                }
                                Text {
                                    width: parent.width
                                    elide: Text.ElideRight
                                    text: qsRoot.hub.bluetoothConnected
                                        ? (qsRoot.hub.bluetoothActiveDevice.length > 0
                                            ? (qsRoot.hub.bluetoothActiveDevice + (qsRoot.hub.bluetoothConnectedCount > 1 ? (" +" + (qsRoot.hub.bluetoothConnectedCount - 1)) : ""))
                                            : (qsRoot.hub.bluetoothConnectedCount > 1 ? (qsRoot.hub.bluetoothConnectedCount + " connected") : "Connected"))
                                        : (qsRoot.hub.bluetoothEnabled ? "On · Ready" : "Off")
                                    color: btHeroArea.pressed ? Theme.colDark : (btHeroTile.isActive ? Theme.colTeal : Theme.colSubtext)
                                    font.family: Theme.uiFont
                                    font.pixelSize: 16
                                    font.bold: qsRoot.hub.bluetoothConnected
                                }
                            }

                            // Expand / Collapse Bluetooth Node Mode Button
                            Rectangle {
                                implicitWidth: 60
                                implicitHeight: 60
                                radius: 18
                                color: btExpandArea.pressed ? Theme.colBlue : Theme.colPopupBase
                                border.color: btExpandArea.pressed ? Theme.colBlue : (qsRoot.btExpanded ? Theme.colTeal : Theme.colSurface1)
                                border.width: qsRoot.btExpanded ? 2 : 1
                                scale: btExpandArea.pressed ? 0.90 : 1.0
                                Behavior on color { ColorAnimation { duration: 100 } }
                                Behavior on border.color { ColorAnimation { duration: 140 } }
                                Behavior on scale { NumberAnimation { duration: 110; easing.type: Easing.OutCubic } }
                                Text {
                                    anchors.centerIn: parent
                                    text: "󰅀"
                                    rotation: qsRoot.btExpanded ? 180 : 0
                                    color: btExpandArea.pressed ? Theme.colDark : (qsRoot.btExpanded ? Theme.colTeal : Theme.colText)
                                    font.family: Theme.uiFont
                                    font.pixelSize: 28
                                    Behavior on rotation { NumberAnimation { duration: 220; easing.type: Easing.OutCubic } }
                                    Behavior on color { ColorAnimation { duration: 140 } }
                                }
                                MouseArea {
                                    id: btExpandArea
                                    anchors.fill: parent
                                    onClicked: {
                                        qsRoot.btExpanded = !qsRoot.btExpanded;
                                        if (qsRoot.btExpanded) {
                                            qsRoot.hub.refreshBluetooth();
                                        }
                                    }
                                }
                            }
                        }
                    }
                }

                // 2b. Expanded Bluetooth Node Panel (smooth accordion expand/collapse)
                Rectangle {
                    id: btExpandedPanel
                    Layout.fillWidth: true
                    Layout.preferredHeight: qsRoot.btExpanded ? (btExpandedCol.implicitHeight + 36) : 0
                    visible: qsRoot.btExpanded || Layout.preferredHeight > 1
                    opacity: qsRoot.btExpanded ? 1.0 : 0.0
                    clip: true
                    radius: 24
                    color: Theme.colSurface
                    border.color: qsRoot.hub.bluetoothEnabled ? Theme.colTeal : Theme.colSurface1
                    border.width: 2

                    Behavior on Layout.preferredHeight {
                        NumberAnimation { duration: 240; easing.type: Easing.OutQuint }
                    }
                    Behavior on opacity {
                        NumberAnimation { duration: 180; easing.type: Easing.OutCubic }
                    }
                    Behavior on border.color { ColorAnimation { duration: 150 } }

                    ColumnLayout {
                        id: btExpandedCol
                        anchors.left: parent.left
                        anchors.right: parent.right
                        anchors.top: parent.top
                        anchors.margins: 18
                        spacing: 14

                        // Expanded Header Bar
                        RowLayout {
                            Layout.fillWidth: true
                            spacing: 12

                            Row {
                                Layout.fillWidth: true
                                spacing: 12

                                Text {
                                    anchors.verticalCenter: parent.verticalCenter
                                    text: qsRoot.hub.bluetoothEnabled ? "󰂯" : "󰂲"
                                    color: qsRoot.hub.bluetoothEnabled ? Theme.colTeal : Theme.colSubtext
                                    font.family: Theme.uiFont
                                    font.pixelSize: 24
                                }

                                Text {
                                    anchors.verticalCenter: parent.verticalCenter
                                    text: "Bluetooth Devices"
                                    color: Theme.colText
                                    font.family: Theme.uiFont
                                    font.pixelSize: 20
                                    font.bold: true
                                }

                                Rectangle {
                                    anchors.verticalCenter: parent.verticalCenter
                                    implicitWidth: btStatePillTxt.implicitWidth + 20
                                    height: 30
                                    radius: 15
                                    color: Theme.colPopupBase
                                    border.color: qsRoot.hub.bluetoothConnected ? Theme.colTeal : Theme.colSurface1
                                    border.width: 1
                                    Text {
                                        id: btStatePillTxt
                                        anchors.centerIn: parent
                                        text: !qsRoot.hub.bluetoothEnabled
                                            ? "Off"
                                            : (qsRoot.hub.bluetoothConnectedCount > 0
                                                ? (qsRoot.hub.bluetoothConnectedCount + " connected")
                                                : "No active links")
                                        color: qsRoot.hub.bluetoothConnected ? Theme.colTeal : Theme.colSubtext
                                        font.family: Theme.uiFont
                                        font.pixelSize: Theme.minFontSize
                                        font.bold: true
                                    }
                                }
                            }

                            // Refresh button
                            Rectangle {
                                implicitWidth: 56
                                implicitHeight: 56
                                radius: 18
                                color: btRefreshArea.pressed ? Theme.colBlue : Theme.colPopupBase
                                border.color: btRefreshArea.pressed ? Theme.colBlue : (qsRoot.hub.bluetoothProbing ? Theme.colTeal : Theme.colSurface1)
                                border.width: qsRoot.hub.bluetoothProbing ? 2 : 1
                                scale: btRefreshArea.pressed ? 0.90 : 1.0
                                Behavior on color { ColorAnimation { duration: 100 } }
                                Behavior on border.color { ColorAnimation { duration: 140 } }
                                Behavior on scale { NumberAnimation { duration: 110; easing.type: Easing.OutCubic } }
                                Text {
                                    id: btRefreshIcon
                                    anchors.centerIn: parent
                                    text: ""
                                    color: btRefreshArea.pressed ? Theme.colDark : (qsRoot.hub.bluetoothProbing ? Theme.colTeal : Theme.colText)
                                    font.family: Theme.uiFont
                                    font.pixelSize: 20
                                    RotationAnimation on rotation {
                                        from: 0
                                        to: 360
                                        duration: 850
                                        loops: Animation.Infinite
                                        running: qsRoot.hub.bluetoothProbing && qsRoot.btExpanded
                                        onRunningChanged: {
                                            if (!running) btRefreshIcon.rotation = 0;
                                        }
                                    }
                                }
                                MouseArea {
                                    id: btRefreshArea
                                    anchors.fill: parent
                                    onClicked: qsRoot.hub.refreshBluetooth()
                                }
                            }

                            // Android Bluetooth Settings button
                            Rectangle {
                                implicitWidth: btSettingsRow.implicitWidth + 28
                                implicitHeight: 56
                                radius: 18
                                color: btSettingsBtnArea.pressed ? Theme.colBlue : Theme.colPopupBase
                                border.color: Theme.colBlue
                                border.width: 1
                                scale: btSettingsBtnArea.pressed ? 0.94 : 1.0
                                Behavior on color { ColorAnimation { duration: 100 } }
                                Behavior on scale { NumberAnimation { duration: 110; easing.type: Easing.OutCubic } }
                                Row {
                                    id: btSettingsRow
                                    anchors.centerIn: parent
                                    spacing: 8
                                    Text {
                                        anchors.verticalCenter: parent.verticalCenter
                                        text: "󰒓"
                                        color: btSettingsBtnArea.pressed ? Theme.colDark : Theme.colBlue
                                        font.family: Theme.uiFont
                                        font.pixelSize: 20
                                    }
                                    Text {
                                        anchors.verticalCenter: parent.verticalCenter
                                        text: "Settings"
                                        color: btSettingsBtnArea.pressed ? Theme.colDark : Theme.colText
                                        font.family: Theme.uiFont
                                        font.pixelSize: 16
                                        font.bold: true
                                    }
                                }
                                MouseArea {
                                    id: btSettingsBtnArea
                                    anchors.fill: parent
                                    onClicked: qsRoot.hub.openBluetoothSettings()
                                }
                            }

                            // Collapse back to Normal mode
                            Rectangle {
                                implicitWidth: 56
                                implicitHeight: 56
                                radius: 18
                                color: btCollapseArea.pressed ? Theme.colBlue : Theme.colPopupBase
                                border.color: Theme.colTeal
                                border.width: 1
                                scale: btCollapseArea.pressed ? 0.90 : 1.0
                                Behavior on color { ColorAnimation { duration: 100 } }
                                Behavior on scale { NumberAnimation { duration: 110; easing.type: Easing.OutCubic } }
                                Text {
                                    anchors.centerIn: parent
                                    text: "󰅃"
                                    color: btCollapseArea.pressed ? Theme.colDark : Theme.colTeal
                                    font.family: Theme.uiFont
                                    font.pixelSize: 26
                                }
                                MouseArea {
                                    id: btCollapseArea
                                    anchors.fill: parent
                                    onClicked: qsRoot.btExpanded = false
                                }
                            }
                        }

                        // State A: Bluetooth is Off
                        Rectangle {
                            visible: !qsRoot.hub.bluetoothEnabled
                            Layout.fillWidth: true
                            implicitHeight: 76
                            radius: 18
                            color: btTurnOnArea.pressed ? Theme.colBlue : Theme.colPopupBase
                            border.color: Theme.colTeal
                            border.width: 2

                            Row {
                                anchors.centerIn: parent
                                spacing: 12
                                Text {
                                    anchors.verticalCenter: parent.verticalCenter
                                    text: "󰂯"
                                    color: btTurnOnArea.pressed ? Theme.colDark : Theme.colTeal
                                    font.family: Theme.uiFont
                                    font.pixelSize: 24
                                }
                                Text {
                                    anchors.verticalCenter: parent.verticalCenter
                                    text: "Turn On Bluetooth"
                                    color: btTurnOnArea.pressed ? Theme.colDark : Theme.colText
                                    font.family: Theme.uiFont
                                    font.pixelSize: 18
                                    font.bold: true
                                }
                            }

                            MouseArea {
                                id: btTurnOnArea
                                anchors.fill: parent
                                onClicked: qsRoot.hub.toggleBluetooth()
                            }
                        }

                        // State B: Bluetooth is On, no bonded devices found
                        Rectangle {
                            visible: qsRoot.hub.bluetoothEnabled && qsRoot.hub.bluetoothDevices.length === 0
                            Layout.fillWidth: true
                            implicitHeight: 76
                            radius: 18
                            color: btEmptyArea.pressed ? Theme.colBlue : Theme.colPopupBase
                            border.color: Theme.colSurface1
                            border.width: 1

                            Row {
                                anchors.centerIn: parent
                                spacing: 12
                                Text {
                                    anchors.verticalCenter: parent.verticalCenter
                                    text: "󰂱"
                                    color: btEmptyArea.pressed ? Theme.colDark : Theme.colSubtext
                                    font.family: Theme.uiFont
                                    font.pixelSize: 22
                                }
                                Text {
                                    anchors.verticalCenter: parent.verticalCenter
                                    text: qsRoot.hub.bluetoothProbing ? "Checking Bluetooth devices..." : "No paired devices · Tap to open Settings"
                                    color: btEmptyArea.pressed ? Theme.colDark : Theme.colSubtext
                                    font.family: Theme.uiFont
                                    font.pixelSize: 16
                                    font.bold: true
                                }
                            }

                            MouseArea {
                                id: btEmptyArea
                                anchors.fill: parent
                                onClicked: qsRoot.hub.openBluetoothSettings()
                            }
                        }

                        // Connected Devices List
                        ColumnLayout {
                            visible: qsRoot.hub.bluetoothEnabled && qsRoot.hub.bluetoothConnectedDevices.length > 0
                            Layout.fillWidth: true
                            spacing: 10

                            Repeater {
                                model: qsRoot.hub.bluetoothConnectedDevices
                                delegate: Rectangle {
                                    id: connDevCard
                                    required property var modelData
                                    readonly property bool isActiveAudio: Boolean(modelData.active)
                                    readonly property bool hasBattery: modelData.battery_pct !== null && modelData.battery_pct !== undefined && Number(modelData.battery_pct) >= 0
                                    readonly property int batVal: hasBattery ? Number(modelData.battery_pct) : -1

                                    Layout.fillWidth: true
                                    implicitHeight: 82
                                    radius: 18
                                    color: connDevArea.pressed ? Theme.colBlue : Theme.colPopupBase
                                    border.color: connDevArea.pressed ? Theme.colBlue : (isActiveAudio ? Theme.colTeal : Theme.colBlue)
                                    border.width: isActiveAudio ? 2 : 1
                                    scale: connDevArea.pressed ? 0.97 : 1.0
                                    Behavior on color { ColorAnimation { duration: 100 } }
                                    Behavior on scale { NumberAnimation { duration: 110; easing.type: Easing.OutCubic } }

                                    RowLayout {
                                        anchors.fill: parent
                                        anchors.leftMargin: 16
                                        anchors.rightMargin: 16
                                        spacing: 14

                                        Rectangle {
                                            implicitWidth: 54
                                            implicitHeight: 54
                                            radius: 27
                                            color: connDevArea.pressed ? Qt.rgba(0, 0, 0, 0.16) : Theme.colSurface
                                            border.color: connDevArea.pressed ? Theme.colDark : (connDevCard.isActiveAudio ? Theme.colTeal : Theme.colBlue)
                                            border.width: 2
                                            Text {
                                                anchors.centerIn: parent
                                                text: qsRoot.hub.bluetoothKindIcon(connDevCard.modelData.kind)
                                                color: connDevArea.pressed ? Theme.colDark : (connDevCard.isActiveAudio ? Theme.colTeal : Theme.colBlue)
                                                font.family: Theme.uiFont
                                                font.pixelSize: 25
                                            }
                                        }

                                        Column {
                                            Layout.fillWidth: true
                                            spacing: 4
                                            Text {
                                                width: parent.width
                                                elide: Text.ElideRight
                                                text: String(connDevCard.modelData.name || connDevCard.modelData.address || "Bluetooth Device")
                                                color: connDevArea.pressed ? Theme.colDark : Theme.colText
                                                font.family: Theme.uiFont
                                                font.pixelSize: 18
                                                font.bold: true
                                            }
                                            Text {
                                                width: parent.width
                                                elide: Text.ElideRight
                                                text: qsRoot.formatDeviceMeta(connDevCard.modelData)
                                                color: connDevArea.pressed ? Theme.colDark : Theme.colSubtext
                                                font.family: Theme.uiFont
                                                font.pixelSize: Theme.minFontSize
                                            }
                                        }

                                        // Battery pill (when reported by Android)
                                        Rectangle {
                                            visible: connDevCard.hasBattery
                                            implicitWidth: devBatRow.implicitWidth + 18
                                            implicitHeight: 36
                                            radius: 14
                                            color: connDevArea.pressed ? Qt.rgba(0, 0, 0, 0.16) : Theme.colSurface
                                            border.color: connDevArea.pressed ? Theme.colDark : qsRoot.btBatteryColor(connDevCard.batVal)
                                            border.width: 1
                                            Row {
                                                id: devBatRow
                                                anchors.centerIn: parent
                                                spacing: 5
                                                Text {
                                                    anchors.verticalCenter: parent.verticalCenter
                                                    text: "󰥈"
                                                    color: connDevArea.pressed ? Theme.colDark : qsRoot.btBatteryColor(connDevCard.batVal)
                                                    font.family: Theme.uiFont
                                                    font.pixelSize: 15
                                                }
                                                Text {
                                                    anchors.verticalCenter: parent.verticalCenter
                                                    text: connDevCard.batVal + "%"
                                                    color: connDevArea.pressed ? Theme.colDark : qsRoot.btBatteryColor(connDevCard.batVal)
                                                    font.family: Theme.uiFont
                                                    font.pixelSize: Theme.minFontSize
                                                    font.bold: true
                                                }
                                            }
                                        }

                                        // Active / Connected status badge
                                        Rectangle {
                                            implicitWidth: devStatusTxt.implicitWidth + 20
                                            implicitHeight: 36
                                            radius: 14
                                            color: connDevArea.pressed ? Qt.rgba(0, 0, 0, 0.16) : Theme.colSurface
                                            border.color: connDevArea.pressed ? Theme.colDark : (connDevCard.isActiveAudio ? Theme.colTeal : Theme.colBlue)
                                            border.width: 1
                                            Text {
                                                id: devStatusTxt
                                                anchors.centerIn: parent
                                                text: connDevCard.isActiveAudio ? "ACTIVE" : "CONNECTED"
                                                color: connDevArea.pressed ? Theme.colDark : (connDevCard.isActiveAudio ? Theme.colTeal : Theme.colBlue)
                                                font.family: Theme.uiFont
                                                font.pixelSize: Theme.minFontSize
                                                font.bold: true
                                            }
                                        }
                                    }

                                    MouseArea {
                                        id: connDevArea
                                        anchors.fill: parent
                                        onClicked: qsRoot.hub.openBluetoothSettings()
                                    }
                                }
                            }
                        }

                        // Paired (Disconnected) Devices Section
                        ColumnLayout {
                            visible: qsRoot.hub.bluetoothEnabled && qsRoot.hub.bluetoothPairedDevices.length > 0
                            Layout.fillWidth: true
                            spacing: 8

                            Text {
                                text: "PAIRED"
                                color: Theme.colSubtext
                                font.family: Theme.uiFont
                                font.pixelSize: Theme.minFontSize
                                font.bold: true
                                Layout.leftMargin: 4
                            }

                            Repeater {
                                model: qsRoot.hub.bluetoothPairedDevices
                                delegate: Rectangle {
                                    id: pairedDevCard
                                    required property var modelData
                                    Layout.fillWidth: true
                                    implicitHeight: 70
                                    radius: 16
                                    color: pairedDevArea.pressed ? Theme.colBlue : Theme.colPopupBase
                                    border.color: pairedDevArea.pressed ? Theme.colBlue : Theme.colSurface1
                                    border.width: 1
                                    scale: pairedDevArea.pressed ? 0.97 : 1.0
                                    Behavior on color { ColorAnimation { duration: 100 } }
                                    Behavior on scale { NumberAnimation { duration: 110; easing.type: Easing.OutCubic } }

                                    RowLayout {
                                        anchors.fill: parent
                                        anchors.leftMargin: 16
                                        anchors.rightMargin: 16
                                        spacing: 14

                                        Rectangle {
                                            implicitWidth: 46
                                            implicitHeight: 46
                                            radius: 23
                                            color: pairedDevArea.pressed ? Qt.rgba(0, 0, 0, 0.16) : Theme.colSurface
                                            border.color: pairedDevArea.pressed ? Theme.colDark : Theme.colSurface1
                                            border.width: 1
                                            Text {
                                                anchors.centerIn: parent
                                                text: qsRoot.hub.bluetoothKindIcon(pairedDevCard.modelData.kind)
                                                color: pairedDevArea.pressed ? Theme.colDark : Theme.colSubtext
                                                font.family: Theme.uiFont
                                                font.pixelSize: 22
                                            }
                                        }

                                        Column {
                                            Layout.fillWidth: true
                                            spacing: 2
                                            Text {
                                                width: parent.width
                                                elide: Text.ElideRight
                                                text: String(pairedDevCard.modelData.name || pairedDevCard.modelData.address || "Paired Device")
                                                color: pairedDevArea.pressed ? Theme.colDark : Theme.colText
                                                font.family: Theme.uiFont
                                                font.pixelSize: 17
                                                font.bold: true
                                            }
                                            Text {
                                                width: parent.width
                                                elide: Text.ElideRight
                                                text: qsRoot.formatDeviceMeta(pairedDevCard.modelData)
                                                color: pairedDevArea.pressed ? Theme.colDark : Theme.colSubtext
                                                font.family: Theme.uiFont
                                                font.pixelSize: Theme.minFontSize
                                            }
                                        }

                                        Text {
                                            text: "Paired"
                                            color: pairedDevArea.pressed ? Theme.colDark : Theme.colSubtext
                                            font.family: Theme.uiFont
                                            font.pixelSize: Theme.minFontSize
                                            font.bold: true
                                        }
                                    }

                                    MouseArea {
                                        id: pairedDevArea
                                        anchors.fill: parent
                                        onClicked: qsRoot.hub.openBluetoothSettings()
                                    }
                                }
                            }
                        }
                    }
                }

                // 3. One UI 4-Tile Quick Toggles Row (large touch targets + colorful semantic borders)
                Rectangle {
                    Layout.fillWidth: true
                    implicitHeight: togglesRow.implicitHeight + 36
                    radius: 24
                    color: Theme.colSurface
                    border.color: Theme.colSurface1
                    border.width: 1

                    RowLayout {
                        id: togglesRow
                        anchors.fill: parent
                        anchors.margins: 18
                        spacing: 14

                        // Tile 1: Do Not Disturb (mauve accent)
                        Rectangle {
                            Layout.fillWidth: true
                            Layout.preferredWidth: 1
                            implicitHeight: 126
                            radius: 20
                            color: dndTileArea.pressed ? Qt.rgba(137 / 255, 180 / 255, 250 / 255, 0.14) : "transparent"

                            Column {
                                anchors.centerIn: parent
                                spacing: 10
                                Rectangle {
                                    anchors.horizontalCenter: parent.horizontalCenter
                                    width: 78
                                    height: 78
                                    radius: 39
                                    color: dndTileArea.pressed ? Theme.colBlue : Theme.colPopupBase
                                    border.color: dndTileArea.pressed ? Theme.colBlue : (qsRoot.hub.focusDnd ? Theme.colMauve : Theme.colSurface1)
                                    border.width: qsRoot.hub.focusDnd ? 2 : 1
                                    scale: dndTileArea.pressed ? 0.90 : 1.0
                                    Behavior on color { ColorAnimation { duration: 110 } }
                                    Behavior on border.color { ColorAnimation { duration: 140 } }
                                    Behavior on scale { NumberAnimation { duration: 110; easing.type: Easing.OutCubic } }
                                    Text {
                                        anchors.centerIn: parent
                                        text: qsRoot.hub.focusDnd ? "󰂛" : "󰂚"
                                        color: dndTileArea.pressed ? Theme.colDark : (qsRoot.hub.focusDnd ? Theme.colMauve : Theme.colSubtext)
                                        font.family: Theme.uiFont
                                        font.pixelSize: 34
                                    }
                                }
                                Text {
                                    anchors.horizontalCenter: parent.horizontalCenter
                                    text: qsRoot.hub.focusDnd ? "DND On" : "DND Off"
                                    color: qsRoot.hub.focusDnd ? Theme.colMauve : Theme.colSubtext
                                    font.family: Theme.uiFont
                                    font.pixelSize: 15
                                    font.bold: qsRoot.hub.focusDnd
                                }
                            }
                            MouseArea {
                                id: dndTileArea
                                anchors.fill: parent
                                onClicked: qsRoot.hub.toggleFocusDnd()
                            }
                        }

                        // Tile 2: Auto Brightness (peach accent)
                        Rectangle {
                            Layout.fillWidth: true
                            Layout.preferredWidth: 1
                            implicitHeight: 126
                            radius: 20
                            color: autoBrightArea.pressed ? Qt.rgba(137 / 255, 180 / 255, 250 / 255, 0.14) : "transparent"

                            Column {
                                anchors.centerIn: parent
                                spacing: 10
                                Rectangle {
                                    anchors.horizontalCenter: parent.horizontalCenter
                                    width: 78
                                    height: 78
                                    radius: 39
                                    color: autoBrightArea.pressed ? Theme.colBlue : Theme.colPopupBase
                                    border.color: autoBrightArea.pressed ? Theme.colBlue : (qsRoot.hub.brightnessAuto ? Theme.colPeach : Theme.colSurface1)
                                    border.width: qsRoot.hub.brightnessAuto ? 2 : 1
                                    scale: autoBrightArea.pressed ? 0.90 : 1.0
                                    Behavior on color { ColorAnimation { duration: 110 } }
                                    Behavior on border.color { ColorAnimation { duration: 140 } }
                                    Behavior on scale { NumberAnimation { duration: 110; easing.type: Easing.OutCubic } }
                                    Text {
                                        anchors.centerIn: parent
                                        text: qsRoot.hub.brightnessAuto ? "󰃠" : "󰃞"
                                        color: autoBrightArea.pressed ? Theme.colDark : (qsRoot.hub.brightnessAuto ? Theme.colPeach : Theme.colSubtext)
                                        font.family: Theme.uiFont
                                        font.pixelSize: 34
                                    }
                                }
                                Text {
                                    anchors.horizontalCenter: parent.horizontalCenter
                                    text: "Auto Bright"
                                    color: qsRoot.hub.brightnessAuto ? Theme.colPeach : Theme.colSubtext
                                    font.family: Theme.uiFont
                                    font.pixelSize: 15
                                    font.bold: qsRoot.hub.brightnessAuto
                                }
                            }
                            MouseArea {
                                id: autoBrightArea
                                anchors.fill: parent
                                onClicked: qsRoot.hub.setBrightnessAuto(!qsRoot.hub.brightnessAuto)
                            }
                        }

                        // Tile 3: Sound / Mute (green unmuted / red muted)
                        Rectangle {
                            Layout.fillWidth: true
                            Layout.preferredWidth: 1
                            implicitHeight: 126
                            radius: 20
                            color: muteTileArea.pressed ? Qt.rgba(137 / 255, 180 / 255, 250 / 255, 0.14) : "transparent"

                            Column {
                                anchors.centerIn: parent
                                spacing: 10
                                Rectangle {
                                    anchors.horizontalCenter: parent.horizontalCenter
                                    width: 78
                                    height: 78
                                    radius: 39
                                    color: muteTileArea.pressed ? Theme.colBlue : Theme.colPopupBase
                                    border.color: muteTileArea.pressed ? Theme.colBlue : (qsRoot.muted ? Theme.colRed : Theme.colGreen)
                                    border.width: 2
                                    scale: muteTileArea.pressed ? 0.90 : 1.0
                                    Behavior on color { ColorAnimation { duration: 110 } }
                                    Behavior on border.color { ColorAnimation { duration: 140 } }
                                    Behavior on scale { NumberAnimation { duration: 110; easing.type: Easing.OutCubic } }
                                    Text {
                                        anchors.centerIn: parent
                                        text: qsRoot.muted ? "󰝟" : "󰕾"
                                        color: muteTileArea.pressed ? Theme.colDark : (qsRoot.muted ? Theme.colRed : Theme.colGreen)
                                        font.family: Theme.uiFont
                                        font.pixelSize: 34
                                    }
                                }
                                Text {
                                    anchors.horizontalCenter: parent.horizontalCenter
                                    text: qsRoot.muted ? "Muted" : "Sound On"
                                    color: qsRoot.muted ? Theme.colRed : Theme.colGreen
                                    font.family: Theme.uiFont
                                    font.pixelSize: 15
                                    font.bold: true
                                }
                            }
                            MouseArea {
                                id: muteTileArea
                                anchors.fill: parent
                                onClicked: qsRoot.toggleMuteRequested()
                            }
                        }

                        // Tile 4: Sleep Screen (subdued surface1 resting, blue on press)
                        Rectangle {
                            Layout.fillWidth: true
                            Layout.preferredWidth: 1
                            implicitHeight: 126
                            radius: 20
                            color: sleepTileArea.pressed ? Qt.rgba(137 / 255, 180 / 255, 250 / 255, 0.14) : "transparent"

                            Column {
                                anchors.centerIn: parent
                                spacing: 10
                                Rectangle {
                                    anchors.horizontalCenter: parent.horizontalCenter
                                    width: 78
                                    height: 78
                                    radius: 39
                                    color: sleepTileArea.pressed ? Theme.colBlue : Theme.colPopupBase
                                    border.color: sleepTileArea.pressed ? Theme.colBlue : Theme.colSurface1
                                    border.width: 1
                                    scale: sleepTileArea.pressed ? 0.90 : 1.0
                                    Behavior on color { ColorAnimation { duration: 110 } }
                                    Behavior on border.color { ColorAnimation { duration: 140 } }
                                    Behavior on scale { NumberAnimation { duration: 110; easing.type: Easing.OutCubic } }
                                    Text {
                                        anchors.centerIn: parent
                                        text: "󰒲"
                                        color: sleepTileArea.pressed ? Theme.colDark : Theme.colText
                                        font.family: Theme.uiFont
                                        font.pixelSize: 34
                                    }
                                }
                                Text {
                                    anchors.horizontalCenter: parent.horizontalCenter
                                    text: "Sleep"
                                    color: Theme.colSubtext
                                    font.family: Theme.uiFont
                                    font.pixelSize: 15
                                    font.bold: true
                                }
                            }
                            MouseArea {
                                id: sleepTileArea
                                anchors.fill: parent
                                onClicked: {
                                    qsRoot.closeRequested();
                                    qsRoot.hub.runPowerAction("sleep");
                                }
                            }
                        }
                    }
                }

                // 4. Dual Thick Pill Sliders (touch-friendly 76px tracks + colorful border highlight)
                Rectangle {
                    Layout.fillWidth: true
                    implicitHeight: slidersCol.implicitHeight + 36
                    radius: 24
                    color: Theme.colSurface
                    border.color: Theme.colSurface1
                    border.width: 1

                    ColumnLayout {
                        id: slidersCol
                        anchors.fill: parent
                        anchors.margins: 18
                        spacing: 16

                        // Brightness Slider (peach border highlight)
                        Rectangle {
                            id: brightnessSliderTrack
                            Layout.fillWidth: true
                            implicitHeight: 76
                            radius: 38
                            color: Theme.colPopupBase
                            border.color: Theme.colSurface1
                            border.width: 1
                            clip: true
                            scale: brightDragArea.pressed ? 1.015 : 1.0
                            Behavior on scale { NumberAnimation { duration: 110; easing.type: Easing.OutCubic } }

                            readonly property real ratio: Math.max(0, Math.min(1, qsRoot.hub.brightnessPct / 100.0))

                            Rectangle {
                                anchors.left: parent.left
                                anchors.top: parent.top
                                anchors.bottom: parent.bottom
                                width: Math.max(parent.height, parent.width * parent.ratio)
                                radius: parent.radius
                                color: Theme.colSurface
                                border.color: Theme.colPeach
                                border.width: 2

                                Behavior on width {
                                    enabled: !brightDragArea.pressed
                                    NumberAnimation { duration: 180; easing.type: Easing.OutCubic }
                                }
                            }

                            RowLayout {
                                anchors.fill: parent
                                anchors.leftMargin: 26
                                anchors.rightMargin: 26
                                spacing: 14

                                Text {
                                    text: "󰃠"
                                    color: Theme.colPeach
                                    font.family: Theme.uiFont
                                    font.pixelSize: 28
                                }

                                Text {
                                    Layout.fillWidth: true
                                    text: "Brightness"
                                    color: Theme.colText
                                    font.family: Theme.uiFont
                                    font.pixelSize: 18
                                    font.bold: true
                                }

                                Text {
                                    text: qsRoot.hub.brightnessPct + "%" + (qsRoot.hub.brightnessAuto ? " · AUTO" : "")
                                    color: Theme.colPeach
                                    font.family: Theme.uiFont
                                    font.pixelSize: 17
                                    font.bold: true
                                }
                            }

                            MouseArea {
                                id: brightDragArea
                                anchors.fill: parent
                                function applyAt(mx) {
                                    const pct = Math.max(1, Math.min(100, Math.round((mx / Math.max(1, width)) * 100)));
                                    qsRoot.hub.setBrightness(pct);
                                }
                                onPressed: mouse => applyAt(mouse.x)
                                onPositionChanged: mouse => {
                                    if (pressed) applyAt(mouse.x);
                                }
                            }
                        }

                        // Volume Slider (green border when unmuted, red border when muted)
                        Rectangle {
                            id: volumeSliderTrack
                            Layout.fillWidth: true
                            implicitHeight: 76
                            radius: 38
                            color: Theme.colPopupBase
                            border.color: Theme.colSurface1
                            border.width: 1
                            clip: true
                            scale: volDragArea.pressed ? 1.015 : 1.0
                            Behavior on scale { NumberAnimation { duration: 110; easing.type: Easing.OutCubic } }

                            readonly property bool draggingOrHolding: volDragArea.pressed || volApplyTimer.running || volHoldTimer.running
                            readonly property int shownPct: draggingOrHolding && qsRoot._pendingVol >= 0 ? qsRoot._pendingVol : qsRoot.volumePct
                            readonly property bool shownMuted: draggingOrHolding ? (shownPct === 0) : (qsRoot.muted || shownPct === 0)
                            readonly property real ratio: Math.max(0, Math.min(1, shownPct / 100.0))
                            readonly property color accentCol: shownMuted ? Theme.colRed : Theme.colGreen

                            Rectangle {
                                anchors.left: parent.left
                                anchors.top: parent.top
                                anchors.bottom: parent.bottom
                                width: Math.max(parent.height, parent.width * parent.ratio)
                                radius: parent.radius
                                color: Theme.colSurface
                                border.color: parent.accentCol
                                border.width: 2

                                Behavior on border.color { ColorAnimation { duration: 150 } }
                                Behavior on width {
                                    enabled: !volDragArea.pressed
                                    NumberAnimation { duration: 180; easing.type: Easing.OutCubic }
                                }
                            }

                            RowLayout {
                                anchors.fill: parent
                                anchors.leftMargin: 26
                                anchors.rightMargin: 26
                                spacing: 14

                                Text {
                                    text: volumeSliderTrack.shownMuted ? "󰝟" : "󰕾"
                                    color: volumeSliderTrack.accentCol
                                    font.family: Theme.uiFont
                                    font.pixelSize: 28
                                }

                                Text {
                                    Layout.fillWidth: true
                                    text: "Media Volume"
                                    color: Theme.colText
                                    font.family: Theme.uiFont
                                    font.pixelSize: 18
                                    font.bold: true
                                }

                                Text {
                                    text: volumeSliderTrack.shownMuted ? "MUTE" : (volumeSliderTrack.shownPct + "%")
                                    color: volumeSliderTrack.accentCol
                                    font.family: Theme.uiFont
                                    font.pixelSize: 17
                                    font.bold: true
                                }
                            }

                            MouseArea {
                                id: volDragArea
                                anchors.fill: parent
                                anchors.leftMargin: 76
                                function applyAt(mx) {
                                    const fullX = mx + 76;
                                    const pct = Math.max(0, Math.min(100, Math.round((fullX / Math.max(1, volumeSliderTrack.width)) * 100)));
                                    qsRoot.queueVolume(pct);
                                }
                                onPressed: mouse => applyAt(mouse.x)
                                onPositionChanged: mouse => {
                                    if (pressed) applyAt(mouse.x);
                                }
                                onReleased: qsRoot.flushVolumeNow()
                                onCanceled: qsRoot.flushVolumeNow()
                            }

                            MouseArea {
                                anchors.left: parent.left
                                anchors.top: parent.top
                                anchors.bottom: parent.bottom
                                width: 76
                                onClicked: qsRoot.toggleMuteRequested()
                            }
                        }
                    }
                }

                // 5. Rich Touch-First Media Output & Transport Card (mauve border when playing)
                Rectangle {
                    Layout.fillWidth: true
                    implicitHeight: qsMediaCol.implicitHeight + 44
                    radius: 24
                    clip: true
                    color: Theme.colSurface
                    border.color: qsRoot.hub.mediaPlaying ? Theme.colMauve : Theme.colSurface1
                    border.width: qsRoot.hub.mediaPlaying ? 2 : 1
                    Behavior on border.color { ColorAnimation { duration: 180 } }

                    ColumnLayout {
                        id: qsMediaCol
                        anchors.left: parent.left
                        anchors.right: parent.right
                        anchors.top: parent.top
                        anchors.margins: 22
                        spacing: 18

                        // Top Row: Large Album Art + Track Metadata
                        RowLayout {
                            Layout.fillWidth: true
                            spacing: 20

                            Rectangle {
                                implicitWidth: 108
                                implicitHeight: 108
                                Layout.alignment: Qt.AlignVCenter
                                radius: 20
                                color: qsArtArea.pressed ? Theme.colBlue : Theme.colPopupBase
                                border.color: qsRoot.hub.mediaPlaying ? Theme.colMauve : Theme.colSurface1
                                border.width: qsRoot.hub.mediaPlaying ? 2 : 1
                                clip: true
                                scale: qsArtArea.pressed ? 0.93 : 1.0
                                Behavior on scale { NumberAnimation { duration: 110; easing.type: Easing.OutCubic } }

                                Image {
                                    id: qsMediaArtImg
                                    anchors.fill: parent
                                    visible: status === Image.Ready
                                    opacity: status === Image.Ready ? 1.0 : 0.0
                                    source: qsRoot.hub.mediaArtPath.length > 0 ? ("file://" + qsRoot.hub.mediaArtPath) : ""
                                    fillMode: Image.PreserveAspectCrop
                                    asynchronous: true
                                    cache: false
                                    Behavior on opacity { NumberAnimation { duration: 180; easing.type: Easing.OutCubic } }
                                }

                                Text {
                                    anchors.centerIn: parent
                                    visible: qsMediaArtImg.status !== Image.Ready
                                    text: qsRoot.hub.mediaPlatformIcon(qsRoot.hub.mediaPackage, qsRoot.hub.mediaApp)
                                    color: qsArtArea.pressed ? Theme.colDark : qsRoot.hub.mediaPlatformColor(qsRoot.hub.mediaPackage, qsRoot.hub.mediaApp)
                                    font.family: Theme.uiFont
                                    font.pixelSize: 44
                                }

                                MouseArea {
                                    id: qsArtArea
                                    anchors.fill: parent
                                    onClicked: qsRoot.hub.refreshMedia()
                                }
                            }

                            ColumnLayout {
                                Layout.fillWidth: true
                                Layout.minimumWidth: 0
                                Layout.alignment: Qt.AlignVCenter
                                spacing: 6

                                RowLayout {
                                    Layout.fillWidth: true
                                    spacing: 8

                                    Text {
                                        text: qsRoot.hub.mediaPlatformIcon(qsRoot.hub.mediaPackage, qsRoot.hub.mediaApp)
                                        color: qsRoot.hub.mediaPlatformColor(qsRoot.hub.mediaPackage, qsRoot.hub.mediaApp)
                                        font.family: Theme.uiFont
                                        font.pixelSize: 17
                                    }

                                    Text {
                                        Layout.fillWidth: true
                                        elide: Text.ElideRight
                                        maximumLineCount: 1
                                        text: qsRoot.hub.mediaApp.toUpperCase() + (qsRoot.hub.mediaState.length > 0 ? (" · " + qsRoot.hub.mediaState) : "")
                                        color: qsRoot.hub.mediaPlatformColor(qsRoot.hub.mediaPackage, qsRoot.hub.mediaApp)
                                        font.family: Theme.uiFont
                                        font.pixelSize: Theme.minFontSize
                                        font.bold: true
                                    }

                                    Text {
                                        visible: qsRoot.hub.mediaPosSec > 0
                                        text: qsRoot.hub.mediaPosText
                                        color: Theme.colSubtext
                                        font.family: Theme.uiFont
                                        font.pixelSize: Theme.minFontSize
                                        font.bold: true
                                    }
                                }

                                Text {
                                    Layout.fillWidth: true
                                    elide: Text.ElideRight
                                    maximumLineCount: 2
                                    wrapMode: Text.WordWrap
                                    text: qsRoot.hub.mediaTitle
                                    color: Theme.colText
                                    font.family: Theme.uiFont
                                    font.pixelSize: 22
                                    font.bold: true
                                }

                                Text {
                                    Layout.fillWidth: true
                                    elide: Text.ElideRight
                                    maximumLineCount: 1
                                    text: qsRoot.hub.mediaArtist + (qsRoot.hub.mediaAlbum.length > 0 ? (" · " + qsRoot.hub.mediaAlbum) : "")
                                    color: Theme.colSubtext
                                    font.family: Theme.uiFont
                                    font.pixelSize: 16
                                }
                            }
                        }

                        // Bottom Row: Large Touch-First Transport Controls
                        RowLayout {
                            Layout.alignment: Qt.AlignHCenter
                            spacing: 32

                            Rectangle {
                                implicitWidth: 76
                                implicitHeight: 76
                                Layout.alignment: Qt.AlignVCenter
                                radius: 22
                                color: prevArea.pressed ? Theme.colBlue : Theme.colPopupBase
                                border.color: prevArea.pressed ? Theme.colBlue : Theme.colSurface1
                                border.width: 1
                                scale: prevArea.pressed ? 0.90 : 1.0
                                Behavior on color { ColorAnimation { duration: 100 } }
                                Behavior on scale { NumberAnimation { duration: 110; easing.type: Easing.OutCubic } }
                                Text {
                                    anchors.centerIn: parent
                                    text: "󰒮"
                                    color: prevArea.pressed ? Theme.colDark : Theme.colText
                                    font.family: Theme.uiFont
                                    font.pixelSize: 34
                                }
                                MouseArea {
                                    id: prevArea
                                    anchors.fill: parent
                                    anchors.margins: -6
                                    onClicked: qsRoot.hub.sendMediaAction("previous")
                                }
                            }

                            Rectangle {
                                implicitWidth: 88
                                implicitHeight: 88
                                Layout.alignment: Qt.AlignVCenter
                                radius: 44
                                color: playArea.pressed ? Theme.colBlue : Theme.colPopupBase
                                border.color: playArea.pressed ? Theme.colBlue : (qsRoot.hub.mediaPlaying ? Theme.colGreen : Theme.colBlue)
                                border.width: 2
                                scale: playArea.pressed ? 0.90 : 1.0
                                Behavior on color { ColorAnimation { duration: 100 } }
                                Behavior on border.color { ColorAnimation { duration: 160 } }
                                Behavior on scale { NumberAnimation { duration: 110; easing.type: Easing.OutCubic } }
                                Text {
                                    anchors.centerIn: parent
                                    text: qsRoot.hub.mediaPlaying ? "󰏤" : "󰐊"
                                    color: playArea.pressed ? Theme.colDark : (qsRoot.hub.mediaPlaying ? Theme.colGreen : Theme.colBlue)
                                    font.family: Theme.uiFont
                                    font.pixelSize: 38
                                }
                                MouseArea {
                                    id: playArea
                                    anchors.fill: parent
                                    anchors.margins: -6
                                    onClicked: qsRoot.hub.sendMediaAction("play-pause")
                                }
                            }

                            Rectangle {
                                implicitWidth: 76
                                implicitHeight: 76
                                Layout.alignment: Qt.AlignVCenter
                                radius: 22
                                color: nextArea.pressed ? Theme.colBlue : Theme.colPopupBase
                                border.color: nextArea.pressed ? Theme.colBlue : Theme.colSurface1
                                border.width: 1
                                scale: nextArea.pressed ? 0.90 : 1.0
                                Behavior on color { ColorAnimation { duration: 100 } }
                                Behavior on scale { NumberAnimation { duration: 110; easing.type: Easing.OutCubic } }
                                Text {
                                    anchors.centerIn: parent
                                    text: "󰒭"
                                    color: nextArea.pressed ? Theme.colDark : Theme.colText
                                    font.family: Theme.uiFont
                                    font.pixelSize: 34
                                }
                                MouseArea {
                                    id: nextArea
                                    anchors.fill: parent
                                    anchors.margins: -6
                                    onClicked: qsRoot.hub.sendMediaAction("next")
                                }
                            }
                        }
                    }
                }

                // 6. Bottom Quick Navigation & Power Strip (large 76px touch buttons + semantic colored borders)
                RowLayout {
                    Layout.fillWidth: true
                    spacing: 14

                    // Open Widgets Hub
                    Rectangle {
                        Layout.fillWidth: true
                        Layout.preferredWidth: 1
                        implicitHeight: 76
                        radius: 20
                        color: widgetsNavArea.pressed ? Theme.colBlue : Theme.colSurface
                        border.color: Theme.colBlue
                        border.width: 1
                        scale: widgetsNavArea.pressed ? 0.95 : 1.0
                        Behavior on color { ColorAnimation { duration: 100 } }
                        Behavior on scale { NumberAnimation { duration: 110; easing.type: Easing.OutCubic } }
                        Row {
                            anchors.centerIn: parent
                            spacing: 10
                            Text {
                                anchors.verticalCenter: parent.verticalCenter
                                text: "󰀻"
                                color: widgetsNavArea.pressed ? Theme.colDark : Theme.colBlue
                                font.family: Theme.uiFont
                                font.pixelSize: 24
                            }
                            Text {
                                anchors.verticalCenter: parent.verticalCenter
                                text: "Widgets"
                                color: widgetsNavArea.pressed ? Theme.colDark : Theme.colText
                                font.family: Theme.uiFont
                                font.pixelSize: 17
                                font.bold: true
                            }
                        }
                        MouseArea {
                            id: widgetsNavArea
                            anchors.fill: parent
                            onClicked: qsRoot.openWidgetsRequested()
                        }
                    }

                    // Open Notifications Drawer
                    Rectangle {
                        Layout.fillWidth: true
                        Layout.preferredWidth: 1
                        implicitHeight: 76
                        radius: 20
                        color: notifsNavArea.pressed ? Theme.colBlue : Theme.colSurface
                        border.color: Theme.colMauve
                        border.width: 1
                        scale: notifsNavArea.pressed ? 0.95 : 1.0
                        Behavior on color { ColorAnimation { duration: 100 } }
                        Behavior on scale { NumberAnimation { duration: 110; easing.type: Easing.OutCubic } }
                        Row {
                            anchors.centerIn: parent
                            spacing: 10
                            Text {
                                anchors.verticalCenter: parent.verticalCenter
                                text: "󰂚"
                                color: notifsNavArea.pressed ? Theme.colDark : Theme.colMauve
                                font.family: Theme.uiFont
                                font.pixelSize: 24
                            }
                            Text {
                                anchors.verticalCenter: parent.verticalCenter
                                text: "Notifs" + (qsRoot.hub.notifItems.length > 0 ? (" (" + qsRoot.hub.notifItems.length + ")") : "")
                                color: notifsNavArea.pressed ? Theme.colDark : Theme.colText
                                font.family: Theme.uiFont
                                font.pixelSize: 17
                                font.bold: true
                            }
                        }
                        MouseArea {
                            id: notifsNavArea
                            anchors.fill: parent
                            onClicked: qsRoot.openNotifsRequested()
                        }
                    }

                    // Reload Shell
                    Rectangle {
                        Layout.fillWidth: true
                        Layout.preferredWidth: 1
                        implicitHeight: 76
                        radius: 20
                        color: reloadNavArea.pressed ? Theme.colBlue : Theme.colSurface
                        border.color: Theme.colTeal
                        border.width: 1
                        scale: reloadNavArea.pressed ? 0.95 : 1.0
                        Behavior on color { ColorAnimation { duration: 100 } }
                        Behavior on scale { NumberAnimation { duration: 110; easing.type: Easing.OutCubic } }
                        Row {
                            anchors.centerIn: parent
                            spacing: 10
                            Text {
                                anchors.verticalCenter: parent.verticalCenter
                                text: ""
                                color: reloadNavArea.pressed ? Theme.colDark : Theme.colTeal
                                font.family: Theme.uiFont
                                font.pixelSize: 22
                            }
                            Text {
                                anchors.verticalCenter: parent.verticalCenter
                                text: "Reload"
                                color: reloadNavArea.pressed ? Theme.colDark : Theme.colText
                                font.family: Theme.uiFont
                                font.pixelSize: 17
                                font.bold: true
                            }
                        }
                        MouseArea {
                            id: reloadNavArea
                            anchors.fill: parent
                            onClicked: {
                                qsRoot.closeRequested();
                                qsRoot.actionRequested(["sh", "-c", "$HOME/.config/quickshell/launch-wayland.sh &"]);
                            }
                        }
                    }

                    // Quit Wayland
                    Rectangle {
                        Layout.fillWidth: true
                        Layout.preferredWidth: 1
                        implicitHeight: 76
                        radius: 20
                        color: quitNavArea.pressed ? Theme.colBlue : Theme.colSurface
                        border.color: Theme.colRed
                        border.width: 1
                        scale: quitNavArea.pressed ? 0.95 : 1.0
                        Behavior on color { ColorAnimation { duration: 100 } }
                        Behavior on scale { NumberAnimation { duration: 110; easing.type: Easing.OutCubic } }
                        Row {
                            anchors.centerIn: parent
                            spacing: 10
                            Text {
                                anchors.verticalCenter: parent.verticalCenter
                                text: ""
                                color: quitNavArea.pressed ? Theme.colDark : Theme.colRed
                                font.family: Theme.uiFont
                                font.pixelSize: 22
                            }
                            Text {
                                anchors.verticalCenter: parent.verticalCenter
                                text: "Quit"
                                color: quitNavArea.pressed ? Theme.colDark : Theme.colRed
                                font.family: Theme.uiFont
                                font.pixelSize: 17
                                font.bold: true
                            }
                        }
                        MouseArea {
                            id: quitNavArea
                            anchors.fill: parent
                            onClicked: {
                                qsRoot.closeRequested();
                                qsRoot.actionRequested(["sh", "-c", "nohup \"$HOME/.config/quickshell/quit-wayland.sh\" >/dev/null 2>&1 &"]);
                            }
                        }
                    }
                }
            }
        }
    }
}
