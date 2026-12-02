#include "backend.h"

#include <QClipboard>
#include <QDesktopServices>
#include <QFile>
#include <QGuiApplication>
#include <QSettings>
#include <QStringList>
#include <QUrl>
#include <QtConcurrent>

#include "keymap.h"

Backend::Backend(QObject *parent) : QObject(parent) {
    m_session = SessionInfoDetector::detect();
    m_fcitxRunning = SessionInfoDetector::processRunning("fcitx5");
    m_waybarRunning = SessionInfoDetector::processRunning("waybar");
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
        m_waybarEnabled = settings.value("waybar", false).toBool();
    }

    connect(&m_deployWatcher, &QFutureWatcher<void>::finished, this, [this] {
        m_deploying = false;
        if (m_engine.ready()) {
            QSettings settings;
            const QString schema = settings.value("schema").toString();
            if (!schema.isEmpty())
                m_engine.selectSchema(schema);
        }
        refresh();
    });

    // Waybar is cheap to update, but not on every keystroke; coalesce the
    // signal while still writing the state file as it changes.
    m_waybarNotify.setSingleShot(true);
    m_waybarNotify.setInterval(120);
    connect(&m_waybarNotify, &QTimer::timeout, this, [] { Waybar::notifyWaybar(); });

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
        for (const auto &candidate : snapshot.candidates) {
            QVariantMap item;
            item.insert("text", candidate.text);
            item.insert("comment", candidate.comment);
            item.insert("label", candidate.label);
            m_candidates.append(item);
            if (!candidate.text.isEmpty())
                candidateTexts.append(candidate.text);
        }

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

        m_waybarJson = Waybar::makeState(true, m_asciiMode, m_preedit, candidateTexts, m_schemaName);
        if (m_waybarEnabled)
            publishWaybar();
    } else {
        m_preedit.clear();
        m_caretPos = 0;
        m_composing = false;
        m_asciiMode = false;
        m_candidates.clear();
        m_highlighted = 0;
        m_currentSchemaId.clear();
        m_schemaName.clear();
        m_waybarJson = Waybar::makeState(false, false, {}, {}, {});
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

void Backend::setWaybarEnabled(bool enabled) {
    if (enabled == m_waybarEnabled)
        return;
    m_waybarEnabled = enabled;
    QSettings().setValue("waybar", enabled);
    if (enabled) {
        publishWaybar();
    } else {
        QFile::remove(Waybar::defaultPath());
        if (m_waybarRunning)
            Waybar::notifyWaybar();
    }
    emit stateChanged();
}

void Backend::publishWaybar() {
    Waybar::write(Waybar::defaultPath(), m_waybarJson);
    if (m_waybarRunning)
        m_waybarNotify.start();
}

void Backend::copyWaybar() {
    QGuiApplication::clipboard()->setText(m_waybarJson);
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

void Backend::refreshSession() {
    const SessionInfo session = SessionInfoDetector::detect();
    const bool fcitx = SessionInfoDetector::processRunning("fcitx5");
    const bool waybar = SessionInfoDetector::processRunning("waybar");
    const bool daemon = SessionInfoDetector::processRunning("omarchy-rime");

    const bool changed = session.label() != m_session.label() || fcitx != m_fcitxRunning
                      || waybar != m_waybarRunning || daemon != m_daemonRunning;
    m_session = session;
    m_fcitxRunning = fcitx;
    m_waybarRunning = waybar;
    m_daemonRunning = daemon;
    if (changed)
        emit stateChanged();
}
