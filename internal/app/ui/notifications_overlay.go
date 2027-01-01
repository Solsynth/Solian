package ui

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// Top notification overlay: a port of Solian's NotificationOverlay,
// AnimatedNotificationItem and _SystemNotificationCapsule
// (socommon/packages/island_ui_foundation/lib/src/components/notification_overlay.dart,
// lib/notifications/notification_item.dart, lib/core/notification.dart).
//
// One lane of capsules at the top of the screen, the sibling of the task
// pill at the bottom: a capsule drops in from above the lane as a bare
// leading circle (the topic glyph wrapped in its countdown ring), then
// unfolds the title and the body line beside it, and retracts back to the
// circle on dismiss. Tapping it opens the notifications dialog; resting the
// pointer on it holds its countdown.
//
// On desktop the capsules float in a system-wide top overlay window
// (notification_overlay_window.dart) so they show over other apps; on phones
// and browsers, which open no windows, the same lane stacks onto the app's
// own canvas through ui.OverlayTop.

const (
	// notificationBaseDuration is how long a notice shows before it dismisses
	// itself (kNotificationBaseDuration).
	notificationBaseDuration = 5 * time.Second
	// notificationNarrowLimit is how many capsules stack before the rest fold
	// into a "+N" badge (kNarrowNotificationVisibleLimit).
	notificationNarrowLimit = 5

	notificationCapsuleLeading float32 = 36 // _NotificationLeading.size
	notificationCapsuleGlyph   float32 = 18 // size * 0.5
	notificationExpandInset    float32 = 10 // UnfoldReveal(inset: 10)
	notificationPayloadTrail   float32 = 4  // Padding(right: 4)
	notificationTextGap        float32 = 6  // SizedBox(width: 6)
	notificationCloseSize      float32 = 24 // IconButton 24×24

	// The top overlay window: 520 wide, five 64 DIP rows plus 24 DIPs of
	// padding (_kTopOverlayWidth, _kTopOverlayRowHeight,
	// _kTopOverlayVerticalPadding, _kTopOverlayMaxVisibleRows).
	notificationWindowWidth  = 520
	notificationWindowHeight = 5*64 + 24
	notificationWindowTop    = 16

	// The capsule's beats (_SystemNotificationCapsule and
	// AnimatedNotificationItem): the sentence starts unfolding 280 ms after
	// the drop lands, over 320 ms, and retracts over 160 ms; the capsule
	// drops in over 300 ms and leaves over 250 ms.
	notificationExpandDelay      = 220 * time.Millisecond
	notificationExpandDuration   = iui.DurationSlow
	notificationCollapseDuration = 140 * time.Millisecond
	notificationEnterDuration    = iui.DurationSlow
	notificationExitDuration     = iui.DurationBase
)

var (
	// notificationUnfoldMotion unfolds the sentence beside the leading ring
	// and retracts it while the capsule is still on screen.
	notificationUnfoldMotion = ui.Animate(&ui.Transition{
		Animation:    ui.Animation{Duration: notificationExpandDuration, Ease: iui.EaseOut, Delay: notificationExpandDelay},
		Opacity:      true,
		ExitDuration: notificationCollapseDuration,
		ExitEase:     iui.EaseIn,
		ExitDelay:    -1,
	})
	// notificationEnterMotion drops a capsule in from above the lane while it
	// takes its room, and lifts it back out as it leaves.
	notificationEnterMotion = ui.Animate(&ui.Transition{
		Animation:    ui.Animation{Duration: notificationEnterDuration, Ease: iui.EaseOut},
		Opacity:      true,
		Pose:         true,
		ExitDuration: notificationExitDuration,
		ExitEase:     iui.EaseIn,
	})
)

// Topic tones, as Solian's _SystemNotificationCapsule._tone picks them:
// login notices amber, wallet notices green, friend requests the accent, the
// rest the primary color.
var (
	noticeAmberTone = s.LightDark(s.Hex("#ff8f00"), s.Hex("#ffca28")) // amber 800 / amber 400
	noticeGreenTone = s.LightDark(s.Hex("#388e3c"), s.Hex("#66bb6a")) // green 700 / green 400
)

// overlayNotice is one notice in the top lane, minted from SnNotification as
// Solian's NotificationItem.system does.
type overlayNotice struct {
	ID        string
	Topic     string
	Title     string
	Subtitle  string
	Body      string
	Pfp       string
	ActionURI string
	CreatedAt time.Time
	Duration  time.Duration
	dismissed *ui.Signal[bool]
}

