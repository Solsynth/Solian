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

// Route kind for the publisher post management page. pages.go dispatches it
// to publisherPostsPage.

// PublisherPostDeleteSource removes one post owned by a managed publisher.
type PublisherPostDeleteSource interface {
	DeletePost(ctx context.Context, id string) error
}

// openPublisherPosts pushes the publisher's post management list.
func (a *App) openPublisherPosts(publisher string) {
	a.pushRoute(publisherPostsPath(publisher))
}

func publisherPostTitle(p network.Post) string {
	if title := strings.TrimSpace(p.Title); title != "" {
		return title
	}
	if content := strings.TrimSpace(p.Content); content != "" {
		runes := []rune(content)
		if len(runes) > 80 {
			runes = runes[:80]
		}
		return string(runes)
	}
	return locales.Untitled()
}

// publisherPostsPage lists a publisher's posts with edit and delete actions.
func (a *App) publisherPostsPage(publisher string, wide func() bool) {
	c := ui.Current()
	publisher = strings.TrimPrefix(strings.TrimSpace(publisher), "@")
	authed := strings.TrimSpace(a.session.token) != "" || (a.session.source != nil && isStubSource(a.session.source))
	canFetch := a.session.source != nil && authed
	editSrc, hasEdit := a.session.source.(EditPostSource)
	delSrc, hasDelete := a.session.source.(PublisherPostDeleteSource)

	posts := ui.NewSignalFunc[[]network.Post](nil, nil)
	loading := ui.NewSignal(canFetch)
	loadingMore := ui.NewSignal(false)
	more := ui.NewSignal(false)
	errMsg := ui.NewSignal("")
	offset := ui.NewSignal(0)
	busy := ui.NewSignal(false)

	deleteOpen := ui.NewSignal(false)
	deleteTarget := ui.NewSignalFunc[*network.Post](nil, nil)

	editOpen := ui.NewSignal(false)
	editTarget := ui.NewSignalFunc[*network.Post](nil, nil)
	editTitle := ui.NewSignal("")
	editDesc := ui.NewSignal("")
	editContent := ui.NewSignal("")
	editSaving := ui.NewSignal(false)

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	var load func(off int, appendMode bool)
	load = func(off int, appendMode bool) {
		if !canFetch {
			loading.Set(false)
			return
		}
		if appendMode {
			if loadingMore.Peek() || !more.Peek() {
				return
			}
			loadingMore.Set(true)
		} else {
			loading.Set(true)
			errMsg.Set("")
		}
		go func() {
			page, err := a.session.source.ListPosts(ctx, network.Query{
				Publisher: publisher, Order: network.OrderLatest, Offset: off, Take: pageSize,
			})
			c.Post(func() {
				loading.Set(false)
				loadingMore.Set(false)
				if err != nil {
					if appendMode {
						showSnackbar(c, err.Error())
					} else {
						errMsg.Set(err.Error())
					}
					return
				}
				errMsg.Set("")
				if appendMode {
					posts.Set(append(append([]network.Post(nil), posts.Peek()...), page.Posts...))
					offset.Set(off + len(page.Posts))
					more.Set(pageHasMore(page, off, pageSize))
					return
				}
				posts.Set(page.Posts)
				offset.Set(len(page.Posts))
				more.Set(pageHasMore(page, 0, pageSize))
			})
		}()
	}
	if canFetch {
		load(0, false)
	}

	openEditor := func(p network.Post) {
		if !hasEdit {
			return
		}
		cp := p
		editTarget.Set(&cp)
		editTitle.Set(p.Title)
		editDesc.Set(p.Description)
		editContent.Set(p.Content)
		editSaving.Set(false)
		editOpen.Set(true)
	}

	saveEdit := func() {
		if editSaving.Peek() || !hasEdit {
			return
		}
		target := editTarget.Peek()
		if target == nil {
			editOpen.Set(false)
			return
		}
		content := strings.TrimSpace(editContent.Peek())
		if target.Type != 2 && content == "" {
			showSnackbar(c, locales.PublisherPostContentRequired())
			return
		}
		editSaving.Set(true)
		id := target.ID
		req := network.CreatePostRequest{
			Title:       strings.TrimSpace(editTitle.Peek()),
			Description: strings.TrimSpace(editDesc.Peek()),
			Content:     content,
			Type:        target.Type,
		}
		go func() {
			_, err := editSrc.UpdatePost(ctx, id, req)
			c.Post(func() {
				editSaving.Set(false)
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				editOpen.Set(false)
				showSnackbar(c, locales.PublisherPostUpdated())
				load(0, false)
			})
		}()
	}

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(locales.PublisherPosts(), iui.GlyphIcon(icons.MaterialDescription), func() {
			if !canFetch {
				return
			}
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6))).Children(func() {
				headerIcon(locales.Refresh(), iui.GlyphIcon(icons.MaterialRefresh), func() { load(0, false) })
				if publisher != "" {
					iui.Button(locales.Collections(), iui.ButtonOptions{
						Kind:    iui.KindQuiet,
						Size:    iui.SizeSmall,
						OnClick: func() { a.openPostCollections(publisher) },
					})
				}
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
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(4, 0, 28, 28), s.Gap(12))).Children(func() {
						ui.Dynamic(func() {
							switch {
							case loading.Get():
								iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 4})
							case errMsg.Get() != "":
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialWarning),
									Title: locales.FailedLoad(),
									Body:  errMsg.Get(),
									Action: func() {
										iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
											Size:    iui.SizeSmall,
											OnClick: func() { load(0, false) },
										})
									},
								})
							case len(posts.Get()) == 0:
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialDescription),
									Title: locales.PublisherPostsEmpty(),
								})
							default:
								for _, item := range posts.Get() {
									p := item
									title := publisherPostTitle(p)
									row := ui.Column().Style(s.Of(
										s.Width(s.Fill), s.Padding(12, 14),
										s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
										s.Hover(s.Background(iui.CardBgHover)), cardMotion,
									))
									row.Children(func() {
										ui.Row().Style(s.Of(
											s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
										)).Children(func() {
											body := ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(4))).Label(title)
											body.OnClick(func() { a.openPublisherPostDetail(publisher, p.ID) })
											body.Children(func() {
												ui.Text(title).Style(s.Of(
													s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
													s.TextColor(iui.BaseContent), s.SingleLine(true),
												))
												if desc := strings.TrimSpace(p.Description); desc != "" {
													ui.Text(desc).Style(s.Of(
														s.Font(iui.FontSans), s.FontSize(12.5), s.LineHeight(1.4),
														s.TextColor(iui.Dim), s.MaxLines(2),
													))
												}
												ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.Gap(6))).Children(func() {
													surveyStatusPill(iui.GlyphIcon(icons.MaterialSchedule), absoluteTime(c.Locale(), p.When()), iui.Base300, iui.Dim)
													if p.RepliesCount+p.BoostCount+p.Upvotes > 0 {
														surveyStatusPill(iui.GlyphIcon(icons.MaterialLocalFireDepartment), locales.PublisherPostsEngagement(), iui.Base300, iui.Dim)
													}
												})
											})
											moreBtn := ui.ButtonBase().Label(locales.MoreActions()).Tooltip(locales.MoreActions()).Style(s.Of(
												s.Width(34), s.Height(34), s.NoShrink(true), s.Radius(17),
												s.Align(s.Center), s.Justify(s.Center),
												s.Background(s.Transparent), s.Hover(s.Background(iui.PillBg)),
												iui.ButtonMotion,
											))
											moreBtn.Menu(func(m *ui.Menu) {
												m.Item(locales.PostDetails()).OnClick(func() { a.openPublisherPostDetail(publisher, p.ID) })
												if hasEdit {
													m.Item(locales.Edit()).OnClick(func() { openEditor(p) })
												}
												if hasDelete {
													m.Separator()
													m.Item(locales.Delete()).Danger().OnClick(func() {
														cp := p
														deleteTarget.Set(&cp)
														deleteOpen.Set(true)
													})
												}
											})
											moreBtn.Children(func() {
												iui.GlyphIcon(icons.MaterialMoreVert).Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.Dim)))
											})
										})
									})
								}
								if more.Get() {
									ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Justify(s.Center), s.Padding(6, 0))).Children(func() {
										iui.Button(locales.LoadMore(), iui.ButtonOptions{
											Size:     iui.SizeSmall,
											Disabled: loadingMore.Get(),
											OnClick:  func() { load(offset.Peek(), true) },
										})
									})
								}
							}
						})
					})
				})
			})
		})
	})

	// Edit dialog.
	ui.Dynamic(func() {
		iui.Dialog(editOpen, iui.DialogOptions{
			Title:      locales.PublisherPostEdit(),
			CloseLabel: locales.Close(),
			MaxWidth:   560,
			Trailing: func() {
				ui.Dynamic(func() {
					iui.ButtonPrimary(locales.Save(), iui.ButtonOptions{
						Size:     iui.SizeSmall,
						Disabled: editSaving.Get(),
						OnClick:  saveEdit,
					})
				})
			},
		}, func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(16, 18, 22, 18), s.Gap(12))).Children(func() {
				iui.TextField(editTitle, iui.FieldOptions{Label: locales.ComposeTitleLabel()})
				iui.TextField(editDesc, iui.FieldOptions{Label: locales.ComposeDescriptionLabel()})
				iui.TextArea(editContent, iui.FieldOptions{Label: locales.ComposeBodyLabel()})
			})
		})
	})

	// Delete confirmation.
	ui.Dynamic(func() {
		iui.ConfirmAction(deleteOpen, iui.ConfirmOptions{
			Title:       locales.PublisherPostDelete(),
			Body:        locales.PublisherPostDeleteConfirm(),
			Action:      locales.Delete(),
			CancelLabel: locales.Cancel(),
			Tone:        iui.ToneDanger,
			Busy:        busy.Get(),
			OnConfirm: func() {
				target := deleteTarget.Peek()
				if target == nil || busy.Peek() || !hasDelete {
					deleteOpen.Set(false)
					return
				}
				id := target.ID
				busy.Set(true)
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
						load(0, false)
					})
				}()
			},
			OnCancel: func() { deleteOpen.Set(false) },
		})
	})
}
