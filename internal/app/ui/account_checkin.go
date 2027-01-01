package ui

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand"
	"sort"
	"strings"
	"sync"
	"time"

	"solian/assets"
	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/i18n"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
	"src.solsynth.dev/islandui/iuf/ui/chart"
)

const (
	checkInRailFutureDays = 3
	checkInRailPageDays   = 7
)

var checkInRailMotion = ui.Animate(&ui.Transition{
	Animation: ui.Animation{Duration: 380 * time.Millisecond, Ease: iui.EaseOut},
	Colors:    true,
	Opacity:   true,
	Radius:    true,
	Pose:      true,
	Width:     true,
	Position:  true,
})

func checkInLevelColor(level int) s.Color {
	switch level {
	case 0:
		return s.LightDark(s.Hex("#69496C"), s.Hex("#C9A9CC"))
	case 1:
		return s.LightDark(s.Hex("#5F5890"), s.Hex("#BDB7F0"))
	case 2:
		return s.LightDark(s.Hex("#447BC8"), s.Hex("#9CC2FF"))
	case 3:
		return s.LightDark(s.Hex("#B8871A"), s.Hex("#F2C65A"))
	case 4:
		return s.LightDark(s.Hex("#C83B37"), s.Hex("#FF9A94"))
	case 5:
		return s.LightDark(s.Hex("#C85E74"), s.Hex("#FFB1C0"))
	default:
		return iui.Primary
	}
}

func checkInResultBackdrop(level int) s.Color {
	switch level {
	case 0:
		return s.Hex("#7A587D")
	case 1:
		return s.Hex("#79709C")
	case 2:
		return s.Hex("#8DB7EF")
	case 3:
		return s.Hex("#FEDE81")
	case 4:
		return s.Hex("#E04A46")
	case 5:
		return s.Hex("#FFB7C0")
	default:
		return s.Hex("#8DB7EF")
	}
}

func checkInDayKey(t time.Time) string { return t.Format("2006-01-02") }

func checkInParseDay(key string) (time.Time, bool) {
	t, err := time.ParseInLocation("2006-01-02", key, time.UTC)
	return t, err == nil
}

func checkInDayDiff(a, b time.Time) int {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	au := time.Date(ay, am, ad, 0, 0, 0, 0, time.UTC)
	bu := time.Date(by, bm, bd, 0, 0, 0, 0, time.UTC)
	return int(bu.Sub(au).Hours() / 24)
}

type checkInOps struct {
	getToday func(ctx context.Context, version int) (*network.CheckInResult, error)
	perform  func(ctx context.Context, req network.CheckInRequest) (*network.CheckInResult, error)
}

func checkInOpsFor(src any) (checkInOps, bool) {
	if cs, ok := src.(CheckInSource); ok {
		return checkInOps{
			getToday: cs.GetCheckInStatus,
			perform:  cs.PerformCheckIn,
		}, true
	}
	if ds, ok := src.(DashboardSource); ok {
		return checkInOps{
			getToday: func(ctx context.Context, _ int) (*network.CheckInResult, error) {
				return ds.GetCheckInResultToday(ctx)
			},
			perform: func(ctx context.Context, req network.CheckInRequest) (*network.CheckInResult, error) {
				if req.Backdated != nil {
					return nil, errors.New("backdated check-in is not supported by this source")
				}
				return ds.CheckIn(ctx)
			},
		}, true
	}
	return checkInOps{}, false
}

type checkInPageState struct {
	app *App
	c   *ui.Context
	ctx context.Context

	todayResult     *ui.Signal[*network.CheckInResult]
	instantResults  *ui.Signal[map[string]*network.CheckInResult]
	calendarResults *ui.Signal[map[string]*network.CheckInResult]
	checkingDays    *ui.Signal[map[string]bool]
	freshDay        *ui.Signal[string]

	selected    *ui.Signal[string]
	backDays    *ui.Signal[int]
	reload      *ui.Signal[int]
	shareOpen   *ui.Signal[bool]
	detailsOpen *ui.Signal[bool]

	todayGen int
	monthMu  sync.Mutex
	months   map[string]bool
	loading  map[string]bool
}

func (st *checkInPageState) today() time.Time {
	return calendarDateOnly(st.c.Now())
}

func (st *checkInPageState) opsNow() (checkInOps, bool) {
	return checkInOpsFor(st.app.session.QuerySource())
}

func (st *checkInPageState) calendarNow() CalendarSource {
	if cal, ok := st.app.session.QuerySource().(CalendarSource); ok {
		return cal
	}
	return nil
}

func (st *checkInPageState) setChecking(key string, busy bool) {
	cur := st.checkingDays.Get()
	next := make(map[string]bool, len(cur)+1)
	for k, v := range cur {
		next[k] = v
	}
	if busy {
		next[key] = true
	} else {
		delete(next, key)
	}
	st.checkingDays.Set(next)
}

func (st *checkInPageState) setInstant(key string, res *network.CheckInResult) {
	cur := st.instantResults.Get()
	next := make(map[string]*network.CheckInResult, len(cur)+1)
	for k, v := range cur {
		next[k] = v
	}
	if res == nil {
		delete(next, key)
	} else {
		cp := *res
		next[key] = &cp
	}
	st.instantResults.Set(next)
}

func (st *checkInPageState) mergedResults(todayKey string) map[string]*network.CheckInResult {
	out := map[string]*network.CheckInResult{}
	for k, v := range st.calendarResults.Get() {
		out[k] = v
	}
	for k, v := range st.instantResults.Get() {
		out[k] = v
	}
	if todayRes := st.todayResult.Get(); todayRes != nil {
		cp := *todayRes
		out[todayKey] = &cp
	}
	return out
}

