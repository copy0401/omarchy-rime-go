#include "backend.h"

#include <QClipboard>
#include <QCoreApplication>
#include <QDesktopServices>
#include <QDir>
#include <QFile>
#include <QFileInfo>
#include <QFontDatabase>
#include <QGuiApplication>
#include <QJsonDocument>
#include <QJsonObject>
#include <QProcess>
#include <QSettings>
#include <QStandardPaths>
#include <QStringList>
#include <QUrl>
#include <QtConcurrent>

#include "keymap.h"

namespace {

// The Omarchy desktop text size lives in ~/.config/omarchy/shell.toml under
// [font] base-size; omarchy-display-text-size (and the settings UI) writes it
// there.  It is the default font size for the bar candidates when the user has
// not picked one in this console.  Without the file the shell's own default
// (12 px) applies.
int readOmarchyFontSize() {
    const QString configDir = QStandardPaths::writableLocation(QStandardPaths::ConfigLocation);
    QFile file(QDir(configDir).filePath(QStringLiteral("omarchy/shell.toml")));
    if (!file.open(QIODevice::ReadOnly | QIODevice::Text))
        return 12;
    bool inFont = false;
    while (!file.atEnd()) {
        QString line = QString::fromUtf8(file.readLine()).trimmed();
        if (line.startsWith(QLatin1Char('['))) {
            const int close = line.indexOf(QLatin1Char(']'));
            inFont = close > 1 && line.mid(1, close - 1).trimmed() == QStringLiteral("font");
            continue;
        }
        if (!inFont)
            continue;
        const int eq = line.indexOf(QLatin1Char('='));
        if (eq < 0 || line.left(eq).trimmed() != QStringLiteral("base-size"))
            continue;
        QString value = line.mid(eq + 1).trimmed();
        const int hash = value.indexOf(QLatin1Char('#'));
        if (hash >= 0)
            value = value.left(hash).trimmed();
        value.remove(QLatin1Char('"'));
        value.remove(QLatin1Char('\''));
        bool ok = false;
        const int size = value.toInt(&ok);
        return ok && size > 0 ? size : 12;
    }
    return 12;
}

} // namespace

Backend::Backend(QObject *parent) : QObject(parent) {
    m_session = SessionInfoDetector::detect();
    m_fcitxRunning = SessionInfoDetector::processRunning("fcitx5");
    m_quickshellRunning = SessionInfoDetector::processRunning("quickshell");
    m_daemonRunning = SessionInfoDetector::processRunning("omarchy-rime");

    connect(&m_text, &TextBuffer::changed, this, &Backend::stateChanged);

    QString error;
    if (!m_engine.initialize(&error)) {
        m_engineError = error;
    } else {
        QSettings settings;
        const QString schema = settings.value("schema").toString();
        if (!schema.isEmpty())
            m_engine.selectSchema(schema);
        m_statusEnabled = settings.value("publishStatus", settings.value("waybar", false)).toBool();
    }

    // The font of the Quickshell bar widget is a setting of this console:
    // the widget is a separate program and cannot read QSettings.
    QSettings settings;
    m_barFontFamily = settings.value("barFontFamily", "").toString();
    m_barFontSize = settings.value("barFontSize", 0).toInt();
    m_omarchyFontSize = readOmarchyFontSize();
    m_inlineMode = settings.value("inlineMode", "composition").toString();
    m_barCandidateWindow = settings.value("barCandidateWindow", "bar").toString();
    m_fontFamilies.clear();
    const QStringList families = QFontDatabase::families();
    for (const QString &family : families)
        m_fontFamilies.append(family);
    writeBarSettings();

    connect(&m_deployWatcher, &QFutureWatcher<void>::finished, this, [this] {
        m_deploying = false;
        if (m_engine.ready()) {
            QSettings settings;
            const QString schema = settings.value("schema").toString();
            if (!schema.isEmpty())
                m_engine.selectSchema(schema);
        }
        // The daemon has its own librime instance and keeps the deployed
        // configuration in memory, so the deployment above is invisible to
        // the global input method until it runs it too.
        notifyDaemon();
        refresh();
    });

    m_sessionTimer.setInterval(5000);
    connect(&m_sessionTimer, &QTimer::timeout, this, &Backend::refreshSession);
    m_sessionTimer.start();

    refresh();
}

