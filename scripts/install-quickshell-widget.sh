#!/bin/sh
# Install the Quickshell bar widget into the user's shell plugins.
#
# Omarchy discovers third-party shell plugins under ~/.config/omarchy/plugins,
# so the packaged copy is staged and then enabled in the running shell.
set -eu

ROOT="$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)"

# The script runs from the repository, from a user install (~/.local) or from
# a package (/usr).  Try the staging locations in that order.
for candidate in \
    "$ROOT/configs/quickshell/org.omarchy.rime" \
    "$ROOT/share/omarchy-rime-go/quickshell/org.omarchy.rime" \
    "/usr/share/omarchy-rime-go/quickshell/org.omarchy.rime"; do
    if [ -d "$candidate" ]; then
        SOURCE="$candidate"
        break
    fi
done

if [ -z "${SOURCE:-}" ] || [ ! -d "$SOURCE" ]; then
    echo "Quickshell widget not found; reinstall omarchy-rime-go." >&2
    exit 1
fi

DEST="${XDG_CONFIG_HOME:-$HOME/.config}/omarchy/plugins/org.omarchy.rime"
mkdir -p "$(dirname "$DEST")"
rm -rf "$DEST"
cp -r "$SOURCE" "$DEST"

# The shell scans on demand; enable also inserts the widget into the bar.
enabled=""
if command -v omarchy-shell >/dev/null 2>&1; then
    omarchy-shell shell rescanPlugins >/dev/null 2>&1 || true
    # The shell scans asynchronously, so retry briefly before giving up.
    attempt=0
    while [ "$attempt" -lt 5 ]; do
        if omarchy plugin enable org.omarchy.rime >/dev/null 2>&1; then
            enabled=1
            break
        fi
        attempt=$((attempt + 1))
        sleep 0.5
    done
fi

if [ -n "$enabled" ]; then
    echo "Enabled the Quickshell Rime widget on the bar."
elif command -v omarchy-shell >/dev/null 2>&1; then
    echo "Installed the widget; enable it with: omarchy plugin enable org.omarchy.rime"
else
    echo "Installed the widget; it appears once the Omarchy shell starts."
fi

echo "Widget: $DEST"