func (st *checkInPageState) railDates(today time.Time) []time.Time {
	back := st.backDays.Get()
	dates := make([]time.Time, 0, back+checkInRailFutureDays+1)
	for offset := checkInRailFutureDays; offset >= -back; offset-- {
		dates = append(dates, today.AddDate(0, 0, offset))
	}
	return dates
}

func (st *checkInPageState) resetMonths() {
	st.monthMu.Lock()
	st.months = map[string]bool{}
	st.loading = map[string]bool{}
	st.monthMu.Unlock()
	st.calendarResults.Set(map[string]*network.CheckInResult{})
}

func (st *checkInPageState) ensureMonths(dates []time.Time) {
	if st.calendarNow() == nil {
		return
	}
	seen := map[string]bool{}
	for _, d := range dates {
		key := d.Format("2006-01")
		if seen[key] {
			continue
		}
		seen[key] = true
		st.loadMonth(d.Year(), int(d.Month()))
	}
}

func (st *checkInPageState) loadMonth(year, month int) {
	cal := st.calendarNow()
	if cal == nil {
		return
	}
	key := fmt.Sprintf("%04d-%02d", year, month)
	st.monthMu.Lock()
	if st.months[key] || st.loading[key] {
		st.monthMu.Unlock()
		return
	}
	st.loading[key] = true
	st.monthMu.Unlock()
	go func() {
		entries, err := cal.GetEventCalendar(st.ctx, "me", year, month, false)
		st.c.Post(func() {
			st.monthMu.Lock()
			delete(st.loading, key)
			if err == nil {
				st.months[key] = true
			}
			st.monthMu.Unlock()
			if err != nil {
				return
			}
			cur := st.calendarResults.Peek()
			next := make(map[string]*network.CheckInResult, len(cur)+len(entries))
			for k, v := range cur {
				next[k] = v
			}
			for i := range entries {
				entry := entries[i]
				if entry.CheckIn == nil {
					continue
				}
				y, m, d := entry.Date.UTC().Date()
				dayKey := fmt.Sprintf("%04d-%02d-%02d", y, int(m), d)
				cp := *entry.CheckIn
				next[dayKey] = &cp
			}
			st.calendarResults.Set(next)
		})
	}()
}

func (st *checkInPageState) loadToday() {
	ops, ok := st.opsNow()
	if !ok {
		return
	}
	st.todayGen++
	gen := st.todayGen
	go func() {
		res, err := ops.getToday(st.ctx, network.CheckInVersionAI)
		st.c.Post(func() {
			if gen != st.todayGen {
				return
			}
			if err != nil {
				return
			}
			st.todayResult.Set(res)
		})
	}()
}

func (st *checkInPageState) draw(day *time.Time) {
	today := st.today()
	target := today
	if day != nil {
		target = calendarDateOnly(*day)
	}
	key := checkInDayKey(target)
	if st.checkingDays.Peek()[key] {
		return
	}
	ops, ok := st.opsNow()
	if !ok {
		return
	}
	st.setChecking(key, true)
	go func() {
		req := network.CheckInRequest{Version: network.CheckInVersionAI}
		var backdated *time.Time
		if day != nil {
			d := target
			backdated = &d
			req.Backdated = backdated
		}
		res, err := ops.perform(st.ctx, req)
		st.c.Post(func() {
			st.setChecking(key, false)
			if err != nil {
				showSnackbar(st.c, err.Error())
				return
			}
			if res == nil {
				return
			}
			st.setInstant(key, res)
			st.freshDay.Set(key)
			if day == nil {
				st.selected.Set(key)
				st.ckRefresh()
				st.loadToday()
				if cs, ok := st.app.session.Source.(CurrentAccountSource); ok {
					go func() {
						if acc, err := cs.GetCurrentAccount(st.ctx); err == nil && acc.Name != "" {
							st.c.Post(func() {
								cp := acc
								st.app.session.Me.Set(&cp)
							})
						}
					}()
				}
				if res.FortuneReport == nil {
					st.pollReport(nil, key)
				}
			} else if res.FortuneReport == nil {
				cp := target
				st.pollReport(&cp, key)
			}
		})
	}()
}

// ckRefresh reloads the current month calendar results after a fresh draw.
func (st *checkInPageState) ckRefresh() {
	if st.calendarNow() == nil {
		return
	}
	// Reload the months the rail currently spans so the rail's older days
	// pick up the new entry as well.
	dates := st.railDates(st.today())
	st.resetMonths()
	st.ensureMonths(dates)
}

func (st *checkInPageState) pollReport(day *time.Time, key string) {
	ops, hasOps := st.opsNow()
	go func() {
		timer := time.NewTimer(2 * time.Second)
		defer timer.Stop()
		for attempt := 0; attempt < 45; attempt++ {
			select {
			case <-st.ctx.Done():
				return
			case <-timer.C:
			}
			var (
				result *network.CheckInResult
				err    error
			)
			if day == nil {
				if hasOps {
					result, err = ops.getToday(st.ctx, network.CheckInVersionAI)
				}
			} else if cal := st.calendarNow(); cal != nil {
				var entries []network.EventCalendarEntry
				entries, err = cal.GetEventCalendar(st.ctx, "me", day.Year(), int(day.Month()), false)
				if err == nil {
					for i := range entries {
						entry := entries[i]
						y, m, d := entry.Date.UTC().Date()
						if y == day.Year() && int(m) == int(day.Month()) && d == day.Day() {
							result = entry.CheckIn
							break
						}
					}
				}
			} else {
				return
			}
			if err == nil && result != nil && result.FortuneReport != nil {
				cp := *result
				st.c.Post(func() {
					if key == checkInDayKey(st.today()) {
						st.todayResult.Set(&cp)
					}
					st.setInstant(key, &cp)
				})
				return
			}
			timer.Reset(2 * time.Second)
		}
	}()
}

