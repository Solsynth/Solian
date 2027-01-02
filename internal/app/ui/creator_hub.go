package ui

import (
	"context"
	"net/url"
	"strconv"
	"strings"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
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

// CreatorHubOverviewSource supplies the Creator Hub sidebar's quota,
// invitations, publisher stats, rating, feature flags, collaborators,
// subscribers and ActivityPub controls.
type CreatorHubOverviewSource interface {
	GetPublisherQuota(ctx context.Context) (network.PublisherQuota, error)
	ListPublisherInvites(ctx context.Context) ([]network.PublisherInvite, error)
	AcceptPublisherInvite(ctx context.Context, name string) error
	DeclinePublisherInvite(ctx context.Context, name string) error
	GetPublisherStats(ctx context.Context, name string) (network.PublisherStats, error)
	GetPublisherContentStats(ctx context.Context, name string) (network.PublisherContentStats, error)
	GetPublisherRatingOverview(ctx context.Context, name string) (*network.PublisherRatingOverview, error)
	GetPublisherFeatures(ctx context.Context, name string) (map[string]bool, error)
	EnablePublisherFeature(ctx context.Context, name, flag string) error
	DisablePublisherFeature(ctx context.Context, name, flag string) error
	ListPublisherMembers(ctx context.Context, name string, offset, take int) ([]network.PublisherMember, int, error)
	ListPublisherSubscribers(ctx context.Context, name string, offset, take int) ([]network.PublisherSubscriber, int, error)
	RemovePublisherSubscriber(ctx context.Context, name, accountID string) error
	GetPublisherFediverseStatus(ctx context.Context, name string) (network.FediverseStatus, error)
	UpdatePublisherFediverseSettings(ctx context.Context, name string, in network.PublisherFediverseSettings) (network.FediverseStatus, error)
}

var (
	_ CreatorHubSource         = (*network.Client)(nil)
	_ PublisherManageSource    = (*network.Client)(nil)
	_ PublisherDomainSource    = (*network.Client)(nil)
	_ PublisherTagSource       = (*network.Client)(nil)
	_ CreatorHubOverviewSource = (*network.Client)(nil)
)

// openCreatorHubPublisher pushes the creator hub with a publisher selected.
func (a *App) openCreatorHubPublisher(name string) {
	if creatorName(name) == "" {
		return
	}
	a.pushRoute(creatorHubPath(name))
}

// creatorAuthed reports whether the signed-in session can call creator APIs.
func (a *App) creatorAuthed() bool {
	return strings.TrimSpace(a.session.Token) != "" || (a.session.Source != nil && isStubSource(a.session.Source))
}

// creatorSignInEmpty renders the page body shown when the app has no session.
func (a *App) creatorSignInEmpty() {
	iui.EmptyState(iui.EmptyStateOptions{
		Icon:  iui.GlyphIcon(icons.MaterialLock),
		Title: locales.SignIn(),
		Body:  locales.CreatorSignInHint(),
	})
}

// creatorSplitPage lays out the Creator Hub shell on wide windows: the hub
// sidebar on the left and the nested creator page — or a welcoming empty
// medallion card when content is nil — on the right, mirroring Solian's
// CreatorHubScreen. On narrow windows the nested page fills the pane.
func (a *App) creatorSplitPage(wide func() bool, selected string, content func()) {
	a.splitShell(wide,
		func() { a.creatorHubSidebar(selected) },
		func() {
			if content != nil {
				content()
				return
			}
			if wide() {
				splitPaneEmptyMedallion(iui.GlyphIcon(icons.MaterialBuild), locales.CreatorHubTitle())
				return
			}
			page := ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Height(s.Fill),
			))
			page.Children(func() {
				a.creatorHubContent(selected, false)
			})
		},
	)
}

// creatorShell renders the Creator Hub's nested-route layout: the hub
// sidebar follows the selected publisher while staying mounted across the
// pages inside, so pushing a nested creator page animates only that page.
// prefix is the route prefix whose next path segment names the publisher.
func (a *App) creatorShell(r *ui.Route, wide func() bool, prefix string, page func(*ui.Route, func() bool)) {
	selected := ui.NewMemo(func() string { return routeChildName(r.Location(), prefix) })
	a.splitShell(wide,
		func() {
			ui.Dynamic(func() { a.creatorHubSidebar(selected.Get()) })
		},
		func() {
			r.View(func(in *ui.Route) {
				a.pageBackdrop(a.glassCanvasIf(wide), func() { page(in, wide) })
			})
		},
	)
}

// routeChildName returns the path segment after prefix, unescaped and
// normalized as a creator name, or "" at the prefix itself.
func routeChildName(loc, prefix string) string {
	path, _, _ := strings.Cut(loc, "?")
	rest, ok := strings.CutPrefix(path, prefix+"/")
	if !ok {
		return ""
	}
	seg, _, _ := strings.Cut(rest, "/")
	if seg == "" {
		return ""
	}
	unescaped, err := url.PathUnescape(seg)
	if err != nil {
		unescaped = seg
	}
	return creatorName(unescaped)
}

