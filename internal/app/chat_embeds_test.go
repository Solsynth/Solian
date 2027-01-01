package app

import (
	"context"
	"strings"
	"testing"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/ui"
)

type chatEmbedsTestStub struct {
	*richChatStub
	surveys        []network.Survey
	funds          []network.WalletFund
	fundDetail     network.WalletFundDetail
	claimedFundID  string
	calendarEvents []network.UserCalendarEvent
	calendarEvent  network.CalendarEventSummary
	pulsarCols     []network.PulsarCollection
	locResults     []network.LocationSearchResult
	createdPosts   []network.CreatePostRequest
}

func (s *chatEmbedsTestStub) CreatePost(ctx context.Context, req network.CreatePostRequest) (network.Post, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.createdPosts = append(s.createdPosts, req)
	return network.Post{ID: "p-new", Content: req.Content}, nil
}

func (s *chatEmbedsTestStub) ListMySurveys(ctx context.Context, publisher string, offset, take int) (network.SurveyPage, error) {
	return network.SurveyPage{Surveys: s.surveys, Total: len(s.surveys)}, nil
}

func (s *chatEmbedsTestStub) ListWalletFunds(ctx context.Context, offset, take int) ([]network.WalletFund, error) {
	return s.funds, nil
}

func (s *chatEmbedsTestStub) GetWalletFund(ctx context.Context, id string) (network.WalletFundDetail, error) {
	return s.fundDetail, nil
}

func (s *chatEmbedsTestStub) CreateFund(ctx context.Context, in network.CreateFundInput) (network.WalletFundDetail, error) {
	return network.WalletFundDetail{
		WalletFund: network.WalletFund{
			ID:          "fund-created",
			Currency:    in.Currency,
			TotalAmount: in.TotalAmount,
			Message:     in.Message,
		},
	}, nil
}

func (s *chatEmbedsTestStub) ReceiveFund(ctx context.Context, fundID string) (network.Transaction, error) {
	s.claimedFundID = fundID
	return network.Transaction{ID: "tx-claim"}, nil
}

func (s *chatEmbedsTestStub) ContributeFund(ctx context.Context, fundID string, amount float64) (network.Transaction, error) {
	return network.Transaction{ID: "tx-contrib"}, nil
}

func (s *chatEmbedsTestStub) ListCalendarEvents(ctx context.Context, accountID string, startTime, endTime *time.Time, query string, tags []string, offset, take int) (network.CalendarEventPage, error) {
	return network.CalendarEventPage{Events: s.calendarEvents, Total: len(s.calendarEvents)}, nil
}

func (s *chatEmbedsTestStub) ListPulsarCollections(ctx context.Context, q network.PulsarCollectionQuery) ([]network.PulsarCollection, int, error) {
	return s.pulsarCols, len(s.pulsarCols), nil
}

func (s *chatEmbedsTestStub) SearchLocations(ctx context.Context, query string, limit int) ([]network.LocationSearchResult, error) {
	return s.locResults, nil
}

func (s *chatEmbedsTestStub) GetSurvey(ctx context.Context, id string) (network.SurveySummary, error) {
	for _, sv := range s.surveys {
		if sv.ID == id {
			qs := make([]any, len(sv.Questions))
			for i, q := range sv.Questions {
				qs[i] = q
			}
			return network.SurveySummary{
				ID:          sv.ID,
				Title:       sv.Title,
				Description: sv.Description,
				Questions:   qs,
			}, nil
		}
	}
	return network.SurveySummary{ID: id, Title: "Fallback Survey"}, nil
}

func (s *chatEmbedsTestStub) GetFund(ctx context.Context, id string) (network.WalletFund, error) {
	return s.fundDetail.WalletFund, nil
}

func (s *chatEmbedsTestStub) GetCalendarEvent(ctx context.Context, id string) (network.CalendarEventSummary, error) {
	return s.calendarEvent, nil
}

