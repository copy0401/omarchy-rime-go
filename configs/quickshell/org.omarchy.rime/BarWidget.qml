import QtQuick
import Quickshell
import Quickshell.Io
import qs.Commons
import qs.Ui

// Bar widget for the omarchy-rime daemon.
//
// This is the input method's candidate window: candidates are deliberately
// shown here, in the bar, instead of in a floating popup next to the text
// cursor.  The candidate the engine has selected (space would commit it) is
// underlined in the theme accent colour, the selection labels are the ones
// the engine reports (digits, or a schema's alternative select keys), and a
// small page marker shows where you are in the candidate list.
//
// Mouse: click a candidate to commit it, wheel over the widget to turn the
// page, right click the badge to open the Rime console.
//
// The daemon writes its state to a JSON file (see internal/quickshell).  The
// FileView watches that file, so the widget follows every keystroke without a
// D-Bus round trip.
BarWidget {
  id: root
  moduleName: "org.omarchy.rime"

  property var input: ({})

  readonly property string statePath: Quickshell.env("OMARCHY_RIME_STATE") || "/dev/shm/omarchy-rime-go-bar.json"
  // The Rime console writes the font of this widget to a small JSON file:
  // the widget is a separate program and cannot read the console's settings.
  readonly property string settingsPath: (Quickshell.env("XDG_CONFIG_HOME") || (Quickshell.env("HOME") || "") + "/.config") + "/omarchy-rime-go/bar.json"
  readonly property var barSettings: ({})
  readonly property string fontFamily: String(barSettings.fontFamily || "")
  readonly property int fontSize: Number(barSettings.fontSize || 0)
  readonly property string preedit: String(input.preedit || "")
  readonly property var candidates: input.candidates || []
  readonly property var selectLabels: input.selectLabels || []
  // The 0-based index of the candidate space would commit.
  readonly property int highlight: Math.max(0, Math.min(Number(input.highlight || 0), candidates.length - 1))
  readonly property bool composing: input.class === "composing"
  readonly property bool ascii: input.class === "ascii"
  readonly property bool ready: composing || ascii || input.class === "idle"
  // When the daemon runs with --no-inline the typed code is not shown in the
  // text field; the bar shows it here instead.
  readonly property bool showPreedit: input.inline !== true

  // Candidates per page: the engine's page_size, capped by the widget
  // setting.  The candidate list from the daemon is one page already.
  readonly property int pageSize: Math.max(1, Math.min(10, Number(setting("maxCandidates", 0)) || Number(input.pageSize || 9)))
  readonly property int shownCount: Math.min(candidates.length, pageSize)
  readonly property int page: Math.max(1, Number(input.page || 1))
  readonly property int totalPages: Math.max(1, Number(input.totalPages || 1))
  readonly property bool lastPage: input.lastPage === true
  // Paging is only worth a marker when there is somewhere to go.
  readonly property bool paging: composing && shownCount > 0 && !(page === 1 && lastPage)

  // The font of the candidates: the theme font unless the Rime console
  // configured one.
  readonly property string textFontFamily: fontFamily !== "" ? fontFamily
                                                            : (bar && bar.fontFamily ? bar.fontFamily : Style.font.family)
  readonly property int textFontSize: fontSize > 0 ? fontSize : Style.font.caption

  // The bar paints dark text on a light background (and the reverse in the
  // dark theme); the marked candidate takes the theme accent so it stands
  // out without hard-coding colours.
  readonly property color baseColor: bar && bar.barForeground ? bar.barForeground : Commons.Color.foreground
  readonly property color mutedColor: Commons.Color.muted
  readonly property color markColor: Commons.Color.accent

  readonly property string label: ascii ? "A" : "中"

  readonly property string details: {
    var lines = []
    if (candidateList !== "") lines.push(candidateList)
    if (paging) lines.push("Page: " + page)
    if (input.schema) lines.push("Schema: " + input.schema)
    lines.push("Click a candidate to commit; wheel turns the page; right click opens the Rime console")
    return lines.join("\n")
  }

  readonly property string candidateList: {
    var parts = []
    for (var i = 0; i < shownCount; i++) {
      parts.push(root.selectLabels[i] ? root.selectLabels[i] : String(i + 1))
      parts.push(String(candidates[i]))
    }
    return parts.join(" ")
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

  function readSettings(raw) {
    if (!raw || !raw.trim()) {
      barSettings = ({})
      return
    }
    try {
      barSettings = JSON.parse(raw)
    } catch (error) {
      barSettings = ({})
    }
  }

  function turnPage(back) {
    if (bar) bar.run("omarchy-rime --page " + (back ? "back" : "next"))
  }

  function commitCandidate(index) {
    if (bar) bar.run("omarchy-rime --select " + index)
  }

  visible: ready
  implicitWidth: strip.implicitWidth + 12
  implicitHeight: button.implicitHeight

  // The wheel turns the page wherever it is over the widget; the badge has
  // its own wheel handling, routed through onWheelMoved below.
  // Scroll UP (negative delta) -> next page; Scroll DOWN (positive delta) -> previous page.
  WheelHandler {
    acceptedDevices: PointerDevice.Mouse | PointerDevice.TouchPad
    onWheel: event => root.turnPage(event.angleDelta.y > 0)
  }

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

  // The font the Rime console configured for this widget.
  FileView {
    id: settingsFile
    path: root.settingsPath
    watchChanges: true
    printErrors: false
    onLoaded: root.readSettings(text())
    onLoadFailed: root.readSettings("")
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
      fontSize: root.textFontSize
      fontFamily: root.textFontFamily
      horizontalMargin: 2
      tooltipText: root.details
      onPressed: function (pressedButton) {
        // The badge keeps the mouse out of the way: only the right button
        // opens the console, so a stray left click does not summon a window.
        if (pressedButton === Qt.RightButton && root.bar) root.bar.run("omarchy-rime-go")
      }
      // delta > 0 means scroll down -> back page
      onWheelMoved: delta => root.turnPage(delta > 0)
    }

    // The typed code (preedit) is shown on the bar only when the daemon
    // renders it there instead of in the text field (--no-inline).  When the
    // client shows it inline, repeating it on the bar would only double it.
    Text {
      visible: root.composing && root.showPreedit && root.preedit !== ""
      text: root.preedit
      color: root.mutedColor
      font.family: root.textFontFamily
      font.pixelSize: root.textFontSize
      y: (button.height - height) / 2
    }

    Repeater {
      // An integer model makes modelData the index; hand the Repeater the
      // candidate strings so modelData is the text.
      model: root.composing ? root.candidates.slice(0, root.shownCount) : []

      delegate: Item {
        id: candidateDelegate
        required property int index
        required property var modelData
        readonly property bool marked: index === root.highlight
        readonly property string mark: {
          var candidateLabels = root.selectLabels
          if (index < candidateLabels.length && String(candidateLabels[index]) !== "")
            return String(candidateLabels[index])
          return String(index + 1)
        }

        width: labelText.width + 3 + valueText.width
        height: button.height

        Text {
          id: labelText
          x: 0
          y: (candidateDelegate.height - height) / 2
          text: candidateDelegate.mark
          color: candidateDelegate.marked ? root.markColor : root.mutedColor
          font.family: root.textFontFamily
          font.pixelSize: root.textFontSize
        }

        Text {
          id: valueText
          x: labelText.width + 3
          y: (candidateDelegate.height - height) / 2
          text: candidateDelegate.modelData
          // The selected candidate is underlined in the accent colour; it
          // keeps the normal weight so the bar does not start to wobble.
          color: candidateDelegate.marked ? root.markColor : root.baseColor
          font.family: root.textFontFamily
          font.pixelSize: root.textFontSize
          font.underline: candidateDelegate.marked
        }

        MouseArea {
          anchors.fill: parent
          cursorShape: Qt.PointingHandCursor
          onClicked: root.commitCandidate(candidateDelegate.index)
        }
      }
    }

    Text {
      visible: root.paging
      // Where you are in the candidate list: ‹1/2› with current and total pages.
      text: "‹" + root.page + "/" + root.totalPages + "›"
      color: root.mutedColor
      font.family: root.textFontFamily
      font.pixelSize: root.textFontSize
      y: (button.height - height) / 2
    }
  }
}