// creatorHubPage renders the Creator Hub tab root (no publisher selected) or
// the selected publisher's hub.
func (a *App) creatorHubPage(selectedName string, wide func() bool) {
	a.creatorSplitPage(wide, creatorName(selectedName), nil)
}

// creatorHubSidebar renders Solian's CreatorHubContentWidget as the wide
// shell's left navigation sidebar: the unselected hub (quota, managed
// publishers, invitations, create) or the selected publisher's overview and
// nested page links.
func (a *App) creatorHubSidebar(selected string) {
	a.creatorHubContent(creatorName(selected), true)
}

// creatorHubActions collects the links of the selected publisher's hub.
type creatorHubActions struct {
	edit        func()
	stickers    func()
	posts       func()
	collections func()
	surveys     func()
	tags        func()
	members     func()
	subscribers func()
	fediverse   func()
	domains     func()
}

// creatorHubContent renders the Creator Hub sidebar content: the header with
// its publisher selector and the scrollable hub body. embedded is true when
// the content is the wide shell's sidebar.
func (a *App) creatorHubContent(selected string, embedded bool) {
	c := ui.Current()
	hubSrc, hasHub := a.session.Source.(CreatorHubSource)
	overviewSrc, hasOverview := a.session.Source.(CreatorHubOverviewSource)
	manageSrc, hasManage := a.session.Source.(PublisherManageSource)
	authed := a.creatorAuthed()
	canFetch := hasHub && authed
	canOverview := hasOverview && authed

	loading := ui.NewSignal(canFetch)
	errMsg := ui.NewSignal("")
	pubs := ui.NewSignalFunc[[]network.Publisher](nil, nil)
	pub := ui.NewSignalFunc[*network.Publisher](nil, nil)
	quota := ui.NewSignalFunc[*network.PublisherQuota](nil, nil)
	invites := ui.NewSignalFunc[[]network.PublisherInvite](nil, nil)
	stats := ui.NewSignalFunc[*network.PublisherStats](nil, nil)
	contentStats := ui.NewSignalFunc[*network.PublisherContentStats](nil, nil)
	rating := ui.NewSignalFunc[*network.PublisherRatingOverview](nil, nil)
	features := ui.NewSignalFunc(map[string]bool{}, nil)
	featureSignals := map[string]*ui.Signal[bool]{
		network.PublisherFeatureFollowRequiresApproval: ui.NewSignal(false),
		network.PublisherFeaturePostsRequireFollow:     ui.NewSignal(false),
	}
	quotaInfoOpen := ui.NewSignal(false)
	featuresExpanded := ui.NewSignal(false)
	featuresBusy := ui.NewSignal("")

	selectorOpen := ui.NewSignal(false)
	invitesOpen := ui.NewSignal(false)
	membersOpen := ui.NewSignal(false)
	members := ui.NewSignalFunc[[]network.PublisherMember](nil, nil)
	membersLoading := ui.NewSignal(false)
	membersErr := ui.NewSignal("")
	subscribersOpen := ui.NewSignal(false)
	subscribers := ui.NewSignalFunc[[]network.PublisherSubscriber](nil, nil)
	subscribersLoading := ui.NewSignal(false)
	subscribersErr := ui.NewSignal("")
	subscribersBusy := ui.NewSignal("")
	fediverseOpen := ui.NewSignal(false)
	fediStatus := ui.NewSignalFunc[*network.FediverseStatus](nil, nil)
	fediLoading := ui.NewSignal(false)
	fediErr := ui.NewSignal("")
	fediSaving := ui.NewSignal(false)
	fediLocked := ui.NewSignal(false)
	fediDiscoverable := ui.NewSignal(true)

	deleteOpen := ui.NewSignal(false)
	deleting := ui.NewSignal(false)

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	fetchPublishers := func() {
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
	loadPublishers := func() {
		if !canFetch {
			loading.Set(false)
			return
		}
		loading.Set(true)
		errMsg.Set("")
		fetchPublishers()
	}
	loadQuota := func() {
		if !canOverview {
			return
		}
		go func() {
			q, err := overviewSrc.GetPublisherQuota(ctx)
			c.Post(func() {
				if err == nil {
					quota.Set(&q)
				}
			})
		}()
	}
	loadInvites := func() {
		if !canOverview {
			return
		}
		go func() {
			list, err := overviewSrc.ListPublisherInvites(ctx)
			c.Post(func() {
				if err == nil {
					invites.Set(list)
				}
			})
		}()
	}
	loadSelected := func(name string) {
		if name == "" || !canFetch {
			return
		}
		go func() {
			item, err := hubSrc.GetPublisher(ctx, name)
			if err == nil {
				c.Post(func() { pub.Set(&item) })
			}
		}()
		if !canOverview {
			return
		}
		go func() {
			s, err := overviewSrc.GetPublisherStats(ctx, name)
			if err == nil {
				c.Post(func() { stats.Set(&s) })
			}
		}()
		go func() {
			cs, err := overviewSrc.GetPublisherContentStats(ctx, name)
			if err == nil {
				c.Post(func() { contentStats.Set(&cs) })
			}
		}()
		go func() {
			ro, err := overviewSrc.GetPublisherRatingOverview(ctx, name)
			if err == nil && ro != nil {
				c.Post(func() { rating.Set(ro) })
			}
		}()
		go func() {
			flags, err := overviewSrc.GetPublisherFeatures(ctx, name)
			if err == nil {
				c.Post(func() {
					features.Set(flags)
					for flag, sig := range featureSignals {
						sig.Set(flags[flag])
					}
				})
			}
		}()
	}
	// The initial fetches start from the body, so they must not write signals
	// there: loading already starts true when canFetch.
	if canFetch {
		fetchPublishers()
		if selected == "" {
			loadQuota()
			loadInvites()
		} else {
			loadSelected(selected)
		}
	}

	loadMembers := func() {
		name := selected
		if name == "" || !canOverview {
			return
		}
		membersLoading.Set(true)
		membersErr.Set("")
		go func() {
			list, _, err := overviewSrc.ListPublisherMembers(ctx, name, 0, 50)
			c.Post(func() {
				membersLoading.Set(false)
				if err != nil {
					membersErr.Set(err.Error())
					return
				}
				membersErr.Set("")
				members.Set(list)
			})
		}()
	}
	loadSubscribers := func() {
		name := selected
		if name == "" || !canOverview {
			return
		}
		subscribersLoading.Set(true)
		subscribersErr.Set("")
		go func() {
			list, _, err := overviewSrc.ListPublisherSubscribers(ctx, name, 0, 50)
			c.Post(func() {
				subscribersLoading.Set(false)
				if err != nil {
					subscribersErr.Set(err.Error())
					return
				}
				subscribersErr.Set("")
				subscribers.Set(list)
			})
		}()
	}
	loadFediverse := func() {
		name := selected
		if name == "" || !canOverview {
			return
		}
		fediLoading.Set(true)
		fediErr.Set("")
		go func() {
			status, err := overviewSrc.GetPublisherFediverseStatus(ctx, name)
			c.Post(func() {
				fediLoading.Set(false)
				if err != nil {
					fediErr.Set(err.Error())
					return
				}
				fediErr.Set("")
				fediStatus.Set(&status)
				if status.Actor != nil && status.Actor.Actor != nil {
					fediLocked.Set(status.Actor.Actor.IsLocked)
					fediDiscoverable.Set(status.Actor.Actor.IsDiscoverable)
				}
			})
		}()
	}
	toggleFeature := func(flag string) {
		name := selected
		if name == "" || !canOverview || featuresBusy.Peek() != "" {
			return
		}
		prev := features.Peek()[flag]
		next := !prev
		featuresBusy.Set(flag)
		go func() {
			var err error
			if next {
				err = overviewSrc.EnablePublisherFeature(ctx, name, flag)
			} else {
				err = overviewSrc.DisablePublisherFeature(ctx, name, flag)
			}
			c.Post(func() {
				featuresBusy.Set("")
				if err != nil {
					showSnackbar(c, err.Error())
					if sig := featureSignals[flag]; sig != nil {
						sig.Set(prev)
					}
					return
				}
				if sig := featureSignals[flag]; sig != nil {
					sig.Set(next)
				}
				updated := map[string]bool{}
				for k, v := range features.Peek() {
					updated[k] = v
				}
				updated[flag] = next
				features.Set(updated)
			})
		}()
	}
	saveFediverse := func(locked, discoverable bool) {
		name := selected
		if name == "" || !canOverview || fediSaving.Peek() {
			return
		}
		fediSaving.Set(true)
		go func() {
			status, err := overviewSrc.UpdatePublisherFediverseSettings(ctx, name, network.PublisherFediverseSettings{
				IsLocked: &locked, IsDiscoverable: &discoverable,
			})
			c.Post(func() {
				fediSaving.Set(false)
				if err != nil {
					showSnackbar(c, err.Error())
					loadFediverse()
					return
				}
				fediStatus.Set(&status)
				showSnackbar(c, locales.PublisherFediverseSettingsSaved())
			})
		}()
	}
	removeSubscriber := func(accountID string) {
		name := selected
		if name == "" || !canOverview || subscribersBusy.Peek() != "" {
			return
		}
		subscribersBusy.Set(accountID)
		go func() {
			err := overviewSrc.RemovePublisherSubscriber(ctx, name, accountID)
			c.Post(func() {
				subscribersBusy.Set("")
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				loadSubscribers()
			})
		}()
	}
	deletePublisher := func(name string) {
		if !hasManage || name == "" || deleting.Peek() {
			return
		}
		deleting.Set(true)
		go func() {
			err := manageSrc.DeletePublisher(ctx, name)
			c.Post(func() {
				deleting.Set(false)
				deleteOpen.Set(false)
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				showSnackbar(c, locales.PublisherDeleted())
				a.replaceRoute(pathCreators)
			})
		}()
	}
	pickPublisher := func(name string) {
		selectorOpen.Set(false)
		if name == "" {
			a.replaceRoute(pathCreators)
			return
		}
		a.replaceRoute(creatorHubPath(name))
	}

	scroll := ui.NewScrollState()
	if !embedded {
		a.observeBottomNavScroll(scroll)
	}
	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill),
	))
	page.Children(func() {
		ui.Dynamic(func() {
			var curPub *network.Publisher
			if selected != "" {
				curPub = pub.Get()
			}
			a.creatorSelectorPill(selected, curPub, func() { selectorOpen.Set(true) }, !embedded)
		})
		sv := iui.ScrollView(iui.ScrollOptions{State: scroll, Extent: 24, Color: iui.Base100}, func() {
			bottom := float32(16)
			if !embedded {
				bottom = 36 + a.bottomNavClearance(c)
			}
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Padding(4, 12, bottom, 12), s.Gap(12),
			)).Children(func() {
				ui.DynamicOn(func() string {
					switch {
					case !authed:
						return "signed-out"
					case selected == "":
						return "root"
					default:
						return "selected"
					}
				}, func(which string) {
					switch which {
					case "signed-out":
						a.creatorSignInEmpty()
					case "root":
						a.creatorHubRootBody(canFetch, canOverview, loading, errMsg, pubs, quota, invites, quotaInfoOpen, loadPublishers, func() { invitesOpen.Set(true); loadInvites() }, func() { a.openPublisherForm("") })
					default:
						a.creatorHubSelectedBody(c, canFetch, canOverview, hasManage && authed, stats, contentStats, rating, features, featureSignals, featuresExpanded, featuresBusy, deleteOpen, creatorHubActions{
							edit:        func() { a.openPublisherForm(selected) },
							stickers:    func() { a.openCreatorStickers(selected) },
							posts:       func() { a.openPublisherPosts(selected) },
							collections: func() { a.openPostCollections(selected) },
							surveys:     func() { a.openSurveys(selected) },
							tags:        func() { a.openPublisherTags(selected) },
							members:     func() { membersOpen.Set(true); loadMembers() },
							subscribers: func() { subscribersOpen.Set(true); loadSubscribers() },
							fediverse:   func() { fediverseOpen.Set(true); loadFediverse() },
							domains:     func() { a.openPublisherDomains(selected) },
						}, toggleFeature)
					}
				})
			})
		})
		sv.Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)))

		// Dialogs are mounted once with the sidebar so their motion is kept.
		a.creatorSelectorDialog(selectorOpen, pubs, selected, pickPublisher)
		a.creatorInvitesDialog(invitesOpen, invites, func(name string) {
			go func() {
				err := overviewSrc.AcceptPublisherInvite(ctx, name)
				c.Post(func() {
					if err != nil {
						showSnackbar(c, err.Error())
						return
					}
					loadInvites()
					loadPublishers()
				})
			}()
		}, func(name string) {
			go func() {
				err := overviewSrc.DeclinePublisherInvite(ctx, name)
				c.Post(func() {
					if err != nil {
						showSnackbar(c, err.Error())
						return
					}
					loadInvites()
				})
			}()
		})
		a.creatorMembersDialog(membersOpen, members, membersLoading, membersErr, loadMembers)
		a.creatorSubscribersDialog(subscribersOpen, subscribers, subscribersLoading, subscribersErr, subscribersBusy, loadSubscribers, removeSubscriber)
		a.creatorFediverseDialog(fediverseOpen, fediStatus, fediLoading, fediErr, fediSaving, fediLocked, fediDiscoverable, loadFediverse, saveFediverse)
		ui.Dynamic(func() {
			iui.ConfirmAction(deleteOpen, iui.ConfirmOptions{
				Title:        locales.DeletePublisher(),
				Body:         locales.PublisherDeleteConfirm(selected),
				Action:       locales.Delete(),
				CancelLabel:  locales.Cancel(),
				WorkingLabel: locales.Processing(),
				Tone:         iui.ToneDanger,
				Busy:         deleting.Get(),
				OnConfirm: func() {
					if deleting.Peek() {
						return
					}
					deletePublisher(selected)
				},
				OnCancel: func() { deleteOpen.Set(false) },
			})
		})
	})
}