func TestChatComposerFeaturesTabAndEmbedPickers(t *testing.T) {
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	rating := 9
	me := network.CurrentAccount{ID: "u-me", Name: "me", Nick: "Me"}
	base := &richChatStub{
		rooms: []network.ChatRoom{
			{ID: "r-plain", Name: "General", Type: network.ChatRoomTypeGroup},
			{ID: "r-e2ee", Name: "Secret", Type: network.ChatRoomTypeDirect, EncryptionMode: 1},
		},
		messages: map[string][]network.ChatMessage{
			"r-plain": {
				{
					ID:        "m-1",
					RoomID:    "r-plain",
					Type:      "text",
					Content:   "Welcome",
					CreatedAt: now.Add(-time.Minute),
					Sender:    &network.ChatMember{ID: "mem-1", AccountID: "u-alice", Nick: "Alice"},
				},
			},
		},
	}
	src := &chatEmbedsTestStub{
		richChatStub: base,
		surveys: []network.Survey{
			{ID: "sv-1", Title: "Weekend Poll", Description: "Where to go?"},
		},
		funds: []network.WalletFund{
			{ID: "f-1", Currency: "sun", TotalAmount: 50, Message: "Lunch Red Envelope", Status: 0},
		},
		fundDetail: network.WalletFundDetail{
			WalletFund: network.WalletFund{ID: "f-1", Currency: "sun", TotalAmount: 50, Message: "Lunch Red Envelope", Status: 0},
		},
		calendarEvents: []network.UserCalendarEvent{
			{ID: "ev-1", Title: "Release Day", StartTime: now.Add(48 * time.Hour)},
		},
		calendarEvent: network.CalendarEventSummary{
			ID:        "ev-1",
			Title:     "Release Day",
			StartTime: now.Add(48 * time.Hour),
			Account:   &network.Account{ID: "u-me", Name: "me"},
		},
		pulsarCols: []network.PulsarCollection{
			{
				ID:     "col-1",
				Name:   "Played Games",
				Domain: "game",
				Items: []network.PulsarCollectionItem{
					{
						ID:        "it-1",
						CatalogID: "cat-1",
						Status:    "completed",
						Rating:    &rating,
						Note:      "Masterpiece soundtrack!",
						CatalogItem: &network.PulsarCatalogItem{
							ID:     "cat-1",
							Domain: "game",
							Title:  "Hollow Knight",
						},
					},
				},
			},
		},
	}

	app := NewApp(src, "https://solian.example")
	app.session.token = "tok"
	app.session.me.Set(&me)
	app.openChat()

	tt := ui.NewTesterWith(app.View, 1280, 820, ui.TesterOptions{Now: now})
	defer tt.Close()

	pumpUntil(t, tt, "rooms loaded", func() bool {
		return tt.HasText("General") && tt.HasText("Secret")
	})
	if err := tt.Click("General"); err != nil {
		t.Fatalf("select General room: %v", err)
	}
	pumpUntil(t, tt, "room loaded", func() bool {
		return tt.HasText("Welcome")
	})

	// Open composer '+' drawer -> first tab is "Features" with Solian's 5 feature tiles.
	if err := tt.Click(locales.MoreOptions()); err != nil {
		t.Fatalf("click '+': %v", err)
	}
	pumpUntil(t, tt, "features tab tiles visible", func() bool {
		return tt.HasText(locales.ChatComposerFeatures()) &&
			tt.HasText(locales.EmbedSurvey()) &&
			tt.HasText(locales.Fund()) &&
			tt.HasText(locales.Location()) &&
			tt.HasText(locales.CalendarEvent()) &&
			tt.HasText(locales.PulsarWorkStatuses())
	})
	settleMotion(tt)

	// 1. Pick Survey embed
	if err := tt.Click(locales.EmbedSurvey()); err != nil {
		t.Fatalf("click Survey tile: %v", err)
	}
	pumpUntil(t, tt, "survey picker loaded", func() bool {
		return tt.HasText("Weekend Poll")
	})
	settleMotion(tt)
	if err := tt.Click("Weekend Poll"); err != nil {
		t.Fatalf("pick survey: %v", err)
	}
	pumpUntil(t, tt, "survey picker closed", func() bool {
		return !tt.HasText("Weekend Poll")
	})
	settleMotion(tt)

	// 2. Pick Work Status embed
	if err := tt.Click(locales.PulsarWorkStatuses()); err != nil {
		t.Fatalf("click Work Statuses tile: %v", err)
	}
	pumpUntil(t, tt, "work status picker loaded", func() bool {
		return tt.HasText("Hollow Knight")
	})
	settleMotion(tt)
	if err := tt.Click("Hollow Knight"); err != nil {
		t.Fatalf("pick work status: %v", err)
	}
	pumpUntil(t, tt, "work status banner shown", func() bool {
		return tt.HasText("Hollow Knight · completed")
	})
	settleMotion(tt)

	// 3. Send embed-only message (draft is empty)
	if err := tt.Click(locales.ChatSend()); err != nil {
		t.Fatalf("click Send: %v", err)
	}
	pumpUntil(t, tt, "message sent with embeds", func() bool {
		base.mu.Lock()
		defer base.mu.Unlock()
		return len(base.sent) == 1
	})

	base.mu.Lock()
	sentReq := base.sent[0]
	base.mu.Unlock()
	if len(sentReq.Embeds) != 2 {
		t.Fatalf("sent embeds = %#v, want 2", sentReq.Embeds)
	}
	if sentReq.Embeds[0]["type"] != "survey" || sentReq.Embeds[0]["id"] != "sv-1" {
		t.Fatalf("embed[0] = %#v, want survey sv-1", sentReq.Embeds[0])
	}
	if sentReq.Embeds[1]["type"] != "work_status" || sentReq.Embeds[1]["title"] != "Hollow Knight" {
		t.Fatalf("embed[1] = %#v, want work_status Hollow Knight", sentReq.Embeds[1])
	}

	// Verify Location tile is hidden in an E2EE room.
	if err := tt.Click("Secret"); err != nil {
		t.Fatalf("select E2EE room: %v", err)
	}
	pumpUntil(t, tt, "E2EE room active", func() bool {
		return tt.HasText(locales.ChatEmptyMessages())
	})
	if err := tt.Click(locales.MoreOptions()); err != nil {
		t.Fatalf("expand composer in E2EE room: %v", err)
	}
	pumpUntil(t, tt, "features tab in E2EE room", func() bool {
		return tt.HasText(locales.EmbedSurvey()) && tt.HasText(locales.Fund())
	})
	if tt.HasText(locales.Location()) {
		t.Fatal("Location tile should be hidden in E2EE room")
	}
}