func checkInActionButton(label string, icon iui.Icon, loading, disabled bool, onClick func()) ui.Element {
	btn := ui.ButtonBase().Label(label).Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(48),
		s.Align(s.Center), s.Justify(s.Center), s.Gap(8),
		s.Radius(iui.RadiusCapsule), s.Background(iui.Primary), s.TextColor(iui.PrimaryContent),
		s.Hover(s.Background(iui.Primary.Alpha(0.86))), cardMotion,
	))
	if disabled || loading {
		btn.Disabled(true)
	} else if onClick != nil {
		btn.OnClick(onClick)
	}
	btn.Children(func() {
		if loading {
			spinner := ui.Box().Style(s.Of(s.Width(18), s.Height(18), s.NoShrink(true)))
			spinner.Children(func() {
				iui.OutlineSpinner(iui.OutlineSpinnerOptions{Radius: 9, Stroke: 2, Color: iui.PrimaryContent})
			})
		} else if !icon.Empty() {
			icon.Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.PrimaryContent)))
		}
		ui.Text(label).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
			s.TextColor(iui.PrimaryContent),
		))
	})
	return btn
}

func checkInPanel(background s.Color, padding float32, body func()) ui.Element {
	panel := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(padding), s.Gap(14), s.Radius(16),
		s.Background(background),
	))
	panel.Children(body)
	return panel
}

func checkInPanelHeader(icon iui.Icon, label string) ui.Element {
	row := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(9),
	))
	row.Children(func() {
		icon.Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Primary), s.NoShrink(true)))
		ui.Text(label).Style(s.Of(
			s.Grow(1), s.Font(iui.FontSans), s.FontSize(15.5), s.FontWeight(s.Bold),
			s.TextColor(iui.BaseContent),
		))
	})
	return row
}

func checkInOmenRow(icon iui.Icon, label, value string) ui.Element {
	row := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(12),
		s.Padding(8, 0),
	))
	row.Children(func() {
		icon.Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.Primary), s.NoShrink(true)))
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(3))).Children(func() {
			ui.Text(label).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(iui.Dim),
			))
			ui.Text(value).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13.5), s.LineHeight(1.5), s.TextColor(iui.BaseContent),
			))
		})
	})
	return row
}

func checkInDivider() ui.Element {
	return ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(1), s.Background(iui.LineSoft)))
}

func checkInFortuneCard(c *ui.Context, res network.CheckInResult) ui.Element {
	levelColor := checkInLevelColor(res.Level)
	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(20), s.Gap(14), s.Radius(16),
		s.Background(levelColor.Alpha(0.07)),
	))
	card.Children(func() {
		ui.Text(checkInLevelTitle(res.Level)).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(24), s.FontWeight(s.Bold),
			s.TextColor(levelColor), s.TextAlign(s.Center), s.Width(s.Fill), s.LineHeight(1.15),
		))
		if !res.CreatedAt.IsZero() {
			ui.Text(res.CreatedAt.Local().Format("2006-01-02")).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
				s.TextAlign(s.Center), s.Width(s.Fill),
			))
		}
		report := res.FortuneReport
		if report != nil {
			poem := strings.TrimSpace(report.Poem)
			summary := strings.TrimSpace(report.Summary)
			if poem != "" || summary != "" {
				ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(1), s.Background(levelColor.Alpha(0.28))))
			}
			if poem != "" {
				ui.Text(poem).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(17), s.FontWeight(s.Semibold),
					s.LineHeight(1.9), s.TextColor(iui.BaseContent), s.TextAlign(s.Center), s.Width(s.Fill),
				))
			}
			if summary != "" {
				ui.Text(summary).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.LineHeight(1.7),
					s.TextColor(iui.Dim), s.TextAlign(s.Center), s.Width(s.Fill),
				))
			}
		}
	})
	return card
}

func checkInGuidanceCard(c *ui.Context, report *network.CheckInFortuneReport) ui.Element {
	microAction := strings.TrimSpace(report.LuckyAction)
	if microAction == "" {
		microAction = strings.TrimSpace(report.Ritual)
	}
	type luckyPill struct {
		icon iui.Icon
		text string
	}
	pills := make([]luckyPill, 0, 3)
	if v := strings.TrimSpace(report.LuckyColor); v != "" {
		pills = append(pills, luckyPill{iui.GlyphIcon(icons.MaterialPalette), v})
	}
	if v := strings.TrimSpace(report.LuckyTime); v != "" {
		pills = append(pills, luckyPill{iui.GlyphIcon(icons.MaterialSchedule), v})
	}
	if v := strings.TrimSpace(report.LuckyItem); v != "" {
		pills = append(pills, luckyPill{iui.GlyphIcon(icons.MaterialKey), v})
	}
	panel := checkInPanel(iui.CardBg, 20, func() {
		checkInPanelHeader(iui.GlyphIcon(icons.MaterialMenuBook), locales.CheckInFortuneGuidance())
		if detail := strings.TrimSpace(report.SummaryDetail); detail != "" {
			ui.Text(detail).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(14), s.LineHeight(1.75), s.TextColor(iui.BaseContent),
			))
		}
		if microAction != "" {
			box := ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(10),
				s.Padding(11, 14), s.Radius(12), s.Background(iui.Primary.Alpha(0.10)),
			))
			box.Children(func() {
				iui.GlyphIcon(icons.MaterialTaskAlt).Element(16).Style(s.Of(
					s.Width(16), s.Height(16), s.TextColor(iui.Primary), s.NoShrink(true),
				))
				ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
					ui.Text(locales.CheckInFortuneLuckyAction()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(iui.Primary),
					))
					ui.Text(microAction).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12.5), s.LineHeight(1.5), s.TextColor(iui.BaseContent),
					))
				})
			})
		}
		if len(pills) > 0 {
			wrap := ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Wrap(true), s.Gap(8),
			))
			wrap.Children(func() {
				for _, pill := range pills {
					p := pill
					chip := ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
						s.Padding(6, 10), s.Radius(iui.RadiusCapsule),
						s.Background(iui.Base300.Alpha(0.55)),
					))
					chip.Children(func() {
						p.icon.Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(iui.Primary)))
						ui.Text(p.text).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent),
						))
					})
				}
			})
		}
	})
	return panel
}

