#include <QDir>
#include <QFile>
#include <QJsonDocument>
#include <QJsonObject>
#include <QTemporaryDir>
#include <QtTest>

#include "keymap.h"
#include "sessioninfo.h"
#include "textbuffer.h"
#include "theme.h"
#include "translator.h"
#include "quickshell.h"

class OmarchyRimeGoTests : public QObject {
    Q_OBJECT

private slots:
    void keymapUsesX11Keysyms()
    {
        const auto letter = Keymap::fromQt(Qt::Key_A, "a", {});
        QVERIFY(letter.valid);
        QCOMPARE(letter.keysym, int('a'));
        QCOMPARE(letter.mask, 0);

        const auto space = Keymap::fromQt(Qt::Key_Space, " ", {});
        QVERIFY(space.valid);
        QCOMPARE(space.keysym, 0x20);

        const auto backspace = Keymap::fromQt(Qt::Key_Backspace, {}, {});
        QVERIFY(backspace.valid);
        QCOMPARE(backspace.keysym, 0xFF08);

        const auto left = Keymap::fromQt(Qt::Key_Left, {}, {});
        QVERIFY(left.valid);
        QCOMPARE(left.keysym, 0xFF51);

        const auto question = Keymap::fromQt(Qt::Key_Question, "?", Qt::ShiftModifier);
        QVERIFY(question.valid);
        QCOMPARE(question.keysym, int('?'));
    }

    void keymapKeepsShiftedLettersUppercase()
    {
        // The Wayland/X11 backends hand librime the shifted keysym ('A')
        // plus the Shift mask, and the console must match that behavior:
        // bopomofo's alternative_select_keys (A-J) only matches the
        // uppercase keysym, so lowercasing it would type the bopomofo
        // letter instead of picking the candidate.
        const auto shifted = Keymap::fromQt(Qt::Key_A, "A", Qt::ShiftModifier);
        QVERIFY(shifted.valid);
        QCOMPARE(shifted.keysym, int('A'));
        QVERIFY(shifted.mask & Keymap::ShiftMask);
    }

    void keymapLeavesShortcutsAlone()
    {
        QVERIFY(!Keymap::fromQt(Qt::Key_Q, "q", Qt::ControlModifier).valid);
        QVERIFY(!Keymap::fromQt(Qt::Key_Z, "z", Qt::ControlModifier | Qt::ShiftModifier).valid);
        QVERIFY(!Keymap::fromQt(Qt::Key_F1, {}, {}).valid);
    }

    void textBufferUndoRedo()
    {
        TextBuffer buffer;
        buffer.insert(QStringLiteral("你好"));
        buffer.insert(QStringLiteral("世界"));
        QCOMPARE(buffer.text(), QStringLiteral("你好世界"));
        QVERIFY(buffer.canUndo());

        buffer.undo();
        QCOMPARE(buffer.text(), QStringLiteral("你好"));
        buffer.undo();
        QCOMPARE(buffer.text(), QString());
        QVERIFY(!buffer.canUndo());
        QVERIFY(buffer.canRedo());

        buffer.redo();
        QCOMPARE(buffer.text(), QStringLiteral("你好"));
        buffer.redo();
        QCOMPARE(buffer.text(), QStringLiteral("你好世界"));
    }

    void textBufferBackspaceAndClear()
    {
        TextBuffer buffer;
        buffer.insert(QStringLiteral("abc"));
        buffer.backspace();
        QCOMPARE(buffer.text(), QStringLiteral("ab"));
        buffer.undo();
        QCOMPARE(buffer.text(), QStringLiteral("abc"));

        buffer.clear();
        QVERIFY(buffer.text().isEmpty());
        buffer.undo();
        QCOMPARE(buffer.text(), QStringLiteral("abc"));
    }

