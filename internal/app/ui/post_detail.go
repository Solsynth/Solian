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

// postDetailState owns the live post, replies and quick-reply draft of one
// Post Detail surface, shared by the side pane, full-page detail and blog
// sheet layouts.
type postDetailState struct {
	a        *App
	c        *ui.Context
	embedded bool

	ctx            context.Context
	replyPreviews  *replyPreviewCache
	repliesStarted bool
	localReplies   []network.Post
	postSig        *ui.Signal[network.Post]
	replies        *ui.Signal[[]network.Post]
	loadingReplies *ui.Signal[bool]
	repliesErr     *ui.Signal[string]
	replyText      *ui.Signal[string]
	replySending   *ui.Signal[bool]
	publisher      *ui.Signal[*network.Publisher]
	publisherOpen  *ui.Signal[bool]
}

func (a *App) newPostDetailState(initial network.Post, embedded bool) *postDetailState {
	c := ui.Current()
	ds, hasDetailSource := a.session.Source.(PostDetailSource)
	st := &postDetailState{
		a:              a,
		c:              c,
		embedded:       embedded,
		postSig:        ui.NewSignalFunc(initial, nil),
		replies:        ui.NewSignalFunc[[]network.Post](nil, nil),
		loadingReplies: ui.NewSignal(hasDetailSource),
		repliesErr:     ui.NewSignal(""),
		replyText:      ui.NewSignal(""),
		replySending:   ui.NewSignal(false),
		publisher:      ui.NewSignalFunc[*network.Publisher](nil, nil),
		publisherOpen:  ui.NewSignal(false),
	}

	ctx, cancel := context.WithCancel(context.Background())
	st.ctx = ctx
	ui.OnCleanup(cancel)
	st.replyPreviews = newReplyPreviewCache()
	if hasDetailSource && strings.TrimSpace(initial.ID) != "" {
		go func() {
			if full, err := ds.GetPost(ctx, initial.ID); err == nil && full.ID != "" {
				c.Post(func() { st.postSig.Set(full) })
			}
		}()
	}
	a.ensureManagedPublishers(c)
	return st
}

// replyChain reports whether a quick reply to p is a chain: posts the signed-in
// account owns, or a publisher it manages, take a chain child in Solian.
func (st *postDetailState) replyChain(p network.Post) bool {
	if p.Publisher == nil {
		return false
	}
	a := st.a
	if me := a.session.Me.Peek(); me != nil && p.Publisher.Account != nil &&
		strings.TrimSpace(p.Publisher.Account.ID) != "" &&
		strings.TrimSpace(p.Publisher.Account.ID) == strings.TrimSpace(me.ID) {
		return true
	}
	for _, pub := range a.compose.publishers.Peek() {
		if pub.ID != "" && pub.ID == p.Publisher.ID {
			return true
		}
		if pub.Name != "" && pub.Name == p.Publisher.Name {
			return true
		}
	}
	return false
}

func (st *postDetailState) sendReply() {
	a, c := st.a, st.c
	if st.replySending.Peek() {
		return
	}
	content := strings.TrimSpace(st.replyText.Peek())
	target := st.postSig.Peek()
	if content == "" || target.ID == "" {
		return
	}
	cs, ok := a.composeAuthed()
	if !ok {
		showSnackbar(c, locales.ComposeSignInRequired())
		return
	}
	chain := st.replyChain(target)
	pub := a.replyPublisher(st, target, chain)
	req := network.CreatePostRequest{Content: content, Type: 0}
	if chain {
		req.ChainedPostID = target.ID
	} else {
		req.RepliedPostID = target.ID
	}
	if pub != nil {
		req.Publisher = strings.TrimSpace(pub.Name)
	}
	st.replySending.Set(true)
	go func() {
		post, err := cs.CreatePost(context.Background(), req)
		c.Post(func() {
			st.replySending.Set(false)
			if err != nil {
				showSnackbar(c, err.Error())
				return
			}
			st.replyText.Set("")
			updated := st.postSig.Peek()
			if chain {
				updated.ChainedPosts = append(updated.ChainedPosts, post)
				st.postSig.Set(updated)
				return
			}
			st.localReplies = append(st.localReplies, post)
			st.replies.Set(append([]network.Post{post}, st.replies.Peek()...))
			updated.RepliesCount++
			st.postSig.Set(updated)
		})
	}()
}