Backend::~Backend() {
    if (m_deployWatcher.isRunning())
        m_deployWatcher.waitForFinished();
}

void Backend::refresh() {
    if (m_engine.ready()) {
        const RimeEngine::Snapshot snapshot = m_engine.snapshot();
        m_preedit = snapshot.preedit;
        m_caretPos = snapshot.caretPos;
        m_composing = snapshot.composing;
        m_asciiMode = snapshot.asciiMode;
        m_fullShape = snapshot.fullShape;
        m_simplified = snapshot.simplified;
        m_currentSchemaId = snapshot.schemaId;
        m_schemaName = snapshot.schemaName;
        m_highlighted = snapshot.highlighted;

        m_candidates.clear();
        QStringList candidateTexts;
        QStringList candidateLabels;
        for (const auto &candidate : snapshot.candidates) {
            QVariantMap item;
            item.insert("text", candidate.text);
            item.insert("comment", candidate.comment);
            item.insert("label", candidate.label);
            m_candidates.append(item);
            if (!candidate.text.isEmpty()) {
                candidateTexts.append(candidate.text);
                candidateLabels.append(candidate.label);
            }
        }
        m_pageSize = snapshot.pageSize;
        m_pageNo = snapshot.pageNo;
        m_isLastPage = snapshot.isLastPage;
        m_totalCandidates = snapshot.totalCandidates;

        // Rime normally reports the loaded schema in its status; fall back to
        // the schema list if an older build leaves it empty.
        if (m_schemaName.isEmpty()) {
            const auto schemas = m_engine.schemas();
            for (const auto &schema : schemas) {
                const auto map = schema.toMap();
                if (map.value("id").toString() == m_currentSchemaId) {
                    m_schemaName = map.value("name").toString();
                    break;
                }
            }
        }

        m_statusJson = Quickshell::makeState(true, m_asciiMode, m_preedit, candidateTexts,
                                             candidateLabels, m_highlighted, m_pageSize,
                                             m_pageNo, m_isLastPage, m_totalCandidates,
                                             m_schemaName);
        if (m_statusEnabled)
            publishStatus();
    } else {
        m_preedit.clear();
        m_caretPos = 0;
        m_composing = false;
        m_asciiMode = false;
        m_candidates.clear();
        m_highlighted = 0;
        m_pageSize = 0;
        m_pageNo = 0;
        m_isLastPage = false;
        m_totalCandidates = 0;
        m_currentSchemaId.clear();
        m_schemaName.clear();
        m_statusJson = Quickshell::makeState(false, false, {}, {}, {}, 0, 0, 0, false, 0, {});
    }
    emit stateChanged();
}

void Backend::pressKey(int qtKey, const QString &text, int modifiers) {
    if (m_deploying)
        return;

    const auto mods = Qt::KeyboardModifiers(modifiers);
    if (mods & (Qt::ControlModifier | Qt::AltModifier | Qt::MetaModifier))
        return;

    const Keymap::Key key = Keymap::fromQt(qtKey, text, mods);
    if (key.valid && m_engine.ready()) {
        const bool consumed = m_engine.processKey(key.keysym, key.mask);
        drainCommits();
        if (consumed) {
            refresh();
            return;
        }
    }

    // Keys Rime did not take are the window's own editing keys, so the pad
    // behaves like a plain text field outside composition.
    if (qtKey == Qt::Key_Backspace) {
        m_text.backspace();
        refresh();
        return;
    }
    if (qtKey == Qt::Key_Return || qtKey == Qt::Key_Enter) {
        m_text.insert(QStringLiteral("\n"));
        refresh();
        return;
    }
    if (qtKey == Qt::Key_Escape) {
        if (m_engine.ready())
            m_engine.clearComposition();
        refresh();
        return;
    }
    if (qtKey != Qt::Key_Tab && !text.isEmpty() && text.at(0).isPrint()) {
        m_text.insert(text.left(1));
        refresh();
    }
}

