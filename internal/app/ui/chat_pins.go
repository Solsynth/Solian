package ui

import (
	"context"
	"fmt"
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

func (st *chatStore) setRoomPins(roomID string, list []network.ChatMessagePin) {
	if st == nil || st.pinsByRoom == nil || roomID == "" {
		return
	}
	next := make(map[string][]network.ChatMessagePin, len(st.pinsByRoom.Peek())+1)
	for k, v := range st.pinsByRoom.Peek() {
		next[k] = v
	}
	if len(list) == 0 {
		delete(next, roomID)
	} else {
		next[roomID] = append([]network.ChatMessagePin(nil), list...)
	}
	st.pinsByRoom.Set(next)
}

func loadRoomPins(ctx context.Context, src ChatPinsSource, roomID string) ([]network.ChatMessagePin, error) {
	list, err := src.ListChatPins(ctx, roomID, false)
	if err != nil {
		return nil, err
	}
	// LightHouse hydrates each pin's message, but a pin created from another
	// session or a deleted message may carry none: fill those from the message
	// detail endpoint.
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
	return list, nil
}

func (a *App) refreshRoomPins(st *chatStore, roomID string, c *ui.Context) {
	src, ok := a.session.Source.(ChatPinsSource)
	if !ok || st == nil || roomID == "" || c == nil {
		return
	}
	go func() {
		list, err := loadRoomPins(context.Background(), src, roomID)
		if err != nil {
			return
		}
		c.Post(func() {
			if st.ctx.Err() != nil {
				return
			}
			st.setRoomPins(roomID, list)
		})
	}()
}

// openChatPins opens the pinned messages page for roomID.
func (a *App) pinChatMessage(roomID, messageID string) {
	src, ok := a.session.Source.(ChatPinsSource)
	if !ok {
		return
	}
	c := ui.Current()
	st := a.shell.activeChat
	go func() {
		if _, err := src.PinChatMessage(context.Background(), roomID, messageID, nil); err != nil {
			c.Post(func() { showSnackbar(c, err.Error()) })
			return
		}
		c.Post(func() {
			showSnackbar(c, locales.ChatMessagePinned())
			a.refreshRoomPins(st, roomID, c)
		})
	}()
}

// chatRoomPinnedBanner renders a floating pinned-message bar directly below
// the room header pill when the room has active pinned messages. Clicking the
// message preview jumps to that message (cycling when multiple are pinned);
// the trailing button opens the full Pinned Messages list.
func (a *App) chatRoomPinnedBanner(st *chatStore, roomID string) {
	roomID = strings.TrimSpace(roomID)
	src, ok := a.session.Source.(ChatPinsSource)
	authed := strings.TrimSpace(a.session.Token) != "" || (ok && a.session.Source != nil && isStubSource(a.session.Source))
	if !ok || !authed || st == nil || roomID == "" {
		return
	}
	c := ui.Current()
	activeIdx := ui.NewSignal(0)

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	go func() {
		list, err := loadRoomPins(ctx, src, roomID)
		if err != nil {
			return
		}
		c.Post(func() {
			if ctx.Err() != nil {
				return
			}
			st.setRoomPins(roomID, list)
		})
	}()

	ui.Dynamic(func() {
		pins := st.pinsByRoom.Get()[roomID]
		if len(pins) == 0 {
			return
		}
		idx := activeIdx.Get()
		if idx < 0 || idx >= len(pins) {
			idx = 0
		}
		pin := pins[idx]
		targetID := pin.MessageID
		if targetID == "" && pin.Message != nil {
			targetID = pin.Message.ID
		}
		senderLabel := locales.ChatPinnedMessages()
		if pin.Message != nil {
			if name := strings.TrimSpace(pin.Message.SenderName()); name != "" {
				senderLabel = name
			}
		}
		preview := chatPinPreviewText(pin.Message)

		bar := ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
			s.Padding(6, 8, 6, 12), s.Radius(iui.RadiusCard),
			chatFloatSurface,
			floatMotion, s.Enter(s.Opacity(0), s.Y(-6)), s.Exit(s.Opacity(0), s.Y(-6)),
		))
		bar.Children(func() {
			iui.FilledGlyphIcon(icons.MaterialPushPin).Element(16).Style(s.Of(
				s.Width(16), s.Height(16), s.TextColor(iui.Primary), s.NoShrink(true),
			))
			jumpLabel := senderLabel
			if preview != "" {
				jumpLabel = senderLabel + ": " + preview
			}
			jumpBtn := ui.ButtonBase().Label(jumpLabel).Style(s.Of(
				s.Direction(s.Vertical), s.Grow(1), s.MinWidth(0), s.Gap(1),
				s.Align(s.Start), s.Padding(1, 4), s.Radius(iui.RadiusControl),
				s.Background(s.Transparent),
				s.Hover(s.Background(iui.PillBg)),
				iui.ButtonMotion,
			))
			jumpBtn.OnClick(func() {
				if targetID != "" {
					st.jumpToMessage(roomID, targetID)
				}
				if len(pins) > 1 {
					activeIdx.Set((idx + 1) % len(pins))
				}
			})
			jumpBtn.Children(func() {
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.MinWidth(0),
				)).Children(func() {
					ui.Text(senderLabel).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(11.5), s.FontWeight(s.Semibold),
						s.TextColor(iui.Primary), s.SingleLine(true), s.MinWidth(0),
					))
					if len(pins) > 1 {
						ui.Text(fmt.Sprintf("%d/%d", idx+1, len(pins))).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(10.5), s.FontWeight(s.Semibold),
							s.TextColor(iui.Dim), s.NoShrink(true),
						))
					}
				})
				if preview != "" {
					ui.Text(preview).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.BaseContent),
						s.SingleLine(true), s.MinWidth(0),
					))
				}
			})

			listBtn := ui.ButtonBase().Label(locales.ChatPinnedMessages()).Tooltip(locales.ChatPinnedMessages()).Style(s.Of(
				s.Width(28), s.Height(28), s.Radius(iui.RadiusCapsule), s.NoShrink(true),
				s.Align(s.Center), s.Justify(s.Center),
				s.Background(s.Transparent), s.TextColor(iui.Dim),
				s.Hover(s.Background(iui.PillBg), s.TextColor(iui.BaseContent)),
				iui.ButtonMotion,
			))
			listBtn.OnClick(func() { a.openChatPins(roomID) })
			listBtn.Children(func() {
				iui.GlyphIcon(icons.MaterialChevronRight).Element(18).Style(s.Of(s.Width(18), s.Height(18)))
			})
		})
	})
}

func chatPinPreviewText(m *network.ChatMessage) string {
	if m == nil {
		return ""
	}
	if m.IsDeleted() {
		return locales.ChatMessageDeleted()
	}
	content := strings.Join(strings.Fields(m.Content), " ")
	if content == "" && len(m.Attachments) > 0 {
		return locales.ChatAttachmentsCount(len(m.Attachments))
	}
	return content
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
	src, hasSource := a.session.Source.(ChatPinsSource)
	authed := strings.TrimSpace(a.session.Token) != "" || (hasSource && a.session.Source != nil && isStubSource(a.session.Source))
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
			list, err := loadRoomPins(ctx, src, roomID)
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
				if a.shell.activeChat != nil {
					a.shell.activeChat.setRoomPins(roomID, list)
				}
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
				if a.shell.activeChat != nil {
					a.shell.activeChat.setRoomPins(roomID, next)
				}
			})
		}()
	}

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill),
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
	url, bh := "", ""
	if m.Sender != nil {
		url = chatMemberPictureURL(a.session.Server, m.Sender)
		bh = m.Sender.AvatarFile().BlurHash()
	}
	return remoteAvatar(name, url, iui.AvatarOptions{Size: size, Blurhash: bh})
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
