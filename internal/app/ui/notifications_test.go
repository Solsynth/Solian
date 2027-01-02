package ui

import (
	"slices"
	"testing"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	"src.solsynth.dev/islandui/iuf/ui"
)

func TestNotificationTopicIconsMetaAndFileURL(t *testing.T) {
	for _, tc := range []struct {
		topic string
		want  iui.Icon
	}{
		{"post.replies", iui.GlyphIcon(icons.MaterialReply)},
		{"wallet.transactions", iui.GlyphIcon(icons.MaterialAccountBalanceWallet)},
		{"relationships.friends.request", iui.GlyphIcon(icons.MaterialPersonAdd)},
		{"invites.chat", iui.GlyphIcon(icons.MaterialChat)},
		{"invites.realm", iui.GlyphIcon(icons.MaterialDomain)},
		{"auth.login", iui.GlyphIcon(icons.MaterialLogin)},
		{"posts.new", iui.GlyphIcon(icons.MaterialPostAdd)},
		{"wallet.orders.paid", iui.GlyphIcon(icons.MaterialShoppingBag)},
		{"posts.reactions.new", iui.GlyphIcon(icons.MaterialAddReaction)},
		{"some.unknown.topic", iui.GlyphIcon(icons.MaterialNotifications)},
	} {
		if got := notificationTopicIcon(tc.topic); got != tc.want {
			t.Errorf("notificationTopicIcon(%q) = %+v, want %+v", tc.topic, got, tc.want)
		}
	}

	meta := map[string]any{
		"action_uri": " /dashboard ",
		"pfp":        " file-1 ",
		"images":     []any{" img-1 ", "", "https://example.com/pic.png"},
	}
	if got := notificationMetaString(meta, "action_uri"); got != "/dashboard" {
		t.Errorf("action_uri = %q, want /dashboard", got)
	}
	if got := notificationMetaString(meta, "pfp"); got != "file-1" {
		t.Errorf("pfp = %q, want file-1", got)
	}
	if got := notificationMetaStrings(meta, "images"); !slices.Equal(got, []string{"img-1", "https://example.com/pic.png"}) {
		t.Errorf("images = %q", got)
	}
	if got := notificationMetaStrings(map[string]any{"images": []string{"a", " b "}}, "images"); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("images []string = %q", got)
	}

	const server = "https://api.solian.app"
	if got, want := notificationFileURL(server, "file-1"), server+"/drive/files/file-1"; got != want {
		t.Errorf("file URL = %q, want %q", got, want)
	}
	if got := notificationFileURL(server, "https://cdn.example.com/a.png"); got != "https://cdn.example.com/a.png" {
		t.Errorf("absolute file URL = %q", got)
	}
	if got := notificationFileURL(server, "/drive/files/file-2"); got != server+"/drive/files/file-2" {
		t.Errorf("relative file URL = %q", got)
	}
}

func TestNotificationsDialogIconsAttachmentsAndRedirect(t *testing.T) {
	viewed := testNow.Add(-time.Minute)
	src := &extendedSource{
		fakeSource: &fakeSource{},
		notifications: []network.Notification{
			{
				ID:        "n1",
				Topic:     "post.replies",
				Title:     "New reply",
				Subtitle:  "Alice replied",
				Body:      "Alice replied to your post",
				CreatedAt: testNow.Add(-time.Minute),
				ViewedAt:  &viewed,
				Meta: map[string]any{
					"images": []any{"http://127.0.0.1:1/a.png", "http://127.0.0.1:1/b.png"},
				},
			},
			{
				ID:        "n2",
				Topic:     "wallet.orders.paid",
				Title:     "Order paid",
				Body:      "Your order is ready",
				CreatedAt: testNow.Add(-2 * time.Minute),
				Meta:      map[string]any{"action_uri": "/dashboard"},
			},
		},
	}
	app, tt := newTestApp(src, 1280, 800)
	defer tt.Close()
	pumpUntil(t, tt, "app ready", func() bool { return tt.HasText(locales.NavExplore()) })

	app.realtime.notifUnread.Set(1)
	app.openNotifications()
	pumpUntil(t, tt, "notifications dialog", func() bool {
		return tt.HasText("New reply") &&
			tt.HasText("Alice replied") &&
			tt.HasText("Alice replied to your post") &&
			tt.HasText("Order paid") &&
			tt.HasText(locales.NotificationsMarkAllRead())
	})
	settleMotion(tt)
	// Fetching marks the returned notifications viewed on the server, so the
	// unread badge is reconciled without a per-row action.
	if got := app.realtime.notifUnread.Get(); got != 0 {
		t.Errorf("unread badge = %d, want 0 after fetch", got)
	}

	if !tt.HasText(string(icons.MaterialReply)) {
		t.Errorf("reply topic glyph not rendered; texts = %q", tt.Texts())
	}
	thumbs := 0
	for _, ai := range tt.AccessAll() {
		if ai.Role == ui.RoleImage && ai.UnclippedBounds.W == 80 && ai.UnclippedBounds.H == 80 {
			thumbs++
		}
	}
	if thumbs != 2 {
		t.Errorf("attachment thumbnails = %d, want 2", thumbs)
	}

	// Marking all read calls the bulk endpoint without redirecting or closing.
	if err := tt.Click(locales.NotificationsMarkAllRead()); err != nil {
		t.Fatalf("mark all notifications read: %v", err)
	}
	pumpUntil(t, tt, "notifications marked read", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return src.markAllNotificationsRead == 1 &&
			app.notices.dialogOpen.Get() && app.nav.Router.Path() == pathExplore
	})

	// Tapping a tile with action_uri routes in-app and dismisses the dialog.
	if err := tt.Click("Order paid"); err != nil {
		t.Fatalf("click notification: %v", err)
	}
	pumpUntil(t, tt, "notification redirect", func() bool {
		return app.nav.Router.Path() == pathDashboard && !app.notices.dialogOpen.Get() && !tt.HasText("Order paid")
	})
}

func TestNotificationsDialogOpensExternalActionURI(t *testing.T) {
	src := &extendedSource{
		fakeSource: &fakeSource{},
		notifications: []network.Notification{{
			ID:        "n2",
			Topic:     "wallet.transactions",
			Title:     "Payment received",
			Body:      "+10.00",
			CreatedAt: testNow.Add(-2 * time.Minute),
			Meta:      map[string]any{"action_uri": "https://example.com/receipt"},
		}},
	}
	app, tt := newTestApp(src, 1280, 800)
	defer tt.Close()
	pumpUntil(t, tt, "app ready", func() bool { return tt.HasText(locales.NavExplore()) })

	app.openNotifications()
	pumpUntil(t, tt, "notifications dialog", func() bool { return tt.HasText("Payment received") })
	settleMotion(tt)
	if err := tt.Click("Payment received"); err != nil {
		t.Fatalf("click notification: %v", err)
	}
	pumpUntil(t, tt, "external URL opened", func() bool {
		return slices.Contains(tt.OpenedURLs(), "https://example.com/receipt") &&
			!app.notices.dialogOpen.Get()
	})
}