// creatorSelectorPill renders the header's publisher picker pill: "Select
// publisher" at the hub root, or the selected publisher's avatar and name.
func (a *App) creatorSelectorPill(selected string, pub *network.Publisher, onClick func(), allowBack bool) {
	label := locales.SelectPublisher()
	if selected != "" {
		label = selected
		if pub != nil && strings.TrimSpace(pub.DisplayName()) != "" {
			label = pub.DisplayName()
		}
	}
	c := ui.Current()
	canPop := func() bool { return allowBack && a.nav.Router.CanGoBack() }
	iui.PillHeader(iui.PillHeaderOptions{
		Title: locales.CreatorHubTitle(),
		ShowLeading: func() bool {
			return canPop() || (c != nil && c.Size().Get().Width < wideBreakpoint)
		},
		Leading: func() {
			ui.Dynamic(func() {
				if canPop() {
					iui.PillNavButton(locales.Back(), iui.GlyphIcon(icons.MaterialArrowBack), a.popRoute)
					return
				}
				iui.PillNavButton(locales.OpenNavigation(), iui.GlyphIcon(icons.MaterialMenu), a.toggleMenu)
			})
		},
		Trailing: func() {
			btn := ui.ButtonBase().Label(label).Style(s.Of(
				s.Direction(s.Horizontal), s.Height(48), s.NoShrink(true),
				s.Padding(0, 16), s.Gap(8), s.Align(s.Center),
				s.Radius(iui.RadiusCapsule), s.Background(s.Transparent),
				s.Hover(s.Background(iui.PillBg)), s.Pressed(s.Background(iui.Base300)),
				cardMotion,
			))
			btn.OnClick(onClick)
			btn.Children(func() {
				if selected != "" && pub != nil {
					a.avatar(pub, 24)
				} else {
					iui.GlyphIcon(icons.MaterialStorefront).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.BaseContent)))
				}
				ui.Text(label).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
					s.TextColor(iui.BaseContent), s.SingleLine(true),
				))
				iui.GlyphIcon(icons.MaterialExpandMore).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.BaseContent)))
			})
		},
	})
}

