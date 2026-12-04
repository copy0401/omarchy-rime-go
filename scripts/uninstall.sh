#!/usr/bin/env bash
# Completely remove omarchy-rime-go and give the desktop back to Omarchy's
# built-in input method (fcitx5).
#
# This first undoes the takeover (restores fcitx5 and the X11/XCompose
# environment), then deletes every file omarchy-rime-go installed.  After it
# finishes, `omarchy restart xcompose` and fcitx5 work exactly as they did
# before omarchy-rime-go was installed.
set -euo pipefail

PREFIX="${PREFIX:-}"
# Resolve the prefix from the real location of the installed daemon so the
# same script works for a system (/usr) and a user (~/.local) install.
if [[ -z "$PREFIX" ]]; then
  if [[ -x /usr/bin/omarchy-rime ]]; then
    PREFIX=/usr
  elif [[ -x "$HOME/.local/bin/omarchy-rime" ]]; then
    PREFIX="$HOME/.local"
  else
    PREFIX="$HOME/.local" # fall back; nothing to delete is fine
  fi
fi

SERVICE_DIR="${SERVICE_DIR:-$HOME/.config/systemd/user}"
ENV_DIR="${ENV_DIR:-${XDG_CONFIG_HOME:-$HOME/.config}/environment.d}"
AUTOSTART="${XDG_CONFIG_HOME:-$HOME/.config}/autostart"

echo "==> 1/4 Restoring fcitx5 and the Omarchy input method"
# Stop and remove the omarchy-rime daemon service first so it no longer owns
# the Wayland input-method seat.
systemctl --user disable --now omarchy-rime.service >/dev/null 2>&1 || true
rm -f "$SERVICE_DIR/omarchy-rime.service"
systemctl --user daemon-reload

# Undo what takeover.sh did to keep fcitx5 from racing for the seat.
systemctl --user unmask omarchy-fcitx5.service >/dev/null 2>&1 || true
if [[ -f "$AUTOSTART/org.fcitx.Fcitx5.desktop" ]] \
   && [[ "$(cat "$AUTOSTART/org.fcitx.Fcitx5.desktop")" == $'[Desktop Entry]\nHidden=true' ]]; then
  rm -f "$AUTOSTART/org.fcitx.Fcitx5.desktop"
fi
systemctl --user enable --now omarchy-fcitx5.service >/dev/null 2>&1 || true

# Point the X11 / XCompose variables back at Omarchy's fcitx5 setup by
# dropping the override we wrote.  (Omarchy's own environment.d entries take
# over again, so `omarchy restart xcompose` and fcitx5 behave normally.)
rm -f "$ENV_DIR/90-omarchy-rime.conf"

echo "==> 2/4 Removing the Quickshell bar widget"
if command -v omarchy-shell >/dev/null 2>&1; then
  omarchy plugin disable copy0401.rime-go >/dev/null 2>&1 || true
  # Releases before the marketplace rename used the reserved org.omarchy.rime
  # id.  Disable it too so upgrading from one of those leaves no stale widget.
  omarchy plugin disable org.omarchy.rime >/dev/null 2>&1 || true
fi
rm -rf \
  "${XDG_CONFIG_HOME:-$HOME/.config}/omarchy/plugins"/copy0401.rime-go* \
  "${XDG_CONFIG_HOME:-$HOME/.config}/omarchy/plugins"/org.omarchy.rime* \
  2>/dev/null || true

echo "==> 3/4 Removing binaries, launcher entry and data"
rm -f \
  "$PREFIX/bin/omarchy-rime-go" \
  "$PREFIX/bin/omarchy-rime" \
  "$PREFIX/bin/omarchy-rime-takeover" \
  "$PREFIX/bin/omarchy-rime-restore-fcitx5" \
  "$PREFIX/bin/omarchy-rime-quickshell" \
  "$PREFIX/bin/omarchy-rime-restart-xcompose" \
  "$PREFIX/share/applications/omarchy-rime-go.desktop" \
  "$PREFIX/share/icons/hicolor/scalable/apps/omarchy-rime-go.svg" \
  "$PREFIX/share/licenses/omarchy-rime-go/LICENSE" \
  "$PREFIX/lib/systemd/user/omarchy-rime.service" \
  "$PREFIX/usr/lib/systemd/user/omarchy-rime.service"
rm -rf "$PREFIX/share/omarchy-rime-go" 2>/dev/null || true

# Config is kept by default so a reinstall keeps your learned dictionary and
# settings.  Pass --purge to delete it as well.
if [[ "${1:-}" == "--purge" ]]; then
  rm -rf "$HOME/.config/omarchy-rime-go" \
         "$HOME/.local/share/omarchy-rime-go" \
         "$HOME/.local/share/omarchy-rime" 2>/dev/null || true
  echo "Purged user configuration and Rime data."
else
  echo "Kept config under ~/.config/omarchy-rime-go and Rime data"
  echo "under ~/.local/share/omarchy-rime-go (pass --purge to delete)."
fi

echo "==> 4/4 Verifying fcitx5 is back in charge"
if systemctl --user is-active --quiet omarchy-fcitx5.service; then
  echo "✓ omarchy-fcitx5.service is active"
else
  echo "! omarchy-fcitx5.service is not active yet; it will start on login."
fi

echo
echo "omarchy-rime-go has been removed.  The desktop now uses fcitx5 again."
echo "Log out and back in so the X11 input method variables take effect, then"
echo "  omarchy restart xcompose   # applies your ~/.XCompose with fcitx5"
