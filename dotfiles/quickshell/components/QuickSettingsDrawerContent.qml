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

    signal closeRequested()
    signal openWidgetsRequested()
    signal openNotifsRequested()
    signal setVolumeRequested(int pct)
    signal toggleMuteRequested()
    signal actionRequested(var cmd)

    property int _pendingVol: -1

    anchors.fill: parent
    clip: true

    onOpenChanged: {
        if (!open) {
            qsBg.swipeX = 0;
        }
    }

    Timer {
        id: volApplyTimer
        interval: 80
        repeat: false
        onTriggered: {
            if (qsRoot._pendingVol >= 0) {
                qsRoot.setVolumeRequested(qsRoot._pendingVol);
            }
        }
    }

    function queueVolume(pct) {
        const clamped = Math.max(0, Math.min(100, Math.round(pct)));
        qsRoot._pendingVol = clamped;
        volApplyTimer.restart();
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
        layer.enabled: true

        Behavior on x {
            enabled: !qsDrag.active
            NumberAnimation { duration: 180; easing.type: Easing.OutCubic }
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
            anchors.margins: 28
            contentWidth: width
            contentHeight: qsCol.implicitHeight
            clip: true
            boundsBehavior: Flickable.StopAtBounds
            interactive: contentHeight > height

            ColumnLayout {
                id: qsCol
                width: parent.width
                spacing: 18

                // 1. Header Row (One UI Style Title + Live Status Chip + Collapse)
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
                            font.pixelSize: 32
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
                        implicitWidth: statusChipRow.implicitWidth + 24
                        height: 44
                        radius: 16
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
                                font.pixelSize: 15
                                font.bold: true
                            }

                            Rectangle {
                                visible: qsRoot.clockText.length > 0 && qsRoot.batPct >= 0
                                anchors.verticalCenter: parent.verticalCenter
                                width: 1
                                height: 18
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
                                    font.pixelSize: 16
                                }
                                Text {
                                    anchors.verticalCenter: parent.verticalCenter
                                    text: qsRoot.batPct + "%" + (qsRoot.tempC >= 0 ? (" · " + qsRoot.tempC.toFixed(0) + "°C") : "")
                                    color: Theme.colText
                                    font.family: Theme.uiFont
                                    font.pixelSize: 15
                                    font.bold: true
                                }
                            }
                        }
                    }

                    CollapseButton {
                        onClicked: qsRoot.closeRequested()
                    }
                }

                // 2. Hero 2-Column Connectivity Pills (Wi-Fi & Bluetooth)
                RowLayout {
                    Layout.fillWidth: true
                    spacing: 16

                    // Wi-Fi Hero Pill
                    Rectangle {
                        id: wifiHeroTile
                        Layout.fillWidth: true
                        Layout.preferredWidth: 1
                        height: 92
                        radius: 24
                        readonly property bool isActive: qsRoot.hub.wifiEnabled
                        color: wifiHeroArea.pressed
                            ? Theme.colSurface1
                            : (isActive ? Theme.colBlue : Theme.colSurface)
                        border.color: isActive ? Theme.colBlue : Theme.colSurface1
                        border.width: 1

                        Behavior on color { ColorAnimation { duration: 110 } }

                        MouseArea {
                            id: wifiHeroArea
                            anchors.fill: parent
                            anchors.rightMargin: 60
                            onClicked: qsRoot.hub.toggleWifi()
                        }

                        RowLayout {
                            anchors.fill: parent
                            anchors.leftMargin: 20
                            anchors.rightMargin: 14
                            spacing: 14

                            Rectangle {
                                width: 52
                                height: 52
                                radius: 26
                                color: wifiHeroTile.isActive ? Qt.rgba(0, 0, 0, 0.16) : Theme.colSurface1
                                Text {
                                    anchors.centerIn: parent
                                    text: wifiHeroTile.isActive ? "󰖩" : "󰖪"
                                    color: wifiHeroTile.isActive ? Theme.colDark : Theme.colSubtext
                                    font.family: Theme.uiFont
                                    font.pixelSize: 26
                                }
                            }

                            Column {
                                Layout.fillWidth: true
                                spacing: 3
                                Text {
                                    width: parent.width
                                    elide: Text.ElideRight
                                    text: "Wi-Fi"
                                    color: wifiHeroTile.isActive ? Theme.colDark : Theme.colText
                                    font.family: Theme.uiFont
                                    font.pixelSize: 19
                                    font.bold: true
                                }
                                Text {
                                    width: parent.width
                                    elide: Text.ElideRight
                                    text: qsRoot.hub.wifiOk
                                        ? (qsRoot.hub.wifiSsid.length > 0 ? qsRoot.hub.wifiSsid : "Connected")
                                        : (qsRoot.hub.wifiEnabled ? "On" : "Off")
                                    color: wifiHeroTile.isActive ? Qt.rgba(0.11, 0.11, 0.18, 0.85) : Theme.colSubtext
                                    font.family: Theme.uiFont
                                    font.pixelSize: 14
                                    font.bold: qsRoot.hub.wifiOk
                                }
                            }

                            Rectangle {
                                width: 44
                                height: 44
                                radius: 22
                                color: wifiGearArea.pressed
                                    ? Theme.colSurface1
                                    : (wifiHeroTile.isActive ? Qt.rgba(0, 0, 0, 0.12) : Theme.colSurface1)
                                Text {
                                    anchors.centerIn: parent
                                    text: "󰒓"
                                    color: wifiHeroTile.isActive ? Theme.colDark : Theme.colSubtext
                                    font.family: Theme.uiFont
                                    font.pixelSize: 20
                                }
                                MouseArea {
                                    id: wifiGearArea
                                    anchors.fill: parent
                                    onClicked: qsRoot.hub.openWifiSettings()
                                }
                            }
                        }
                    }

                    // Bluetooth Hero Pill
                    Rectangle {
                        id: btHeroTile
                        Layout.fillWidth: true
                        Layout.preferredWidth: 1
                        height: 92
                        radius: 24
                        readonly property bool isActive: qsRoot.hub.bluetoothEnabled
                        color: btHeroArea.pressed
                            ? Theme.colSurface1
                            : (isActive ? Theme.colBlue : Theme.colSurface)
                        border.color: isActive ? Theme.colBlue : Theme.colSurface1
                        border.width: 1

                        Behavior on color { ColorAnimation { duration: 110 } }

                        MouseArea {
                            id: btHeroArea
                            anchors.fill: parent
                            anchors.rightMargin: 60
                            onClicked: qsRoot.hub.toggleBluetooth()
                        }

                        RowLayout {
                            anchors.fill: parent
                            anchors.leftMargin: 20
                            anchors.rightMargin: 14
                            spacing: 14

                            Rectangle {
                                width: 52
                                height: 52
                                radius: 26
                                color: btHeroTile.isActive ? Qt.rgba(0, 0, 0, 0.16) : Theme.colSurface1
                                Text {
                                    anchors.centerIn: parent
                                    text: btHeroTile.isActive ? "󰂯" : "󰂲"
                                    color: btHeroTile.isActive ? Theme.colDark : Theme.colSubtext
                                    font.family: Theme.uiFont
                                    font.pixelSize: 26
                                }
                            }

                            Column {
                                Layout.fillWidth: true
                                spacing: 3
                                Text {
                                    width: parent.width
                                    elide: Text.ElideRight
                                    text: "Bluetooth"
                                    color: btHeroTile.isActive ? Theme.colDark : Theme.colText
                                    font.family: Theme.uiFont
                                    font.pixelSize: 19
                                    font.bold: true
                                }
                                Text {
                                    width: parent.width
                                    elide: Text.ElideRight
                                    text: qsRoot.hub.bluetoothConnected
                                        ? "Connected"
                                        : (qsRoot.hub.bluetoothEnabled ? "On" : "Off")
                                    color: btHeroTile.isActive ? Qt.rgba(0.11, 0.11, 0.18, 0.85) : Theme.colSubtext
                                    font.family: Theme.uiFont
                                    font.pixelSize: 14
                                    font.bold: qsRoot.hub.bluetoothConnected
                                }
                            }

                            Rectangle {
                                width: 44
                                height: 44
                                radius: 22
                                color: btGearArea.pressed
                                    ? Theme.colSurface1
                                    : (btHeroTile.isActive ? Qt.rgba(0, 0, 0, 0.12) : Theme.colSurface1)
                                Text {
                                    anchors.centerIn: parent
                                    text: "󰒓"
                                    color: btHeroTile.isActive ? Theme.colDark : Theme.colSubtext
                                    font.family: Theme.uiFont
                                    font.pixelSize: 20
                                }
                                MouseArea {
                                    id: btGearArea
                                    anchors.fill: parent
                                    onClicked: qsRoot.hub.openBluetoothSettings()
                                }
                            }
                        }
                    }
                }

                // 3. One UI 4-Tile Quick Toggles Row
                Rectangle {
                    Layout.fillWidth: true
                    implicitHeight: togglesRow.implicitHeight + 32
                    radius: 24
                    color: Theme.colSurface
                    border.color: Theme.colSurface1
                    border.width: 1

                    RowLayout {
                        id: togglesRow
                        anchors.fill: parent
                        anchors.margins: 16
                        spacing: 14

                        // Tile 1: Do Not Disturb
                        Item {
                            Layout.fillWidth: true
                            Layout.preferredWidth: 1
                            implicitHeight: 96
                            Column {
                                anchors.centerIn: parent
                                spacing: 8
                                Rectangle {
                                    anchors.horizontalCenter: parent.horizontalCenter
                                    width: 62
                                    height: 62
                                    radius: 31
                                    color: dndTileArea.pressed
                                        ? Theme.colSurface1
                                        : (qsRoot.hub.focusDnd ? Theme.colMauve : Theme.colSurface1)
                                    Text {
                                        anchors.centerIn: parent
                                        text: qsRoot.hub.focusDnd ? "󰂛" : "󰂚"
                                        color: qsRoot.hub.focusDnd ? Theme.colDark : Theme.colText
                                        font.family: Theme.uiFont
                                        font.pixelSize: 26
                                    }
                                }
                                Text {
                                    anchors.horizontalCenter: parent.horizontalCenter
                                    text: qsRoot.hub.focusDnd ? "DND On" : "DND Off"
                                    color: qsRoot.hub.focusDnd ? Theme.colMauve : Theme.colSubtext
                                    font.family: Theme.uiFont
                                    font.pixelSize: 13
                                    font.bold: qsRoot.hub.focusDnd
                                }
                            }
                            MouseArea {
                                id: dndTileArea
                                anchors.fill: parent
                                onClicked: qsRoot.hub.toggleFocusDnd()
                            }
                        }

                        // Tile 2: Auto Brightness
                        Item {
                            Layout.fillWidth: true
                            Layout.preferredWidth: 1
                            implicitHeight: 96
                            Column {
                                anchors.centerIn: parent
                                spacing: 8
                                Rectangle {
                                    anchors.horizontalCenter: parent.horizontalCenter
                                    width: 62
                                    height: 62
                                    radius: 31
                                    color: autoBrightArea.pressed
                                        ? Theme.colSurface1
                                        : (qsRoot.hub.brightnessAuto ? Theme.colPeach : Theme.colSurface1)
                                    Text {
                                        anchors.centerIn: parent
                                        text: qsRoot.hub.brightnessAuto ? "󰃠" : "󰃞"
                                        color: qsRoot.hub.brightnessAuto ? Theme.colDark : Theme.colText
                                        font.family: Theme.uiFont
                                        font.pixelSize: 26
                                    }
                                }
                                Text {
                                    anchors.horizontalCenter: parent.horizontalCenter
                                    text: "Auto Bright"
                                    color: qsRoot.hub.brightnessAuto ? Theme.colPeach : Theme.colSubtext
                                    font.family: Theme.uiFont
                                    font.pixelSize: 13
                                    font.bold: qsRoot.hub.brightnessAuto
                                }
                            }
                            MouseArea {
                                id: autoBrightArea
                                anchors.fill: parent
                                onClicked: qsRoot.hub.setBrightnessAuto(!qsRoot.hub.brightnessAuto)
                            }
                        }

                        // Tile 3: Sound / Mute
                        Item {
                            Layout.fillWidth: true
                            Layout.preferredWidth: 1
                            implicitHeight: 96
                            Column {
                                anchors.centerIn: parent
                                spacing: 8
                                Rectangle {
                                    anchors.horizontalCenter: parent.horizontalCenter
                                    width: 62
                                    height: 62
                                    radius: 31
                                    color: muteTileArea.pressed
                                        ? Theme.colSurface1
                                        : (!qsRoot.muted ? Theme.colGreen : Theme.colRed)
                                    Text {
                                        anchors.centerIn: parent
                                        text: qsRoot.muted ? "󰝟" : "󰕾"
                                        color: Theme.colDark
                                        font.family: Theme.uiFont
                                        font.pixelSize: 26
                                    }
                                }
                                Text {
                                    anchors.horizontalCenter: parent.horizontalCenter
                                    text: qsRoot.muted ? "Muted" : "Sound On"
                                    color: qsRoot.muted ? Theme.colRed : Theme.colGreen
                                    font.family: Theme.uiFont
                                    font.pixelSize: 13
                                    font.bold: true
                                }
                            }
                            MouseArea {
                                id: muteTileArea
                                anchors.fill: parent
                                onClicked: qsRoot.toggleMuteRequested()
                            }
                        }

                        // Tile 4: Sleep Screen
                        Item {
                            Layout.fillWidth: true
                            Layout.preferredWidth: 1
                            implicitHeight: 96
                            Column {
                                anchors.centerIn: parent
                                spacing: 8
                                Rectangle {
                                    anchors.horizontalCenter: parent.horizontalCenter
                                    width: 62
                                    height: 62
                                    radius: 31
                                    color: sleepTileArea.pressed ? Theme.colBlue : Theme.colSurface1
                                    Text {
                                        anchors.centerIn: parent
                                        text: "󰒲"
                                        color: sleepTileArea.pressed ? Theme.colDark : Theme.colText
                                        font.family: Theme.uiFont
                                        font.pixelSize: 26
                                    }
                                }
                                Text {
                                    anchors.horizontalCenter: parent.horizontalCenter
                                    text: "Sleep"
                                    color: Theme.colSubtext
                                    font.family: Theme.uiFont
                                    font.pixelSize: 13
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

                // 4. One UI Dual Thick Pill Sliders (Brightness + Volume)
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
                        spacing: 14

                        // Brightness Slider
                        Rectangle {
                            id: brightnessSliderTrack
                            Layout.fillWidth: true
                            height: 60
                            radius: 30
                            color: Theme.colPopupBase
                            border.color: Theme.colSurface1
                            border.width: 1
                            clip: true

                            readonly property real ratio: Math.max(0, Math.min(1, qsRoot.hub.brightnessPct / 100.0))

                            Rectangle {
                                anchors.left: parent.left
                                anchors.top: parent.top
                                anchors.bottom: parent.bottom
                                width: Math.max(parent.height, parent.width * parent.ratio)
                                radius: parent.radius
                                color: Theme.colPeach

                                Behavior on width {
                                    enabled: !brightDragArea.pressed
                                    NumberAnimation { duration: 100; easing.type: Easing.OutCubic }
                                }
                            }

                            RowLayout {
                                anchors.fill: parent
                                anchors.leftMargin: 22
                                anchors.rightMargin: 22
                                spacing: 12

                                Text {
                                    text: "󰃠"
                                    color: brightnessSliderTrack.ratio > 0.14 ? Theme.colDark : Theme.colPeach
                                    font.family: Theme.uiFont
                                    font.pixelSize: 24
                                }

                                Text {
                                    Layout.fillWidth: true
                                    text: "Brightness"
                                    color: brightnessSliderTrack.ratio > 0.35 ? Theme.colDark : Theme.colText
                                    font.family: Theme.uiFont
                                    font.pixelSize: 16
                                    font.bold: true
                                }

                                Text {
                                    text: qsRoot.hub.brightnessPct + "%" + (qsRoot.hub.brightnessAuto ? " · AUTO" : "")
                                    color: brightnessSliderTrack.ratio > 0.88 ? Theme.colDark : Theme.colText
                                    font.family: Theme.uiFont
                                    font.pixelSize: 15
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

                        // Volume Slider
                        Rectangle {
                            id: volumeSliderTrack
                            Layout.fillWidth: true
                            height: 60
                            radius: 30
                            color: Theme.colPopupBase
                            border.color: Theme.colSurface1
                            border.width: 1
                            clip: true

                            readonly property int shownPct: (volDragArea.pressed || volApplyTimer.running) && qsRoot._pendingVol >= 0 ? qsRoot._pendingVol : qsRoot.volumePct
                            readonly property real ratio: Math.max(0, Math.min(1, shownPct / 100.0))

                            Rectangle {
                                anchors.left: parent.left
                                anchors.top: parent.top
                                anchors.bottom: parent.bottom
                                width: Math.max(parent.height, parent.width * parent.ratio)
                                radius: parent.radius
                                color: qsRoot.muted ? Theme.colRed : Theme.colGreen

                                Behavior on width {
                                    enabled: !volDragArea.pressed
                                    NumberAnimation { duration: 100; easing.type: Easing.OutCubic }
                                }
                            }

                            RowLayout {
                                anchors.fill: parent
                                anchors.leftMargin: 22
                                anchors.rightMargin: 22
                                spacing: 12

                                Text {
                                    text: qsRoot.muted ? "󰝟" : "󰕾"
                                    color: volumeSliderTrack.ratio > 0.14 ? Theme.colDark : (qsRoot.muted ? Theme.colRed : Theme.colGreen)
                                    font.family: Theme.uiFont
                                    font.pixelSize: 24
                                }

                                Text {
                                    Layout.fillWidth: true
                                    text: "Media Volume"
                                    color: volumeSliderTrack.ratio > 0.35 ? Theme.colDark : Theme.colText
                                    font.family: Theme.uiFont
                                    font.pixelSize: 16
                                    font.bold: true
                                }

                                Text {
                                    text: qsRoot.muted ? "MUTE" : (volumeSliderTrack.shownPct + "%")
                                    color: volumeSliderTrack.ratio > 0.88 ? Theme.colDark : Theme.colText
                                    font.family: Theme.uiFont
                                    font.pixelSize: 15
                                    font.bold: true
                                }
                            }

                            MouseArea {
                                id: volDragArea
                                anchors.fill: parent
                                anchors.leftMargin: 58
                                function applyAt(mx) {
                                    const fullX = mx + 58;
                                    const pct = Math.max(0, Math.min(100, Math.round((fullX / Math.max(1, volumeSliderTrack.width)) * 100)));
                                    qsRoot.queueVolume(pct);
                                }
                                onPressed: mouse => applyAt(mouse.x)
                                onPositionChanged: mouse => {
                                    if (pressed) applyAt(mouse.x);
                                }
                            }

                            MouseArea {
                                anchors.left: parent.left
                                anchors.top: parent.top
                                anchors.bottom: parent.bottom
                                width: 58
                                onClicked: qsRoot.toggleMuteRequested()
                            }
                        }
                    }
                }

                // 5. Compact One UI Media Output & Transport Card
                Rectangle {
                    Layout.fillWidth: true
                    height: 112
                    radius: 24
                    color: Theme.colSurface
                    border.color: Theme.colSurface1
                    border.width: 1

                    RowLayout {
                        anchors.fill: parent
                        anchors.margins: 18
                        spacing: 16

                        Rectangle {
                            width: 72
                            height: 72
                            radius: 16
                            color: Theme.colSurface1
                            clip: true

                            Text {
                                anchors.centerIn: parent
                                visible: qsRoot.hub.mediaArtPath.length === 0
                                text: "󰎈"
                                color: qsRoot.hub.mediaPlaying ? Theme.colBlue : Theme.colSubtext
                                font.family: Theme.uiFont
                                font.pixelSize: 32
                            }

                            Image {
                                anchors.fill: parent
                                visible: qsRoot.hub.mediaArtPath.length > 0 && status === Image.Ready
                                source: qsRoot.hub.mediaArtPath.length > 0 ? ("file://" + qsRoot.hub.mediaArtPath) : ""
                                fillMode: Image.PreserveAspectCrop
                                asynchronous: true
                                cache: false
                            }
                        }

                        Column {
                            Layout.fillWidth: true
                            spacing: 4
                            Text {
                                width: parent.width
                                elide: Text.ElideRight
                                text: qsRoot.hub.mediaApp
                                color: Theme.colBlue
                                font.family: Theme.uiFont
                                font.pixelSize: 13
                                font.bold: true
                            }
                            Text {
                                width: parent.width
                                elide: Text.ElideRight
                                text: qsRoot.hub.mediaTitle
                                color: Theme.colText
                                font.family: Theme.uiFont
                                font.pixelSize: 18
                                font.bold: true
                            }
                            Text {
                                width: parent.width
                                elide: Text.ElideRight
                                text: qsRoot.hub.mediaArtist
                                color: Theme.colSubtext
                                font.family: Theme.uiFont
                                font.pixelSize: 14
                            }
                        }

                        Row {
                            spacing: 10
                            Rectangle {
                                width: 48
                                height: 48
                                radius: 24
                                color: prevArea.pressed ? Theme.colSurface1 : Theme.colPopupBase
                                Text {
                                    anchors.centerIn: parent
                                    text: "󰒮"
                                    color: Theme.colText
                                    font.family: Theme.uiFont
                                    font.pixelSize: 22
                                }
                                MouseArea {
                                    id: prevArea
                                    anchors.fill: parent
                                    onClicked: qsRoot.hub.sendMediaAction("previous")
                                }
                            }
                            Rectangle {
                                width: 52
                                height: 52
                                radius: 26
                                color: playArea.pressed ? Theme.colSurface1 : Theme.colBlue
                                Text {
                                    anchors.centerIn: parent
                                    text: qsRoot.hub.mediaPlaying ? "󰏤" : "󰐊"
                                    color: Theme.colDark
                                    font.family: Theme.uiFont
                                    font.pixelSize: 24
                                }
                                MouseArea {
                                    id: playArea
                                    anchors.fill: parent
                                    onClicked: qsRoot.hub.sendMediaAction("play-pause")
                                }
                            }
                            Rectangle {
                                width: 48
                                height: 48
                                radius: 24
                                color: nextArea.pressed ? Theme.colSurface1 : Theme.colPopupBase
                                Text {
                                    anchors.centerIn: parent
                                    text: "󰒭"
                                    color: Theme.colText
                                    font.family: Theme.uiFont
                                    font.pixelSize: 22
                                }
                                MouseArea {
                                    id: nextArea
                                    anchors.fill: parent
                                    onClicked: qsRoot.hub.sendMediaAction("next")
                                }
                            }
                        }
                    }
                }

                // 6. Bottom Quick Navigation & Power Strip
                RowLayout {
                    Layout.fillWidth: true
                    spacing: 12

                    // Open Widgets Hub
                    Rectangle {
                        Layout.fillWidth: true
                        Layout.preferredWidth: 1
                        height: 60
                        radius: 20
                        color: widgetsNavArea.pressed ? Theme.colBlue : Theme.colSurface
                        border.color: Theme.colSurface1
                        border.width: 1
                        Row {
                            anchors.centerIn: parent
                            spacing: 8
                            Text {
                                anchors.verticalCenter: parent.verticalCenter
                                text: "󰀻"
                                color: widgetsNavArea.pressed ? Theme.colDark : Theme.colBlue
                                font.family: Theme.uiFont
                                font.pixelSize: 20
                            }
                            Text {
                                anchors.verticalCenter: parent.verticalCenter
                                text: "Widgets"
                                color: widgetsNavArea.pressed ? Theme.colDark : Theme.colText
                                font.family: Theme.uiFont
                                font.pixelSize: 15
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
                        height: 60
                        radius: 20
                        color: notifsNavArea.pressed ? Theme.colMauve : Theme.colSurface
                        border.color: Theme.colSurface1
                        border.width: 1
                        Row {
                            anchors.centerIn: parent
                            spacing: 8
                            Text {
                                anchors.verticalCenter: parent.verticalCenter
                                text: "󰂚"
                                color: notifsNavArea.pressed ? Theme.colDark : Theme.colMauve
                                font.family: Theme.uiFont
                                font.pixelSize: 20
                            }
                            Text {
                                anchors.verticalCenter: parent.verticalCenter
                                text: "Notifs" + (qsRoot.hub.notifItems.length > 0 ? (" (" + qsRoot.hub.notifItems.length + ")") : "")
                                color: notifsNavArea.pressed ? Theme.colDark : Theme.colText
                                font.family: Theme.uiFont
                                font.pixelSize: 15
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
                        height: 60
                        radius: 20
                        color: reloadNavArea.pressed ? Theme.colTeal : Theme.colSurface
                        border.color: Theme.colSurface1
                        border.width: 1
                        Row {
                            anchors.centerIn: parent
                            spacing: 8
                            Text {
                                anchors.verticalCenter: parent.verticalCenter
                                text: ""
                                color: reloadNavArea.pressed ? Theme.colDark : Theme.colTeal
                                font.family: Theme.uiFont
                                font.pixelSize: 18
                            }
                            Text {
                                anchors.verticalCenter: parent.verticalCenter
                                text: "Reload"
                                color: reloadNavArea.pressed ? Theme.colDark : Theme.colText
                                font.family: Theme.uiFont
                                font.pixelSize: 15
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
                        height: 60
                        radius: 20
                        color: quitNavArea.pressed ? Theme.colRed : Theme.colSurface
                        border.color: Theme.colRed
                        border.width: 1
                        Row {
                            anchors.centerIn: parent
                            spacing: 8
                            Text {
                                anchors.verticalCenter: parent.verticalCenter
                                text: ""
                                color: quitNavArea.pressed ? Theme.colDark : Theme.colRed
                                font.family: Theme.uiFont
                                font.pixelSize: 18
                            }
                            Text {
                                anchors.verticalCenter: parent.verticalCenter
                                text: "Quit"
                                color: quitNavArea.pressed ? Theme.colDark : Theme.colRed
                                font.family: Theme.uiFont
                                font.pixelSize: 15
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