// creatorHubRootKey is what decides which unselected hub body shows: the
// loading/error/empty/list state and the managed publisher rows' labels.
type creatorHubRootKey struct {
	state string
	err   string
	pubs  string
}

// creatorHubRootBody renders the unselected hub: the quota card, managed
// publisher rows, and the invitations / create publisher links.
func (a *App) creatorHubRootBody(canFetch, canOverview bool, loading *ui.Signal[bool], errMsg *ui.Signal[string], pubs *ui.Signal[[]network.Publisher], quota *ui.Signal[*network.PublisherQuota], invites *ui.Signal[[]network.PublisherInvite], quotaInfoOpen *ui.Signal[bool], onRetry, onInvites, onCreate func()) {
	if !canFetch {
		a.creatorSignInEmpty()
		return
	}
	if canOverview {
		ui.Dynamic(func() {
			if q := quota.Get(); q != nil {
				a.creatorQuotaCard(q, quotaInfoOpen)
			}
		})
	}
	ui.DynamicOn(func() creatorHubRootKey {
		switch {
		case loading.Get():
			return creatorHubRootKey{state: "loading"}
		case errMsg.Get() != "":
			return creatorHubRootKey{state: "error", err: errMsg.Get()}
		}
		list := pubs.Get()
		if len(list) == 0 {
			return creatorHubRootKey{state: "empty"}
		}
		var b strings.Builder
		for _, pub := range list {
			b.WriteString(pub.Name)
			b.WriteByte(0x1f)
			b.WriteString(pub.DisplayName())
			b.WriteByte(0x1e)
		}
		return creatorHubRootKey{state: "list", pubs: b.String()}
	}, func(key creatorHubRootKey) {
		switch key.state {
		case "loading":
			iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 3})
		case "error":
			iui.EmptyState(iui.EmptyStateOptions{
				Icon:  iui.GlyphIcon(icons.MaterialWarning),
				Title: locales.PublisherLoadFailed(),
				Body:  key.err,
				Action: func() {
					iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
						Size:    iui.SizeSmall,
						OnClick: onRetry,
					})
				},
			})
		case "empty":
			card := ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Padding(20, 24), s.Gap(8),
				s.Radius(iui.RadiusCard), s.Background(iui.CardBg), s.Align(s.Center),
			))
			card.Children(func() {
				iui.GlyphIcon(icons.MaterialInfo).Element(28).Style(s.Of(s.Width(28), s.Height(28), s.TextColor(iui.Dim)))
				ui.Text(locales.CreatorHubUnselectedHint()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14), s.LineHeight(1.4),
					s.TextColor(iui.Dim), s.TextAlign(s.Center),
				))
			})
		default:
			list := pubs.Peek()
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(2))).Children(func() {
				for i := range list {
					pub := list[i]
					row := ui.ButtonBase().Label(pub.DisplayName()).Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill), s.MinHeight(60),
						s.Padding(8, 10), s.Gap(10), s.Align(s.Center),
						s.Radius(iui.RadiusControl), s.Background(iui.CardBg),
						s.Hover(s.Background(iui.CardBgHover)), s.Pressed(s.Background(iui.Base300)),
						cardMotion,
					))
					row.OnClick(func() { a.openCreatorHubPublisher(pub.Name) })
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
					})
				}
			})
		}
	})
	ui.Dynamic(func() {
		iui.GroupedList([]iui.GroupedListItem{
			{
				Icon:     iui.GlyphIcon(icons.MaterialMail),
				Title:    locales.PublisherCollabInvitation(),
				Subtitle: locales.PublisherCollabInvitationCount(len(invites.Get())),
				OnClick:  onInvites,
			},
			{
				Icon:     iui.GlyphIcon(icons.MaterialAdd),
				Title:    locales.CreatePublisher(),
				Subtitle: locales.CreatePublisherHint(),
				OnClick:  onCreate,
			},
		})
	})
}