// noticeTimer tracks one notice's auto-dismiss countdown so pausing over a
// capsule can hold and resume it where it stood.
type noticeTimer struct {
	deadline  time.Time
	remaining time.Duration
	cancel    func()
	running   bool
}

// notificationOverlayStore holds the open notices and their auto-dismiss
// timers, as Solian's NotificationState does. A dismissed notice stays in
// the list until its exit animation is done, flagged, so its row can leave
// on screen.
type notificationOverlayStore struct {
	items        *ui.Signal[[]*overlayNotice]
	paused       *ui.Signal[bool]
	dialogOpen   *ui.Signal[bool]
	timers       map[string]*noticeTimer
	removeTimers map[string]func()

	// The desktop top overlay window.
	win           *overlayWindow
	winShown      *ui.Signal[bool]
	winWant       bool
	winSyncPosted bool
}

func newNotificationOverlayStore() *notificationOverlayStore {
	return &notificationOverlayStore{
		items:        ui.NewSignalFunc[[]*overlayNotice](nil, nil),
		paused:       ui.NewSignal(false),
		dialogOpen:   ui.NewSignal(false),
		timers:       map[string]*noticeTimer{},
		removeTimers: map[string]func(){},
		winShown:     ui.NewSignal(false),
	}
}

// parsePushedNotification reads a notifications.new packet into a notice, as
// Solian's parsePushedNotification does: every text is optional, body comes
// from content on packets, and a payload without an id or topic is rejected.
func parsePushedNotification(data json.RawMessage, now time.Time) (overlayNotice, bool) {
	var raw struct {
		ID        string          `json:"id"`
		Topic     string          `json:"topic"`
		Title     string          `json:"title"`
		Subtitle  string          `json:"subtitle"`
		Body      string          `json:"body"`
		Content   string          `json:"content"`
		CreatedAt string          `json:"created_at"`
		Meta      json.RawMessage `json:"meta"`
	}
	if err := json.Unmarshal(data, &raw); err != nil || raw.ID == "" || raw.Topic == "" {
		return overlayNotice{}, false
	}
	body := raw.Body
	if body == "" {
		body = raw.Content
	}
	created := now
	if t, err := time.Parse(time.RFC3339, raw.CreatedAt); err == nil {
		created = t
	}
	var pfp, action string
	if len(raw.Meta) > 0 {
		var meta map[string]any
		if json.Unmarshal(raw.Meta, &meta) == nil {
			if v, ok := meta["pfp"].(string); ok {
				pfp = v
			}
			if v, ok := meta["action_uri"].(string); ok {
				action = v
			}
		}
	}
	return overlayNotice{
		ID:        raw.ID,
		Topic:     raw.Topic,
		Title:     raw.Title,
		Subtitle:  raw.Subtitle,
		Body:      body,
		Pfp:       pfp,
		ActionURI: action,
		CreatedAt: created,
		Duration:  notificationBaseDuration,
		dismissed: ui.NewSignal(false),
	}, true
}

// pushNotice adds a notice to the top lane and starts its countdown, as
// NotificationState.add does. A notice already on screen is left alone.
func (a *App) pushNotice(c *ui.Context, n overlayNotice) {
	if a.notices == nil || n.ID == "" {
		return
	}
	if n.Duration <= 0 {
		n.Duration = notificationBaseDuration
	}
	if n.dismissed == nil {
		n.dismissed = ui.NewSignal(false)
	}
	list := a.notices.items.Peek()
	for _, existing := range list {
		if existing.ID == n.ID {
			return
		}
	}
	next := make([]*overlayNotice, len(list)+1)
	copy(next, list)
	next[len(list)] = &n
	a.notices.items.Set(next)
	a.startNoticeTimer(c, n.ID, n.Duration)
}

func (a *App) startNoticeTimer(c *ui.Context, id string, d time.Duration) {
	if c == nil || d <= 0 {
		return
	}
	t := &noticeTimer{deadline: c.Now().Add(d), remaining: d, running: true}
	t.cancel = c.After(d, func() { a.dismissNotice(c, id) })
	a.notices.timers[id] = t
}

