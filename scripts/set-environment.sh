#!/usr/bin/env bash
# Helper to set omarchy-rime environment variables in the current shell
# Run this script or manually export the variables before starting applications

export XMODIFIERS=@im=omarchy-rime
export QT_IM_MODULE=
export SDL_IM_MODULE=
export GDK_BACKEND=wayland

# For testing purposes, you can verify:
# env | grep -E "XMODIFIERS|QT_IM_MODULE|SDL_IM_MODULE"

echo "✓ omarchy-rime environment variables set"
echo "Now start your applications (or log out and back in to pick up ~/.config/environment.d/90-omarchy-rime.conf)"