// creatorQuotaCard renders the publisher quota card: used/total, the used
// label, an info toggle and the quota progress bar.
func (a *App) creatorQuotaCard(quota *network.PublisherQuota, infoOpen *ui.Signal[bool]) {
	ratio := 0.0
	if quota.Total > 0 {
		ratio = float64(quota.Used) / float64(quota.Total)
		if ratio < 0 {
			ratio = 0
		}
		if ratio > 1 {
			ratio = 1
		}
	}
	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(14, 16, 16, 16), s.Gap(6),
		s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
	))
	card.Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.End), s.Justify(s.SpaceBetween),
		)).Children(func() {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.End), s.Gap(2))).Children(func() {
				ui.Text(creatorCount(quota.Used)).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(28), s.FontWeight(s.Bold),
					s.TextColor(iui.BaseContent), s.SingleLine(true),
				))
				ui.Text(" / " + creatorCount(quota.Total)).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(16), s.TextColor(iui.Dim),
					s.PaddingBottom(3),
				))
			})
			infoBtn := ui.ButtonBase().Label(locales.PublisherQuotaSlotUsed()).Style(s.Of(
				s.Width(28), s.Height(28), s.Radius(14), s.Align(s.Center), s.Justify(s.Center),
				s.Background(s.Transparent), s.Hover(s.Background(iui.PillBg)),
				iui.ButtonMotion,
			))
			infoBtn.OnClick(func() { infoOpen.Set(!infoOpen.Peek()) })
			infoBtn.Children(func() {
				iui.GlyphIcon(icons.MaterialInfo).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Dim)))
			})
		})
		ui.Text(locales.PublisherQuotaSlotUsed()).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
		))
		ui.Dynamic(func() {
			if !infoOpen.Get() {
				return
			}
			hint := ui.Box().Style(s.Of(
				s.Width(s.Fill), s.Padding(10, 12), s.Radius(iui.RadiusChip),
				s.Background(iui.Base300),
			))
			hint.Children(func() {
				ui.Text(locales.PublisherQuotaInfoHint()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.LineHeight(1.4), s.TextColor(iui.Dim),
				))
			})
		})
		ui.ProgressBar(ratio).Style(s.Of(
			s.Width(s.Fill), s.Height(8), s.Radius(iui.RadiusCapsule),
			s.Background(iui.Base300), s.TextColor(iui.Primary),
		))
	})
}

