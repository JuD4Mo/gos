//go:build !(linux && webkit2_41)

package desktop

// nativeZoom is only implemented for Linux builds with the webkit2_41 tag
// (the one wails.json uses). Elsewhere the frontend falls back to CSS zoom.
func nativeZoom(level float64) bool { return false }
