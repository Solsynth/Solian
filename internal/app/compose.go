package app

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
	"src.solsynth.dev/islandui/iuf/ui/richtext"
)

// ComposeSource optionally publishes new posts.
type ComposeSource interface {
	CreatePost(ctx context.Context, req network.CreatePostRequest) (network.Post, error)
}

// EditPostSource optionally updates an existing post or draft.
type EditPostSource interface {
	UpdatePost(ctx context.Context, id string, req network.CreatePostRequest) (network.Post, error)
}

type composeMode uint8

const (
	composeMoment composeMode = iota
	composeArticle
	composeLink
)

// composeTargetKind is the relationship a new post has to an existing post.
type composeTargetKind uint8

const (
	composeTargetReply composeTargetKind = iota
	composeTargetForward
	composeTargetChain
)

// composeTarget is the existing post a composer is replying to, forwarding or
// chaining onto. The server rejects chaining to another publisher's post, so
// chaining is offered only for the signed-in account's own posts.
type composeTarget struct {
	kind composeTargetKind
	post network.Post
}

// composeStore owns the composer surfaces: the floating compose menu, the
// Moments overlay, the link dialog, draft editor seeds and the drafts-changed
// tick that refreshes the drafts page.
type composeStore struct {
	menu           *ui.Signal[bool]
	momentOpen     *ui.Signal[bool]
	momentMin      *ui.Signal[bool]
	momentExpanded *ui.Signal[bool]
	momentState    *composeState
	articleSeed    *composeState
	linkOpen       *ui.Signal[bool]
	linkState      *composeState
	draftsDirty    *ui.Signal[int]

	// Managed publishers and default publishing settings for the composer
	// and quick-reply publisher switchers.
	publishers        *ui.Signal[[]network.Publisher]
	pubSettings       *ui.Signal[*network.PublishingSettings]
	publishersLoading *ui.Signal[bool]
	publishersFetched bool
}

func newComposeStore() *composeStore {
	return &composeStore{
		menu:           ui.NewSignal(false),
		momentOpen:     ui.NewSignal(false),
		momentMin:      ui.NewSignal(false),
		momentExpanded: ui.NewSignal(false),
		linkOpen:       ui.NewSignal(false),
		draftsDirty:    ui.NewSignal(0),

		publishers:        ui.NewSignalFunc[[]network.Publisher](nil, nil),
		pubSettings:       ui.NewSignalFunc[*network.PublishingSettings](nil, nil),
		publishersLoading: ui.NewSignal(false),
	}
}

// composeState is the live draft of one composer surface. The rich text
// document owns the body; the title, description and link are signals.
type composeState struct {
	mode          composeMode
	title         *ui.Signal[string]
	description   *ui.Signal[string]
	linkURL       *ui.Signal[string]
	doc           *richtext.Document
	publishing    *ui.Signal[bool]
	stickersOpen  *ui.Signal[bool]
	featuresOpen  *ui.Signal[bool]
	attachments   *ui.Signal[[]*composerAttachment]
	embeds        *ui.Signal[[]map[string]any]
	editingID     string
	target        *composeTarget
	publisher     *ui.Signal[*network.Publisher]
	publisherOpen *ui.Signal[bool]
}

func newComposeState(mode composeMode) *composeState {
	return &composeState{
		mode:          mode,
		title:         ui.NewSignal(""),
		description:   ui.NewSignal(""),
		linkURL:       ui.NewSignal(""),
		doc:           richtext.NewDocument(richtext.ParseMarkdown("")),
		publishing:    ui.NewSignal(false),
		stickersOpen:  ui.NewSignal(false),
		featuresOpen:  ui.NewSignal(false),
		attachments:   ui.NewSignalFunc[[]*composerAttachment](nil, nil),
		embeds:        ui.NewSignalFunc[[]map[string]any](nil, nil),
		publisher:     ui.NewSignalFunc[*network.Publisher](nil, nil),
		publisherOpen: ui.NewSignal(false),
	}
}

// composeToolbarActions are the composer's editor-toolbar actions: attach
// files, toggle the shared Features/embed picker panel, and toggle the sticker
// picker, beside the formatting tools.
func composeToolbarActions(a *App, st *composeState) []iui.RichTextToolbarAction {
	if st == nil {
		return nil
	}
	return []iui.RichTextToolbarAction{
		{
			Label: locales.AttachFiles(),
			Icon:  iui.GlyphIcon(icons.MaterialAttachFile),
			OnClick: func() {
				a.pickAndAttach(ui.Current(), st.attachments, "post", nil)
			},
		},
		{
			Label:  locales.ChatComposerFeatures(),
			Icon:   iui.GlyphIcon(icons.MaterialAddCircle),
			Active: func() bool { return st.featuresOpen.Get() },
			OnClick: func() {
				next := !st.featuresOpen.Peek()
				st.featuresOpen.Set(next)
				if next {
					st.stickersOpen.Set(false)
				}
			},
		},
		{
			Label:  locales.Stickers(),
			Icon:   iui.GlyphIcon(icons.MaterialStickyNote2),
			Active: func() bool { return st.stickersOpen.Get() },
			OnClick: func() {
				next := !st.stickersOpen.Peek()
				st.stickersOpen.Set(next)
				if next {
					st.featuresOpen.Set(false)
				}
			},
		},
	}
}