// creatorHubSelectedBody renders the selected publisher's overview: stats,
// writing stats, rating and the nested page navigation groups.
func (a *App) creatorHubSelectedBody(c *ui.Context, canFetch, canOverview, canManage bool, stats *ui.Signal[*network.PublisherStats], contentStats *ui.Signal[*network.PublisherContentStats], rating *ui.Signal[*network.PublisherRatingOverview], features *ui.Signal[map[string]bool], featureSignals map[string]*ui.Signal[bool], featuresExpanded *ui.Signal[bool], featureBusy *ui.Signal[string], deleteOpen *ui.Signal[bool], actions creatorHubActions, toggleFeature func(flag string)) {
	if !canFetch {
		a.creatorSignInEmpty()
		return
	}
	ui.Dynamic(func() {
		if s := stats.Get(); s != nil {
			a.creatorStatsCard(s)
		}
	})
	if canOverview {
		ui.Dynamic(func() {
			if cs := contentStats.Get(); cs != nil {
				a.creatorContentStatsCard(c, cs)
			}
		})
		ui.Dynamic(func() {
			if r := rating.Get(); r != nil {
				a.creatorRatingCard(r)
			}
		})
	}
	iui.GroupedList([]iui.GroupedListItem{
		{Icon: iui.GlyphIcon(icons.MaterialStickyNote2), Title: locales.Stickers(), OnClick: actions.stickers},
		{Icon: iui.GlyphIcon(icons.MaterialDescription), Title: locales.PublisherPosts(), OnClick: actions.posts},
		{Icon: iui.GlyphIcon(icons.MaterialFolder), Title: locales.Collections(), OnClick: actions.collections},
		{Icon: iui.GlyphIcon(icons.MaterialChecklist), Title: locales.Surveys(), OnClick: actions.surveys},
		{Icon: iui.GlyphIcon(icons.MaterialSell), Title: locales.PublisherTags(), OnClick: actions.tags},
	})
	items := []iui.GroupedListItem{
		{Icon: iui.GlyphIcon(icons.MaterialGroup), Title: locales.PublisherMembers(), OnClick: actions.members},
		{Icon: iui.GlyphIcon(icons.MaterialPersonAdd), Title: locales.PublisherSubscribers(), OnClick: actions.subscribers},
	}
	if canOverview {
		items = append(items, iui.GroupedListItem{
			Icon:    iui.GlyphIcon(icons.MaterialBolt),
			Title:   locales.PublisherFeatures(),
			OnClick: func() { featuresExpanded.Set(!featuresExpanded.Peek()) },
			Trailing: func() {
				ui.Dynamic(func() {
					if featuresExpanded.Get() {
						iui.GlyphIcon(icons.MaterialKeyboardArrowUp).Element(18).Style(s.TextColor(iui.Faint), s.NoShrink(true))
					} else {
						iui.GlyphIcon(icons.MaterialChevronRight).Element(18).Style(s.TextColor(iui.Faint), s.NoShrink(true))
					}
				})
			},
		})
	}
	items = append(items, iui.GroupedListItem{
		Icon: iui.GlyphIcon(icons.MaterialEdit), Title: locales.EditPublisher(), OnClick: actions.edit,
	})
	if canOverview {
		items = append(items, iui.GroupedListItem{
			Icon: iui.GlyphIcon(icons.MaterialPublic), Title: locales.PublisherFediverse(), OnClick: actions.fediverse,
		})
	}
	items = append(items, iui.GroupedListItem{
		Icon: iui.FilledGlyphIcon(icons.MaterialVerified), Title: locales.VerifiedDomains(), OnClick: actions.domains,
	})
	if canManage {
		items = append(items, iui.GroupedListItem{
			Icon: iui.GlyphIcon(icons.MaterialDelete), Title: locales.DeletePublisher(), Danger: true,
			OnClick: func() { deleteOpen.Set(true) },
		})
	}
	iui.GroupedList(items)
	// The Features row expands inline to the two feature switches, as in
	// Solian's CreatorHubContentWidget ExpansionTile.
	ui.Dynamic(func() {
		if !featuresExpanded.Get() || !canOverview {
			return
		}
		card := ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Padding(2), s.Gap(2), s.Radius(iui.RadiusCard),
			s.Background(iui.CardBg),
		))
		card.Children(func() {
			a.creatorFeatureRows(features.Get(), featureSignals, featureBusy, toggleFeature)
		})
	})
}

