package ui

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
	"src.solsynth.dev/islandui/iuf/ui/netimage"
)

func TestRemoteAvatarLoadingShowsBlurhashNotInitials(t *testing.T) {
	gate := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-gate
		w.WriteHeader(http.StatusNotFound)
	}))
	defer func() {
		close(gate)
		srv.Close()
	}()
	netimage.SetClient(srv.Client())
	t.Cleanup(func() {
		netimage.SetClient(nil)
		netimage.Forget(srv.URL + "/avatar-bh.png")
		netimage.Forget(srv.URL + "/avatar-plain.png")
	})

	// No URL: keep showing initials.
	empty := ui.NewTesterWith(func() {
		ui.Box().Style(s.Of(s.Width(48), s.Height(48))).Children(func() {
			remoteAvatar("Alice", "", iui.AvatarOptions{Size: iui.AvatarLg})
		})
	}, 64, 64, ui.TesterOptions{})
	if !empty.HasText("AL") {
		t.Fatalf("empty-URL avatar texts = %q, want AL", empty.Texts())
	}
	empty.Close()

	// Loading with blurhash: no initials, renders decoded blurhash pixels.
	const hash = "LGF5]+Yk^6#M@-5c,1J5@[or[Q6."
	withBH := ui.NewTesterWith(func() {
		ui.Box().Style(s.Of(s.Width(48), s.Height(48))).Children(func() {
			remoteAvatar("Alice", srv.URL+"/avatar-bh.png", iui.AvatarOptions{
				Size: iui.AvatarLg, Blurhash: hash,
			})
		})
	}, 64, 64, ui.TesterOptions{})
	if withBH.HasText("AL") {
		t.Fatalf("loading avatar with blurhash showed initials; texts = %q", withBH.Texts())
	}
	c := withBH.Image().RGBAAt(24, 24)
	if c.R == 0xde && c.G == 0xe0 && c.B == 0xff {
		t.Fatalf("loading avatar with blurhash showed plain PrimaryContainer fill %v", c)
	}
	if c.A != 255 {
		t.Fatalf("blurhash pixel not opaque: %v", c)
	}
	withBH.Close()

	// Loading without blurhash: still suppresses initials.
	noBH := ui.NewTesterWith(func() {
		ui.Box().Style(s.Of(s.Width(48), s.Height(48))).Children(func() {
			remoteAvatar("Alice", srv.URL+"/avatar-plain.png", iui.AvatarOptions{
				Size: iui.AvatarLg,
			})
		})
	}, 64, 64, ui.TesterOptions{})
	if noBH.HasText("AL") {
		t.Fatalf("loading avatar without blurhash showed initials; texts = %q", noBH.Texts())
	}
	noBH.Close()
}
