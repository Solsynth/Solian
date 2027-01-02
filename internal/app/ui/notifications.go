package ui

import (
	"context"
	"net/url"
	"strings"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
	"src.solsynth.dev/islandui/iuf/ui/netimage"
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
					actionURI := notificationMetaString(item.Meta, "action_uri")
					pfp := notificationMetaString(item.Meta, "pfp")
					images := notificationMetaStrings(item.Meta, "images")

					var row ui.Element
					if actionURI != "" {
						btn := ui.ButtonBase()
						btn.OnClick(func() {
							a.followNotificationAction(c, actionURI)
							a.notices.dialogOpen.Set(false)
						})
						row = btn
					} else {
						row = ui.Row()
					}
					row.Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(12, 16), s.Gap(12),
						s.Align(s.Center), s.Justify(s.Start),
						s.Radius(iui.RadiusCard), s.Background(rowBg),
						s.Hover(s.Background(iui.CardBgHover)),
						s.Pressed(s.Background(iui.CardBgHover)), cardMotion,
					)).Children(func() {
						// Leading: the sender's picture when the meta carries a pfp,
						// else the topic glyph on the tonal primary disc, as
						// NotificationTile does.
						leading := ui.Box().Style(s.Of(
							s.Width(40), s.Height(40), s.Radius(20), s.NoShrink(true),
							s.Overflow(s.Clip), s.Background(iui.PrimaryContainer),
							s.Align(s.Center), s.Justify(s.Center),
						))
						if pfp != "" {
							leading.Children(func() {
								remoteAvatar(item.Title, notificationFileURL(a.session.Server, pfp), iui.AvatarOptions{SizePx: 40})
							})
						} else {
							leading.Children(func() {
								notificationTopicIcon(item.Topic).Element(20).Style(s.Of(
									s.Width(20), s.Height(20), s.TextColor(iui.PrimaryContainerContent),
								))
							})
						}

						ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
							ui.Text(item.Title).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent),
							))
							if subtitle := strings.TrimSpace(item.Subtitle); subtitle != "" {
								ui.Text(subtitle).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
								))
							}
							timestamp := item.CreatedAt.Local().Format("2006/01/02 15:04") + " · " + relativeTime(locale, now, item.CreatedAt)
							ui.Text(timestamp).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Faint.Alpha(0.75)),
							))
							if body := strings.TrimSpace(item.Body); body != "" {
								ui.Box().Style(s.Of(s.Width(s.Fill), s.PaddingTop(2))).Children(func() {
									a.markdownContent(body)
								})
							}
							if len(images) > 0 {
								ui.Row().Style(s.Of(
									s.Direction(s.Horizontal), s.Width(s.Fill), s.Wrap(true),
									s.GapX(8), s.GapY(8), s.PaddingTop(8),
								)).Children(func() {
									for _, ref := range images {
										url := notificationFileURL(a.session.Server, ref)
										if url == "" {
											continue
										}
										ui.Box().Role(ui.RoleImage).Label(locales.In(locale).KindImage()).Style(s.Of(
											s.Width(80), s.Height(80), s.Radius(8), s.NoShrink(true),
											s.Overflow(s.Clip), s.Background(iui.Base300),
										)).Children(func() {
											pic := netimage.Image(url, netimage.Options{
												Placeholder: iui.Base300, Fit: ui.Cover, MaxSide: 240,
											})
											pic.Style(s.Of(s.Width(s.Fill), s.Height(s.Fill)))
										})
									}
								})
							}
						})

						if unread {
							ui.Column().Style(s.Of(s.Align(s.End), s.Gap(8), s.NoShrink(true))).Children(func() {
								ui.Box().Style(s.Of(
									s.Width(12), s.Height(12), s.Radius(6),
									s.Background(iui.Primary), s.NoShrink(true),
								))
								iui.Button(locales.MarkRead(), iui.ButtonOptions{
									Size:    iui.SizeSmall,
									OnClick: func() { markRead(item.ID) },
								})
							})
						}
					})
				}
			})
		})
	})
}

// notificationTopicIcon is NotificationTile._getNotificationIcon, shared with
// the notification overlay capsule and dashboard card.
func notificationTopicIcon(topic string) iui.Icon {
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
		return iui.GlyphIcon(icons.MaterialDomain)
	case "auth.login":
		return iui.GlyphIcon(icons.MaterialLogin)
	case "posts.new":
		return iui.GlyphIcon(icons.MaterialPostAdd)
	case "wallet.orders.paid":
		return iui.GlyphIcon(icons.MaterialShoppingBag)
	case "posts.reactions.new":
		return iui.GlyphIcon(icons.MaterialAddReaction)
	}
	return iui.GlyphIcon(icons.MaterialNotifications)
}

// notificationMetaString reads a trimmed string from notification meta.
func notificationMetaString(meta map[string]any, key string) string {
	if meta == nil {
		return ""
	}
	if v, ok := meta[key].(string); ok {
		return strings.TrimSpace(v)
	}
	return ""
}

// notificationMetaStrings reads a list of file references from notification
// meta, accepting both []any from JSON and []string from tests or callers.
func notificationMetaStrings(meta map[string]any, key string) []string {
	if meta == nil {
		return nil
	}
	var out []string
	add := func(v string) {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	switch v := meta[key].(type) {
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok {
				add(s)
			}
		}
	case []string:
		for _, item := range v {
			add(item)
		}
	case string:
		add(v)
	}
	return out
}

// notificationFileURL resolves a notification's drive file reference, which
// may be an id or an absolute URL, to the URL that serves it.
func notificationFileURL(server, ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return ""
	}
	lower := strings.ToLower(ref)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		return ref
	}
	if strings.HasPrefix(ref, "/") {
		return strings.TrimRight(server, "/") + ref
	}
	return network.FileURL(server, ref, "")
}

// followNotificationAction handles a notification action_uri the way Solian's
// handleActionUri does: known routes navigate in-app, other Solian links open
// the web app, and external URLs open as they are.
func (a *App) followNotificationAction(c *ui.Context, raw string) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return
	}
	if a.applyDeepLink(value) {
		return
	}
	target := ""
	switch {
	case strings.HasPrefix(value, "/"):
		if browser, ok := solianLinkBrowserURL("https://solian.app" + value); ok {
			target = browser
		} else {
			target = "https://www.solian.app" + value
		}
	default:
		if browser, ok := solianLinkBrowserURL(value); ok {
			target = browser
		} else if u, err := url.Parse(value); err == nil && u.Scheme != "" {
			target = u.String()
		}
	}
	if target == "" {
		return
	}
	if c != nil {
		c.OpenURL(target)
	}
}
