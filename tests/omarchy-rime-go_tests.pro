QT += core gui testlib
CONFIG += c++17 testcase
TARGET = omarchy-rime-go_tests
TEMPLATE = app

INCLUDEPATH += ../src

HEADERS += \
    ../src/keymap.h \
    ../src/sessioninfo.h \
    ../src/textbuffer.h \
    ../src/theme.h \
    ../src/translator.h \
    ../src/quickshell.h

SOURCES += \
    omarchy-rime-go_tests.cpp \
    ../src/keymap.cpp \
    ../src/sessioninfo.cpp \
    ../src/textbuffer.cpp \
    ../src/theme.cpp \
    ../src/translator.cpp \
    ../src/quickshell.cpp
