package app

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

// ChatPinsSource supplies a room's pinned messages, pin management and the
// message fallback lookup used when a pin arrives without its hydrated
// message. *network.Client implements it.
type ChatPinsSource interface {
	ListChatPins(ctx context.Context, roomID string, includeExpired bool) ([]network.ChatMessagePin, error)
	PinChatMessage(ctx context.Context, roomID, messageID string, expiresAt *time.Time) (network.ChatMessagePin, error)
	UnpinChatMessage(ctx context.Context, roomID, pinID string) error
	GetChatMessage(ctx context.Context, roomID, messageID string) (network.ChatMessage, error)
}

// openChatPins opens the pinned messages page for roomID.
func (a *App) pinChatMessage(roomID, messageID string) {
	src, ok := a.session.source.(ChatPinsSource)
	if !ok {
		return
	}
	c := ui.Current()
	go func() {
		if _, err := src.PinChatMessage(context.Background(), roomID, messageID, nil); err != nil {
			c.Post(func() { showSnackbar(c, err.Error()) })
			return
		}
		c.Post(func() { showSnackbar(c, locales.ChatMessagePinned()) })
	}()
}

func (a *App) openChatPins(roomID string) {
	a.pushRoute(chatPinsPath(roomID))
}

// chatPinsPage renders Solian's PinnedMessagesSheet as a full page: the
// room's pinned messages with sender, time and content, an unpin action on
// each row, and loading, error/retry and empty states.
func (a *App) chatPinsPage(roomID string, wide func() bool) {
	c := ui.Current()
	roomID = strings.TrimSpace(roomID)
	src, hasSource := a.session.source.(ChatPinsSource)
	authed := strings.TrimSpace(a.session.token) != "" || (hasSource && a.session.source != nil && isStubSource(a.session.source))
	canFetch := hasSource && authed && roomID != ""

	pins := ui.NewSignalFunc[[]network.ChatMessagePin](nil, nil)
	loading := ui.NewSignal(canFetch)
	loadErr := ui.NewSignal("")
	busy := ui.NewSignal("")

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	loadGen := 0
	load := func(initial bool) {
		if !canFetch {
			return
		}
		if !initial {
			loading.Set(true)
			loadErr.Set("")
		}
		loadGen++
		cur := loadGen
		go func() {
			list, err := src.ListChatPins(ctx, roomID, false)
			if err == nil {
				// LightHouse hydrates each pin's message, but a pin created
				// from another session or a deleted message may carry none:
				// fill those from the message detail endpoint.
				for i := range list {
					if list[i].Message != nil || list[i].MessageID == "" {
						continue
					}
					msg, mErr := src.GetChatMessage(ctx, roomID, list[i].MessageID)
					if mErr == nil {
						copied := msg
						list[i].Message = &copied
					}
				}
			}
			c.Post(func() {
				if cur != loadGen {
					return
				}
				loading.Set(false)
				if err != nil {
					loadErr.Set(err.Error())
					if len(pins.Peek()) == 0 {
						pins.Set(nil)
					}
					return
				}
				loadErr.Set("")
				pins.Set(list)
			})
		}()
	}
	if canFetch {
		load(true)
	}

	unpin := func(pin network.ChatMessagePin) {
		if !canFetch || pin.ID == "" || busy.Peek() != "" {
			return
		}
		pinID := pin.ID
		busy.Set(pinID)
		go func() {
			err := src.UnpinChatMessage(ctx, roomID, pinID)
			c.Post(func() {
				busy.Set("")
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				cur := pins.Peek()
				next := make([]network.ChatMessagePin, 0, len(cur))
				for _, p := range cur {
					if p.ID != pinID {
						next = append(next, p)
					}
				}
				pins.Set(next)
			})
		}()
	}

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(locales.ChatPinnedMessages(), iui.FilledGlyphIcon(icons.MaterialPushPin), func() {
			if canFetch {
				headerIcon(locales.Refresh(), iui.GlyphIcon(icons.MaterialRefresh), func() { load(false) })
			}
		})

		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			feedColumn(func() {
				if !canFetch {
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.FilledGlyphIcon(icons.MaterialPushPin),
						Title: locales.ChatSignInTitle(),
						Body:  locales.ChatSignInBody(),
						Action: func() {
							iui.ButtonPrimary(locales.SettingsTitle(), iui.ButtonOptions{
								Size:    iui.SizeSmall,
								OnClick: a.openSettings,
							})
						},
					})
					return
				}
				sv := iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.Base100}, func() {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(4, 0, 28, 0), s.Gap(8))).Children(func() {
						ui.Dynamic(func() {
							switch {
							case loading.Get() && len(pins.Get()) == 0:
								iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 4})
							case loadErr.Get() != "" && len(pins.Get()) == 0:
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialWarning),
									Title: locales.FailedLoad(),
									Body:  loadErr.Get(),
									Action: func() {
										iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
											Size:    iui.SizeSmall,
											OnClick: func() { load(false) },
										})
									},
								})
							case len(pins.Get()) == 0:
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.FilledGlyphIcon(icons.MaterialPushPin),
									Title: locales.ChatNoPinnedMessages(),
								})
							default:
								disabled := busy.Get() != ""
								for _, pin := range pins.Get() {
									p := pin
									a.chatPinRow(c, p, disabled, func() { unpin(p) })
								}
							}
						})
					})
				})
				sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
			})
		})
	})
}

