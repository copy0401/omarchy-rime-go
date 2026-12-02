#pragma once

#include <QFileSystemWatcher>
#include <QObject>
#include <QProcess>
#include <QTimer>

// Follows Omarchy's active theme, live: accent, light/dark mode, the palette
// the window paints with, and Hyprland's effective window rounding.
class Theme : public QObject {
    Q_OBJECT
    Q_PROPERTY(QString accent READ accent NOTIFY changed)
    Q_PROPERTY(QString accentForeground READ accentForeground NOTIFY changed)
    Q_PROPERTY(int radius READ radius NOTIFY changed)
    Q_PROPERTY(bool dark READ dark NOTIFY changed)
    Q_PROPERTY(QString background READ background NOTIFY changed)
    Q_PROPERTY(QString foreground READ foreground NOTIFY changed)
    Q_PROPERTY(QString card READ card NOTIFY changed)
    Q_PROPERTY(QString input READ input NOTIFY changed)
    Q_PROPERTY(QString border READ border NOTIFY changed)
    Q_PROPERTY(QString muted READ muted NOTIFY changed)

public:
    explicit Theme(const QString &currentDirectory = {}, QObject *parent = nullptr, const QString &hyprctl = {});
    ~Theme() override;

    QString accent() const { return m_accent; }
    QString accentForeground() const;
    int radius() const { return m_radius; }
    bool dark() const { return m_dark; }
    QString background() const { return m_background; }
    QString foreground() const { return m_foreground; }
    QString card() const { return m_card; }
    QString input() const { return m_input; }
    QString border() const { return m_border; }
    QString muted() const { return m_muted; }

    static QString readAccent(const QString &path);
    static QString readValue(const QString &path, const QString &key);

signals:
    void changed();

private:
    void reload();
    void refreshRounding();

    QString m_directory;
    QString m_accent = "#FFD60A";
    bool m_dark = true;
    QString m_background = "#0e0e10";
    QString m_foreground = "#f2f2f4";
    QString m_card = "#17171a";
    QString m_input = "#202024";
    QString m_border = "#2a2a2f";
    QString m_muted = "#8a8a92";
    QFileSystemWatcher m_watcher;
    QTimer m_debounce;
    QString m_hyprctl;
    int m_radius = 0;
    QProcess m_roundingProcess;
    QTimer m_roundingPoll, m_roundingTimeout;
};
