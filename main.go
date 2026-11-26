package main

import (
	"log"
	"os"
	"runtime"

	"github.com/egoist/mygo"
)

func main() {
	// Prevent WebKitGTK DMA-BUF / GPU compositing / negative DPI (-1/96) on Wayland/Niri.
	if runtime.GOOS == "linux" {
		if os.Getenv("WEBKIT_DISABLE_DMABUF_RENDERER") == "" {
			_ = os.Setenv("WEBKIT_DISABLE_DMABUF_RENDERER", "1")
		}
		if os.Getenv("WEBKIT_DISABLE_COMPOSITING_MODE") == "" {
			_ = os.Setenv("WEBKIT_DISABLE_COMPOSITING_MODE", "1")
		}
		if os.Getenv("GDK_DPI_SCALE") == "" {
			_ = os.Setenv("GDK_DPI_SCALE", "1")
		}
	}

	svc := NewGohole()
	mygo.Bind(svc)

	mygo.App.WhenReady(func() {
		fixWaylandDPI()
		mygo.NewWindow(mygo.WindowOptions{
			Title:           "Gohole",
			Width:           1080,
			Height:          680,
			MinWidth:        420,
			MinHeight:       540,
			Frameless:       runtime.GOOS != "linux",
			BackgroundColor: "#060608",
			StateKey:        "main",
			URL:             "/",
		})
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
