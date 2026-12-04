#!/usr/bin/env bash
# Fix the session to use omarchy-rime instead of fcitx5
# Run this script to open the console and restart the daemon

set -euo pipefail

echo "==> Stopping omarchy-rime daemon..."
systemctl --user stop omarchy-rime.service 2>/dev/null || true
sleep 2

echo "==> Removing console lock file..."
rm -f /run/user/1000/omarchy-rime-1000.lock

echo "==> Launching Rime console..."
export XMODIFIERS=@im=omarchy-rime
export QT_IM_MODULE=
export SDL_IM_MODULE=
export GDK_BACKEND=wayland

cd /home/cc/Work/omarchy-rime-go
DISPLAY=:0 ~/.local/bin/omarchy-rime > /tmp/omarchy-rime-console.log 2>&1 &

sleep 3

echo "==> Checking console process..."
if ps aux | grep -v grep | grep -q "omarchy-rime"; then
    echo "✓ Console launched successfully"
    echo "  - Console log: /tmp/omarchy-rime-console.log"
    echo "  - You can check it with: tail -f /tmp/omarchy-rime-console.log"
else
    echo "✗ Console failed to launch"
    echo "  Check log: tail -50 /tmp/omarchy-rime-console.log"
fi

echo "==> Starting omarchy-rime daemon..."
systemctl --user start omarchy-rime.service
sleep 3

echo "==> Verifying daemon status..."
systemctl --user status omarchy-rime.service --no-pager | grep "Active:" || true

echo "✓ Done!"
echo ""
echo "Next steps:"
echo "1. The console should now be open (check /tmp/omarchy-rime-console.log if not)"
echo "2. For new applications, log out and back in (or restart your session)"
echo "3. To test Chinese input, start a new terminal or application"