// composeEmbedPreviews renders the shared dismissible embed preview tiles
// above the attachment strip (Survey, Fund, Location, Calendar Event, Work Status).
func (a *App) composeEmbedPreviews(st *composeState) {
	if st == nil || st.embeds == nil {
		return
	}
	a.composerEmbedBanners(st.embeds)
}

// composeFeaturesPanel is the expandable Features panel under the editor,
// sharing the exact same embed pickers as the chat composer's Features tab.
func (a *App) composeFeaturesPanel(st *composeState) {
	if st == nil || st.featuresOpen == nil {
		return
	}
	ui.Show(st.featuresOpen.Get, func() {
		panel := ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Padding(10),
			s.Radius(iui.RadiusControl), s.Background(iui.Base200), s.Overflow(s.Clip),
			composeSheetMotion,
			s.Enter(s.Opacity(0), s.Y(-6)), s.Exit(s.Opacity(0), s.Y(-6)),
		))
		panel.Children(func() {
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Wrap(true),
				s.GapX(8), s.GapY(8),
			)).Children(func() {
				a.composerFeatureTiles(false, func(emb map[string]any) {
					setEmbedInSignal(st.embeds, emb)
					st.featuresOpen.Set(false)
				})
			})
		})
	})
}

// composeStickerPanel is the expandable sticker picker under the editor.
// Picking a sticker inserts its :prefix+slug: placeholder at the caret.
func (a *App) composeStickerPanel(st *composeState) {
	if st == nil || st.stickersOpen == nil {
		return
	}
	ui.Show(st.stickersOpen.Get, func() {
		panel := ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Height(260), s.Padding(6),
			s.Radius(iui.RadiusControl), s.Background(iui.Base200), s.Overflow(s.Clip),
			composeSheetMotion,
			s.Enter(s.Opacity(0), s.Y(-6)), s.Exit(s.Opacity(0), s.Y(-6)),
		))
		panel.Children(func() {
			a.stickerPicker(stickerPickerOptions{
				Height: 248,
				OnPick: func(pack network.StickerPack, sticker network.Sticker) {
					st.doc.InsertText(":" + pack.Prefix + "+" + sticker.Slug + ":")
				},
			})
		})
	})
}

// composeAttachmentStrip lists the composer's picked or pasted attachments
// under the editor, each showing its upload progress.
func (a *App) composeAttachmentStrip(st *composeState) {
	if st == nil || st.attachments == nil {
		return
	}
	a.attachmentStrip(st.attachments, "post", false)
}

// composeDockMotion animates the floating Moments composer as it opens,
// minimizes and expands.
var composeDockMotion = ui.Animate(&ui.Transition{
	Animation:    ui.Animation{Duration: iui.DurationSlow, Ease: iui.EaseMorph},
	Opacity:      true,
	Pose:         true,
	Position:     true,
	Width:        true,
	Height:       true,
	Colors:       true,
	Radius:       true,
	Shadow:       true,
	ExitDuration: iui.DurationFast,
	ExitEase:     iui.EaseIn,
})

// composeSheetMotion animates the compose chooser and link post sheets.
var composeSheetMotion = iui.FloatMotion

func composeRichLabels() iui.RichTextToolbarLabels {
	return iui.RichTextToolbarLabels{
		Bold:            locales.ComposeBold(),
		Italic:          locales.ComposeItalic(),
		Underline:       locales.ComposeUnderline(),
		Strikethrough:   locales.ComposeStrikethrough(),
		Code:            locales.ComposeCode(),
		Heading1:        locales.ComposeHeading1(),
		Heading2:        locales.ComposeHeading2(),
		Bullets:         locales.ComposeBullets(),
		Numbers:         locales.ComposeNumbers(),
		Quote:           locales.ComposeQuote(),
		CodeBlock:       locales.ComposeCodeBlock(),
		Link:            locales.ComposeLink(),
		LinkField:       locales.ComposeLinkField(),
		LinkPlaceholder: locales.ComposeLinkPlaceholder(),
		LinkApply:       locales.ComposeLinkApply(),
		LinkRemove:      locales.ComposeLinkRemove(),
		Undo:            locales.ComposeUndo(),
		Redo:            locales.ComposeRedo(),
	}
}

func (a *App) composeAuthed() (ComposeSource, bool) {
	cs, hasSource := a.session.source.(ComposeSource)
	authed := strings.TrimSpace(a.session.token) != "" || (hasSource && a.session.source != nil && isStubSource(a.session.source))
	return cs, authed && hasSource
}

func validLinkURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	return strings.TrimSpace(u.Host) != ""
}

// seedComposeState fills a compose state from an existing post, for editing
// a draft from the draft box.
func seedComposeState(st *composeState, p network.Post) {
	if st == nil {
		return
	}
	st.editingID = p.ID
	if p.Publisher != nil {
		pub := *p.Publisher
		st.publisher.Set(&pub)
	}
	st.title.Set(strings.TrimSpace(p.Title))
	st.description.Set(strings.TrimSpace(p.Description))
	content := p.Content
	if p.Type == 2 {
		if link := p.BlogURL(); link != "" {
			content = link
		}
	}
	st.linkURL.Set(content)
	st.doc = richtext.NewDocument(richtext.ParseMarkdown(content))
	if len(p.Attachments) > 0 {
		atts := make([]*composerAttachment, 0, len(p.Attachments))
		for _, att := range p.Attachments {
			atts = append(atts, &composerAttachment{
				ID: att.ID, Name: att.Name, MimeType: att.MimeType, Size: att.Size,
				Width: int(att.Width), Height: int(att.Height), URL: att.URL,
			})
		}
		st.attachments.Set(atts)
	}
	if rawEmbeds := p.RawEmbeds(); len(rawEmbeds) > 0 {
		st.embeds.Set(slices.Clone(rawEmbeds))
	}
}