void Backend::drainCommits() {
    // A single key can flush more than one commit when a schema composes
    // punctuation or a phrase; take them all before refreshing.
    for (int i = 0; i < 8; ++i) {
        const QString commit = m_engine.takeCommit();
        if (commit.isEmpty())
            break;
        m_text.insert(commit);
    }
}

void Backend::selectCandidate(int index) {
    if (!m_engine.ready())
        return;
    m_engine.selectCandidate(index);
    drainCommits();
    refresh();
}

void Backend::previousPage() {
    if (m_engine.changePage(true))
        refresh();
}

void Backend::nextPage() {
    if (m_engine.changePage(false))
        refresh();
}

void Backend::setAsciiMode(bool ascii) {
    if (ascii == m_asciiMode)
        return;
    m_engine.setOption(QStringLiteral("ascii_mode"), ascii);
    refresh();
}

void Backend::selectSchema(const QString &id) {
    if (id.isEmpty() || !m_engine.ready())
        return;
    if (!m_engine.selectSchema(id))
        return;
    QSettings().setValue("schema", id);
    refresh();
}

void Backend::setStatusEnabled(bool enabled) {
    if (enabled == m_statusEnabled)
        return;
    m_statusEnabled = enabled;
    QSettings().setValue("publishStatus", enabled);
    if (enabled) {
        publishStatus();
    } else {
        QFile::remove(Quickshell::defaultPath());
    }
    emit stateChanged();
}

void Backend::publishStatus() {
    Quickshell::write(Quickshell::defaultPath(), m_statusJson);
}

void Backend::copyStatus() {
    QGuiApplication::clipboard()->setText(m_statusJson);
    emit copied();
}

void Backend::copyText() {
    QGuiApplication::clipboard()->setText(m_text.text());
    emit copied();
}

void Backend::openUserDataDir() {
    QDesktopServices::openUrl(QUrl::fromLocalFile(m_engine.userDataDir()));
}

void Backend::clearText() {
    m_text.clear();
}

void Backend::undo() {
    m_text.undo();
}

void Backend::redo() {
    m_text.redo();
}

void Backend::redeploy() {
    if (m_deploying || !m_engine.ready())
        return;
    m_deploying = true;
    emit stateChanged();
    m_deployWatcher.setFuture(QtConcurrent::run([this] { m_engine.deploy(); }));
}

// notifyDaemon asks the running omarchy-rime daemon to redeploy as well.
//
// The console and the daemon keep separate librime user directories (two
// processes cannot share a Rime userdb), so the console's directory is the
// configuration source: --from hands it to the daemon, which copies the
// configuration over before it runs the deployment in its own librime and
// recreates its session.  A missing daemon or an older build only means the
// request is ignored, the console still works on its own.
void Backend::notifyDaemon() {
    QString program = QStandardPaths::findExecutable(QStringLiteral("omarchy-rime"));
    if (program.isEmpty()) {
        // A user install keeps the daemon next to the console.
        const QString sibling = QCoreApplication::applicationDirPath()
                              + QStringLiteral("/omarchy-rime");
        if (QFileInfo::exists(sibling))
            program = sibling;
    }
    if (program.isEmpty())
        return;

    QStringList arguments{QStringLiteral("--redeploy")};
    const QString userDir = m_engine.userDataDir();
    if (!userDir.isEmpty())
        arguments << QStringLiteral("--from") << userDir;

    QProcess::startDetached(program, arguments);
}

void Backend::refreshSession() {
    const SessionInfo session = SessionInfoDetector::detect();
    const bool fcitx = SessionInfoDetector::processRunning("fcitx5");
    const bool quickshell = SessionInfoDetector::processRunning("quickshell");
    const bool daemon = SessionInfoDetector::processRunning("omarchy-rime");

    const bool changed = session.label() != m_session.label() || fcitx != m_fcitxRunning
                      || quickshell != m_quickshellRunning || daemon != m_daemonRunning;
    m_session = session;
    m_fcitxRunning = fcitx;
    m_quickshellRunning = quickshell;
    m_daemonRunning = daemon;
    if (changed)
        emit stateChanged();
}

