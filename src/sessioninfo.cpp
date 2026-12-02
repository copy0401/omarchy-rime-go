#include "sessioninfo.h"

#include <QDir>
#include <QFile>
#include <QStringList>

QString SessionInfo::label() const {
    return desktop.isEmpty() ? backend : backend + " · " + desktop;
}

namespace SessionInfoDetector {

SessionInfo classify(const QString &waylandDisplay, const QString &display,
                     const QString &hyprlandSignature, const QString &desktopEnvironment) {
    SessionInfo info;
    if (!waylandDisplay.isEmpty()) {
        info.backend = "Wayland";
        info.desktop = !hyprlandSignature.isEmpty()
                     ? QStringLiteral("Hyprland")
                     : desktopEnvironment.section(':', 0, 0).trimmed();
    } else if (!display.isEmpty()) {
        info.backend = "X11";
        info.desktop = desktopEnvironment.section(':', 0, 0).trimmed();
    } else {
        info.backend = "Headless";
    }
    return info;
}

SessionInfo detect() {
    return classify(qEnvironmentVariable("WAYLAND_DISPLAY"), qEnvironmentVariable("DISPLAY"),
                    qEnvironmentVariable("HYPRLAND_INSTANCE_SIGNATURE"),
                    qEnvironmentVariable("XDG_CURRENT_DESKTOP"));
}

// Reads /proc instead of shelling out to pgrep, so the check is cheap enough
// to repeat while the window is open.
bool processRunning(const QString &comm) {
    const QDir proc("/proc");
    const auto entries = proc.entryList(QDir::Dirs | QDir::NoDotAndDotDot);
    for (const auto &entry : entries) {
        bool numeric = false;
        entry.toLongLong(&numeric);
        if (!numeric)
            continue;
        QFile status(proc.filePath(entry + "/comm"));
        if (status.open(QIODevice::ReadOnly) && QString::fromUtf8(status.readAll()).trimmed() == comm)
            return true;
    }
    return false;
}

}
