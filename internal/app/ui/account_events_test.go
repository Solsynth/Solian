package ui

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/ui"
)

type creditHistoryCall struct {
	offset int
	take   int
}

type accountEventsStubSource struct {
	*fakeSource
	mu sync.Mutex

	statusCalls   []int
	checkInStatus *network.CheckInResult
	checkInAfter  *network.CheckInResult
	performCalls  []network.CheckInRequest

	credits       float64
	creditsErr    error
	creditRecords []network.SocialCreditRecord
	historyCalls  []creditHistoryCall

	calendarEntries map[string][]network.EventCalendarEntry
	calendarCalls   []string
}

func (s *accountEventsStubSource) GetEventCalendar(ctx context.Context, username string, year, month int, includeNotableDays bool) ([]network.EventCalendarEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := fmt.Sprintf("%04d-%02d", year, int(month))
	s.calendarCalls = append(s.calendarCalls, key)
	return append([]network.EventCalendarEntry(nil), s.calendarEntries[key]...), nil
}

func (s *accountEventsStubSource) GetCheckInStatus(ctx context.Context, version int) (*network.CheckInResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.statusCalls = append(s.statusCalls, version)
	if s.checkInStatus == nil {
		return nil, nil
	}
	cp := *s.checkInStatus
	return &cp, nil
}

func (s *accountEventsStubSource) PerformCheckIn(ctx context.Context, req network.CheckInRequest) (*network.CheckInResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.performCalls = append(s.performCalls, req)
	if s.checkInAfter != nil {
		cp := *s.checkInAfter
		s.checkInStatus = &cp
		return &cp, nil
	}
	if s.checkInStatus != nil {
		cp := *s.checkInStatus
		return &cp, nil
	}
	return nil, errors.New("check-in failed")
}

func (s *accountEventsStubSource) GetSocialCredits(ctx context.Context) (float64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.creditsErr != nil {
		return 0, s.creditsErr
	}
	return s.credits, nil
}

func (s *accountEventsStubSource) ListCreditHistory(ctx context.Context, offset, take int) ([]network.SocialCreditRecord, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.historyCalls = append(s.historyCalls, creditHistoryCall{offset: offset, take: take})
	total := len(s.creditRecords)
	if offset >= total {
		return nil, total, nil
	}
	end := offset + take
	if end > total {
		end = total
	}
	return append([]network.SocialCreditRecord(nil), s.creditRecords[offset:end]...), total, nil
}