// pauseNotices holds every auto-dismiss countdown while the pointer rests on
// a capsule and resumes them on leave, as NotificationOverlay's
// pauseAutoDismiss does.
func (a *App) pauseNotices(c *ui.Context, paused bool) {
	if a.notices == nil || c == nil || a.notices.paused.Peek() == paused {
		return
	}
	a.notices.paused.Set(paused)
	now := c.Now()
	for id, t := range a.notices.timers {
		if paused {
			if t.running {
				t.cancel()
				t.cancel = nil
				t.remaining = max(t.deadline.Sub(now), 0)
				t.running = false
			}
			continue
		}
		if !t.running && t.remaining > 0 {
			t.deadline = now.Add(t.remaining)
			t.running = true
			t.cancel = c.After(t.remaining, func() { a.dismissNotice(c, id) })
		}
	}
}

// dismissNotice withdraws a notice: its capsule retracts and slides out, and
// the entry leaves the list once the exit is done, as
// AnimatedNotificationItem's reverse → onRemove does.
func (a *App) dismissNotice(c *ui.Context, id string) {
	if a.notices == nil {
		return
	}
	if t, ok := a.notices.timers[id]; ok {
		if t.cancel != nil {
			t.cancel()
		}
		delete(a.notices.timers, id)
	}
	var target *overlayNotice
	for _, n := range a.notices.items.Peek() {
		if n.ID == id {
			target = n
			break
		}
	}
	if target == nil || target.dismissed.Peek() {
		return
	}
	target.dismissed.Set(true)
	if c != nil && a.notices.removeTimers[id] == nil {
		a.notices.removeTimers[id] = c.After(notificationExitDuration+40*time.Millisecond, func() { a.removeNotice(id) })
	}
}

// removeNotice drops a notice from the list for good.
func (a *App) removeNotice(id string) {
	if a.notices == nil {
		return
	}
	delete(a.notices.removeTimers, id)
	list := a.notices.items.Peek()
	next := make([]*overlayNotice, 0, len(list))
	for _, n := range list {
		if n.ID != id {
			next = append(next, n)
		}
	}
	if len(next) != len(list) {
		a.notices.items.Set(next)
	}
}

// clearNotices drops every notice and timer, as on sign-out.
func (a *App) clearNotices() {
	if a.notices == nil {
		return
	}
	for id, t := range a.notices.timers {
		if t.cancel != nil {
			t.cancel()
		}
		delete(a.notices.timers, id)
	}
	for id, cancel := range a.notices.removeTimers {
		cancel()
		delete(a.notices.removeTimers, id)
	}
	a.notices.items.Set(nil)
	a.notices.paused.Set(false)
	a.notices.dialogOpen.Set(false)
}

// postNoticeOverlaySync keeps the system top overlay window in step with the
// notices, off the view's own build.
func (a *App) postNoticeOverlaySync(c *ui.Context, want bool) {
	a.notices.winWant = want
	if a.notices.winSyncPosted {
		return
	}
	a.notices.winSyncPosted = true
	c.Post(func() {
		a.notices.winSyncPosted = false
		a.syncNoticeOverlayWindow(a.notices.winWant)
	})
}

// syncNoticeOverlayWindow shows or hides the system top overlay window with
// the notices, as NotificationOverlayWindowController.sync does: it appears
// with the first notice and hides once the last has left. Desktop only.
func (a *App) syncNoticeOverlayWindow(want bool) {
	if !overlayWindowsSupported {
		return
	}
	if !want {
		if a.notices.win != nil && a.notices.win.showing.Peek() {
			a.notices.win.hide()
		}
		return
	}
	if a.notices.win == nil {
		a.notices.win = a.newOverlayWindow(overlayWindowOptions{
			Title:   locales.NotificationsTitle(),
			Width:   notificationWindowWidth,
			Height:  notificationWindowHeight,
			Anchor:  overlayAnchorTop,
			Margin:  notificationWindowTop,
			Showing: a.notices.winShown,
			Content: a.noticeWindowView,
		})
		if a.notices.win == nil {
			return
		}
	}
	a.notices.win.show()
}

// notificationsOverlay mounts the notification lane. On phones and browsers,
// which open no windows, it stacks onto the app's own canvas through
// ui.OverlayTop, the same layer the task pill uses; on desktop it stands in
// while the system top overlay window does not show.
func (a *App) notificationsOverlay(c *ui.Context) {
	if a.notices == nil {
		return
	}
	ui.Effect(func() {
		a.postNoticeOverlaySync(c, len(a.notices.items.Get()) > 0)
	})
	ui.OverlayTop(func() {
		ui.Show(func() bool { return !a.notices.winShown.Get() }, func() {
			ui.Box().Style(s.Of(
				s.Position(s.Absolute), s.Left(0), s.Right(0),
				s.Top(func() float32 { return c.SafeArea().Get().Top + a.notificationLaneTop() }),
				s.Direction(s.Vertical), s.Align(s.Center), s.Gap(8),
				s.ZIndex(70),
			)).PassThrough(true).Children(func() {
				a.notificationColumn(c, false, nil)
			})
		})
	})
}

