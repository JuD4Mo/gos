#!/usr/bin/env bash
# Removes Go's from ~/.local. Snippets, history and settings are kept
# (delete ~/.config/gos, ~/.local/share/gos and ~/.local/state/gos to remove them).
set -euo pipefail
share="${XDG_DATA_HOME:-$HOME/.local/share}"
rm -f "$HOME/.local/bin/gos" "$share/applications/gos.desktop"
rm -f "$share/icons/hicolor/512x512/apps/gos.png" 2>/dev/null || true
rm -rf "$share/gos/icons"
command -v update-desktop-database >/dev/null && update-desktop-database "$share/applications" 2>/dev/null || true
echo "Go's removed. Your data in ~/.config/gos, ~/.local/share/gos and ~/.local/state/gos was kept."
