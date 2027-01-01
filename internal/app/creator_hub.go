package app

import (
	"context"
	"strings"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// CreatorHubSource supplies the signed-in account's managed publishers and
// publisher profiles.
type CreatorHubSource interface {
	ListManagedPublishers(ctx context.Context) ([]network.Publisher, error)
	GetPublisher(ctx context.Context, name string) (network.Publisher, error)
}

// PublisherManageSource optionally creates, updates, and deletes publishers.
type PublisherManageSource interface {
	CreatePublisher(ctx context.Context, in network.PublisherInput) (network.Publisher, error)
	UpdatePublisher(ctx context.Context, name string, in network.PublisherInput) (network.Publisher, error)
	DeletePublisher(ctx context.Context, name string) error
}

// PublisherDomainSource supplies a publisher's verified-domain records and
// their mutations.
type PublisherDomainSource interface {
	ListPublisherDomains(ctx context.Context, name string) ([]network.PublisherDomain, error)
	AddPublisherDomain(ctx context.Context, name, domain string) (network.PublisherDomain, error)
	DeletePublisherDomain(ctx context.Context, name, domainID string) error
	RecheckPublisherDomain(ctx context.Context, name, domainID string) (network.PublisherDomain, error)
}

// PublisherTagSource supplies a publisher's protected-tag quota and the tags
// it owns, plus their create, update, and release mutations.
type PublisherTagSource interface {
	ListPublisherTags(ctx context.Context, name string) (network.PublisherTagQuota, error)
	CreatePublisherTag(ctx context.Context, name, slug, displayName, description string) (network.PublisherTag, error)
	UpdatePublisherTag(ctx context.Context, name, slug, displayName, description string) (network.PublisherTag, error)
	ReleasePublisherTag(ctx context.Context, name, slug string) (network.PublisherTag, error)
}

var (
	_ CreatorHubSource      = (*network.Client)(nil)
	_ PublisherManageSource = (*network.Client)(nil)
	_ PublisherDomainSource = (*network.Client)(nil)
	_ PublisherTagSource    = (*network.Client)(nil)
)

// openCreatorHub pushes the creator hub page.
func (a *App) openCreatorHub() {
	a.pushRoute(pathCreators)
}

// openCreatorHubPublisher pushes the creator hub with a publisher selected.
func (a *App) openCreatorHubPublisher(name string) {
	if creatorName(name) == "" {
		return
	}
	a.pushRoute(creatorHubPath(name))
}

// creatorAuthed reports whether the signed-in session can call creator APIs.
func (a *App) creatorAuthed() bool {
	return strings.TrimSpace(a.token) != "" || (a.source != nil && isStubSource(a.source))
}

// creatorSignInEmpty renders the page body shown when the app has no session.
func (a *App) creatorSignInEmpty() {
	iui.EmptyState(iui.EmptyStateOptions{
		Icon:  iui.LockIcon,
		Title: locales.SignIn(),
		Body:  locales.CreatorSignInHint(),
	})
}

// creatorSplitPage lays out a nested creator page beside the hub sidebar on
// wide windows, mirroring accountNestedPage's split. On narrow windows the
// page fills the pane.
func (a *App) creatorSplitPage(wide func() bool, selected string, content func()) {
	if !wide() {
		content()
		return
	}
	shell := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(s.Fill),
		s.Align(s.Stretch), s.Gap(8), s.Padding(8, 12, 8, 0),
	))
	shell.Children(func() {
		left := ui.Box().Style(s.Of(
			s.Grow(2), s.MinWidth(0), s.Height(s.Fill), s.Radius(iui.RadiusCard),
			s.Overflow(s.Clip), s.Background(iui.Base100), s.NoShrink(false),
		))
		left.Children(func() { a.creatorHubSidebar(selected) })
		right := ui.Box().Style(s.Of(
			s.Grow(3), s.MinWidth(0), s.Height(s.Fill), s.Radius(iui.RadiusCard),
			s.Overflow(s.Clip), s.Background(iui.Base100),
		))
		right.Children(content)
	})
}

