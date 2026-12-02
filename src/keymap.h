#pragma once

#include <QString>
#include <Qt>

// Maps Qt key events to the X11 keysyms and modifier mask that librime
// expects. Rime's input is the same as XIM's: a keysym plus Shift/Lock/
// Control/Alt/Super bits.
namespace Keymap {

constexpr int ShiftMask = 1 << 0;
constexpr int LockMask = 1 << 1;
constexpr int ControlMask = 1 << 2;
constexpr int AltMask = 1 << 3;
constexpr int SuperMask = 1 << 6;

struct Key {
    int keysym = 0;
    int mask = 0;
    bool valid = false;
};

Key fromQt(int qtKey, const QString &text, Qt::KeyboardModifiers modifiers);

}