// chatPinRow draws one pinned message tile: sender avatar and name, message
// time, the message content (or its tombstone/attachment marker) and the
// unpin action.
func (a *App) chatPinRow(c *ui.Context, pin network.ChatMessagePin, busy bool, onUnpin func()) {
	row := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(10),
		s.Padding(8, 12), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
	))
	row.Children(func() {
		msg := pin.Message
		av := ui.Box().Style(s.Of(s.Width(36), s.Height(36), s.NoShrink(true)))
		av.Children(func() {
			if msg != nil {
				a.chatMessageAvatar(*msg, iui.AvatarMd)
				return
			}
			iui.UserAvatar("", nil, iui.AvatarOptions{Size: iui.AvatarMd})
		})

		body := ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(3)))
		body.Children(func() {
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.MinWidth(0),
			)).Children(func() {
				if msg != nil {
					chatMessageSenderName(*msg, s.Of(
						s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
						s.TextColor(iui.BaseContent), s.SingleLine(true),
					)).Style(s.Of(s.Shrink(1), s.MinWidth(0)))
				}
				if msg != nil && !msg.CreatedAt.IsZero() {
					ui.Text(formatMessageTime(c.Now(), msg.CreatedAt)).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(11), s.TextColor(iui.Faint), s.NoShrink(true),
					))
				}
			})
			if msg != nil {
				a.chatPinnedMessagePreview(*msg)
			}
		})

		unpinLabel := locales.ChatUnpinMessage()
		iui.IconButton(unpinLabel, iui.FilledGlyphIcon(icons.MaterialPushPin), iui.ButtonOptions{
			Size:     iui.SizeSmall,
			Tooltip:  unpinLabel,
			Disabled: busy || pin.ID == "",
			OnClick:  onUnpin,
		}).Style(s.Of(s.NoShrink(true), s.TextColor(iui.Error)))
	})
}

// chatPinnedMessagePreview renders the message body line of a pinned tile:
// tombstone for deleted messages, an attachment summary when the body is
// empty, else the text itself clamped to a few lines.
func (a *App) chatPinnedMessagePreview(m network.ChatMessage) {
	if m.IsDeleted() {
		ui.Text(locales.ChatMessageDeleted()).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim), s.MaxLines(2),
		))
		return
	}
	content := strings.TrimSpace(m.Content)
	if content == "" && len(m.Attachments) > 0 {
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4))).Children(func() {
			iui.GlyphIcon(icons.MaterialAttachFile).Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(iui.Dim)))
			ui.Text(locales.ChatAttachmentsCount(len(m.Attachments))).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim),
			))
		})
		return
	}
	if content == "" {
		return
	}
	ui.Text(content).Style(s.Of(
		s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.BaseContent),
		s.LineHeight(1.4), s.MaxLines(3),
	))
}

// chatMessageAvatar draws a message sender's avatar through the netimage
// avatar helper, falling back to initials when the sender is unknown.
func (a *App) chatMessageAvatar(m network.ChatMessage, size iui.AvatarSize) ui.Element {
	name := m.SenderName()
	url := ""
	if m.Sender != nil {
		url = chatMemberPictureURL(a.session.server, m.Sender)
	}
	return remoteAvatar(name, url, iui.AvatarOptions{Size: size})
}

// chatMessageSenderName draws the sender's account name with its marks when
// present, else the member's display name, styled by base.
func chatMessageSenderName(m network.ChatMessage, base s.Attr) ui.Element {
	if m.Sender != nil {
		var acc *network.Account
		if m.Sender.Account != nil {
			acc = m.Sender.Account
		}
		return accountNameForAccount(acc, m.Sender.DisplayName(), base)
	}
	return ui.Text(m.SenderName()).Style(base)
}
