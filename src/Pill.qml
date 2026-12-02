import QtQuick
import QtQuick.Controls.Material

// Small status chip in the header. A colored dot carries the state, the text
// stays short so it does not compete with the title.
Rectangle {
    id: root

    property string label
    property bool dotVisible: true
    property color dotColor: theme.accent

    implicitWidth: row.implicitWidth + 20
    implicitHeight: 26
    radius: height / 2
    color: theme.input
    border.width: 1
    border.color: theme.border

    Row {
        id: row
        anchors.centerIn: parent
        spacing: 7

        Rectangle {
            width: 7
            height: 7
            radius: 3.5
            anchors.verticalCenter: parent.verticalCenter
            color: root.dotColor
            visible: root.dotVisible
        }

        Text {
            text: root.label
            color: theme.muted
            font.pixelSize: 11
            anchors.verticalCenter: parent.verticalCenter
        }
    }
}
