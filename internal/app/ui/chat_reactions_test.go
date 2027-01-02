package ui

import (
	"testing"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/ui"
)

func TestChatReactionSheetOverviewHistoryAndCustom(t *testing.T) {
	api := newStickerAPI()
	pack := stickerCatPack()
	api.packs = []network.StickerPack{pack}
	api.contents["p1"] = pack.Stickers
	api.owned = []network.StickerOwnership{{ID: "own-p1", PackID: "p1", Pack: &pack}}

	base := sampleRichChatStub()
	base.chatReactions = map[string][]network.ChatReaction{
		"m1": {
			{
				ID: "rx-heart", MessageID: "m1", Symbol: "heart", Attitude: 0,
				Sender:    &network.ChatMember{ID: "mem-carol", AccountID: "u-carol", Account: &network.Account{ID: "u-carol", Name: "carol", Nick: "Carol"}},
				CreatedAt: time.Date(2026, 12, 31, 14, 1, 0, 0, time.UTC),
			},
			{
				ID: "rx-wave", MessageID: "m1", Symbol: "cat+wave", Attitude: 1,
				Sender:    &network.ChatMember{ID: "mem-dave", AccountID: "u-dave", Account: &network.Account{ID: "u-dave", Name: "dave", Nick: "Dave"}},
				CreatedAt: time.Date(2026, 12, 31, 14, 2, 0, 0, time.UTC),
			},
		},
	}
	for i := range base.messages["r-dm"] {
		if base.messages["r-dm"][i].ID == "m1" {
			base.messages["r-dm"][i].ReactionsCount = map[string]int{"heart": 1, "cat+wave": 1}
			base.messages["r-dm"][i].ReactionsMade = map[string]bool{}
		}
	}
	src := &stickerChatSource{richChatStub: base, stickerAPI: api}
	a := NewApp(src, "https://api.solian.app")
	a.session.Token = "tok"
	a.openChat()
	tt := ui.NewTesterWith(a.View, 1200, 800, ui.TesterOptions{
		Now:  time.Date(2026, 12, 31, 14, 20, 0, 0, time.UTC),
		Dark: true,
	})
	defer tt.Close()

	pumpUntil(t, tt, "chat rooms", func() bool { return tt.HasText("Alice") })
	if err := tt.Click("Alice"); err != nil {
		t.Fatalf("open Alice room: %v", err)
	}
	pumpUntil(t, tt, "messages", func() bool { return tt.HasText("Hey! How is SolianNext coming along?") })

	// Right-click a message and open the full reaction sheet.
	if err := tt.RightClick("Hey! How is SolianNext coming along?"); err != nil {
		t.Fatalf("message context menu: %v", err)
	}
	pumpUntil(t, tt, "react menu item", func() bool { return tt.HasText(locales.React()) })
	if tt.HasText("👍 Like") || tt.HasText("❤️ Love") {
		t.Fatal("message context menu should not list quick reactions")
	}
	if err := tt.Click(locales.React()); err != nil {
		t.Fatalf("open reaction sheet: %v", err)
	}
	pumpUntil(t, tt, "reaction sheet overview", func() bool {
		return tt.HasText(locales.ReactionOverview()) && tt.HasText(locales.ReactionHistory()) &&
			tt.HasText(locales.CustomReaction()) && tt.HasText(locales.ReactionPositive()) &&
			tt.HasText(locales.ReactionNeutral()) && tt.HasText(locales.ReactionNegative()) &&
			tt.HasText(locales.CustomReactions())
	})

	// Pick a template reaction: sends its symbol and attitude, closes the sheet.
	if err := tt.Click(locales.ReactionLaugh()); err != nil {
		t.Fatalf("pick laugh reaction: %v", err)
	}
	pumpUntil(t, tt, "template reaction sent", func() bool {
		base.mu.Lock()
		defer base.mu.Unlock()
		for i, r := range base.reacted {
			if r == "m1:laugh" && i < len(base.reactedAttitudes) && base.reactedAttitudes[i] == 0 {
				return true
			}
		}
		return false
	})
	if tt.HasText(locales.ReactionOverview()) {
		t.Error("reaction sheet stayed open after picking a template reaction")
	}

	// Reopen and check the history tab with its filter chips.
	if err := tt.RightClick("Hey! How is SolianNext coming along?"); err != nil {
		t.Fatalf("message context menu again: %v", err)
	}
	if err := tt.Click(locales.React()); err != nil {
		t.Fatalf("reopen reaction sheet: %v", err)
	}
	pumpUntil(t, tt, "sheet reopened", func() bool { return tt.HasText(locales.ReactionHistory()) })
	if err := tt.Click(locales.ReactionHistory()); err != nil {
		t.Fatalf("history tab: %v", err)
	}
	pumpUntil(t, tt, "history rows", func() bool {
		return tt.HasText("Carol") && tt.HasText("Dave") && base.lastReactionSymbol == ""
	})
	tt.Click(locales.ReactionHeart())
	pumpUntil(t, tt, "history filtered", func() bool {
		base.mu.Lock()
		filtered := base.reactionListCalls >= 2 && base.lastReactionSymbol == "heart"
		base.mu.Unlock()
		return filtered && !tt.HasText("Dave")
	})
	if !tt.HasText("Carol") {
		t.Error("history lost the heart reaction after filtering")
	}

	// Custom tab picks a sticker from owned packs and sends it with an attitude.
	if err := tt.Click(locales.CustomReaction()); err != nil {
		t.Fatalf("custom tab: %v", err)
	}
	pumpUntil(t, tt, "custom sticker picker", func() bool { return tt.HasText("Cats") && tt.HasText("Wave") })
	if err := tt.Click("Wave"); err != nil {
		t.Fatalf("pick custom sticker: %v", err)
	}
	tt.Scroll(ui.Point{X: 600, Y: 480}, 0, 500)
	tt.Frame()
	if err := tt.Click(locales.AddReaction()); err != nil {
		t.Fatalf("submit custom reaction: %v", err)
	}
	pumpUntil(t, tt, "custom reaction sent", func() bool {
		base.mu.Lock()
		defer base.mu.Unlock()
		for i, r := range base.reacted {
			if r == "m1:cat+wave" && i < len(base.reactedAttitudes) && base.reactedAttitudes[i] == 1 {
				return true
			}
		}
		return false
	})
}

