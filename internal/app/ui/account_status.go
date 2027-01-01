package ui

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/i18n"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
	"src.solsynth.dev/islandui/iuf/ui/netimage"
)

// Status type and attitude helpers, mirroring Solian's account_status_utils.dart.

func statusTypeColor(t int) s.Color {
	switch t {
	case network.StatusTypeBusy:
		return s.LightDark(s.Hex("#c26a00"), s.Hex("#ffb74d"))
	case network.StatusTypeDoNotDisturb:
		return s.LightDark(s.Hex("#bf360c"), s.Hex("#ff8a65"))
	case network.StatusTypeInvisible:
		return iui.Faint
	default:
		return iui.Online
	}
}

func accountStatusIndicatorColor(sc *network.AccountStatus) s.Color {
	if sc == nil {
		return iui.Faint
	}
	if sc.IsIdleOrOnline() {
		return iui.Warning
	}
	if sc.Type == network.StatusTypeDefault {
		if sc.IsOnline {
			return iui.Online
		}
		return iui.Faint
	}
	return statusTypeColor(sc.Type)
}

func accountStatusTypeLabel(sc *network.AccountStatus) string {
	if sc == nil {
		return locales.StatusOffline()
	}
	if sc.IsIdleOrOnline() {
		return locales.StatusIdle()
	}
	switch sc.Type {
	case network.StatusTypeBusy:
		return locales.StatusBusy()
	case network.StatusTypeDoNotDisturb:
		return locales.StatusNotDisturb()
	case network.StatusTypeInvisible:
		return locales.StatusInvisible()
	}
	if sc.IsOnline {
		return locales.StatusOnline()
	}
	return locales.StatusOffline()
}

func accountStatusDisplayLabel(sc *network.AccountStatus) string {
	if sc != nil {
		if label := strings.TrimSpace(sc.Label); label != "" {
			return label
		}
	}
	return accountStatusTypeLabel(sc)
}

func accountStatusOnlineDeviceLabel(sc *network.AccountStatus) string {
	if sc == nil || !sc.IsOnline || len(sc.OnlineDevices) == 0 {
		return ""
	}
	return sc.OnlineDevices[0].DisplayName()
}

func statusTypeIcon(attitude int) (iui.Icon, bool) {
	switch attitude {
	case network.StatusAttitudePositive:
		return iui.FilledGlyphIcon(icons.MaterialSunny), true
	case network.StatusAttitudeNegative:
		return iui.FilledGlyphIcon(icons.MaterialRainy), true
	default:
		return iui.Icon{}, false
	}
}

func statusFileURL(server string, f *network.File) string {
	if f == nil {
		return ""
	}
	return network.FileURL(server, f.ID, f.URL)
}

// activityMetaText reads a string at a nested key of a status/activity meta map.
func activityMetaText(meta map[string]any, keys ...string) string {
	var cur any = meta
	for _, key := range keys {
		m, ok := cur.(map[string]any)
		if !ok {
			return ""
		}
		cur = m[key]
	}
	if s, ok := cur.(string); ok {
		return strings.TrimSpace(s)
	}
	return ""
}

// statusActivityTitle mirrors getActivityTitle(label, meta).
func statusActivityTitle(label string, meta map[string]any) string {
	if large := activityMetaText(meta, "assets", "large_text"); large != "" {
		return large
	}
	return strings.TrimSpace(label)
}

// statusActivitySubtitle mirrors getActivitySubtitle(meta).
func statusActivitySubtitle(meta map[string]any) string {
	return activityMetaText(meta, "assets", "small_text")
}

