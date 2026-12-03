import QtQuick
import Quickshell
import Quickshell.Io
import qs.Commons
import qs.Ui

// Bar widget for the omarchy-rime daemon.
//
// This is the input method's candidate window: candidates are deliberately
// shown here, in the bar, instead of in a floating popup next to the text
// cursor.  The widget stays visible while the daemon runs so the candidate
// strip has a fixed place on the bar, and it lists the current page of
// candidates inline.  The candidate the engine has selected (space would
// commit it, 1-9 jump to it) is marked with the theme accent colour and a
// bolder weight, and it follows the selection keys and the page keys.
//
// The daemon writes its state to a JSON file (see internal/quickshell).  The
// FileView watches that file, so the widget follows every keystroke without a
// D-Bus round trip.
BarWidget {
  id: root
  moduleName: "org.omarchy.rime"

  property var input: ({})

  readonly property string statePath: Quickshell.env("OMARCHY_RIME_STATE") || "/dev/shm/omarchy-rime-go-bar.json"
  readonly property string preedit: String(input.preedit || "")
  readonly property var candidates: input.candidates || []
  // The 0-based index of the candidate space would commit.
  readonly property int highlight: Math.max(0, Math.min(Number(input.highlight || 0), candidates.length - 1))
  readonly property bool composing: input.class === "composing"
  readonly property bool ascii: input.class === "ascii"
  readonly property bool ready: composing || ascii || input.class === "idle"

  // Rime pages hold up to nine candidates; selection keys 1-9 match the
  // numbers shown when showNumbers is on.
  readonly property int maxCandidates: Math.max(1, Math.min(9, Number(setting("maxCandidates", 9))))
  readonly property bool showNumbers: setting("showNumbers", true) !== false

  // The bar paints dark text on a light background (and the reverse in the
  // dark theme); the marked candidate takes the theme accent so it stands
  // out without hard-coding colours.
  readonly property color baseColor: bar && bar.barForeground ? bar.barForeground : Commons.Color.foreground
  readonly property color mutedColor: Commons.Color.muted
  readonly property color markColor: Commons.Color.accent

  readonly property string candidateList: {
    var parts = []
    for (var i = 0; i < candidates.length && i < maxCandidates; i++) {
      var text = String(candidates[i])
      parts.push(showNumbers ? (i + 1) + " " + text : text)
    }
    return parts.join("  ")
  }

  // Idle still renders a small badge, so the widget never disappears and its
  // neighbours on the bar do not shift when composition starts.
  readonly property string label: ascii ? "A" : "中"

  readonly property string details: {
    var lines = []
    if (composing) lines.push("Rime: " + preedit)
    if (candidateList !== "") lines.push(candidateList)
    if (input.schema) lines.push("Schema: " + input.schema)
    lines.push("Candidates stay in the bar; click to open the Rime console")
    return lines.join("\n")
  }

  function readState(raw) {
    if (!raw || !raw.trim()) {
      input = ({})
      return
    }
    try {
      input = JSON.parse(raw)
    } catch (error) {
      input = ({})
    }
  }

  visible: ready
  implicitWidth: strip.implicitWidth + 12
  implicitHeight: button.implicitHeight

  FileView {
    id: stateFile
    path: root.statePath
    watchChanges: true
    printErrors: false
    onLoaded: root.readState(text())
    onLoadFailed: root.readState("")
    // text() is stale inside the change signal; reload routes the fresh
    // content through onLoaded.
    onFileChanged: reload()
  }

  Row {
    id: strip
    anchors.verticalCenter: parent.verticalCenter
    anchors.left: parent.left
    anchors.leftMargin: 6
    spacing: 8

    WidgetButton {
      id: button
      bar: root.bar
      text: root.label
      fontSize: Style.font.caption
      horizontalMargin: 2
      tooltipText: root.details
      onPressed: {
        if (root.bar) root.bar.run("omarchy-rime-go")
      }
    }

    Text {
      visible: root.composing && root.preedit !== ""
      text: root.preedit
      color: root.baseColor
      font.family: button.fontFamily
      font.pixelSize: Style.font.caption
      anchors.verticalCenter: parent ? parent.verticalCenter : undefined
    }

    Repeater {
      // An integer model makes modelData the index; hand the Repeater the
      // candidate strings so modelData is the text.
      model: root.composing ? root.candidates.slice(0, root.maxCandidates) : []

      delegate: Row {
        required property int index
        required property var modelData
        readonly property bool marked: index === root.highlight

        spacing: 3
        anchors.verticalCenter: parent ? parent.verticalCenter : undefined

        Text {
          visible: root.showNumbers
          text: index + 1
          color: marked ? root.markColor : root.mutedColor
          font.family: button.fontFamily
          font.pixelSize: Style.font.caption
          font.bold: marked
          anchors.verticalCenter: parent ? parent.verticalCenter : undefined
        }

        Text {
          text: modelData
          color: marked ? root.markColor : root.baseColor
          font.family: button.fontFamily
          font.pixelSize: Style.font.caption
          font.bold: marked
          font.underline: marked
          anchors.verticalCenter: parent ? parent.verticalCenter : undefined
        }
      }
    }
  }
}