// mountPublisherDialog mounts the quick reply's publisher picker. The
// current selection is resolved live, so the check mark follows the post and
// loaded defaults.
func (st *postDetailState) mountPublisherDialog() {
	st.a.publisherPickerDialog(st.publisherOpen, func() *network.Publisher {
		p := st.postSig.Get()
		return st.a.replyPublisher(st, p, st.replyChain(p))
	}, func(pub network.Publisher) {
		picked := pub
		st.publisher.Set(&picked)
	})
}

// loadReplies fetches the first replies page once the replies section is in
// view, so a collapsed blog sheet or an off-screen replies list costs no
// request.
func (st *postDetailState) loadReplies() {
	if st.repliesStarted {
		return
	}
	ds, ok := st.a.session.Source.(PostDetailSource)
	if !ok || st.ctx == nil || strings.TrimSpace(st.postSig.Peek().ID) == "" {
		return
	}
	st.repliesStarted = true
	st.loadingReplies.Set(true)
	go func() {
		page, err := ds.ListPostReplies(st.ctx, st.postSig.Peek().ID, 0, pageSize)
		st.c.Post(func() {
			st.loadingReplies.Set(false)
			if err != nil {
				st.repliesStarted = false
				st.repliesErr.Set(err.Error())
				return
			}
			seen := make(map[string]struct{}, len(page.Posts))
			merged := make([]network.Post, 0, len(st.localReplies)+len(page.Posts))
			for _, rep := range st.localReplies {
				if _, ok := seen[rep.ID]; ok {
					continue
				}
				seen[rep.ID] = struct{}{}
				merged = append(merged, rep)
			}
			for _, rep := range page.Posts {
				if _, ok := seen[rep.ID]; ok {
					continue
				}
				seen[rep.ID] = struct{}{}
				merged = append(merged, rep)
			}
			st.replies.Set(merged)
		})
	}()
}

// repliesSection renders the replies header and list shared by every detail
// layout. The replies request starts the first frame the section scrolls or
// expands into view.
func (st *postDetailState) repliesSection() {
	a, embedded := st.a, st.embedded
	section := ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(10)))
	section.Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
			s.Gap(6), s.Padding(6, 4, 2, 4),
		)).Children(func() {
			iui.FilledGlyphIcon(icons.MaterialChatBubble).Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Dim)))
			ui.Dynamic(func() {
				n := st.postSig.Get().RepliesCount
				if r := st.replies.Get(); len(r) > n {
					n = len(r)
				}
				ui.Text(locales.Replies(n)).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
					s.TextColor(iui.BaseContent),
				))
			})
		})

		ui.Dynamic(func() {
			if st.loadingReplies.Get() {
				ui.Text(locales.LoadingReplies()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Faint), s.Padding(8, 4),
				))
				return
			}
			if msg := st.repliesErr.Get(); msg != "" {
				ui.Text(locales.FailedReplies(msg)).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Error), s.Padding(8, 4),
				))
				return
			}
			list := st.replies.Get()
			if len(list) == 0 {
				ui.Text(locales.NoReplies()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Faint), s.Padding(8, 4),
				))
				return
			}
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(10))).Children(func() {
				for _, rep := range list {
					a.postReplyCard(rep, func() s.Color {
						if embedded {
							return iui.Base100
						}
						return iui.CardBg
					}(), st.replyPreviews)
				}
			})
		})
	})

	visible := section.InView(ui.InViewOptions{})
	ui.Watch(func() bool { return visible.Get() }, func(in bool, _ bool) {
		if in {
			st.loadReplies()
		}
	})
}

// quickReplyBar renders the quick reply composer pinned at the bottom of the
// detail surface. The publisher avatar opens the managed publisher picker
// when the account has publishers to switch between.
func (st *postDetailState) quickReplyBar() {
	bg := iui.Base100
	if st.embedded {
		bg = iui.CardBg
	}
	st.quickReplyBarOn(bg)
}