// statusDetailsLines mirrors buildActivityDetails in Solian's activity_utils.
func statusDetailsLines(sc *network.AccountStatus) []string {
	if sc == nil || sc.Meta == nil {
		return []string{"No activity details available"}
	}
	meta := sc.Meta
	lines := make([]string, 0, 8)
	if large := activityMetaText(meta, "assets", "large_text"); large != "" {
		lines = append(lines, large)
	}
	if small := activityMetaText(meta, "assets", "small_text"); small != "" {
		lines = append(lines, small)
	}
	if v, ok := meta["details"]; ok {
		lines = append(lines, fmt.Sprintf("Details: %v", v))
	}
	if v, ok := meta["state"]; ok {
		lines = append(lines, fmt.Sprintf("State: %v", v))
	}
	if ts, ok := meta["timestamps"].(map[string]any); ok {
		if start, ok := activityInt64(ts["start"]); ok {
			lines = append(lines, "Started: "+time.Unix(start, 0).Local().Format("2006-01-02 15:04:05"))
		}
		if end, ok := activityInt64(ts["end"]); ok {
			lines = append(lines, "Ends: "+time.Unix(end, 0).Local().Format("2006-01-02 15:04:05"))
		}
	}
	if party, ok := meta["party"].(map[string]any); ok {
		if size, ok := party["size"].([]any); ok && len(size) >= 2 {
			lines = append(lines, fmt.Sprintf("Party: %v/%v", size[0], size[1]))
		}
	}
	if v, ok := meta["instance"]; ok {
		lines = append(lines, fmt.Sprintf("Instance: %v", v))
	}
	skip := map[string]bool{
		"details": true, "state": true, "timestamps": true,
		"assets": true, "party": true, "secrets": true, "instance": true,
	}
	extra := make([]string, 0)
	for key, value := range meta {
		if skip[key] {
			continue
		}
		extra = append(extra, fmt.Sprintf("%s: %v", key, value))
	}
	sort.Strings(extra)
	lines = append(lines, extra...)
	return lines
}

func activityInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case float64:
		return int64(n), true
	case int:
		return int64(n), true
	case int64:
		return n, true
	}
	return 0, false
}

// statusActivityDetailsDialog shows the long-press activity details dialog.
func statusActivityDetailsDialog(open *ui.Signal[*network.AccountStatus]) {
	iui.DialogFor(open, iui.DialogOptions{
		Title:      locales.ActivityDetails(),
		CloseLabel: locales.Close(),
		MaxWidth:   420,
		MaxHeight:  480,
	}, func(sc *network.AccountStatus) {
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Padding(16, 16, 20, 20), s.Gap(8),
		)).Children(func() {
			for _, line := range statusDetailsLines(sc) {
				ui.Text(line).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13.5), s.LineHeight(1.45),
					s.TextColor(iui.BaseContent),
				))
			}
		})
	})
}

type statusInlineOptions struct {
	Title          string
	TitleTooltip   string
	Attitude       int
	HasAttitude    bool
	Meta           string
	IndicatorColor s.Color
	ShowIdleBadge  bool
	PaddingX       float32
	PaddingY       float32
	OnLongPress    func()
}

// statusInlineView renders Solian's AccountStatusInline: presence mark, the
// status line, an optional idle badge and muted detail.
func statusInlineView(o statusInlineOptions) ui.Element {
	indicatorColor := o.IndicatorColor
	if indicatorColor == (s.Color{}) {
		indicatorColor = iui.Primary
	}
	mood, hasMood := statusTypeIcon(o.Attitude)
	if !o.HasAttitude {
		hasMood = false
	}
	size := float32(16)
	if hasMood {
		size = 18
	}
	row := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(12),
		s.PaddingX(o.PaddingX), s.PaddingY(o.PaddingY), s.MinWidth(0),
	))
	if o.OnLongPress != nil {
		row.OnLongPress(o.OnLongPress)
	}
	row.Children(func() {
		icon := mood
		if !hasMood {
			icon = iui.FilledGlyphIcon(icons.MaterialCircle)
		}
		icon.Element(size).Style(s.Of(
			s.Width(size), s.Height(size), s.TextColor(indicatorColor), s.NoShrink(true),
		))
		content := ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(6),
		))
		if o.TitleTooltip != "" {
			content.Tooltip(o.TitleTooltip)
		}
		content.Children(func() {
			ui.Text(o.Title).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13.5), s.LineHeight(1.35),
				s.TextColor(iui.BaseContent), s.SingleLine(true), s.MinWidth(0),
			))
			if o.ShowIdleBadge {
				ui.Box().Style(s.Of(
					s.Padding(1, 6), s.Radius(4), s.NoShrink(true),
					s.Background(iui.Warning.Alpha(0.15)),
				)).Children(func() {
					ui.Text(locales.Idle()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(11), s.TextColor(iui.Warning),
					))
				})
			}
			if o.Meta != "" {
				ui.Text(o.Meta).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
					s.SingleLine(true), s.MinWidth(0),
				))
			}
		})
	})
	return row
}

