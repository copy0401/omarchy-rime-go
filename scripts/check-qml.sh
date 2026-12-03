#!/bin/sh
# Catch QML files that cannot be loaded at all.
#
# qmllint also reports many style warnings (unqualified context properties and
# similar), so this check deliberately fails only on syntax errors.  A QML file
# with one of those errors still produces a successfully linked binary, but the
# console exits immediately because QQmlApplicationEngine has no root object.
set -eu

ROOT="$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)"

QMLLINT=""
for candidate in qmllint /usr/lib/qt6/bin/qmllint /usr/lib/qt/bin/qmllint; do
    if command -v "$candidate" >/dev/null 2>&1; then
        QMLLINT="$candidate"
        break
    fi
done

if [ -z "$QMLLINT" ]; then
    echo "check-qml: qmllint not found, skipped" >&2
    exit 0
fi

status=0
for file in "$ROOT"/src/*.qml; do
    output="$("$QMLLINT" "$file" 2>&1)" || true
    if printf '%s\n' "$output" | grep -q 'Syntax error'; then
        printf '%s\n' "$output" >&2
        status=1
    fi
done

if [ "$status" -ne 0 ]; then
    echo "check-qml: QML syntax errors found" >&2
fi
exit "$status"