// openDraftEditor opens the matching composer seeded with a draft or
// scheduled post.
func (a *App) openDraftEditor(p network.Post) {
	switch p.Type {
	case 1:
		st := newComposeState(composeArticle)
		seedComposeState(st, p)
		a.compose.articleSeed = st
		a.pushRoute(pathComposeArticle)
	case 2:
		st := newComposeState(composeLink)
		seedComposeState(st, p)
		a.compose.linkState = st
		a.compose.linkOpen.Set(true)
	default:
		st := newComposeState(composeMoment)
		seedComposeState(st, p)
		a.compose.momentState = st
		a.pushRoute(pathComposePost)
	}
}

// publishCompose validates and sends the draft, toasting the result and
// calling onDone once the server accepted it.
func (a *App) publishCompose(c *ui.Context, st *composeState, onDone func()) {
	if st == nil || st.publishing.Peek() {
		return
	}
	atts := st.attachments.Peek()
	embeds := slices.Clone(st.embeds.Peek())
	req := network.CreatePostRequest{
		Title:       strings.TrimSpace(st.title.Peek()),
		Description: strings.TrimSpace(st.description.Peek()),
		Embeds:      embeds,
	}
	var published string
	switch st.mode {
	case composeLink:
		link := strings.TrimSpace(st.linkURL.Peek())
		if !validLinkURL(link) {
			showSnackbar(c, locales.ComposeLinkInvalid())
			return
		}
		req.Type = 2
		req.Content = link
		published = locales.ComposeLinkPublished()
	case composeArticle:
		body := strings.TrimSpace(st.doc.Text().Markdown())
		if body == "" && req.Title == "" && len(atts) == 0 && len(embeds) == 0 {
			return
		}
		req.Type = 1
		req.Content = body
		published = locales.ComposeArticlePublished()
	default:
		body := strings.TrimSpace(st.doc.Text().Markdown())
		if body == "" && len(atts) == 0 && len(embeds) == 0 {
			return
		}
		req.Type = 0
		req.Content = body
		published = locales.ComposeMomentPublished()
	}
	if st.target != nil && st.target.post.ID != "" {
		switch st.target.kind {
		case composeTargetReply:
			req.RepliedPostID = st.target.post.ID
		case composeTargetForward:
			req.ForwardedPostID = st.target.post.ID
		case composeTargetChain:
			req.ChainedPostID = st.target.post.ID
		}
	}
	if pub := a.composePublishPublisher(st); pub != nil {
		req.Publisher = strings.TrimSpace(pub.Name)
	}
	cs, ok := a.composeAuthed()
	if !ok {
		showSnackbar(c, locales.ComposeSignInRequired())
		return
	}
	st.publishing.Set(true)
	taskTitle := req.Title
	if taskTitle == "" {
		taskTitle = locales.TaskPublishingPost()
	}
	taskID := a.tasks.addTask(taskTitle, taskTypePostPublish, taskInProgress, map[string]any{
		"attachmentCount": len(atts),
	})
	jobCtx, cancelJob := context.WithCancel(context.Background())
	var userCancelled atomic.Bool
	a.tasks.setCancel(taskID, func() {
		userCancelled.Store(true)
		cancelJob()
		for _, att := range atts {
			if att.Entry != nil {
				att.Entry.cancel()
			}
		}
	})
	editingID := st.editingID
	go func() {
		ids, err := a.uploadedAttachmentIDs(atts, func(i, total int, fraction float64) {
			c.Post(func() {
				a.tasks.setProgress(taskID, 0.1+((float64(i)+fraction)/float64(total))*0.5, "")
			})
		})
		if err == nil {
			req.Attachments = ids
			if editingID != "" {
				es, ok := a.session.source.(EditPostSource)
				if !ok {
					err = errors.New("editing posts is unavailable")
				} else {
					c.Post(func() {
						a.tasks.setProgress(taskID, 0.6, locales.TaskPublishingPost())
					})
					_, err = es.UpdatePost(jobCtx, editingID, req)
				}
			} else {
				c.Post(func() {
					a.tasks.setProgress(taskID, 0.6, locales.TaskPublishingPost())
				})
				_, err = cs.CreatePost(jobCtx, req)
			}
		}
		cancelled := userCancelled.Load()
		c.Post(func() {
			defer cancelJob()
			st.publishing.Set(false)
			if err != nil {
				if cancelled {
					a.tasks.finishTask(taskID, taskCancelled, locales.TaskStatusCancelled(), "", nil)
					showSnackbar(c, locales.TaskStatusCancelled())
					return
				}
				a.tasks.finishTask(taskID, taskFailed, locales.TaskPublishFailed(), err.Error(), nil)
				showSnackbar(c, err.Error())
				return
			}
			a.tasks.finishTask(taskID, taskCompleted, locales.TaskPublishedPost(), "", nil)
			for _, att := range atts {
				if att.Entry != nil {
					a.uploads.forget(att.ID)
				}
			}
			st.attachments.Set(nil)
			if editingID != "" {
				st.editingID = ""
				showSnackbar(c, locales.DraftSaved())
				if a.compose.draftsDirty != nil {
					a.compose.draftsDirty.Update(func(n int) int { return n + 1 })
				}
				a.timeline.refresh()
				if onDone != nil {
					onDone()
				}
				return
			}
			showSnackbar(c, published)
			if onDone != nil {
				onDone()
			}
			a.timeline.refresh()
		})
	}()
}

