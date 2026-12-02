#!/usr/bin/env bash
# Give the input method back to fcitx5.
set -euo pipefail

ENV_DIR="${ENV_DIR:-$HOME/.config/environment.d}"
SERVICE_DIR="${SERVICE_DIR:-$HOME/.config/systemd/user}"

echo "==> Stopping omarchy-rime"
systemctl --user disable --now omarchy-rime.service >/dev/null 2>&1 || true
rm -f "$SERVICE_DIR/omarchy-rime.service"
systemctl --user daemon-reload

echo "==> Restoring fcitx5"
systemctl --user enable --now omarchy-fcitx5.service >/dev/null 2>&1 || true

echo "==> Removing the X11 input method variables"
rm -f "$ENV_DIR/90-omarchy-rime.conf"

echo
echo "fcitx5 is the input method again."
echo "Log out and back in so that the applications pick up the change."