// creatorHubSidebar renders the managed-publisher list used as the left
// sidebar of every nested creator page.
func (a *App) creatorHubSidebar(selected string) {
	c := ui.Current()
	src, hasSource := a.source.(CreatorHubSource)
	canFetch := hasSource && a.creatorAuthed()

	loading := ui.NewSignal(canFetch)
	errMsg := ui.NewSignal("")
	pubs := ui.NewSignalFunc[[]network.Publisher](nil, nil)

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	load := func() {
		if !canFetch {
			return
		}
		loading.Set(true)
		errMsg.Set("")
		go func() {
			list, err := src.ListManagedPublishers(ctx)
			c.Post(func() {
				loading.Set(false)
				if err != nil {
					errMsg.Set(err.Error())
					return
				}
				errMsg.Set("")
				pubs.Set(list)
			})
		}()
	}
	if canFetch {
		load()
	}

	col := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	col.Children(func() {
		a.subPageHeaderMode(locales.CreatorHubTitle(), iui.StorefrontIcon, func() {
			iui.PillButton(locales.CreatePublisher(), iui.AddIcon, iui.ButtonOptions{
				Size:     iui.SizeSmall,
				Disabled: !canFetch,
				OnClick:  func() { a.openPublisherForm("") },
			})
		}, false)
		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)))
		host.Children(func() {
			sv := iui.ScrollView(iui.ScrollOptions{Extent: 20, Color: iui.Base100}, func() {
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(4, 12, 24, 16), s.Gap(8))).Children(func() {
					ui.Dynamic(func() {
						a.creatorHubListBody(c, canFetch, loading.Get(), errMsg.Get(), pubs.Get(), selected, func(name string) {
							a.openCreatorHubPublisher(name)
						}, load)
					})
				})
			})
			sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
		})
	})
}

// creatorHubListBody renders the loading, error, empty, or publisher rows of
// the managed-publisher list. It reads no signals; callers wrap it in
// ui.Dynamic or pass freshly read values.
func (a *App) creatorHubListBody(c *ui.Context, canFetch, loading bool, errMsg string, pubs []network.Publisher, selected string, onSelect func(string), onRetry func()) {
	if !canFetch {
		a.creatorSignInEmpty()
		return
	}
	if loading {
		iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 3})
		return
	}
	if errMsg != "" {
		iui.EmptyState(iui.EmptyStateOptions{
			Icon:  iui.WarningIcon,
			Title: locales.PublisherLoadFailed(),
			Body:  errMsg,
			Action: func() {
				iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
					Size:    iui.SizeSmall,
					OnClick: onRetry,
				})
			},
		})
		return
	}
	if len(pubs) == 0 {
		iui.EmptyState(iui.EmptyStateOptions{
			Icon:  iui.StorefrontIcon,
			Title: locales.CreatorHubEmpty(),
			Body:  locales.CreatorHubEmptyHint(),
		})
		return
	}
	for i := range pubs {
		pub := pubs[i]
		isSelected := selected != "" && strings.EqualFold(selected, pub.Name)
		bg := iui.CardBg
		if isSelected {
			bg = iui.Primary.Alpha(0.14)
		}
		row := ui.ButtonBase().Label(pub.DisplayName()).Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.MinHeight(56),
			s.Padding(8, 10), s.Gap(10), s.Align(s.Center),
			s.Radius(iui.RadiusControl), s.Background(bg),
			s.Hover(s.Background(iui.CardBgHover)), s.Pressed(s.Background(iui.Base300)),
			cardMotion,
		))
		row.OnClick(func() { onSelect(pub.Name) })
		row.Children(func() {
			a.avatar(&pub, 36)
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
				ui.Text(pub.DisplayName()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
					s.TextColor(iui.BaseContent), s.SingleLine(true),
				))
				name := strings.TrimSpace(pub.Name)
				if name != "" {
					ui.Text("@" + strings.TrimPrefix(name, "@")).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
					))
				}
			})
			if isSelected {
				iui.CheckIcon.Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Primary)))
			}
		})
	}
}

