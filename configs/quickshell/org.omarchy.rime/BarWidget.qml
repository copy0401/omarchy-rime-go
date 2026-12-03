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
// candidates inline (not only in the tooltip).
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
  readonly property bool composing: input.class === "composing"
  readonly property bool ascii: input.class === "ascii"
  readonly property bool ready: composing || ascii || input.class === "idle"

  // Rime pages hold up to nine candidates; selection keys 1-9 match the
  // numbers shown when showNumbers is on.
  readonly property int maxCandidates: Math.max(1, Math.min(9, Number(setting("maxCandidates", 9))))
  readonly property bool showNumbers: setting("showNumbers", true) !== false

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
  readonly property string label: {
    if (composing)
      return "中 " + preedit + (candidateList !== "" ? " │ " + candidateList : "")
    return ascii ? "A" : "中"
  }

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
