#!/usr/bin/env bash
# Installs Go's for the current user (no root needed):
#   ~/.local/bin/gos, an app-menu entry and its icon.
set -euo pipefail
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
bin="$HOME/.local/bin"
share="${XDG_DATA_HOME:-$HOME/.local/share}"
icon_dir="$share/icons/hicolor/512x512/apps"

mkdir -p "$bin" "$share/applications" "$icon_dir"
install -m 0755 "$here/gos" "$bin/gos"
if command -v convert >/dev/null 2>&1; then
  convert "$here/appicon.png" -resize 512x512 "$icon_dir/gos.png"
else
  install -m 0644 "$here/appicon.png" "$icon_dir/gos.png"
fi

cat > "$share/applications/gos.desktop" <<DESKTOP
[Desktop Entry]
Type=Application
Version=1.0
Name=Go's
GenericName=Go Playground
Comment=A little space for Go. Write. Run. Experiment. Repeat.
Exec=$bin/gos
Icon=gos
Terminal=false
Categories=Development;IDE;
Keywords=go;golang;playground;concurrency;
StartupNotify=true
StartupWMClass=gos
DESKTOP

command -v update-desktop-database >/dev/null && update-desktop-database "$share/applications" || true
command -v gtk-update-icon-cache >/dev/null && gtk-update-icon-cache -q "$share/icons/hicolor" 2>/dev/null || true

echo "Go's installed to $bin/gos and added to your app menu."
command -v go >/dev/null || echo "Note: the Go SDK was not found in PATH. Install Go 1.22+ from https://go.dev/dl/ to run programs."
case ":$PATH:" in *":$bin:"*) ;; *) echo "Note: $bin is not in your PATH; launch Go's from the app menu or add it." ;; esac