func (a *App) composeSignInBanner() {
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(12, 16), s.Gap(10),
		s.Align(s.Center), s.Justify(s.SpaceBetween),
		s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
	)).Children(func() {
		ui.Text(locales.ComposeSignInRequired()).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.Dim), s.Grow(1),
		))
		iui.Button(locales.SettingsTitle(), iui.ButtonOptions{
			Size:    iui.SizeSmall,
			OnClick: a.openSettings,
		})
	})
}

func (a *App) composePublishButton(st *composeState, label string, size iui.ButtonSize, onDone func()) {
	ui.Dynamic(func() {
		c := ui.Current()
		busy := st.publishing.Get()
		text := label
		if busy {
			text = locales.ComposePublishing()
		} else if st.editingID != "" {
			text = locales.Save()
		}
		iui.ButtonPrimary(text, iui.ButtonOptions{
			Size:     size,
			Disabled: busy,
			OnClick:  func() { a.publishCompose(c, st, onDone) },
		})
	})
}

// composeCompactIcon is the 32 DIP icon control for overlay and sheet
// headers, matching the smaller dock chrome.
func composeCompactIcon(label string, icon iui.Icon, onClick func()) ui.Element {
	btn := ui.ButtonBase().Label(label).Tooltip(label).
		TooltipPlacement(ui.Placement{Side: ui.SideBottom, Align: s.Center, Offset: 6}).
		Style(s.Of(
			s.Width(32), s.Height(32), s.NoShrink(true), s.Radius(16),
			s.Align(s.Center), s.Justify(s.Center),
			s.Background(s.Transparent), s.TextColor(iui.BaseContent),
			s.Hover(s.Background(iui.PillBg)),
			s.Pressed(s.Background(iui.Base300)),
			headerMotion,
		))
	if onClick != nil {
		btn.OnClick(onClick)
	}
	btn.Children(func() {
		icon.Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.BaseContent)))
	})
	return btn
}

// openArticleCompose pushes the full-screen article composer.
func (a *App) openArticleCompose() {
	a.pushRoute(pathComposeArticle)
}

