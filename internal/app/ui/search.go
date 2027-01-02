package ui

import (
	"context"
	"strings"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// Optional search source interfaces implemented by *network.Client.
type (
	UniversalAccountSearchSource interface {
		SearchAccounts(ctx context.Context, query string, offset, take int) (network.AccountSearchPage, error)
	}
	PublisherSearchSource interface {
		SearchPublishers(ctx context.Context, query string) ([]network.PublisherProfile, error)
	}
	FediverseSearchSource interface {
		SearchFediverseActors(ctx context.Context, query string, limit int) ([]network.PublisherProfile, error)
	}
)

const (
	searchTabPosts    = "posts"
	searchTabAccounts = "accounts"
	searchTabRealms   = "realms"
	searchTabMessages = "messages"

	searchDebounceDelay  = 400 * time.Millisecond
	searchHeaderBand     = iui.HeaderHeight + 4
	searchAccountMaxW    = 560
	searchFilterPanelW   = 320
	searchCompactCutoffW = 460
)

type searchSectionMeta struct {
	key   string
	label func() string
	icon  rune
}

var searchSections = []searchSectionMeta{
	{key: searchTabPosts, label: locales.TabPosts, icon: icons.MaterialArticle},
	{key: searchTabAccounts, label: locales.SearchTabAccounts, icon: icons.MaterialPerson},
	{key: searchTabRealms, label: locales.TabRealms, icon: icons.MaterialPublic},
	{key: searchTabMessages, label: locales.SearchTabMessages, icon: icons.MaterialChat},
}

func searchSectionFor(key string) searchSectionMeta {
	for _, sec := range searchSections {
		if sec.key == key {
			return sec
		}
	}
	return searchSections[0]
}

// searchContext bundles the page-level signals shared between the floating pill
// search bar and the four section views.
type searchContext struct {
	app            *App
	wide           func() bool
	activeTab      *ui.Signal[string]
	rawQuery       *ui.Signal[string]
	debouncedQuery *ui.Signal[string]
	filtersVisible *ui.Signal[bool]
	scrollY        *ui.Signal[float32]
	loadingPill    *ui.Signal[bool]
}

func (sc *searchContext) tabSupportsFilters(tab string) bool {
	return tab == searchTabPosts || tab == searchTabMessages
}

// searchPage renders Solian's Universal Search screen: a floating pill header
// with an inline section picker (Posts, Accounts, Realms, Messages), debounced
// search input, and filter panel toggle over the active section's results.
func (a *App) searchPage(wide func() bool) {
	a.searchPageWithQuery(wide, "")
}

// searchPageWithQuery renders Universal Search with an optional initial query
// (from a deep link, widget or notification action).
func (a *App) searchPageWithQuery(wide func() bool, initialQuery string) {
	c := ui.Current()
	initialQuery = strings.TrimSpace(initialQuery)
	sc := &searchContext{
		app:            a,
		wide:           wide,
		activeTab:      ui.NewSignal(searchTabPosts),
		rawQuery:       ui.NewSignal(initialQuery),
		debouncedQuery: ui.NewSignal(initialQuery),
		filtersVisible: ui.NewSignal(false),
		scrollY:        ui.NewSignal[float32](0),
		loadingPill:    ui.NewSignal(false),
	}

	var debounceTimer *time.Timer
	cancelDebounce := func() {
		if debounceTimer != nil {
			debounceTimer.Stop()
			debounceTimer = nil
		}
	}
	ui.OnCleanup(cancelDebounce)

	commitNow := func(val string) {
		cancelDebounce()
		sc.debouncedQuery.Set(val)
	}

	ui.Watch(sc.rawQuery.Get, func(val, prev string) {
		if val == prev {
			return
		}
		cancelDebounce()
		if strings.TrimSpace(val) == "" {
			sc.debouncedQuery.Set("")
			return
		}
		target := val
		debounceTimer = time.AfterFunc(searchDebounceDelay, func() {
			c.Post(func() {
				if sc.rawQuery.Peek() == target {
					sc.debouncedQuery.Set(target)
				}
			})
		})
	})

	ui.Watch(sc.activeTab.Get, func(tab, prev string) {
		if tab == prev {
			return
		}
		sc.scrollY.Set(0)
		sc.loadingPill.Set(false)
	})

	page := ui.Box().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0),
	))
	page.Children(func() {
		// Active section body sits at y=0 and reserves searchHeaderBand at its
		// own top so results slide cleanly underneath the floating pill bar.
		ui.Box().Style(s.Of(
			s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0),
		)).Children(func() {
			ui.DynamicOn(sc.activeTab.Get, func(tab string) {
				switch tab {
				case searchTabAccounts:
					sc.accountsTab()
				case searchTabRealms:
					sc.realmsTab()
				case searchTabMessages:
					sc.messagesTab()
				default:
					sc.postsTab()
				}
			})
		})

		// Floating pill search header over the results.
		sc.pillHeader(commitNow)
	})
}