func checkInTipsCard(tips []network.FortuneTip) ui.Element {
	positive := make([]network.FortuneTip, 0, len(tips))
	negative := make([]network.FortuneTip, 0, len(tips))
	for _, tip := range tips {
		if tip.IsPositive {
			positive = append(positive, tip)
		} else {
			negative = append(negative, tip)
		}
	}
	tipRow := func(tip network.FortuneTip) {
		accent := iui.Error
		icon := iui.GlyphIcon(icons.MaterialThumbDown)
		if tip.IsPositive {
			accent = iui.Primary
			icon = iui.GlyphIcon(icons.MaterialThumbUp)
		}
		row := ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(10),
		))
		row.Children(func() {
			icon.Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(accent), s.NoShrink(true)))
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
				ui.Text(tip.Title).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent),
				))
				if content := strings.TrimSpace(tip.Content); content != "" {
					ui.Text(content).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.LineHeight(1.4), s.TextColor(iui.Dim),
					))
				}
			})
		})
	}
	return checkInPanel(iui.CardBg, 20, func() {
		checkInPanelHeader(iui.GlyphIcon(icons.MaterialTipsAndUpdates), locales.CheckInFortuneTips())
		for _, tip := range positive {
			tipRow(tip)
		}
		if len(positive) > 0 && len(negative) > 0 {
			checkInDivider()
		}
		for _, tip := range negative {
			tipRow(tip)
		}
	})
}

type checkInDetailItem struct {
	icon  iui.Icon
	label string
	value string
}

func checkInDetailItems(report *network.CheckInFortuneReport) []checkInDetailItem {
	items := make([]checkInDetailItem, 0, 9)
	add := func(icon iui.Icon, label, value string) {
		if v := strings.TrimSpace(value); v != "" {
			items = append(items, checkInDetailItem{icon: icon, label: label, value: v})
		}
	}
	add(iui.GlyphIcon(icons.MaterialBlock), locales.CheckInFortuneAvoidAction(), report.AvoidAction)
	add(iui.GlyphIcon(icons.MaterialAutoFixHigh), locales.CheckInFortuneRitual(), report.Ritual)
	add(iui.GlyphIcon(icons.MaterialExplore), locales.CheckInFortuneLuckyDirection(), report.LuckyDirection)
	add(iui.GlyphIcon(icons.MaterialVolunteerActivism), locales.CheckInFortuneWish(), report.Wish)
	add(iui.GlyphIcon(icons.MaterialFavorite), locales.CheckInFortuneLove(), report.Love)
	add(iui.GlyphIcon(icons.MaterialSchool), locales.CheckInFortuneStudy(), report.Study)
	add(iui.GlyphIcon(icons.MaterialWork), locales.CheckInFortuneCareer(), report.Career)
	add(iui.GlyphIcon(icons.MaterialSpa), locales.CheckInFortuneHealth(), report.Health)
	add(iui.GlyphIcon(icons.MaterialTravelExplore), locales.CheckInFortuneLostItem(), report.LostItem)
	return items
}

func checkInCollapsibleDetails(open *ui.Signal[bool], report *network.CheckInFortuneReport) ui.Element {
	items := checkInDetailItems(report)
	panel := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Radius(16), s.Background(iui.CardBg), s.Overflow(s.Clip),
	))
	panel.Children(func() {
		if len(items) == 0 {
			return
		}
		co := ui.CollapsibleBase(open)
		co.Trigger.Label(locales.FortuneDetails()).Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(9),
			s.Padding(16, 20), s.Background(s.Transparent), s.Hover(s.Background(iui.CardBgHover)),
			cardMotion,
		)).Children(func() {
			iui.GlyphIcon(icons.MaterialAutoAwesome).Element(18).Style(s.Of(
				s.Width(18), s.Height(18), s.TextColor(iui.Primary),
			))
			ui.Text(locales.FortuneDetails()).Style(s.Of(
				s.Grow(1), s.Font(iui.FontSans), s.FontSize(14.5), s.FontWeight(s.Bold),
				s.TextColor(iui.BaseContent),
			))
			ui.Dynamic(func() {
				chev := iui.GlyphIcon(icons.MaterialExpandMore)
				el := chev.Element(20)
				if open.Get() {
					el.Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.Dim), s.Rotate(180), checkInRailMotion))
				} else {
					el.Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.Dim), s.Rotate(0), checkInRailMotion))
				}
			})
		})
		co.Panel(func(p ui.Element) {
			p.Style(s.Of(s.Width(s.Fill), s.Padding(0, 20, 8, 20), s.Gap(0)))
			p.Children(func() {
				for i, item := range items {
					if i > 0 {
						checkInDivider()
					}
					checkInOmenRow(item.icon, item.label, item.value)
				}
			})
		})
	})
	return panel
}

