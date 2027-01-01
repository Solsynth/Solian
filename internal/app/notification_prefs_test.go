package app

import (
	"context"
	"sync"
	"testing"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/ui"
)

type notifPrefsStub struct {
	*fakeSource
	mu           sync.Mutex
	prefs        map[string]int
	subs         []network.PushSubscription
	setTopic     string
	setPref      int
	deletedTopic string
	addedTopic   string
	addedDesc    string
	deletedSub   string
}

func (s *notifPrefsStub) ListNotificationPreferences(ctx context.Context) ([]network.NotificationPreference, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]network.NotificationPreference, 0, len(s.prefs))
	for topic, pref := range s.prefs {
		out = append(out, network.NotificationPreference{ID: topic, Topic: topic, Preference: pref})
	}
	return out, nil
}
func (s *notifPrefsStub) SetNotificationPreference(ctx context.Context, topic string, pref int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.setTopic = topic
	s.setPref = pref
	s.prefs[topic] = pref
	return nil
}
func (s *notifPrefsStub) DeleteNotificationPreference(ctx context.Context, topic string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deletedTopic = topic
	delete(s.prefs, topic)
	return nil
}
func (s *notifPrefsStub) AddNotificationTopic(ctx context.Context, topic, description string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.addedTopic = topic
	s.addedDesc = description
	s.prefs[topic] = 0
	return nil
}
func (s *notifPrefsStub) ListPushSubscriptions(ctx context.Context) ([]network.PushSubscription, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]network.PushSubscription(nil), s.subs...), nil
}
func (s *notifPrefsStub) DeletePushSubscription(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deletedSub = id
	return nil
}

func TestNotificationPrefsAndSubscriptionsDialog(t *testing.T) {
	devName := "My Mac"
	src := &notifPrefsStub{
		fakeSource: &fakeSource{},
		prefs:      map[string]int{"post.replies": 1},
		subs: []network.PushSubscription{{
			ID: "s1", DeviceID: "dev1", DeviceName: &devName, Provider: 0, IsActivated: true,
		}},
	}
	app, tt := newTestApp(src, 1280, 900)
	tt.Frame()
	app.session.me.Set(&network.CurrentAccount{ID: "u1", Name: "me", Nick: "Me"})
	tt.Frame()
	app.openAccountSettings()
	pumpUntil(t, tt, "notification rows", func() bool { return tt.HasText(locales.NotificationPreferences()) })
	for i := 0; i < 6; i++ {
		tt.Scroll(ui.Point{X: 900, Y: 500}, 0, 300)
		tt.Frame()
	}
	if err := tt.Click(locales.NotificationPreferences()); err != nil {
		t.Fatalf("open notification prefs: %v", err)
	}
	pumpUntil(t, tt, "prefs dialog", func() bool {
		return tt.HasText("Post replies") && tt.HasText(locales.NotificationPreferenceSilent())
	})
	if err := tt.Click("Post replies"); err != nil {
		t.Fatalf("open topic pref: %v", err)
	}
	pumpUntil(t, tt, "pref options", func() bool { return tt.HasText(locales.NotificationPreferenceNormalDesc()) })
	if err := tt.Click(locales.NotificationPreferenceNormal()); err != nil {
		t.Fatalf("set normal: %v", err)
	}
	pumpUntil(t, tt, "pref set", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return src.setTopic == "post.replies" && src.setPref == 0 && tt.HasText(locales.SettingsSaved())
	})

	// Add a custom topic.
	if err := tt.Click(locales.NotificationAddCustom()); err != nil {
		t.Fatalf("open add custom: %v", err)
	}
	pumpUntil(t, tt, "custom dialog", func() bool { return tt.HasText(locales.NotificationCustomTopic()) })
	if err := tt.Focus(locales.NotificationCustomTopic()); err != nil {
		t.Fatalf("focus topic: %v", err)
	}
	tt.Type("custom.test")
	if err := tt.Focus(locales.NotificationCustomDescription()); err != nil {
		t.Fatalf("focus description: %v", err)
	}
	tt.Type("My test")
	if err := tt.Click(locales.Add()); err != nil {
		t.Fatalf("add topic: %v", err)
	}
	pumpUntil(t, tt, "custom added", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return src.addedTopic == "custom.test" && src.addedDesc == "My test" && tt.HasText("custom.test")
	})

	// Subscriptions tab: view and unsubscribe.
	if err := tt.Click(locales.NotificationSubscriptions()); err != nil {
		t.Fatalf("subscriptions tab: %v", err)
	}
	pumpUntil(t, tt, "subscriptions tab", func() bool {
		return tt.HasText("My Mac") && tt.HasText(locales.NotificationSubscriptionActive())
	})
	if err := tt.Click(locales.NotificationSubscriptionDelete()); err != nil {
		t.Fatalf("open unsubscribe confirm: %v", err)
	}
	pumpUntil(t, tt, "unsubscribe confirm", func() bool {
		return tt.HasText(locales.NotificationSubscriptionDeleteHint())
	})
	if err := tt.Click(locales.NotificationSubscriptionDelete()); err != nil {
		t.Fatalf("confirm unsubscribe: %v", err)
	}
	pumpUntil(t, tt, "unsubscribed", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return src.deletedSub == "s1" && tt.HasText(locales.SettingsSaved())
	})
}
