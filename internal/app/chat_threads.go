package app

import (
	"context"
	"sort"
	"strings"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// chatThreadPageSize matches LightHouse's maximum take for the thread
// endpoint and Solian's panel default.
const chatThreadPageSize = 100

// ChatThreadSource supplies a message's thread and its reply composer.
// *network.Client implements it.
type ChatThreadSource interface {
	GetChatMessageThread(ctx context.Context, roomID, messageID string, offset, take int) (network.ChatThreadPage, error)
	SendChatThreadReply(ctx context.Context, roomID, threadID, content string) (network.ChatMessage, error)
}

// openChatThread opens the thread page for messageID in roomID.
func (a *App) openChatThread(roomID, messageID string) {
	a.pushRoute(chatThreadPath(roomID, messageID))
}

// sortChatThreadReplies returns a chronological copy of replies (oldest
// first), keeping server tree order for equal timestamps, as Solian's
// thread panel and sheet display flattened replies.
func sortChatThreadReplies(replies []network.ChatThreadReply) []network.ChatThreadReply {
	out := append([]network.ChatThreadReply(nil), replies...)
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Message.CreatedAt.Before(out[j].Message.CreatedAt)
	})
	return out
}

// appendChatThreadReply returns page with reply appended as a new root-level
// reply, deduplicated by message ID and kept chronological.
func appendChatThreadReply(page network.ChatThreadPage, reply network.ChatMessage) network.ChatThreadPage {
	replies := append([]network.ChatThreadReply(nil), page.Replies...)
	if reply.ID != "" {
		for _, node := range replies {
			if node.Message.ID == reply.ID {
				return page
			}
		}
	}
	replies = append(replies, network.ChatThreadReply{Message: reply, Depth: 0})
	page.Replies = sortChatThreadReplies(replies)
	return page
}

// chatThreadPage renders Solian's ChatThreadPanel / ChatThreadSheet: the
// thread root, its flattened replies (indented by depth), and a composer
// that posts into the thread with thread_id.
func (a *App) chatThreadPage(roomID, messageID string, wide func() bool) {
	c := ui.Current()
	roomID = strings.TrimSpace(roomID)
	messageID = strings.TrimSpace(messageID)
	src, hasSource := a.session.source.(ChatThreadSource)
	authed := strings.TrimSpace(a.session.token) != "" || (hasSource && a.session.source != nil && isStubSource(a.session.source))
	canFetch := hasSource && authed && roomID != "" && messageID != ""

	thread := ui.NewSignalFunc[*network.ChatThreadPage](nil, nil)
	loading := ui.NewSignal(canFetch)
	loadErr := ui.NewSignal("")
	draft := ui.NewSignal("")
	sending := ui.NewSignal(false)
	sendErr := ui.NewSignal("")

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
			page, err := src.GetChatMessageThread(ctx, roomID, messageID, 0, chatThreadPageSize)
			if err == nil {
				page.Replies = sortChatThreadReplies(page.Replies)
			}
			c.Post(func() {
				if cur != loadGen {
					return
				}
				loading.Set(false)
				if err != nil {
					loadErr.Set(err.Error())
					if thread.Peek() != nil {
						showSnackbar(c, err.Error())
					}
					return
				}
				loadErr.Set("")
				thread.Set(&page)
			})
		}()
	}
	if canFetch {
		load(true)
	}

	send := func() {
		if !canFetch || sending.Peek() {
			return
		}
		text := strings.TrimSpace(draft.Peek())
		if text == "" {
			return
		}
		sending.Set(true)
		sendErr.Set("")
		go func() {
			reply, err := src.SendChatThreadReply(ctx, roomID, messageID, text)
			c.Post(func() {
				sending.Set(false)
				if err != nil {
					sendErr.Set(err.Error())
					return
				}
				sendErr.Set("")
				draft.Set("")
				cur := thread.Peek()
				if cur == nil {
					load(false)
					return
				}
				next := appendChatThreadReply(*cur, reply)
				thread.Set(&next)
			})
		}()
	}

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(locales.ChatThread(), iui.GlyphIcon(icons.MaterialChatBubble), func() {
			if canFetch {
				headerIcon(locales.Refresh(), iui.GlyphIcon(icons.MaterialRefresh), func() { load(false) })
			}
		})

		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			feedColumn(func() {
				if !canFetch {
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialChatBubble),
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
							case loading.Get() && thread.Get() == nil:
								iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 4})
							case loadErr.Get() != "" && thread.Get() == nil:
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialWarning),
									Title: locales.ChatThreadLoadFailed(),
									Body:  loadErr.Get(),
									Action: func() {
										iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
											Size:    iui.SizeSmall,
											OnClick: func() { load(false) },
										})
									},
								})
							case thread.Get() != nil:
								t := thread.Get()
								a.chatThreadMessageRow(t.Root, 0, true)
								if len(t.Replies) == 0 {
									iui.EmptyState(iui.EmptyStateOptions{
										Icon:  iui.GlyphIcon(icons.MaterialChatBubble),
										Title: locales.ChatThreadNoReplies(),
									})
									return
								}
								ui.Text(locales.ChatThreadRepliesCount(len(t.Replies))).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold),
									s.TextColor(iui.Dim), s.Padding(2, 4),
								))
								for _, node := range t.Replies {
									a.chatThreadMessageRow(node.Message, node.Depth, false)
								}
							}
						})
					})
				})
				sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))

				ui.Show(func() bool { return thread.Get() != nil }, func() {
					a.chatThreadComposer(draft, sending, sendErr, send)
				})
			})
		})
	})
}