// articleComposePage renders the full-screen article editor with zen mode and
// a live Markdown preview.
func (a *App) articleComposePage(wide func() bool) {
	st := a.compose.articleSeed
	a.compose.articleSeed = nil
	if st == nil {
		st = newComposeState(composeArticle)
	}
	ui.OnCleanup(func() { a.clearAttachments(st.attachments) })
	zen := ui.NewSignal(false)
	preview := ui.NewSignal(false)

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		ui.Show(func() bool { return !zen.Get() }, func() {
			a.subPageHeader(locales.ComposeArticleTitle(), iui.GlyphIcon(icons.MaterialArticle), func() {
				headerIcon(locales.ComposePreview(), iui.GlyphIcon(icons.MaterialPreview), func() {
					preview.Set(!preview.Peek())
				})
				headerIcon(locales.ComposeArticleZen(), iui.GlyphIcon(icons.MaterialOpenInFull), func() {
					zen.Set(true)
				})
				a.composePublishButton(st, locales.ComposePublish(), iui.SizeSmall, func() { a.popRoute() })
			})
		})
		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			col := ui.Column().Style(s.Of(
				s.Width(s.Fill), s.MaxWidth(840), s.Height(s.Fill), s.MinHeight(0),
				s.Padding(16, 16, 24, 16), s.Gap(12),
			))
			col.Children(func() {
				if _, ok := a.composeAuthed(); !ok {
					a.composeSignInBanner()
				}
				a.composePublisherBar(st)
				ui.Show(func() bool { return preview.Get() && !wide() }, func() {
					a.articlePreviewPane(st, true)
				})
				ui.Show(func() bool { return !preview.Get() || wide() }, func() {
					row := ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(s.Fill),
						s.MinHeight(0), s.Gap(16), s.Align(s.Stretch),
					))
					row.Children(func() {
						editorPane := ui.Column().Style(s.Of(
							s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(s.Fill), s.MinHeight(0), s.Gap(12),
						))
						editorPane.Children(func() {
							iui.TextField(st.title, iui.FieldOptions{
								Label:       locales.ComposeTitleLabel(),
								Placeholder: locales.ComposeTitlePlaceholder(),
								Size:        iui.FieldSmall,
							})
							iui.TextField(st.description, iui.FieldOptions{
								Label:       locales.ComposeDescriptionLabel(),
								Placeholder: locales.ComposeDescriptionPlaceholder(),
								Size:        iui.FieldSmall,
							})
							ed := iui.RichTextEditor(st.doc, iui.RichTextEditorOptions{
								Label:       locales.ComposeBodyLabel(),
								Placeholder: locales.ComposeArticlePlaceholder(),
								Toolbar:     true,
								MinHeight:   240,
								Labels:      composeRichLabels(),
								Actions:     composeToolbarActions(a, st),
								OnPaste: func(text string) bool {
									return a.attachPasted(ui.Current(), st.attachments, "post", text)
								},
							})
							ed.Style(s.Of(s.Grow(1), s.MinHeight(0)))
							a.composeEmbedPreviews(st)
							a.composeAttachmentStrip(st)
							a.composeFeaturesPanel(st)
							a.composeStickerPanel(st)
						})
						ui.Show(func() bool { return preview.Get() && wide() }, func() {
							previewPane := ui.Column().Style(s.Of(
								s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(s.Fill), s.MinHeight(0),
							))
							previewPane.Children(func() {
								a.articlePreviewPane(st, false)
							})
						})
					})
				})
			})
		})
		ui.Show(func() bool { return zen.Get() }, func() {
			ui.Overlay(func() {
				floating := ui.Row().Style(s.Of(
					s.Position(s.Absolute), s.Right(16), s.Top(iui.TitleBarHeight+12),
					s.ZIndex(1300), s.Padding(4), s.Gap(4), s.Align(s.Center),
					s.Radius(iui.RadiusCapsule), s.Background(iui.Base200.Alpha(0.92)),
					s.Shadow(s.BoxShadow{Y: 8, Blur: 24, Spread: -10, Color: s.RGBA(0, 0, 0, 0.45)}),
					composeSheetMotion,
					s.Enter(s.Opacity(0), s.Y(-8)), s.Exit(s.Opacity(0), s.Y(-8)),
				))
				floating.Children(func() {
					headerIcon(locales.ComposePreview(), iui.GlyphIcon(icons.MaterialPreview), func() {
						preview.Set(!preview.Peek())
					})
					exit := iui.Button(locales.ComposeArticleExitZen(), iui.ButtonOptions{
						Size: iui.SizeXSmall, Kind: iui.KindQuiet,
						OnClick: func() { zen.Set(false) },
					})
					exit.Children(func() {
						iui.GlyphIcon(icons.MaterialCloseFullscreen).Element(16).Style(s.Of(s.Width(16), s.Height(16)))
						ui.Text(locales.ComposeArticleExitZen())
					})
				})
			})
		})
		a.composePublisherDialog(st)
	})
}

func (a *App) articlePreviewPane(st *composeState, card bool) {
	host := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0),
		s.Radius(iui.RadiusCard), s.Background(iui.CardBg), s.Overflow(s.Clip),
	))
	if card {
		host.Style(s.Of(s.Grow(1), s.MinHeight(0)))
	} else {
		host.Style(s.Of(s.Height(s.Fill)))
	}
	host.Children(func() {
		sv := iui.ScrollView(iui.ScrollOptions{Extent: 24, Color: iui.CardBg}, func() {
			ui.Dynamic(func() {
				col := ui.Column().Style(s.Of(
					s.Width(s.Fill), s.Padding(20), s.Gap(12),
				))
				col.Children(func() {
					if title := strings.TrimSpace(st.title.Get()); title != "" {
						ui.Text(title).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(22), s.FontWeight(s.Bold),
							s.LineHeight(1.3), s.TextColor(iui.BaseContent),
						))
					}
					if desc := strings.TrimSpace(st.description.Get()); desc != "" {
						ui.Text(desc).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(14), s.LineHeight(1.55),
							s.TextColor(iui.Dim),
						))
					}
					md := strings.TrimSpace(st.doc.Text().Markdown())
					if md == "" {
						iui.EmptyState(iui.EmptyStateOptions{
							Icon:  iui.GlyphIcon(icons.MaterialPreview),
							Title: locales.ComposePreviewEmpty(),
						})
						return
					}
					a.markdownContent(md)
				})
			})
		})
		sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
	})
}

