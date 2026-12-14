#!/usr/bin/env bash
# Installs Go's for the current user (no root needed):
#   ~/.local/bin/gos, an app-menu entry and its icon.
set -euo pipefail
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
bin="$HOME/.local/bin"
share="${XDG_DATA_HOME:-$HOME/.local/share}"

mkdir -p "$bin" "$share/applications"
install -m 0755 "$here/gos" "$bin/gos"

# Icon: prefer the icon theme (Icon=gos); if that folder is not writable
# (e.g. it was created by root), keep the icon in Go's own folder instead.
theme_dir="$share/icons/hicolor/512x512/apps"
icon_name="gos"
if ! { mkdir -p "$theme_dir" && test -w "$theme_dir"; } 2>/dev/null; then
  theme_dir="$share/gos/icons"
  mkdir -p "$theme_dir"
  icon_name="$theme_dir/gos.png"
  echo "Note: $share/icons is not writable by $(id -un); using $theme_dir for the icon."
fi
if command -v convert >/dev/null 2>&1; then
  convert "$here/appicon.png" -resize 512x512 "$theme_dir/gos.png"
else
  install -m 0644 "$here/appicon.png" "$theme_dir/gos.png"
fi

cat > "$share/applications/gos.desktop" <<DESKTOP
[Desktop Entry]
Type=Application
Version=1.0
Name=Go's
GenericName=Go Playground
Comment=A little space for Go. Write. Run. Experiment. Repeat.
Exec=$bin/gos
Icon=$icon_name
Terminal=false
Categories=Development;IDE;
Keywords=go;golang;playground;concurrency;
StartupNotify=true
StartupWMClass=gos
DESKTOP

command -v update-desktop-database >/dev/null && update-desktop-database "$share/applications" 2>/dev/null || true
if [ "$icon_name" = gos ] && command -v gtk-update-icon-cache >/dev/null; then
  gtk-update-icon-cache -q "$share/icons/hicolor" 2>/dev/null || true
fi

echo "Go's installed to $bin/gos and added to your app menu."
command -v go >/dev/null || echo "Note: the Go SDK was not found in PATH. Install Go 1.22+ from https://go.dev/dl/ to run programs."
case ":$PATH:" in *":$bin:"*) ;; *) echo "Note: $bin is not in your PATH; launch Go's from the app menu or add it." ;; esac
