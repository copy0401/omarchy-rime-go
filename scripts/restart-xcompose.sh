#!/usr/bin/env bash
# Restart the XCompose input method to apply new compose key settings.
#
# Omarchy's built-in `omarchy restart xcompose` targets fcitx5.  When omarchy-rime
# has taken over (takeover.sh), that command fails because the fcitx5 unit is
# masked.  This script is the omarchy-rime equivalent: it restarts whichever
# input method is actually in charge — omarchy-rime when taken over, otherwise
# fcitx5 — so `~/.XCompose` changes take effect.
set -euo pipefail

SERVICE_DIR="${SERVICE_DIR:-$HOME/.config/systemd/user}"

if systemctl --user is-active --quiet omarchy-rime.service; then
    echo "==> Restarting omarchy-rime to apply XCompose settings"
    systemctl --user restart omarchy-rime.service
elif systemctl --user is-active --quiet omarchy-fcitx5.service; then
    echo "==> Restarting fcitx5 to apply XCompose settings"
    systemctl --user restart omarchy-fcitx5.service
elif [[ -f "$SERVICE_DIR/omarchy-rime.service" ]] \
     && systemctl --user is-enabled --quiet omarchy-rime.service 2>/dev/null; then
    echo "==> Starting omarchy-rime to apply XCompose settings"
    systemctl --user restart omarchy-rime.service
else
    echo "No input method (omarchy-rime or fcitx5) is running." >&2
    exit 1
fi

echo "XCompose settings applied."
