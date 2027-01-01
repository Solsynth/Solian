// SolianNext is a native-UI port of Solian, built on IUF's native UI and the
// IslandUI blueprint. Explore is the first screen: it reads the Solar Network
// activity timeline (posts, discovery, friend presence/status and service
// events) and pages through it as you scroll.
//
//	go run .
//	go run . -server https://api.solian.app
package main

import (
	"flag"
	"log"
	"os"
	"time"

	"solian/assets"
	"solian/internal/app"
	"solian/internal/network"

	"src.solsynth.dev/islandui/iuf"
	"src.solsynth.dev/islandui/iuf/ui"
	"src.solsynth.dev/islandui/iuf/ui/netimage"
)

func main() {
	server := flag.String("server", envOr("SOLIAN_SERVER", network.DefaultServer), "Solar Network API base URL")
	flag.Parse()

	assets.RegisterFonts()
	// Solian's drive files keep their content per file ID, while the CDN
	// only gives them an hour; keep them fresh on disk for a week.
	netimage.SetMinFreshness(7 * 24 * time.Hour)
	client := network.NewClient(*server)
	application := app.NewApp(client, client.Server)
	application.EnablePreferencesPersistence(app.DefaultPreferencesPath())
	application.EnableSessionPersistence(app.DefaultSessionPath())

	iuf.App.WhenReady(func() {
		application.ApplyLocale()
		win := iuf.NewWindow(iuf.WindowOptions{
			Title:           "Solar Network",
			Width:           1510,
			Height:          949,
			MinWidth:        420,
			MinHeight:       560,
			StateKey:        "solian-next-main",
			TitleBarStyle:   iuf.TitleBarHiddenInset,
			TitleBarHeight:  32,
			BackgroundColor: "light-dark(#f6f2f6, #262528)",
			Opacity:         application.WindowOpacity(),
			Content:         ui.View(application.View),
		})
		application.SetWindow(win)
		win.OnClosed(application.CloseOverlayWindow)
	})
	if err := iuf.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
