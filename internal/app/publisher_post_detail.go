package app

import (
	"context"
	"errors"
	"net/http"
	"slices"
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

// PublisherPostDetailSource optionally supplies one publisher-owned post and
// the management actions on it: pinning, publishing state, visibility and its
// analytics. Deleting reuses PublisherPostDeleteSource and editing reuses
// EditPostSource through the composer, as the publisher posts list does.
type PublisherPostDetailSource interface {
	GetPost(ctx context.Context, id string) (network.Post, error)
	PinPost(ctx context.Context, id string, mode int) (network.Post, error)
	UnpinPost(ctx context.Context, id string) (network.Post, error)
	PublishPost(ctx context.Context, id string) (network.Post, error)
	UnpublishPost(ctx context.Context, id string) error
	SetPostVisibility(ctx context.Context, id string, visibility int) error
	GetPostAnalytics(ctx context.Context, id string, days int) (network.PostAnalytics, error)
}

// publisherPostDetailPath names one publisher-owned post's management page.
func publisherPostDetailPath(pubName, postID string) string {
	return "/creators/" + pathSegment(pubName) + "/posts/" + pathSegment(postID)
}

// openPublisherPostDetail pushes the management page for one of a publisher's
// posts.
func (a *App) openPublisherPostDetail(pubName, postID string) {
	a.pushRoute(publisherPostDetailPath(pubName, strings.TrimSpace(postID)))
}

// publisherPostVisibilityLevels are the visibility choices the page offers, in
// increasing privacy, matching Sphere's PostVisibility enum.
var publisherPostVisibilityLevels = []int{
	network.PostVisibilityPublic,
	network.PostVisibilityFriends,
	network.PostVisibilityUnlisted,
	network.PostVisibilityPrivate,
	network.PostVisibilityCloseFriendsOnly,
	network.PostVisibilityQuietPublic,
}

// publisherPostAnalyticsWindows are the analytics windows the page offers.
var publisherPostAnalyticsWindows = []int{7, 30, 90}

func publisherPostTypeName(t int) string {
	switch t {
	case 1:
		return locales.PostArticle()
	case 2:
		return locales.PostBlog()
	default:
		return locales.PostTypePost()
	}
}

func publisherPostTypeIcon(t int) iui.Icon {
	switch t {
	case 1:
		return iui.GlyphIcon(icons.MaterialArticle)
	case 2:
		return iui.GlyphIcon(icons.MaterialLink)
	default:
		return iui.GlyphIcon(icons.MaterialNotes)
	}
}

func publisherPostVisibilityName(v int) string {
	switch v {
	case network.PostVisibilityFriends:
		return locales.PostVisibilityFriends()
	case network.PostVisibilityUnlisted:
		return locales.PostVisibilityUnlisted()
	case network.PostVisibilityPrivate:
		return locales.PostVisibilityPrivate()
	case network.PostVisibilityCloseFriendsOnly:
		return locales.PostVisibilityCloseFriends()
	case network.PostVisibilityQuietPublic:
		return locales.PostVisibilityQuitePublic()
	default:
		return locales.PostVisibilityPublic()
	}
}

func publisherPostVisibilityIcon(v int) iui.Icon {
	switch v {
	case network.PostVisibilityFriends:
		return iui.GlyphIcon(icons.MaterialGroup)
	case network.PostVisibilityUnlisted:
		return iui.GlyphIcon(icons.MaterialVisibilityOff)
	case network.PostVisibilityPrivate:
		return iui.GlyphIcon(icons.MaterialLock)
	case network.PostVisibilityCloseFriendsOnly:
		return iui.FilledGlyphIcon(icons.MaterialFavorite)
	default:
		return iui.GlyphIcon(icons.MaterialPublic)
	}
}

func publisherPostPinModeName(mode int) string {
	switch mode {
	case network.PostPinModeRealm:
		return locales.RealmPage()
	case network.PostPinModeReply:
		return locales.ReplyPage()
	default:
		return locales.PublisherPage()
	}
}

// publisherPostStatus names a post's publish state and picks its glyph.
func publisherPostStatus(p network.Post, now time.Time) (string, iui.Icon) {
	switch {
	case p.DraftedAt != nil:
		return locales.Draft(), iui.GlyphIcon(icons.MaterialEdit)
	case p.PublishedAt != nil && p.PublishedAt.After(now):
		return locales.Scheduled(), iui.GlyphIcon(icons.MaterialSchedule)
	case p.PublishedAt != nil:
		return locales.PostMetricPublished(), iui.FilledGlyphIcon(icons.MaterialCheckCircle)
	default:
		return locales.Draft(), iui.GlyphIcon(icons.MaterialEdit)
	}
}

// publisherPostBadgeLabel is the publisher badge: the display name with its
// handle, falling back to the route's publisher name.
func publisherPostBadgeLabel(p network.Post, fallback string) string {
	if pub := p.Publisher; pub != nil {
		name := strings.TrimSpace(pub.DisplayName())
		handle := strings.TrimSpace(pub.Handle())
		switch {
		case name != "" && handle != "":
			return name + " · " + handle
		case name != "":
			return name
		case handle != "":
			return handle
		}
	}
	if fallback != "" {
		return "@" + fallback
	}
	return locales.UnknownPublisher()
}

func publisherPostAnalyticsEventLabel(event string) string {
	switch event {
	case "view":
		return locales.AnalyticsEventView()
	case "reply":
		return locales.AnalyticsEventReply()
	case "reaction.add":
		return locales.AnalyticsEventReactionAdd()
	case "reaction.remove":
		return locales.AnalyticsEventReactionRemove()
	case "bookmark.add":
		return locales.AnalyticsEventBookmarkAdd()
	case "bookmark.remove":
		return locales.AnalyticsEventBookmarkRemove()
	case "boost.add":
		return locales.AnalyticsEventBoostAdd()
	case "boost.remove":
		return locales.AnalyticsEventBoostRemove()
	case "award":
		return locales.AnalyticsEventAward()
	default:
		return event
	}
}

func publisherPostAnalyticsEventIcon(event string) iui.Icon {
	switch event {
	case "view":
		return iui.GlyphIcon(icons.MaterialVisibility)
	case "reply":
		return iui.GlyphIcon(icons.MaterialChatBubble)
	case "reaction.add", "reaction.remove":
		return iui.GlyphIcon(icons.MaterialAddReaction)
	case "bookmark.add", "bookmark.remove":
		return iui.FilledGlyphIcon(icons.MaterialBookmark)
	case "boost.add", "boost.remove":
		return iui.GlyphIcon(icons.MaterialRepeat)
	case "award":
		return iui.GlyphIcon(icons.MaterialWorkspacePremium)
	default:
		return iui.GlyphIcon(icons.MaterialInsights)
	}
}

// publisherPostDetailProperty is one labeled row of the post's details card.
func publisherPostDetailProperty(icon iui.Icon, label, value string) {
	ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10))).Children(func() {
		icon.Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Primary), s.NoShrink(true)))
		ui.Text(label).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Faint), s.Width(96), s.NoShrink(true),
		))
		ui.Text(value).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.BaseContent), s.Grow(1), s.MinWidth(0),
		))
	})
}