func checkInFallbackPanel() ui.Element {
	return checkInPanel(iui.CardBg, 16, func() {
		row := ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(12),
		))
		row.Children(func() {
			iui.GlyphIcon(icons.MaterialInfo).Element(20).Style(s.Of(
				s.Width(20), s.Height(20), s.TextColor(iui.Dim), s.NoShrink(true),
			))
			ui.Text(locales.CheckInReportPending()).Style(s.Of(
				s.Grow(1), s.Font(iui.FontSans), s.FontSize(12.5), s.LineHeight(1.5), s.TextColor(iui.Dim),
			))
		})
	})
}

func checkInFortuneGraph(c *ui.Context, results map[string]*network.CheckInResult, onOpenCalendar func()) ui.Element {
	now := c.Now().Local()
	type point struct {
		date  time.Time
		level float64
	}
	points := make([]point, 0, 16)
	for key, res := range results {
		if res == nil {
			continue
		}
		day, ok := checkInParseDay(key)
		if !ok {
			continue
		}
		if day.Year() != now.Year() || day.Month() != now.Month() {
			continue
		}
		points = append(points, point{date: day, level: float64(res.Level)})
	}
	sort.Slice(points, func(i, j int) bool { return points[i].date.Before(points[j].date) })

	panel := checkInPanel(iui.CardBg, 20, func() {
		head := ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
			s.Justify(s.SpaceBetween), s.Gap(8),
		))
		head.Children(func() {
			ui.Text(locales.FortuneGraph()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
			))
			if onOpenCalendar != nil {
				headerIcon(locales.EventCalendar(), iui.GlyphIcon(icons.MaterialCalendarMonth), onOpenCalendar)
			}
		})
		if len(points) == 0 {
			ui.Box().Style(s.Of(s.Width(s.Fill), s.Padding(24))).Children(func() {
				ui.Text(locales.NoFortuneData()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Dim), s.TextAlign(s.Center), s.Width(s.Fill),
				))
			})
			return
		}
		from, to := points[0].date, points[len(points)-1].date
		if !to.After(from) {
			to = from.Add(24 * time.Hour)
		}
		locale := c.Locale()
		y := chart.NewLinear(0, 4)
		yt := y.Ticks(5)
		for i := range yt {
			level := int(math.Round(yt[i].Value))
			if level < 0 {
				level = 0
			}
			if level > 4 {
				level = 4
			}
			yt[i].Label = calendarCheckInShortLabel(level)
		}
		xt := chart.NewTime(from, to)
		xt.Format = func(t time.Time) string {
			return i18n.FormatDate(locale, t, i18n.DateOptions{Skeleton: "MMMd"})
		}
		xticks := xt.Ticks(3)
		xs := make([]float32, len(points))
		ys := make([]float32, len(points))
		for i, p := range points {
			xs[i] = xt.At(p.date)
			ys[i] = y.At(p.level)
		}
		plot := chart.Plot(chart.Axes{Left: yt, Bottom: xticks, Gap: 8}, func(area ui.Element) {
			area.Draw(func(p *ui.Painter, r ui.Rect) {
				line := iui.LineSoft
				for _, tick := range yt {
					p.Line(r.X, chart.Y(r, tick.At), r.X+r.W, chart.Y(r, tick.At), 1, line)
				}
				if len(xs) >= 2 {
					p.StrokePath(chart.Line(r, xs, ys, chart.CurveMonotone), 2, iui.Primary)
				}
				for i := range xs {
					var dot ui.Path
					dot.Circle(chart.X(r, xs[i]), chart.Y(r, ys[i]), 3)
					p.FillPath(&dot, iui.Primary)
				}
			})
		})
		plot.Style(s.Of(s.Width(s.Fill), s.Height(180)))
	})
	return panel
}