// chatThreadMessageRow draws one message in the thread: avatar, sender name
// and time, content (Markdown-aware like the room timeline) and attachment
// summary. Replies indent 16 DIP per depth, capped at 64 DIP.
func (a *App) chatThreadMessageRow(m network.ChatMessage, depth int, root bool) {
	indent := float32(depth * 16)
	if indent < 0 {
		indent = 0
	}
	if indent > 64 {
		indent = 64
	}
	outer := ui.Box().Style(s.Of(
		s.Width(s.Fill), s.PaddingLeft(indent),
		s.PaddingBottom(func() float32 {
			if root {
				return 4
			}
			return 0
		}()),
	))
	outer.Children(func() {
		row := ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(10),
			s.Padding(8, 12), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		))
		row.Children(func() {
			av := ui.Box().Style(s.Of(s.Width(36), s.Height(36), s.NoShrink(true)))
			av.Children(func() { a.chatMessageAvatar(m, iui.AvatarMd) })

			body := ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(4)))
			body.Children(func() {
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.MinWidth(0),
				)).Children(func() {
					chatMessageSenderName(m, s.Of(
						s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
						s.TextColor(iui.BaseContent), s.SingleLine(true),
					)).Style(s.Of(s.Shrink(1), s.MinWidth(0)))
					if !m.CreatedAt.IsZero() {
						ui.Text(formatMessageTime(ui.Current().Now(), m.CreatedAt)).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(11), s.TextColor(iui.Faint), s.NoShrink(true),
						))
					}
					if m.EditedAt != nil && !m.IsDeleted() {
						ui.Text("(" + locales.ChatEdited() + ")").Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(10.5), s.TextColor(iui.Faint), s.NoShrink(true),
						))
					}
				})

				if m.IsDeleted() {
					ui.Text(locales.ChatMessageDeleted()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Dim),
					))
				} else if content := strings.TrimSpace(m.Content); content != "" {
					if looksLikeMarkdown(content) {
						a.markdownContent(content)
					} else {
						ui.Text(content).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(13.5), s.LineHeight(1.45),
							s.TextColor(iui.BaseContent),
						))
					}
				}
				if !m.IsDeleted() && len(m.Attachments) > 0 {
					ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4))).Children(func() {
						iui.GlyphIcon(icons.MaterialAttachFile).Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(iui.Dim)))
						ui.Text(locales.ChatAttachmentsCount(len(m.Attachments))).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
						))
					})
				}
			})
		})
	})
}

// chatThreadComposer is the thread's own reply bar: a field bound to draft
// and a send button that disables while a send is in flight. A failed send
// keeps the draft and shows the error above the field.
func (a *App) chatThreadComposer(
	draft *ui.Signal[string],
	sending *ui.Signal[bool],
	sendErr *ui.Signal[string],
	onSend func(),
) {
	col := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.NoShrink(true), s.Padding(8, 12, 12, 12),
		s.Gap(6), s.Background(iui.Base100),
	))
	col.Children(func() {
		ui.Dynamic(func() {
			if msg := sendErr.Get(); msg != "" {
				ui.Text(msg).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Error),
					s.Padding(0, 2),
				))
			}
		})
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
		)).Children(func() {
			field := iui.TextField(draft, iui.FieldOptions{
				Label:       locales.ChatThreadReplyPlaceholder(),
				Placeholder: locales.ChatThreadReplyPlaceholder(),
				Size:        iui.FieldSmall,
			})
			field.Style(s.Of(s.Grow(1), s.MinWidth(0)))
			if field.Input != nil {
				field.Input.OnSubmit(onSend)
			}
			ui.Dynamic(func() {
				iui.ButtonPrimary(locales.ChatSend(), iui.ButtonOptions{
					Size:     iui.SizeSmall,
					Disabled: sending.Get(),
					OnClick:  onSend,
				})
			})
		})
	})
}
