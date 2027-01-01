package app

import (
	"context"
	"sync"
	"testing"
	"time"

	"solian/internal/network"
	"solian/locales"
)

type postActionsTestSource struct {
	*extendedSource
	mu      sync.Mutex
	deleted []string
}

func (s *postActionsTestSource) DeletePost(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deleted = append(s.deleted, id)
	return nil
}

func (s *postActionsTestSource) UpdatePost(ctx context.Context, id string, req network.CreatePostRequest) (network.Post, error) {
	return network.Post{ID: id, Title: req.Title, Description: req.Description, Content: req.Content, Type: req.Type}, nil
}

func TestPostMenuReplyForwardAndChainCompose(t *testing.T) {
	post := makePost("p1", "Reply target", "Body of target", 5*time.Minute)
	base := &fakeSource{}
	base.setTimeline(func(network.TimelineQuery) (network.TimelinePage, error) {
		return network.TimelinePage{Items: timelineEventsOf([]network.Post{post})}, nil
	})
	src := &extendedSource{fakeSource: base}
	app, tt := newTestApp(src, 1280, 820)
	defer tt.Close()
	app.session.me.Set(&network.CurrentAccount{ID: "acc-p1", Name: "icat", Nick: "iCat"})

	pumpUntil(t, tt, "post loaded", func() bool { return tt.HasText("Reply target") })

	publish := func(menuItem, targetText, body string) network.CreatePostRequest {
		t.Helper()
		if err := tt.RightClick("Reply target"); err != nil {
			t.Fatalf("open post menu: %v", err)
		}
		if err := tt.ChooseMenuItem(menuItem); err != nil {
			t.Fatalf("choose %q: %v", menuItem, err)
		}
		pumpUntil(t, tt, "composer with target", func() bool {
			return tt.HasText(targetText) && tt.HasText(locales.ComposeBodyLabel())
		})
		if err := tt.Focus(locales.ComposeBodyLabel()); err != nil {
			t.Fatalf("focus compose body: %v", err)
		}
		tt.Type(body)
		src.mu.Lock()
		count := len(src.createdPosts)
		src.mu.Unlock()
		if err := tt.Click(locales.ComposePublish()); err != nil {
			t.Fatalf("publish %q: %v", menuItem, err)
		}
		pumpUntil(t, tt, "created post", func() bool {
			src.mu.Lock()
			defer src.mu.Unlock()
			return len(src.createdPosts) > count
		})
		req, _ := src.lastCreatedPost()
		pumpUntil(t, tt, "composer closed", func() bool {
			return !tt.HasText(locales.ComposeMomentTitle())
		})
		return req
	}

	reply := publish(locales.Reply(), locales.PostReplyingTo()+" iCat", "reply text")
	if reply.RepliedPostID != "p1" || reply.ForwardedPostID != "" || reply.ChainedPostID != "" || reply.Content != "reply text" {
		t.Fatalf("reply request = %+v", reply)
	}
	forward := publish(locales.Forward(), locales.PostForwardingTo()+" iCat", "forward text")
	if forward.ForwardedPostID != "p1" || forward.RepliedPostID != "" || forward.ChainedPostID != "" {
		t.Fatalf("forward request = %+v", forward)
	}
	chain := publish(locales.ChainPost(), locales.PostChainingTo()+" iCat", "chain text")
	if chain.ChainedPostID != "p1" || chain.RepliedPostID != "" || chain.ForwardedPostID != "" {
		t.Fatalf("chain request = %+v", chain)
	}
}

func TestPostDetailQuickReply(t *testing.T) {
	post := makePost("p1", "Detail post", "Body of detail", 5*time.Minute)
	base := &fakeSource{}
	base.setTimeline(func(network.TimelineQuery) (network.TimelinePage, error) {
		return network.TimelinePage{Items: timelineEventsOf([]network.Post{post})}, nil
	})
	src := &extendedSource{fakeSource: base}
	_, tt := newTestApp(src, 1510, 949)
	defer tt.Close()

	pumpUntil(t, tt, "post loaded", func() bool { return tt.HasText("Detail post") })
	if err := tt.Click("Post by iCat: Detail post"); err != nil {
		t.Fatalf("open detail pane: %v", err)
	}
	pumpUntil(t, tt, "detail quick reply", func() bool {
		return tt.HasText(locales.PostDetails()) && tt.HasText(locales.PostQuickReply())
	})
	if err := tt.Focus(locales.PostQuickReply()); err != nil {
		t.Fatalf("focus quick reply: %v", err)
	}
	tt.Type("quick reply text")
	tt.Frame()
	if err := tt.Click(locales.Send()); err != nil {
		t.Fatalf("send quick reply: %v", err)
	}
	pumpUntil(t, tt, "quick reply posted", func() bool {
		req, ok := src.lastCreatedPost()
		return ok && req.RepliedPostID == "p1" && req.Content == "quick reply text"
	})
	pumpUntil(t, tt, "quick reply shown", func() bool { return tt.HasText("quick reply text") })
}

func TestOwnPostDeleteConfirmation(t *testing.T) {
	post := makePost("p1", "Own post", "Body of own post", 5*time.Minute)
	base := &fakeSource{}
	base.setTimeline(func(network.TimelineQuery) (network.TimelinePage, error) {
		return network.TimelinePage{Items: timelineEventsOf([]network.Post{post})}, nil
	})
	src := &postActionsTestSource{extendedSource: &extendedSource{fakeSource: base}}
	app, tt := newTestApp(src, 1280, 820)
	defer tt.Close()
	app.session.me.Set(&network.CurrentAccount{ID: "acc-p1", Name: "icat", Nick: "iCat"})

	pumpUntil(t, tt, "own post loaded", func() bool { return tt.HasText("Own post") })
	if err := tt.RightClick("Own post"); err != nil {
		t.Fatalf("open post menu: %v", err)
	}
	if err := tt.ChooseMenuItem(locales.Delete()); err != nil {
		t.Fatalf("choose delete: %v", err)
	}
	pumpUntil(t, tt, "delete confirmation", func() bool { return tt.HasText(locales.DeletePostHint()) })
	if err := tt.Click(locales.Delete()); err != nil {
		t.Fatalf("confirm delete: %v", err)
	}
	pumpUntil(t, tt, "post deleted", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.deleted) == 1 && src.deleted[0] == "p1" && tt.HasText(locales.PostDeleted())
	})
}
