import QtQuick
import QtQuick.Controls.Material
import QtQuick.Layouts

// A key cap plus what it does, for the footer and the shortcut sheet.
RowLayout {
    id: root

    property string keys
    property string label

    spacing: 6

    Rectangle {
        implicitWidth: key.implicitWidth + 12
        implicitHeight: 20
        radius: Math.min(4, Math.max(0, theme.radius))
        color: theme.input
        border.width: 1
        border.color: theme.border

        Text {
            id: key
            anchors.centerIn: parent
            text: root.keys
            color: theme.foreground
            font.pixelSize: 10
        }
    }

    Text {
        text: root.label
        color: theme.muted
        font.pixelSize: 11
    }
}
