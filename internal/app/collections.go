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

// Route kind for the publisher collections page. pages.go dispatches it to
// postCollectionsPage.

// CollectionSource optionally supplies publisher post collections and their
// posts for the signed-in account.
type CollectionSource interface {
	ListPublisherCollections(ctx context.Context, publisher string) ([]network.PostCollection, error)
	GetPublisherCollection(ctx context.Context, publisher, slug string) (network.PostCollection, error)
	CreatePublisherCollection(ctx context.Context, publisher string, in network.CollectionInput) (network.PostCollection, error)
	UpdatePublisherCollection(ctx context.Context, publisher, slug string, upd network.CollectionUpdate) (network.PostCollection, error)
	DeletePublisherCollection(ctx context.Context, publisher, slug string) error
	ListCollectionPosts(ctx context.Context, publisher, slug string, offset, take int) (network.Page, error)
	AddPostToCollection(ctx context.Context, publisher, slug, postID string) error
	RemovePostFromCollection(ctx context.Context, publisher, slug, postID string) error
	BatchAddPostsToCollection(ctx context.Context, publisher, slug string, postIDs []string) error
	BatchRemovePostsFromCollection(ctx context.Context, publisher, slug string, postIDs []string) error
}

// managedPublisherLister is the publisher picker source used when the
// collections page opens without a publisher.
type managedPublisherLister interface {
	ListManagedPublishers(ctx context.Context) ([]network.Publisher, error)
}

// Compile-time proof that the production client satisfies the collection source.
var _ CollectionSource = (*network.Client)(nil)

// openPostCollections pushes the collections page for a publisher.
func (a *App) openPostCollections(publisher string) {
	a.pushRoute(postCollectionsPath(publisher))
}