type statusCardOptions struct {
	Server         string
	Title          string
	Subtitle       string
	TrailingText   string
	TrailingIcon   iui.Icon
	Icon           *network.File
	Background     *network.File
	IndicatorColor s.Color
	Attitude       int
	HasAttitude    bool
	ShowIdleBadge  bool
	PaddingX       float32
	PaddingY       float32
	OnLongPress    func()
}

// statusCardView renders Solian's AccountStatusCard: the artwork card used
// for a status with an icon or background.
func statusCardView(o statusCardOptions) ui.Element {
	hasBackground := o.Background != nil && statusFileURL(o.Server, o.Background) != ""
	hasIcon := o.Icon != nil && statusFileURL(o.Server, o.Icon) != ""
	indicatorColor := o.IndicatorColor
	if indicatorColor == (s.Color{}) {
		indicatorColor = iui.Primary
	}
	mood, hasMood := statusTypeIcon(o.Attitude)
	if !o.HasAttitude {
		hasMood = false
	}
	titleColor := iui.BaseContent
	subColor := iui.Dim
	trailingColor := iui.Dim
	if hasBackground {
		titleColor = s.Hex("#ffffff")
		subColor = s.RGBA(255, 255, 255, 0.92)
		trailingColor = s.RGBA(255, 255, 255, 0.82)
	}
	titleMaxLines := 1
	if hasBackground {
		titleMaxLines = 2
	}
	subtitle := strings.TrimSpace(o.Subtitle)
	if subtitle == o.Title {
		subtitle = ""
	}

	buildRow := func() {
		row := ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(12), s.MinWidth(0),
		))
		row.Children(func() {
			leadSize := float32(40)
			if hasBackground {
				leadSize = 48
			}
			leadRadius := float32(12)
			if hasBackground {
				leadRadius = 14
			}
			lead := ui.Box().Style(s.Of(
				s.Width(leadSize), s.Height(leadSize), s.NoShrink(true), s.Radius(leadRadius),
				s.Overflow(s.Clip),
			))
			if hasIcon {
				url := statusFileURL(o.Server, o.Icon)
				lead.Style(s.Background(iui.Base300))
				lead.Children(func() {
					netimage.Image(url, netimage.Options{Placeholder: iui.Base300, Fit: ui.Cover, MaxSide: 96}).
						Style(s.Of(s.Width(s.Fill), s.Height(s.Fill)))
				})
			} else {
				bg := iui.PrimaryContainer
				ink := indicatorColor
				if hasBackground {
					bg = s.RGBA(255, 255, 255, 0.24)
					ink = s.Hex("#ffffff")
				}
				lead.Style(s.Of(s.Background(bg), s.Align(s.Center), s.Justify(s.Center)))
				lead.Children(func() {
					displayIcon := mood
					if !hasMood {
						displayIcon = iui.FilledGlyphIcon(icons.MaterialCircle)
					}
					size := float32(16)
					if hasBackground || hasMood {
						size = 20
					}
					displayIcon.Element(size).Style(s.Of(
						s.Width(size), s.Height(size), s.TextColor(ink),
					))
				})
			}
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(1))).Children(func() {
				ui.Text(o.Title).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(16), s.FontWeight(s.Semibold),
					s.LineHeight(1.25), s.TextColor(titleColor), s.MaxLines(titleMaxLines),
				))
				if subtitle != "" {
					ui.Text(subtitle).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.TextColor(subColor), s.SingleLine(true),
					))
				}
				if o.TrailingText != "" || !o.TrailingIcon.Empty() {
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(4), s.MinWidth(0),
					)).Children(func() {
						if !o.TrailingIcon.Empty() {
							o.TrailingIcon.Element(13).Style(s.Of(
								s.Width(13), s.Height(13), s.TextColor(trailingColor), s.NoShrink(true),
							))
						}
						if o.TrailingText != "" {
							ui.Text(o.TrailingText).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(12), s.TextColor(trailingColor), s.SingleLine(true),
							))
						}
					})
				}
			})
			if o.ShowIdleBadge {
				bg := iui.Warning.Alpha(0.15)
				ink := iui.Warning
				if hasBackground {
					bg = s.RGBA(255, 255, 255, 0.24)
					ink = s.Hex("#ffffff")
				}
				ui.Box().Style(s.Of(
					s.Padding(5, 8), s.Radius(iui.RadiusCapsule), s.Background(bg), s.NoShrink(true),
				)).Children(func() {
					ui.Text(locales.Idle()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(ink),
					))
				})
			}
		})
	}

	card := ui.Box().Style(s.Of(
		s.Direction(s.Vertical), s.Width(s.Fill), s.Radius(12), s.Background(iui.CardBg),
		s.Overflow(s.Clip), s.MinWidth(0),
	))
	if hasBackground {
		card.Style(s.Of(s.Position(s.Relative), s.AspectRatio(16.0/9.0)))
	} else if o.PaddingX > 0 || o.PaddingY > 0 {
		card.Style(s.Of(s.Padding(o.PaddingY, o.PaddingX)))
	} else {
		card.Style(s.Of(s.Padding(16)))
	}
	if o.OnLongPress != nil {
		card.OnLongPress(o.OnLongPress)
	}
	card.Children(func() {
		if hasBackground {
			backdrop := ui.Box().Style(s.Of(
				s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0),
				s.Background(iui.Base300), s.Overflow(s.Clip),
			))
			backdrop.Children(func() {
				netimage.Image(statusFileURL(o.Server, o.Background), netimage.Options{
					Placeholder: iui.Base300, Fit: ui.Cover, MaxSide: 960,
				}).Style(s.Of(s.Width(s.Fill), s.Height(s.Fill)))
			})
			ui.Box().Style(s.Of(
				s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0),
				s.Background(s.RGBA(0, 0, 0, 0.28)),
			))
			foot := ui.Box().Style(s.Of(
				s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0),
				s.Padding(16), s.Background(s.RGBA(0, 0, 0, 0.20)),
			))
			foot.Children(func() { buildRow() })
		} else {
			buildRow()
		}
	})
	return card
}