// quickReplyBarOn renders the quick reply composer over a specific surface
// colour, for the blog sheet's own background. It uses the chat composer's
// floating PillSurface: publisher avatar, frameless input and a send button
// that fills Primary when there is text to send.
func (st *postDetailState) quickReplyBarOn(bg s.Color) {
	a := st.a
	ui.Box().Style(s.Of(
		s.Width(s.Fill), s.NoShrink(true), s.Padding(8, 12, 12, 12),
		s.Background(bg),
	)).Children(func() {
		pill := iui.PillSurface(iui.PillSurfaceOptions{
			Radius:   28,
			PaddingY: 6,
			PaddingX: 8,
		}, func() {
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(4),
			)).Children(func() {
				ui.Dynamic(func() {
					if len(a.compose.publishers.Get()) == 0 {
						return
					}
					p := st.postSig.Get()
					pub := a.replyPublisher(st, p, st.replyChain(p))
					btn := ui.ButtonBase().Label(locales.SelectPublisher()).Tooltip(locales.SelectPublisher()).Style(s.Of(
						s.Width(38), s.Height(38), s.Radius(iui.RadiusCapsule), s.NoShrink(true),
						s.Align(s.Center), s.Justify(s.Center),
						s.Background(s.Transparent), s.Hover(s.Background(iui.PillBg)),
						iui.ButtonMotion,
					))
					btn.OnClick(func() { st.publisherOpen.Set(true) })
					btn.Children(func() {
						if pub != nil {
							a.avatar(pub, 28)
						} else {
							iui.GlyphIcon(icons.MaterialAccountCircle).Element(26).Style(s.Of(
								s.Width(26), s.Height(26), s.TextColor(iui.Dim),
							))
						}
					})
				})

				ui.TextInput(st.replyText).
					CaretGlide(iui.CaretGlideDuration).
					OnSubmit(st.sendReply).
					Label(locales.PostQuickReply()).
					Placeholder(locales.PostQuickReplyPlaceholder()).
					Style(s.Of(
						s.Grow(1), s.MinWidth(0), s.Height(38),
						s.Background(s.Transparent), s.BorderWidth(0),
						s.Padding(8, 6),
						s.Font(iui.FontSans), s.FontSize(14), s.TextColor(iui.BaseContent),
					))

				canSend := func() bool {
					return strings.TrimSpace(st.replyText.Get()) != "" && !st.replySending.Get()
				}
				sendBtn := ui.ButtonBase().Label(locales.Send()).Tooltip(locales.Send()).Style(s.Of(
					s.Width(38), s.Height(38), s.Radius(iui.RadiusCapsule), s.NoShrink(true),
					s.Align(s.Center), s.Justify(s.Center),
					s.Background(s.Transparent), s.TextColor(iui.Dim),
					s.When(canSend, s.Background(iui.Primary), s.TextColor(iui.PrimaryContent)),
					s.Hover(s.Background(iui.PillBg)),
					iui.ButtonMotion,
				))
				sendBtn.OnClick(st.sendReply)
				sendBtn.Children(func() {
					iui.GlyphIcon(icons.MaterialSend).Element(19).Style(s.Of(s.Width(19), s.Height(19)))
				})
			})
		})
		pill.Style(s.Of(s.Width(s.Fill)))
	})
}

// postDetailBody renders the post content and its replies list, shared by both
// the wide side pane and the full-page Post Detail screen.
func (a *App) postDetailBody(initial network.Post, embedded bool) {
	c := ui.Current()
	st := a.newPostDetailState(initial, embedded)
	st.mountPublisherDialog()

	outer := ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)))
	outer.Children(func() {
		sv := iui.ScrollView(iui.ScrollOptions{
			Extent: 24,
			Color: func() s.Color {
				if embedded {
					return iui.CardBg
				}
				return iui.Base100
			}(),
		}, func() {
			col := ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Gap(12),
				s.Padding(4, func() float32 {
					if embedded {
						return 14
					}
					return 0
				}(), 32, func() float32 {
					if embedded {
						return 14
					}
					return 0
				}()),
			))
			col.Children(func() {
				ui.Dynamic(func() {
					p := st.postSig.Get()
					a.postDetailCard(p, c.Now(), embedded)
				})
				st.repliesSection()
			})
		})
		sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
		st.quickReplyBar()
	})
}

