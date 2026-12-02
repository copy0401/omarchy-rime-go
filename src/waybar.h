#pragma once

#include <QString>
#include <QStringList>

// The JSON contract the future omarchy-rime daemon publishes to Waybar, built
// here from the console's live engine state so the format can be tried before
// the daemon exists.
namespace Waybar {

QString defaultPath();
QString makeState(bool ready, bool asciiMode, const QString &preedit,
                  const QStringList &candidates, const QString &schemaName);
bool write(const QString &path, const QString &json, QString *error = nullptr);
bool notifyWaybar();

}
