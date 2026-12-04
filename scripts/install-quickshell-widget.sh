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
    "$ROOT/configs/quickshell/copy0401.rime-go" \
    "$ROOT/share/omarchy-rime-go/quickshell/copy0401.rime-go" \
    "/usr/share/omarchy-rime-go/quickshell/copy0401.rime-go"; do
    if [ -d "$candidate" ]; then
        SOURCE="$candidate"
        break
    fi
done

if [ -z "${SOURCE:-}" ] || [ ! -d "$SOURCE" ]; then
    echo "Quickshell widget not found; reinstall omarchy-rime-go." >&2
    exit 1
fi

PLUGDIR="${XDG_CONFIG_HOME:-$HOME/.config}/omarchy/plugins"

# Quickshell keeps a plugin component keyed by its file URL, and the Qt build
# Omarchy ships has no Qt.clearComponentCache(), so overwriting the widget in
# place leaves the old code on the bar until the shell restarts.  Staging the
# plugin under a content-addressed directory gives every release a fresh URL,
# which a plain rescan then loads; the manifest id stays copy0401.rime-go, so
# the bar layout does not change.
if command -v sha256sum >/dev/null 2>&1; then
    HASH="$(sha256sum "$SOURCE/BarWidget.qml" | cut -c1-12)"
else
    HASH="$(cksum "$SOURCE/BarWidget.qml" | awk '{print $1}')"
fi
DEST="$PLUGDIR/copy0401.rime-go-$HASH"

# Drop earlier stagings of this widget, otherwise the registry sees two
# manifests with the same id.
for old in "$PLUGDIR"/copy0401.rime-go*; do
    [ -d "$old" ] || continue
    [ "$old" = "$DEST" ] && continue
    rm -rf "$old"
done

# Releases before the marketplace rename used the reserved org.omarchy.rime
# id.  Disable and remove that staging, otherwise an upgrade leaves a second,
# stale widget on the bar next to the renamed one.
if command -v omarchy-shell >/dev/null 2>&1; then
    omarchy plugin disable org.omarchy.rime >/dev/null 2>&1 || true
fi
for old in "$PLUGDIR"/org.omarchy.rime*; do
    [ -d "$old" ] || continue
    rm -rf "$old"
done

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
        if omarchy plugin enable copy0401.rime-go >/dev/null 2>&1; then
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
    echo "Installed the widget; enable it with: omarchy plugin enable copy0401.rime-go"
else
    echo "Installed the widget; it appears once the Omarchy shell starts."
fi

echo "Widget: $DEST"