// composeMenuView is the chooser the FAB opens: post, link post, Moments
// overlay, or full-screen article.
func (a *App) composeMenuView(c *ui.Context) {
	ui.DialogBase(a.compose.menu, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Of(
			s.Justify(s.End), s.Align(s.Center),
			s.Background(s.RGBA(0, 0, 0, 0.45)), s.Padding(16),
		))
		panel.Style(s.Of(
			s.Width(s.Fill), s.MaxWidth(440), s.Background(iui.Base200),
			s.TextColor(iui.BaseContent), s.Font(iui.FontSans),
			sheetStyle(iui.RadiusSheet),
			s.Shadow(s.BoxShadow{Y: 24, Blur: 60, Spread: -24, Color: s.RGBA(0, 0, 0, 0.60)}),
			composeSheetMotion,
			s.Enter(s.Opacity(0), s.Y(24)), s.Exit(s.Opacity(0), s.Y(16)),
		)).Label(locales.ComposeMenuTitle())
		panel.Children(func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(12), s.Gap(4))).Children(func() {
				ui.Text(locales.ComposeMenuTitle()).Style(s.Of(
					s.FontSize(12), s.FontWeight(s.Semibold), s.LetterSpacing(0.10),
					s.TextColor(iui.Faint), s.Padding(4, 10),
				))
				option := func(title, desc string, icon iui.Icon, onClick func()) {
					row := ui.ButtonBase().Label(title).Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(10, 12), s.Gap(12),
						s.Align(s.Center), s.Justify(s.Start), s.Radius(iui.RadiusControl),
						s.Background(s.Transparent), s.TextColor(iui.BaseContent),
						s.Hover(s.Background(iui.PillBg)),
						s.Pressed(s.Background(iui.Base300)),
						appMotion,
					))
					row.OnClick(func() {
						a.compose.menu.Set(false)
						onClick()
					})
					row.Children(func() {
						tile := ui.Box().Style(s.Of(
							s.Width(36), s.Height(36), s.NoShrink(true), s.Radius(12),
							s.Background(iui.PrimarySoft), s.TextColor(iui.Primary),
							s.Align(s.Center), s.Justify(s.Center),
						))
						tile.Children(func() {
							icon.Element(18).Style(s.Of(s.Width(18), s.Height(18)))
						})
						copy := ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2)))
						copy.Children(func() {
							ui.Text(title).Style(s.Of(
								s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent),
							))
							ui.Text(desc).Style(s.Of(
								s.FontSize(12), s.LineHeight(1.4), s.TextColor(iui.Dim),
							))
						})
					})
				}
				option(locales.ComposeOptionPost(), locales.ComposeOptionPostDesc(), iui.GlyphIcon(icons.MaterialEdit), a.openMomentCompose)
				option(locales.ComposeOptionLink(), locales.ComposeOptionLinkDesc(), iui.GlyphIcon(icons.MaterialLink), a.openLinkCompose)
				option(locales.ComposeOptionArticle(), locales.ComposeOptionArticleDesc(), iui.GlyphIcon(icons.MaterialArticle), a.openArticleCompose)
			})
		})
	})
}

// sheetStyle returns the rounded sheet surface used by the overlays.
func sheetStyle(radius float32) s.Attr {
	return s.Of(s.Radius(radius), s.Overflow(s.Clip))
}

// composePostPage renders the narrow screen's full-page Moments composer, the
// counterpart of Solian's PostComposeRoute pushed by PostComposeScreen.show.
func (a *App) composePostPage(wide func() bool) {
	st := a.compose.momentState
	if st == nil {
		st = newComposeState(composeMoment)
		a.compose.momentState = st
	}
	ui.OnCleanup(func() { a.clearAttachments(st.attachments) })
	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(locales.ComposeMomentTitle(), iui.GlyphIcon(icons.MaterialNotes), func() {
			a.composePublishButton(st, locales.ComposePublish(), iui.SizeSmall, func() {
				a.popRoute()
			})
		})
		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			col := ui.Column().Style(s.Of(
				s.Width(s.Fill), s.MaxWidth(720), s.Height(s.Fill), s.MinHeight(0),
				s.Padding(12, 16, 24, 16), s.Gap(12),
			))
			col.Children(func() {
				composeTargetBanner(st)
				a.composePublisherBar(st)
				iui.TextField(st.title, iui.FieldOptions{
					Label:       locales.ComposeTitleLabel(),
					Placeholder: locales.ComposeTitlePlaceholder(),
					Size:        iui.FieldSmall,
				})
				ed := iui.RichTextEditor(st.doc, iui.RichTextEditorOptions{
					Label:       locales.ComposeBodyLabel(),
					Placeholder: locales.ComposeMomentPlaceholder(),
					Toolbar:     true,
					MinHeight:   160,
					Labels:      composeRichLabels(),
					Actions:     composeToolbarActions(a, st),
					OnPaste: func(text string) bool {
						return a.attachPasted(ui.Current(), st.attachments, "post", text)
					},
				})
				ed.Style(s.Of(s.Grow(1), s.MinHeight(0)))
				a.composeEmbedPreviews(st)
				a.composeAttachmentStrip(st)
				a.composeFeaturesPanel(st)
				a.composeStickerPanel(st)
			})
		})
		a.composePublisherDialog(st)
	})
}

// openMomentCompose opens the floating Moments composer overlay on wide
// screens and pushes the full-page composer on narrow screens, as Solian's
// PostComposeScreen.show does.
func (a *App) openMomentCompose() {
	a.openMomentComposeWithTarget(nil)
}

func (a *App) openMomentComposeWithTarget(target *composeTarget) {
	if a.compose.momentState != nil {
		a.clearAttachments(a.compose.momentState.attachments)
	}
	st := newComposeState(composeMoment)
	st.target = target
	a.compose.momentState = st
	a.compose.momentMin.Set(false)
	a.compose.momentExpanded.Set(false)
	if c := ui.Current(); c != nil && c.Size().Get().Width < wideBreakpoint {
		a.pushRoute(pathComposePost)
		return
	}
	a.compose.momentOpen.Set(true)
}

func (a *App) openReplyCompose(p network.Post) {
	cp := p
	a.openMomentComposeWithTarget(&composeTarget{kind: composeTargetReply, post: cp})
}

func (a *App) openForwardCompose(p network.Post) {
	cp := p
	a.openMomentComposeWithTarget(&composeTarget{kind: composeTargetForward, post: cp})
}