// postDetailCard renders the full post inside the Post Detail view or side
// pane, including the built-in Blog WebView for type==2 posts, full reactions,
// references, embeds, metadata, and engagement counts.
func (a *App) postDetailCard(p network.Post, now time.Time, embedded bool) {
	bg := iui.CardBg
	if embedded {
		bg = iui.Base100
	}
	card := ui.Column().BaseStyle(s.Of(
		s.Width(s.Fill), s.Padding(16), s.Gap(10),
		s.Radius(iui.RadiusCard), s.Background(bg),
		s.Font(iui.FontSans), s.TextColor(iui.BaseContent),
	)).Role(ui.RoleArticle).Label(locales.PostDetailBy(p.Publisher.DisplayName()))
	card.ContextMenu(func(m *ui.Menu) {
		a.postMenuItems(m, p)
		m.Separator()
		m.EditItems()
	})
	card.Selectable()
	card.Children(func() {
		if p.RepliedPost != nil || p.RepliedGone {
			a.referencedReplySection(p, now)
		}
		if p.ChainedPost != nil {
			a.postChainedPrecedingRow(*p.ChainedPost, now)
		}
		if p.Sponsored {
			a.sponsoredBadge()
		}
		if p.Type == 2 {
			a.postHeader(p, now, true)
			webHeight := float32(620)
			if embedded {
				webHeight = 460
			}
			a.blogPostWebView(p, webHeight)
			if title := strings.TrimSpace(p.Title); title != "" {
				ui.Text(title).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(18), s.FontWeight(s.Bold),
					s.LineHeight(1.35), s.LetterSpacing(-0.2), s.TextColor(iui.BaseContent),
				))
			}
			if desc := strings.TrimSpace(p.Description); desc != "" {
				ui.Text(desc).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14), s.LineHeight(1.45),
					s.TextColor(iui.Dim),
				))
			}
			if p.ForwardedPost != nil || p.ForwardedGone {
				a.forwardedReferenceCard(p, now)
			}
			if p.EmbedView != nil {
				a.postEmbedView(p.EmbedView)
			}
			a.postEmbeds(p)
			a.postMeta(p, now, true)
			a.postReactionList(p)
		} else if len(p.ChainedPosts) > 0 {
			a.postChainedHeadAndChildren(p, now, true)
		} else {
			a.postHeader(p, now, true)
			if p.Type == 1 {
				if thumb := p.Thumbnail(); thumb != nil && network.AttachmentURL(a.session.Server, *thumb) != "" {
					a.singleMedia([]network.Attachment{*thumb})
				}
			}
			a.postBody(p, now, true)
			if p.ForwardedPost != nil || p.ForwardedGone {
				a.forwardedReferenceCard(p, now)
			}
			if p.EmbedView != nil {
				a.postEmbedView(p.EmbedView)
			}
			a.postEmbeds(p)
			a.postMeta(p, now, true)
			a.postReactionList(p)
		}
		a.postDetailActionRail(p)
		if p.RepliesCount > 0 || p.BoostCount > 0 || p.Upvotes > 0 || p.ViewsTotal > 0 {
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
				s.Gap(16), s.PaddingTop(2),
			)).Children(func() {
				stat := func(icon iui.Icon, n int) {
					if n <= 0 {
						return
					}
					ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4))).Children(func() {
						icon.Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(iui.Faint)))
						ui.Textf("%d", n).Style(s.Of(s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Faint)))
					})
				}
				stat(iui.GlyphIcon(icons.MaterialChatBubble), p.RepliesCount)
				stat(iui.GlyphIcon(icons.MaterialRepeat), p.BoostCount)
				stat(iui.GlyphIcon(icons.MaterialArrowUpward), p.Upvotes)
				stat(iui.GlyphIcon(icons.MaterialVisibility), p.ViewsTotal)
			})
		}
	})
}