// creatorHubPage renders the Creator Hub: managed publishers and the create
// action on narrow windows, or the hub list beside the selected publisher's
// panel on wide windows.
func (a *App) creatorHubPage(selectedName string, wide func() bool) {
	c := ui.Current()
	hubSrc, hasHub := a.source.(CreatorHubSource)
	manageSrc, hasManage := a.source.(PublisherManageSource)
	authed := a.creatorAuthed()
	canFetch := hasHub && authed
	canManage := hasManage && authed

	loading := ui.NewSignal(canFetch)
	errMsg := ui.NewSignal("")
	pubs := ui.NewSignalFunc[[]network.Publisher](nil, nil)

	selected := ui.NewSignal(creatorName(selectedName))
	pub := ui.NewSignalFunc[*network.Publisher](nil, nil)
	pubLoading := ui.NewSignal(false)
	pubErr := ui.NewSignal("")
	deleteOpen := ui.NewSignal(false)
	deleting := ui.NewSignal(false)

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	load := func() {
		if !canFetch {
			return
		}
		loading.Set(true)
		errMsg.Set("")
		go func() {
			list, err := hubSrc.ListManagedPublishers(ctx)
			c.Post(func() {
				loading.Set(false)
				if err != nil {
					errMsg.Set(err.Error())
					return
				}
				errMsg.Set("")
				pubs.Set(list)
			})
		}()
	}
	loadPublisher := func(name string) {
		name = strings.TrimSpace(name)
		if !canFetch || name == "" {
			pubLoading.Set(false)
			return
		}
		pubLoading.Set(true)
		pubErr.Set("")
		pub.Set(nil)
		go func() {
			item, err := hubSrc.GetPublisher(ctx, name)
			c.Post(func() {
				pubLoading.Set(false)
				if err != nil {
					pubErr.Set(err.Error())
					return
				}
				pubErr.Set("")
				pub.Set(&item)
			})
		}()
	}
	if canFetch {
		load()
		if name := creatorName(selectedName); name != "" {
			loadPublisher(name)
		}
	}

	selectPublisher := func(name string) {
		selected.Set(name)
		loadPublisher(name)
	}

	deletePublisher := func(name string) {
		if !canManage || deleting.Peek() {
			return
		}
		deleting.Set(true)
		go func() {
			err := manageSrc.DeletePublisher(ctx, name)
			c.Post(func() {
				deleting.Set(false)
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				showSnackbar(c, locales.PublisherDeleted())
				selected.Set("")
				pub.Set(nil)
				pubErr.Set("")
				load()
				if !wide() && creatorName(selectedName) != "" {
					if a.router.CanGoBack() {
						a.popRoute()
					} else {
						a.replaceRoute(pathCreators)
					}
				}
			})
		}()
	}

	openSelected := func(fn func(string)) {
		name := selected.Peek()
		if name == "" && pub.Peek() != nil {
			name = pub.Peek().Name
		}
		if name == "" {
			return
		}
		fn(name)
	}

	// The confirm dialog is mounted once so its open/close motion is kept.
	renderDeleteConfirm := func() {
		ui.Dynamic(func() {
			name := selected.Get()
			body := ""
			if name != "" {
				body = locales.PublisherDeleteConfirm(name)
			}
			iui.ConfirmAction(deleteOpen, iui.ConfirmOptions{
				Title:        locales.DeletePublisher(),
				Body:         body,
				Action:       locales.Delete(),
				CancelLabel:  locales.Cancel(),
				WorkingLabel: locales.Processing(),
				Tone:         iui.ToneDanger,
				Busy:         deleting.Get(),
				OnConfirm: func() {
					if deleting.Peek() {
						return
					}
					deleteOpen.Set(false)
					deletePublisher(name)
				},
				OnCancel: func() { deleteOpen.Set(false) },
			})
		})
	}

	renderPublisherPanel := func() {
		a.creatorHubPublisherContent(c, selected.Get(), pub.Get(), pubLoading.Get(), pubErr.Get(), func() {
			loadPublisher(selected.Peek())
		}, func() { openSelected(a.openPublisherForm) }, func() { openSelected(a.openPublisherDomains) }, func() { openSelected(a.openPublisherTags) }, func() {
			if canManage && selected.Peek() != "" {
				deleteOpen.Set(true)
			}
		})
	}

	if !wide() {
		page := ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
		))
		page.Children(func() {
			if creatorName(selectedName) != "" {
				ui.Dynamic(func() {
					title := creatorName(selectedName)
					if p := pub.Get(); p != nil && strings.TrimSpace(p.DisplayName()) != "" {
						title = p.DisplayName()
					}
					a.subPageHeader(title, iui.StorefrontIcon, nil)
				})
				host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
				host.Children(func() {
					feedColumn(func() {
						sv := iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.Base100}, func() {
							ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(4, 0, 32, 96), s.Gap(12))).Children(func() {
								ui.Dynamic(renderPublisherPanel)
							})
						})
						sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
					})
				})
				renderDeleteConfirm()
				return
			}

			a.subPageHeader(locales.CreatorHubTitle(), iui.StorefrontIcon, func() {
				iui.PillButton(locales.CreatePublisher(), iui.AddIcon, iui.ButtonOptions{
					Size:     iui.SizeSmall,
					Disabled: !canFetch,
					OnClick:  func() { a.openPublisherForm("") },
				})
			})
			host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
			host.Children(func() {
				feedColumn(func() {
					sv := iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.Base100}, func() {
						ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(4, 0, 32, 96), s.Gap(8))).Children(func() {
							ui.Dynamic(func() {
								a.creatorHubListBody(c, canFetch, loading.Get(), errMsg.Get(), pubs.Get(), "", func(name string) {
									a.openCreatorHubPublisher(name)
								}, load)
							})
						})
					})
					sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
				})
			})
			renderDeleteConfirm()
		})
		return
	}

	// Wide layout: hub list on the left, selected publisher on the right.
	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		shell := ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(s.Fill),
			s.Align(s.Stretch), s.Gap(8), s.Padding(8, 12, 8, 0),
		))
		shell.Children(func() {
			left := ui.Box().Style(s.Of(
				s.Grow(2), s.MinWidth(0), s.Height(s.Fill), s.Radius(iui.RadiusCard),
				s.Overflow(s.Clip), s.Background(iui.Base100), s.NoShrink(false),
			))
			left.Children(func() {
				col := ui.Column().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100)))
				col.Children(func() {
					a.subPageHeaderMode(locales.CreatorHubTitle(), iui.StorefrontIcon, func() {
						iui.PillButton(locales.CreatePublisher(), iui.AddIcon, iui.ButtonOptions{
							Size:     iui.SizeSmall,
							Disabled: !canFetch,
							OnClick:  func() { a.openPublisherForm("") },
						})
					}, false)
					host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)))
					host.Children(func() {
						sv := iui.ScrollView(iui.ScrollOptions{Extent: 20, Color: iui.Base100}, func() {
							ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(4, 12, 24, 16), s.Gap(8))).Children(func() {
								ui.Dynamic(func() {
									a.creatorHubListBody(c, canFetch, loading.Get(), errMsg.Get(), pubs.Get(), selected.Get(), selectPublisher, load)
								})
							})
						})
						sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
					})
				})
			})
			right := ui.Box().Style(s.Of(
				s.Grow(3), s.MinWidth(0), s.Height(s.Fill), s.Radius(iui.RadiusCard),
				s.Overflow(s.Clip), s.Background(iui.Base100),
			))
			right.Children(func() {
				col := ui.Column().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100)))
				col.Children(func() {
					ui.Dynamic(func() {
						name := selected.Get()
						if name == "" {
							ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center))).Children(func() {
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.StorefrontIcon,
									Title: locales.CreatorHubSelectPublisher(),
									Body:  locales.CreatorHubSelectPublisherHint(),
								})
							})
							return
						}
						title := name
						if p := pub.Get(); p != nil && strings.TrimSpace(p.DisplayName()) != "" {
							title = p.DisplayName()
						} else {
							title = strings.TrimPrefix(title, "@")
						}
						a.subPageHeaderMode(title, iui.StorefrontIcon, nil, false)
						host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
						host.Children(func() {
							feedColumn(func() {
								sv := iui.ScrollView(iui.ScrollOptions{Extent: 24, Color: iui.Base100}, func() {
									ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(4, 0, 28, 16), s.Gap(12))).Children(func() {
										renderPublisherPanel()
									})
								})
								sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
							})
						})
					})
				})
			})
		})
		renderDeleteConfirm()
	})
}

