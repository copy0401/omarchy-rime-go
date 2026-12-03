import QtQuick
import Quickshell
import Quickshell.Io
import qs.Commons
import qs.Ui

// Bar widget for the omarchy-rime daemon.
//
// The daemon writes its state to a JSON file (see internal/quickshell).  The
// FileView watches that file, so the widget follows every keystroke without a
// D-Bus round trip.  The active schema is shown by the stock keyboard-layout
// widget, which reads the daemon's fcitx-compatible D-Bus controller; this
// widget only appears while there is something to show, so the bar does not
// grow a second permanent input indicator.
BarWidget {
  id: root
  moduleName: "org.omarchy.rime"

  property var input: ({})

  readonly property string statePath: Quickshell.env("OMARCHY_RIME_STATE") || "/dev/shm/omarchy-rime-go-bar.json"
  readonly property string preedit: String(input.preedit || "")
  readonly property var candidates: input.candidates || []
  readonly property string firstCandidate: candidates.length > 0 ? String(candidates[0]) : ""
  readonly property bool composing: input.class === "composing"
  readonly property bool ascii: input.class === "ascii"
  readonly property bool ready: composing || ascii

  readonly property string label: composing
    ? "中 " + preedit + (firstCandidate !== "" ? "  " + firstCandidate : "")
    : (ascii ? "A" : "")

  readonly property string details: {
    var lines = []
    if (composing) lines.push("Rime: " + preedit)
    for (var i = 0; i < candidates.length && i < 9; i++)
      lines.push((i + 1) + ". " + candidates[i])
    if (input.schema) lines.push("Schema: " + input.schema)
    if (lines.length > 0) lines.push("Click to open the Rime console")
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

  visible: ready && label !== ""
  implicitWidth: button.implicitWidth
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

  WidgetButton {
    id: button
    anchors.fill: parent
    bar: root.bar
    text: root.label
    fontSize: Style.font.caption
    horizontalMargin: 6
    tooltipText: root.details
    onPressed: {
      if (root.bar) root.bar.run("omarchy-rime-go")
    }
  }
}
