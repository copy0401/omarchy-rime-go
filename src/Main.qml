import QtQuick
import QtQuick.Controls
import QtQuick.Controls.Material
import QtQuick.Layouts

// A single-page Rime console: the schema controls and the bar-widget
// settings.  Input itself lives in the daemon and the bar widget.
ApplicationWindow {
    id: win

    width: 760
    height: 480
    minimumWidth: 700
    minimumHeight: 470
    visible: true
    title: qsTr("RIME Console")
    color: theme.background
    font.pixelSize: 16

    Material.theme: theme.dark ? Material.Dark : Material.Light
    Material.accent: theme.accent
    Material.roundedScale: theme.radius

    Shortcut { sequence: "Ctrl+Q"; context: Qt.ApplicationShortcut; onActivated: Qt.quit() }

    ColumnLayout {
        anchors.fill: parent
        anchors.margins: 22
        spacing: 18

        // ---------- Header: title + folder / redeploy buttons ----------
        RowLayout {
            Layout.fillWidth: true
            spacing: 10

            Text {
                text: qsTr("RIME Console")
                color: theme.foreground
                font.pixelSize: 16
                font.weight: Font.DemiBold
            }

            Item { Layout.fillWidth: true }

            // Open the Rime user data directory
            Button {
                text: qsTr("Open user Rime folder")
                Layout.preferredHeight: 36
                font.pixelSize: 16
                contentItem: Text {
                    text: parent.text
                    color: "#000000"
                    font.pixelSize: 16
                    horizontalAlignment: Text.AlignHCenter
                    verticalAlignment: Text.AlignVCenter
                }
                background: Rectangle {
                    color: "#FFFFFF"
                    antialiasing: true
                    border.width: 1
                    border.color: "#d0d7de"
                    radius: 4
                }
                onClicked: backend.openUserDataDir()
                ToolTip.visible: hovered
                ToolTip.text: qsTr("Open the Rime user data directory (%1)").arg(backend.userDataDir)
                ToolTip.delay: 400
            }

            // Redeploy
            Button {
                text: backend.deploying ? qsTr("Deploying…") : qsTr("Redeploy")
                enabled: backend.ready && !backend.deploying
                Layout.preferredHeight: 36
                font.pixelSize: 16
                contentItem: Text {
                    text: parent.text
                    color: "#000000"
                    font.pixelSize: 16
                    horizontalAlignment: Text.AlignHCenter
                    verticalAlignment: Text.AlignVCenter
                }
                background: Rectangle {
                    color: "#FFFFFF"
                    antialiasing: true
                    border.width: 1
                    border.color: "#d0d7de"
                    radius: 4
                }
                onClicked: backend.redeploy()
            }
        }

        // ---------- Plain test input field (no wiring to the console) ----------
        Rectangle {
            Layout.fillWidth: true
            implicitHeight: 64
            radius: 4
            color: theme.card
            border.width: 1
            border.color: theme.border

            TextField {
                id: testInput
                anchors.fill: parent
                anchors.leftMargin: 16
                anchors.rightMargin: 16
                anchors.topMargin: 10
                anchors.bottomMargin: 10
                font.pixelSize: 16
                placeholderText: qsTr("Type here to test input")
                selectByMouse: true
                focus: true
            }
        }

        // ---------- Settings card ----------
        Rectangle {
            Layout.fillWidth: true
            Layout.fillHeight: true
            radius: 4
            color: theme.card
            border.width: 1
            border.color: theme.border

            GridLayout {
                anchors.fill: parent
                anchors.margins: 20
                columns: 2
                columnSpacing: 18
                rowSpacing: 16

                // ---------- Schema ----------
                Text {
                    text: qsTr("Schema switch")
                    color: theme.foreground
                    font.pixelSize: 16
                    Layout.preferredWidth: 130
                    Layout.alignment: Qt.AlignLeft | Qt.AlignVCenter
                }

                ComboBox {
                    id: schemaCombo
                    Layout.preferredWidth: 300
                    Layout.preferredHeight: 36
                    font.pixelSize: 16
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
                    }
                    ToolTip.text: qsTr("Input schema")
                    ToolTip.visible: hovered
                    ToolTip.delay: 400
                }

                // ---------- Inline mode ----------
                Text {
                    text: qsTr("Inline mode")
                    color: theme.foreground
                    font.pixelSize: 16
                    Layout.preferredWidth: 130
                    Layout.alignment: Qt.AlignLeft | Qt.AlignVCenter
                }

                ComboBox {
                    id: inlineModeCombo
                    Layout.preferredWidth: 200
                    Layout.preferredHeight: 36
                    font.pixelSize: 16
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

                // ---------- Candidate window ----------
                Text {
                    text: qsTr("Candidate window")
                    color: theme.foreground
                    font.pixelSize: 16
                    Layout.preferredWidth: 130
                    Layout.alignment: Qt.AlignLeft | Qt.AlignVCenter
                }

                ComboBox {
                    id: candidateWindowCombo
                    Layout.preferredWidth: 200
                    Layout.preferredHeight: 36
                    font.pixelSize: 16
                    focusPolicy: Qt.NoFocus
                    model: [
                        { value: "bar", label: qsTr("In bar") },
                        { value: "docked", label: qsTr("Docked") },
                        { value: "top", label: qsTr("Top") },
                        { value: "floating", label: qsTr("Floating") },
                        { value: "caret", label: qsTr("Follow caret") },
                        { value: "none", label: qsTr("Show none") }
                    ]
                    textRole: "label"
                    currentIndex: {
                        var modes = ["bar", "docked", "top", "floating", "caret", "none"]
                        var i = modes.indexOf(backend.barCandidateWindow)
                        return i < 0 ? 0 : i
                    }
                    onActivated: {
                        backend.setBarCandidateWindow(model[currentIndex].value)
                    }
                    ToolTip.text: qsTr("Where the Rime candidates appear: in the bar, in a fixed window at the bottom or top center of the screen, in a floating window that follows the cursor, in a window that follows the text caret, or nowhere")
                    ToolTip.visible: hovered
                    ToolTip.delay: 400
                }

                // ---------- Font family ----------
                Text {
                    text: qsTr("Font settings")
                    color: theme.foreground
                    font.pixelSize: 16
                    Layout.preferredWidth: 130
                    Layout.alignment: Qt.AlignLeft | Qt.AlignVCenter
                }

                RowLayout {
                    Layout.fillWidth: true
                    spacing: 8

                    ComboBox {
                        id: fontFamilyCombo
                        Layout.preferredWidth: 300
                        Layout.preferredHeight: 36
                        font.pixelSize: 16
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

                        // Custom popup: a filter field on top of a list that
                        // always shows its vertical scrollbar.  The geometry
                        // is computed when the popup opens: mapToItem() must
                        // target the window's content item (the
                        // ApplicationWindow itself is not a QQuickItem), and a
                        // plain property binding would evaluate before the
                        // layout has positioned the combo.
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
                                    font.pixelSize: 16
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
                                    ScrollBar.vertical: ScrollBar {
                                        policy: ScrollBar.AlwaysOn
                                    }

                                    delegate: ItemDelegate {
                                        id: fontListDelegate
                                        required property var modelData
                                        required property int index
                                        width: fontList.width
                                        font.pixelSize: 16
                                        text: modelData === "" ? qsTr("Theme font (auto)") : modelData
                                        highlighted: fontList.currentIndex === index
                                        onClicked: {
                                            var val = modelData // "" or a font family
                                            backend.setBarFontFamily(val)
                                            fontFamilyCombo.fontFilter = ""
                                            fontPopup.close()
                                        }
                                    }
                                }
                            }
                        }
                    }

                    // Reset the font family
                    Button {
                        text: qsTr("Reset")
                        Layout.preferredHeight: 36
                        font.pixelSize: 16
                        contentItem: Text {
                            text: parent.text
                            color: "#000000"
                            font.pixelSize: 16
                            horizontalAlignment: Text.AlignHCenter
                            verticalAlignment: Text.AlignVCenter
                        }
                        background: Rectangle {
                            color: "#FFFFFF"
                            antialiasing: true
                            border.width: 1
                            border.color: "#d0d7de"
                            radius: 4
                        }
                        onClicked: backend.resetBarFontFamily()
                        ToolTip.visible: hovered
                        ToolTip.text: qsTr("Reset font")
                        ToolTip.delay: 400
                    }

                    Item { Layout.fillWidth: true }
                }

                // ---------- Font size ----------
                Text {
                    text: qsTr("Font family")
                    color: theme.foreground
                    font.pixelSize: 16
                    Layout.preferredWidth: 130
                    Layout.alignment: Qt.AlignLeft | Qt.AlignVCenter
                }

                RowLayout {
                    Layout.fillWidth: true
                    spacing: 8

                    SpinBox {
                        id: fontSizeSpin
                        Layout.preferredWidth: 120
                        Layout.preferredHeight: 36
                        font.pixelSize: 16
                        focusPolicy: Qt.NoFocus
                        from: 6
                        to: 72
                        editable: true
                        value: {
                            var size = backend.barFontSize > 0 ? backend.barFontSize : backend.omarchyFontSize
                            return Math.max(from, Math.min(to, size))
                        }
                        textFromValue: function (v) { return v }
                        valueFromText: function (t) {
                            var p = parseInt(t)
                            if (isNaN(p)) return from
                            return Math.max(from, Math.min(to, p))
                        }
                        onValueModified: backend.setBarFontSize(value)
                        ToolTip.text: qsTr("Font size (6–72; default follows the Omarchy system text size)")
                        ToolTip.visible: hovered
                        ToolTip.delay: 400
                    }

                    // Reset the font size
                    Button {
                        text: qsTr("Reset")
                        Layout.preferredHeight: 36
                        font.pixelSize: 16
                        contentItem: Text {
                            text: parent.text
                            color: "#000000"
                            font.pixelSize: 16
                            horizontalAlignment: Text.AlignHCenter
                            verticalAlignment: Text.AlignVCenter
                        }
                        background: Rectangle {
                            color: "#FFFFFF"
                            antialiasing: true
                            border.width: 1
                            border.color: "#d0d7de"
                            radius: 4
                        }
                        onClicked: backend.resetBarFontSize()
                        ToolTip.visible: hovered
                        ToolTip.text: qsTr("Reset font size")
                        ToolTip.delay: 400
                    }

                    Item { Layout.fillWidth: true }
                }
            }
        }
    }
}