// postCollectionsPage renders a publisher's post collections: the list with
// create and delete, and each collection's detail with edit, post add/remove,
// and paging.
func (a *App) postCollectionsPage(publisher string, wide func() bool) {
	c := ui.Current()
	publisher = strings.TrimPrefix(strings.TrimSpace(publisher), "@")
	src, hasSource := a.session.source.(CollectionSource)
	authed := strings.TrimSpace(a.session.token) != "" || (hasSource && a.session.source != nil && isStubSource(a.session.source))
	canFetch := hasSource && authed

	publisherSig := ui.NewSignal(publisher)
	managed := ui.NewSignalFunc[[]network.Publisher](nil, nil)
	collections := ui.NewSignalFunc[[]network.PostCollection](nil, nil)
	loading := ui.NewSignal(canFetch)
	errMsg := ui.NewSignal("")
	selected := ui.NewSignalFunc[*network.PostCollection](nil, nil)

	editorOpen := ui.NewSignal(false)
	editTarget := ui.NewSignalFunc[*network.PostCollection](nil, nil)
	slugDraft := ui.NewSignal("")
	nameDraft := ui.NewSignal("")
	descDraft := ui.NewSignal("")
	saving := ui.NewSignal(false)

	deleteOpen := ui.NewSignal(false)
	deleteTarget := ui.NewSignalFunc[*network.PostCollection](nil, nil)
	deleting := ui.NewSignal(false)

	posts := ui.NewSignalFunc[[]network.Post](nil, nil)
	postsLoading := ui.NewSignal(false)
	postsLoaded := ui.NewSignal(false)
	postsMore := ui.NewSignal(false)
	postsLoadingMore := ui.NewSignal(false)
	postsOffset := ui.NewSignal(0)
	postsErr := ui.NewSignal("")
	addPostID := ui.NewSignal("")
	addingPost := ui.NewSignal(false)
	removingPost := ui.NewSignal("")

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	var loadCollections func()
	loadCollections = func() {
		if !canFetch {
			loading.Set(false)
			return
		}
		pub := strings.TrimSpace(publisherSig.Peek())
		if pub == "" {
			if lister, ok := a.session.source.(managedPublisherLister); ok {
				loading.Set(true)
				errMsg.Set("")
				go func() {
					pubs, err := lister.ListManagedPublishers(ctx)
					c.Post(func() {
						if err != nil {
							loading.Set(false)
							errMsg.Set(err.Error())
							return
						}
						managed.Set(pubs)
						if len(pubs) > 0 {
							publisherSig.Set(pubs[0].Name)
							loadCollections()
							return
						}
						loading.Set(false)
						collections.Set(nil)
					})
				}()
				return
			}
			loading.Set(false)
			collections.Set(nil)
			return
		}
		loading.Set(true)
		errMsg.Set("")
		go func(name string) {
			list, err := src.ListPublisherCollections(ctx, name)
			c.Post(func() {
				loading.Set(false)
				if err != nil {
					errMsg.Set(err.Error())
					return
				}
				collections.Set(list)
			})
		}(pub)
	}
	if canFetch {
		loadCollections()
	}

	var loadPosts func(slug string, off int, appendMode bool)
	loadPosts = func(slug string, off int, appendMode bool) {
		if !canFetch {
			return
		}
		if appendMode {
			if postsLoadingMore.Peek() || !postsMore.Peek() {
				return
			}
			postsLoadingMore.Set(true)
		} else {
			postsLoading.Set(true)
			postsErr.Set("")
		}
		pub := strings.TrimSpace(publisherSig.Peek())
		go func() {
			page, err := src.ListCollectionPosts(ctx, pub, slug, off, pageSize)
			c.Post(func() {
				postsLoading.Set(false)
				postsLoaded.Set(true)
				postsLoadingMore.Set(false)
				if err != nil {
					if !appendMode {
						postsErr.Set(err.Error())
					}
					return
				}
				postsErr.Set("")
				if appendMode {
					posts.Set(append(append([]network.Post(nil), posts.Peek()...), page.Posts...))
					postsOffset.Set(off + len(page.Posts))
					postsMore.Set(pageHasMore(page, off, pageSize))
					return
				}
				posts.Set(page.Posts)
				postsOffset.Set(len(page.Posts))
				postsMore.Set(pageHasMore(page, off, pageSize))
			})
		}()
	}

	openDetail := func(coll network.PostCollection) {
		cp := coll
		selected.Set(&cp)
		posts.Set(nil)
		postsLoaded.Set(false)
		postsMore.Set(false)
		postsOffset.Set(0)
		postsErr.Set("")
		addPostID.Set("")
		loadPosts(cp.Slug, 0, false)
	}
	backToList := func() {
		selected.Set(nil)
		posts.Set(nil)
		postsLoaded.Set(false)
		loadCollections()
	}

	openEditor := func(existing *network.PostCollection) {
		if !canFetch {
			return
		}
		if existing != nil {
			cp := *existing
			editTarget.Set(&cp)
			slugDraft.Set(cp.Slug)
			nameDraft.Set(cp.Name)
			descDraft.Set(cp.Description)
		} else {
			editTarget.Set(nil)
			slugDraft.Set("")
			nameDraft.Set("")
			descDraft.Set("")
		}
		saving.Set(false)
		editorOpen.Set(true)
	}

	saveCollection := func() {
		if saving.Peek() {
			return
		}
		pub := strings.TrimSpace(publisherSig.Peek())
		if pub == "" {
			showSnackbar(c, locales.CollectionPublisherRequired())
			return
		}
		existing := editTarget.Peek()
		name := strings.TrimSpace(nameDraft.Peek())
		desc := strings.TrimSpace(descDraft.Peek())
		slugVal := strings.ToLower(strings.TrimSpace(slugDraft.Peek()))
		if existing == nil && slugVal == "" {
			showSnackbar(c, locales.CollectionSlugRequired())
			return
		}
		saving.Set(true)
		if existing == nil {
			go func() {
				created, err := src.CreatePublisherCollection(ctx, pub, network.CollectionInput{
					Slug: slugVal, Name: name, Description: desc,
				})
				c.Post(func() {
					saving.Set(false)
					if err != nil {
						showSnackbar(c, err.Error())
						return
					}
					editorOpen.Set(false)
					showSnackbar(c, locales.CollectionCreated())
					list := append(append([]network.PostCollection(nil), collections.Peek()...), created)
					collections.Set(list)
				})
			}()
			return
		}
		existingSlug := existing.Slug
		go func() {
			updated, err := src.UpdatePublisherCollection(ctx, pub, existingSlug, network.CollectionUpdate{
				Name: name, Description: desc,
			})
			c.Post(func() {
				saving.Set(false)
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				editorOpen.Set(false)
				showSnackbar(c, locales.CollectionUpdated())
				if cur := selected.Peek(); cur != nil && cur.Slug == existingSlug {
					cp := updated
					selected.Set(&cp)
				}
				list := collections.Peek()
				next := make([]network.PostCollection, 0, len(list))
				for _, item := range list {
					if item.Slug == existingSlug {
						next = append(next, updated)
						continue
					}
					next = append(next, item)
				}
				collections.Set(next)
			})
		}()
	}

	addPost := func() {
		if addingPost.Peek() {
			return
		}
		coll := selected.Peek()
		if coll == nil {
			return
		}
		pub := strings.TrimSpace(publisherSig.Peek())
		postID := strings.TrimSpace(addPostID.Peek())
		if postID == "" {
			showSnackbar(c, locales.CollectionPostIDRequired())
			return
		}
		slug := coll.Slug
		addingPost.Set(true)
		go func() {
			err := src.AddPostToCollection(ctx, pub, slug, postID)
			c.Post(func() {
				addingPost.Set(false)
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				addPostID.Set("")
				showSnackbar(c, locales.CollectionPostAdded())
				loadPosts(slug, 0, false)
			})
		}()
	}

	removePost := func(postID string) {
		if removingPost.Peek() != "" {
			return
		}
		coll := selected.Peek()
		if coll == nil {
			return
		}
		pub := strings.TrimSpace(publisherSig.Peek())
		slug := coll.Slug
		removingPost.Set(postID)
		go func() {
			err := src.RemovePostFromCollection(ctx, pub, slug, postID)
			c.Post(func() {
				removingPost.Set("")
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				showSnackbar(c, locales.CollectionPostRemoved())
				loadPosts(slug, 0, false)
			})
		}()
	}

	headerTitle := func() string {
		if cur := selected.Peek(); cur != nil {
			return cur.DisplayName()
		}
		return locales.Collections()
	}

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(headerTitle(), iui.GlyphIcon(icons.MaterialFolder), func() {
			if !canFetch {
				return
			}
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6))).Children(func() {
				ui.Dynamic(func() {
					if cur := selected.Get(); cur != nil {
						headerIcon(locales.Edit(), iui.GlyphIcon(icons.MaterialEdit), func() { openEditor(cur) })
						headerIcon(locales.Delete(), iui.GlyphIcon(icons.MaterialDelete), func() {
							cp := *cur
							deleteTarget.Set(&cp)
							deleteOpen.Set(true)
						})
						return
					}
					headerIcon(locales.Refresh(), iui.GlyphIcon(icons.MaterialRefresh), loadCollections)
					if strings.TrimSpace(publisherSig.Get()) != "" {
						iui.ButtonPrimary(locales.CollectionNew(), iui.ButtonOptions{
							Size:    iui.SizeSmall,
							OnClick: func() { openEditor(nil) },
						})
					}
				})
			})
		})
		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			feedColumn(func() {
				if !canFetch {
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialFolder),
						Title: locales.SignIn(),
						Body:  locales.CollectionsSignInBody(),
					})
					return
				}
				iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.Base100}, func() {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(4, 0, 28, 28), s.Gap(12))).Children(func() {
						ui.Dynamic(func() {
							if cur := selected.Get(); cur != nil {
								coll := *cur
								ui.Row().Style(s.Of(
									s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
								)).Children(func() {
									iui.Button(locales.Back(), iui.ButtonOptions{
										Kind:    iui.KindQuiet,
										Size:    iui.SizeSmall,
										OnClick: backToList,
									})
									if desc := strings.TrimSpace(coll.Description); desc != "" {
										ui.Text(desc).Style(s.Of(
											s.Font(iui.FontSans), s.FontSize(12.5), s.LineHeight(1.4),
											s.TextColor(iui.Dim), s.Grow(1), s.MaxLines(2),
										))
									}
									surveyStatusPill(iui.GlyphIcon(icons.MaterialLink), coll.Slug, iui.Base300, iui.Dim)
								})
								ui.Column().Style(s.Of(
									s.Width(s.Fill), s.Gap(8), s.Padding(14, 16),
									s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
								)).Children(func() {
									ui.Text(locales.CollectionPosts()).Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(iui.Dim),
									))
									ui.Row().Style(s.Of(
										s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
									)).Children(func() {
										ui.Box().Style(s.Of(s.Grow(1), s.MinWidth(0))).Children(func() {
											iui.TextField(addPostID, iui.FieldOptions{
												Label:       locales.CollectionPostID(),
												Placeholder: locales.CollectionPostIDHint(),
												Size:        iui.FieldSmall,
											})
										})
										iui.ButtonPrimary(locales.CollectionAddPost(), iui.ButtonOptions{
											Size:     iui.SizeSmall,
											Disabled: addingPost.Get(),
											OnClick:  addPost,
										})
									})
								})
								ui.Dynamic(func() {
									switch {
									case postsLoading.Get() && !postsLoaded.Get():
										iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 3})
									case postsErr.Get() != "":
										iui.EmptyState(iui.EmptyStateOptions{
											Icon:  iui.GlyphIcon(icons.MaterialWarning),
											Title: locales.FailedLoad(),
											Body:  postsErr.Get(),
											Action: func() {
												iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
													Size:    iui.SizeSmall,
													OnClick: func() { loadPosts(coll.Slug, 0, false) },
												})
											},
										})
									case len(posts.Get()) == 0:
										iui.EmptyState(iui.EmptyStateOptions{
											Icon:  iui.GlyphIcon(icons.MaterialFolder),
											Title: locales.CollectionPostsEmpty(),
											Body:  locales.CollectionPostsEmptyHint(),
										})
									default:
										for _, item := range posts.Get() {
											p := item
											title := strings.TrimSpace(p.Title)
											if title == "" {
												title = strings.TrimSpace(p.Content)
											}
											if title == "" {
												title = locales.Untitled()
											}
											if len([]rune(title)) > 80 {
												title = string([]rune(title)[:80])
											}
											row := ui.Column().Style(s.Of(
												s.Width(s.Fill), s.Padding(12, 14),
												s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
												s.Hover(s.Background(iui.CardBgHover)), cardMotion,
											)).Label(title)
											row.OnClick(func() { a.openPost(p, false) })
											row.Children(func() {
												ui.Row().Style(s.Of(
													s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
												)).Children(func() {
													ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(3))).Children(func() {
														ui.Text(title).Style(s.Of(
															s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
															s.TextColor(iui.BaseContent), s.SingleLine(true),
														))
														if p.Publisher != nil {
															if name := p.Publisher.DisplayName(); name != "" {
																ui.Text(name).Style(s.Of(
																	s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim),
																))
															}
														}
													})
													iui.ButtonQuiet(locales.CollectionRemovePost(), iui.ButtonOptions{
														Kind:     iui.KindDanger,
														Size:     iui.SizeXSmall,
														Disabled: removingPost.Get() == p.ID,
														OnClick:  func() { removePost(p.ID) },
													})
												})
											})
										}
										if postsMore.Get() {
											ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Justify(s.Center), s.Padding(6, 0))).Children(func() {
												iui.Button(locales.LoadMore(), iui.ButtonOptions{
													Size:     iui.SizeSmall,
													Disabled: postsLoadingMore.Get(),
													OnClick:  func() { loadPosts(coll.Slug, postsOffset.Peek(), true) },
												})
											})
										}
									}
								})
								return
							}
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
											OnClick: loadCollections,
										})
									},
								})
							default:
								// Publisher picker when opened without a publisher.
								ui.Dynamic(func() {
									pubs := managed.Get()
									if len(pubs) <= 1 {
										return
									}
									cur := strings.TrimSpace(publisherSig.Get())
									ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(6))).Children(func() {
										for _, pub := range pubs {
											p := pub
											calendarChoiceChip(p.DisplayName(), iui.GlyphIcon(icons.MaterialPerson),
												func() bool { return cur == p.Name },
												func() {
													publisherSig.Set(p.Name)
													selected.Set(nil)
													loadCollections()
												})
										}
									})
								})
								if len(collections.Get()) == 0 {
									iui.EmptyState(iui.EmptyStateOptions{
										Icon:  iui.GlyphIcon(icons.MaterialFolder),
										Title: locales.CollectionsEmpty(),
										Body:  locales.CollectionsEmptyHint(),
										Action: func() {
											if strings.TrimSpace(publisherSig.Peek()) == "" {
												return
											}
											iui.ButtonPrimary(locales.CollectionNew(), iui.ButtonOptions{
												Size:    iui.SizeSmall,
												OnClick: func() { openEditor(nil) },
											})
										},
									})
									return
								}
								for _, coll := range collections.Get() {
									item := coll
									card := ui.Column().Style(s.Of(
										s.Width(s.Fill), s.Gap(6), s.Padding(14, 16),
										s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
										s.Hover(s.Background(iui.CardBgHover)), cardMotion,
									))
									card.Children(func() {
										ui.Row().Style(s.Of(
											s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(8),
										)).Children(func() {
											body := ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(4))).Label(item.DisplayName())
											body.OnClick(func() { openDetail(item) })
											body.Children(func() {
												ui.Text(item.DisplayName()).Style(s.Of(
													s.Font(iui.FontSans), s.FontSize(15), s.FontWeight(s.Semibold),
													s.TextColor(iui.BaseContent), s.SingleLine(true),
												))
												if desc := strings.TrimSpace(item.Description); desc != "" {
													ui.Text(desc).Style(s.Of(
														s.Font(iui.FontSans), s.FontSize(12.5), s.LineHeight(1.4),
														s.TextColor(iui.Dim), s.MaxLines(2),
													))
												}
												ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.Gap(6))).Children(func() {
													surveyStatusPill(iui.GlyphIcon(icons.MaterialLink), item.Slug, iui.Base300, iui.Dim)
												})
											})
											moreBtn := ui.ButtonBase().Label(locales.MoreActions()).Tooltip(locales.MoreActions()).Style(s.Of(
												s.Width(34), s.Height(34), s.NoShrink(true), s.Radius(17),
												s.Align(s.Center), s.Justify(s.Center),
												s.Background(s.Transparent), s.Hover(s.Background(iui.PillBg)),
												iui.ButtonMotion,
											))
											moreBtn.Menu(func(m *ui.Menu) {
												m.Item(locales.CollectionOpen()).OnClick(func() { openDetail(item) })
												m.Item(locales.Edit()).OnClick(func() { openEditor(&item) })
												m.Separator()
												m.Item(locales.Delete()).Danger().OnClick(func() {
													cp := item
													deleteTarget.Set(&cp)
													deleteOpen.Set(true)
												})
											})
											moreBtn.Children(func() {
												iui.GlyphIcon(icons.MaterialMoreVert).Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.Dim)))
											})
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

	// Create / edit dialog.
	ui.Dynamic(func() {
		editing := editTarget.Get() != nil
		title := locales.CollectionNew()
		if editing {
			title = locales.CollectionEdit()
		}
		iui.Dialog(editorOpen, iui.DialogOptions{
			Title:      title,
			CloseLabel: locales.Close(),
			MaxWidth:   460,
			Trailing: func() {
				ui.Dynamic(func() {
					label := locales.Create()
					if editing {
						label = locales.Update()
					}
					iui.ButtonPrimary(label, iui.ButtonOptions{
						Size:     iui.SizeSmall,
						Disabled: saving.Get(),
						OnClick:  saveCollection,
					})
				})
			},
		}, func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(16, 18, 22, 18), s.Gap(12))).Children(func() {
				ui.Dynamic(func() {
					iui.TextField(slugDraft, iui.FieldOptions{
						Label:       locales.CollectionSlug(),
						Placeholder: locales.CollectionSlugHint(),
						Hint:        locales.CollectionIdentifierHint(),
						Disabled:    editTarget.Get() != nil,
					})
				})
				iui.TextField(nameDraft, iui.FieldOptions{
					Label:       locales.CollectionNameField(),
					Placeholder: locales.CollectionNamePlaceholder(),
				})
				iui.TextArea(descDraft, iui.FieldOptions{
					Label:       locales.CollectionDescriptionField(),
					Placeholder: locales.CollectionDescriptionPlaceholder(),
				})
			})
		})
	})

	// Delete confirmation.
	ui.Dynamic(func() {
		iui.ConfirmAction(deleteOpen, iui.ConfirmOptions{
			Title:       locales.CollectionDelete(),
			Body:        locales.CollectionDeleteConfirm(),
			Action:      locales.CollectionDelete(),
			CancelLabel: locales.Cancel(),
			Tone:        iui.ToneDanger,
			Busy:        deleting.Get(),
			OnConfirm: func() {
				target := deleteTarget.Peek()
				if target == nil || deleting.Peek() {
					deleteOpen.Set(false)
					return
				}
				pub := strings.TrimSpace(publisherSig.Peek())
				slug := target.Slug
				deleting.Set(true)
				go func() {
					err := src.DeletePublisherCollection(ctx, pub, slug)
					c.Post(func() {
						deleting.Set(false)
						deleteOpen.Set(false)
						if err != nil {
							showSnackbar(c, err.Error())
							return
						}
						showSnackbar(c, locales.CollectionDeleted())
						if cur := selected.Peek(); cur != nil && cur.Slug == slug {
							selected.Set(nil)
							posts.Set(nil)
							postsLoaded.Set(false)
						}
						list := collections.Peek()
						next := make([]network.PostCollection, 0, len(list))
						for _, item := range list {
							if item.Slug == slug {
								continue
							}
							next = append(next, item)
						}
						collections.Set(next)
					})
				}()
			},
			OnCancel: func() { deleteOpen.Set(false) },
		})
	})
}