// creatorHubPublisherContent renders the selected publisher's profile card
// and the actions that lead to its edit form, domains, and tags.
func (a *App) creatorHubPublisherContent(c *ui.Context, name string, pub *network.Publisher, loading bool, errMsg string, onRetry, onEdit, onDomains, onTags, onDelete func()) {
	if !a.creatorAuthed() {
		a.creatorSignInEmpty()
		return
	}
	if loading {
		iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 2})
		return
	}
	if errMsg != "" {
		iui.EmptyState(iui.EmptyStateOptions{
			Icon:  iui.WarningIcon,
			Title: locales.PublisherLoadFailed(),
			Body:  errMsg,
			Action: func() {
				iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
					Size:    iui.SizeSmall,
					OnClick: onRetry,
				})
			},
		})
		return
	}
	if pub == nil || (strings.TrimSpace(pub.Name) == "" && strings.TrimSpace(name) == "") {
		iui.EmptyState(iui.EmptyStateOptions{
			Icon:  iui.StorefrontIcon,
			Title: locales.CreatorHubSelectPublisher(),
			Body:  locales.CreatorHubSelectPublisherHint(),
		})
		return
	}
	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		s.Padding(16), s.Gap(12),
	))
	card.Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(12),
		)).Children(func() {
			a.avatar(pub, 48)
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(3))).Children(func() {
				ui.Text(pub.DisplayName()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(18), s.FontWeight(s.Bold),
					s.TextColor(iui.BaseContent), s.SingleLine(true),
				))
				pubName := strings.TrimSpace(pub.Name)
				if pubName == "" {
					pubName = strings.TrimPrefix(strings.TrimSpace(name), "@")
				}
				if pubName != "" {
					ui.Text("@" + strings.TrimPrefix(pubName, "@")).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Dim), s.SingleLine(true),
					))
				}
			})
		})
		if bio := strings.TrimSpace(pub.Bio); bio != "" {
			ui.Text(bio).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(14), s.LineHeight(1.45),
				s.TextColor(iui.Dim),
			))
		}
	})
	pubName := strings.TrimSpace(pub.Name)
	if pubName == "" {
		pubName = strings.TrimPrefix(strings.TrimSpace(name), "@")
	}
	iui.SegmentedList([]iui.SegmentedListItem{
		{Icon: iui.DescriptionIcon, Title: locales.PublisherPosts(), OnClick: func() { a.openPublisherPosts(pubName) }},
		{Icon: iui.FolderIcon, Title: locales.Collections(), OnClick: func() { a.openPostCollections(pubName) }},
		{Icon: iui.ChecklistIcon, Title: locales.Surveys(), OnClick: func() { a.openSurveys(pubName) }},
		{Icon: iui.StickerIcon, Title: locales.CreatorStickers(), OnClick: func() { a.openCreatorStickers(pubName) }},
		{Icon: iui.EditIcon, Title: locales.EditPublisher(), OnClick: onEdit},
		{Icon: iui.PublicIcon, Title: locales.PublisherDomains(), OnClick: onDomains},
		{Icon: iui.TagIcon, Title: locales.PublisherTags(), OnClick: onTags},
		{Icon: iui.DeleteIcon, Title: locales.DeletePublisher(), Danger: true, OnClick: onDelete},
	})
}
