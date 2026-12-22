#pragma once

#include <QFutureWatcher>
#include <QObject>
#include <QTimer>
#include <QVariantList>

#include "rimeengine.h"
#include "sessioninfo.h"
#include "textbuffer.h"
#include "quickshell.h"

// The window's one job: drive a live Rime session, expose its composition and
// menu to QML, and publish the same state for the Quickshell bar widget.
class Backend : public QObject {
    Q_OBJECT

    Q_PROPERTY(bool ready READ ready NOTIFY stateChanged)
    Q_PROPERTY(QString engineVersion READ engineVersion NOTIFY stateChanged)
    Q_PROPERTY(QString engineError READ engineError NOTIFY stateChanged)
    Q_PROPERTY(QString userDataDir READ userDataDir NOTIFY stateChanged)
    Q_PROPERTY(QVariantList schemas READ schemas NOTIFY stateChanged)
    Q_PROPERTY(QString currentSchemaId READ currentSchemaId NOTIFY stateChanged)
    Q_PROPERTY(QString schemaName READ schemaName NOTIFY stateChanged)
    Q_PROPERTY(QString preedit READ preedit NOTIFY stateChanged)
    Q_PROPERTY(int caretPos READ caretPos NOTIFY stateChanged)
    Q_PROPERTY(bool composing READ composing NOTIFY stateChanged)
    Q_PROPERTY(QVariantList candidates READ candidates NOTIFY stateChanged)
    Q_PROPERTY(int highlightedCandidate READ highlightedCandidate NOTIFY stateChanged)
    Q_PROPERTY(bool asciiMode READ asciiMode NOTIFY stateChanged)
    Q_PROPERTY(bool fullShape READ fullShape NOTIFY stateChanged)
    Q_PROPERTY(bool simplified READ simplified NOTIFY stateChanged)
    Q_PROPERTY(QString committedText READ committedText NOTIFY stateChanged)
    Q_PROPERTY(bool canUndo READ canUndo NOTIFY stateChanged)
    Q_PROPERTY(bool canRedo READ canRedo NOTIFY stateChanged)
    Q_PROPERTY(bool statusEnabled READ statusEnabled NOTIFY stateChanged)
    Q_PROPERTY(QString statusJson READ statusJson NOTIFY stateChanged)
    Q_PROPERTY(QString statusPath READ statusPath NOTIFY stateChanged)
    Q_PROPERTY(bool quickshellRunning READ quickshellRunning NOTIFY stateChanged)
    Q_PROPERTY(QString sessionLabel READ sessionLabel NOTIFY stateChanged)
    Q_PROPERTY(QString sessionBackend READ sessionBackend NOTIFY stateChanged)
    Q_PROPERTY(QString desktopName READ desktopName NOTIFY stateChanged)
    Q_PROPERTY(bool fcitxRunning READ fcitxRunning NOTIFY stateChanged)
    Q_PROPERTY(bool daemonRunning READ daemonRunning NOTIFY stateChanged)
    Q_PROPERTY(bool deploying READ deploying NOTIFY stateChanged)
    Q_PROPERTY(QString barFontFamily READ barFontFamily NOTIFY stateChanged)
    Q_PROPERTY(QString inlineMode READ inlineMode WRITE setInlineMode NOTIFY stateChanged)
    Q_PROPERTY(int barFontSize READ barFontSize NOTIFY stateChanged)
    Q_PROPERTY(int omarchyFontSize READ omarchyFontSize NOTIFY stateChanged)
    Q_PROPERTY(QString barCandidateWindow READ barCandidateWindow NOTIFY stateChanged)
    Q_PROPERTY(QVariantList fontFamilies READ fontFamilies NOTIFY stateChanged)
    Q_PROPERTY(QString barSettingsPath READ barSettingsPath NOTIFY stateChanged)

public:
    explicit Backend(QObject *parent = nullptr);
    ~Backend() override;