func TestChatRealmOverlayAvatarIsSquare(t *testing.T) {
	src := &stickerChatSource{richChatStub: sampleRichChatStub(), stickerAPI: newStickerAPI()}
	a := NewApp(src, "https://api.solian.app")
	room := network.ChatRoom{
		ID:    "r-dev",
		Name:  "Solar Dev",
		Realm: &network.Realm{ID: "realm-solar", Name: "Solar Network"},
	}
	tt := ui.NewTesterWith(func() {
		a.chatRoomAvatar(room, "", iui.AvatarLg, true)
	}, 64, 64, ui.TesterOptions{
		Now:  time.Date(2026, 12, 31, 14, 20, 0, 0, time.UTC),
		Dark: true,
	})
	defer tt.Close()
	pumpUntil(t, tt, "realm overlay avatar", func() bool {
		for _, ai := range tt.AccessAll() {
			if ai.Name == "Solar Network" && ai.Role == ui.RoleImage {
				return true
			}
		}
		return false
	})
	for _, ai := range tt.AccessAll() {
		if ai.Name != "Solar Network" || ai.Role != ui.RoleImage {
			continue
		}
		if abs32(ai.Bounds.W-20) > 0.5 || abs32(ai.Bounds.H-20) > 0.5 {
			t.Fatalf("realm overlay avatar bounds = %+v, want 20x20", ai.Bounds)
		}
		if abs32(ai.Bounds.X-30) > 0.5 || abs32(ai.Bounds.Y-30) > 0.5 {
			t.Fatalf("realm overlay avatar position = %+v, want bottom-right badge at 30,30", ai.Bounds)
		}
		return
	}
	t.Fatal("realm overlay avatar missing")
}
