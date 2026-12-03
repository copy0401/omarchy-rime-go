#!/usr/bin/env bash
# Replace fcitx5 with the omarchy-rime input method.
#
# The script stops the fcitx5 service, installs and enables the omarchy-rime
# service and points the X11 input method variables at our XIM server.
#
# The environment variables only reach newly started applications, so log out
# and back in (or restart the session) to let them take effect.
set -euo pipefail

# The daemon of the package lives in /usr/bin, a user install puts it into
# ~/.local/bin.
if [[ -z "${BIN:-}" ]]; then
  if [[ -x /usr/bin/omarchy-rime ]]; then
    BIN=/usr/bin/omarchy-rime
  else
    BIN="$HOME/.local/bin/omarchy-rime"
  fi
fi

SERVICE_DIR="${SERVICE_DIR:-$HOME/.config/systemd/user}"
ENV_DIR="${ENV_DIR:-$HOME/.config/environment.d}"
XIM_NAME="${XIM_NAME:-omarchy-rime}"

if [[ ! -x "$BIN" ]]; then
  echo "The daemon $BIN does not exist, build and install it first." >&2
  exit 1
fi

echo "==> Stopping fcitx5"
if systemctl --user is-active --quiet omarchy-fcitx5.service; then
  systemctl --user stop omarchy-fcitx5.service
fi
systemctl --user disable omarchy-fcitx5.service >/dev/null 2>&1 || true

# fcitx5's unit has Restart=always: as long as it is merely disabled it keeps
# starting every two seconds, and each start races the omarchy-rime daemon for
# the input method seat. A daemon restart then hands typing to fcitx5 for a
# while, which looks exactly like "the input method did not update". Mask the
# unit (and hide the XDG autostart entry) while omarchy-rime is in charge;
# restore-fcitx5.sh undoes both.
systemctl --user mask omarchy-fcitx5.service >/dev/null 2>&1 || true
AUTOSTART="${XDG_CONFIG_HOME:-$HOME/.config}/autostart"
mkdir -p "$AUTOSTART"
printf '[Desktop Entry]\nHidden=true\n' > "$AUTOSTART/org.fcitx.Fcitx5.desktop"

echo "==> Installing the omarchy-rime service"
mkdir -p "$SERVICE_DIR" "$ENV_DIR"

if [[ -f "$(dirname "$BIN")/../lib/systemd/user/omarchy-rime.service" ]]; then
  install -Dm644 "$(dirname "$BIN")/../lib/systemd/user/omarchy-rime.service" "$SERVICE_DIR/omarchy-rime.service"
else
  install -Dm644 "$(dirname "${BASH_SOURCE[0]}")/../pkgbuild/omarchy-rime.service" "$SERVICE_DIR/omarchy-rime.service"
fi

# The unit has to start the binary that is really installed.
sed -i "s#^ExecStart=.*#ExecStart=$BIN#" "$SERVICE_DIR/omarchy-rime.service"

systemctl --user daemon-reload
systemctl --user enable --now omarchy-rime.service

echo "==> Pointing the X11 input method at $XIM_NAME"
cat > "$ENV_DIR/90-omarchy-rime.conf" <<EOF
# Managed by omarchy-rime-go. X11 applications (XWayland, SDL, ...) use the
# XIM server of omarchy-rime. Wayland applications use the text input
# protocol and need no variables at all.
#
# GTK_IM_MODULE is deliberately not set: it would force the XIM module on
# Wayland applications too, where there is no X display to talk to and the
# application would lose its input method completely. GTK3 picks the XIM
# module by itself on X11 displays and the Wayland module on Wayland displays.
#
# QT_IM_MODULE and SDL_IM_MODULE are cleared because the fcitx5 setup of
# Omarchy sets them and fcitx5 is no longer running. An empty value lets Qt
# use the Wayland text input protocol and XIM on X11 displays.
INPUT_METHOD=omarchy-rime
XMODIFIERS=@im=$XIM_NAME
QT_IM_MODULE=
SDL_IM_MODULE=
EOF

# Omarchy's shell reads the input method state from the fcitx D-Bus name,
# which the daemon now owns.  The optional bar widget adds the composition
# and the first candidate next to it.
if command -v omarchy-shell >/dev/null 2>&1; then
  echo "==> Installing the Quickshell bar widget"
  if [[ -x "$(dirname "$BIN")/omarchy-rime-quickshell" ]]; then
    "$(dirname "$BIN")/omarchy-rime-quickshell" || true
  elif [[ -x "$(dirname "${BASH_SOURCE[0]}")/install-quickshell-widget.sh" ]]; then
    "$(dirname "${BASH_SOURCE[0]}")/install-quickshell-widget.sh" || true
  fi
fi

echo
echo "omarchy-rime is now the input method."
echo "Log out and back in so that the X11 variables reach your applications."
echo "Run scripts/restore-fcitx5.sh to go back to fcitx5."