func (sc *searchContext) pillHeader(commitNow func(string)) {
	c := ui.Current()
	sectionMenuOpen := ui.NewSignal(false)
	surfaced := func() bool { return sc.scrollY.Get() > 12 }
	compactScope := func() bool { return c.Size().Get().Width < searchCompactCutoffW }

	band := ui.Box().Style(s.Of(
		s.Position(s.Absolute),
		s.Top(iui.PillSideGutter), s.Left(iui.PillSideGutter), s.Right(iui.PillSideGutter),
		s.Height(iui.PillSplitSize), s.ZIndex(40),
	))
	band.PassThrough(true)
	band.Children(func() {
		bar := iui.PillSurface(iui.PillSurfaceOptions{
			Radius:       iui.RadiusCapsule,
			Surfaced:     surfaced,
			Loading:      sc.loadingPill.Get,
			LoadingLabel: locales.NavSearch(),
		}, func() {
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(iui.PillSplitSize),
				s.Padding(0, 8), s.Gap(6), s.Align(s.Center),
			)).Children(func() {
				// Leading: Back when pushed with history, else drawer toggle on narrow windows.
				ui.Show(func() bool {
					return sc.app.nav.Router.CanGoBack() || !sc.wide()
				}, func() {
					ui.Dynamic(func() {
						if sc.app.nav.Router.CanGoBack() {
							iui.PillHeaderAction(locales.Back(), iui.GlyphIcon(icons.MaterialArrowBack), sc.app.popRoute)
							return
						}
						iui.PillHeaderAction(locales.OpenNavigation(), iui.GlyphIcon(icons.MaterialMenu), sc.app.toggleMenu)
					})
				})

				// Section picker inside the pill (Posts / Accounts / Realms / Messages).
				pickerBtn := ui.ButtonBase().Label(locales.SearchSectionPicker()).Tooltip(locales.SearchSectionPicker()).
					Style(s.Of(
						s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
						s.Height(36), s.Padding(0, 10), s.Radius(iui.RadiusCapsule),
						s.NoShrink(true),
						s.Background(s.Transparent), s.TextColor(iui.BaseContent),
						s.Hover(s.Background(iui.PillBg)),
						s.Pressed(s.Background(iui.Base300)),
						iui.ButtonMotion,
					))
				pickerBtn.OnClick(func() {
					sectionMenuOpen.Set(!sectionMenuOpen.Peek())
				})
				pickerBtn.Children(func() {
					ui.Dynamic(func() {
						sec := searchSectionFor(sc.activeTab.Get())
						iui.GlyphIcon(sec.icon).Element(18).Style(s.Of(
							s.Width(18), s.Height(18), s.NoShrink(true), s.TextColor(iui.BaseContent),
						))
						ui.Text(sec.label()).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
							s.LetterSpacing(-0.1), s.TextColor(iui.BaseContent), s.SingleLine(true),
						))
						if !compactScope() {
							iui.GlyphIcon(icons.MaterialExpandMore).Element(16).Style(s.Of(
								s.Width(16), s.Height(16), s.NoShrink(true), s.TextColor(iui.Dim),
							))
						}
					})
				})
				var sheetItems []iui.SheetItem
				for _, sec := range searchSections {
					itemSec := sec
					sheetItems = append(sheetItems, iui.SheetItem{
						Label: itemSec.label(),
						Icon:  iui.GlyphIcon(itemSec.icon),
						OnClick: func() {
							sc.activeTab.Set(itemSec.key)
						},
					})
				}
				iui.Sheet(pickerBtn, sectionMenuOpen, sheetItems, iui.SheetOptions{
					Label: locales.SearchSectionPicker(),
				})

				// Inline borderless search input floating on the pill surface.
				in := ui.TextInputBase(sc.rawQuery)
				in.CaretGlide(iui.CaretGlideDuration)
				in.BaseStyle(s.Of(
					s.Grow(1), s.Height(s.Fill), s.MinWidth(0),
					s.PaddingTop(0), s.PaddingBottom(0), s.PaddingStart(2), s.PaddingEnd(2),
					s.Background(s.Transparent), s.BorderWidth(0),
					s.Font(iui.FontSans), s.FontSize(14), s.LineHeight(1.3),
					s.TextColor(iui.BaseContent), s.CaretColor(iui.Primary), s.CaretWidth(iui.CaretWidth),
					s.SelectionColor(iui.Primary.Alpha(0.30)), s.PlaceholderColor(iui.Faint.Alpha(0.80)),
				))
				in.FocusRing(false)
				in.Search()
				in.Placeholder(locales.SearchPlaceholder())
				in.Label(locales.SearchPlaceholder())
				in.OnSubmit(func() {
					commitNow(sc.rawQuery.Peek())
				})
				in.OnTextKey(func(k ui.TextKey) bool {
					if k.Key == ui.KeyEscape && k.Mods == 0 && sc.rawQuery.Peek() != "" {
						sc.rawQuery.Set("")
						commitNow("")
						return true
					}
					return false
				})

				// Animated clear button when the field is non-empty.
				ui.Show(func() bool { return sc.rawQuery.Get() != "" }, func() {
					clr := ui.ButtonBase().Label(locales.ClearSearch()).Tooltip(locales.ClearSearch()).Style(s.Of(
						s.Width(28), s.Height(28), s.NoShrink(true), s.Radius(iui.RadiusCapsule),
						s.Align(s.Center), s.Justify(s.Center),
						s.Background(s.Transparent), s.TextColor(iui.Dim),
						s.Hover(s.Background(iui.PillBg), s.TextColor(iui.BaseContent)),
						iui.FloatMotion,
						s.Enter(s.Opacity(0), s.Scale(0.85)),
						s.Exit(s.Opacity(0), s.Scale(0.85)),
					))
					clr.OnClick(func() {
						sc.rawQuery.Set("")
						commitNow("")
						in.Focus()
					})
					clr.Children(func() {
						iui.GlyphIcon(icons.MaterialClose).Element(18).Style(s.Of(
							s.Width(18), s.Height(18), s.TextColor(iui.Dim),
						))
					})
				})

				// Trailing filter panel toggle (enabled on Posts and Messages tabs).
				ui.Box().Style(s.Of(s.Width(38), s.Height(38), s.NoShrink(true))).Children(func() {
					ui.Dynamic(func() {
						tab := sc.activeTab.Get()
						supported := sc.tabSupportsFilters(tab)
						visible := sc.filtersVisible.Get()
						label := locales.SearchShowFilters()
						icon := icons.MaterialFilterList
						if visible && supported {
							label = locales.SearchHideFilters()
							icon = icons.MaterialFilterListOff
						}
						btn := ui.ButtonBase().Label(label).Tooltip(label).Style(s.Of(
							s.Width(38), s.Height(38), s.NoShrink(true), s.Radius(iui.RadiusCapsule),
							s.Align(s.Center), s.Justify(s.Center),
							s.Background(s.Transparent), s.TextColor(iui.BaseContent),
							s.Hover(s.Background(iui.PillBg)),
							s.Pressed(s.Background(iui.Base300)),
							s.When(func() bool { return visible && supported },
								s.Background(iui.RailActiveBg), s.TextColor(iui.RailActiveInk)),
							s.Disabled(s.Opacity(0.35), s.Cursor(s.CursorDefault)),
							iui.ButtonMotion,
						))
						if !supported {
							btn.Disabled(true)
						} else {
							btn.OnClick(func() {
								sc.filtersVisible.Set(!sc.filtersVisible.Peek())
							})
						}
						btn.Children(func() {
							ink := iui.BaseContent
							if visible && supported {
								ink = iui.RailActiveInk
							}
							iui.GlyphIcon(icon).Element(20).Style(s.Of(
								s.Width(20), s.Height(20), s.TextColor(ink),
							))
						})
					})
				})
			})
		})
		bar.Style(s.Of(s.Width(s.Fill), s.Height(iui.PillSplitSize)))
	})
}

