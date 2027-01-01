package app

import (
	"context"
	"sync"
	"testing"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/ui"
)

type profileStubSource struct {
	*fakeSource
	mu           sync.Mutex
	account      network.CurrentAccount
	basicReq     network.UpdateAccountBasicInfoRequest
	profileReq   network.UpdateProfileRequest
	basicSaves   int
	profileSaves int
}

func (s *profileStubSource) GetCurrentAccount(ctx context.Context) (network.CurrentAccount, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.account, nil
}
func (s *profileStubSource) UpdateCurrentAccountBasicInfo(ctx context.Context, req network.UpdateAccountBasicInfoRequest) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.basicReq = req
	s.basicSaves++
	s.account.Nick = req.Nick
	s.account.Language = req.Language
	s.account.Region = req.Region
	return nil
}
func (s *profileStubSource) UpdateCurrentAccountProfile(ctx context.Context, req network.UpdateProfileRequest) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.profileReq = req
	s.profileSaves++
	return nil
}

func TestAccountProfileEditorNestedAndSaves(t *testing.T) {
	bday := time.Date(2001, 2, 3, 0, 0, 0, 0, time.UTC)
	src := &profileStubSource{fakeSource: &fakeSource{}, account: network.CurrentAccount{
		ID: "u1", Name: "me", Nick: "OldNick", Language: "en-us", Region: "US",
		Profile: &network.CurrentAccountProfile{
			Bio: "Old bio", Links: []network.ProfileLink{{Name: "Site", URL: "https://example.com"}},
			Birthday: &bday,
		},
	}}
	app, tt := newTestApp(src, 1280, 900)
	tt.Frame()
	app.session.me.Set(&src.account)
	tt.Frame()
	app.replaceRoute(pathAccountHub)
	tt.Frame()
	app.openAccountSettings()
	pumpUntil(t, tt, "settings page", func() bool {
		return app.nav.router.Path() == pathAccountSettings && tt.HasText(locales.UpdateYourProfile())
	})
	if err := tt.Click(locales.UpdateYourProfile()); err != nil {
		t.Fatalf("open profile editor: %v", err)
	}
	pumpUntil(t, tt, "profile editor", func() bool {
		return app.nav.router.Path() == pathAccountUpdate &&
			tt.HasText(locales.AccountProfileImages()) && tt.HasText(locales.AccountBasicInfo()) &&
			tt.HasText(locales.SignOut())
	})

	// Basic info: replace the nick and save.
	if err := tt.Focus(locales.Nickname()); err != nil {
		t.Fatalf("focus nickname: %v", err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("NewNick")
	tt.Scroll(ui.Point{X: 900, Y: 500}, 0, 400)
	tt.Frame()
	if err := tt.Click(locales.SaveChanges()); err != nil {
		t.Fatalf("save basic: %v", err)
	}
	pumpUntil(t, tt, "basic saved", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return src.basicSaves == 1 && src.basicReq.Nick == "NewNick" &&
			src.basicReq.Language == "en-us" && src.basicReq.Region == "US" &&
			tt.HasText(locales.Saved())
	})

	// Profile details: edit the bio, add a link, and save.
	tt.Scroll(ui.Point{X: 900, Y: 500}, 0, 600)
	tt.Frame()
	if err := tt.Focus(locales.Bio()); err != nil {
		t.Fatalf("focus bio: %v", err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("New bio")
	if err := tt.Click(locales.AddLink()); err != nil {
		t.Fatalf("open add link: %v", err)
	}
	pumpUntil(t, tt, "link dialog", func() bool { return tt.HasText(locales.LinkKey()) })
	if err := tt.Focus(locales.LinkKey()); err != nil {
		t.Fatalf("focus link key: %v", err)
	}
	tt.Type("Blog")
	if err := tt.Focus(locales.LinkValue()); err != nil {
		t.Fatalf("focus link value: %v", err)
	}
	tt.Type("https://blog.example")
	if err := tt.Click(locales.Save()); err != nil {
		t.Fatalf("save link: %v", err)
	}
	pumpUntil(t, tt, "link added", func() bool {
		return !tt.HasText(locales.LinkKey()) && tt.HasText("https://blog.example")
	})
	tt.Scroll(ui.Point{X: 900, Y: 500}, 0, 900)
	tt.Frame()
	if err := tt.Click(locales.SaveChanges()); err != nil {
		t.Fatalf("save profile: %v", err)
	}
	pumpUntil(t, tt, "profile saved", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return src.profileSaves == 1 && src.profileReq.Bio == "New bio" &&
			len(src.profileReq.Links) == 2 && src.profileReq.Links[1].Name == "Blog" &&
			src.profileReq.Birthday != nil && src.profileReq.Birthday.Year() == 2001
	})
}
