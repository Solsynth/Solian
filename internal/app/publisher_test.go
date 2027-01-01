package app

import (
	"context"
	"testing"
	"time"

	"solian/internal/network"
	"solian/locales"
)

type publishingTestSource struct {
	*extendedSource
	publishers []network.Publisher
	settings   network.PublishingSettings
}

func (s *publishingTestSource) ListManagedPublishers(context.Context) ([]network.Publisher, error) {
	return s.publishers, nil
}

func (s *publishingTestSource) GetPublishingSettings(context.Context) (network.PublishingSettings, error) {
	return s.settings, nil
}

func (s *publishingTestSource) UpdatePublishingSettings(context.Context, *string, *string, *string) (network.PublishingSettings, error) {
	return s.settings, nil
}

func publisherFixture() []network.Publisher {
	return []network.Publisher{
		{ID: "pub-alt", Name: "alt", Nick: "Alt Studio"},
		{ID: "pub-team", Name: "team", Nick: "Team Account"},
	}
}

func timelinePost(t *testing.T, p network.Post) *fakeSource {
	t.Helper()
	base := &fakeSource{}
	base.setTimeline(func(network.TimelineQuery) (network.TimelinePage, error) {
		return network.TimelinePage{Items: timelineEventsOf([]network.Post{p})}, nil
	})
	return base
}

func TestComposePublisherSwitchesAndSendsQueryPublisher(t *testing.T) {
	post := makePost("p1", "Target", "Body", 5*time.Minute)
	src := &publishingTestSource{
		extendedSource: &extendedSource{fakeSource: timelinePost(t, post)},
		publishers:     publisherFixture(),
		settings:       network.PublishingSettings{DefaultPostingPublisherID: new("pub-team")},
	}
	_, tt := newTestApp(src, 1510, 949)
	defer tt.Close()

	pumpUntil(t, tt, "target loaded", func() bool { return tt.HasText("Target") })
	if err := tt.RightClick("Target"); err != nil {
		t.Fatalf("open post menu: %v", err)
	}
	if err := tt.ChooseMenuItem(locales.Reply()); err != nil {
		t.Fatalf("choose reply: %v", err)
	}
	pumpUntil(t, tt, "composer shows default publisher", func() bool {
		return tt.HasText(locales.ComposeMomentTitle()) && tt.HasText("Team Account")
	})
	if err := tt.Click(locales.SelectPublisher()); err != nil {
		t.Fatalf("open publisher picker: %v", err)
	}
	pumpUntil(t, tt, "publisher picker lists managed publishers", func() bool {
		return tt.HasText("Alt Studio") && tt.HasText("@alt")
	})
	if err := tt.Click("Alt Studio"); err != nil {
		t.Fatalf("pick Alt Studio: %v", err)
	}
	pumpUntil(t, tt, "composer shows picked publisher", func() bool {
		return tt.HasText("Alt Studio") && !tt.HasText("@alt")
	})
	if err := tt.Focus(locales.ComposeBodyLabel()); err != nil {
		t.Fatalf("focus composer body: %v", err)
	}
	tt.Type("published as alt")
	pumpUntil(t, tt, "composer publish enabled", func() bool { return true })
	if err := tt.Click(locales.ComposePublish()); err != nil {
		t.Fatalf("publish: %v", err)
	}
	pumpUntil(t, tt, "post created with picked publisher", func() bool {
		req, ok := src.lastCreatedPost()
		return ok && req.Publisher == "alt" && req.Content == "published as alt"
	})
}

func TestQuickReplyPublisherSwitchOnReply(t *testing.T) {
	post := makePost("p1", "Detail", "Body", 5*time.Minute)
	post.Publisher.Account.ID = "acc-other"
	src := &publishingTestSource{
		extendedSource: &extendedSource{fakeSource: timelinePost(t, post)},
		publishers:     publisherFixture(),
		settings:       network.PublishingSettings{DefaultReplyPublisherID: new("pub-alt")},
	}
	app, tt := newTestApp(src, 1510, 949)
	defer tt.Close()
	app.session.me.Set(&network.CurrentAccount{ID: "acc-me", Name: "me"})

	pumpUntil(t, tt, "post loaded", func() bool { return tt.HasText("Detail") })
	if err := tt.Click("Post by iCat: Detail"); err != nil {
		t.Fatalf("open detail: %v", err)
	}
	pumpUntil(t, tt, "quick reply publisher control", func() bool {
		return tt.HasText(locales.PostQuickReply()) && tt.HasText(locales.SelectPublisher())
	})
	// Default reply publisher is Alt Studio; switch to Team Account.
	if err := tt.Click(locales.SelectPublisher()); err != nil {
		t.Fatalf("open quick reply publisher picker: %v", err)
	}
	pumpUntil(t, tt, "picker lists publishers", func() bool { return tt.HasText("Team Account") })
	if err := tt.Click("Team Account"); err != nil {
		t.Fatalf("pick Team Account: %v", err)
	}
	if err := tt.Focus(locales.PostQuickReply()); err != nil {
		t.Fatalf("focus quick reply: %v", err)
	}
	tt.Type("switched reply")
	if err := tt.Click(locales.Send()); err != nil {
		t.Fatalf("send quick reply: %v", err)
	}
	pumpUntil(t, tt, "reply sent as team", func() bool {
		req, ok := src.lastCreatedPost()
		return ok && req.Publisher == "team" && req.RepliedPostID == "p1" && req.Content == "switched reply"
	})
}

func TestQuickReplyChainsOwnPostAsItsPublisher(t *testing.T) {
	post := makePost("p1", "Own detail", "Body", 5*time.Minute)
	post.Publisher = &network.Publisher{
		ID: "pub-team", Name: "team", Nick: "Team Account",
		Account: &network.Account{ID: "acc-p1", Name: "icat"},
	}
	src := &publishingTestSource{
		extendedSource: &extendedSource{fakeSource: timelinePost(t, post)},
		publishers:     publisherFixture(),
		settings:       network.PublishingSettings{DefaultReplyPublisherID: new("pub-alt")},
	}
	app, tt := newTestApp(src, 1510, 949)
	defer tt.Close()
	app.session.me.Set(&network.CurrentAccount{ID: "acc-p1", Name: "iCat"})

	pumpUntil(t, tt, "own post loaded", func() bool { return tt.HasText("Own detail") })
	if err := tt.Click("Post by Team Account: Own detail"); err != nil {
		t.Fatalf("open own detail: %v", err)
	}
	pumpUntil(t, tt, "quick reply ready", func() bool {
		return tt.HasText(locales.PostQuickReply()) && tt.HasText(locales.SelectPublisher())
	})
	if err := tt.Focus(locales.PostQuickReply()); err != nil {
		t.Fatalf("focus quick reply: %v", err)
	}
	tt.Type("chain child")
	if err := tt.Click(locales.Send()); err != nil {
		t.Fatalf("send quick reply: %v", err)
	}
	pumpUntil(t, tt, "chain sent with post publisher", func() bool {
		req, ok := src.lastCreatedPost()
		return ok && req.Publisher == "team" && req.ChainedPostID == "p1" && req.RepliedPostID == ""
	})
}
