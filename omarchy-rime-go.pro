QT += core gui qml quick quickcontrols2 concurrent

CONFIG += c++17 release
TARGET = omarchy-rime-go
TEMPLATE = app

HEADERS += \
    src/backend.h \
    src/keymap.h \
    src/rimeengine.h \
    src/sessioninfo.h \
    src/textbuffer.h \
    src/theme.h \
    src/translator.h \
    src/quickshell.h

SOURCES += \
    src/backend.cpp \
    src/keymap.cpp \
    src/main.cpp \
    src/rimeengine.cpp \
    src/sessioninfo.cpp \
    src/textbuffer.cpp \
    src/theme.cpp \
    src/translator.cpp \
    src/quickshell.cpp

RESOURCES += src/resources.qrc

# librime is the engine fcitx5-rime already ships; the console links it
# directly so composition, candidates and commits are the real thing.
CONFIG += link_pkgconfig
PKGCONFIG += rime
