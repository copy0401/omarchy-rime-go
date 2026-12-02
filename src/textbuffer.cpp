#include "textbuffer.h"

TextBuffer::TextBuffer(QObject *parent) : QObject(parent) {}

void TextBuffer::checkpoint() {
    if (!m_undo.isEmpty() && m_undo.last() == m_text)
        return;
    m_undo.append(m_text);
    if (m_undo.size() > MaxHistory)
        m_undo.removeFirst();
    m_redo.clear();
}

void TextBuffer::insert(const QString &text) {
    if (text.isEmpty())
        return;
    checkpoint();
    m_text += text;
    emit changed();
}

void TextBuffer::backspace() {
    if (m_text.isEmpty())
        return;
    checkpoint();
    m_text.chop(1);
    emit changed();
}

void TextBuffer::clear() {
    if (m_text.isEmpty())
        return;
    checkpoint();
    m_text.clear();
    emit changed();
}

void TextBuffer::undo() {
    if (m_undo.isEmpty())
        return;
    m_redo.append(m_text);
    m_text = m_undo.takeLast();
    emit changed();
}

void TextBuffer::redo() {
    if (m_redo.isEmpty())
        return;
    m_undo.append(m_text);
    m_text = m_redo.takeLast();
    emit changed();
}