void Backend::setBarFontFamily(const QString &family) {
    if (m_barFontFamily == family)
        return;
    m_barFontFamily = family;
    QSettings().setValue("barFontFamily", family);
    writeBarSettings();
    emit stateChanged();
}

void Backend::setBarFontSize(int size) {
    if (m_barFontSize == size)
        return;
    m_barFontSize = size;
    QSettings().setValue("barFontSize", size);
    writeBarSettings();
    emit stateChanged();
}

// The inline display mode controls what the focused text field shows while
// composing: off, the raw input code (composition) or the converted text
// preview.  The console persists the choice and asks the running daemon to
// switch right away; the daemon stores it in its own config file.
void Backend::setInlineMode(const QString &mode) {
    if (mode == m_inlineMode)
        return;
    setInlineModeValue(mode);
    emit stateChanged();
}

void Backend::setInlineModeValue(const QString &mode) {
    if (mode != QStringLiteral("off") && mode != QStringLiteral("composition")
        && mode != QStringLiteral("preview"))
        return;
    m_inlineMode = mode;
    QSettings().setValue("inlineMode", mode);

    // Ask the running daemon to switch immediately (it persists the mode in
    // its own config file and applies it to both backends).
    QString program = QStandardPaths::findExecutable(QStringLiteral("omarchy-rime"));
    if (program.isEmpty()) {
        const QString sibling = QCoreApplication::applicationDirPath()
                              + QStringLiteral("/omarchy-rime");
        if (QFileInfo::exists(sibling))
            program = sibling;
    }
    if (!program.isEmpty()) {
        QProcess::startDetached(program, {QStringLiteral("--set-inline"), mode});
    }
}

void Backend::resetBarFontFamily() {
    m_barFontFamily.clear();
    QSettings().remove("barFontFamily");
    writeBarSettings();
    emit stateChanged();
}

void Backend::resetBarFontSize() {
    // Unset the override so the bar follows Omarchy's system text size.
    m_barFontSize = 0;
    QSettings().remove("barFontSize");
    writeBarSettings();
    emit stateChanged();
}

// The candidate window mode controls where the bar widget shows the Rime
// candidates: in the bar itself (bar), in a fixed window at the bottom center
// of the screen (docked), in a fixed window at the top center (top), in a
// floating window that follows the cursor (floating), next to the text caret
// (caret, drawn by the daemon on the Wayland input-method popup surface or by
// the bar widget on X11), or nowhere at all (none).  The widget is a separate program, so the choice is persisted in
// bar.json for it to read.
void Backend::setBarCandidateWindow(const QString &mode) {
    if (mode != QStringLiteral("bar") && mode != QStringLiteral("docked")
        && mode != QStringLiteral("top") && mode != QStringLiteral("floating")
        && mode != QStringLiteral("caret") && mode != QStringLiteral("none"))
        return;
    if (mode == m_barCandidateWindow)
        return;
    m_barCandidateWindow = mode;
    QSettings().setValue("barCandidateWindow", mode);
    writeBarSettings();
    emit stateChanged();
}

// The bar widget is a separate program, it cannot read the console's
// QSettings.  The font settings are therefore written to a small JSON file
// that the widget watches.
QString Backend::barSettingsPath() const {
    return QDir(QStandardPaths::writableLocation(QStandardPaths::ConfigLocation))
        .filePath("omarchy-rime-go/bar.json");
}

void Backend::writeBarSettings() {
    const QString path = barSettingsPath();
    QDir().mkpath(QFileInfo(path).absolutePath());

    QJsonObject settings;
    if (!m_barFontFamily.isEmpty())
        settings.insert("fontFamily", m_barFontFamily);
    if (m_barFontSize > 0)
        settings.insert("fontSize", m_barFontSize);
    if (!m_barCandidateWindow.isEmpty() && m_barCandidateWindow != QStringLiteral("bar"))
        settings.insert("candidateWindow", m_barCandidateWindow);

    QFile file(path);
    if (!file.open(QIODevice::WriteOnly | QIODevice::Truncate)) {
        qWarning("Could not write the bar settings to %s: %s", qPrintable(path),
                 qPrintable(file.errorString()));
        return;
    }
    file.write(QJsonDocument(settings).toJson(QJsonDocument::Indented));
}
