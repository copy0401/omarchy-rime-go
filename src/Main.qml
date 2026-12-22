import QtQuick
import QtQuick.Controls
import QtQuick.Controls.Material
import QtQuick.Layouts

// A single-page Rime input console.  One test field, the candidate strip,
// the committed output, and the bar-widget font settings.  No tab navigation.
ApplicationWindow {
    id: win

    width: 860
    height: 520
    minimumWidth: 720
    minimumHeight: 420
    visible: true
    title: qsTr("Rime Input Console")
    color: theme.background

    Material.theme: theme.dark ? Material.Dark : Material.Light
    Material.accent: theme.accent
    Material.roundedScale: theme.radius

    Shortcut { sequence: "Ctrl+Q"; context: Qt.ApplicationShortcut; onActivated: Qt.quit() }

    onActiveChanged: if (active) inputField.forceActiveFocus()

    ColumnLayout {
        anchors.fill: parent
        anchors.margins: 16
        spacing: 12

        // ---------- Header: schema + status + redeploy ----------
        RowLayout {
            Layout.fillWidth: true
            spacing: 10

            Text {
                text: qsTr("Rime Console")
                color: theme.foreground
                font.pixelSize: 15
                font.weight: Font.DemiBold
            }

            Item { Layout.fillWidth: true }

            // Schema selector
            ComboBox {
                id: schemaCombo
                Layout.preferredWidth: 240
                Layout.preferredHeight: 34
                focusPolicy: Qt.NoFocus
                model: backend.schemas
                textRole: "name"
                currentIndex: {
                    var i = backend.currentSchemaId
                    for (var k = 0; k < model.length; k++)
                        if (model[k].id === i) return k
                    return -1
                }
                onActivated: {
                    if (currentIndex >= 0 && currentIndex < model.length)
                        backend.selectSchema(model[currentIndex].id)
                    inputField.forceActiveFocus()
                }
                ToolTip.text: qsTr("Input schema")
            }

            // Redeploy
            Button {
                text: backend.deploying ? qsTr("Deploying…") : qsTr("Redeploy")
                enabled: backend.ready && !backend.deploying
                Layout.preferredHeight: 34
                font.pixelSize: 12
                // Unified button look: black text on a white background with
                // a black border.
                contentItem: Text {
                    text: parent.text
                    color: "#000000"
                    horizontalAlignment: Text.AlignHCenter
                    verticalAlignment: Text.AlignVCenter
                }
                background: Rectangle {
                    color: "#FFFFFF"
                    antialiasing: true
                    border.width: 1
                    border.color: "#d0d7de"
                    radius: 6
                }
                onClicked: backend.redeploy()
            }

            // Open the Rime user data directory
            Button {
                text: qsTr("Open user Rime folder")
                Layout.preferredHeight: 34
                font.pixelSize: 12
                contentItem: Text {
                    text: parent.text
                    color: "#000000"
                    horizontalAlignment: Text.AlignHCenter
                    verticalAlignment: Text.AlignVCenter
                }
                background: Rectangle {
                    color: "#FFFFFF"
                    antialiasing: true
                    border.width: 1
                    border.color: "#d0d7de"
                    radius: 6
                }
                onClicked: backend.openUserDataDir()
                ToolTip.visible: hovered
                ToolTip.text: qsTr("Open the Rime user data directory (%1)").arg(backend.userDataDir)
                ToolTip.delay: 400
            }
        }

        // ---------- "中" ASCII toggle + test input field ----------
        RowLayout {
            Layout.fillWidth: true
            spacing: 8

            // "中"/"A" ASCII mode toggle button (black text, white
            // background, black border — matching the other console buttons).
            Button {
                id: asciiToggle
                text: backend.asciiMode ? "A" : "中"
                Layout.preferredWidth: 44
                Layout.preferredHeight: 44
                font.pixelSize: 16
                font.weight: Font.DemiBold
                contentItem: Text {
                    text: parent.text
                    color: "#000000"
                    horizontalAlignment: Text.AlignHCenter
                    verticalAlignment: Text.AlignVCenter
                }
                background: Rectangle {
                    color: "#FFFFFF"
                    antialiasing: true
                    border.width: 1
                    border.color: "#d0d7de"
                    radius: 8
                }
                onClicked: backend.setAsciiMode(!backend.asciiMode)
                ToolTip.visible: hovered
                ToolTip.text: backend.asciiMode
                    ? qsTr("Switch to Chinese mode")
                    : qsTr("Switch to ASCII mode")
                ToolTip.delay: 400
            }

            // ---------- Single-line test input field ----------
            Rectangle {
            Layout.fillWidth: true
            Layout.preferredHeight: 44
            radius: 8
            color: theme.input
            border.width: 1
            border.color: inputField.activeFocus ? theme.accent : theme.border

            Text {
                id: inputPlaceholder
                anchors.fill: parent
                anchors.leftMargin: 14
                anchors.rightMargin: 14
                verticalAlignment: Text.AlignVCenter
                visible: !backend.composing && !backend.asciiMode
                text: qsTr("Type pinyin, bopomofo, cangjie, or your schema's input here")
                color: theme.muted
                font.pixelSize: 16
                elide: Text.ElideRight
            }

            Text {
                id: inputText
                anchors.fill: parent
                anchors.leftMargin: 14
                anchors.rightMargin: 14
                verticalAlignment: Text.AlignVCenter
                text: backend.composing ? backend.preedit : ""
                color: backend.composing ? theme.foreground : theme.muted
                font.pixelSize: 20
                font.weight: Font.Medium
                elide: Text.ElideRight
            }

            // ASCII indicator inside the field
            Text {
                visible: backend.asciiMode && !backend.composing
                anchors.right: parent.right
                anchors.rightMargin: 14
                anchors.verticalCenter: parent.verticalCenter
                text: qsTr("ASCII")
                color: theme.muted
                font.pixelSize: 11
                font.weight: Font.Medium
            }

            // Blinking caret when composing
            Rectangle {
                id: caret
                visible: backend.composing && inputField.activeFocus
                width: 2
                height: 22
                color: theme.accent
                anchors.verticalCenter: parent.verticalCenter
                x: Math.min(inputText.implicitWidth + 16, parent.width - 24)
                SequentialAnimation on opacity {
                    running: backend.composing
                    loops: Animation.Infinite
                    NumberAnimation { to: 0; duration: 530; easing.type: Easing.InOutQuad }
                    NumberAnimation { to: 1; duration: 530; easing.type: Easing.InOutQuad }
                }
            }

            // Focus / key handling
            Item {
                id: inputField
                anchors.fill: parent
                focus: true
                activeFocusOnTab: false

                Keys.onPressed: (event) => {
                    if (!event.isAutoRepeat)
                        backend.pressKey(event.key, event.text, event.modifiers)
                    event.accepted = true
                }

                TapHandler { onTapped: inputField.forceActiveFocus() }
            }
            }
        }

        // ---------- Candidates ----------
        Frame {
            Layout.fillWidth: true
            Layout.preferredHeight: 56
            background: Rectangle {
                color: theme.card
                radius: 8
                border.width: 1
                border.color: theme.border
            }

            RowLayout {
                anchors.fill: parent
                anchors.margins: 8
                spacing: 6

                ToolButton {
                    id: btnPrevPage
                    text: "‹"
                    enabled: backend.candidates.length > 0
                    onClicked: { backend.previousPage(); inputField.forceActiveFocus() }
                }

                ListView {
                    id: candidateList
                    Layout.fillWidth: true
                    Layout.fillHeight: true
                    orientation: ListView.Horizontal
                    spacing: 6
                    clip: true
                    interactive: false
                    model: backend.candidates

                    delegate: Rectangle {
                        required property int index
                        required property var modelData

                        width: Math.max(64, tileRow.implicitWidth + 28)
                        height: candidateList.height
                        radius: 6
                        color: index === backend.highlightedCandidate ? theme.accent : theme.input
                        border.width: index === backend.highlightedCandidate ? 0 : 1
                        border.color: theme.border

                        RowLayout {
                            id: tileRow
                            anchors.centerIn: parent
                            spacing: 6
                            Text {
                                text: modelData.label
                                color: index === backend.highlightedCandidate ? theme.accentForeground : theme.muted
                                font.pixelSize: 10
                                opacity: 0.85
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
                                font.pixelSize: 10
                                opacity: 0.7
                                elide: Text.ElideRight
                                Layout.maximumWidth: 90
                            }
                        }

                        MouseArea {
                            anchors.fill: parent
                            cursorShape: Qt.PointingHandCursor
                            onClicked: { backend.selectCandidate(index); inputField.forceActiveFocus() }
                        }
                    }
                }

                ToolButton {
                    id: btnNextPage
                    text: "›"
                    enabled: backend.candidates.length > 0
                    onClicked: { backend.nextPage(); inputField.forceActiveFocus() }
                }

                Text {
                    visible: backend.candidates.length > 0 && !backend.isLastPage
                    Layout.alignment: Qt.AlignVCenter
                    text: "‹" + backend.pageNo + "/" + backend.totalPages + "›"
                    color: theme.muted
                    font.pixelSize: 11
                }
            }
        }

        // ---------- Committed output (single line) ----------
        Rectangle {
            Layout.fillWidth: true
            Layout.fillHeight: true
            Layout.minimumHeight: 80
            radius: 8
            color: theme.card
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
                    lineHeight: 1.3
                    wrapMode: Text.WrapAnywhere
                }

                ScrollBar.vertical: ScrollBar { }
            }
        }

        // ---------- Bar widget font settings ----------
        Rectangle {
            Layout.fillWidth: true
            implicitHeight: 38
            radius: 8
            color: theme.card
            border.width: 1
            border.color: theme.border

            RowLayout {
                anchors.fill: parent
                anchors.leftMargin: 12
                anchors.rightMargin: 12
                spacing: 10

                Text {
                    text: qsTr("Inline style")
                    color: theme.muted
                    font.pixelSize: 11
                }

                // What the focused text field shows while composing.
                ComboBox {
                    id: inlineModeCombo
                    Layout.preferredWidth: 130
                    Layout.preferredHeight: 30
                    focusPolicy: Qt.NoFocus
                    model: [
                        { value: "composition", label: qsTr("Code") },
                        { value: "preview", label: qsTr("Preview") },
                        { value: "off", label: qsTr("Off") }
                    ]
                    textRole: "label"
                    currentIndex: {
                        var modes = ["composition", "preview", "off"]
                        var i = modes.indexOf(backend.inlineMode)
                        return i < 0 ? 0 : i
                    }
                    onActivated: {
                        backend.setInlineMode(model[currentIndex].value)
                    }
                    ToolTip.text: qsTr("What the text field shows while composing: the input code, the converted preview, or nothing")
                    ToolTip.visible: hovered
                    ToolTip.delay: 400
                }

                Text {
                    text: qsTr("Candidate window")
                    color: theme.muted
                    font.pixelSize: 11
                }

                ComboBox {
                    id: candidateWindowCombo
                    Layout.preferredWidth: 120
                    Layout.preferredHeight: 30
                    focusPolicy: Qt.NoFocus
                    model: [
                        { value: "bar", label: qsTr("In bar") },
                        { value: "docked", label: qsTr("Docked") },
                        { value: "floating", label: qsTr("Floating") }
                    ]
                    textRole: "label"
                    currentIndex: {
                        var modes = ["bar", "docked", "floating"]
                        var i = modes.indexOf(backend.barCandidateWindow)
                        return i < 0 ? 0 : i
                    }
                    onActivated: {
                        backend.setBarCandidateWindow(model[currentIndex].value)
                    }
                    ToolTip.text: qsTr("Where the Rime candidates appear: in the bar, in a fixed window at the bottom of the screen, or in a floating window that follows the cursor")
                    ToolTip.visible: hovered
                    ToolTip.delay: 400
                }

                Text {
                    text: qsTr("Font settings")
                    color: theme.muted
                    font.pixelSize: 11
                }

                ComboBox {
                    id: fontFamilyCombo
                    Layout.preferredWidth: 260
                    Layout.preferredHeight: 30
                    focusPolicy: Qt.NoFocus
                    // concat(), not "+": [""] + array stringifies both sides and
                    // would turn the model into one item per character.
                    model: [""].concat(backend.fontFamilies)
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

                    // Search text for the popup's filter box.  Empty means show all fonts.
                    property string fontFilter: ""
                    // The list shown in the popup; the "theme default" row stays on top.
                    // Seeded from the backend so it is never just the theme row:
                    // refreshFilteredFontModel only runs on filter changes, which
                    // never happen while the filter is empty.
                    property var filteredFontModel: [""].concat(backend.fontFamilies)

                    function refreshFilteredFontModel() {
                        var all = [""].concat(backend.fontFamilies)
                        var f = fontFilter.trim().toLowerCase()
                        var out = [""]
                        if (f !== "") {
                            for (var i = 1; i < all.length; i++) {
                                if (all[i].toLowerCase().indexOf(f) !== -1) out.push(all[i])
                            }
                        } else {
                            out = all.slice()
                        }
                        filteredFontModel = out
                    }
                    onFontFilterChanged: refreshFilteredFontModel()

                    // Custom popup: a filter field on top of a list that always
                    // shows its vertical scrollbar, so long font lists are easy
                    // to scan without scrolling through every entry.  The
                    // settings row sits at the bottom of the window, so the
                    // popup always opens upward and grows to fill the space
                    // above the combo.  The geometry is computed when the popup
                    // opens: mapToItem() must target the window's content item
                    // (the ApplicationWindow itself is not a QQuickItem), and a
                    // plain property binding would evaluate before the layout
                    // has positioned the combo.
                    popup: Popup {
                        id: fontPopup
                        padding: 0
                        focus: true
                        closePolicy: Popup.CloseOnEscape | Popup.CloseOnPressOutside

                        function updateGeometry() {
                            var top = fontFamilyCombo.mapToItem(win.contentItem, 0, 0).y
                            height = Math.min(Math.max(120, top - 6), 420)
                            width = Math.max(fontFamilyCombo.width + 40, 300)
                            x = 0
                            y = -(height + 2)
                        }

                        onAboutToShow: {
                            fontFamilyCombo.refreshFilteredFontModel()
                            updateGeometry()
                        }

                        onOpened: {
                            fontFilterField.text = fontFamilyCombo.fontFilter
                            fontFilterField.forceActiveFocus()
                        }

                        contentItem: ColumnLayout {
                            id: fontPopupContent
                            spacing: 0

                            TextField {
                                id: fontFilterField
                                Layout.fillWidth: true
                                Layout.margins: 6
                                Layout.bottomMargin: 4
                                placeholderText: qsTr("Filter fonts…")
                                onTextChanged: fontFamilyCombo.fontFilter = text
                            }

                            ListView {
                                id: fontList
                                Layout.fillWidth: true
                                Layout.fillHeight: true
                                clip: true
                                focus: true
                                model: fontFamilyCombo.filteredFontModel
                                currentIndex: fontFamilyCombo.highlightedIndex
                                // Always-on scrollbar: the user asked for a
                                // permanent scrollbar instead of scrolling the
                                // wheel through a long list of fonts.
                                ScrollBar.vertical: ScrollBar {
                                    policy: ScrollBar.AlwaysOn
                                }

                                delegate: ItemDelegate {
                                    id: fontListDelegate
                                    required property var modelData
                                    required property int index
                                    width: fontList.width
                                    text: modelData === "" ? qsTr("Theme font (auto)") : modelData
                                    highlighted: fontList.currentIndex === index
                                    onClicked: {
                                        var val = modelData // "" or a font family
                                        // Applying the value to the backend re-evaluates the
                                        // currentIndex binding against the full model, so no
                                        // manual index mapping is needed (and mapping by
                                        // fontFamilyCombo.model.indexOf would break inside the
                                        // nested delegate scope).
                                        backend.setBarFontFamily(val)
                                        fontFamilyCombo.fontFilter = "" // reset the filter after picking
                                        fontPopup.close()
                                    }
                                }
                            }
                        }
                    }
                }

                SpinBox {
                    id: fontSizeSpin
                    Layout.preferredWidth: 96
                    Layout.preferredHeight: 30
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
                    Layout.preferredHeight: 30
                    contentItem: Text {
                        text: parent.text
                        color: "#000000"
                        horizontalAlignment: Text.AlignHCenter
                        verticalAlignment: Text.AlignVCenter
                    }
                    background: Rectangle {
                        color: "#FFFFFF"
                        antialiasing: true
                        border.width: 1
                        border.color: "#d0d7de"
                        radius: 6
                    }
                    onClicked: backend.resetBarFont()
                }

                Item { Layout.fillWidth: true }

                Text {
                    text: backend.statusEnabled ? qsTr("Bar: live") : qsTr("Bar: off")
                    color: backend.statusEnabled ? theme.accent : theme.muted
                    font.pixelSize: 11
                    Layout.alignment: Qt.AlignVCenter
                    ToolTip.text: qsTr("Publish candidates to the bar widget")
                    MouseArea {
                        anchors.fill: parent
                        cursorShape: Qt.PointingHandCursor
                        onClicked: backend.setStatusEnabled(!backend.statusEnabled)
                    }
                }
            }
        }
    }
}