// creatorStatsCard renders the selected publisher's public counters.
func (a *App) creatorStatsCard(stats *network.PublisherStats) {
	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(14, 16, 16, 16), s.Gap(12),
		s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
	))
	card.Children(func() {
		ui.Text(locales.CreatorHubOverview()).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
			s.TextColor(iui.BaseContent),
		))
		creatorMetricGrid([]creatorMetric{
			{icon: iui.GlyphIcon(icons.MaterialDescription), label: locales.PostsCreatedCount(), value: creatorCount(stats.PostsCreated)},
			{icon: iui.GlyphIcon(icons.MaterialStickyNote2), label: locales.StickerPacksCreatedCount(), value: creatorCount(stats.StickerPacksCreated)},
			{icon: iui.GlyphIcon(icons.MaterialStickyNote2), label: locales.StickersCreatedCount(), value: creatorCount(stats.StickersCreated)},
			{icon: iui.GlyphIcon(icons.MaterialThumbUp), label: locales.UpvoteReceived(), value: creatorCount(stats.UpvoteReceived)},
			{icon: iui.GlyphIcon(icons.MaterialThumbDown), label: locales.DownvoteReceived(), value: creatorCount(stats.DownvoteReceived)},
		}, 2)
	})
}

// creatorContentStatsCard renders the publisher's writing statistics and
// first/last posted timestamps.
func (a *App) creatorContentStatsCard(c *ui.Context, stats *network.PublisherContentStats) {
	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(14, 16, 16, 16), s.Gap(12),
		s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
	))
	card.Children(func() {
		ui.Text(locales.PublisherContentStats()).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
			s.TextColor(iui.BaseContent),
		))
		creatorMetricGrid([]creatorMetric{
			{icon: iui.GlyphIcon(icons.MaterialDescription), label: locales.PublisherContentStatsPosts(), value: creatorCount(stats.PostsCount)},
			{icon: iui.GlyphIcon(icons.MaterialDescription), label: locales.PublisherContentStatsWords(), value: creatorCount(stats.WordsCount)},
			{icon: iui.GlyphIcon(icons.MaterialFolder), label: locales.PublisherContentStatsAttachments(), value: creatorCount(stats.AttachmentsCount)},
			{icon: iui.GlyphIcon(icons.MaterialCalendarMonth), label: locales.PublisherContentStatsDaysPosted(), value: creatorCount(stats.DaysPostedCount)},
			{icon: iui.GlyphIcon(icons.MaterialLocalFireDepartment), label: locales.PublisherContentStatsLongestStreak(), value: creatorCount(stats.LongestStreakDays)},
		}, 2)
		if stats.FirstPostedAt != nil || stats.LastPostedAt != nil {
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(12),
			)).Children(func() {
				if stats.FirstPostedAt != nil {
					ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
						ui.Text(locales.PublisherContentStatsFirstPosted()).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(11), s.TextColor(iui.Dim),
						))
						ui.Text(absoluteTime(c.Locale(), *stats.FirstPostedAt)).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.BaseContent),
						))
					})
				}
				if stats.LastPostedAt != nil {
					ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2), s.Align(s.End))).Children(func() {
						ui.Text(locales.PublisherContentStatsLastPosted()).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(11), s.TextColor(iui.Dim), s.TextAlign(s.End),
						))
						ui.Text(absoluteTime(c.Locale(), *stats.LastPostedAt)).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.BaseContent), s.TextAlign(s.End),
						))
					})
				}
			})
		}
	})
}