func TestCheckInPageDrawsAndRefreshes(t *testing.T) {
	report := &network.CheckInFortuneReport{
		Version:       2,
		Poem:          "云开见月",
		Summary:       "静谧之日",
		SummaryDetail: "适合整理桌面。",
		Ritual:        "泡一壶茶",
		LuckyColor:    "奶白色",
		LuckyAction:   "写下三件小事",
		AvoidAction:   "熬夜",
	}
	result := &network.CheckInResult{
		ID:            "ci-1",
		Level:         4,
		Account:       &network.Account{Name: "icat"},
		FortuneReport: report,
		Tips: []network.FortuneTip{
			{IsPositive: true, Title: "宜摸鱼"},
		},
		CreatedAt: testNow.Add(-time.Minute),
	}
	src := &accountEventsStubSource{
		fakeSource:   &fakeSource{},
		checkInAfter: result,
	}
	app := NewApp(src, network.DefaultServer)
	app.applyToken("tok", "", false)
	app.openCheckIn()
	tt := ui.NewTesterWith(func() { app.checkInPage(func() bool { return true }) }, 1280, 900, ui.TesterOptions{Now: testNow})
	defer tt.Close()

	pumpUntil(t, tt, "check-in empty state", func() bool {
		return app.nav.Router.Path() == pathCheckIn && tt.HasText(locales.CheckInTemple()) &&
			tt.HasText(locales.CheckInNone()) && tt.HasText(locales.CheckInDrawToday())
	})
	if err := tt.Click(locales.CheckInDrawToday()); err != nil {
		t.Fatalf("draw check-in: %v", err)
	}
	pumpUntil(t, tt, "check-in result and refreshed status", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.performCalls) == 1 && len(src.statusCalls) >= 2 &&
			tt.HasText(locales.CheckInResultLevel4()) && tt.HasText("云开见月") &&
			tt.HasText("静谧之日") && tt.HasText("写下三件小事") && tt.HasText("奶白色") &&
			tt.HasText("宜摸鱼") && !tt.HasText("泡一壶茶")
	})
	if err := tt.Click(locales.FortuneDetails()); err != nil {
		t.Fatalf("expand fortune details: %v", err)
	}
	pumpUntil(t, tt, "fortune details expanded", func() bool {
		return tt.HasText("泡一壶茶") && tt.HasText("熬夜")
	})
	src.mu.Lock()
	req := src.performCalls[0]
	firstVersion := src.statusCalls[0]
	lastVersion := src.statusCalls[len(src.statusCalls)-1]
	src.mu.Unlock()
	if req.Version != network.CheckInVersionAI {
		t.Fatalf("perform version = %d, want %d", req.Version, network.CheckInVersionAI)
	}
	if req.Backdated != nil || req.CaptchaToken != nil {
		t.Fatalf("perform request = %+v, want plain daily draw", req)
	}
	if firstVersion != network.CheckInVersionAI || lastVersion != network.CheckInVersionAI {
		t.Fatalf("status versions = %v, want AI contract", src.statusCalls)
	}

	// Sharing the draw shows its public fortune link.
	if err := tt.Click(locales.Share()); err != nil {
		t.Fatalf("open share dialog: %v", err)
	}
	link := "https://solian.app/accounts/icat/fortune/20261231"
	pumpUntil(t, tt, "share dialog link", func() bool {
		return tt.HasText(link) && tt.HasText(locales.CopyLink())
	})
}

func TestCheckInPageCalendarRailAndBackdatedDraw(t *testing.T) {
	day := func(y int, m time.Month, d int) time.Time {
		return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	}
	yesterdayResult := &network.CheckInResult{
		ID:            "ci-y",
		Level:         3,
		FortuneReport: &network.CheckInFortuneReport{Poem: "昨日签文", Summary: "昨日"},
		CreatedAt:     day(2026, 12, 30),
	}
	backdatedResult := &network.CheckInResult{
		ID:            "ci-back",
		Level:         2,
		FortuneReport: &network.CheckInFortuneReport{Poem: "补签签文", Summary: "补签"},
		CreatedAt:     testNow,
	}
	src := &accountEventsStubSource{
		fakeSource:   &fakeSource{},
		checkInAfter: backdatedResult,
		calendarEntries: map[string][]network.EventCalendarEntry{
			"2026-12": {{Date: day(2026, 12, 30), CheckIn: yesterdayResult}},
		},
	}
	app := NewApp(src, network.DefaultServer)
	app.applyToken("tok", "", false)
	app.openCheckIn()
	tt := ui.NewTesterWith(func() { app.checkInPage(func() bool { return true }) }, 1280, 900, ui.TesterOptions{Now: testNow})
	defer tt.Close()

	pumpUntil(t, tt, "calendar check-in auto-selected", func() bool {
		return tt.HasText("昨日签文") && tt.HasText(locales.CheckInResultLevel3())
	})
	src.mu.Lock()
	calls := append([]string(nil), src.calendarCalls...)
	src.mu.Unlock()
	foundDec := false
	for _, call := range calls {
		if call == "2026-12" {
			foundDec = true
		}
	}
	if !foundDec {
		t.Fatalf("calendar calls = %v, want 2026-12", calls)
	}

	target := day(2026, 12, 29)
	label := calendarFormatMonthDay("en", target)
	if err := tt.Click(label); err != nil {
		t.Fatalf("select past day %q: %v", label, err)
	}
	pumpUntil(t, tt, "backdate prompt", func() bool {
		return tt.HasText(locales.CheckInBackdateTitle()) && tt.HasText(locales.CheckInBackdateDraw())
	})
	if err := tt.Click(locales.CheckInBackdateDraw()); err != nil {
		t.Fatalf("draw backdated check-in: %v", err)
	}
	pumpUntil(t, tt, "backdated result", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		if len(src.performCalls) != 1 {
			return false
		}
		req := src.performCalls[0]
		if req.Backdated == nil {
			return false
		}
		got := req.Backdated
		return got.Year() == 2026 && got.Month() == time.December && got.Day() == 29 &&
			tt.HasText("补签签文")
	})
}