func (a *App) openChainCompose(p network.Post) {
	cp := p
	a.openMomentComposeWithTarget(&composeTarget{kind: composeTargetChain, post: cp})
}

func composeTargetHeading(target *composeTarget) (iui.Icon, string) {
	if target == nil {
		return iui.Icon{}, ""
	}
	name := target.post.Publisher.DisplayName()
	switch target.kind {
	case composeTargetForward:
		return iui.GlyphIcon(icons.MaterialForward), locales.PostForwardingTo() + " " + name
	case composeTargetChain:
		return iui.GlyphIcon(icons.MaterialLink), locales.PostChainingTo() + " " + name
	default:
		return iui.GlyphIcon(icons.MaterialReply), locales.PostReplyingTo() + " " + name
	}
}

// composeTargetBanner shows which post the draft replies to, forwards or
// chains onto, matching Solian's composer target chip.
func composeTargetBanner(st *composeState) {
	if st == nil || st.target == nil {
		return
	}
	icon, label := composeTargetHeading(st.target)
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Width(s.Fill), s.Gap(8),
		s.Padding(8, 12), s.Radius(iui.RadiusControl), s.Background(iui.PrimarySoft),
	)).Children(func() {
		icon.Element(16).Style(s.Of(s.Width(16), s.Height(16), s.NoShrink(true), s.TextColor(iui.Primary)))
		ui.Text(label).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold),
			s.TextColor(iui.Primary), s.SingleLine(true), s.Grow(1), s.MinWidth(0),
		))
	})
}

// momentOverlay is the floating quick composer for Moments: anchored bottom
// right, minimizable and expandable, above the page.
func (a *App) momentOverlay() {
	c := ui.Current()
	ui.Show(func() bool { return a.compose.momentOpen.Get() }, func() {
		st := a.compose.momentState
		if st == nil {
			return
		}
		a.composePublisherDialog(st)
		ui.Overlay(func() {
			margin := func() float32 {
				if c.Size().Get().Width >= wideBreakpoint {
					return 24
				}
				return 16
			}
			availW := func() float32 {
				return max(c.Size().Get().Width-2*margin(), 260)
			}
			availH := func() float32 {
				size := c.Size().Get()
				safe := c.SafeArea().Get()
				return max(size.Height-safe.Top-safe.Bottom-2*margin(), 200)
			}
			dock := ui.Column().Style(s.Of(
				s.Position(s.Absolute),
				s.Right(func() float32 { return margin() }),
				s.Bottom(func() float32 { return margin() + c.SafeArea().Get().Bottom }),
				s.ZIndex(1200),
				s.Width(func() float32 {
					desired := float32(520)
					if a.compose.momentExpanded.Get() {
						desired = 700
					}
					return min(desired, availW())
				}),
				s.Height(func() float32 {
					desired := float32(560)
					if a.compose.momentMin.Get() {
						desired = 52
					} else if a.compose.momentExpanded.Get() {
						desired = 720
					}
					return min(desired, availH())
				}),
				s.Radius(iui.RadiusSheet), s.Background(iui.Base200), s.Overflow(s.Clip),
				s.Shadow(s.BoxShadow{Y: 22, Blur: 56, Spread: -20, Color: s.RGBA(0, 0, 0, 0.55)}),
				composeDockMotion,
				s.Enter(s.Opacity(0), s.Y(18), s.Scale(0.97)),
				s.Exit(s.Opacity(0), s.Y(14), s.Scale(0.98)),
			))
			dock.Children(func() {
				head := ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(52), s.NoShrink(true),
					s.Padding(0, 10, 0, 16), s.Gap(8), s.Align(s.Center),
					s.Background(iui.Base200),
				))
				head.Children(func() {
					iui.GlyphIcon(icons.MaterialNotes).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Primary), s.NoShrink(true)))
					ui.Text(locales.ComposeMomentTitle()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
						s.TextColor(iui.BaseContent), s.Grow(1), s.MinWidth(0), s.SingleLine(true),
					))
					composeCompactIcon(locales.ComposeMinimize(), iui.GlyphIcon(icons.MaterialMinimize), func() {
						a.compose.momentMin.Set(!a.compose.momentMin.Peek())
					})
					expand := ui.ButtonBase().Label(locales.ComposeExpand()).Tooltip(locales.ComposeExpand()).
						TooltipPlacement(ui.Placement{Side: ui.SideBottom, Align: s.Center, Offset: 6}).
						Style(s.Of(
							s.Width(32), s.Height(32), s.NoShrink(true), s.Radius(16),
							s.Align(s.Center), s.Justify(s.Center),
							s.Background(s.Transparent), s.TextColor(iui.BaseContent),
							s.Hover(s.Background(iui.PillBg)),
							s.Pressed(s.Background(iui.Base300)),
							headerMotion,
						))
					expand.OnClick(func() {
						a.compose.momentExpanded.Set(!a.compose.momentExpanded.Peek())
						a.compose.momentMin.Set(false)
					})
					expand.Children(func() {
						ui.Dynamic(func() {
							icon := iui.GlyphIcon(icons.MaterialOpenInFull)
							if a.compose.momentExpanded.Get() {
								icon = iui.GlyphIcon(icons.MaterialCloseFullscreen)
							}
							icon.Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.BaseContent)))
						})
					})
					a.composePublishButton(st, locales.ComposePublish(), iui.SizeXSmall, func() {
						a.compose.momentOpen.Set(false)
					})
					composeCompactIcon(locales.Close(), iui.GlyphIcon(icons.MaterialClose), func() {
						a.compose.momentOpen.Set(false)
					})
				})
				ui.Show(func() bool { return !a.compose.momentMin.Get() }, func() {
					body := ui.Column().Style(s.Of(
						s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(16), s.Gap(12),
					))
					body.Children(func() {
						composeTargetBanner(st)
						a.composePublisherBar(st)
						iui.TextField(st.title, iui.FieldOptions{
							Label:       locales.ComposeTitleLabel(),
							Placeholder: locales.ComposeTitlePlaceholder(),
							Size:        iui.FieldSmall,
						})
						ed := iui.RichTextEditor(st.doc, iui.RichTextEditorOptions{
							Label:       locales.ComposeBodyLabel(),
							Placeholder: locales.ComposeMomentPlaceholder(),
							Toolbar:     true,
							MinHeight:   160,
							Labels:      composeRichLabels(),
							Actions:     composeToolbarActions(a, st),
							OnPaste: func(text string) bool {
								return a.attachPasted(ui.Current(), st.attachments, "post", text)
							},
						})
						ed.Style(s.Of(s.Grow(1), s.MinHeight(0)))
						a.composeEmbedPreviews(st)
						a.composeAttachmentStrip(st)
						a.composeFeaturesPanel(st)
						a.composeStickerPanel(st)
					})
				})
			})
		})
	})
}

