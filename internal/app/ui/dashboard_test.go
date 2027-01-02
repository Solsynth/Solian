package ui

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/ui"
)

type fakeDashboardSource struct {
	*extendedSource
	checkIn       *network.CheckInResult
	checkInAfter  *network.CheckInResult
	fortune       network.FortuneSaying
	countdowns    []network.EventCountdownItem
	friends       []network.FriendOverviewItem
	notifUnread   int
	weather       network.WeatherSnapshot
	weatherFail   atomic.Bool
	chatSummaries map[string]network.ChatSummary
}

func (f *fakeDashboardSource) GetCheckInResultToday(ctx context.Context) (*network.CheckInResult, error) {
	return f.checkIn, nil
}

func (f *fakeDashboardSource) CheckIn(ctx context.Context) (*network.CheckInResult, error) {
	if f.checkInAfter != nil {
		f.checkIn = f.checkInAfter
		return f.checkInAfter, nil
	}
	return f.checkIn, nil
}

func (f *fakeDashboardSource) GetRandomFortuneSaying(ctx context.Context) (network.FortuneSaying, error) {
	return f.fortune, nil
}

func (f *fakeDashboardSource) ListEventCountdowns(ctx context.Context, includeNotableDays bool) ([]network.EventCountdownItem, error) {
	return f.countdowns, nil
}

func (f *fakeDashboardSource) ListFriendsOverview(ctx context.Context, includeOffline bool) ([]network.FriendOverviewItem, error) {
	return f.friends, nil
}

func (f *fakeDashboardSource) GetNotificationUnreadCount(ctx context.Context) (int, error) {
	return f.notifUnread, nil
}

func (f *fakeDashboardSource) FetchWeather(ctx context.Context) (network.WeatherSnapshot, error) {
	if f.weatherFail.Load() {
		return network.WeatherSnapshot{}, errors.New("network down")
	}
	return f.weather, nil
}

func (f *fakeDashboardSource) GetChatSummary(ctx context.Context) (map[string]network.ChatSummary, error) {
	return f.chatSummaries, nil
}

func newTestDashboardSource(now time.Time) *fakeDashboardSource {
	base := &extendedSource{
		fakeSource: &fakeSource{
			featured: []network.Post{
				{
					ID:        "fp-1",
					Title:     "更新预告：2026 年终总结",
					Content:   "目前已完成部分总字数约4.4k，将于12月31日晚间正式公开发布于 ScophireSpace 发布地址在 https://blog.scophire.space/posts/2026/2026-summary （发布前访问将显示 404）这是一段足够长用来触发截断提示的正文内容，确保测试能覆盖截断提示条的渲染。",
					CreatedAt: now.Add(-24 * time.Hour),
					Publisher: &network.Publisher{ID: "p1", Name: "bluewhaletech", Nick: "BluewhaleTech"},
				},
				{
					ID:        "fp-2",
					Title:     "Second Featured Post",
					Content:   "Short second post body.",
					CreatedAt: now.Add(-2 * time.Hour),
					Publisher: &network.Publisher{ID: "p2", Name: "second", Nick: "SecondAuthor"},
				},
			},
		},
		notifications: []network.Notification{
			{
				ID:        "n-1",
				Topic:     "auth.login",
				Title:     "检测到新登录",
				Body:      "您的账户已在名为 LittleSheeps-MacBook-Pro.local 的设备上登录",
				CreatedAt: now.Add(-30 * time.Minute),
			},
		},
		rooms: []network.ChatRoom{
			{ID: "r-old", Name: "Older Room"},
			{ID: "r-new", Name: "GoatCraft Pigeon"},
		},
	}

	return &fakeDashboardSource{
		extendedSource: base,
		checkIn: &network.CheckInResult{
			ID:    "ci-1",
			Level: 4,
			Tips: []network.FortuneTip{
				{IsPositive: true, Title: "宜摸鱼"},
				{IsPositive: true, Title: "宜熬夜"},
				{IsPositive: false, Title: "忌开会"},
				{IsPositive: false, Title: "忌较真"},
			},
			FortuneReport: &network.CheckInFortuneReport{
				Version:        2,
				Summary:        "元旦前最后一天，摸鱼也算正经事",
				LuckyColor:     "奶白色",
				LuckyTime:      "下午四点",
				LuckyDirection: "东南",
				LuckyAction:    "把明天要用的东西提前摆到桌上",
				AvoidAction:    "下午三点后还硬啃复杂报表",
			},
		},
		fortune: network.FortuneSaying{
			Content: "读书不觉已春深，一寸光阴一寸金。",
			Source:  "白鹿洞二首·其一",
		},
		countdowns: []network.EventCountdownItem{
			{
				EventType: network.EventCountdownNotableDay,
				Title:     "2027年元旦",
				StartTime: now.Add(35*time.Minute + 28*time.Second),
				EndTime:   now.Add(24 * time.Hour),
			},
		},
		friends: []network.FriendOverviewItem{
			{Account: network.Account{ID: "f1", Name: "bluepants", Nick: "BluePants"}, Status: network.AccountStatus{IsOnline: true}},
			{Account: network.Account{ID: "f2", Name: "bluewhale", Nick: "Bluewhale"}, Status: network.AccountStatus{IsOnline: true}},
			{Account: network.Account{ID: "f3", Name: "longyuan", Nick: "龙渊不吃鱼"}, Status: network.AccountStatus{IsOnline: true}},
		},
		notifUnread: 2,
		weather: network.WeatherSnapshot{
			LocationLabel:       "Shanghai, China",
			Temperature:         14,
			ApparentTemperature: 12,
			Humidity:            65,
			WindSpeed:           11,
			WeatherCode:         1,
			IsDay:               false,
			Daily: []network.DailyForecast{
				{Date: now, WeatherCode: 1, TempMax: 17, TempMin: 8},
			},
		},
		chatSummaries: map[string]network.ChatSummary{
			"r-old": {
				UnreadCount: 0,
				LastMessage: &network.ChatMessage{
					Content:   "old msg",
					CreatedAt: now.Add(-50 * time.Minute),
					Sender:    &network.ChatMember{Account: &network.Account{Nick: "iCat"}},
				},
			},
			"r-new": {
				UnreadCount: 1,
				LastMessage: &network.ChatMessage{
					Content:   "你这要挖到哪",
					CreatedAt: now.Add(-13 * time.Minute),
					Sender:    &network.ChatMember{Account: &network.Account{Nick: "龙渊不吃鱼"}},
				},
			},
		},
	}
}