    void statusStateShape()
    {
        const QString json = Quickshell::makeState(true, false, QStringLiteral("ni hao"),
                                               {QStringLiteral("你好"), QStringLiteral("妳好")}, {}, 1,
                                               5, 0, false, 2, QStringLiteral("朙月拼音"));
        const QJsonObject state = QJsonDocument::fromJson(json.toUtf8()).object();
        QCOMPARE(state.value("text").toString(), QStringLiteral("中 ni hao"));
        QCOMPARE(state.value("alt").toString(), QStringLiteral("你好"));
        QCOMPARE(state.value("class").toString(), QStringLiteral("composing"));
        QCOMPARE(state.value("highlight").toInt(), 1);
        QVERIFY(state.value("tooltip").toString().contains(QStringLiteral("你好")));
        QVERIFY(state.value("tooltip").toString().contains(QStringLiteral("朙月拼音")));

        const auto ascii = QJsonDocument::fromJson(
            Quickshell::makeState(true, true, {}, {}, {}, 0, 0, 0, false, 0, QStringLiteral("朙月拼音")).toUtf8()).object();
        QCOMPARE(ascii.value("text").toString(), QStringLiteral("A"));
        QCOMPARE(ascii.value("class").toString(), QStringLiteral("ascii"));

        const auto idle = QJsonDocument::fromJson(
            Quickshell::makeState(true, false, {}, {}, {}, 0, 0, 0, false, 0, QStringLiteral("朙月拼音")).toUtf8()).object();
        QCOMPARE(idle.value("text").toString(), QStringLiteral("中"));
        QCOMPARE(idle.value("class").toString(), QStringLiteral("idle"));
        QCOMPARE(idle.value("alt").toString(), QStringLiteral("朙月拼音"));

        const auto error = QJsonDocument::fromJson(
            Quickshell::makeState(false, false, {}, {}, {}, 0, 0, 0, false, 0, {}).toUtf8()).object();
        QCOMPARE(error.value("class").toString(), QStringLiteral("error"));
    }

    void statusWriteIsValidJson()
    {
        QTemporaryDir dir;
        const QString path = dir.filePath("bar.json");
        const QString json = Quickshell::makeState(true, false, QStringLiteral("ni\"hao"),
                                               {QStringLiteral("你好")}, {}, 0, 0, 0, false, 1, QStringLiteral("朙月拼音"));
        QVERIFY(Quickshell::write(path, json));

        QFile file(path);
        QVERIFY(file.open(QIODevice::ReadOnly));
        const auto state = QJsonDocument::fromJson(file.readAll()).object();
        QCOMPARE(state.value("text").toString(), QStringLiteral("中 ni\"hao"));
    }

    void sessionClassify()
    {
        const auto wayland = SessionInfoDetector::classify(
            "wayland-1", ":0", "signature", "GNOME");
        QCOMPARE(wayland.backend, QStringLiteral("Wayland"));
        QCOMPARE(wayland.desktop, QStringLiteral("Hyprland"));
        QCOMPARE(wayland.label(), QStringLiteral("Wayland · Hyprland"));
        QVERIFY(wayland.isWayland());

        const auto x11 = SessionInfoDetector::classify("", ":0", "", "KDE");
        QCOMPARE(x11.label(), QStringLiteral("X11 · KDE"));

        const auto headless = SessionInfoDetector::classify("", "", "", "");
        QCOMPARE(headless.label(), QStringLiteral("Headless"));
    }

    void themeFallsBack()
    {
        QTemporaryDir dir;
        Theme theme(dir.path());
        QCOMPARE(theme.accent(), QString("#FFD60A"));
        QCOMPARE(theme.accentForeground(), QString("black"));
        QVERIFY(theme.dark());
        QCOMPARE(theme.radius(), 0);
    }

    void themeReadsAccentAndMode()
    {
        QTemporaryDir dir;
        QDir(dir.path()).mkpath("theme");
        QFile colors(dir.path() + "/theme/colors.toml");
        QVERIFY(colors.open(QIODevice::WriteOnly));
        colors.write("mode = \"light\"\n"
                     "accent = \"#112233\"\n"
                     "background = \"#ffffff\"\n"
                     "foreground = \"#111111\"\n"
                     "dark_background = \"#f6f8fa\"\n"
                     "darker_background = \"#d0d7de\"\n"
                     "muted = \"#656d76\"\n");
        colors.close();

        Theme theme(dir.path());
        QCOMPARE(theme.accent(), QString("#112233"));
        QCOMPARE(theme.accentForeground(), QString("white"));
        QVERIFY(!theme.dark());
        QCOMPARE(theme.background(), QString("#ffffff"));
        // Light themes paint the card plain white: the gray "dark_background"
        // step read as low contrast next to the black labels.
        QCOMPARE(theme.card(), QString("#ffffff"));
        QCOMPARE(theme.border(), QString("#d0d7de"));
        QCOMPARE(theme.muted(), QString("#656d76"));
    }

