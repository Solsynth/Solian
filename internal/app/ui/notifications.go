package ui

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

// notificationsDialog mounts the Notifications modal at the app root,
// matching Solian's NotificationModal: the list with unread indicators and
// mark-as-read actions, or the sign-in prompt when signed out.
func (a *App) notificationsDialog() {
	if a.notices == nil || a.notices.dialogOpen == nil {
		return
	}
	c := ui.Current()

	listSig := ui.NewSignalFunc[[]network.Notification](nil, nil)
	loading := ui.NewSignal(false)
	errMsg := ui.NewSignal("")

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	var loadCancel context.CancelFunc
	loadGen := 0
	load := func() {
		if loadCancel != nil {
			loadCancel()
			loadCancel = nil
		}
		loadGen++
		curGen := loadGen
		ns, hasSource := a.session.Source.(NotificationSource)
		authed := strings.TrimSpace(a.session.Token) != "" || (hasSource && a.session.Source != nil && isStubSource(a.session.Source))
		errMsg.Set("")
		if !authed || !hasSource {
			loading.Set(false)
			listSig.Set(nil)
			return
		}
		loading.Set(true)
		reqCtx, reqCancel := context.WithCancel(ctx)
		loadCancel = reqCancel
		go func() {
			items, err := ns.ListNotifications(reqCtx, 0, 30)
			c.Post(func() {
				if curGen != loadGen {
					return
				}
				loading.Set(false)
				if err != nil {
					errMsg.Set(err.Error())
					return
				}
				listSig.Set(items)
			})
		}()
	}

	ui.Effect(func() {
		if !a.notices.dialogOpen.Get() {
			if loadCancel != nil {
				loadCancel()
				loadCancel = nil
			}
			loadGen++
			return
		}
		load()
	})

	markRead := func(id string) {
		ns, hasSource := a.session.Source.(NotificationSource)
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

	iui.Dialog(a.notices.dialogOpen, iui.DialogOptions{
		Title:      locales.NotificationsTitle(),
		CloseLabel: locales.Close(),
		MaxWidth:   560,
		MaxHeight:  600,
	}, func() {
		_, hasSource := a.session.Source.(NotificationSource)
		authed := strings.TrimSpace(a.session.Token) != "" || (hasSource && a.session.Source != nil && isStubSource(a.session.Source))
		ui.Dynamic(func() {
			if !authed || !hasSource {
				ui.Box().Style(s.Of(s.Width(s.Fill), s.Padding(16))).Children(func() {
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialCelebration),
						Title: locales.NotificationsSignInTitle(),
						Body:  locales.NotificationsSignInBody(),
						Action: func() {
							iui.ButtonPrimary(locales.SettingsTitle(), iui.ButtonOptions{
								Size: iui.SizeSmall,
								OnClick: func() {
									a.notices.dialogOpen.Set(false)
									a.openSettings()
								},
							})
						},
					})
				})
				return
			}
			if loading.Get() {
				ui.Box().Style(s.Of(s.Width(s.Fill), s.Padding(8, 20, 20, 20))).Children(func() {
					iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 4})
				})
				return
			}
			if msg := errMsg.Get(); msg != "" {
				ui.Box().Style(s.Of(s.Width(s.Fill), s.Padding(16))).Children(func() {
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialWarning),
						Title: locales.NotificationsTitle(),
						Body:  msg,
					})
				})
				return
			}
			items := listSig.Get()
			if len(items) == 0 {
				ui.Box().Style(s.Of(s.Width(s.Fill), s.Padding(16))).Children(func() {
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialCelebration),
						Title: locales.NotificationsEmpty(),
					})
				})
				return
			}
			now := c.Now()
			locale := c.Locale()
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Gap(8), s.Padding(8, 16, 16, 16),
				iui.ContentMotion, s.Enter(s.Opacity(0), s.Y(6)),
			)).Children(func() {
				for _, n := range items {
					item := n
					unread := item.ViewedAt == nil
					rowBg := iui.CardBg
					if unread {
						rowBg = iui.Tint
					}
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(12, 16), s.Gap(12),
						s.Align(s.Center), s.Radius(iui.RadiusCard), s.Background(rowBg),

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
}
