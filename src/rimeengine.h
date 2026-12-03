#pragma once

#include <QString>
#include <QVariantList>

#include <rime_api.h>

// librime's C header defines a global `Bool` macro that collides with Qt's
// QJsonValue::Bool enum. Nothing here uses the macro form.
#ifdef Bool
#undef Bool
#endif

// A thin, single-threaded wrapper around one librime session. Everything the
// window needs (preedit, menu, status, commit) comes from here; the daemon
// planned in README.md will use the same calls behind its wayland/x11 front.
class RimeEngine {
public:
    struct Candidate {
        QString text;
        QString comment;
        QString label;
    };

    struct Snapshot {
        QString preedit;
        int caretPos = 0;
        QList<Candidate> candidates;
        int highlighted = 0;
        QStringList selectLabels;
        int pageSize = 0;
        int pageNo = 0;
        bool isLastPage = false;
        int totalCandidates = 0;
        bool composing = false;
        bool asciiMode = false;
        bool fullShape = false;
        bool simplified = false;
        QString schemaId;
        QString schemaName;
    };

    RimeEngine();
    ~RimeEngine();

    bool initialize(QString *error = nullptr);
    void finalize();

    bool ready() const { return m_initialized && m_session != 0; }
    QString version() const { return m_version; }
    QString userDataDir() const { return m_userDir; }
    QString sharedDataDir() const { return m_sharedDir; }

    QVariantList schemas() const { return m_schemas; }
    bool reloadSchemas();
    bool selectSchema(const QString &id);

    Snapshot snapshot() const;
    bool processKey(int keysym, int mask);
    QString takeCommit();
    void clearComposition();
    bool selectCandidate(int index);
    bool changePage(bool backward);

    // The number of candidates of the whole menu, across all pages.
    int totalCandidates(const RimeContext &context, const QString &preedit) const;

    void setOption(const QString &name, bool value);
    bool option(const QString &name) const;

    // Call only from a worker thread: it starts and joins librime's
    // maintenance thread, which rebuilds the user dictionary.
    bool deploy();

private:
    RimeApi *m_api = nullptr;
    RimeSessionId m_session = 0;
    bool m_initialized = false;
    QString m_version;
    QString m_userDir;
    QString m_sharedDir;
    QVariantList m_schemas;

    // The number of candidates of the whole menu, across all pages.  Rime's
    // menu.num_candidates only holds the current page, so the full list has
    // to be walked; the result is cached until the composition changes.
    mutable int m_totalCandidates = 0;
    mutable QString m_totalForPreedit;
};
