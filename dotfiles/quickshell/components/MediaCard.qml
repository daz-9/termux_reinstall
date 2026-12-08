import QtQuick
import QtQuick.Layouts

Rectangle {
    id: card
    required property var hub
    property bool expanded: false
    signal holdToggled()

    readonly property real baseHeight: spotifyCol.implicitHeight + 44
    implicitHeight: baseHeight
    radius: 20
    color: Theme.colSurface
    border.color: card.expanded ? Theme.colBlue : Theme.colSurface1
    border.width: 1

    MouseArea {
        anchors.fill: parent
        pressAndHoldInterval: 380
        onPressAndHold: card.holdToggled()
        onClicked: {
            if (card.expanded) card.holdToggled();
        }
    }

    // Compact view
    Column {
        id: spotifyCol
        visible: !card.expanded
        anchors.fill: parent
        anchors.leftMargin: 24
        anchors.rightMargin: 24
        anchors.topMargin: 22
        anchors.bottomMargin: 22
        spacing: 18

        Row {
            width: parent.width
            spacing: 20
            Rectangle {
                width: 112
                height: 112
                radius: 18
                color: artArea.pressed ? Theme.colBlue : Theme.colSurface1
                Image {
                    id: compactArtImg
                    anchors.fill: parent
                    source: hub.mediaArtPath.length > 0 ? ("file://" + hub.mediaArtPath) : ""
                    fillMode: Image.PreserveAspectCrop
                    asynchronous: true
                    cache: false
                    visible: status === Image.Ready
                }
                Text {
                    anchors.centerIn: parent
                    visible: compactArtImg.status !== Image.Ready
                    text: hub.mediaPackage.indexOf("spotify") >= 0 ? "󰓇" : "󰎄"
                    color: artArea.pressed ? Theme.colDark : (hub.mediaPackage.indexOf("spotify") >= 0 ? Theme.colGreen : (hub.mediaPlaying ? Theme.colBlue : Theme.colSubtext))
                    font.family: Theme.uiFont
                    font.pixelSize: 54
                }
                MouseArea {
                    id: artArea
                    z: 2
                    property bool _held: false
                    anchors.fill: parent
                    pressAndHoldInterval: 380
                    onPressed: _held = false
                    onPressAndHold: {
                        _held = true;
                        card.holdToggled();
                    }
                    onClicked: {
                        if (!_held) hub.refreshMedia();
                    }
                }
            }
            Column {
                width: parent.width - 132
                anchors.verticalCenter: parent.verticalCenter
                spacing: 6
                Text {
                    width: parent.width
                    elide: Text.ElideRight
                    text: hub.mediaApp.toUpperCase() + " · " + hub.mediaState
                    color: hub.mediaPlaying ? Theme.colGreen : (hub.mediaAvailable ? Theme.colBlue : Theme.colPeach)
                    font.family: Theme.uiFont
                    font.pixelSize: 16
                    font.bold: true
                }
                Text {
                    width: parent.width
                    elide: Text.ElideRight
                    text: hub.mediaTitle
                    color: Theme.colText
                    font.family: Theme.uiFont
                    font.pixelSize: 27
                    font.bold: true
                }
                Text {
                    width: parent.width
                    elide: Text.ElideRight
                    text: hub.mediaArtist + (hub.mediaAlbum.length > 0 ? " · " + hub.mediaAlbum : "")
                    color: Theme.colSubtext
                    font.family: Theme.uiFont
                    font.pixelSize: 22
                }
            }
        }

        Column {
            width: parent.width
            spacing: 8
            Rectangle {
                width: parent.width
                height: 10
                radius: 5
                color: Theme.colSurface1
                Rectangle {
                    width: hub.mediaPlaying
                        ? parent.width * Math.min(1.0, Math.max(0.08, (hub.mediaPosSec % 240) / 240.0))
                        : (hub.mediaPosSec > 0 ? parent.width * Math.min(1.0, Math.max(0.08, (hub.mediaPosSec % 240) / 240.0)) : 0)
                    height: parent.height
                    radius: 5
                    color: hub.mediaPlaying ? Theme.colGreen : Theme.colBlue
                }
            }
            RowLayout {
                width: parent.width
                Text {
                    text: hub.mediaPosText
                    color: Theme.colSubtext
                    font.family: Theme.uiFont
                    font.pixelSize: 19
                    font.bold: true
                }
                Item { Layout.fillWidth: true }
                Text {
                    text: hub.mediaPlaying ? "Playing" : (hub.mediaState === "PAUSED" ? "Paused" : hub.mediaApp)
                    color: Theme.colSubtext
                    font.family: Theme.uiFont
                    font.pixelSize: 19
                    font.bold: true
                }
            }
        }

        Row {
            anchors.horizontalCenter: parent.horizontalCenter
            spacing: 32
            Rectangle {
                anchors.verticalCenter: parent.verticalCenter
                width: 76
                height: 76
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
                    font.pixelSize: 36
                }
                MouseArea {
                    id: prevArea
                    property bool _held: false
                    anchors.fill: parent
                    anchors.margins: -8
                    pressAndHoldInterval: 380
                    onPressed: _held = false
                    onPressAndHold: {
                        _held = true;
                        card.holdToggled();
                    }
                    onClicked: {
                        if (!_held) hub.sendMediaAction("previous");
                    }
                }
            }
            Rectangle {
                width: 86
                height: 86
                radius: 43
                color: playArea.pressed ? Theme.colBlue : Theme.colPopupBase
                border.color: playArea.pressed ? Theme.colBlue : (hub.mediaPlaying ? Theme.colGreen : Theme.colBlue)
                border.width: 2
                scale: playArea.pressed ? 0.90 : 1.0
                Behavior on color { ColorAnimation { duration: 100 } }
                Behavior on border.color { ColorAnimation { duration: 150 } }
                Behavior on scale { NumberAnimation { duration: 110; easing.type: Easing.OutCubic } }
                Text {
                    anchors.centerIn: parent
                    text: hub.mediaPlaying ? "󰏤" : "󰐊"
                    color: playArea.pressed ? Theme.colDark : (hub.mediaPlaying ? Theme.colGreen : Theme.colBlue)
                    font.family: Theme.uiFont
                    font.pixelSize: 40
                }
                MouseArea {
                    id: playArea
                    property bool _held: false
                    anchors.fill: parent
                    anchors.margins: -8
                    pressAndHoldInterval: 380
                    onPressed: _held = false
                    onPressAndHold: {
                        _held = true;
                        card.holdToggled();
                    }
                    onClicked: {
                        if (!_held) hub.sendMediaAction("play-pause");
                    }
                }
            }
            Rectangle {
                anchors.verticalCenter: parent.verticalCenter
                width: 76
                height: 76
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
                    font.pixelSize: 36
                }
                MouseArea {
                    id: nextArea
                    property bool _held: false
                    anchors.fill: parent
                    anchors.margins: -8
                    pressAndHoldInterval: 380
                    onPressed: _held = false
                    onPressAndHold: {
                        _held = true;
                        card.holdToggled();
                    }
                    onClicked: {
                        if (!_held) hub.sendMediaAction("next");
                    }
                }
            }
        }
    }

    // Expanded view (fills lower part)
    ColumnLayout {
        visible: card.expanded
        anchors.fill: parent
        anchors.margins: 28
        spacing: 24

        RowLayout {
            Layout.fillWidth: true
            Text {
                text: hub.mediaApp.toUpperCase() + " · " + hub.mediaState
                color: hub.mediaPlaying ? Theme.colGreen : (hub.mediaAvailable ? Theme.colBlue : Theme.colPeach)
                font.family: Theme.uiFont
                font.pixelSize: 20
                font.bold: true
            }
            Item { Layout.fillWidth: true }
            CollapseButton {
                onClicked: card.holdToggled()
            }
        }

        Item { Layout.fillHeight: true }

        Rectangle {
            Layout.alignment: Qt.AlignHCenter
            width: 196
            height: 196
            radius: 24
            color: expArtArea.pressed ? Theme.colBlue : Theme.colPopupBase
            border.color: hub.mediaPlaying ? Theme.colGreen : Theme.colSurface1
            border.width: 2
            Image {
                id: expArtImg
                anchors.fill: parent
                source: hub.mediaArtPath.length > 0 ? ("file://" + hub.mediaArtPath) : ""
                fillMode: Image.PreserveAspectCrop
                asynchronous: true
                cache: false
                visible: status === Image.Ready
            }
            Text {
                anchors.centerIn: parent
                visible: expArtImg.status !== Image.Ready
                text: hub.mediaPackage.indexOf("spotify") >= 0 ? "󰓇" : "󰎄"
                color: expArtArea.pressed ? Theme.colDark : (hub.mediaPackage.indexOf("spotify") >= 0 ? Theme.colGreen : (hub.mediaPlaying ? Theme.colBlue : Theme.colSubtext))
                font.family: Theme.uiFont
                font.pixelSize: 96
            }
            MouseArea {
                id: expArtArea
                z: 2
                property bool _held: false
                anchors.fill: parent
                pressAndHoldInterval: 380
                onPressed: _held = false
                onPressAndHold: {
                    _held = true;
                    card.holdToggled();
                }
                onClicked: {
                    if (!_held) hub.refreshMedia();
                }
            }
        }

        Column {
            Layout.fillWidth: true
            spacing: 10
            Text {
                width: parent.width
                horizontalAlignment: Text.AlignHCenter
                wrapMode: Text.WordWrap
                maximumLineCount: 2
                elide: Text.ElideRight
                text: hub.mediaTitle
                color: Theme.colText
                font.family: Theme.uiFont
                font.pixelSize: 34
                font.bold: true
            }
            Text {
                width: parent.width
                horizontalAlignment: Text.AlignHCenter
                elide: Text.ElideRight
                text: hub.mediaArtist
                color: Theme.colSubtext
                font.family: Theme.uiFont
                font.pixelSize: 24
            }
            Text {
                visible: hub.mediaAlbum.length > 0
                width: parent.width
                horizontalAlignment: Text.AlignHCenter
                elide: Text.ElideRight
                text: hub.mediaAlbum
                color: Theme.colBlue
                font.family: Theme.uiFont
                font.pixelSize: 20
            }
        }

        Column {
            Layout.fillWidth: true
            spacing: 10
            Rectangle {
                width: parent.width
                height: 14
                radius: 7
                color: Theme.colSurface1
                Rectangle {
                    width: hub.mediaPlaying
                        ? parent.width * Math.min(1.0, Math.max(0.08, (hub.mediaPosSec % 240) / 240.0))
                        : (hub.mediaPosSec > 0 ? parent.width * Math.min(1.0, Math.max(0.08, (hub.mediaPosSec % 240) / 240.0)) : 0)
                    height: parent.height
                    radius: 7
                    color: hub.mediaPlaying ? Theme.colGreen : Theme.colBlue
                }
            }
            RowLayout {
                width: parent.width
                Text {
                    text: hub.mediaPosText
                    color: Theme.colSubtext
                    font.family: Theme.uiFont
                    font.pixelSize: 20
                    font.bold: true
                }
                Item { Layout.fillWidth: true }
                Text {
                    text: hub.mediaPlaying ? "Playing" : (hub.mediaState === "PAUSED" ? "Paused" : hub.mediaApp)
                    color: Theme.colSubtext
                    font.family: Theme.uiFont
                    font.pixelSize: 20
                    font.bold: true
                }
            }
        }

        Row {
            Layout.alignment: Qt.AlignHCenter
            spacing: 42
            Rectangle {
                anchors.verticalCenter: parent.verticalCenter
                width: 96
                height: 96
                radius: 26
                color: expPrevArea.pressed ? Theme.colBlue : Theme.colPopupBase
                border.color: expPrevArea.pressed ? Theme.colBlue : Theme.colSurface1
                border.width: 1
                scale: expPrevArea.pressed ? 0.90 : 1.0
                Behavior on color { ColorAnimation { duration: 100 } }
                Behavior on scale { NumberAnimation { duration: 110; easing.type: Easing.OutCubic } }
                Text {
                    anchors.centerIn: parent
                    text: "󰒮"
                    color: expPrevArea.pressed ? Theme.colDark : Theme.colText
                    font.family: Theme.uiFont
                    font.pixelSize: 46
                }
                MouseArea {
                    id: expPrevArea
                    property bool _held: false
                    anchors.fill: parent
                    anchors.margins: -8
                    pressAndHoldInterval: 380
                    onPressed: _held = false
                    onPressAndHold: {
                        _held = true;
                        card.holdToggled();
                    }
                    onClicked: {
                        if (!_held) hub.sendMediaAction("previous");
                    }
                }
            }
            Rectangle {
                width: 112
                height: 112
                radius: 56
                color: expPlayArea.pressed ? Theme.colBlue : Theme.colPopupBase
                border.color: expPlayArea.pressed ? Theme.colBlue : (hub.mediaPlaying ? Theme.colGreen : Theme.colBlue)
                border.width: 2
                scale: expPlayArea.pressed ? 0.90 : 1.0
                Behavior on color { ColorAnimation { duration: 100 } }
                Behavior on border.color { ColorAnimation { duration: 150 } }
                Behavior on scale { NumberAnimation { duration: 110; easing.type: Easing.OutCubic } }
                Text {
                    anchors.centerIn: parent
                    text: hub.mediaPlaying ? "󰏤" : "󰐊"
                    color: expPlayArea.pressed ? Theme.colDark : (hub.mediaPlaying ? Theme.colGreen : Theme.colBlue)
                    font.family: Theme.uiFont
                    font.pixelSize: 50
                }
                MouseArea {
                    id: expPlayArea
                    property bool _held: false
                    anchors.fill: parent
                    anchors.margins: -8
                    pressAndHoldInterval: 380
                    onPressed: _held = false
                    onPressAndHold: {
                        _held = true;
                        card.holdToggled();
                    }
                    onClicked: {
                        if (!_held) hub.sendMediaAction("play-pause");
                    }
                }
            }
            Rectangle {
                anchors.verticalCenter: parent.verticalCenter
                width: 96
                height: 96
                radius: 26
                color: expNextArea.pressed ? Theme.colBlue : Theme.colPopupBase
                border.color: expNextArea.pressed ? Theme.colBlue : Theme.colSurface1
                border.width: 1
                scale: expNextArea.pressed ? 0.90 : 1.0
                Behavior on color { ColorAnimation { duration: 100 } }
                Behavior on scale { NumberAnimation { duration: 110; easing.type: Easing.OutCubic } }
                Text {
                    anchors.centerIn: parent
                    text: "󰒭"
                    color: expNextArea.pressed ? Theme.colDark : Theme.colText
                    font.family: Theme.uiFont
                    font.pixelSize: 46
                }
                MouseArea {
                    id: expNextArea
                    property bool _held: false
                    anchors.fill: parent
                    anchors.margins: -8
                    pressAndHoldInterval: 380
                    onPressed: _held = false
                    onPressAndHold: {
                        _held = true;
                        card.holdToggled();
                    }
                    onClicked: {
                        if (!_held) hub.sendMediaAction("next");
                    }
                }
            }
        }

        Item { Layout.fillHeight: true }
    }
}