// notificationLaneTop is how far below the window's top the in-canvas lane
// sits: 40 DIPs on desktop platforms, clearing the title bar as Solian's
// NotificationOverlay does, and 16 elsewhere.
func (a *App) notificationLaneTop() float32 {
	if overlayWindowsSupported {
		return 40
	}
	return 16
}

// notificationColumn is the stack of capsules: the narrow and in-window
// lanes hold five and fold the rest into a "+N" badge in the canvas, while
// the wide canvas lane lists every notice, as Solian's NotificationOverlay
// lays out.
func (a *App) notificationColumn(c *ui.Context, inWindow bool, els map[string]*ui.Element) {
	narrow := func() bool { return !inWindow && c.Size().Get().Width < wideBreakpoint }
	shown := func() []*overlayNotice {
		list := a.notices.items.Get()
		if len(list) > notificationNarrowLimit && (inWindow || narrow()) {
			return list[:notificationNarrowLimit]
		}
		return list
	}
	held := func() int {
		list := a.notices.items.Get()
		if narrow() && len(list) > notificationNarrowLimit {
			return len(list) - notificationNarrowLimit
		}
		return 0
	}
	ui.Show(func() bool { return held() > 0 }, func() {
		ui.Box().Style(s.Of(s.AlignSelf(s.Center))).Children(func() {
			a.heldNoticeBadge(held)
		})
	})
	ui.For(shown, func(n *overlayNotice) string { return n.ID }, func(n *overlayNotice) {
		a.noticeRow(c, n, els)
	})
}

// heldNoticeBadge is _HeldNotificationBadge: the "+N" pill for notices folded
// out of a narrow lane.
func (a *App) heldNoticeBadge(count func() int) {
	ui.Box().Style(s.Of(
		s.Padding(4, 10), s.Radius(iui.RadiusCapsule),
		s.Background(iui.Tint),

		s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: s.RGBA(0, 0, 0, 0.12)}),
	)).Children(func() {
		ui.Text(func() string { return "+" + strconv.Itoa(count()) }).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
		))
	})
}

// noticeRow is one AnimatedNotificationItem: it drops in from above the
// lane taking its room as it comes, and lifts out again on dismiss.
func (a *App) noticeRow(c *ui.Context, n *overlayNotice, els map[string]*ui.Element) {
	ui.Show(func() bool { return !n.dismissed.Get() }, func() {
		ui.Box().Style(s.Of(
			s.Width(s.Fill), s.Align(s.Center),
			notificationEnterMotion,
			s.Enter(s.Opacity(0), s.TranslatePercent(0, -100), s.Collapse(true)),
			s.Exit(s.Opacity(0), s.TranslatePercent(0, -100), s.Collapse(true)),
		)).PassThrough(true).Children(func() {
			capsule := a.noticeCapsule(c, n)
			if els != nil {
				var ref ui.Element
				capsule.Ref(&ref)
				els[n.ID] = &ref
				ui.OnCleanup(func() { delete(els, n.ID) })
			}
		})
	})
}