func TestChatMessageEmbedsRenderingAndInteractions(t *testing.T) {
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	me := network.CurrentAccount{ID: "u-me", Name: "me", Nick: "Me"}
	base := &richChatStub{
		rooms: []network.ChatRoom{
			{ID: "r-emb", Name: "Embeds Room", Type: network.ChatRoomTypeGroup},
		},
		messages: map[string][]network.ChatMessage{
			"r-emb": {
				{
					ID:        "m-emb",
					RoomID:    "r-emb",
					Type:      "text",
					Content:   "Here are all embeds",
					CreatedAt: now.Add(-time.Minute),
					Sender:    &network.ChatMember{ID: "mem-1", AccountID: "u-alice", Nick: "Alice"},
					Meta: map[string]any{
						"embeds": []any{
							map[string]any{"type": "link", "url": "https://solian.app/docs", "title": "Solian Docs"},
							map[string]any{"type": "fund", "id": "f-1"},
							map[string]any{"type": "location", "name": "Tokyo Tower", "address": "Minato, Tokyo", "wkt": "POINT (139.7454 35.6586)"},
							map[string]any{"type": "calendar_event", "id": "ev-1"},
							map[string]any{"type": "work_status", "title": "Celeste", "status": "completed", "rating": 10, "note": "Climbing the mountain was unforgettable."},
						},
					},
				},
			},
		},
	}
	src := &chatEmbedsTestStub{
		richChatStub: base,
		fundDetail: network.WalletFundDetail{
			WalletFund: network.WalletFund{
				ID:          "f-1",
				Currency:    "sun",
				TotalAmount: 100,
				Message:     "Celebration Gift",
				Status:      0,
			},
		},
		calendarEvent: network.CalendarEventSummary{
			ID:        "ev-1",
			Title:     "New Year Meetup",
			StartTime: now.Add(72 * time.Hour),
			Account:   &network.Account{ID: "u-alice", Name: "alice"},
		},
	}

	app := NewApp(src, "https://solian.example")
	app.session.token = "tok"
	app.session.me.Set(&me)
	app.openChat()

	tt := ui.NewTesterWith(app.View, 1280, 900, ui.TesterOptions{Now: now})
	defer tt.Close()

	pumpUntil(t, tt, "embeds room listed", func() bool {
		return tt.HasText("Embeds Room")
	})
	if err := tt.Click("Embeds Room"); err != nil {
		t.Fatalf("select Embeds Room: %v", err)
	}

	// All embed cards should render inside the chat message bubble.
	pumpUntil(t, tt, "chat embeds rendered", func() bool {
		return tt.HasText("Solian Docs") &&
			tt.HasText("Celebration Gift") &&
			tt.HasText("Tokyo Tower") &&
			tt.HasText("New Year Meetup") &&
			tt.HasText("Celeste")
	})

	// Clicking Fund embed opens Fund Envelope dialog and lets user Claim.
	if err := tt.Click("Celebration Gift"); err != nil {
		t.Fatalf("click fund embed: %v", err)
	}
	pumpUntil(t, tt, "fund detail dialog open", func() bool {
		return tt.HasText(locales.FundDetails()) && tt.HasText(locales.EmbedFundClaim())
	})
	if err := tt.Click(locales.EmbedFundClaim()); err != nil {
		t.Fatalf("click Claim: %v", err)
	}
	pumpUntil(t, tt, "fund claimed", func() bool {
		return src.claimedFundID == "f-1"
	})
	if err := tt.Click(locales.Close()); err != nil {
		t.Fatalf("close fund dialog: %v", err)
	}
	pumpUntil(t, tt, "fund dialog closed", func() bool {
		return !tt.HasText(locales.EmbedFundClaim())
	})

	// Clicking Location embed opens Location Detail dialog with parsed coordinates.
	if err := tt.Click("Tokyo Tower"); err != nil {
		t.Fatalf("click location embed: %v", err)
	}
	pumpUntil(t, tt, "location detail dialog open", func() bool {
		return tt.HasText("35.658600") && tt.HasText("139.745400") && tt.HasText(locales.EmbedOpenMap())
	})
	if err := tt.Click(locales.Close()); err != nil {
		t.Fatalf("close location dialog: %v", err)
	}
	pumpUntil(t, tt, "location dialog closed", func() bool {
		return !tt.HasText("35.658600")
	})

	// Clicking Work Status embed without catalog_id opens the Note dialog.
	if err := tt.Click("Celeste"); err != nil {
		t.Fatalf("click work status embed: %v", err)
	}
	pumpUntil(t, tt, "work status note dialog open", func() bool {
		return tt.HasText(locales.PulsarNote()) &&
			strings.Contains(strings.Join(tt.Texts(), " "), "Climbing the mountain was unforgettable.")
	})
}

