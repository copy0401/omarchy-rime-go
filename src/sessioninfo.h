#pragma once

#include <QString>

// What the desktop is running, so the console can say which input path a
// future daemon has to take instead of guessing.
struct SessionInfo {
    QString backend;  // Wayland, X11, or Headless
    QString desktop;  // Hyprland, GNOME, ...

    QString label() const;
    bool isWayland() const { return backend == "Wayland"; }
};

namespace SessionInfoDetector {

SessionInfo classify(const QString &waylandDisplay, const QString &display,
                     const QString &hyprlandSignature, const QString &desktop);
SessionInfo detect();
bool processRunning(const QString &comm);

}
