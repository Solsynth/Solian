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
	"runtime"
	"time"

	"solian/assets"
	"solian/internal/app"
	"solian/internal/iosnative"
	"solian/internal/network"

	"src.solsynth.dev/islandui/iuf"
	"src.solsynth.dev/islandui/iuf/plugins/express"
	"src.solsynth.dev/islandui/iuf/ui"
	"src.solsynth.dev/islandui/iuf/ui/netimage"
)

const (
	distributionAPIBaseURL = "https://api.solian.app/dist"
	distributionProductID  = "5260a14a-97f3-431c-9c2a-b174a4de7d97"
)

func main() {
	server := flag.String("server", envOr("SOLIAN_SERVER", network.DefaultServer), "Solar Network API base URL")
	flag.Parse()

	iuf.Use(express.New(express.Options{
		BaseURL: distributionAPIBaseURL,
		Product: distributionProductID,
	}))
	assets.RegisterFonts()
	assets.RegisterLicenses()
	// Solian's drive files keep their content per file ID, while the CDN
	// only gives them an hour; keep them fresh on disk for a week.
	netimage.SetMinFreshness(7 * 24 * time.Hour)
	client := network.NewClient(*server)
	application := app.NewApp(client, client.Server)
	application.EnablePreferencesPersistence(app.DefaultPreferencesPath())
	application.EnableSessionPersistence(app.DefaultSessionPath())
	application.SetUpdateChecker(
		func() string { return express.MenuItem().Label },
		express.CheckForUpdates,
	)

	iuf.App.OnOpenURL(func(raw string) { application.OpenDeepLink(raw) })
	iosnative.OnDeepLink(func(raw string) { application.OpenDeepLink(raw) })
	application.EnableIOSShareTarget()
	iuf.App.OnActivate(func(bool) {
		application.SyncIOSConfig()
		application.OpenPendingIOSDeepLink()
		application.ConsumePendingIOSCall()
	})
	iuf.App.OnNotificationClick(func(id string) { application.OpenIOSNotificationPayload(id) })
	iuf.App.OnLocaleChanged(func(string) { installAppMenu() })
	iuf.App.WhenReady(func() {
		application.ApplyLocale()
		application.SyncIOSConfig()
		application.OpenPendingIOSDeepLink()
		application.EnableIOSPush()
		application.EnableIOSCallKit()
		application.ConsumePendingIOSCall()
		installAppMenu()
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

// installAppMenu adds Check for Updates to the macOS app menu, after About,
// and keeps its label in the app's language.
func installAppMenu() {
	if runtime.GOOS != "darwin" {
		return
	}
	iuf.App.SetMenu(iuf.NewMenu([]*iuf.MenuItem{
		{Label: "Solian", Submenu: []*iuf.MenuItem{
			{Role: iuf.RoleAbout},
			express.MenuItem(),
			iuf.Separator(),
			{Role: iuf.RoleServices},
			iuf.Separator(),
			{Role: iuf.RoleHide},
			{Role: iuf.RoleHideOthers},
			{Role: iuf.RoleUnhide},
			iuf.Separator(),
			{Role: iuf.RoleQuit},
		}},
		{Role: iuf.RoleFileMenu},
		{Role: iuf.RoleEditMenu},
		{Role: iuf.RoleViewMenu},
		{Role: iuf.RoleWindowMenu},
	}))
}