// statusStateCard renders Solian's _StatusStateCard (loading/unavailable/no custom).
func statusStateCard(icon iui.Icon, title, subtitle string, paddingX, paddingY float32) ui.Element {
	if paddingX == 0 && paddingY == 0 {
		paddingX, paddingY = 26, 12
	}
	row := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(12),
		s.PaddingY(paddingY), s.PaddingX(paddingX), s.MinWidth(0),
	))
	row.Children(func() {
		icon.Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.Faint), s.NoShrink(true)))
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			ui.Text(title).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.BaseContent), s.SingleLine(true),
			))
			if subtitle != "" {
				ui.Text(subtitle).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.MaxLines(2),
				))
			}
		})
	})
	return row
}

// accountStatusWidget renders AccountStatusWidget for a profile or preview:
// the compact inline line without artwork or the full card with artwork.
func accountStatusWidget(
	server string,
	status *network.AccountStatus,
	lastSeen *time.Time,
	now time.Time,
	locale string,
	padX, padY float32,
	onDetails func(*network.AccountStatus),
) ui.Element {
	if status == nil {
		return statusStateCard(iui.FilledGlyphIcon(icons.MaterialCircle),
			accountStatusDisplayLabel(nil), locales.StatusNoCustom(), padX, padY)
	}
	hasMedia := status.Icon != nil || status.Background != nil
	title := statusActivityTitle(status.Label, status.Meta)
	if title == "" {
		title = accountStatusDisplayLabel(status)
	}
	meta := statusActivitySubtitle(status.Meta)
	if meta == "" {
		meta = accountStatusOnlineDeviceLabel(status)
	}
	if meta == "" && !status.IsOnline && lastSeen != nil {
		meta = relativeTime(locale, now, *lastSeen)
	}
	var longPress func()
	if status.IsCustomized && onDetails != nil {
		cp := status
		longPress = func() { onDetails(cp) }
	}
	attitude := status.Attitude
	hasAttitude := status.IsCustomized
	if !hasMedia {
		var tooltip string
		if status.IsCustomized && status.Meta != nil {
			tooltip = strings.Join(statusDetailsLines(status), "\n")
		}
		opts := statusInlineOptions{
			Title:          title,
			TitleTooltip:   tooltip,
			Attitude:       attitude,
			HasAttitude:    hasAttitude,
			Meta:           meta,
			IndicatorColor: accountStatusIndicatorColor(status),
			ShowIdleBadge:  status.IsIdleOrOnline(),
			PaddingX:       padX,
			PaddingY:       padY,
			OnLongPress:    longPress,
		}
		if !status.IsCustomized {
			wrap := ui.Box().Style(s.Of(s.Width(s.Fill), s.Opacity(0.85)))
			wrap.Children(func() { statusInlineView(opts) })
			return wrap
		}
		return statusInlineView(opts)
	}
	subtitle := strings.TrimSpace(status.Symbol)
	if subtitle == "" {
		subtitle = accountStatusTypeLabel(status)
	}
	opts := statusCardOptions{
		Server:         server,
		Title:          title,
		Subtitle:       subtitle,
		TrailingText:   meta,
		Icon:           status.Icon,
		Background:     status.Background,
		IndicatorColor: accountStatusIndicatorColor(status),
		Attitude:       attitude,
		HasAttitude:    hasAttitude,
		ShowIdleBadge:  status.IsIdleOrOnline(),
		PaddingX:       padX,
		PaddingY:       padY,
		OnLongPress:    longPress,
	}
	if !status.IsCustomized {
		wrap := ui.Box().Style(s.Of(s.Width(s.Fill), s.Opacity(0.85)))
		wrap.Children(func() { statusCardView(opts) })
		return wrap
	}
	return statusCardView(opts)
}