// publisherPostAnalyticsRow is one analytics event: its label, human/bot/unique
// split and total.
func publisherPostAnalyticsRow(ev network.PostAnalyticsEventSummary) {
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(10),
		s.Padding(4, 0),
	)).Children(func() {
		publisherPostAnalyticsEventIcon(ev.Event).Element(18).Style(s.Of(
			s.Width(18), s.Height(18), s.NoShrink(true), s.TextColor(iui.Primary),
		))
		col := ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2)))
		col.Children(func() {
			ui.Text(publisherPostAnalyticsEventLabel(ev.Event)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.BaseContent),
			))
			ui.Text(locales.AnalyticsEventMeta(ev.Humans, ev.Bots, ev.UniqueVisitors)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Faint),
			))
		})
		ui.Text(strconv.Itoa(ev.Total)).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
		))
	})
}

// publisherPostMetaScalar formats one scalar meta value; nested maps and lists
// stay out of the details rows.
func publisherPostMetaScalar(raw any) (string, bool) {
	switch v := raw.(type) {
	case string:
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed, true
		}
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64), true
	case bool:
		if v {
			return "true", true
		}
		return "false", true
	}
	return "", false
}

// publisherPostDetailPage shows one publisher-owned post with its preview,
// metadata and analytics, and the editor's actions: edit, pin/unpin to the
// publisher/realm/reply page, visibility, publish state, copy link, open in
// browser and delete.
func (a *App) publisherPostDetailPage(pubName, postID string, wide func() bool) {
	c := ui.Current()
	publisher := creatorName(pubName)
	postID = strings.TrimSpace(postID)
	src, hasSource := a.session.source.(PublisherPostDetailSource)
	delSrc, hasDelete := a.session.source.(PublisherPostDeleteSource)
	_, hasEdit := a.session.source.(EditPostSource)
	authed := strings.TrimSpace(a.session.token) != "" || (hasSource && a.session.source != nil && isStubSource(a.session.source))
	canFetch := hasSource && authed

	post := ui.NewSignalFunc[*network.Post](nil, nil)
	loading := ui.NewSignal(canFetch)
	errMsg := ui.NewSignal("")
	missing := ui.NewSignal(false)
	busy := ui.NewSignal(false)

	deleteOpen := ui.NewSignal(false)
	deleteTarget := ui.NewSignalFunc[*network.Post](nil, nil)

	analytics := ui.NewSignalFunc[*network.PostAnalytics](nil, nil)
	analyticsLoading := ui.NewSignal(false)
	analyticsFailed := ui.NewSignal(false)
	analyticsDays := ui.NewSignal(30)

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	setPost := func(p network.Post) {
		cp := p
		post.Set(&cp)
	}

	loadAnalytics := func(days int) {
		if !canFetch {
			return
		}
		analyticsLoading.Set(true)
		analyticsFailed.Set(false)
		go func() {
			summary, err := src.GetPostAnalytics(ctx, postID, days)
			c.Post(func() {
				analyticsLoading.Set(false)
				if err != nil {
					analytics.Set(nil)
					analyticsFailed.Set(true)
					return
				}
				cp := summary
				analytics.Set(&cp)
			})
		}()
	}

	loadPost := func() {
		if !canFetch {
			loading.Set(false)
			return
		}
		loading.Set(true)
		errMsg.Set("")
		missing.Set(false)
		go func() {
			p, err := src.GetPost(ctx, postID)
			c.Post(func() {
				loading.Set(false)
				if err != nil {
					var apiErr *network.APIError
					if errors.As(err, &apiErr) && apiErr.Status == http.StatusNotFound && post.Peek() == nil {
						missing.Set(true)
						return
					}
					if post.Peek() != nil {
						showSnackbar(c, err.Error())
						return
					}
					errMsg.Set(err.Error())
					return
				}
				errMsg.Set("")
				missing.Set(false)
				setPost(p)
				loadAnalytics(analyticsDays.Peek())
			})
		}()
	}
	if canFetch {
		loadPost()
	}

	pin := func(p network.Post, mode int) {
		if busy.Peek() {
			return
		}
		busy.Set(true)
		id := p.ID
		go func() {
			updated, err := src.PinPost(ctx, id, mode)
			c.Post(func() {
				busy.Set(false)
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				setPost(updated)
				showSnackbar(c, locales.PostPinned())
			})
		}()
	}

	unpin := func(p network.Post) {
		if busy.Peek() {
			return
		}
		busy.Set(true)
		id := p.ID
		go func() {
			updated, err := src.UnpinPost(ctx, id)
			c.Post(func() {
				busy.Set(false)
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				setPost(updated)
				showSnackbar(c, locales.PostUnpinned())
			})
		}()
	}

	setVisibility := func(p network.Post, visibility int) {
		if busy.Peek() {
			return
		}
		busy.Set(true)
		id := p.ID
		go func() {
			err := src.SetPostVisibility(ctx, id, visibility)
			c.Post(func() {
				busy.Set(false)
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				if cur := post.Peek(); cur != nil {
					cp := *cur
					cp.Visibility = visibility
					post.Set(&cp)
				}
				showSnackbar(c, locales.PublisherPostUpdated())
			})
		}()
	}

	publish := func(p network.Post) {
		if busy.Peek() {
			return
		}
		busy.Set(true)
		id := p.ID
		go func() {
			updated, err := src.PublishPost(ctx, id)
			c.Post(func() {
				busy.Set(false)
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				setPost(updated)
				showSnackbar(c, locales.ComposePublished())
			})
		}()
	}

	unpublish := func(p network.Post) {
		if busy.Peek() {
			return
		}
		busy.Set(true)
		id := p.ID
		go func() {
			err := src.UnpublishPost(ctx, id)
			c.Post(func() {
				busy.Set(false)
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				if cur := post.Peek(); cur != nil {
					cp := *cur
					now := c.Now()
					cp.DraftedAt = &now
					cp.PublishedAt = nil
					post.Set(&cp)
				}
				showSnackbar(c, locales.DraftUnscheduleDone())
			})
		}()
	}

	// backToPosts returns to the publisher's post list, popping back when this
	// page was pushed from it and replacing the stack otherwise.
	backToPosts := func() {
		listPath := publisherPostsPath(publisher)
		hist := a.nav.router.History()
		if n := len(hist); n >= 2 {
			prev := hist[n-2]
			if prev == listPath || strings.HasPrefix(prev, listPath+"?") {
				a.popRoute()
				return
			}
		}
		a.replaceRoute(listPath)
	}

	confirmDelete := func() {
		if busy.Peek() || !hasDelete {
			deleteOpen.Set(false)
			return
		}
		target := deleteTarget.Peek()
		if target == nil {
			deleteOpen.Set(false)
			return
		}
		busy.Set(true)
		id := target.ID
		go func() {
			err := delSrc.DeletePost(ctx, id)
			c.Post(func() {
				busy.Set(false)
				deleteOpen.Set(false)
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				showSnackbar(c, locales.PublisherPostDeleted())
				backToPosts()
			})
		}()
	}

	content := func(p network.Post) {
		now := c.Now()
		locale := c.Locale()

		// Post preview: the full post card, as readers see it.
		a.postDetailCard(p, now, false)

		// Management actions.
		actions := ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Wrap(true),
			s.Align(s.Center), s.GapX(8), s.GapY(8),
		))
		actions.Children(func() {
			disabled := busy.Get()
			if hasEdit {
				iui.Button(locales.Edit(), iui.ButtonOptions{
					Size: iui.SizeSmall, Disabled: disabled,
					OnClick: func() { a.openDraftEditor(p) },
				})
			}
			if p.PinMode == nil {
				pinBtn := iui.Button(locales.PinPost(), iui.ButtonOptions{
					Size: iui.SizeSmall, Disabled: disabled || p.ChainedPostID != nil,
				})
				pinBtn.Menu(func(m *ui.Menu) {
					if p.RepliedPostID != nil {
						m.Item(locales.ReplyPage()).Subtitle(locales.PinPostReplyHint()).OnClick(func() {
							pin(p, network.PostPinModeReply)
						})
						return
					}
					m.Item(locales.PublisherPage()).Subtitle(locales.PinPostPublisherHint()).OnClick(func() {
						pin(p, network.PostPinModePublisher)
					})
					realmItem := m.Item(locales.RealmPage()).OnClick(func() {
						pin(p, network.PostPinModeRealm)
					})
					if p.Realm != nil {
						realmItem.Subtitle(locales.PinPostRealmHint())
					} else {
						realmItem.Subtitle(locales.PinPostRealmDisabledHint()).Disabled(true)
					}
				})
			} else {
				iui.Button(locales.UnpinPost(), iui.ButtonOptions{
					Size: iui.SizeSmall, Disabled: disabled,
					OnClick: func() { unpin(p) },
				})
			}
			visBtn := iui.Button(locales.ChangeVisibility(), iui.ButtonOptions{
				Size: iui.SizeSmall, Disabled: disabled,
			})
			visBtn.Menu(func(m *ui.Menu) {
				for _, level := range publisherPostVisibilityLevels {
					level := level
					m.Item(publisherPostVisibilityName(level)).Radio(p.Visibility == level).OnClick(func() {
						setVisibility(p, level)
					})
				}
			})
			if p.DraftedAt != nil {
				iui.Button(locales.PostPublishNow(), iui.ButtonOptions{
					Size: iui.SizeSmall, Disabled: disabled,
					OnClick: func() { publish(p) },
				})
			} else {
				iui.Button(locales.DraftUnschedule(), iui.ButtonOptions{
					Size: iui.SizeSmall, Disabled: disabled,
					OnClick: func() { unpublish(p) },
				})
			}
			iui.ButtonPrimary(locales.OpenFullPost(), iui.ButtonOptions{
				Size:    iui.SizeSmall,
				OnClick: func() { a.openPost(p, true) },
			})
			iui.Button(locales.CopyLink(), iui.ButtonOptions{
				Size: iui.SizeSmall,
				OnClick: func() {
					ui.Current().WriteClipboard(network.PostWebURL(p))
					showSnackbar(ui.Current(), locales.LinkCopied())
				},
			})
			iui.Button(locales.OpenInBrowser(), iui.ButtonOptions{
				Size:    iui.SizeSmall,
				OnClick: func() { ui.Current().OpenURL(network.PostWebURL(p)) },
			})
			if hasDelete {
				iui.Button(locales.Delete(), iui.ButtonOptions{
					Kind: iui.KindDanger, Size: iui.SizeSmall, Disabled: disabled,
					OnClick: func() {
						cp := p
						deleteTarget.Set(&cp)
						deleteOpen.Set(true)
					},
				})
			}
		})

		// Details: publisher badge, state pills, times, counts and tags.
		details := ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Padding(16), s.Gap(10),
			s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		))
		details.Children(func() {
			ui.Text(locales.Details()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent),
			))
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Wrap(true),
				s.Align(s.Center), s.GapX(6), s.GapY(6),
			)).Children(func() {
				a.draftChip(iui.GlyphIcon(icons.MaterialBadge), publisherPostBadgeLabel(p, publisher), iui.PrimarySoft, iui.Primary)
				statusName, statusIcon := publisherPostStatus(p, now)
				a.draftChip(statusIcon, statusName, iui.Base300, iui.Dim)
				a.draftChip(publisherPostVisibilityIcon(p.Visibility),
					publisherPostVisibilityName(p.Visibility), iui.Base300, iui.Dim)
				if p.PinMode != nil {
					a.draftChip(iui.FilledGlyphIcon(icons.MaterialPushPin), locales.PinnedPost(), iui.PrimarySoft, iui.Primary)
				}
			})
			publisherPostDetailProperty(publisherPostTypeIcon(p.Type), locales.PostType(), publisherPostTypeName(p.Type))
			published := "-"
			if p.PublishedAt != nil {
				published = absoluteTime(locale, *p.PublishedAt)
			}
			publisherPostDetailProperty(iui.GlyphIcon(icons.MaterialSchedule), locales.PostMetricPublished(), published)
			if p.DraftedAt != nil {
				publisherPostDetailProperty(iui.GlyphIcon(icons.MaterialEdit), locales.PostMetricDrafted(), absoluteTime(locale, *p.DraftedAt))
			}
			publisherPostDetailProperty(iui.GlyphIcon(icons.MaterialEvent), locales.PostMetricCreated(), absoluteTime(locale, p.CreatedAt))
			if p.EditedAt != nil {
				publisherPostDetailProperty(iui.GlyphIcon(icons.MaterialEdit), locales.Edited(), absoluteTime(locale, *p.EditedAt))
			}
			if p.PinMode != nil {
				publisherPostDetailProperty(iui.FilledGlyphIcon(icons.MaterialPushPin), locales.PinnedPost(), publisherPostPinModeName(*p.PinMode))
			}
			publisherPostDetailProperty(iui.GlyphIcon(icons.MaterialVisibility), locales.PostMetricViews(), strconv.Itoa(p.ViewsTotal))
			publisherPostDetailProperty(iui.GlyphIcon(icons.MaterialThumbUp), locales.PostMetricUp(), strconv.Itoa(p.Upvotes))
			publisherPostDetailProperty(iui.GlyphIcon(icons.MaterialThumbDown), locales.PostMetricDown(), strconv.Itoa(p.Downvotes))
			publisherPostDetailProperty(iui.GlyphIcon(icons.MaterialChatBubble), locales.PostMetricReplies(), strconv.Itoa(p.RepliesCount))
			publisherPostDetailProperty(iui.GlyphIcon(icons.MaterialRepeat), locales.PostMetricBoosts(), strconv.Itoa(p.BoostCount))
			publisherPostDetailProperty(iui.GlyphIcon(icons.MaterialWorkspacePremium), locales.PostMetricScore(), strconv.Itoa(p.AwardedScore))
			publisherPostDetailProperty(iui.GlyphIcon(icons.MaterialAttachFile), locales.Attachments(), strconv.Itoa(len(p.Attachments)))
			publisherPostDetailProperty(iui.GlyphIcon(icons.MaterialSell), locales.Tags(), strconv.Itoa(len(p.Tags)))
			publisherPostDetailProperty(iui.GlyphIcon(icons.MaterialCategory), locales.Categories(), strconv.Itoa(len(p.Categories)))
			if len(p.Meta) > 0 {
				keys := make([]string, 0, len(p.Meta))
				for key := range p.Meta {
					keys = append(keys, key)
				}
				slices.Sort(keys)
				shown := 0
				for _, key := range keys {
					value, ok := publisherPostMetaScalar(p.Meta[key])
					if !ok {
						continue
					}
					if shown == 0 {
						ui.Text(locales.Metadata()).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold),
							s.TextColor(iui.Dim), s.PaddingTop(4),
						))
					}
					shown++
					publisherPostDetailProperty(iui.GlyphIcon(icons.MaterialInfo), key, value)
				}
			}
			if len(p.Tags) > 0 {
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Wrap(true),
					s.Align(s.Center), s.GapX(6), s.GapY(6),
				)).Children(func() {
					for _, tag := range p.Tags {
						label := strings.TrimSpace(tag.Name)
						if label == "" {
							label = strings.TrimSpace(tag.Slug)
						}
						if label == "" {
							continue
						}
						iui.Chip("#" + strings.TrimPrefix(label, "#"))
					}
				})
			}
			if len(p.Categories) > 0 {
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Wrap(true),
					s.Align(s.Center), s.GapX(6), s.GapY(6),
				)).Children(func() {
					for _, category := range p.Categories {
						label := strings.TrimSpace(category.Name)
						if label == "" {
							label = strings.TrimSpace(category.Slug)
						}
						if label == "" {
							continue
						}
						iui.Chip(label)
					}
				})
			}
		})

		// Analytics: the post's events over a selectable window.
		days := analyticsDays.Get()
		analyticsCard := ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Padding(16), s.Gap(8),
			s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		))
		analyticsCard.Children(func() {
			head := ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
			))
			head.Children(func() {
				ui.Text(locales.Analytics()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
					s.TextColor(iui.BaseContent), s.Grow(1),
				))
				rangeBtn := iui.Button(locales.AnalyticsLastDays(days), iui.ButtonOptions{
					Kind: iui.KindQuiet, Size: iui.SizeXSmall,
				})
				rangeBtn.Menu(func(m *ui.Menu) {
					for _, d := range publisherPostAnalyticsWindows {
						d := d
						m.Item(locales.AnalyticsLastDays(d)).Radio(d == days).OnClick(func() {
							analyticsDays.Set(d)
							loadAnalytics(d)
						})
					}
				})
			})
			switch {
			case analyticsFailed.Get():
				row := ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
				))
				row.Children(func() {
					ui.Text(locales.AnalyticsUnavailable()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim), s.Grow(1),
					))
					iui.Button(locales.Retry(), iui.ButtonOptions{
						Kind: iui.KindQuiet, Size: iui.SizeXSmall,
						OnClick: func() { loadAnalytics(days) },
					})
				})
			case analyticsLoading.Get() && analytics.Peek() == nil:
				iui.LoadingSkeleton(iui.SkeletonOptions{Rows: 2})
			default:
				summary := analytics.Get()
				if summary == nil || len(summary.Events) == 0 {
					ui.Text(locales.AnalyticsEmpty()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim),
					))
				} else {
					for _, ev := range summary.Events {
						publisherPostAnalyticsRow(ev)
					}
				}
			}
		})
	}

	// Delete confirmation.
	iui.ConfirmAction(deleteOpen, iui.ConfirmOptions{
		Title:       locales.PublisherPostDelete(),
		Body:        locales.PublisherPostDeleteConfirm(),
		Action:      locales.Delete(),
		CancelLabel: locales.Cancel(),
		Tone:        iui.ToneDanger,
		Busy:        busy.Get(),
		OnConfirm:   confirmDelete,
		OnCancel:    func() { deleteOpen.Set(false) },
	})

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		title := locales.PostDetails()
		if p := post.Get(); p != nil {
			title = publisherPostTitle(*p)
		}
		a.subPageHeader(title, iui.GlyphIcon(icons.MaterialDescription), func() {
			headerIcon(locales.Refresh(), iui.GlyphIcon(icons.MaterialRefresh), func() {
				if !canFetch {
					return
				}
				loadPost()
			})
		})
		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			feedColumn(func() {
				if !canFetch {
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialDescription),
						Title: locales.SignIn(),
						Body:  locales.PublisherPostsSignInBody(),
					})
					return
				}
				iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.Base100}, func() {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(12), s.Padding(4, 0, 28, 28))).Children(func() {
						ui.Dynamic(func() {
							cur := post.Get()
							switch {
							case loading.Get() && cur == nil:
								iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 4})
							case missing.Get() && cur == nil:
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialDescription),
									Title: locales.PostNotFound(),
								})
							case errMsg.Get() != "" && cur == nil:
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialWarning),
									Title: locales.FailedLoad(),
									Body:  errMsg.Get(),
									Action: func() {
										iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
											Size:    iui.SizeSmall,
											OnClick: func() { loadPost() },
										})
									},
								})
							case cur != nil:
								content(*cur)
							}
						})
					})
				})
			})
		})
	})
}
