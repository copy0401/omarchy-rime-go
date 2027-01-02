import QtQuick
import Quickshell
import Quickshell.Io
import Quickshell.Hyprland
import Quickshell.Wayland
import qs.Commons
import qs.Commons as Commons
import qs.Ui

// Bar widget for the omarchy-rime daemon.
//
// The Rime candidates can appear in five places, chosen in the console's
// settings page (stored in bar.json as "candidateWindow"):
//   bar      - in the bar itself, next to the middle/English button
//              (the original behaviour)
//   docked   - in a fixed window at the bottom centre of the screen
//   top      - in a fixed window at the top centre of the screen
//   floating - in a window that follows the cursor
//   caret    - next to the text caret.  On Wayland the daemon draws it
//              natively on the input-method popup surface (the widget
//              renders nothing); on X11 the widget places its card at the
//              caret rectangle reported through XIM (falling back to docked
//              when the client does not report one).
//   none     - nowhere; only the middle/English badge stays on the bar
// The docked, top and floating windows show only while composing and hide as soon
// as the composition ends.  The candidate the engine has selected (space would
// commit it) is underlined in the theme accent colour, the selection labels
// are the ones the engine reports (digits, or a schema's alternative select
// keys), and a small page marker shows where you are in the candidate list.
//
// Mouse: click a candidate to commit it, wheel over the widget to turn the
// page, right click the badge to open the Rime console.
//
// The daemon writes its state to a JSON file (see internal/quickshell).  The
// FileView watches that file, so the widget follows every keystroke without a
// D-Bus round trip.
BarWidget {
  id: root
  moduleName: "copy0401.rime-go"

  property var input: ({})

  readonly property string statePath: Quickshell.env("OMARCHY_RIME_STATE") || "/dev/shm/omarchy-rime-go-bar.json"
  // The Rime console writes the font of this widget to a small JSON file:
  // the widget is a separate program and cannot read the console's settings.
  readonly property string settingsPath: (Quickshell.env("XDG_CONFIG_HOME") || (Quickshell.env("HOME") || "") + "/.config") + "/omarchy-rime-go/bar.json"
  // Non-readonly so readSettings() can replace it; reassigning a property var
  // re-evaluates the fontFamily/fontSize bindings below.
  property var barSettings: ({})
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

  // Where the candidates appear: "bar" (in this widget, the default),
  // "docked" (a fixed window at the bottom centre of the screen),
  // "top" (a fixed window at the top centre),
  // "floating" (a window that follows the cursor), "caret" (next to the
  // text caret: native on Wayland, widget-drawn on X11) or "none" (hidden everywhere;
  // the badge stays).  The console persists the choice in bar.json; an
  // empty or missing value means the bar.
  readonly property string candidateMode: String(barSettings.candidateWindow || "bar")
  // The Wayland backend draws the caret popup natively.  On X11 the widget
  // draws the card at the caret rectangle from the XIM spot location; if the
  // client never reports one, keep candidates usable with the fixed docked
  // window instead of faking caret with cursor following.
  readonly property bool caretOnX11: candidateMode === "caret" && input.backend === "x11"
  readonly property string effectiveMode: caretOnX11 && input.caret !== true ? "docked" : candidateMode
  readonly property bool caretInWidget: effectiveMode === "caret" && input.backend === "x11" && input.caret === true
  readonly property bool candidatesInBar: effectiveMode === "bar"
  readonly property bool candidatePanelActive: effectiveMode === "docked" || effectiveMode === "top" || effectiveMode === "floating" || caretInWidget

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
  // configured one.  The default size follows Omarchy's system text size.
  readonly property string textFontFamily: fontFamily !== "" ? fontFamily
                                                            : (bar && bar.fontFamily ? bar.fontFamily : Style.font.family)
  readonly property int textFontSize: fontSize > 0 ? fontSize : Style.font.body

  // The candidates, their selection labels and the page marker are all
  // painted black, on both the light and the dark theme.  The selected
  // candidate is marked by its underline alone.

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
        if (pressedButton === Qt.LeftButton) {
          if (root.bar) root.bar.run("omarchy-rime --toggle-ascii")
        } else if (pressedButton === Qt.RightButton && root.bar) {
          root.bar.run("omarchy-rime-go")
        }
      }
      // delta > 0 means scroll down -> back page
      onWheelMoved: delta => root.turnPage(delta > 0)
    }

    // In docked/floating mode the candidates move out of the bar into the
    // candidate window; only the badge stays here, so the list only renders
    // here in bar mode.
    Repeater {
      // An integer model makes modelData the index; hand the Repeater the
      // candidate strings so modelData is the text.  The delegate is the
      // CandidateItem component itself — declaring `required` properties in
      // a delegate wrapper would shadow them and leave them uninitialized.
      model: root.composing && root.candidatesInBar
        ? root.candidates.slice(0, root.shownCount) : []

      delegate: CandidateItem {}
    }

    Text {
      visible: root.paging && root.candidatesInBar
      // Where you are in the candidate list: ‹1/2› with current and total pages.
      text: "‹" + root.page + "/" + root.totalPages + "›"
      color: "#000000"
      font.family: root.textFontFamily
      font.pixelSize: root.textFontSize
      y: (button.height - height) / 2
    }
  }

  // One selectable candidate: the selection label (digit or a schema's
  // alternative select key) and the candidate text, painted black with the
  // marked one underlined.  Shared by the bar row and the docked/floating
  // candidate window so both behave identically.
  component CandidateItem: Item {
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
      // The selection label is always black, whether marked or not; the
      // marked one is additionally underlined with the candidate text.
      color: "#000000"
      font.family: root.textFontFamily
      font.pixelSize: root.textFontSize
    }

    Text {
      id: valueText
      x: labelText.width + 3
      y: (candidateDelegate.height - height) / 2
      text: candidateDelegate.modelData
      // Candidates are painted black; the marked one is underlined too,
      // so it reads as selected.  Weight stays normal so the bar does
      // not start to wobble.
      color: "#000000"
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

  // The docked / top / floating candidate window.  Shows only while
  // composing, in "docked" mode fixed at the bottom centre of the screen,
  // in "top" mode fixed at the top centre, and in "floating" mode following
  // the cursor (which may move between monitors).  In "bar" and "none"
  // modes, or in "caret" mode on Wayland (the daemon draws its native popup),
  // this window never maps.
  //
  // The window spans one screen as a fullscreen layer-shell overlay and the
  // candidate card is positioned inside it.  `mask` limits the clickable
  // region to the card, so clicks elsewhere pass through to the windows
  // below — the candidate window must never steal a click from the app being
  // typed into.
  PanelWindow {
    id: candidateWindow
    visible: root.ready && root.composing && root.candidatePanelActive
    color: "transparent"
    exclusionMode: ExclusionMode.Ignore
    focusable: false
    // One monitor per bar widget instance; the full-screen overlay must not
    // spread to the neighbouring monitors.
    anchors { top: true; bottom: true; left: true; right: true }

    WlrLayershell.namespace: "omarchy-rime-candidates"
    WlrLayershell.layer: WlrLayer.Overlay
    WlrLayershell.keyboardFocus: WlrKeyboardFocus.None

    // The card only: clicks outside it pass through to the windows below.
    mask: Region { item: card }

    // The screen the window is on: the bar's screen in docked mode, the
    // cursor's screen in floating mode.  Falls back to the bar's screen so
    // the window always has somewhere to map even before the first cursor
    // move lands or while the focused monitor is unknown.
    readonly property var windowScreen: {
      var barScreen = root.QsWindow ? root.QsWindow.window.screen : null
      if (root.caretInWidget) {
        var screens = Quickshell.screens
        for (var i = 0; i < screens.length; i++) {
          var s = screens[i]
          if (Number(root.input.caretX || 0) >= s.x && Number(root.input.caretX || 0) < s.x + s.width
              && Number(root.input.caretY || 0) >= s.y && Number(root.input.caretY || 0) < s.y + s.height) return s
        }
        var focused = Hyprland.focusedMonitor ? screenForName(Hyprland.focusedMonitor.name) : null
        return focused || barScreen
      }
      if (root.effectiveMode !== "floating") return barScreen
      // Follow the monitor the pointer is actually on, looked up from the
      // polled cursor position rather than the focused monitor (which can
      // differ when typing in one window and pointing at another).  Falls
      // back to the focused monitor, then the bar's screen.
      var screens = Quickshell.screens
      for (var i = 0; i < screens.length; i++) {
        var s = screens[i]
        if (cursorX >= s.x && cursorX < s.x + s.width
            && cursorY >= s.y && cursorY < s.y + s.height) return s
      }
      var cursorScreen = Hyprland.focusedMonitor ? screenForName(Hyprland.focusedMonitor.name) : null
      return cursorScreen || barScreen
    }
    screen: windowScreen

    function screenForName(name) {
      var screens = Quickshell.screens
      for (var i = 0; i < screens.length; i++) {
        if (screens[i].name === name) return screens[i]
      }
      return null
    }

    // The cursor position, polled from Hyprland with `hyprctl cursorpos`.
    // Quickshell 0.3.2 does not forward Hyprland's cursorMove events to
    // onRawEvent (the binary has no handler for them), so event-driven
    // tracking is impossible and polling is the only way to follow the
    // pointer.  The coordinates come back in Hyprland's logical pixels,
    // which match the layer surface's coordinate space, so they are used
    // directly.  The poll runs only while composing in floating mode (the
    // pointer barely moves while typing, so 100 ms is plenty) and stops as
    // soon as the window hides.
    property real cursorX: 0
    property real cursorY: 0
    // Reactive, not a change handler: visible can already be true when the
    // component loads (the state file may hold a composing page), and
    // onVisibleChanged would never fire in that case, leaving the cursor
    // un-polled and the card clamped to the top-left corner.
    readonly property bool polling: visible && root.effectiveMode === "floating"

    Process {
      id: cursorProc
      command: ["hyprctl", "cursorpos", "-j"]
      stdout: StdioCollector {
        waitForEnd: true
        onStreamFinished: {
          try {
            var obj = JSON.parse(text)
            var x = Number(obj.x || 0)
            var y = Number(obj.y || 0)
            if (x !== candidateWindow.cursorX) candidateWindow.cursorX = x
            if (y !== candidateWindow.cursorY) candidateWindow.cursorY = y
          } catch (error) {
            // Non-JSON output or a missing hyprctl; keep the last position.
          }
        }
      }
    }

    // A plain timer schedules each poll: if the previous hyprctl call is
    // still running the timer simply skips a tick, which avoids the reentrancy
    // problem of restarting a Process from its own exited handler.  The
    // interval only runs while the floating window is up, and it also fires
    // shortly after the window first shows so the position is never left at
    // the top-left default.
    Timer {
      id: cursorTimer
      interval: 100
      repeat: true
      running: candidateWindow.polling
      onTriggered: {
        if (!cursorProc.running) cursorProc.running = true
      }
    }

    // Where the card sits.  Docked: bottom centre of the window's screen.
    // Top: top centre.  Floating: at the cursor, with a small gap below it
    // so the card does not sit under the pointer.  The cursor position and
    // the layer surface share Hyprland's logical coordinate space; the card
    // is positioned relative to the screen's top-left corner, then clamped
    // so it never falls off the edge.
    readonly property real cardX: {
      var x = 0
      if (root.caretInWidget) x = Number(root.input.caretX || 0) - (screen ? screen.x : 0)
      else if (root.effectiveMode === "floating") x = cursorX - (screen ? screen.x : 0)
      else x = (screen ? screen.width : 0) / 2 - card.implicitWidth / 2
      return Math.max(6, Math.min(x, (screen ? screen.width : 0) - card.implicitWidth - 6))
    }
    readonly property real cardY: {
      var y = 0
      if (root.caretInWidget)
        y = Number(root.input.caretY || 0) - (screen ? screen.y : 0) + Number(root.input.caretH || 24) + 8
      else if (root.effectiveMode === "floating")
        y = cursorY - (screen ? screen.y : 0) + 16
      else if (root.effectiveMode === "top")
        // Just below the top bar so the candidates do not cover it.
        y = Style.bar.sizeVertical + 8
      else
        y = (screen ? screen.height : 0) - card.implicitHeight - 32
      return Math.max(6, Math.min(y, (screen ? screen.height : 0) - card.implicitHeight - 6))
    }

    BorderSurface {
      id: card
      x: candidateWindow.cardX
      y: candidateWindow.cardY
      color: Commons.Color.popups.background
      borderSpec: Border.surfaceSpec("popups", "border", Commons.Color.popups.border, Math.max(1, Style.space(2)))
      radius: Style.cornerRadius
      // Candidate window: tighter vertical padding so the candidates don't have
      // excessive whitespace above/below.  popupPadding (14) is too generous.
      property int cardPadding: 6
      padding: cardPadding

      implicitWidth: row.implicitWidth + padding * 2 + 6
      implicitHeight: button.height + padding * 2

      // The same wheel paging as the bar badge: scroll up -> next page,
      // scroll down -> previous page.
      WheelHandler {
        acceptedDevices: PointerDevice.Mouse | PointerDevice.TouchPad
        onWheel: event => root.turnPage(event.angleDelta.y > 0)
      }

      Row {
        id: row
        anchors.centerIn: parent
        spacing: 8

        Repeater {
          model: root.composing ? root.candidates.slice(0, root.shownCount) : []

          delegate: CandidateItem {}
        }

        Text {
          visible: root.paging
          text: "‹" + root.page + "/" + root.totalPages + "›"
          color: "#000000"
          font.family: root.textFontFamily
          font.pixelSize: root.textFontSize
          anchors.verticalCenter: parent.verticalCenter
        }
      }
    }
  }
}