// accountStatusCreationView renders AccountStatusCreationWidget: the status
// itself when customized, else the add-a-status prompt.
func (a *App) accountStatusCreationView(
	status *network.AccountStatus,
	loading bool,
	errMsg string,
	now time.Time,
	locale string,
	onOpen func(),
	onDetails func(*network.AccountStatus),
) ui.Element {
	var inner func()
	if loading && (status == nil || (status.ID == "" && !status.IsCustomized)) {
		inner = func() {
			statusStateCard(iui.GlyphIcon(icons.MaterialMoreHoriz), locales.Loading(), locales.StatusFetching(), 16, 8)
		}
	} else if errMsg != "" && (status == nil || (status.ID == "" && !status.IsCustomized)) {
		inner = func() {
			statusStateCard(iui.GlyphIcon(icons.MaterialError), locales.StatusUnavailable(), errMsg, 16, 8)
		}
	} else if status != nil && status.IsCustomized {
		inner = func() {
			accountStatusWidget(a.session.Server, status, nil, now, locale, 16, 8, nil)
		}
	} else {
		inner = func() {
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Padding(8, 16), s.Gap(4), s.Opacity(0.85),
			)).Children(func() {
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4),
				)).Children(func() {
					iui.GlyphIcon(icons.MaterialKeyboardArrowUp).Element(20).Style(s.Of(
						s.Width(20), s.Height(20), s.TextColor(iui.BaseContent),
					))
					ui.Text(locales.StatusCreate()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Medium),
						s.TextColor(iui.BaseContent),
					))
				})
				ui.Text(locales.StatusCreateHint()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
				))
			})
		}
	}
	actionLabel := locales.StatusCreate()
	if status != nil && status.IsCustomized {
		actionLabel = accountStatusDisplayLabel(status)
	}
	btn := ui.ButtonBase().Label(actionLabel).Style(s.Of(
		s.Direction(s.Vertical), s.Width(s.Fill), s.Align(s.Stretch), s.MinWidth(0),
		s.Padding(0), s.Radius(iui.RadiusCard), s.Background(s.Transparent),
		s.Hover(s.Background(iui.CardBgHover)), cardMotion,
	))
	btn.OnClick(onOpen)
	if status != nil && status.IsCustomized && onDetails != nil {
		cp := *status
		btn.OnLongPress(func() { onDetails(&cp) })
	}
	btn.Children(inner)
	return btn
}

// statusClearTimeLabel formats a resolved cleared_at in the given locale.
func statusClearTimeLabel(locale string, t *time.Time) string {
	if t == nil {
		return ""
	}
	return i18n.FormatDate(locale, *t, i18n.DateOptions{Skeleton: "MMMdjm"})
}

// statusDurationLabel formats minutes/hours abbreviations for the status
// clear-time presets.
func statusMinutesAbbrev(n int) string { return locales.MinutesAbbrev(fmt.Sprintf("%d", n)) }
func statusHoursAbbrev(n int) string   { return locales.HoursAbbrev(fmt.Sprintf("%d", n)) }
