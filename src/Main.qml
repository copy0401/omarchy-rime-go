import QtQuick
import QtQuick.Controls
import QtQuick.Controls.Material
import QtQuick.Layouts
import Qt.labs.platform

ApplicationWindow {
    id: win

    width: 1080
    height: 760
    minimumWidth: 800
    minimumHeight: 540
    visible: true
    title: qsTr("Rime Input Console")
    color: theme.background

    Material.theme: theme.dark ? Material.Dark : Material.Light
    Material.accent: theme.accent
    Material.roundedScale: theme.radius

    property bool helpVisible: false

    // Shortcuts
    Shortcut { sequence: "Ctrl+Q"; context: Qt.ApplicationShortcut; onActivated: Qt.quit() }
    Shortcut { sequence: "F1"; context: Qt.ApplicationShortcut; onActivated: win.helpVisible = !win.helpVisible }
    Shortcut { sequence: "Escape"; enabled: win.helpVisible; context: Qt.ApplicationShortcut; onActivated: win.helpVisible = false }
    Shortcut { sequences: [StandardKey.Undo]; context: Qt.ApplicationShortcut; onActivated: backend.undo() }
    Shortcut { sequences: [StandardKey.Redo]; context: Qt.ApplicationShortcut; onActivated: backend.redo() }
    Shortcut { sequence: "Ctrl+1"; context: Qt.ApplicationShortcut; onActivated: tabs.currentIndex = 0 }
    Shortcut { sequence: "Ctrl+2"; context: Qt.ApplicationShortcut; onActivated: tabs.currentIndex = 1 }
    Shortcut { sequence: "Ctrl+3"; context: Qt.ApplicationShortcut; onActivated: tabs.currentIndex = 2 }
    Shortcut { sequence: "Ctrl+4"; context: Qt.ApplicationShortcut; onActivated: tabs.currentIndex = 3 }

    onActiveChanged: if (active) compositionPad.forceActiveFocus()

    // ============================================================
    // REUSABLE COMPONENT DEFINITIONS
    // ============================================================

    Component {
        id: TabButton
        Item {
            Layout.fillWidth: true
            Layout.preferredHeight: 44
            property string text: ""
            property string icon: ""
            property bool checked: false
            signal clicked

            Rectangle {
                anchors.fill: parent
                radius: 8
                color: checked ? theme.accent : (containsMouse ? theme.input : "transparent")
                border.width: 1
                border.color: checked ? "transparent" : theme.border

                RowLayout {
                    anchors.fill: parent
                    anchors.margins: { left: 14; right: 14 }
                    spacing: 10

                    Text {
                        text: icon
                        color: checked ? theme.accentForeground : (containsMouse ? theme.foreground : theme.muted)
                        font.pixelSize: 18
                    }

                    Text {
                        text: tabButton.text
                        color: checked ? theme.accentForeground : (containsMouse ? theme.foreground : theme.muted)
                        font.pixelSize: 13
                        font.weight: checked ? Font.DemiBold : Font.Normal
                    }
                }
            }

            MouseArea {
                anchors.fill: parent
                hoverEnabled: true
                cursorShape: Qt.PointingHandCursor
                onClicked: tabButton.clicked()
            }

            states: [
                State {
                    when: checked
                    PropertyChanges { target: tabButton; scale: 0.98 }
                }
            ]
            Behavior on scale { NumberAnimation { duration: 80 } }
        }
    }

    Component {
        id: StatusPill
        Item {
            Layout.fillWidth: true
            Layout.preferredHeight: 28
            property string label: ""
            property color dotColor: theme.muted

            RowLayout {
                anchors.fill: parent
                anchors.margins: { left: 10; right: 10 }
                spacing: 8

                Rectangle {
                    implicitWidth: 7
                    implicitHeight: 7
                    radius: 3.5
                    Layout.alignment: Qt.AlignVCenter
                    color: statusPill.dotColor
                }

                Text {
                    Layout.fillWidth: true
                    Layout.alignment: Qt.AlignVCenter
                    text: statusPill.label
                    color: theme.muted
                    font.pixelSize: 11
                    elide: Text.ElideRight
                }
            }
        }
    }

    Component {
        id: StatusRow
        Item {
            Layout.fillWidth: true
            Layout.preferredHeight: 28
            property string label: ""
            property string value: ""
            property string icon: ""

            RowLayout {
                anchors.fill: parent
                spacing: 8

                Text {
                    text: statusRow.icon
                    color: theme.muted
                    font.pixelSize: 16
                }

                Text {
                    text: statusRow.label + ":"
                    color: theme.muted
                    font.pixelSize: 12
                }

                Text {
                    Layout.fillWidth: true
                    text: statusRow.value
                    color: theme.foreground
                    font.family: "monospace"
                    font.pixelSize: 11
                    elide: Text.ElideMiddle
                }
            }
        }
    }

    Component {
        id: ServiceRow
        Item {
            Layout.fillWidth: true
            Layout.preferredHeight: 36
            property string name: ""
            property bool running: false
            property string description: ""

            RowLayout {
                anchors.fill: parent
                spacing: 12

                Rectangle {
                    implicitWidth: 9
                    implicitHeight: 9
                    radius: 4.5
                    Layout.alignment: Qt.AlignVCenter
                    color: serviceRow.running ? theme.accent : theme.border
                }

                ColumnLayout {
                    Layout.fillWidth: true
                    spacing: 1

                    Text {
                        text: serviceRow.name
                        color: theme.foreground
                        font.pixelSize: 13
                        font.weight: Font.Medium
                    }

                    Text {
                        text: serviceRow.description
                        color: theme.muted
                        font.pixelSize: 11
                    }
                }
            }
        }
    }

    Component {
        id: KeyHint
        Item {
            Layout.fillWidth: true
            Layout.preferredHeight: 24
            property string keys: ""
            property string label: ""

            RowLayout {
                anchors.fill: parent
                spacing: 10

                Rectangle {
                    Layout.preferredWidth: 90
                    Layout.preferredHeight: 22
                    radius: 4
                    color: theme.input
                    border.width: 1
                    border.color: theme.border

                    Text {
                        anchors.centerIn: parent
                        text: keyHint.keys
                        color: theme.muted
                        font.family: "monospace"
                        font.pixelSize: 11
                    }
                }

                Text {
                    Layout.fillWidth: true
                    Layout.alignment: Qt.AlignVCenter
                    text: keyHint.label
                    color: theme.foreground
                    font.pixelSize: 12
                }
            }
        }
    }

    // ============================================================
    // MAIN LAYOUT: Sidebar + Content
    // ============================================================
    RowLayout {
        anchors.fill: parent
        spacing: 0

        // ---------- SIDEBAR ----------
        Rectangle {
            id: sidebar
            Layout.preferredWidth: 200
            Layout.minimumWidth: 180
            Layout.maximumWidth: 220
            Layout.fillHeight: true
            color: theme.card
            border.width: 1
            border.color: theme.border

            ColumnLayout {
                anchors.fill: parent
                anchors.margins: 8
                spacing: 4

                // App branding
                RowLayout {
                    Layout.fillWidth: true
                    spacing: 10

                    Rectangle {
                        implicitWidth: 40
                        implicitHeight: 40
                        radius: 10
                        color: theme.accent
                        Text {
                            anchors.centerIn: parent
                            text: "中"
                            color: theme.accentForeground
                            font.pixelSize: 20
                            font.weight: Font.Bold
                        }
                    }

                    ColumnLayout {
                        spacing: 1
                        Text {
                            text: qsTr("Rime Console")
                            color: theme.foreground
                            font.pixelSize: 15
                            font.weight: Font.DemiBold
                        }
                        Text {
                            visible: win.width >= 900
                            text: qsTr("Wayland + X11")
                            color: theme.muted
                            font.pixelSize: 10
                        }
                    }
                }

                Item { Layout.fillWidth: true; implicitHeight: 8 }

                // Tab buttons
                ColumnLayout {
                    id: tabButtons
                    Layout.fillWidth: true
                    spacing: 2

                    // Compose tab
                    TabButton {
                        id: tabCompose
                        text: qsTr("Compose")
                        icon: "\uE145" // pencil
                        checked: tabs.currentIndex === 0
                        onClicked: tabs.currentIndex = 0
                    }

                    // Schemas tab
                    TabButton {
                        id: tabSchemas
                        text: qsTr("Schemas")
                        icon: "\uE8F5" // list
                        checked: tabs.currentIndex === 1
                        onClicked: tabs.currentIndex = 1
                    }

                    // Bar Widget tab
                    TabButton {
                        id: tabBarWidget
                        text: qsTr("Bar Widget")
                        icon: "\uE8E8" // widgets
                        checked: tabs.currentIndex === 2
                        onClicked: tabs.currentIndex = 2
                    }

                    // Session tab
                    TabButton {
                        id: tabSession
                        text: qsTr("Session")
                        icon: "\uE875" // info
                        checked: tabs.currentIndex === 3
                        onClicked: tabs.currentIndex = 3
                    }
                }

                Item { Layout.fillHeight: true }

                // Status pills at bottom
                ColumnLayout {
                    Layout.fillWidth: true
                    spacing: 6

                    StatusPill {
                        label: backend.ready ? "librime " + backend.engineVersion : qsTr("Not ready")
                        dotColor: backend.ready ? theme.accent : theme.muted
                    }

                    StatusPill {
                        label: backend.sessionLabel
                        dotColor: theme.muted
                    }

                    StatusPill {
                        label: backend.sessionBackend
                        dotColor: theme.muted
                    }
                }
            }
        }

        // ---------- CONTENT AREA ----------
        Rectangle {
            id: contentArea
            Layout.fillWidth: true
            Layout.fillHeight: true
            color: theme.background

            SwipeView {
                id: tabs
                anchors.fill: parent
                interactive: false
                currentIndex: 0

                // ====================================================
                // PAGE 1: COMPOSE
                // ====================================================
                Page {
                    id: pageCompose

                    ColumnLayout {
                        anchors.fill: parent
                        anchors.margins: 20
                        spacing: 16

                        // --- Composition Pad ---
                        Frame {
                            id: composeFrame
                            Layout.fillWidth: true
                            Layout.preferredHeight: 280
                            Layout.minimumHeight: 220
                            radius: 12
                            background: Rectangle {
                                color: theme.input
                                radius: 12
                                border.width: 1
                                border.color: compositionPad.activeFocus ? theme.accent : theme.border
                            }

                            ColumnLayout {
                                anchors.fill: parent
                                anchors.margins: 20
                                spacing: 14

                                // Preedit line
                                RowLayout {
                                    Layout.fillWidth: true
                                    spacing: 8

                                    Text {
                                        id: preeditText
                                        Layout.fillWidth: true
                                        Layout.minimumHeight: 48
                                        Layout.alignment: Qt.AlignVCenter
                                        text: backend.preedit
                                        color: backend.composing ? theme.foreground : theme.muted
                                        font.pixelSize: 36
                                        font.weight: Font.Medium
                                        wrapMode: Text.Wrap
                                    }

                                    // Blinking cursor when composing
                                    Rectangle {
                                        visible: backend.composing
                                        Layout.preferredWidth: 2
                                        Layout.preferredHeight: 36
                                        color: theme.accent
                                        Layout.alignment: Qt.AlignVCenter

                                        SequentialAnimation on opacity {
                                            running: backend.composing
                                            loops: Animation.Infinite
                                            NumberAnimation { to: 0; duration: 530; easing.type: Easing.InOutQuad }
                                            NumberAnimation { to: 1; duration: 530; easing.type: Easing.InOutQuad }
                                        }
                                    }

                                    // ASCII indicator
                                    Text {
                                        visible: backend.asciiMode && !backend.composing
                                        Layout.alignment: Qt.AlignVCenter
                                        text: qsTr("ASCII")
                                        color: theme.muted
                                        font.pixelSize: 12
                                        font.weight: Font.Medium
                                    }
                                }

                                // Placeholder when empty
                                Text {
                                    visible: !backend.composing && !backend.asciiMode
                                    Layout.fillWidth: true
                                    Layout.alignment: Qt.AlignHCenter | Qt.AlignVCenter
                                    text: qsTr("Type pinyin, bopomofo, cangjie, or your schema's input here")
                                    color: theme.muted
                                    font.pixelSize: 18
                                    wrapMode: Text.Wrap
                                }

                                // Help line
                                Text {
                                    Layout.fillWidth: true
                                    Layout.alignment: Qt.AlignHCenter
                                    text: backend.ready
                                          ? qsTr("Space: commit  •  1–9: select  •  ← →: pages  •  Esc: clear")
                                          : backend.engineError
                                    color: theme.muted
                                    font.pixelSize: 11
                                    wrapMode: Text.Wrap
                                }
                            }

                            // Focus handling
                            Item {
                                id: compositionPad
                                anchors.fill: parent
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

                                TapHandler { onTapped: compositionPad.forceActiveFocus() }
                            }
                        }

                        // --- Candidates Row ---
                        Frame {
                            Layout.fillWidth: true
                            Layout.preferredHeight: 72
                            Layout.minimumHeight: 68
                            radius: 10
                            background: Rectangle {
                                color: theme.card
                                radius: 10
                                border.width: 1
                                border.color: theme.border
                            }

                            RowLayout {
                                anchors.fill: parent
                                anchors.margins: 10
                                spacing: 8

                                // Previous page
                                ToolButton {
                                    id: btnPrevPage
                                    text: "‹"
                                    font.pixelSize: 18
                                    enabled: backend.candidates.length > 0
                                    onClicked: {
                                        backend.previousPage()
                                        compositionPad.forceActiveFocus()
                                    }
                                    ToolTip.text: qsTr("Previous page (←)")
                                }

                                // Candidates list
                                ListView {
                                    id: candidateList
                                    Layout.fillWidth: true
                                    Layout.fillHeight: true
                                    orientation: ListView.Horizontal
                                    spacing: 6
                                    clip: true
                                    interactive: false
                                    model: backend.candidates

                                    delegate: Item {
                                        required property int index
                                        required property var modelData

                                        width: Math.max(96, tileRow.implicitWidth + 36)
                                        height: candidateList.height

                                        Rectangle {
                                            id: tile
                                            anchors.centerIn: parent
                                            width: parent.width - 2
                                            height: 52
                                            radius: 8
                                            color: index === backend.highlightedCandidate ? theme.accent : theme.input
                                            border.width: index === backend.highlightedCandidate ? 0 : 1
                                            border.color: theme.border

                                            RowLayout {
                                                id: tileRow
                                                anchors.centerIn: parent
                                                spacing: 8

                                                Text {
                                                    text: modelData.label
                                                    color: index === backend.highlightedCandidate ? theme.accentForeground : theme.muted
                                                    font.pixelSize: 11
                                                    opacity: 0.85
                                                }

                                                Text {
                                                    text: modelData.text
                                                    color: index === backend.highlightedCandidate ? theme.accentForeground : theme.foreground
                                                    font.pixelSize: 22
                                                    font.weight: Font.Medium
                                                }

                                                Text {
                                                    visible: modelData.comment !== ""
                                                    text: modelData.comment
                                                    color: index === backend.highlightedCandidate ? theme.accentForeground : theme.muted
                                                    font.pixelSize: 11
                                                    opacity: 0.7
                                                    elide: Text.ElideRight
                                                    Layout.maximumWidth: 100
                                                }
                                            }

                                            MouseArea {
                                                anchors.fill: parent
                                                hoverEnabled: true
                                                cursorShape: Qt.PointingHandCursor
                                                onClicked: {
                                                    backend.selectCandidate(index)
                                                    compositionPad.forceActiveFocus()
                                                }
                                            }
                                        }
                                    }
                                }

                                // Next page
                                ToolButton {
                                    id: btnNextPage
                                    text: "›"
                                    font.pixelSize: 18
                                    enabled: backend.candidates.length > 0
                                    onClicked: {
                                        backend.nextPage()
                                        compositionPad.forceActiveFocus()
                                    }
                                    ToolTip.text: qsTr("Next page (→)")
                                }

                                // Page indicator
                                Text {
                                    visible: backend.candidates.length > 0 && backend.pageSize > 0 && !backend.isLastPage
                                    Layout.alignment: Qt.AlignVCenter
                                    Layout.leftMargin: 4
                                    text: "‹" + backend.pageNo + "/" + backend.totalPages + "›"
                                    color: theme.muted
                                    font.pixelSize: 12
                                    font.weight: Font.Medium
                                }
                            }
                        }

                        // --- Committed Text ---
                        Frame {
                            id: committedFrame
                            Layout.fillWidth: true
                            Layout.fillHeight: true
                            Layout.minimumHeight: 160
                            radius: 10
                            background: Rectangle {
                                color: theme.card
                                radius: 10
                                border.width: 1
                                border.color: theme.border
                            }

                            ColumnLayout {
                                anchors.fill: parent
                                spacing: 0

                                // Header with actions
                                RowLayout {
                                    Layout.fillWidth: true
                                    Layout.preferredHeight: 44
                                    anchors.margins: { left: 14; right: 14; top: 10; bottom: 6 }
                                    spacing: 8

                                    Text {
                                        text: qsTr("Committed text")
                                        color: theme.foreground
                                        font.pixelSize: 14
                                        font.weight: Font.DemiBold
                                    }

                                    Text {
                                        visible: backend.committedText.length > 0
                                        text: qsTr("%n chars", "", backend.committedText.length)
                                        color: theme.muted
                                        font.pixelSize: 11
                                    }

                                    Item { Layout.fillWidth: true }

                                    ToolButton {
                                        text: qsTr("Undo")
                                        enabled: backend.canUndo
                                        onClicked: backend.undo()
                                        ToolTip.text: qsTr("Undo (Ctrl+Z)")
                                    }

                                    ToolButton {
                                        text: qsTr("Redo")
                                        enabled: backend.canRedo
                                        onClicked: backend.redo()
                                        ToolTip.text: qsTr("Redo (Ctrl+Shift+Z)")
                                    }

                                    ToolButton {
                                        text: qsTr("Copy")
                                        enabled: backend.committedText.length > 0
                                        onClicked: backend.copyText()
                                        ToolTip.text: qsTr("Copy to clipboard")
                                    }

                                    ToolButton {
                                        text: qsTr("Clear")
                                        enabled: backend.committedText.length > 0
                                        onClicked: backend.clearText()
                                        ToolTip.text: qsTr("Clear committed text")
                                    }
                                }

                                // Text area
                                Rectangle {
                                    Layout.fillWidth: true
                                    Layout.fillHeight: true
                                    anchors.margins: { left: 14; right: 14; bottom: 14 }
                                    color: theme.input
                                    radius: 8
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
                                            lineHeight: 1.4
                                            wrapMode: Text.WrapAnywhere
                                        }

                                        ScrollBar.vertical: ScrollBar { }
                                    }
                                }
                            }
                        }
                    }
                }

                // ====================================================
                // PAGE 2: SCHEMAS
                // ====================================================
                Page {
                    id: pageSchemas

                    ColumnLayout {
                        anchors.fill: parent
                        anchors.margins: 20
                        spacing: 16

                        // Header
                        RowLayout {
                            Layout.fillWidth: true
                            spacing: 12

                            Text {
                                text: qsTr("Input Schemas")
                                color: theme.foreground
                                font.pixelSize: 22
                                font.weight: Font.Bold
                            }

                            Text {
                                text: qsTr("%n available", "", backend.schemas.length)
                                color: theme.muted
                                font.pixelSize: 13
                                Layout.alignment: Qt.AlignVCenter
                            }

                            Item { Layout.fillWidth: true }

                            // Current schema badge
                            Rectangle {
                                Layout.preferredHeight: 36
                                radius: 18
                                padding: { left: 14; right: 14 }
                                color: theme.accent
                                Text {
                                    anchors.centerIn: parent
                                    text: backend.currentSchemaName || qsTr("None")
                                    color: theme.accentForeground
                                    font.pixelSize: 13
                                    font.weight: Font.Medium
                                }
                            }
                        }

                        // Schema list
                        Frame {
                            Layout.fillWidth: true
                            Layout.fillHeight: true
                            radius: 10
                            background: Rectangle {
                                color: theme.card
                                radius: 10
                                border.width: 1
                                border.color: theme.border
                            }

                            ListView {
                                id: schemaList
                                anchors.fill: parent
                                anchors.margins: 4
                                clip: true
                                spacing: 2
                                model: backend.schemas
                                focusPolicy: Qt.NoFocus

                                ScrollBar.vertical: ScrollBar { }

                                delegate: Rectangle {
                                    required property int index
                                    required property var modelData

                                    width: schemaList.width
                                    height: 56
                                    radius: 8
                                    color: modelData.id === backend.currentSchemaId ? theme.accent : "transparent"
                                    border.width: modelData.id === backend.currentSchemaId ? 1 : 0
                                    border.color: theme.accent

                                    RowLayout {
                                        anchors.fill: parent
                                        anchors.margins: { left: 16; right: 16 }
                                        spacing: 14

                                        // Active indicator
                                        Rectangle {
                                            implicitWidth: 10
                                            implicitHeight: 10
                                            radius: 5
                                            Layout.alignment: Qt.AlignVCenter
                                            color: modelData.id === backend.currentSchemaId ? theme.accentForeground : theme.border
                                            visible: true
                                        }

                                        // Schema name
                                        Text {
                                            Layout.fillWidth: true
                                            text: modelData.name
                                            color: modelData.id === backend.currentSchemaId ? theme.accentForeground : theme.foreground
                                            font.pixelSize: 15
                                            font.weight: modelData.id === backend.currentSchemaId ? Font.DemiBold : Font.Normal
                                            elide: Text.ElideRight
                                        }

                                        // Schema ID
                                        Text {
                                            text: modelData.id
                                            color: theme.muted
                                            font.pixelSize: 11
                                            elide: Text.ElideRight
                                            Layout.maximumWidth: 140
                                        }
                                    }

                                    MouseArea {
                                        anchors.fill: parent
                                        hoverEnabled: true
                                        cursorShape: Qt.PointingHandCursor
                                        onClicked: {
                                            backend.selectSchema(modelData.id)
                                            compositionPad.forceActiveFocus()
                                        }
                                    }

                                    // Hover effect
                                    hoverEnabled: true
                                    states: [
                                        State {
                                            when: containsMouse && modelData.id !== backend.currentSchemaId
                                            PropertyChanges { target: delegate; color: theme.input }
                                        }
                                    ]
                                }
                            }
                        }

                        // Deploy controls
                        Frame {
                            Layout.fillWidth: true
                            radius: 10
                            background: Rectangle {
                                color: theme.card
                                radius: 10
                                border.width: 1
                                border.color: theme.border
                            }

                            RowLayout {
                                anchors.fill: parent
                                anchors.margins: 16
                                spacing: 12

                                Button {
                                    text: backend.deploying ? qsTr("Deploying…") : qsTr("Redeploy")
                                    enabled: backend.ready && !backend.deploying
                                    Layout.preferredWidth: 140
                                    Layout.preferredHeight: 40
                                    font.pixelSize: 13
                                    font.weight: Font.Medium
                                    onClicked: backend.redeploy()
                                }

                                BusyIndicator {
                                    visible: backend.deploying
                                    running: backend.deploying
                                }

                                Text {
                                    visible: backend.deploying
                                    text: qsTr("Rebuilding the user dictionary…")
                                    color: theme.muted
                                    font.pixelSize: 12
                                }

                                Item { Layout.fillWidth: true }

                                Button {
                                    text: qsTr("Open user data dir")
                                    flat: true
                                    onClicked: backend.openUserDataDir()
                                }
                            }
                        }
                    }
                }

                // ====================================================
                // PAGE 3: BAR WIDGET
                // ====================================================
                Page {
                    id: pageBarWidget

                    ColumnLayout {
                        anchors.fill: parent
                        anchors.margins: 20
                        spacing: 16

                        // Header
                        RowLayout {
                            Layout.fillWidth: true
                            spacing: 12

                            Text {
                                text: qsTr("Quickshell Bar Widget")
                                color: theme.foreground
                                font.pixelSize: 22
                                font.weight: Font.Bold
                            }

                            Text {
                                text: backend.statusEnabled ? qsTr("Live") : qsTr("Disabled")
                                color: backend.statusEnabled ? theme.accent : theme.muted
                                font.pixelSize: 13
                                font.weight: Font.Medium
                                Layout.alignment: Qt.AlignVCenter
                            }

                            Item { Layout.fillWidth: true }

                            Switch {
                                checked: backend.statusEnabled
                                focusPolicy: Qt.NoFocus
                                Layout.alignment: Qt.AlignVCenter
                                onToggled: backend.setStatusEnabled(checked)
                                ToolTip.text: qsTr("Publish candidates to the bar widget")
                            }
                        }

                        // Live preview of the bar widget
                        Frame {
                            id: barPreviewFrame
                            Layout.fillWidth: true
                            Layout.preferredHeight: 80
                            Layout.minimumHeight: 72
                            radius: 10
                            background: Rectangle {
                                color: theme.card
                                radius: 10
                                border.width: 1
                                border.color: theme.border
                            }

                            RowLayout {
                                anchors.fill: parent
                                anchors.margins: 16
                                spacing: 12

                                // Badge
                                Rectangle {
                                    implicitWidth: 44
                                    implicitHeight: 36
                                    radius: 8
                                    color: theme.accent
                                    Text {
                                        anchors.centerIn: parent
                                        text: "中"
                                        color: theme.accentForeground
                                        font.pixelSize: 14
                                        font.weight: Font.DemiBold
                                    }
                                }

                                // Candidates preview
                                RowLayout {
                                    spacing: 8

                                    Repeater {
                                        model: ["你好", "妳好", "您好", "您好嗎", "你好呀"]
                                        delegate: Rectangle {
                                            width: Math.max(72, textItem.implicitWidth + 20)
                                            height: 40
                                            radius: 8
                                            color: index === 0 ? theme.accent : theme.input
                                            border.width: index === 0 ? 0 : 1
                                            border.color: theme.border

                                            RowLayout {
                                                anchors.centerIn: parent
                                                spacing: 6

                                                Text {
                                                    id: labelItem
                                                    text: ["1", "2", "3", "4", "5"][index]
                                                    color: index === 0 ? theme.accentForeground : theme.muted
                                                    font.pixelSize: 10
                                                    opacity: 0.8
                                                }

                                                Text {
                                                    id: textItem
                                                    text: modelData
                                                    color: index === 0 ? theme.accentForeground : theme.foreground
                                                    font.pixelSize: 14
                                                    font.weight: index === 0 ? Font.Medium : Font.Normal
                                                }
                                            }
                                        }
                                    }

                                    Text {
                                        visible: true
                                        Layout.alignment: Qt.AlignVCenter
                                        text: "‹1/3›"
                                        color: theme.muted
                                        font.pixelSize: 11
                                    }
                                }

                                Item { Layout.fillWidth: true }

                                // Settings file indicator
                                Text {
                                    Layout.alignment: Qt.AlignVCenter
                                    text: qsTr("Settings: %1").arg(backend.barSettingsPath)
                                    color: theme.muted
                                    font.family: "monospace"
                                    font.pixelSize: 10
                                    elide: Text.ElideLeft
                                }
                            }
                        }

                        // Font settings
                        Frame {
                            id: fontSettingsFrame
                            Layout.fillWidth: true
                            radius: 10
                            background: Rectangle {
                                color: theme.card
                                radius: 10
                                border.width: 1
                                border.color: theme.border
                            }

                            ColumnLayout {
                                anchors.fill: parent
                                anchors.margins: 16
                                spacing: 14

                                Text {
                                    Layout.fillWidth: true
                                    text: qsTr("Font")
                                    color: theme.foreground
                                    font.pixelSize: 15
                                    font.weight: Font.DemiBold
                                }

                                // Font family
                                RowLayout {
                                    Layout.fillWidth: true
                                    spacing: 12

                                    Text {
                                        Layout.preferredWidth: 100
                                        Layout.alignment: Qt.AlignVCenter
                                        text: qsTr("Family")
                                        color: theme.muted
                                        font.pixelSize: 13
                                    }

                                    ComboBox {
                                        id: fontFamilyCombo
                                        Layout.fillWidth: true
                                        Layout.minimumWidth: 200
                                        Layout.maximumWidth: 360
                                        Layout.preferredHeight: 38
                                        focusPolicy: Qt.NoFocus
                                        model: [""] + backend.fontFamilies
                                        textRole: "modelData"
                                        displayText: currentIndex === 0 ? qsTr("Theme font (auto)") : currentText
                                        currentIndex: {
                                            if (backend.barFontFamily === "") return 0
                                            var idx = model.indexOf(backend.barFontFamily)
                                            return idx < 0 ? 0 : idx
                                        }
                                        onActivated: {
                                            var val = currentIndex === 0 ? "" : currentText
                                            backend.setBarFontFamily(val)
                                        }
                                        ToolTip.text: qsTr("Font family for bar candidates")
                                    }
                                }

                                // Font size
                                RowLayout {
                                    Layout.fillWidth: true
                                    spacing: 12

                                    Text {
                                        Layout.preferredWidth: 100
                                        Layout.alignment: Qt.AlignVCenter
                                        text: qsTr("Size")
                                        color: theme.muted
                                        font.pixelSize: 13
                                    }

                                    SpinBox {
                                        id: fontSizeSpin
                                        Layout.preferredWidth: 110
                                        Layout.preferredHeight: 38
                                        focusPolicy: Qt.NoFocus
                                        from: 0
                                        to: 32
                                        editable: true
                                        value: backend.barFontSize
                                        textFromValue: function (v) { return v === 0 ? qsTr("Auto") : v }
                                        valueFromText: function (t) { var p = parseInt(t); return isNaN(p) ? 0 : p }
                                        onValueChanged: backend.setBarFontSize(value)
                                        ToolTip.text: qsTr("Font size (0 = theme default)")
                                    }

                                    Button {
                                        text: qsTr("Reset")
                                        flat: true
                                        Layout.preferredWidth: 80
                                        Layout.preferredHeight: 38
                                        onClicked: backend.resetBarFont()
                                        ToolTip.text: qsTr("Reset to theme defaults")
                                    }

                                    Item { Layout.fillWidth: true }
                                }

                                // Note
                                Text {
                                    Layout.fillWidth: true
                                    text: qsTr("Changes take effect immediately on the bar widget. The widget watches ~/.config/omarchy-rime-go/bar.json")
                                    color: theme.muted
                                    font.pixelSize: 11
                                    wrapMode: Text.Wrap
                                }
                            }
                        }

                        // Status JSON viewer
                        Frame {
                            id: jsonFrame
                            Layout.fillWidth: true
                            Layout.fillHeight: true
                            Layout.minimumHeight: 200
                            radius: 10
                            background: Rectangle {
                                color: theme.card
                                radius: 10
                                border.width: 1
                                border.color: theme.border
                            }

                            ColumnLayout {
                                anchors.fill: parent
                                spacing: 0

                                RowLayout {
                                    Layout.fillWidth: true
                                    Layout.preferredHeight: 44
                                    anchors.margins: { left: 14; right: 14; top: 10; bottom: 6 }
                                    spacing: 8

                                    Text {
                                        text: qsTr("Live JSON (published to %1)").arg(backend.statusPath)
                                        color: theme.foreground
                                        font.pixelSize: 14
                                        font.weight: Font.DemiBold
                                    }

                                    Item { Layout.fillWidth: true }

                                    ToolButton {
                                        text: qsTr("Copy")
                                        onClicked: backend.copyStatus()
                                        ToolTip.text: qsTr("Copy JSON to clipboard")
                                    }
                                }

                                Rectangle {
                                    Layout.fillWidth: true
                                    Layout.fillHeight: true
                                    anchors.margins: { left: 14; right: 14; bottom: 14 }
                                    color: theme.input
                                    radius: 8
                                    border.width: 1
                                    border.color: theme.border

                                    Flickable {
                                        id: jsonFlick
                                        anchors.fill: parent
                                        anchors.margins: 12
                                        contentWidth: width
                                        contentHeight: jsonText.height
                                        clip: true

                                        Text {
                                            id: jsonText
                                            width: jsonFlick.width
                                            text: backend.statusJson
                                            color: theme.foreground
                                            font.family: "monospace"
                                            font.pixelSize: 11
                                            lineHeight: 1.35
                                            wrapMode: Text.WrapAnywhere
                                        }

                                        ScrollBar.vertical: ScrollBar { }
                                    }
                                }
                            }
                        }
                    }
                }

                // ====================================================
                // PAGE 4: SESSION / STATUS
                // ====================================================
                Page {
                    id: pageSession

                    ColumnLayout {
                        anchors.fill: parent
                        anchors.margins: 20
                        spacing: 16

                        Text {
                            text: qsTr("Session & System")
                            color: theme.foreground
                            font.pixelSize: 22
                            font.weight: Font.Bold
                        }

                        // Session info card
                        Frame {
                            Layout.fillWidth: true
                            radius: 10
                            background: Rectangle {
                                color: theme.card
                                radius: 10
                                border.width: 1
                                border.color: theme.border
                            }

                            ColumnLayout {
                                anchors.fill: parent
                                anchors.margins: 16
                                spacing: 10

                                RowLayout {
                                    Layout.fillWidth: true
                                    Text {
                                        text: qsTr("Session: %1").arg(backend.sessionLabel)
                                        color: theme.foreground
                                        font.pixelSize: 15
                                        font.weight: Font.DemiBold
                                    }
                                }

                                GridLayout {
                                    Layout.fillWidth: true
                                    columns: 2
                                    columnSpacing: 24
                                    rowSpacing: 12

                                    StatusRow { label: qsTr("Desktop"); value: backend.sessionLabel; icon: "\uE864" }
                                    StatusRow { label: qsTr("Compositor"); value: backend.desktopName; icon: "\uE7F0" }
                                    StatusRow { label: qsTr("Rime user dir"); value: backend.userDataDir; icon: "\uE2C7" }
                                }

                                Item { Layout.fillHeight: true; implicitHeight: 8 }

                                Rectangle {
                                    Layout.fillWidth: true
                                    implicitHeight: 1
                                    color: theme.border
                                }
                            }
                        }

                        // Services status
                        Frame {
                            Layout.fillWidth: true
                            radius: 10
                            background: Rectangle {
                                color: theme.card
                                radius: 10
                                border.width: 1
                                border.color: theme.border
                            }

                            ColumnLayout {
                                anchors.fill: parent
                                anchors.margins: 16
                                spacing: 12

                                Text {
                                    Layout.fillWidth: true
                                    text: qsTr("Services")
                                    color: theme.foreground
                                    font.pixelSize: 15
                                    font.weight: Font.DemiBold
                                }

                                GridLayout {
                                    Layout.fillWidth: true
                                    columns: 2
                                    columnSpacing: 24
                                    rowSpacing: 12

                                    ServiceRow {
                                        name: "fcitx5"
                                        running: backend.fcitxRunning
                                        description: backend.fcitxRunning ? qsTr("Holds global input focus") : qsTr("Not running")
                                    }

                                    ServiceRow {
                                        name: "omarchy-rime daemon"
                                        running: backend.daemonRunning
                                        description: backend.daemonRunning ? qsTr("Wayland + X11 input method") : qsTr("Not running")
                                    }

                                    ServiceRow {
                                        name: "Quickshell"
                                        running: backend.quickshellRunning
                                        description: backend.quickshellRunning ? qsTr("Bar host running") : qsTr("Not running")
                                    }

                                    ServiceRow {
                                        name: "Bar widget"
                                        running: backend.quickshellRunning && backend.statusEnabled
                                        description: backend.statusEnabled ? qsTr("Publishing candidates") : qsTr("Not publishing")
                                    }
                                }
                            }
                        }

                        // User data dir
                        Frame {
                            Layout.fillWidth: true
                            radius: 10
                            background: Rectangle {
                                color: theme.card
                                radius: 10
                                border.width: 1
                                border.color: theme.border
                            }

                            RowLayout {
                                anchors.fill: parent
                                anchors.margins: 16
                                spacing: 12

                                ColumnLayout {
                                    Layout.fillWidth: true
                                    spacing: 4

                                    Text {
                                        text: qsTr("Rime user data directory")
                                        color: theme.foreground
                                        font.pixelSize: 14
                                        font.weight: Font.DemiBold
                                    }

                                    Text {
                                        Layout.fillWidth: true
                                        text: backend.userDataDir
                                        color: theme.muted
                                        font.family: "monospace"
                                        font.pixelSize: 11
                                        elide: Text.ElideMiddle
                                    }
                                }

                                Button {
                                    text: qsTr("Open")
                                    Layout.preferredWidth: 100
                                    Layout.preferredHeight: 40
                                    font.pixelSize: 13
                                    onClicked: backend.openUserDataDir()
                                }
                            }
                        }
                    }
                }
            }
        }
    }

    // ============================================================
    // COPY TOAST
    // ============================================================
    Rectangle {
        id: toast
        anchors.horizontalCenter: parent.horizontalCenter
        anchors.bottom: parent.bottom
        anchors.bottomMargin: 80
        width: toastText.implicitWidth + 32
        height: 38
        radius: height / 2
        color: theme.foreground
        opacity: 0
        visible: opacity > 0
        z: 100

        Behavior on opacity { NumberAnimation { duration: 150 } }

        Text {
            id: toastText
            anchors.centerIn: parent
            text: qsTr("Copied")
            color: theme.background
            font.pixelSize: 13
            font.weight: Font.Medium
        }
    }

    Timer {
        id: toastTimer
        interval: 1400
        onTriggered: toast.opacity = 0
    }

    Connections {
        target: backend

        function onCopied() {
            toast.opacity = 1
            toastTimer.restart()
        }
    }

    // ============================================================
    // HELP OVERLAY
    // ============================================================
    Rectangle {
        id: helpOverlay
        anchors.fill: parent
        visible: win.helpVisible
        color: "#AA000000"
        z: 200

        MouseArea {
            anchors.fill: parent
            onClicked: win.helpVisible = false
        }

        Rectangle {
            id: helpCard
            width: Math.min(620, win.width - 80)
            height: helpColumn.implicitHeight + 48
            anchors.centerIn: parent
            radius: 14
            color: theme.card
            border.width: 1
            border.color: theme.border

            MouseArea { anchors.fill: parent }

            ColumnLayout {
                id: helpColumn
                anchors.fill: parent
                anchors.margins: 24
                spacing: 12

                RowLayout {
                    Layout.fillWidth: true
                    Text {
                        text: qsTr("Keyboard shortcuts")
                        color: theme.foreground
                        font.pixelSize: 18
                        font.weight: Font.Bold
                    }
                    Item { Layout.fillWidth: true }
                    Button {
                        text: qsTr("Close")
                        flat: true
                        focusPolicy: Qt.NoFocus
                        onClicked: win.helpVisible = false
                    }
                }

                KeyHint { keys: "Space"; label: qsTr("Commit the highlighted candidate (or add a space)") }
                KeyHint { keys: "1–9"; label: qsTr("Select a candidate by number") }
                KeyHint { keys: "← →"; label: qsTr("Change candidate page") }
                KeyHint { keys: "Esc"; label: qsTr("Clear the composition") }
                KeyHint { keys: "Ctrl+Z"; label: qsTr("Undo committed text") }
                KeyHint { keys: "Ctrl+Shift+Z"; label: qsTr("Redo committed text") }
                KeyHint { keys: "F1"; label: qsTr("Show/hide this help") }
                KeyHint { keys: "Ctrl+1–4"; label: qsTr("Switch tabs") }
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
                    font.weight: Font.Bold
                }

                Text {
                    Layout.fillWidth: true
                    wrapMode: Text.Wrap
                    text: qsTr("This console runs an embedded librime engine — the composition, candidates, and committed text above are real. The global Wayland/X11 input method is the separate <b>omarchy-rime</b> daemon. The Quickshell bar widget shows the state format that daemon publishes. Use <b>Redeploy</b> to push configuration changes to the daemon.")
                    color: theme.muted
                    font.pixelSize: 12
                    lineHeight: 1.35
                }

                Text {
                    Layout.fillWidth: true
                    wrapMode: Text.Wrap
                    text: qsTr("<b>Rime test 3</b> is a separate GTK3 test application in /tmp/opencode/ used for manual testing — it is <b>not part of this project</b> and can be deleted.")
                    color: theme.accent
                    font.pixelSize: 11
                    lineHeight: 1.35
                }
            }
        }
    }
}