// openLinkCompose opens the Link post sheet.
func (a *App) openLinkCompose() {
	a.compose.linkState = newComposeState(composeLink)
	a.compose.linkOpen.Set(true)
}

// linkComposeView is the Link post composer: a URL, title and description
// published as a Blog post (type 2).
func (a *App) linkComposeView() {
	ui.DialogBase(a.compose.linkOpen, func(backdrop, panel ui.Element) {
		st := a.compose.linkState
		if st == nil {
			return
		}
		backdrop.Style(s.Of(
			s.Align(s.Center), s.Justify(s.Center),
			s.Background(s.RGBA(0, 0, 0, 0.55)), s.Padding(20),
		))
		panel.Style(s.Of(
			s.Width(s.Fill), s.MaxWidth(520), s.Background(iui.Base200),
			s.TextColor(iui.BaseContent), s.Font(iui.FontSans),
			sheetStyle(iui.RadiusSheet),
			s.Shadow(s.BoxShadow{Y: 30, Blur: 80, Spread: -40, Color: s.RGBA(0, 0, 0, 0.70)}),
			composeSheetMotion,
			s.Enter(s.Opacity(0), s.Y(12), s.Scale(0.97)),
			s.Exit(s.Opacity(0), s.Y(8), s.Scale(0.98)),
		)).Label(locales.ComposeLinkTitle())
		panel.Children(func() {
			head := ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(14, 18), s.Gap(10),
				s.Align(s.Center),
			))
			head.Children(func() {
				iui.GlyphIcon(icons.MaterialLink).Element(19).Style(s.Of(s.Width(19), s.Height(19), s.TextColor(iui.Primary), s.NoShrink(true)))
				ui.Text(locales.ComposeLinkTitle()).Style(s.Of(
					s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent), s.Grow(1),
				))
				composeCompactIcon(locales.Close(), iui.GlyphIcon(icons.MaterialClose), func() { a.compose.linkOpen.Set(false) })
			})
			body := ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Padding(16, 20), s.Gap(12),
			))
			body.Children(func() {
				ui.Text(locales.ComposeLinkHint()).Style(iui.VoiceStyle, s.FontSize(12.5))
				a.composePublisherBar(st)
				linkField := iui.TextField(st.linkURL, iui.FieldOptions{
					Label:       locales.ComposeLinkURL(),
					Placeholder: "https://",
					Size:        iui.FieldSmall,
				})
				linkField.Input.OnSubmit(func() { a.publishCompose(ui.Current(), st, func() { a.compose.linkOpen.Set(false) }) })
				iui.TextField(st.title, iui.FieldOptions{
					Label:       locales.ComposeTitleLabel(),
					Placeholder: locales.ComposeTitlePlaceholder(),
					Size:        iui.FieldSmall,
				})
				iui.TextField(st.description, iui.FieldOptions{
					Label:       locales.ComposeDescriptionLabel(),
					Placeholder: locales.ComposeDescriptionPlaceholder(),
					Size:        iui.FieldSmall,
				})
			})
			foot := ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(12, 18),
				s.Gap(8), s.Align(s.Center), s.Justify(s.End),
				s.Background(iui.Base200.Alpha(0.50)),
			))
			foot.Children(func() {
				iui.Button(locales.Cancel(), iui.ButtonOptions{
					Kind: iui.KindQuiet, Size: iui.SizeXSmall,
					OnClick: func() { a.compose.linkOpen.Set(false) },
				})
				a.composePublishButton(st, locales.ComposePublish(), iui.SizeXSmall, func() {
					a.compose.linkOpen.Set(false)
				})
			})
		})
	})
	if st := a.compose.linkState; st != nil {
		a.composePublisherDialog(st)
	}
}
