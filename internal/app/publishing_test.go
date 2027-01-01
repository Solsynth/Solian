package app

import (
	"context"
	"sync"
	"testing"

	"solian/internal/network"
	"solian/locales"
)

type publishingStub struct {
	*fakeSource
	mu          sync.Mutex
	settings    network.PublishingSettings
	publishers  []network.Publisher
	updatedWith string
}

func (s *publishingStub) GetPublishingSettings(ctx context.Context) (network.PublishingSettings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.settings, nil
}
func (s *publishingStub) UpdatePublishingSettings(ctx context.Context, postingID, replyID, fediverseID *string) (network.PublishingSettings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if postingID != nil {
		s.updatedWith = *postingID
		s.settings.DefaultPostingPublisherID = postingID
		s.settings.DefaultPostingPublisher = &network.Publisher{ID: *postingID, Name: "acme", Nick: "Acme"}
	}
	return s.settings, nil
}
func (s *publishingStub) ListManagedPublishers(ctx context.Context) ([]network.Publisher, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]network.Publisher(nil), s.publishers...), nil
}

func TestPublishingSettingsDialogPicksPublisher(t *testing.T) {
	src := &publishingStub{
		fakeSource: &fakeSource{},
		settings:   network.PublishingSettings{ID: "ps1", AccountID: "u1"},
		publishers: []network.Publisher{{ID: "p1", Name: "acme", Nick: "Acme"}},
	}
	app, tt := newTestApp(src, 1280, 900)
	tt.Frame()
	app.session.me.Set(&network.CurrentAccount{ID: "u1", Name: "me", Nick: "Me"})
	tt.Frame()
	app.openAccountSettings()
	pumpUntil(t, tt, "publishing row", func() bool { return tt.HasText(locales.DefaultPublisher()) })
	if err := tt.Click(locales.DefaultPublisher()); err != nil {
		t.Fatalf("open publishing dialog: %v", err)
	}
	pumpUntil(t, tt, "publishing dialog", func() bool {
		return tt.HasText(locales.DefaultPostingPublisher()) && tt.HasText(locales.None())
	})
	if err := tt.Click(locales.DefaultPostingPublisher()); err != nil {
		t.Fatalf("open publisher picker: %v", err)
	}
	pumpUntil(t, tt, "publisher picker", func() bool { return tt.HasText("Acme") })
	if err := tt.Click("Acme"); err != nil {
		t.Fatalf("pick publisher: %v", err)
	}
	pumpUntil(t, tt, "publisher set", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return src.updatedWith == "p1" && tt.HasText(locales.SettingsSaved())
	})
}
