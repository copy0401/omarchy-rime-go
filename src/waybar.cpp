#include "waybar.h"

#include <QCoreApplication>
#include <QDir>
#include <QFile>
#include <QJsonDocument>
#include <QJsonObject>
#include <QSaveFile>

#include <csignal>
#include <unistd.h>

namespace Waybar {

namespace {

QString translated(const char *text) {
    return QCoreApplication::translate("Waybar", text);
}

}

QString defaultPath() {
    return QStringLiteral("/dev/shm/omarchy-rime-go-bar.json");
}

QString makeState(bool ready, bool asciiMode, const QString &preedit,
                  const QStringList &candidates, const QString &schemaName) {
    QJsonObject state;
    QString text;
    if (!ready)
        text = QStringLiteral("…");
    else if (asciiMode)
        text = QStringLiteral("A");
    else if (preedit.isEmpty())
        text = QStringLiteral("中");
    else
        text = QStringLiteral("中 ") + preedit;

    QString tooltip;
    if (!ready)
        tooltip = translated("Rime engine is not ready");
    else if (candidates.isEmpty())
        tooltip = translated("Idle");
    else
        tooltip = translated("Candidates: %1").arg(candidates.join(QStringLiteral("  ")));
    if (!schemaName.isEmpty())
        tooltip += QStringLiteral("\n") + translated("Schema: %1").arg(schemaName);

    state.insert(QStringLiteral("text"), text);
    state.insert(QStringLiteral("alt"), candidates.isEmpty() ? schemaName : candidates.first());
    state.insert(QStringLiteral("tooltip"), tooltip);
    state.insert(QStringLiteral("class"), !ready ? QStringLiteral("error")
                     : asciiMode ? QStringLiteral("ascii")
                     : preedit.isEmpty() ? QStringLiteral("idle")
                     : QStringLiteral("composing"));
    return QString::fromUtf8(QJsonDocument(state).toJson(QJsonDocument::Indented));
}

bool write(const QString &path, const QString &json, QString *error) {
    QSaveFile file(path);
    if (!file.open(QIODevice::WriteOnly)) {
        if (error)
            *error = file.errorString();
        return false;
    }
    file.write(json.toUtf8());
    if (!file.commit()) {
        if (error)
            *error = file.errorString();
        return false;
    }
    return true;
}

// Waybar's custom modules listen for a real-time signal and re-read the file;
// send it only when the bar is actually running.
bool notifyWaybar() {
    const QDir proc("/proc");
    const auto entries = proc.entryList(QDir::Dirs | QDir::NoDotAndDotDot);
    for (const auto &entry : entries) {
        bool numeric = false;
        entry.toLongLong(&numeric);
        if (!numeric)
            continue;
        QFile comm(proc.filePath(entry + "/comm"));
        if (comm.open(QIODevice::ReadOnly)
            && QString::fromUtf8(comm.readAll()).trimmed() == QLatin1String("waybar")) {
            ::kill(static_cast<pid_t>(entry.toLongLong()), SIGRTMIN + 8);
            return true;
        }
    }
    return false;
}

}
