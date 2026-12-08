*A little space for Go.* Write. Run. Experiment. Repeat.

## Downloads

| System | File | Status |
|---|---|---|
| Linux x86-64 (Ubuntu 24.04+, Debian 13+, Fedora 40+) | `gos-*-linux-amd64.tar.gz` | Tested |
| Windows 10/11 x64 | `gos-*-windows-amd64.zip` | Experimental, untested |
| macOS 12+ (Apple Silicon and Intel) | `gos-*-macos-universal.zip` | Experimental, untested, unsigned |

**Requirements.** Go's runs your code with the Go SDK installed on your computer:
install **Go 1.22 or newer** from https://go.dev/dl/. For completion and diagnostics,
also install gopls: `go install golang.org/x/tools/gopls@latest`.

### Linux

```bash
tar -xzf gos-*-linux-amd64.tar.gz
cd gos-*-linux-amd64
./install.sh        # installs to ~/.local and adds Go's to your app menu
```

Needs the WebKitGTK 4.1 runtime (`libwebkit2gtk-4.1-0`), present on most desktops.
Run `./uninstall.sh` to remove it (your snippets and history are kept).

### Windows

Unzip and run `gos.exe`. It uses the Microsoft Edge WebView2 runtime, included in
Windows 10/11. SmartScreen may warn because the executable is not signed.

### macOS

Unzip and move the app to Applications. The app is not signed or notarized: the first
time, right-click it and choose **Open**, or run
`xattr -dr com.apple.quarantine "/Applications/Go's.app"`.

Verify downloads against `SHA256SUMS.txt`.

---
Inspired by the warmth, nostalgia and creative spirit of Her's. An independent project,
not affiliated with the band or the Go project.
