#pragma once

#include <QObject>
#include <QStringList>

// The committed-text pad. It only appends and deletes from the end, which is
// all an input-method composition pad needs; each change is a checkpoint for
// undo and redo.
class TextBuffer : public QObject {
    Q_OBJECT
    Q_PROPERTY(QString text READ text NOTIFY changed)
    Q_PROPERTY(bool canUndo READ canUndo NOTIFY changed)
    Q_PROPERTY(bool canRedo READ canRedo NOTIFY changed)

public:
    explicit TextBuffer(QObject *parent = nullptr);

    QString text() const { return m_text; }
    bool canUndo() const { return !m_undo.isEmpty(); }
    bool canRedo() const { return !m_redo.isEmpty(); }

    void insert(const QString &text);
    void backspace();
    void clear();
    void undo();
    void redo();

signals:
    void changed();

private:
    void checkpoint();

    static constexpr int MaxHistory = 100;
    QString m_text;
    QStringList m_undo;
    QStringList m_redo;
};