// noticeCapsule is _SystemNotificationCapsule: the topic glyph wrapped in
// its countdown ring, and the text that unfolds beside it.
func (a *App) noticeCapsule(c *ui.Context, n *overlayNotice) ui.Element {
	title := collapseWhitespace(n.Title)
	body := collapseWhitespace(n.Body)
	subtitle := collapseWhitespace(n.Subtitle)
	primary := title
	if primary == "" {
		if body != "" {
			primary = body
		} else {
			primary = subtitle
		}
	}
	secondary := ""
	if title != "" {
		if body != "" {
			secondary = body
		} else {
			secondary = subtitle
		}
	} else if body != "" {
		secondary = subtitle
	}
	details := make([]string, 0, 2)
	if body != "" {
		details = append(details, body)
	}
	if subtitle != "" && subtitle != body {
		details = append(details, subtitle)
	}
	labelParts := make([]string, 0, 3)
	if title != "" {
		labelParts = append(labelParts, title)
	}
	labelParts = append(labelParts, details...)
	label := strings.Join(labelParts, ". ")
	tooltip := ""
	if len(details) > 1 || len(secondary) > 48 {
		tooltip = strings.Join(details, " · ")
	}

	tone := noticeTone(n.Topic)

	// The countdown: one linear sweep from 0 to 1 over the notice's life, its
	// ring the remainder; paused where it stands while the pointer rests on
	// the capsule.
	elapsed := ui.NewAnimated(0, ui.Animation{Duration: n.Duration, Ease: ui.Linear, NonMotion: true})
	elapsed.Set(1)
	unfolded := ui.NewSignal(true)
	ui.Watch(func() bool { return !n.dismissed.Get() }, func(active, _ bool) { unfolded.Set(active) })
	ui.Watch(func() bool { return a.notices.paused.Get() }, func(paused, _ bool) {
		if paused {
			elapsed.Stop()
			return
		}
		remaining := time.Duration((1 - elapsed.Peek()) * float32(n.Duration))
		if remaining <= 0 {
			return
		}
		elapsed.Animate(1, ui.Animation{Duration: remaining, Ease: ui.Linear, NonMotion: true})
	})

	capsule := ui.ButtonBase().Label(label).OnClick(func() {
		if strings.TrimSpace(n.ActionURI) != "" {
			if a.shell.win != nil {
				a.shell.win.Show()
				a.shell.win.Focus()
			}
			a.openNotifications()
		}
		a.dismissNotice(c, n.ID)
	}).OnHover(func(in bool) { a.pauseNotices(c, in) }).Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.NoShrink(true),
		s.Padding(6), s.Radius(iui.RadiusCapsule), s.Overflow(s.Clip),
		// elevation 3 with shadowColor shadow @ 0.20.
		s.Shadow(s.BoxShadow{Y: 2, Blur: 5, Color: s.RGBA(0, 0, 0, 0.20)}),
		s.Dynamic(func() s.Attr {
			// The fill tints the surface with the topic's tone: 0.11 in
			// light mode, 0.18 in dark.
			alpha := float32(0.11)
			if a.shell.dark.Get() {
				alpha = 0.18
			}
			return s.Background(tone.Alpha(alpha).Over(iui.CardBg))
		}),
	))
	if tooltip != "" {
		capsule.Tooltip(tooltip)
	}

	capsule.Children(func() {
		// The leading circle: the topic glyph, or the sender's picture when
		// the notice carries one, wrapped in the countdown ring
		// (_NotificationLeading).
		ui.ZStack().Style(s.Of(
			s.Width(notificationCapsuleLeading), s.Height(notificationCapsuleLeading), s.NoShrink(true),
			s.Align(s.Center), s.Justify(s.Center),
		)).Children(func() {
			ui.Dynamic(func() {
				track := tone.Alpha(0.12)
				if a.shell.dark.Get() {
					track = tone.Alpha(0.16)
				}
				iui.ProgressRing(iui.ProgressRingOptions{
					Size:   notificationCapsuleLeading,
					Stroke: 2.4,
					Color:  tone.Alpha(0.72),
					Track:  track,
					Value: func() float32 {
						remaining := 1 - elapsed.Get()
						if remaining < 0 {
							return 0
						}
						if remaining > 1 {
							return 1
						}
						return remaining
					},
					Label: primary,
				})
			})
			if n.Pfp != "" {
				ui.Box().Style(s.Of(
					s.Width(28), s.Height(28), s.Radius(14), s.Overflow(s.Clip),
				)).Children(func() {
					remoteAvatar(primary, network.FileURL(a.session.Server, n.Pfp, ""), iui.AvatarOptions{Size: 28})
				})
			} else {
				noticeTopicIcon(n.Topic).Element(notificationCapsuleGlyph).Style(s.Of(
					s.Width(notificationCapsuleGlyph), s.Height(notificationCapsuleGlyph), s.TextColor(tone),
				))
			}
		})

		// The sentence, unfolding beside the circle after the drop lands and
		// retracting while the capsule leaves.
		ui.Show(unfolded, func() {
			ui.Box().Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.NoShrink(true),
				s.Padding(0, notificationPayloadTrail, 0, notificationExpandInset),
				notificationUnfoldMotion,
				s.Enter(s.Collapse(true), s.Opacity(0)),
				s.Exit(s.Collapse(true), s.Opacity(0)),
			)).Children(func() {
				ui.Column().Style(s.Of(
					s.MinWidth(0), s.Gap(1),
					s.MaxWidth(func() float32 {
						w := c.Size().Get().Width
						capWidth := float32(250)
						if w >= wideBreakpoint {
							capWidth = 320
						}
						// max(140, min(cap, width - 148))
						v := w - 148
						if v > capWidth {
							v = capWidth
						}
						if v < 140 {
							v = 140
						}
						return v
					}),
				)).Children(func() {
					ui.Text(primary).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Bold),
						s.TextColor(iui.BaseContent), s.MaxLines(1),
					))
					if secondary != "" {
						ui.Text(secondary).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(11), s.FontWeight(s.Semibold),
							s.TextColor(iui.Dim), s.MaxLines(1),
						))
					}
				})
				ui.Box().Style(s.Of(s.Width(notificationTextGap), s.NoShrink(true)))
				ui.ButtonBase().Label(locales.Close()).OnClick(func() { a.dismissNotice(c, n.ID) }).
					Style(s.Of(
						s.Width(notificationCloseSize), s.Height(notificationCloseSize),
						s.Radius(12), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
						s.Hover(s.Background(iui.LineSoft.Alpha(0.6))),
						iui.ButtonMotion,
					)).Children(func() {
					iui.GlyphIcon(icons.MaterialClose).Element(15).Style(s.Of(
						s.Width(15), s.Height(15), s.TextColor(iui.Dim.Alpha(0.75)),
					))
				})
			})
		})
	})
	return capsule
}