func TestCreditsPageLoadsScoreAndPagesHistory(t *testing.T) {
	records := make([]network.SocialCreditRecord, 0, 25)
	for i := 1; i <= 25; i++ {
		reason := "Helpful reply"
		if i > 20 {
			reason = "Extra record"
		}
		records = append(records, network.SocialCreditRecord{
			ID:        "c" + string(rune('0'+i%10)),
			Delta:     1.5,
			Reason:    reason,
			CreatedAt: testNow.Add(-time.Duration(i) * time.Minute),
		})
	}
	src := &accountEventsStubSource{
		fakeSource:    &fakeSource{},
		credits:       162.5,
		creditRecords: records,
	}
	app := NewApp(src, network.DefaultServer)
	app.applyToken("tok", "", false)
	app.openCredits()
	tt := ui.NewTesterWith(func() { app.creditsPage(func() bool { return true }) }, 1280, 900, ui.TesterOptions{Now: testNow})
	defer tt.Close()

	pumpUntil(t, tt, "credits score and first history page", func() bool {
		return app.nav.Router.Path() == pathCredits && tt.HasText(locales.SocialCreditsGood()) &&
			tt.HasText("162.5") && tt.HasText("81%") && tt.HasText("Helpful reply")
	})
	src.mu.Lock()
	if len(src.historyCalls) != 1 || src.historyCalls[0] != (creditHistoryCall{offset: 0, take: creditsHistoryPageSize}) {
		src.mu.Unlock()
		t.Fatalf("first history call = %+v", src.historyCalls)
	}
	src.mu.Unlock()

	if tt.HasText(locales.LoadMore()) {
		t.Fatalf("load more should follow the scroll, not a button; texts=%q", tt.Texts())
	}
	tt.Scroll(ui.Point{X: 640, Y: 500}, 0, 2400)
	tt.Frame()
	pumpUntil(t, tt, "next history page appended", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.historyCalls) == 2 && src.historyCalls[1] == (creditHistoryCall{offset: 20, take: creditsHistoryPageSize}) &&
			tt.HasText("Extra record")
	})
}

func TestCreditsPageErrorRetriesSummary(t *testing.T) {
	src := &accountEventsStubSource{
		fakeSource: &fakeSource{},
		creditsErr: errors.New("credits unavailable"),
	}
	app := NewApp(src, network.DefaultServer)
	app.applyToken("tok", "", false)
	app.openCredits()
	tt := ui.NewTesterWith(func() { app.creditsPage(func() bool { return true }) }, 1280, 900, ui.TesterOptions{Now: testNow})
	defer tt.Close()

	pumpUntil(t, tt, "credits error state", func() bool {
		return tt.HasText(locales.FailedLoad()) && tt.HasText("credits unavailable")
	})
	src.mu.Lock()
	src.creditsErr = nil
	src.credits = 135
	src.mu.Unlock()
	if err := tt.Click(locales.Retry()); err != nil {
		t.Fatalf("retry credits: %v", err)
	}
	pumpUntil(t, tt, "credits recovered", func() bool {
		return tt.HasText("135.0") && tt.HasText(locales.SocialCreditsNormal())
	})
}
