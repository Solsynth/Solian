package app

import (
	"context"
	"strings"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// NotificationSource optionally supplies user notifications and mark-as-read.
type NotificationSource interface {
	ListNotifications(ctx context.Context, offset, take int) ([]network.Notification, error)
	MarkNotificationRead(ctx context.Context, id string) error
}

// notificationsPage renders the Notifications list with unread indicators and
// mark-as-read actions.
func (a *App) notificationsPage(wide func() bool) {
	c := ui.Current()
	ns, hasSource := a.session.source.(NotificationSource)
	authed := strings.TrimSpace(a.session.token) != "" || (hasSource && a.session.source != nil && isStubSource(a.session.source))

	listSig := ui.NewSignalFunc[[]network.Notification](nil, nil)
	loading := ui.NewSignal(authed && hasSource)
	errMsg := ui.NewSignal("")

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	if authed && hasSource {
		go func() {
			items, err := ns.ListNotifications(ctx, 0, 30)
			c.Post(func() {
				loading.Set(false)
				if err != nil {
					errMsg.Set(err.Error())
					return
				}
				listSig.Set(items)
			})
		}()
	}

	markRead := func(id string) {
		if !hasSource {
			return
		}
		go func() {
			if err := ns.MarkNotificationRead(ctx, id); err != nil {
				return
			}
			now := c.Now()
			c.Post(func() {
				cur := listSig.Peek()
				next := make([]network.Notification, len(cur))
				copy(next, cur)
				wasUnread := false
				for i := range next {
					if next[i].ID == id {
						if next[i].ViewedAt == nil {
							wasUnread = true
						}
						next[i].ViewedAt = &now
					}
				}
				listSig.Set(next)
				if wasUnread && a.realtime.notifUnread != nil {
					a.realtime.notifUnread.Set(max(a.realtime.notifUnread.Peek()-1, 0))
				}
			})
		}()
	}

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(locales.NotificationsTitle(), iui.GlyphIcon(icons.MaterialCelebration), nil)

		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			feedColumn(func() {
				if !authed || !hasSource {
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialCelebration),
						Title: locales.NotificationsSignInTitle(),
						Body:  locales.NotificationsSignInBody(),
						Action: func() {
							iui.ButtonPrimary(locales.SettingsTitle(), iui.ButtonOptions{
								Size:    iui.SizeSmall,
								OnClick: a.openSettings,
							})
						},
					})
					return
				}

				sv := iui.ScrollView(iui.ScrollOptions{Extent: 24, Color: iui.Base100}, func() {
					ui.Dynamic(func() {
						if loading.Get() {
							iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 4})
							return
						}
						if msg := errMsg.Get(); msg != "" {
							iui.EmptyState(iui.EmptyStateOptions{
								Icon:  iui.GlyphIcon(icons.MaterialWarning),
								Title: locales.NotificationsTitle(),
								Body:  msg,
							})
							return
						}
						items := listSig.Get()
						if len(items) == 0 {
							iui.EmptyState(iui.EmptyStateOptions{
								Icon:  iui.GlyphIcon(icons.MaterialCelebration),
								Title: locales.NotificationsEmpty(),
							})
							return
						}
						now := c.Now()
						locale := c.Locale()
						ui.Column().Style(s.Of(
							s.Width(s.Fill), s.Gap(8), s.Padding(8, 0, 24+a.bottomNavClearance(c), 0),
							iui.ContentMotion, s.Enter(s.Opacity(0), s.Y(6)),
						)).Children(func() {
							for _, n := range items {
								item := n
								unread := item.ViewedAt == nil
								rowBg := iui.CardBg
								rowBorder := chatCanvasBorder
								if unread {
									rowBg = iui.Tint
									rowBorder = iui.Primary.Alpha(0.22)
								}
								ui.Row().Style(s.Of(
									s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(12, 16), s.Gap(12),
									s.Align(s.Center), s.Radius(iui.RadiusCard), s.Background(rowBg),
									s.BorderWidth(1), s.BorderColor(rowBorder),
									s.Hover(s.Background(iui.CardBgHover)), cardMotion,
								)).Children(func() {
									dotColor := s.Transparent
									if unread {
										dotColor = iui.Primary
									}
									ui.Box().Style(s.Of(s.Width(8), s.Height(8), s.Radius(4), s.Background(dotColor), s.NoShrink(true)))
									ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
										ui.Text(item.Title).Style(s.Of(
											s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent),
										))
										if body := strings.TrimSpace(item.Body); body != "" {
											ui.Text(body).Style(s.Of(
												s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Dim),
											))
										}
										ui.Text(relativeTime(locale, now, item.CreatedAt)).Style(s.Of(
											s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Faint),
										))
									})
									if item.ViewedAt == nil {
										iui.Button(locales.MarkRead(), iui.ButtonOptions{
											Size:    iui.SizeSmall,
											OnClick: func() { markRead(item.ID) },
										})
									}
								})
							}
						})
					})
				})
				sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
			})
		})
	})
}
