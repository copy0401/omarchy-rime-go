import QtQuick
import QtQuick.Controls.Material
import QtQuick.Layouts

// A titled card: heading on top, content stacked under it. Uses the theme's
// card color and border so every section matches the desktop.
Rectangle {
    id: root

    property string heading
    property string note
    default property alias content: body.data

    implicitWidth: 220
    implicitHeight: layout.implicitHeight + 32
    color: theme.card
    radius: Math.min(12, Math.max(0, theme.radius))
    border.width: 1
    border.color: theme.border

    ColumnLayout {
        id: layout

        anchors.left: parent.left
        anchors.right: parent.right
        anchors.top: parent.top
        anchors.bottom: parent.bottom
        anchors.margins: 16
        spacing: 10

        RowLayout {
            Layout.fillWidth: true
            spacing: 8
            visible: root.heading !== "" || root.note !== ""

            Text {
                text: root.heading
                color: theme.foreground
                font.pixelSize: 13
                font.weight: Font.DemiBold
                font.letterSpacing: 0.4
            }

            Item { Layout.fillWidth: true }

            Text {
                text: root.note
                color: theme.muted
                font.pixelSize: 11
                elide: Text.ElideRight
                Layout.maximumWidth: 190
                visible: root.note !== ""
            }
        }

        ColumnLayout {
            id: body
            Layout.fillWidth: true
            Layout.fillHeight: true
            spacing: 10
        }
    }
}
