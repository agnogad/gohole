//go:build linux && !android

package main

import "github.com/ebitengine/purego"

// fixWaylandDPI ensures GdkScreen has a valid positive DPI (96.0) on Wayland
// compositors (e.g. Niri) where gdk_screen_get_resolution() returns -1,
// which otherwise causes WebKitGTK to compute devicePixelRatio = -1/96 and
// negative viewport dimensions.
func fixWaylandDPI() {
	lib, err := purego.Dlopen("libgdk-3.so.0", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if err != nil {
		return
	}
	var screenGetDefault func() uintptr
	var screenGetRes func(uintptr) float64
	var screenSetRes func(uintptr, float64)

	purego.RegisterLibFunc(&screenGetDefault, lib, "gdk_screen_get_default")
	purego.RegisterLibFunc(&screenGetRes, lib, "gdk_screen_get_resolution")
	purego.RegisterLibFunc(&screenSetRes, lib, "gdk_screen_set_resolution")

	if screen := screenGetDefault(); screen != 0 {
		if screenGetRes(screen) <= 0 {
			screenSetRes(screen, 96.0)
		}
	}
}