    bool ready() const { return m_engine.ready(); }
    QString engineVersion() const { return m_engine.version(); }
    QString engineError() const { return m_engineError; }
    QString userDataDir() const { return m_engine.userDataDir(); }
    QVariantList schemas() const { return m_engine.schemas(); }
    QString currentSchemaId() const { return m_currentSchemaId; }
    QString schemaName() const { return m_schemaName; }
    QString preedit() const { return m_preedit; }
    int caretPos() const { return m_caretPos; }
    bool composing() const { return m_composing; }
    QVariantList candidates() const { return m_candidates; }
    int highlightedCandidate() const { return m_highlighted; }
    bool asciiMode() const { return m_asciiMode; }
    bool fullShape() const { return m_fullShape; }
    bool simplified() const { return m_simplified; }
    QString committedText() const { return m_text.text(); }
    bool canUndo() const { return m_text.canUndo(); }
    bool canRedo() const { return m_text.canRedo(); }
    bool statusEnabled() const { return m_statusEnabled; }
    QString statusJson() const { return m_statusJson; }
    QString statusPath() const { return Quickshell::defaultPath(); }
    bool quickshellRunning() const { return m_quickshellRunning; }
    QString sessionLabel() const { return m_session.label(); }
    QString sessionBackend() const { return m_session.backend; }
    QString desktopName() const { return m_session.desktop; }
    bool fcitxRunning() const { return m_fcitxRunning; }
    bool daemonRunning() const { return m_daemonRunning; }
    bool deploying() const { return m_deploying; }
    QString barFontFamily() const { return m_barFontFamily; }
    QString inlineMode() const { return m_inlineMode; }
    int barFontSize() const { return m_barFontSize; }
    int omarchyFontSize() const { return m_omarchyFontSize; }
    QString barCandidateWindow() const { return m_barCandidateWindow; }
    QVariantList fontFamilies() const { return m_fontFamilies; }
    QString barSettingsPath() const;

    Q_INVOKABLE void pressKey(int qtKey, const QString &text, int modifiers);
    Q_INVOKABLE void selectCandidate(int index);
    Q_INVOKABLE void previousPage();
    Q_INVOKABLE void nextPage();
    Q_INVOKABLE void setAsciiMode(bool ascii);
    Q_INVOKABLE void selectSchema(const QString &id);
    Q_INVOKABLE void setStatusEnabled(bool enabled);
    Q_INVOKABLE void copyStatus();
    Q_INVOKABLE void copyText();
    Q_INVOKABLE void openUserDataDir();
    Q_INVOKABLE void clearText();
    Q_INVOKABLE void undo();
    Q_INVOKABLE void redo();
    Q_INVOKABLE void redeploy();
    Q_INVOKABLE void refreshSession();
    Q_INVOKABLE void setBarFontFamily(const QString &family);
    Q_INVOKABLE void setBarFontSize(int size);
    Q_INVOKABLE void setInlineMode(const QString &mode);
    Q_INVOKABLE void setBarCandidateWindow(const QString &mode);
    Q_INVOKABLE void resetBarFontFamily();
    Q_INVOKABLE void resetBarFontSize();

signals:
    void stateChanged();
    void copied();

private:
    void refresh();
    void drainCommits();
    void publishStatus();
    void refreshSessionState();
    void notifyDaemon();
    void writeBarSettings();
    void setInlineModeValue(const QString &mode);

    RimeEngine m_engine;
    TextBuffer m_text;
    QString m_engineError;
    QString m_preedit;
    int m_caretPos = 0;
    bool m_composing = false;
    QVariantList m_candidates;
    int m_highlighted = 0;
    int m_pageSize = 0;
    int m_pageNo = 0;
    bool m_isLastPage = false;
    int m_totalCandidates = 0;
    bool m_asciiMode = false;
    bool m_fullShape = false;
    bool m_simplified = false;
    QString m_barFontFamily;
    QString m_inlineMode;
    QString m_barCandidateWindow;
    int m_barFontSize = 0;
    int m_omarchyFontSize = 12;
    QVariantList m_fontFamilies;
    QString m_currentSchemaId;
    QString m_schemaName;
    bool m_statusEnabled = false;
    QString m_statusJson;
    bool m_quickshellRunning = false;
    SessionInfo m_session;
    bool m_fcitxRunning = false;
    bool m_daemonRunning = false;
    bool m_deploying = false;
    QFutureWatcher<void> m_deployWatcher;
    QTimer m_sessionTimer;
};