// noticeWindowView is the system top overlay window's view: the capsule
// stack alone on a transparent root, as Solian's
// _NotificationOverlayWindowBody renders it.
func (a *App) noticeWindowView(ow *overlayWindow) {
	c := ui.Current()
	c.Root().Style(s.Background(s.Transparent))
	ui.Effect(func() {
		if a.shell.dark.Get() {
			c.SetTheme(iui.DarkTheme())
		} else {
			c.SetTheme(iui.LightTheme())
		}
	})
	if a.notices == nil {
		return
	}
	els := map[string]*ui.Element{}
	ui.Box().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill),
		s.Padding(8, 12),
		s.Direction(s.Vertical), s.Align(s.Center), s.Gap(8),
	)).PassThrough(true).Children(func() {
		a.notificationColumn(c, true, els)
	})
	// Only the capsules take the pointer; clicks in the rest of the window
	// go through to whatever is behind it.
	area := &overlayHitArea{ow: ow}
	ui.AfterFrame(func() {
		rects := make([]ui.Rect, 0, len(els))
		for _, el := range els {
			rects = append(rects, el.Bounds())
		}
		area.update(rects...)
	})
}

// noticeTopicIcon is _SystemNotificationCapsule._topicIcon.
func noticeTopicIcon(topic string) iui.Icon {
	switch topic {
	case "post.replies":
		return iui.GlyphIcon(icons.MaterialReply)
	case "wallet.transactions":
		return iui.GlyphIcon(icons.MaterialAccountBalanceWallet)
	case "relationships.friends.request":
		return iui.GlyphIcon(icons.MaterialPersonAdd)
	case "invites.chat":
		return iui.GlyphIcon(icons.MaterialChat)
	case "invites.realm":
		return iui.GlyphIcon(icons.MaterialPublic)
	case "auth.login":
		return iui.GlyphIcon(icons.MaterialLogin)
	case "posts.new":
		return iui.GlyphIcon(icons.MaterialPostAdd)
	case "wallet.orders.paid":
		return iui.GlyphIcon(icons.MaterialStorefront)
	case "posts.reactions.new":
		return iui.GlyphIcon(icons.MaterialAddReaction)
	}
	return iui.GlyphIcon(icons.MaterialNotifications)
}

// noticeTone is _SystemNotificationCapsule._tone.
func noticeTone(topic string) s.Color {
	switch topic {
	case "auth.login":
		return noticeAmberTone
	case "wallet.transactions", "wallet.orders.paid":
		return noticeGreenTone
	case "relationships.friends.request":
		return iui.Accent
	}
	return iui.Primary
}

// collapseWhitespace folds runs of whitespace into single spaces and trims,
// as Solian's _collapseWhitespace does.
func collapseWhitespace(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

// CloseOverlayWindow closes the app's system overlay windows, as the main
// window closing or the app quitting does.
func (a *App) CloseOverlayWindow() {
	if a.tasks.win != nil {
		a.tasks.win.close()
		a.tasks.win = nil
	}
	if a.notices.win != nil {
		a.notices.win.close()
		a.notices.win = nil
	}
}