func TestPostComposerSharedEmbeds(t *testing.T) {
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	me := network.CurrentAccount{ID: "u-me", Name: "me", Nick: "Me"}
	base := &richChatStub{}
	src := &chatEmbedsTestStub{
		richChatStub: base,
		surveys: []network.Survey{
			{ID: "sv-post-1", Title: "Post Poll", Description: "Pick one"},
		},
	}

	app := NewApp(src, "https://solian.example")
	app.session.token = "tok"
	app.session.me.Set(&me)

	tt := ui.NewTesterWith(app.View, 1280, 900, ui.TesterOptions{Now: now})
	defer tt.Close()

	// Open Moment composer overlay via the compose FAB menu.
	if err := tt.Click(locales.Compose()); err != nil {
		t.Fatalf("click compose FAB: %v", err)
	}
	pumpUntil(t, tt, "compose menu open", func() bool {
		return tt.HasText(locales.ComposeOptionPost())
	})
	settleMotion(tt)
	if err := tt.Click(locales.ComposeOptionPost()); err != nil {
		t.Fatalf("click Post option: %v", err)
	}
	pumpUntil(t, tt, "moment composer open", func() bool {
		return tt.HasText(locales.ComposePublish())
	})
	settleMotion(tt)

	// Open shared Features panel from the rich text toolbar.
	if err := tt.Click(locales.ChatComposerFeatures()); err != nil {
		t.Fatalf("click Features toolbar action: %v", err)
	}
	pumpUntil(t, tt, "shared features panel visible", func() bool {
		return tt.HasText(locales.EmbedSurvey()) &&
			tt.HasText(locales.Fund()) &&
			tt.HasText(locales.Location()) &&
			tt.HasText(locales.CalendarEvent()) &&
			tt.HasText(locales.PulsarWorkStatuses())
	})
	settleMotion(tt)

	// Pick Survey via the shared picker modal.
	if err := tt.Click(locales.EmbedSurvey()); err != nil {
		t.Fatalf("click Survey tile: %v", err)
	}
	pumpUntil(t, tt, "survey picker loaded", func() bool {
		return tt.HasText("Post Poll")
	})
	settleMotion(tt)
	if err := tt.Click("Post Poll"); err != nil {
		t.Fatalf("pick survey: %v", err)
	}
	pumpUntil(t, tt, "shared embed banner visible in post composer", func() bool {
		return !tt.HasText("Post Poll") && tt.HasText(locales.EmbedSurvey())
	})
	settleMotion(tt)

	// Publish embed-only post.
	if err := tt.Click(locales.ComposePublish()); err != nil {
		t.Fatalf("click Publish: %v", err)
	}
	pumpUntil(t, tt, "post published with embed", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.createdPosts) == 1
	})

	src.mu.Lock()
	req := src.createdPosts[0]
	src.mu.Unlock()
	if len(req.Embeds) != 1 || req.Embeds[0]["type"] != "survey" || req.Embeds[0]["id"] != "sv-post-1" {
		t.Fatalf("CreatePostRequest.Embeds = %#v, want survey sv-post-1", req.Embeds)
	}
}
