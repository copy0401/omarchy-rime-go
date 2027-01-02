#!/usr/bin/env bash
# Regenerate the Wayland protocol bindings used by the input method backend.
#
# The generated files are checked into the repository so that building
# omarchy-rime does not require wayland-scanner at build time.
#
# Usage: ./scripts/gen-wayland-protocols.sh
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
out="$root/internal/backend"
proto="$out/protocol"

if ! command -v wayland-scanner >/dev/null 2>&1; then
  echo "wayland-scanner not found (install wayland-protocols)" >&2
  exit 1
fi

mkdir -p "$proto"

# --- input-method-unstable-v2 (zwp_input_method_v2) -------------------------
im_xml="$proto/input-method-unstable-v2.xml"
if [[ ! -f "$im_xml" ]]; then
  echo "missing $im_xml" >&2
  exit 1
fi

wayland-scanner client-header "$im_xml" "$out/input-method-unstable-v2-client-header.h"
wayland-scanner public-code  "$im_xml" "$out/input-method-unstable-v2-code.h"
wayland-scanner private-code "$im_xml" "$out/input-method-unstable-v2-protocol.c"

# --- virtual-keyboard-unstable-v1 (zwp_virtual_keyboard_v1) -----------------
vk_xml="$proto/virtual-keyboard-unstable-v1.xml"
if [[ ! -f "$vk_xml" ]]; then
  echo "missing $vk_xml" >&2
  exit 1
fi

wayland-scanner client-header "$vk_xml" "$out/virtual-keyboard-unstable-v1-client-header.h"
wayland-scanner public-code  "$vk_xml" "$out/virtual-keyboard-unstable-v1-code.h"
wayland-scanner private-code "$vk_xml" "$out/virtual-keyboard-unstable-v1-protocol.c"

# --- fractional-scale-v1 (wp_fractional_scale_manager_v1) -------------------
fs_xml="$proto/fractional-scale-v1.xml"
if [[ ! -f "$fs_xml" ]]; then
  echo "missing $fs_xml" >&2
  exit 1
fi

wayland-scanner client-header "$fs_xml" "$out/fractional-scale-v1-client-header.h"
wayland-scanner public-code  "$fs_xml" "$out/fractional-scale-v1-code.h"
wayland-scanner private-code "$fs_xml" "$out/fractional-scale-v1-protocol.c"

# --- viewporter (wp_viewporter) ---------------------------------------------
vp_xml="$proto/viewporter.xml"
if [[ ! -f "$vp_xml" ]]; then
  echo "missing $vp_xml" >&2
  exit 1
fi

wayland-scanner client-header "$vp_xml" "$out/viewporter-client-header.h"
wayland-scanner public-code  "$vp_xml" "$out/viewporter-code.h"
wayland-scanner private-code "$vp_xml" "$out/viewporter-protocol.c"

echo "Wayland protocol bindings regenerated in $out"