    void themeReadsDarkPalette()
    {
        QTemporaryDir dir;
        QDir(dir.path()).mkpath("theme");
        QFile colors(dir.path() + "/theme/colors.toml");
        QVERIFY(colors.open(QIODevice::WriteOnly));
        colors.write("mode = \"dark\"\n"
                     "accent = \"#2f81f7\"\n"
                     "background = \"#0d1117\"\n"
                     "foreground = \"#e6edf3\"\n"
                     "darker_background = \"#161b22\"\n"
                     "lighter_background = \"#21262d\"\n"
                     "muted = \"#848d97\"\n");
        colors.close();

        Theme theme(dir.path());
        QVERIFY(theme.dark());
        QCOMPARE(theme.card(), QString("#161b22"));
        QCOMPARE(theme.border(), QString("#21262d"));
        QCOMPARE(theme.input(), QString("#0d1117"));
    }

    void themeFollowsHyprlandRounding()
    {
        QTemporaryDir dir;
        const QString response = dir.filePath("response.json"), command = dir.filePath("hyprctl");
        auto writeFile = [](const QString &path, const QByteArray &data) {
            QFile file(path);
            return file.open(QIODevice::WriteOnly) && file.write(data) == data.size();
        };
        QVERIFY(writeFile(command, "#!/bin/sh\ncat '" + response.toUtf8() + "'\n"));
        QVERIFY(QFile::setPermissions(command, QFile::ReadOwner | QFile::WriteOwner | QFile::ExeOwner));
        QVERIFY(writeFile(response, "{\"int\":0}"));

        Theme theme(dir.path(), nullptr, command);
        QCOMPARE(theme.radius(), 0);
        QVERIFY(writeFile(response, "{\"int\":6}"));
        QTRY_COMPARE(theme.radius(), 6);
    }

    void translatorFallsBackToEnglish()
    {
        QTemporaryDir dir;
        Translator translator(dir.path() + "/language", dir.path());
        QCOMPARE(translator.language(), QString("en"));
        QVERIFY(translator.translate("Main", "Composition").isNull());
    }

    void translatorFollowsTheLanguageFile()
    {
        QTemporaryDir dir;
        write(dir.path() + "/language", "zh-TW\n");
        write(dir.path() + "/zh-TW.json", R"({"Composition": "組字", "Undo": "復原"})");

        Translator translator(dir.path() + "/language", dir.path());
        QCOMPARE(translator.language(), QString("zh-TW"));
        QCOMPARE(translator.translate("Main", "Composition"), QString("組字"));
        QVERIFY(translator.translate("Main", "Quit").isNull());
    }

    void translatorPicksPluralForms()
    {
        QTemporaryDir dir;
        write(dir.path() + "/language", "zh-TW\n");
        write(dir.path() + "/en.json", R"({"%n characters": {"one": "%n character", "other": "%n characters"}})");
        write(dir.path() + "/zh-TW.json", R"({"%n characters": {"other": "%n 個字"}})");

        Translator translator(dir.path() + "/language", dir.path());
        QCOMPARE(translator.translate("Main", "%n characters", nullptr, 0), QString("%n 個字"));
        QCOMPARE(translator.translate("Main", "%n characters", nullptr, 7), QString("%n 個字"));
        QCOMPARE(Translator::pluralCategory("zh-TW", 1), QString("other"));
        QCOMPARE(Translator::pluralCategory("ja", 1), QString("other"));
    }

private:
    static void write(const QString &path, const QByteArray &contents)
    {
        QFile file(path);
        QVERIFY(file.open(QIODevice::WriteOnly));
        file.write(contents);
    }
};

QTEST_MAIN(OmarchyRimeGoTests)
#include "omarchy-rime-go_tests.moc"
