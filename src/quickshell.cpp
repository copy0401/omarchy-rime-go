#include "quickshell.h"

#include <QCoreApplication>
#include <QJsonArray>
#include <QJsonDocument>
#include <QJsonObject>
#include <QSaveFile>

namespace Quickshell {

namespace {

QString translated(const char *text) {
    return QCoreApplication::translate("Quickshell", text);
}

}

QString defaultPath() {
    return QStringLiteral("/dev/shm/omarchy-rime-go-bar.json");
}

QString makeState(bool ready, bool asciiMode, const QString &preedit,
                  const QStringList &candidates, int highlighted,
                  const QString &schemaName) {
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

    // The widget draws the composition itself instead of parsing the tooltip.
    if (!preedit.isEmpty())
        state.insert(QStringLiteral("preedit"), preedit);
    if (!candidates.isEmpty()) {
        QJsonArray list;
        for (const auto &candidate : candidates)
            list.append(candidate);
        state.insert(QStringLiteral("candidates"), list);
        // The candidate space would commit; the widget marks it in the bar.
        state.insert(QStringLiteral("highlight"),
                     highlighted >= 0 && highlighted < candidates.size()
                         ? highlighted : 0);
    }
    if (!schemaName.isEmpty())
        state.insert(QStringLiteral("schema"), schemaName);
    if (asciiMode)
        state.insert(QStringLiteral("ascii"), true);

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

}