// creatorRatingCard renders the publisher's leaderboard rating in its grade
// color.
func (a *App) creatorRatingCard(overview *network.PublisherRatingOverview) {
	bg := iui.Base300
	ink := iui.BaseContent
	switch overview.Grade {
	case "S++", "S+":
		bg = iui.Accent.Alpha(0.16)
		ink = iui.Accent
	case "S", "A++", "A+", "A", "A-":
		bg = iui.PrimaryContainer
		ink = iui.Primary
	case "B+", "B":
		bg = iui.Secondary.Alpha(0.16)
		ink = iui.Secondary
	case "D":
		bg = iui.Error.Alpha(0.14)
		ink = iui.Error
	}
	card := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(14, 16), s.Gap(12),
		s.Radius(iui.RadiusCard), s.Background(bg), s.Align(s.Center),
		s.Justify(s.SpaceBetween),
	))
	card.Children(func() {
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(6))).Children(func() {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6))).Children(func() {
				iui.GlyphIcon(icons.MaterialWorkspacePremium).Element(22).Style(s.Of(s.Width(22), s.Height(22), s.TextColor(ink), s.NoShrink(true)))
				ui.Text(overview.Grade).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(22), s.FontWeight(s.Bold),
					s.TextColor(ink), s.SingleLine(true),
				))
			})
			ui.Text(locales.RatingTooltip(creatorFloat1(overview.Rating))).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.TextColor(ink),
			))
		})
		ui.Column().Style(s.Of(s.Gap(2), s.Align(s.End), s.NoShrink(true))).Children(func() {
			ui.Text(creatorRatingValue(overview.Rating)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(28), s.FontWeight(s.Bold),
				s.TextColor(ink), s.SingleLine(true), s.TextAlign(s.End),
			))
			ui.Text(locales.RatingRank(strconv.Itoa(overview.Rank))).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(ink), s.TextAlign(s.End),
			))
			ui.Text(locales.RatingPercentile(creatorFloat1(overview.Percentile))).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(ink), s.TextAlign(s.End),
			))
		})
	})
}

// creatorMetric is one tile of a metric grid.
type creatorMetric struct {
	icon  iui.Icon
	label string
	value string
}

// creatorMetricGrid lays metrics out in rows of columns tiles.
func creatorMetricGrid(metrics []creatorMetric, columns int) {
	if columns <= 0 {
		columns = 2
	}
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
		for i := 0; i < len(metrics); i += columns {
			end := i + columns
			if end > len(metrics) {
				end = len(metrics)
			}
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Gap(8), s.Align(s.Stretch),
			)).Children(func() {
				for _, m := range metrics[i:end] {
					metric := m
					tile := ui.Column().Style(s.Of(
						s.Grow(1), s.MinWidth(0), s.Height(84), s.Padding(10, 12),
						s.Gap(4), s.Justify(s.SpaceBetween),
						s.Radius(iui.RadiusControl), s.Background(iui.Base300),
					))
					tile.Children(func() {
						ui.Row().Style(s.Of(
							s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(6),
						)).Children(func() {
							metric.icon.Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Primary), s.NoShrink(true)))
							ui.Text(metric.label).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim),
								s.SingleLine(true), s.Grow(1), s.MinWidth(0),
							))
						})
						ui.Text(metric.value).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(22), s.FontWeight(s.Bold),
							s.TextColor(iui.BaseContent), s.SingleLine(true),
						))
					})
				}
			})
		}
	})
}

// creatorFeatureRows renders the two publisher feature switch rows used by
// the inline Features expansion and the features dialog.
func (a *App) creatorFeatureRows(features map[string]bool, featureSignals map[string]*ui.Signal[bool], busy *ui.Signal[string], onToggle func(flag string)) {
	rows := []struct {
		flag, title, desc, hint string
	}{
		{
			network.PublisherFeatureFollowRequiresApproval,
			locales.PublisherFeatureFollowRequiresApproval(),
			locales.PublisherFeatureFollowRequiresApprovalDescription(),
			locales.PublisherFeatureFollowRequiresApprovalHint(),
		},
		{
			network.PublisherFeaturePostsRequireFollow,
			locales.PublisherFeaturePostsRequireFollow(),
			locales.PublisherFeaturePostsRequireFollowDescription(),
			locales.PublisherFeaturePostsRequireFollowHint(),
		},
	}
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(2))).Children(func() {
		for _, row := range rows {
			r := row
			cell := ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(10, 12), s.Gap(10),
				s.Align(s.Start), s.Justify(s.SpaceBetween),
			))
			cell.Children(func() {
				ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
					ui.Text(r.title).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
						s.TextColor(iui.BaseContent),
					))
					ui.Text(r.desc).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.LineHeight(1.4), s.TextColor(iui.Dim),
					))
					if !features[r.flag] {
						ui.Text(r.hint).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Bold),
							s.LineHeight(1.4), s.TextColor(iui.BaseContent),
						))
					}
				})
				sw := ui.Switch(featureSignals[r.flag], "")
				sw.Label(r.title)
				if busy.Peek() == r.flag {
					sw.Disabled(true)
				}
				sw.OnChange(func() { onToggle(r.flag) })
			})
		}
	})
}

func creatorCount(n int) string {
	if n >= 1000000 {
		return creatorFloat1(float64(n)/1000000) + "M"
	}
	if n >= 1000 {
		return creatorFloat1(float64(n)/1000) + "K"
	}
	return strconv.Itoa(n)
}

func creatorRatingValue(v float64) string {
	if v >= 1000000 {
		return creatorFloat1(v/1000000) + "M"
	}
	if v >= 1000 {
		return creatorFloat1(v/1000) + "K"
	}
	return strconv.FormatFloat(v, 'f', 0, 64)
}

func creatorFloat1(v float64) string {
	return strconv.FormatFloat(v, 'f', 1, 64)
}
