import QtQuick
import QtQuick.Controls
import QtQuick.Controls.Material
import QtQuick.Layouts

ApplicationWindow {
    id: win

    width: 1120
    height: 820
    minimumWidth: 880
    minimumHeight: 500
    visible: true
    title: qsTr("Rime Input Console")
    color: theme.background

    Material.theme: theme.dark ? Material.Dark : Material.Light
    Material.accent: theme.accent
    Material.roundedScale: theme.radius

    property bool helpVisible: false

    Shortcut { sequence: "Ctrl+Q"; context: Qt.ApplicationShortcut; onActivated: Qt.quit() }
    Shortcut { sequence: "F1"; context: Qt.ApplicationShortcut; onActivated: win.helpVisible = !win.helpVisible }
    Shortcut { sequence: "Escape"; enabled: win.helpVisible; context: Qt.ApplicationShortcut; onActivated: win.helpVisible = false }
    Shortcut { sequences: [StandardKey.Undo]; context: Qt.ApplicationShortcut; onActivated: backend.undo() }
    Shortcut { sequences: [StandardKey.Redo]; context: Qt.ApplicationShortcut; onActivated: backend.redo() }

    onActiveChanged: if (active) pad.forceActiveFocus()

    Item {
        anchors.fill: parent
        LayoutMirroring.enabled: Qt.application.layoutDirection === Qt.RightToLeft
        LayoutMirroring.childrenInherit: true

        ColumnLayout {
            anchors.fill: parent
            anchors.margins: 20
            spacing: 14

            // Header -------------------------------------------------------
            RowLayout {
                Layout.fillWidth: true
                spacing: 12

                Rectangle {
                    implicitWidth: 46
                    implicitHeight: 46
                    radius: Math.min(12, Math.max(0, theme.radius))
                    color: theme.accent

                    Text {
                        anchors.centerIn: parent
                        text: "中"
                        color: theme.accentForeground
                        font.pixelSize: 24
                        font.weight: Font.Bold
                    }
                }

                ColumnLayout {
                    spacing: 1

                    Text {
                        text: qsTr("Rime Input Console")
                        color: theme.foreground
                        font.pixelSize: 21
                        font.weight: Font.DemiBold
                    }

                    Text {
                        visible: win.width >= 1000
                        text: qsTr("Omarchy · Rime engine console for Wayland and X11")
                        color: theme.muted
                        font.pixelSize: 12
                    }
                }

                Item { Layout.fillWidth: true }

                Pill {
                    label: backend.ready ? "librime " + backend.engineVersion : qsTr("Not ready")
                    dotColor: backend.ready ? theme.accent : theme.muted
                }

                Pill {
                    label: backend.sessionLabel
                    dotColor: theme.muted
                }

                Button {
                    text: "?"
                    flat: true
                    focusPolicy: Qt.NoFocus
                    implicitWidth: 36
                    implicitHeight: 32
                    font.pixelSize: 15
                    onClicked: win.helpVisible = true
                }
            }

            // Body ---------------------------------------------------------
            ScrollView {
                id: bodyScroll

                Layout.fillWidth: true
                Layout.fillHeight: true
                clip: true
                ScrollBar.horizontal.policy: ScrollBar.AlwaysOff
                ScrollBar.vertical.policy: ScrollBar.AsNeeded

                ColumnLayout {
                    Layout.fillWidth: true
                    spacing: 14

                    // ===== Composition =====
                    Panel {
                        Layout.fillWidth: true
                        Layout.preferredHeight: 300
                        heading: qsTr("Composition")
                        note: backend.schemaName

                        Item {
                            id: pad
                            Layout.fillWidth: true
                            Layout.fillHeight: true
                            Layout.minimumHeight: 130

                            focus: true
                            activeFocusOnTab: false

                            Keys.onPressed: (event) => {
                                if (win.helpVisible) {
                                    event.accepted = false
                                    return
                                }
                                if (!event.isAutoRepeat)
                                    backend.pressKey(event.key, event.text, event.modifiers)
                                event.accepted = true
                            }

                            Rectangle {
                                anchors.fill: parent
                                color: theme.input
                                radius: Math.min(8, Math.max(0, theme.radius))
                                border.width: 1
                                border.color: pad.activeFocus ? theme.accent : theme.border
                            }

                            ColumnLayout {
                                anchors.fill: parent
                                anchors.margins: 18
                                spacing: 10

                                RowLayout {
                                    Layout.fillWidth: true
                                    spacing: 2

                                    Text {
                                        visible: backend.preedit !== ""
                                        text: backend.preedit
                                        color: theme.foreground
                                        font.pixelSize: 34
                                        font.weight: Font.Medium
                                    }

                                    Rectangle {
                                        visible: backend.composing
                                        Layout.preferredWidth: 2
                                        Layout.preferredHeight: 34
                                        color: theme.accent
                                        Layout.alignment: Qt.AlignVCenter

                                        SequentialAnimation on opacity {
                                            running: backend.composing
                                            loops: Animation.Infinite
                                            NumberAnimation { to: 0; duration: 480; easing.type: Easing.InOutQuad }
                                            NumberAnimation { to: 1; duration: 480; easing.type: Easing.InOutQuad }
                                        }
                                    }

                                    Item { Layout.fillWidth: true }

                                    Text {
                                        visible: backend.asciiMode
                                        text: qsTr("ASCII mode")
                                        color: theme.muted
                                        font.pixelSize: 12
                                    }
                                }

                                Text {
                                    visible: backend.preedit === ""
                                    Layout.fillWidth: true
                                    text: qsTr("Type pinyin, bopomofo, cangjie, or your schema's input here")
                                    color: theme.muted
                                    font.pixelSize: 20
                                    wrapMode: Text.Wrap
                                }

                                Item { Layout.fillHeight: true }

                                Text {
                                    Layout.fillWidth: true
                                    text: backend.ready
                                          ? qsTr("Space commits · 1–9 selects · ← → changes pages · Esc clears")
                                          : backend.engineError
                                    color: theme.muted
                                    font.pixelSize: 12
                                    wrapMode: Text.Wrap
                                }
                            }

                            TapHandler {
                                onTapped: pad.forceActiveFocus()
                            }
                        }

                        // Candidates row
                        RowLayout {
                            Layout.fillWidth: true
                            Layout.preferredHeight: 64
                            spacing: 6

                            ToolButton {
                                text: "‹"
                                focusPolicy: Qt.NoFocus
                                enabled: backend.candidates.length > 0
                                onClicked: {
                                    backend.previousPage()
                                    pad.forceActiveFocus()
                                }
                            }

                            ListView {
                                id: candidateList

                                Layout.fillWidth: true
                                Layout.fillHeight: true
                                orientation: ListView.Horizontal
                                spacing: 8
                                clip: true
                                interactive: false
                                model: backend.candidates

                                delegate: Item {
                                    required property int index
                                    required property var modelData

                                    width: Math.max(84, tileRow.implicitWidth + 34)
                                    height: candidateList.height

                                    Rectangle {
                                        id: tile

                                        anchors.centerIn: parent
                                        width: parent.width - 2
                                        height: 56
                                        radius: Math.min(6, Math.max(0, theme.radius))
                                        color: index === backend.highlightedCandidate ? theme.accent : theme.input
                                        border.width: index === backend.highlightedCandidate ? 0 : 1
                                        border.color: theme.border

                                        RowLayout {
                                            id: tileRow

                                            anchors.centerIn: parent
                                            spacing: 7

                                            Text {
                                                text: modelData.label
                                                color: index === backend.highlightedCandidate ? theme.accentForeground : theme.muted
                                                font.pixelSize: 11
                                                opacity: 0.8
                                            }

                                            Text {
                                                text: modelData.text
                                                color: index === backend.highlightedCandidate ? theme.accentForeground : theme.foreground
                                                font.pixelSize: 20
                                                font.weight: Font.Medium
                                            }

                                            Text {
                                                visible: modelData.comment !== ""
                                                text: modelData.comment
                                                color: index === backend.highlightedCandidate ? theme.accentForeground : theme.muted
                                                font.pixelSize: 11
                                                opacity: 0.75
                                                elide: Text.ElideRight
                                                Layout.maximumWidth: 120
                                            }
                                        }

                                        MouseArea {
                                            anchors.fill: parent
                                            hoverEnabled: true
                                            cursorShape: Qt.PointingHandCursor
                                            onClicked: {
                                                backend.selectCandidate(index)
                                                pad.forceActiveFocus()
                                            }
                                        }
                                    }
                                }
                            }

                            ToolButton {
                                text: "›"
                                focusPolicy: Qt.NoFocus
                                enabled: backend.candidates.length > 0
                                onClicked: {
                                    backend.nextPage()
                                    pad.forceActiveFocus()
                                }
                            }
                        }
                    }

                    // ===== Committed text =====
                    Panel {
                        Layout.fillWidth: true
                        Layout.preferredHeight: 200
                        heading: qsTr("Committed text")
                        note: backend.committedText.length > 0
                              ? qsTr("%n characters", "", backend.committedText.length)
                              : ""

                        Rectangle {
                            Layout.fillWidth: true
                            Layout.fillHeight: true
                            color: theme.input
                            radius: Math.min(6, Math.max(0, theme.radius))
                            border.width: 1
                            border.color: theme.border

                            Flickable {
                                id: outputFlick

                                anchors.fill: parent
                                anchors.margins: 12
                                contentWidth: width
                                contentHeight: outputText.height
                                clip: true

                                Text {
                                    id: outputText

                                    width: outputFlick.width
                                    text: backend.committedText.length > 0
                                          ? backend.committedText
                                          : qsTr("Nothing committed yet. Type above and press Space.")
                                    color: backend.committedText.length > 0 ? theme.foreground : theme.muted
                                    font.pixelSize: 15
                                    lineHeight: 1.35
                                    wrapMode: Text.WrapAnywhere
                                }

                                ScrollBar.vertical: ScrollBar {}
                            }
                        }

                        RowLayout {
                            Layout.fillWidth: true
                            spacing: 2

                            Item { Layout.fillWidth: true }

                            Button {
                                text: qsTr("Undo")
                                flat: true
                                focusPolicy: Qt.NoFocus
                                font.pixelSize: 11
                                Layout.minimumWidth: 54
                                Layout.preferredWidth: 54
                                enabled: backend.canUndo
                                onClicked: backend.undo()
                            }

                            Button {
                                text: qsTr("Redo")
                                flat: true
                                focusPolicy: Qt.NoFocus
                                font.pixelSize: 11
                                Layout.minimumWidth: 54
                                Layout.preferredWidth: 54
                                enabled: backend.canRedo
                                onClicked: backend.redo()
                            }

                            Button {
                                text: qsTr("Copy")
                                flat: true
                                focusPolicy: Qt.NoFocus
                                font.pixelSize: 11
                                Layout.minimumWidth: 54
                                Layout.preferredWidth: 54
                                enabled: backend.committedText.length > 0
                                onClicked: backend.copyText()
                            }

                            Button {
                                text: qsTr("Clear")
                                flat: true
                                focusPolicy: Qt.NoFocus
                                font.pixelSize: 11
                                Layout.minimumWidth: 54
                                Layout.preferredWidth: 54
                                enabled: backend.committedText.length > 0
                                onClicked: backend.clearText()
                            }
                        }
                    }

                    // ===== Schemas + Options (side by side) =====
                    RowLayout {
                        Layout.fillWidth: true
                        Layout.preferredHeight: 240
                        spacing: 14

                        Panel {
                            Layout.fillWidth: true
                            Layout.fillHeight: true
                            Layout.preferredWidth: 340
                            heading: qsTr("Schemas")
                            note: backend.schemas.length > 0
                                  ? qsTr("%n available", "", backend.schemas.length)
                                  : ""

                            ListView {
                                id: schemaList

                                Layout.fillWidth: true
                                Layout.fillHeight: true
                                Layout.minimumHeight: 120
                                clip: true
                                spacing: 4
                                model: backend.schemas
                                focusPolicy: Qt.NoFocus

                                ScrollBar.vertical: ScrollBar {}

                                delegate: Rectangle {
                                    required property int index
                                    required property var modelData

                                    width: schemaList.width
                                    height: 38
                                    radius: Math.min(5, Math.max(0, theme.radius))
                                    color: modelData.id === backend.currentSchemaId ? theme.input : "transparent"
                                    border.width: modelData.id === backend.currentSchemaId ? 1 : 0
                                    border.color: theme.accent

                                    RowLayout {
                                        anchors.fill: parent
                                        anchors.leftMargin: 10
                                        anchors.rightMargin: 10
                                        spacing: 8

                                        Rectangle {
                                            implicitWidth: 7
                                            implicitHeight: 7
                                            radius: 3.5
                                            Layout.alignment: Qt.AlignVCenter
                                            color: modelData.id === backend.currentSchemaId ? theme.accent : theme.border
                                        }

                                        Text {
                                            Layout.fillWidth: true
                                            text: modelData.name
                                            color: theme.foreground
                                            font.pixelSize: 14
                                            font.weight: modelData.id === backend.currentSchemaId ? Font.DemiBold : Font.Normal
                                            elide: Text.ElideRight
                                        }

                                        Text {
                                            text: modelData.id
                                            color: theme.muted
                                            font.pixelSize: 10
                                            elide: Text.ElideRight
                                            Layout.maximumWidth: 120
                                            Layout.minimumWidth: 60
                                        }
                                    }

                                    MouseArea {
                                        anchors.fill: parent
                                        cursorShape: Qt.PointingHandCursor
                                        onClicked: {
                                            backend.selectSchema(modelData.id)
                                            pad.forceActiveFocus()
                                        }
                                    }
                                }
                            }
                        }

                        Panel {
                            Layout.fillWidth: true
                            Layout.fillHeight: true
                            Layout.preferredWidth: 340
                            heading: qsTr("Options")

                            RowLayout {
                                Layout.fillWidth: true

                                Text {
                                    Layout.fillWidth: true
                                    Layout.alignment: Qt.AlignVCenter
                                    text: qsTr("Chinese mode")
                                    color: theme.foreground
                                    font.pixelSize: 13
                                }

                                Switch {
                                    checked: !backend.asciiMode
                                    enabled: backend.ready && !backend.deploying
                                    focusPolicy: Qt.NoFocus
                                    Layout.alignment: Qt.AlignVCenter
                                    onToggled: backend.setAsciiMode(!checked)
                                }
                            }

                            RowLayout {
                                Layout.fillWidth: true

                                Text {
                                    text: qsTr("Current schema")
                                    color: theme.muted
                                    font.pixelSize: 11
                                }

                                Item { Layout.fillWidth: true }

                                Text {
                                    Layout.maximumWidth: 210
                                    Layout.minimumWidth: 80
                                    text: backend.schemaName
                                    color: theme.foreground
                                    font.pixelSize: 12
                                    elide: Text.ElideRight
                                }
                            }

                            // The font of the Quickshell bar widget.  The widget
                            // is a separate program, the console writes the
                            // choice to a small JSON file it watches.
                            RowLayout {
                                Layout.fillWidth: true
                                spacing: 8

                                Text {
                                    text: qsTr("Bar font")
                                    color: theme.muted
                                    font.pixelSize: 11
                                }

                                Item { Layout.fillWidth: true }

                                ComboBox {
                                    id: barFontFamily
                                    Layout.preferredWidth: 150
                                    Layout.minimumWidth: 90
                                    focusPolicy: Qt.NoFocus
                                    font.pixelSize: 11
                                    model: [""] + backend.fontFamilies
                                    textRole: "modelData"
                                    displayText: currentIndex === 0 ? qsTr("Theme font") : currentText
                                    currentIndex: {
                                        if (backend.barFontFamily === "")
                                            return 0
                                        var index = model.indexOf(backend.barFontFamily)
                                        return index < 0 ? 0 : index
                                    }
                                    onActivated: backend.setBarFontFamily(currentIndex === 0 ? "" : currentText)
                                }

                                SpinBox {
                                    id: barFontSize
                                    Layout.preferredWidth: 82
                                    focusPolicy: Qt.NoFocus
                                    font.pixelSize: 11
                                    from: 0
                                    to: 32
                                    editable: true
                                    value: backend.barFontSize
                                    // 0 means: use the font size of the theme.
                                    textFromValue: function (value) {
                                        return value === 0 ? qsTr("Auto") : value
                                    }
                                    valueFromText: function (text) {
                                        var parsed = parseInt(text)
                                        return isNaN(parsed) ? 0 : parsed
                                    }
                                    onValueChanged: backend.setBarFontSize(value)
                                }

                                Button {
                                    text: qsTr("Reset")
                                    flat: true
                                    focusPolicy: Qt.NoFocus
                                    font.pixelSize: 11
                                    Layout.preferredWidth: 54
                                    Layout.preferredHeight: 30
                                    onClicked: backend.resetBarFont()
                                }
                            }

                            Text {
                                Layout.fillWidth: true
                                text: qsTr("The font of the candidates shown in the bar. The widget picks it up right away.")
                                color: theme.muted
                                font.pixelSize: 10
                                wrapMode: Text.Wrap
                            }

                            RowLayout {
                                Layout.fillWidth: true
                                spacing: 8

                                Button {
                                    text: backend.deploying ? qsTr("Deploying…") : qsTr("Redeploy")
                                    focusPolicy: Qt.NoFocus
                                    enabled: backend.ready && !backend.deploying
                                    font.pixelSize: 11
                                    onClicked: backend.redeploy()
                                }

                                BusyIndicator {
                                    running: backend.deploying
                                    visible: backend.deploying
                                    implicitWidth: 24
                                    implicitHeight: 24
                                }

                                Item { Layout.fillWidth: true }

                                Text {
                                    visible: backend.deploying
                                    text: qsTr("Rebuilding the user dictionary")
                                    color: theme.muted
                                    font.pixelSize: 10
                                }
                            }

                            RowLayout {
                                Layout.fillWidth: true
                                spacing: 6

                                Text {
                                    Layout.fillWidth: true
                                    Layout.alignment: Qt.AlignVCenter
                                    text: backend.userDataDir
                                    color: theme.muted
                                    font.pixelSize: 10
                                    elide: Text.ElideMiddle
                                }

                                Rectangle {
                                    id: openButton
                                    Layout.minimumWidth: 48
                                    Layout.preferredWidth: 52
                                    Layout.preferredHeight: 24
                                    radius: Math.min(4, Math.max(0, theme.radius))
                                    color: openMouse.containsMouse ? theme.input : "transparent"
                                    border.width: 1
                                    border.color: theme.border

                                    Text {
                                        anchors.centerIn: parent
                                        text: qsTr("Open")
                                        color: theme.accent
                                        font.pixelSize: 10
                                    }

                                    MouseArea {
                                        id: openMouse
                                        anchors.fill: parent
                                        hoverEnabled: true
                                        cursorShape: Qt.PointingHandCursor
                                        onClicked: {
                                            backend.openUserDataDir()
                                            pad.forceActiveFocus()
                                        }
                                    }
                                }
                            }
                        }
                    }

                    // ===== Quickshell + Session (side by side) =====
                    RowLayout {
                        Layout.fillWidth: true
                        Layout.preferredHeight: 230
                        spacing: 14

                        Panel {
                            Layout.fillWidth: true
                            Layout.fillHeight: true
                            Layout.preferredWidth: 500
                            heading: qsTr("Quickshell")
                            note: backend.statusEnabled ? qsTr("Live") : ""

                            RowLayout {
                                Layout.fillWidth: true
                                Layout.fillHeight: true
                                spacing: 16

                                ColumnLayout {
                                    Layout.preferredWidth: 280
                                    Layout.minimumWidth: 200
                                    Layout.maximumWidth: 400
                                    Layout.fillHeight: true
                                    spacing: 8

                                    RowLayout {
                                        Layout.fillWidth: true

                                        Text {
                                            Layout.fillWidth: true
                                            Layout.alignment: Qt.AlignVCenter
                                            text: qsTr("Publish candidates live")
                                            color: theme.foreground
                                            font.pixelSize: 13
                                        }

                                        Switch {
                                            checked: backend.statusEnabled
                                            focusPolicy: Qt.NoFocus
                                            Layout.alignment: Qt.AlignVCenter
                                            onToggled: backend.setStatusEnabled(checked)
                                        }
                                    }

                                    Text {
                                        Layout.fillWidth: true
                                        text: backend.statusPath
                                        color: theme.muted
                                        font.family: "monospace"
                                        font.pixelSize: 10
                                        elide: Text.ElideMiddle
                                    }

                                    Item { Layout.fillHeight: true }

                                    RowLayout {
                                        Layout.fillWidth: true
                                        spacing: 8

                                        Button {
                                            text: qsTr("Copy JSON")
                                            flat: true
                                            focusPolicy: Qt.NoFocus
                                            font.pixelSize: 11
                                            onClicked: backend.copyStatus()
                                        }
                                    }
                                }

                                Rectangle {
                                    Layout.fillWidth: true
                                    Layout.fillHeight: true
                                    Layout.minimumWidth: 160
                                    Layout.minimumHeight: 90
                                    color: theme.input
                                    radius: Math.min(6, Math.max(0, theme.radius))
                                    border.width: 1
                                    border.color: theme.border

                                    Flickable {
                                        id: jsonFlick

                                        anchors.fill: parent
                                        anchors.margins: 10
                                        contentWidth: width
                                        contentHeight: jsonText.height
                                        clip: true

                                        Text {
                                            id: jsonText

                                            width: jsonFlick.width
                                            text: backend.statusJson
                                            color: theme.foreground
                                            font.family: "monospace"
                                            font.pixelSize: 10
                                            wrapMode: Text.WrapAnywhere
                                        }

                                        ScrollBar.vertical: ScrollBar {}
                                    }
                                }
                            }
                        }

                        Panel {
                            Layout.fillWidth: true
                            Layout.fillHeight: true
                            Layout.preferredWidth: 300
                            heading: qsTr("Session")
                            note: backend.sessionLabel

                            RowLayout {
                                Layout.fillWidth: true

                                Text {
                                    Layout.alignment: Qt.AlignVCenter
                                    text: "fcitx5"
                                    color: theme.muted
                                    font.pixelSize: 11
                                }

                                Item { Layout.fillWidth: true }

                                Rectangle {
                                    implicitWidth: 7
                                    implicitHeight: 7
                                    radius: 3.5
                                    Layout.alignment: Qt.AlignVCenter
                                    color: backend.fcitxRunning ? theme.accent : theme.border
                                }

                                Text {
                                    Layout.alignment: Qt.AlignVCenter
                                    text: backend.fcitxRunning ? qsTr("Running") : qsTr("Not running")
                                    color: theme.foreground
                                    font.pixelSize: 12
                                }
                            }

                            Text {
                                Layout.fillWidth: true
                                visible: backend.fcitxRunning
                                text: qsTr("fcitx5 holds the global input focus right now. This window still uses its own Rime engine.")
                                color: theme.muted
                                font.pixelSize: 10
                                wrapMode: Text.Wrap
                            }

                            RowLayout {
                                Layout.fillWidth: true

                                Text {
                                    Layout.alignment: Qt.AlignVCenter
                                    text: qsTr("Rime daemon")
                                    color: theme.muted
                                    font.pixelSize: 11
                                }

                                Item { Layout.fillWidth: true }

                                Rectangle {
                                    implicitWidth: 7
                                    implicitHeight: 7
                                    radius: 3.5
                                    Layout.alignment: Qt.AlignVCenter
                                    color: backend.daemonRunning ? theme.accent : theme.border
                                }

                                Text {
                                    Layout.alignment: Qt.AlignVCenter
                                    text: backend.daemonRunning ? qsTr("Running") : qsTr("Not running")
                                    color: theme.foreground
                                    font.pixelSize: 12
                                }
                            }

                            RowLayout {
                                Layout.fillWidth: true

                                Text {
                                    Layout.alignment: Qt.AlignVCenter
                                    text: qsTr("Quickshell")
                                    color: theme.muted
                                    font.pixelSize: 11
                                }

                                Item { Layout.fillWidth: true }

                                Rectangle {
                                    implicitWidth: 7
                                    implicitHeight: 7
                                    radius: 3.5
                                    Layout.alignment: Qt.AlignVCenter
                                    color: backend.quickshellRunning ? theme.accent : theme.border
                                }

                                Text {
                                    Layout.alignment: Qt.AlignVCenter
                                    text: backend.quickshellRunning ? qsTr("Running") : qsTr("Not running")
                                    color: theme.foreground
                                    font.pixelSize: 12
                                }
                            }
                        }
                    }
                }
            }

            // Footer -------------------------------------------------------
            RowLayout {
                Layout.fillWidth: true
                spacing: 14

                KeyHint { keys: "Space"; label: qsTr("Commit") }
                KeyHint { keys: "1–9"; label: qsTr("Select") }
                KeyHint { keys: "← →"; label: qsTr("Pages") }
                KeyHint { keys: "Esc"; label: qsTr("Clear composition") }
                KeyHint { keys: "F1"; label: qsTr("Shortcuts") }

                Item { Layout.fillWidth: true }

                Text {
                    text: qsTr("Version %1").arg("0.3.0")
                    color: theme.muted
                    font.pixelSize: 11
                }
            }
        }

        // Copy toast -----------------------------------------------------
        Rectangle {
            id: toast

            anchors.horizontalCenter: parent.horizontalCenter
            anchors.bottom: parent.bottom
            anchors.bottomMargin: 64
            width: toastText.implicitWidth + 30
            height: 34
            radius: height / 2
            color: theme.foreground
            opacity: 0
            visible: opacity > 0
            z: 30

            Behavior on opacity { NumberAnimation { duration: 150 } }

            Text {
                id: toastText
                anchors.centerIn: parent
                text: qsTr("Copied")
                color: theme.background
                font.pixelSize: 12
            }
        }

        Timer {
            id: toastTimer
            interval: 1200
            onTriggered: toast.opacity = 0
        }

        Connections {
            target: backend

            function onCopied() {
                toast.opacity = 1
                toastTimer.restart()
            }
        }

        // Help -----------------------------------------------------------
        Rectangle {
            id: helpOverlay

            anchors.fill: parent
            visible: win.helpVisible
            color: "#99000000"
            z: 50

            MouseArea {
                anchors.fill: parent
                onClicked: win.helpVisible = false
            }

            Rectangle {
                id: helpCard

                width: Math.min(680, win.width - 80)
                height: helpColumn.implicitHeight + 48
                anchors.centerIn: parent
                radius: Math.min(14, Math.max(0, theme.radius))
                color: theme.card
                border.width: 1
                border.color: theme.border

                MouseArea { anchors.fill: parent }

                ColumnLayout {
                    id: helpColumn

                    anchors.fill: parent
                    anchors.margins: 24
                    spacing: 10

                    RowLayout {
                        Layout.fillWidth: true

                        Text {
                            text: qsTr("Keyboard shortcuts")
                            color: theme.foreground
                            font.pixelSize: 18
                            font.weight: Font.DemiBold
                        }

                        Item { Layout.fillWidth: true }

                        Button {
                            text: qsTr("Close")
                            flat: true
                            focusPolicy: Qt.NoFocus
                            onClicked: win.helpVisible = false
                        }
                    }

                    KeyHint { keys: "Space"; label: qsTr("Commit the highlighted candidate, or add a space") }
                    KeyHint { keys: "1–9"; label: qsTr("Select a candidate") }
                    KeyHint { keys: "← →"; label: qsTr("Change candidate page") }
                    KeyHint { keys: "Esc"; label: qsTr("Clear the composition") }
                    KeyHint { keys: "Ctrl+Z"; label: qsTr("Undo committed text") }
                    KeyHint { keys: "Ctrl+Shift+Z"; label: qsTr("Redo committed text") }
                    KeyHint { keys: "F1"; label: qsTr("Show or hide this help") }
                    KeyHint { keys: "Ctrl+Q"; label: qsTr("Quit") }

                    Rectangle {
                        Layout.fillWidth: true
                        Layout.topMargin: 6
                        implicitHeight: 1
                        color: theme.border
                    }

                    Text {
                        Layout.fillWidth: true
                        text: qsTr("About")
                        color: theme.foreground
                        font.pixelSize: 18
                        font.weight: Font.DemiBold
                    }

                    Text {
                        Layout.fillWidth: true
                        wrapMode: Text.Wrap
                        text: qsTr("This window runs an embedded librime engine, so the composition, candidates, and commits above are real. Global Wayland and X11 input is still handled by fcitx5 until the omarchy-rime daemon takes over; the Quickshell panel shows the state format that daemon will publish.")
                        color: theme.muted
                        font.pixelSize: 12
                        lineHeight: 1.3
                    }
                }
            }
        }
    }
}