func checkInDateRail(st *checkInPageState, dates []time.Time, results map[string]*network.CheckInResult, selectedKey string, today time.Time) ui.Element {
	todayKey := checkInDayKey(today)
	locale := st.c.Locale()
	return iui.HScroll(iui.HScrollOptions{
		NoScrollButtons: true,
		PaddingX:        24,
		Gap:             12,
		Content: func() {
			ui.Dynamic(func() {
				for _, date := range dates {
					day := date
					key := checkInDayKey(day)
					distance := checkInDayDiff(today, day)
					if distance < 0 {
						distance = -distance
					}
					if selected, ok := checkInParseDay(selectedKey); ok {
						distance = checkInDayDiff(selected, day)
						if distance < 0 {
							distance = -distance
						}
					}
					scale := float32(0.46)
					opacity := float32(0.28)
					switch distance {
					case 0:
						scale, opacity = 1, 1
					case 1:
						scale, opacity = 0.76, 0.72
					case 2:
						scale, opacity = 0.58, 0.48
					}
					active := key == selectedKey
					slot := 108*scale + 8
					label := calendarFormatMonthDay(locale, day)
					if key == todayKey {
						label = locales.CheckIn() + " · " + label
					}
					tile := ui.ButtonBase().Label(label).Style(s.Of(
						s.Direction(s.Horizontal), s.Width(slot), s.Height(122),
						s.Padding(0), s.Background(s.Transparent), s.Hover(s.Background(s.Transparent)),
						s.Align(s.Center), s.Justify(s.Center), checkInRailMotion,
					))
					tile.OnClick(func() {
						st.selected.Set(key)
						if key != st.freshDay.Peek() {
							st.freshDay.Set("")
						}
						if len(dates) > 0 && key == checkInDayKey(dates[len(dates)-1]) {
							st.backDays.Set(st.backDays.Peek() + checkInRailPageDays)
						}
					})
					tile.Children(func() {
						bg := iui.Base300.Alpha(0.40)
						if active {
							bg = iui.PrimaryContainer
						}
						inner := ui.Box().Style(s.Of(
							s.Width(108), s.Height(122), s.Position(s.Relative),
							s.Scale(scale), s.Opacity(opacity), s.Background(bg),
							s.Radius(22), s.Align(s.Center), s.Justify(s.Center), checkInRailMotion,
						))
						inner.Children(func() {
							ui.Column().Style(s.Of(s.Align(s.Center), s.Justify(s.Center), s.Gap(4))).Children(func() {
								weekday := "TODAY"
								if key != todayKey {
									weekday = strings.ToUpper(calendarWeekdayShort(locale, day))
								}
								ui.Text(weekday).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(10.5), s.FontWeight(s.Bold),
									s.LetterSpacing(1.1), s.TextColor(iui.Dim),
								))
								ui.Text(fmt.Sprintf("%d", day.Day())).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(28), s.FontWeight(s.Bold),
									s.LineHeight(0.95), s.TextColor(iui.BaseContent),
								))
								ui.Text(i18n.FormatDate(locale, day, i18n.DateOptions{Skeleton: "MMM"})).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(11), s.TextColor(iui.Dim),
								))
							})
							if res := results[key]; res != nil {
								if bm := assets.CheckInStamp(res.Level); bm != nil {
									seed := int64(day.Year()*10000 + int(day.Month())*100 + day.Day())
									rng := rand.New(rand.NewSource(seed))
									corner := rng.Intn(4)
									rot := (rng.Float64() - 0.5) * 0.36 * 180 / math.Pi
									size := float32(64)
									left := float32(-16)
									top := float32(-16)
									if corner%2 == 1 {
										left = 108 - size + 16
									}
									if corner >= 2 {
										top = 122 - size + 16
									}
									if active {
										size = 108
										left = 0
										top = (122 - size) / 2
										rot = 0
									}
									stamp := ui.Box().Style(s.Of(
										s.Position(s.Absolute), s.Left(left), s.Top(top),
										s.Width(size), s.Height(size),
										s.Rotate(rot), checkInRailMotion,
									))
									if st.freshDay.Peek() == key {
										stamp.Style(s.Of(
											s.Enter(s.Opacity(0), s.Scale(1.22)),
											checkInRailMotion,
										))
									}
									stamp.Children(func() {
										ui.Image(bm).Fit(ui.Contain).Style(s.Of(
											s.Width(s.Fill), s.Height(s.Fill),
										))
									})
								}
							}
						})
					})
				}
			})
		},
	})
}

func checkInTodayBanner(st *checkInPageState, today time.Time, loading bool) ui.Element {
	box := ui.Box().Style(s.Of(s.Width(s.Fill), s.PaddingTop(16)))
	box.Children(func() {
		checkInActionButton(locales.CheckInDrawToday(), iui.GlyphIcon(icons.MaterialAutoAwesome), loading, false, func() {
			st.draw(nil)
		})
	})
	return box
}

func checkInNoRecordPanel() ui.Element {
	return checkInPanel(iui.CardBg, 24, func() {
		col := ui.Column().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)))
		col.Children(func() {
			iui.GlyphIcon(icons.MaterialEventBusy).Element(40).Style(s.Of(
				s.Width(40), s.Height(40), s.TextColor(iui.Dim),
			))
			ui.Text(locales.CheckInNonePast()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.Dim), s.TextAlign(s.Center),
			))
		})
	})
}

func checkInPromptPanel() ui.Element {
	return checkInPanel(iui.CardBg, 24, func() {
		col := ui.Column().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)))
		col.Children(func() {
			iui.GlyphIcon(icons.MaterialLocalFireDepartment).Element(48).Style(s.Of(
				s.Width(48), s.Height(48), s.TextColor(iui.Primary),
			))
			ui.Text(locales.CheckInNone()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(20), s.FontWeight(s.Bold),
				s.TextColor(iui.BaseContent), s.TextAlign(s.Center),
			))
			ui.Text(locales.CheckInTempleHint()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13.5), s.LineHeight(1.5),
				s.TextColor(iui.Dim), s.TextAlign(s.Center),
			))
		})
	})
}

func checkInBackdatePanel(st *checkInPageState, day time.Time, loading bool) ui.Element {
	return checkInPanel(iui.CardBg, 24, func() {
		col := ui.Column().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)))
		col.Children(func() {
			iui.GlyphIcon(icons.MaterialHistory).Element(48).Style(s.Of(
				s.Width(48), s.Height(48), s.TextColor(iui.Primary),
			))
			ui.Text(locales.CheckInBackdateTitle()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(20), s.FontWeight(s.Bold),
				s.TextColor(iui.BaseContent), s.TextAlign(s.Center),
			))
			ui.Text(locales.CheckInBackdateHint()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13.5), s.LineHeight(1.5),
				s.TextColor(iui.Dim), s.TextAlign(s.Center),
			))
			checkInActionButton(locales.CheckInBackdateDraw(), iui.GlyphIcon(icons.MaterialAutoAwesome), loading, false, func() {
				d := day
				st.draw(&d)
			})
			ui.Text(locales.CheckInBackdateNote()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(11), s.LineHeight(1.4),
				s.TextColor(iui.Dim), s.TextAlign(s.Center),
			))
		})
	})
}