func filterChip(label string, active func() bool, onClick func()) {
	btn := ui.ButtonBase().Label(label).Style(s.Of(
		s.Height(30), s.Padding(0, 12), s.Radius(iui.RadiusCapsule),
		s.Align(s.Center), s.Justify(s.Center),
		s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold),
		s.Background(iui.CardBg), s.TextColor(iui.Dim),
		s.Hover(s.Background(iui.PillBg), s.TextColor(iui.BaseContent)),
		s.When(active, s.Background(iui.RailActiveBg), s.TextColor(iui.RailActiveInk)),
		headerMotion,
	))
	btn.OnClick(onClick)
	btn.Children(func() { ui.Text(label) })
}

func searchIconChip(icon rune, label string, active func() bool, onClick func()) {
	btn := ui.ButtonBase().Label(label).Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Gap(5),
		s.Height(30), s.Padding(0, 11), s.Radius(iui.RadiusCapsule),
		s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold),
		s.Background(iui.Base200), s.TextColor(iui.Dim),
		s.Hover(s.Background(iui.PillBg), s.TextColor(iui.BaseContent)),
		s.When(active, s.Background(iui.RailActiveBg), s.TextColor(iui.RailActiveInk)),
		headerMotion,
	))
	btn.OnClick(onClick)
	btn.Children(func() {
		ui.Dynamic(func() {
			ink := iui.Dim
			if active != nil && active() {
				ink = iui.RailActiveInk
			}
			iui.GlyphIcon(icon).Element(15).Style(s.Of(
				s.Width(15), s.Height(15), s.NoShrink(true), s.TextColor(ink),
			))
			ui.Text(label).Style(s.Of(s.TextColor(ink), s.SingleLine(true)))
		})
	})
}

// parseSearchDate parses a YYYY-MM-DD date string into a UTC timestamp at the
// start or end of that day. Empty or invalid strings return nil.
func parseSearchDate(raw string, endOfDay bool) *time.Time {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	t, err := time.Parse("2006-01-02", trimmed)
	if err != nil {
		return nil
	}
	if endOfDay {
		t = time.Date(t.Year(), t.Month(), t.Day(), 23, 59, 59, 0, time.UTC)
	} else {
		t = time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	}
	return &t
}

func parseSearchUnix(raw string, endOfDay bool) *int64 {
	t := parseSearchDate(raw, endOfDay)
	if t == nil {
		return nil
	}
	sec := t.Unix()
	return &sec
}