func TestDashboardFullCardsAndInteractions(t *testing.T) {
	now := time.Date(2026, 12, 31, 23, 24, 30, 0, time.FixedZone("CST", 8*3600))
	src := newTestDashboardSource(now)
	src.weatherFail.Store(true)

	app := NewApp(src, "https://api.solian.app")
	app.EnableSessionPersistence(filepath.Join(t.TempDir(), "session.json"))
	app.session.Me.Set(&network.CurrentAccount{ID: "u1", Name: "icat", Nick: "iCat"})
	app.replaceRoute(pathDashboard)

	tt := ui.NewTesterWith(app.View, 1510, 949, ui.TesterOptions{
		Now:  now,
		Dark: true,
	})
	defer tt.Close()

	// All 8 Solian dashboard cards + ClockCard + Countdown pill render.
	pumpUntil(t, tt, "dashboard all 8 cards", func() bool {
		return tt.HasText("23:24") &&
			tt.HasText("2027年元旦") &&
			tt.HasText("元旦前最后一天，摸鱼也算正经事") &&
			tt.HasText("读书不觉已春深，一寸光阴一寸金。") &&
			tt.HasText("更新预告：2026 年终总结") &&
			tt.HasText("BluePants") &&
			tt.HasText("检测到新登录") &&
			tt.HasText("GoatCraft Pigeon") &&
			tt.HasText("奶白色") &&
			tt.HasText(locales.WeatherLoadFailed())
	})

	// Retry weather succeeds and shows loaded temperature & location.
	src.weatherFail.Store(false)
	if err := tt.Click(locales.Retry()); err != nil {
		t.Fatalf("click weather retry: %v", err)
	}
	pumpUntil(t, tt, "weather loaded after retry", func() bool {
		return tt.HasText("14°") && tt.HasText("Shanghai, China")
	})

	// Featured posts carousel arrows page to the second post.
	if err := tt.Click(locales.ScrollFeaturedNext()); err != nil {
		t.Fatalf("click next featured post: %v", err)
	}
	pumpUntil(t, tt, "second featured post", func() bool {
		return tt.HasText("Second Featured Post")
	})

	// Customize modal opens; clicking the backdrop cancels/dismisses it.
	if err := tt.Click(locales.DashCustomize()); err != nil {
		t.Fatalf("open customize modal: %v", err)
	}
	pumpUntil(t, tt, "customize modal open", func() bool {
		return tt.HasText(locales.DashCustomizeTitle()) && tt.HasText(locales.DashShowClockAndCountdown())
	})
	tt.ClickAt(ui.Point{X: 20, Y: 20})
	pumpUntil(t, tt, "customize modal dismissed by backdrop", func() bool {
		return !tt.HasText(locales.DashCustomizeTitle())
	})

	// Reopen Customize modal, toggle Clock off, and save.
	if err := tt.Click(locales.DashCustomize()); err != nil {
		t.Fatalf("reopen customize modal: %v", err)
	}
	pumpUntil(t, tt, "customize modal reopened", func() bool {
		return tt.HasText(locales.DashCustomizeTitle()) && tt.HasText(locales.DashShowClockAndCountdown())
	})
	// Scroll inside the modal sheet so Display Settings is within the viewport.
	tt.Scroll(ui.Point{X: 755, Y: 474}, 0, 400)
	tt.Frame()
	if err := tt.Click(locales.DashShowClockAndCountdown()); err != nil {
		t.Fatalf("toggle clock visibility: %v", err)
	}
	if err := tt.Click(locales.DashSave()); err != nil {
		t.Fatalf("save customization: %v", err)
	}
	pumpUntil(t, tt, "clock hidden after save", func() bool {
		return !tt.HasText(locales.DashCustomizeTitle()) && !tt.HasText("23:24")
	})
}