func (st *checkInPageState) contentFor(selectedKey string, results map[string]*network.CheckInResult, today time.Time) {
	day, ok := checkInParseDay(selectedKey)
	if !ok {
		day = today
	}
	todayKey := checkInDayKey(today)
	isToday := selectedKey == todayKey
	isFuture := selectedKey > todayKey
	checking := st.checkingDays.Get()[selectedKey]
	result := results[selectedKey]
	if result == nil {
		switch {
		case isFuture:
			checkInNoRecordPanel()
		case isToday:
			checkInPromptPanel()
		default:
			checkInBackdatePanel(st, day, checking)
		}
		return
	}
	checkInFortuneCard(st.c, *result)
	report := result.FortuneReport
	if report == nil {
		checkInFallbackPanel()
		return
	}
	ui.Box().Style(s.Of(s.Height(14)))
	checkInGuidanceCard(st.c, report)
	if len(result.Tips) > 0 {
		ui.Box().Style(s.Of(s.Height(14)))
		checkInTipsCard(result.Tips)
	}
	ui.Box().Style(s.Of(s.Height(14)))
	checkInCollapsibleDetails(st.detailsOpen, report)
	ui.Box().Style(s.Of(s.Height(14)))
	checkInFortuneGraph(st.c, results, func() { st.app.openCalendar("me") })
}

// checkInMainBody renders the shrine's date rail, today banner and the
// selected day's content, shared by the full page and the check-in sheet.
func checkInMainBody(st *checkInPageState, padX float32) ui.Element {
	body := ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(14)))
	body.Children(func() {
		ui.Dynamic(func() {
			today := st.today()
			_ = st.freshDay.Get()
			results := st.mergedResults(checkInDayKey(today))
			dates := st.railDates(today)
			selectedKey := st.resolvedSelected(today, dates, results)

			ui.Box().Style(s.Of(s.Width(s.Fill), s.PaddingTop(16))).Children(func() {
				checkInDateRail(st, dates, results, selectedKey, today)
			})
			todayKey := checkInDayKey(today)
			if results[todayKey] == nil {
				ui.Box().Style(s.Of(s.Width(s.Fill), s.PaddingX(padX))).Children(func() {
					checkInTodayBanner(st, today, st.checkingDays.Get()[todayKey])
				})
			}
			content := ui.Column().Style(s.Of(
				s.Width(s.Fill), s.PaddingX(padX), s.Gap(14),
			))
			content.Children(func() {
				st.contentFor(selectedKey, results, today)
			})
		})
	})
	return body
}

// checkInDialog renders the Fortune Shrine as Solian's modal bottom sheet:
// the check-in card and dashboard open it without leaving the page.
func (a *App) checkInDialog(c *ui.Context, open *ui.Signal[bool], onClose func()) {
	st := a.newCheckInPageState(c)
	ui.Effect(func() {
		if !open.Get() {
			return
		}
		st.selected.Set("")
		st.backDays.Set(3)
		st.freshDay.Set("")
		st.instantResults.Set(map[string]*network.CheckInResult{})
		st.checkingDays.Set(map[string]bool{})
		st.resetMonths()
		st.loadToday()
		st.ensureMonths(st.railDates(st.today()))
	})
	ui.Effect(func() {
		if !open.Get() {
			return
		}
		_ = st.backDays.Get()
		st.ensureMonths(st.railDates(st.today()))
	})
	iui.SheetScaffold(open, iui.SheetScaffoldOptions{
		Title:        locales.CheckInTemple(),
		CloseLabel:   locales.Close(),
		MaxWidth:     640,
		HeightFactor: 0.88,
		Actions: func() {
			ui.Dynamic(func() {
				if st.todayResult.Get() == nil {
					return
				}
				iui.IconButton(locales.Share(), iui.GlyphIcon(icons.MaterialShare), iui.ButtonOptions{
					Kind:    iui.KindQuiet,
					Size:    iui.SizeXSmall,
					OnClick: func() { st.shareOpen.Set(true) },
				})
			})
		},
		OnClose: onClose,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.PaddingBottom(24))).Children(func() {
			if !st.canFetch() {
				title := locales.SignIn()
				if st.authed() {
					title = locales.CheckInTemple()
				}
				iui.EmptyState(iui.EmptyStateOptions{
					Icon:  iui.GlyphIcon(icons.MaterialTempleBuddhist),
					Title: title,
					Body:  locales.CheckInNoneHint(),
					Action: func() {
						if st.authed() {
							return
						}
						iui.ButtonPrimary(locales.SignIn(), iui.ButtonOptions{
							Size:    iui.SizeSmall,
							OnClick: st.app.openLogin,
						})
					},
				})
				return
			}
			checkInMainBody(st, 20)
		})
	})
	st.mountDialogs()
}

// checkInPage renders Solian's CheckInScreen: the date rail, today's draw
// banner, backdated draws, the fortune report cards and the fortune trend.
func (a *App) checkInPage(wide func() bool) {
	c := ui.Current()
	state := a.newCheckInPageState(c)
	gn := state
	today := gn.today()

	ui.Effect(func() {
		_ = gn.reload.Get()
		gn.resetMonths()
		gn.loadToday()
		gn.ensureMonths(gn.railDates(today))
	})
	ui.Effect(func() {
		_ = gn.backDays.Get()
		gn.ensureMonths(gn.railDates(today))
	})

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(locales.CheckInTemple(), iui.GlyphIcon(icons.MaterialTempleBuddhist), func() {
			if !gn.canFetch() {
				return
			}
			ui.Dynamic(func() {
				if gn.todayResult.Get() != nil {
					headerIcon(locales.Share(), iui.GlyphIcon(icons.MaterialShare), func() { gn.shareOpen.Set(true) })
				}
			})
			headerIcon(locales.Refresh(), iui.GlyphIcon(icons.MaterialRefresh), func() {
				gn.reload.Set(gn.reload.Peek() + 1)
			})
		})
		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			feedColumn(func() {
				if !gn.canFetch() {
					title := locales.SignIn()
					if gn.authed() {
						title = locales.CheckInTemple()
					}
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialTempleBuddhist),
						Title: title,
						Body:  locales.CheckInNoneHint(),
						Action: func() {
							if gn.authed() {
								return
							}
							iui.ButtonPrimary(locales.SignIn(), iui.ButtonOptions{
								Size:    iui.SizeSmall,
								OnClick: a.openLogin,
							})
						},
					})
					return
				}
				sv := iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.Base100}, func() {
					ui.Column().Style(s.Of(
						s.Width(s.Fill), s.Padding(0, 0, 32, 0), s.Gap(0),
					)).Children(func() {
						checkInMainBody(gn, 0)
					})
				})
				sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
			})
		})
	})

	gn.mountDialogs()
	_ = wide
}

