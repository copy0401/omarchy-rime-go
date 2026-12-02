#include "keymap.h"

#include <QChar>

namespace Keymap {

namespace {

// X11 keysyms for keys that have no printable character of their own.
int specialKeysym(int qtKey) {
    switch (qtKey) {
    case Qt::Key_Backspace: return 0xFF08;
    case Qt::Key_Tab:
    case Qt::Key_Backtab: return 0xFF09;
    case Qt::Key_Return:
    case Qt::Key_Enter: return 0xFF0D;
    case Qt::Key_Escape: return 0xFF1B;
    case Qt::Key_Delete: return 0xFFFF;
    case Qt::Key_Home: return 0xFF50;
    case Qt::Key_Left: return 0xFF51;
    case Qt::Key_Up: return 0xFF52;
    case Qt::Key_Right: return 0xFF53;
    case Qt::Key_Down: return 0xFF54;
    case Qt::Key_PageUp: return 0xFF55;
    case Qt::Key_PageDown: return 0xFF56;
    case Qt::Key_End: return 0xFF57;
    case Qt::Key_Insert: return 0xFF63;
    case Qt::Key_CapsLock: return 0xFFE5;
    default: return 0;
    }
}

}

Key fromQt(int qtKey, const QString &text, Qt::KeyboardModifiers modifiers) {
    Key key;
    if (modifiers & Qt::ShiftModifier) key.mask |= ShiftMask;
    if (modifiers & Qt::ControlModifier) key.mask |= ControlMask;
    if (modifiers & Qt::AltModifier) key.mask |= AltMask;
    if (modifiers & Qt::MetaModifier) key.mask |= SuperMask;

    // Ctrl/Alt/Super combinations belong to the window (or the desktop), not
    // to the composition, so they never become text.
    if (key.mask & (ControlMask | AltMask | SuperMask))
        return key;

    if (const int keysym = specialKeysym(qtKey)) {
        key.keysym = keysym;
        key.valid = true;
        return key;
    }

    if (qtKey == Qt::Key_Space) {
        key.keysym = 0x20;
        key.valid = true;
        return key;
    }

    if (text.isEmpty())
        return key;

    const QChar first = text.at(0);
    if (first.isNull() || !first.isPrint())
        return key;

    // Shift+A reaches librime as lowercase 'a' with Shift, which is how Rime
    // matches pinyin and still sees the shifted state. Passing 'A' makes it
    // treat the letters as raw Latin input.
    if (first >= QLatin1Char('A') && first <= QLatin1Char('Z')) {
        key.keysym = first.toLower().unicode();
        key.mask |= ShiftMask;
        key.valid = true;
        return key;
    }

    key.keysym = first.unicode();
    key.valid = true;
    return key;
}

}
