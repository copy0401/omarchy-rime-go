#pragma once

#include <QString>
#include <QStringList>

// The JSON status contract the omarchy-rime daemon publishes for the
// Quickshell bar widget, built here from the console's live engine state so
// the same document can be inspected while composing.
namespace Quickshell {

QString defaultPath();
QString makeState(bool ready, bool asciiMode, const QString &preedit,
                  const QStringList &candidates, const QStringList &selectLabels,
                  int highlighted, int pageSize, int pageNo, bool isLastPage,
                  int totalCandidates, const QString &schemaName);
bool write(const QString &path, const QString &json, QString *error = nullptr);

}