func (a *App) newCheckInPageState(c *ui.Context) *checkInPageState {
	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)
	st := &checkInPageState{
		app:             a,
		c:               c,
		ctx:             ctx,
		todayResult:     ui.NewSignalFunc[*network.CheckInResult](nil, nil),
		instantResults:  ui.NewSignalFunc(map[string]*network.CheckInResult{}, nil),
		calendarResults: ui.NewSignalFunc(map[string]*network.CheckInResult{}, nil),
		checkingDays:    ui.NewSignalFunc(map[string]bool{}, nil),
		freshDay:        ui.NewSignal(""),
		selected:        ui.NewSignal(""),
		backDays:        ui.NewSignal(3),
		reload:          ui.NewSignal(0),
		shareOpen:       ui.NewSignal(false),
		detailsOpen:     ui.NewSignal(false),
		months:          map[string]bool{},
		loading:         map[string]bool{},
	}
	return st
}

func (st *checkInPageState) authed() bool {
	return strings.TrimSpace(st.app.session.Token) != "" ||
		(st.app.session.Source != nil && isStubSource(st.app.session.Source))
}

func (st *checkInPageState) canFetch() bool {
	if _, ok := st.opsNow(); !ok {
		return false
	}
	return strings.TrimSpace(st.app.session.Token) != "" ||
		(st.app.session.Source != nil && isStubSource(st.app.session.Source))
}

func (st *checkInPageState) resolvedSelected(today time.Time, dates []time.Time, results map[string]*network.CheckInResult) string {
	if sel := st.selected.Get(); sel != "" {
		return sel
	}
	todayKey := checkInDayKey(today)
	if _, ok := results[todayKey]; ok {
		return todayKey
	}
	best := ""
	for _, d := range dates {
		if d.After(today) {
			continue
		}
		key := checkInDayKey(d)
		if _, ok := results[key]; !ok {
			continue
		}
		if best == "" || key > best {
			best = key
		}
	}
	if best != "" {
		return best
	}
	return todayKey
}

func (st *checkInPageState) mountDialogs() {
	iui.Dialog(st.shareOpen, iui.DialogOptions{
		Title:      locales.Share(),
		CloseLabel: locales.Close(),
		MaxWidth:   420,
	}, func() {
		ui.Dynamic(func() {
			res := st.todayResult.Get()
			if res == nil {
				return
			}
			col := ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Padding(16, 20, 20, 20), s.Gap(12), s.Align(s.Center),
			))
			col.Children(func() {
				if bm := assets.CheckInStamp(res.Level); bm != nil {
					ui.Image(bm).Fit(ui.Contain).Style(s.Of(s.Width(88), s.Height(88)))
				}
				ui.Text(checkInLevelTitle(res.Level)).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(18), s.FontWeight(s.Bold),
					s.TextColor(checkInLevelColor(res.Level)), s.TextAlign(s.Center),
				))
				report := res.FortuneReport
				if report != nil {
					if poem := strings.TrimSpace(report.Poem); poem != "" {
						ui.Text(poem).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(14), s.LineHeight(1.6),
							s.TextColor(iui.BaseContent), s.TextAlign(s.Center),
						))
					}
					if summary := strings.TrimSpace(report.Summary); summary != "" {
						ui.Text(summary).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12.5), s.LineHeight(1.5),
							s.TextColor(iui.Dim), s.TextAlign(s.Center),
						))
					}
				}
				name := ""
				if res.Account != nil {
					name = strings.TrimSpace(res.Account.Name)
				}
				if name == "" {
					if me := st.app.session.Me.Peek(); me != nil {
						name = strings.TrimSpace(me.Name)
					}
				}
				link := ""
				if name != "" {
					link = fmt.Sprintf("https://solian.app/accounts/%s/fortune/%s", name, res.CreatedAt.UTC().Format("20060102"))
				}
				if link != "" {
					linkBox := ui.Box().Style(s.Of(
						s.Width(s.Fill), s.Padding(10, 12), s.Radius(10), s.Background(iui.Base300.Alpha(0.55)),
					))
					linkBox.Children(func() {
						ui.Text(link).Style(s.Of(
							s.Font(iui.FontMono), s.FontSize(11.5), s.TextColor(iui.Dim),
							s.TextAlign(s.Center), s.Width(s.Fill),
						))
					})
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
						s.Justify(s.Center), s.Gap(8),
					)).Children(func() {
						iui.Button(locales.CopyLink(), iui.ButtonOptions{
							Size: iui.SizeSmall,
							OnClick: func() {
								ui.Current().WriteClipboard(link)
								showSnackbar(st.c, locales.LinkCopied())
							},
						})
						iui.ButtonPrimary(locales.OpenInBrowser(), iui.ButtonOptions{
							Size:    iui.SizeSmall,
							OnClick: func() { ui.Current().OpenURL(link) },
						})
					})
				}
			})
		})
	})
}
