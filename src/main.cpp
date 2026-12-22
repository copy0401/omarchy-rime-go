// omarchy-rime-go — a Rime input console for the Omarchy desktop.

#include <QByteArray>
#include <QGuiApplication>
#include <QIcon>
#include <QQmlApplicationEngine>
#include <QQmlContext>
#include <QQuickStyle>
#include <QUrl>

#include "backend.h"
#include "theme.h"
#include "translator.h"

int main(int argc, char *argv[]) {
    // On Wayland the console must use Qt's Wayland text-input protocol so the
    // compositor's input method (omarchy-rime) can compose Chinese in the test
    // field.  A stale QT_IM_MODULE=fcitx left in the session environment makes
    // Qt load the fcitx D-Bus input-context plugin instead, which talks to a
    // fcitx5 frontend the omarchy-rime daemon does not implement.  Wayland
    // clients don't need that variable: text-input-v3 reaches whichever input
    // method owns the seat.
    if (!qEnvironmentVariableIsEmpty("WAYLAND_DISPLAY"))
        qunsetenv("QT_IM_MODULE");

    QGuiApplication app(argc, argv);
    app.setApplicationName("omarchy-rime-go");
    app.setApplicationDisplayName("Rime Input Console");
    app.setApplicationVersion("0.3.1");
    app.setOrganizationName("omarchy-rime-go");

    // Matches the window to omarchy-rime-go.desktop, so the compositor
    // (Wayland app_id) and the launcher pick up the installed icon.
    app.setDesktopFileName("omarchy-rime-go");
    app.setWindowIcon(QIcon::fromTheme("omarchy-rime-go"));

    QQuickStyle::setStyle("Material");

    // Installed before anything is translated, and every qsTr() binding is
    // re-evaluated when the Omarchy language changes.
    Translator translator;
    app.installTranslator(&translator);

    Theme theme;
    Backend backend;

    QQmlApplicationEngine engine;
    QObject::connect(&translator, &Translator::changed, &engine, &QQmlEngine::retranslate);
    engine.rootContext()->setContextProperty("translator", &translator);
    engine.rootContext()->setContextProperty("theme", &theme);
    engine.rootContext()->setContextProperty("backend", &backend);
    engine.load(QUrl("qrc:/Main.qml"));
    if (engine.rootObjects().isEmpty())
        return 1;

    return app.exec();
}