func TestDashboardCheckInFlow(t *testing.T) {
	now := time.Date(2026, 12, 31, 10, 0, 0, 0, time.Local)
	src := newTestDashboardSource(now)
	drawn := src.checkIn
	src.checkIn = nil
	src.checkInAfter = drawn

	app := NewApp(src, "https://api.solian.app")
	app.session.Me.Set(&network.CurrentAccount{ID: "u1", Name: "icat", Nick: "iCat"})
	app.replaceRoute(pathDashboard)

	tt := ui.NewTesterWith(app.View, 1280, 800, ui.TesterOptions{
		Now:  now,
		Dark: true,
	})
	defer tt.Close()

	pumpUntil(t, tt, "not checked in state", func() bool {
		return tt.HasText(locales.CheckInNone())
	})
	if err := tt.Click(locales.CheckIn()); err != nil {
		t.Fatalf("open check-in page: %v", err)
	}
	pumpUntil(t, tt, "check-in dialog", func() bool {
		return app.nav.Router.Path() == pathDashboard &&
			tt.HasText(locales.CheckInTemple()) && tt.HasText(locales.CheckInDrawToday())
	})
	if err := tt.Click(locales.CheckInDrawToday()); err != nil {
		t.Fatalf("draw check-in: %v", err)
	}
	pumpUntil(t, tt, "check-in result", func() bool {
		return tt.HasText("元旦前最后一天，摸鱼也算正经事") && tt.HasText("奶白色")
	})
}

func TestDashboardClockTickDoesNotRebuildCards(t *testing.T) {
	now := time.Date(2026, 12, 31, 23, 24, 30, 0, time.FixedZone("CST", 8*3600))
	src := newTestDashboardSource(now)

	app := NewApp(src, "https://api.solian.app")
	app.EnableSessionPersistence(filepath.Join(t.TempDir(), "session.json"))
	app.session.Me.Set(&network.CurrentAccount{ID: "u1", Name: "icat", Nick: "iCat"})
	app.replaceRoute(pathDashboard)

	tt := ui.NewTesterWith(app.View, 1510, 949, ui.TesterOptions{Now: now, Dark: true})
	defer tt.Close()

	pumpUntil(t, tt, "dashboard cards loaded", func() bool {
		return tt.HasText("检测到新登录") && tt.HasText("GoatCraft Pigeon")
	})
	for tt.Animating() {
		tt.Frame()
	}

	stampPrefix := src.notifications[0].CreatedAt.Local().Format("2006/01/02 15:04") + " · "
	notifStamp := func() string {
		for _, s := range tt.Texts() {
			if strings.HasPrefix(s, stampPrefix) {
				return s
			}
		}
		return ""
	}
	before := notifStamp()
	if before == "" {
		t.Fatalf("notification timestamp %q not shown; texts = %q", stampPrefix, tt.Texts())
	}

	// Ticking the clock past a full second must not restart an entrance
	// animation or remake a card: the clock is its own Dynamic, and the cards
	// bound their relative timestamps to it instead of reading it at build.
	mark := len(tt.Remakes())
	for range 30 {
		tt.Advance(50 * time.Millisecond)
		if tt.Animating() {
			t.Fatal("clock tick replayed a card entrance animation")
		}
	}
	if len(tt.Remakes()) == mark {
		t.Fatal("clock tick remade nothing; the clock did not tick")
	}
	remadeCards := func() {
		t.Helper()
		for _, r := range tt.Remakes()[mark:] {
			if r.Remade() && strings.Contains(r.At, "dashboard_cards.go") {
				t.Errorf("card remade on clock tick: %s made %d nodes (%s)", r.At, r.Made, r.Cause)
			}
		}
	}
	remadeCards()

	// Relative times follow the clock: a minute later the bound text ages
	// without the card being remade.
	tt.Advance(61 * time.Second)
	if after := notifStamp(); after == "" || after == before {
		t.Errorf("notification relative time %q did not age after a minute (now %q)", before, after)
	}
	remadeCards()
}
