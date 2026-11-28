# Source this file before `wails dev` / `wails build` when the GTK/WebKit
# headers were unpacked locally into .build-deps (no root needed):
#   source scripts/env.sh
# With the system packages installed (libgtk-3-dev, libwebkit2gtk-4.1-dev)
# this file is not needed.
_gos_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
if [ -d "$_gos_root/.build-deps" ]; then
  export PKG_CONFIG_PATH="$_gos_root/.build-deps/usr/lib/x86_64-linux-gnu/pkgconfig:$_gos_root/.build-deps/usr/share/pkgconfig${PKG_CONFIG_PATH:+:$PKG_CONFIG_PATH}"
  export CGO_LDFLAGS="-L$_gos_root/.build-deps/usr/lib/x86_64-linux-gnu ${CGO_LDFLAGS:-}"
fi
export PATH="$HOME/go/bin:$PATH"
