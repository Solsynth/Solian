package app

import (
	"context"
	"errors"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/i18n"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
	"src.solsynth.dev/islandui/iuf/ui/netimage"
)

// Tabs of the local publisher profile.
const (
	publisherTabPosts       = "posts"
	publisherTabCollections = "collections"
	publisherTabSurveys     = "surveys"
	publisherTabStickers    = "stickers"
	publisherTabAbout       = "about"
)

// fediverseActorPath is the deep link of a remote fediverse actor. It renders
// the same profile content as /publishers/{name}, resolved by actor id,
// username@instance handle, or local publisher name.
func fediverseActorPath(id string) string {
	return "/fediverse/actors/" + url.PathEscape(strings.TrimSpace(id))
}

// openPublisherProfile pushes the publisher profile page of name.
func (a *App) openPublisherProfile(name string) {
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	a.pushRoute(publisherPath(name))
}

// openFediverseActor pushes the fediverse actor deep link, which shares the
// publisher profile content.
func (a *App) openFediverseActor(id string) {
	id = strings.TrimSpace(id)
	if id == "" {
		return
	}
	a.pushRoute(fediverseActorPath(id))
}

// PublisherProfileSource optionally supplies a publisher's full profile and
// resolves remote fediverse actors. *network.Client implements it.
type PublisherProfileSource interface {
	GetPublisherProfile(ctx context.Context, name string) (network.PublisherProfile, error)
	GetFediverseActor(ctx context.Context, id string) (network.PublisherProfile, error)
}

// PublisherActivitySource optionally supplies the profile's activity widgets:
// counters, heatmap, members, and federation state.
type PublisherActivitySource interface {
	GetPublisherStats(ctx context.Context, name string) (network.PublisherStats, error)
	GetPublisherHeatmap(ctx context.Context, name string) (network.Heatmap, error)
	ListPublisherMembers(ctx context.Context, name string, offset, take int) ([]network.PublisherMember, int, error)
	GetPublisherFediverseStatus(ctx context.Context, name string) (network.FediverseStatus, error)
}

// PublisherSubscriptionSource optionally supplies the subscription status and
// follow actions of the signed-in account for a publisher.
type PublisherSubscriptionSource interface {
	GetPublisherSubscription(ctx context.Context, name string) (network.PublisherSubscriptionStatus, error)
	SubscribePublisher(ctx context.Context, name string) (network.PublisherSubscriptionStatus, error)
	UnsubscribePublisher(ctx context.Context, name string) (network.PublisherSubscriptionStatus, error)
	SetPublisherSubscriptionNotify(ctx context.Context, name string, notify bool) (network.PublisherSubscription, error)
}

// PublisherRelationshipSource optionally supplies and toggles the signed-in
// account's block and mute state on a publisher.
type PublisherRelationshipSource interface {
	GetPublisherRelationship(ctx context.Context, name string) (network.PublisherRelationship, error)
	BlockPublisher(ctx context.Context, name string) (network.PublisherRelationship, error)
	UnblockPublisher(ctx context.Context, name string) (network.PublisherRelationship, error)
	MutePublisher(ctx context.Context, name string) (network.PublisherRelationship, error)
	UnmutePublisher(ctx context.Context, name string) (network.PublisherRelationship, error)
}

// FediverseActorSource optionally supplies a remote actor's follow state,
// follow actions, and posts for the actor profile.
type FediverseActorSource interface {
	GetFediverseActorRelationship(ctx context.Context, id string) (network.FediverseActorRelationship, error)
	FollowFediverseActor(ctx context.Context, id string) error
	UnfollowFediverseActor(ctx context.Context, id string) error
	ListFediverseActorPosts(ctx context.Context, id string, offset, take int) (network.Page, error)
}

// publisherCollectionsSource lists a publisher's public collections.
type publisherCollectionsSource interface {
	ListPublisherCollections(ctx context.Context, publisher string) ([]network.PostCollection, error)
}

// publisherCollectionPostsSource lists the public posts of one collection.
type publisherCollectionPostsSource interface {
	ListCollectionPosts(ctx context.Context, publisher, slug string, offset, take int) (network.Page, error)
}

// publisherSurveyListSource lists the surveys of a publisher the signed-in
// account manages.
type publisherSurveyListSource interface {
	ListMySurveys(ctx context.Context, publisher string, offset, take int) (network.SurveyPage, error)
}

// publisherStickerPackSource lists a publisher's public sticker packs.
type publisherStickerPackSource interface {
	ListPublisherStickerPacks(ctx context.Context, pubName string, q network.StickerPackQuery) (network.StickerPackPage, error)
}

// Compile-time proof that the production client satisfies every profile source.
var (
	_ PublisherProfileSource         = (*network.Client)(nil)
	_ PublisherActivitySource        = (*network.Client)(nil)
	_ PublisherSubscriptionSource    = (*network.Client)(nil)
	_ PublisherRelationshipSource    = (*network.Client)(nil)
	_ FediverseActorSource           = (*network.Client)(nil)
	_ publisherCollectionsSource     = (*network.Client)(nil)
	_ publisherCollectionPostsSource = (*network.Client)(nil)
	_ publisherSurveyListSource      = (*network.Client)(nil)
	_ publisherStickerPackSource     = (*network.Client)(nil)
)

// publisherProfileCaps records which optional actions the app's source
// implements, so sections without a source stay hidden instead of failing.
type publisherProfileCaps struct {
	subscription bool
	fediverse    bool
	surveys      bool
	stickers     bool
}

// publisherProfileActions are the callbacks the profile widgets invoke.
type publisherProfileActions struct {
	signIn              func()
	loadProfile         func()
	loadPosts           func()
	loadMorePosts       func()
	loadCollections     func()
	loadSurveys         func()
	loadPacks           func()
	loadMorePacks       func()
	subscribe           func()
	unsubscribe         func()
	toggleNotify        func()
	toggleBlock         func()
	toggleMute          func()
	copyText            func(string)
	copyLink            func()
	openInBrowser       func()
	openAccount         func(string)
	openRealm           func(network.Realm)
	openCollection      func(network.PostCollection)
	retryCollectionPost func()
}

// publisherProfileState is the signals and callbacks one profile page shares
// between its header, heatmap, and tabs.
type publisherProfileState struct {
	profile                *ui.Signal[*network.PublisherProfile]
	profileLoading         *ui.Signal[bool]
	profileErr             *ui.Signal[string]
	posts                  *ui.Signal[[]network.Post]
	postsLoading           *ui.Signal[bool]
	postsErr               *ui.Signal[string]
	postsMore              *ui.Signal[bool]
	postsLoadingMore       *ui.Signal[bool]
	pinned                 *ui.Signal[[]network.Post]
	pinnedOpen             *ui.Signal[bool]
	heatmap                *ui.Signal[*network.Heatmap]
	heatmapSel             *ui.Signal[*network.HeatmapItem]
	stats                  *ui.Signal[*network.PublisherStats]
	membersCount           *ui.Signal[int]
	subStatus              *ui.Signal[*network.PublisherSubscriptionStatus]
	relationship           *ui.Signal[*network.PublisherRelationship]
	actorRel               *ui.Signal[*network.FediverseActorRelationship]
	fediStatus             *ui.Signal[*network.FediverseStatus]
	acting                 *ui.Signal[bool]
	collections            *ui.Signal[[]network.PostCollection]
	collectionsLoading     *ui.Signal[bool]
	collectionsErr         *ui.Signal[string]
	surveys                *ui.Signal[[]network.Survey]
	surveysLoading         *ui.Signal[bool]
	surveysErr             *ui.Signal[string]
	packs                  *ui.Signal[[]network.StickerPack]
	packsLoading           *ui.Signal[bool]
	packsErr               *ui.Signal[string]
	packsMore              *ui.Signal[bool]
	packsLoadingMore       *ui.Signal[bool]
	collectionTarget       *ui.Signal[*network.PostCollection]
	collectionPosts        *ui.Signal[[]network.Post]
	collectionPostsLoading *ui.Signal[bool]
	collectionPostsErr     *ui.Signal[string]
	activeTab              *ui.Signal[string]
	authed                 bool
	caps                   publisherProfileCaps
	act                    publisherProfileActions
}

// publisherProfilePage renders Solian's PublisherProfileScreen for a publisher
// the navigation carried. A nil or bare publisher (only its route name) is
// fetched by name.
func (a *App) publisherProfilePage(initial *network.Publisher, wide func() bool) {
	name := ""
	var seed *network.PublisherProfile
	if initial != nil {
		name = strings.TrimSpace(initial.Name)
		if publisherSeedComplete(initial) {
			seed = &network.PublisherProfile{Publisher: *initial}
		}
	}
	a.publisherProfileView(name, seed, wide)
}

// publisherProfilePageByName renders the profile at /publishers/{name} or the
// fediverse actor deep link /fediverse/actors/{id}, resolving name as a
// publisher name first and as an actor id or handle on a 404.
func (a *App) publisherProfilePageByName(name string, wide func() bool) {
	a.publisherProfileView(strings.TrimSpace(name), nil, wide)
}

// publisherSeedComplete reports whether a navigation's publisher carries the
// fields the profile header draws, rather than only its route name.
func publisherSeedComplete(p *network.Publisher) bool {
	return p != nil && (strings.TrimSpace(p.ID) != "" || strings.TrimSpace(p.Nick) != "" || strings.TrimSpace(p.Bio) != "")
}

// publisherActorID is the id actor endpoints take: the publisher id when the
// payload carries one, else the route's identifier.
func publisherActorID(prof network.PublisherProfile, fallback string) string {
	if id := strings.TrimSpace(prof.ID); id != "" {
		return id
	}
	return strings.TrimSpace(fallback)
}

// publisherAPIStatus is the HTTP status of an APIError in err, or 0.
func publisherAPIStatus(err error) int {
	var apiErr *network.APIError
	if errors.As(err, &apiErr) {
		return apiErr.Status
	}
	return 0
}

// fetchPublisherProfile fetches the full profile by name and, when the signed-in
// account may call the actor endpoints and the publisher lookup answers 404,
// resolves the name (or the seeded publisher's actor id) as a fediverse actor.
func (a *App) fetchPublisherProfile(ctx context.Context, src PublisherProfileSource, name, actorFallback string, authed bool) (network.PublisherProfile, error) {
	prof, err := src.GetPublisherProfile(ctx, name)
	if err == nil {
		return prof, nil
	}
	if !authed || publisherAPIStatus(err) != http.StatusNotFound {
		return network.PublisherProfile{}, err
	}
	if actor, actorErr := src.GetFediverseActor(ctx, name); actorErr == nil {
		return actor, nil
	}
	if actorFallback != "" && actorFallback != name {
		if actor, actorErr := src.GetFediverseActor(ctx, actorFallback); actorErr == nil {
			return actor, nil
		}
	}
	return network.PublisherProfile{}, err
}

// publisherProfileView builds the profile page for name. seed, when set, is a
// navigation-carried publisher whose fields fill the header until the full
// profile lands.
func (a *App) publisherProfileView(name string, seed *network.PublisherProfile, wide func() bool) {
	c := ui.Current()
	profileSrc, hasProfileSrc := a.session.source.(PublisherProfileSource)
	pubSrc, hasPubSrc := a.session.source.(PublisherSource)
	canLoadProfile := hasProfileSrc || hasPubSrc
	activitySrc, hasActivitySrc := a.session.source.(PublisherActivitySource)
	subsSrc, hasSubsSrc := a.session.source.(PublisherSubscriptionSource)
	relSrc, hasRelSrc := a.session.source.(PublisherRelationshipSource)
	fediSrc, hasFediSrc := a.session.source.(FediverseActorSource)
	collSrc, hasCollSrc := a.session.source.(publisherCollectionsSource)
	collPostsSrc, hasCollPostsSrc := a.session.source.(publisherCollectionPostsSource)
	surveySrc, hasSurveySrc := a.session.source.(publisherSurveyListSource)
	stickerSrc, hasStickerSrc := a.session.source.(publisherStickerPackSource)
	authed := strings.TrimSpace(a.session.token) != ""

	st := &publisherProfileState{
		profile:                ui.NewSignalFunc[*network.PublisherProfile](seed, nil),
		profileLoading:         ui.NewSignal(seed == nil && name != "" && canLoadProfile),
		profileErr:             ui.NewSignal(""),
		posts:                  ui.NewSignalFunc[[]network.Post](nil, nil),
		postsLoading:           ui.NewSignal(false),
		postsErr:               ui.NewSignal(""),
		postsMore:              ui.NewSignal(false),
		postsLoadingMore:       ui.NewSignal(false),
		pinned:                 ui.NewSignalFunc[[]network.Post](nil, nil),
		pinnedOpen:             ui.NewSignal(true),
		heatmap:                ui.NewSignalFunc[*network.Heatmap](nil, nil),
		heatmapSel:             ui.NewSignalFunc[*network.HeatmapItem](nil, nil),
		stats:                  ui.NewSignalFunc[*network.PublisherStats](nil, nil),
		membersCount:           ui.NewSignal(0),
		subStatus:              ui.NewSignalFunc[*network.PublisherSubscriptionStatus](nil, nil),
		relationship:           ui.NewSignalFunc[*network.PublisherRelationship](nil, nil),
		actorRel:               ui.NewSignalFunc[*network.FediverseActorRelationship](nil, nil),
		fediStatus:             ui.NewSignalFunc[*network.FediverseStatus](nil, nil),
		acting:                 ui.NewSignal(false),
		collections:            ui.NewSignalFunc[[]network.PostCollection](nil, nil),
		collectionsLoading:     ui.NewSignal(false),
		collectionsErr:         ui.NewSignal(""),
		surveys:                ui.NewSignalFunc[[]network.Survey](nil, nil),
		surveysLoading:         ui.NewSignal(false),
		surveysErr:             ui.NewSignal(""),
		packs:                  ui.NewSignalFunc[[]network.StickerPack](nil, nil),
		packsLoading:           ui.NewSignal(false),
		packsErr:               ui.NewSignal(""),
		packsMore:              ui.NewSignal(false),
		packsLoadingMore:       ui.NewSignal(false),
		collectionTarget:       ui.NewSignalFunc[*network.PostCollection](nil, nil),
		collectionPosts:        ui.NewSignalFunc[[]network.Post](nil, nil),
		collectionPostsLoading: ui.NewSignal(false),
		collectionPostsErr:     ui.NewSignal(""),
		authed:                 authed,
		caps: publisherProfileCaps{
			subscription: hasSubsSrc,
			fediverse:    hasFediSrc,
			surveys:      hasSurveySrc,
			stickers:     hasStickerSrc,
		},
	}

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	collectionOpen := ui.NewSignal(false)
	unsubOpen := ui.NewSignal(false)

	// ---- loaders -----------------------------------------------------------

	loadPosts := func() {
		prof := st.profile.Peek()
		if prof == nil {
			return
		}
		st.postsErr.Set("")
		if prof.IsFediverse() {
			actorID := publisherActorID(*prof, name)
			if !hasFediSrc || actorID == "" {
				st.postsLoading.Set(false)
				return
			}
			st.postsLoading.Set(true)
			go func() {
				page, err := fediSrc.ListFediverseActorPosts(ctx, actorID, 0, pageSize)
				c.Post(func() {
					st.postsLoading.Set(false)
					if err != nil {
						st.postsErr.Set(err.Error())
						return
					}
					st.posts.Set(page.Posts)
					st.postsMore.Set(len(page.Posts) > 0 && len(page.Posts) < page.Total)
				})
			}()
			return
		}
		pubName := strings.TrimSpace(prof.Name)
		if pubName == "" {
			st.postsLoading.Set(false)
			return
		}
		st.postsLoading.Set(true)
		go func() {
			page, err := a.session.source.ListPosts(ctx, network.Query{Publisher: pubName, Order: network.OrderLatest, Take: pageSize})
			c.Post(func() {
				st.postsLoading.Set(false)
				if err != nil {
					st.postsErr.Set(err.Error())
					return
				}
				st.posts.Set(page.Posts)
				st.postsMore.Set(len(page.Posts) > 0 && len(page.Posts) < page.Total)
			})
		}()
	}

	loadMorePosts := func() {
		if st.postsLoadingMore.Peek() || !st.postsMore.Peek() {
			return
		}
		prof := st.profile.Peek()
		if prof == nil {
			return
		}
		offset := len(st.posts.Peek())
		st.postsLoadingMore.Set(true)
		if prof.IsFediverse() {
			actorID := publisherActorID(*prof, name)
			if !hasFediSrc || actorID == "" {
				st.postsLoadingMore.Set(false)
				return
			}
			go func() {
				page, err := fediSrc.ListFediverseActorPosts(ctx, actorID, offset, pageSize)
				c.Post(func() {
					st.postsLoadingMore.Set(false)
					if err != nil {
						showSnackbar(c, err.Error())
						return
					}
					next := append(append([]network.Post(nil), st.posts.Peek()...), page.Posts...)
					st.posts.Set(next)
					st.postsMore.Set(len(page.Posts) > 0 && len(next) < page.Total)
				})
			}()
			return
		}
		pubName := strings.TrimSpace(prof.Name)
		if pubName == "" {
			st.postsLoadingMore.Set(false)
			return
		}
		go func() {
			page, err := a.session.source.ListPosts(ctx, network.Query{
				Publisher: pubName, Order: network.OrderLatest, Offset: offset, Take: pageSize,
			})
			c.Post(func() {
				st.postsLoadingMore.Set(false)
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				next := append(append([]network.Post(nil), st.posts.Peek()...), page.Posts...)
				st.posts.Set(next)
				st.postsMore.Set(len(page.Posts) > 0 && len(next) < page.Total)
			})
		}()
	}

	loadPinned := func(prof network.PublisherProfile) {
		if prof.IsFediverse() {
			return
		}
		pubName := strings.TrimSpace(prof.Name)
		if pubName == "" {
			return
		}
		pinnedTrue := true
		go func() {
			page, err := a.session.source.ListPosts(ctx, network.Query{
				Publisher: pubName, Pinned: &pinnedTrue, Order: network.OrderLatest, Take: 6,
			})
			if err == nil && len(page.Posts) > 0 {
				c.Post(func() { st.pinned.Set(page.Posts) })
			}
		}()
	}

	loadCollections := func() {
		if !hasCollSrc {
			return
		}
		prof := st.profile.Peek()
		if prof == nil || strings.TrimSpace(prof.Name) == "" {
			return
		}
		pubName := strings.TrimSpace(prof.Name)
		st.collectionsLoading.Set(true)
		st.collectionsErr.Set("")
		go func() {
			list, err := collSrc.ListPublisherCollections(ctx, pubName)
			c.Post(func() {
				st.collectionsLoading.Set(false)
				if err != nil {
					st.collectionsErr.Set(err.Error())
					return
				}
				st.collections.Set(list)
			})
		}()
	}

	loadSurveys := func() {
		if !hasSurveySrc || !authed {
			return
		}
		prof := st.profile.Peek()
		if prof == nil || prof.IsFediverse() || strings.TrimSpace(prof.Name) == "" {
			return
		}
		pubName := strings.TrimSpace(prof.Name)
		st.surveysLoading.Set(true)
		st.surveysErr.Set("")
		go func() {
			page, err := surveySrc.ListMySurveys(ctx, pubName, 0, pageSize)
			c.Post(func() {
				st.surveysLoading.Set(false)
				if err != nil {
					st.surveysErr.Set(err.Error())
					return
				}
				st.surveys.Set(page.Surveys)
			})
		}()
	}

	loadPacks := func() {
		if !hasStickerSrc {
			return
		}
		prof := st.profile.Peek()
		if prof == nil || prof.IsFediverse() || strings.TrimSpace(prof.Name) == "" {
			return
		}
		pubName := strings.TrimSpace(prof.Name)
		st.packsLoading.Set(true)
		st.packsErr.Set("")
		go func() {
			page, err := stickerSrc.ListPublisherStickerPacks(ctx, pubName, network.StickerPackQuery{Offset: 0, Take: pageSize})
			c.Post(func() {
				st.packsLoading.Set(false)
				if err != nil {
					st.packsErr.Set(err.Error())
					return
				}
				st.packs.Set(page.Packs)
				st.packsMore.Set(len(page.Packs) > 0 && len(page.Packs) < page.Total)
			})
		}()
	}

	loadMorePacks := func() {
		if st.packsLoadingMore.Peek() || !st.packsMore.Peek() || !hasStickerSrc {
			return
		}
		prof := st.profile.Peek()
		if prof == nil {
			return
		}
		pubName := strings.TrimSpace(prof.Name)
		if pubName == "" {
			return
		}
		offset := len(st.packs.Peek())
		st.packsLoadingMore.Set(true)
		go func() {
			page, err := stickerSrc.ListPublisherStickerPacks(ctx, pubName, network.StickerPackQuery{Offset: offset, Take: pageSize})
			c.Post(func() {
				st.packsLoadingMore.Set(false)
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				next := append(append([]network.StickerPack(nil), st.packs.Peek()...), page.Packs...)
				st.packs.Set(next)
				st.packsMore.Set(len(page.Packs) > 0 && len(next) < page.Total)
			})
		}()
	}

	loadActivity := func(prof network.PublisherProfile) {
		if !hasActivitySrc || prof.IsFediverse() {
			return
		}
		pubName := strings.TrimSpace(prof.Name)
		if pubName == "" {
			return
		}
		go func() {
			if hm, err := activitySrc.GetPublisherHeatmap(ctx, pubName); err == nil {
				c.Post(func() { st.heatmap.Set(&hm) })
			}
		}()
		go func() {
			if sv, err := activitySrc.GetPublisherStats(ctx, pubName); err == nil {
				c.Post(func() { st.stats.Set(&sv) })
			}
		}()
		go func() {
			if _, total, err := activitySrc.ListPublisherMembers(ctx, pubName, 0, 1); err == nil {
				c.Post(func() { st.membersCount.Set(total) })
			}
		}()
	}

	loadSubscription := func(prof network.PublisherProfile) {
		if !hasSubsSrc || !authed || prof.IsFediverse() || strings.TrimSpace(prof.Name) == "" {
			return
		}
		pubName := strings.TrimSpace(prof.Name)
		go func() {
			if status, err := subsSrc.GetPublisherSubscription(ctx, pubName); err == nil {
				c.Post(func() { st.subStatus.Set(&status) })
			}
		}()
	}

	loadRelationship := func(prof network.PublisherProfile) {
		if !hasRelSrc || !authed || prof.IsFediverse() || strings.TrimSpace(prof.Name) == "" {
			return
		}
		pubName := strings.TrimSpace(prof.Name)
		go func() {
			if rel, err := relSrc.GetPublisherRelationship(ctx, pubName); err == nil {
				c.Post(func() { st.relationship.Set(&rel) })
			}
		}()
	}

	loadFediverseStatus := func(prof network.PublisherProfile) {
		if !hasActivitySrc || !authed || prof.IsFediverse() || strings.TrimSpace(prof.Name) == "" {
			return
		}
		pubName := strings.TrimSpace(prof.Name)
		go func() {
			if status, err := activitySrc.GetPublisherFediverseStatus(ctx, pubName); err == nil {
				c.Post(func() { st.fediStatus.Set(&status) })
			}
		}()
	}

	loadActorRelationship := func(prof network.PublisherProfile) {
		if !hasFediSrc || !authed || !prof.IsFediverse() {
			return
		}
		actorID := publisherActorID(prof, name)
		if actorID == "" {
			return
		}
		go func() {
			if rel, err := fediSrc.GetFediverseActorRelationship(ctx, actorID); err == nil {
				c.Post(func() { st.actorRel.Set(&rel) })
			}
		}()
	}

	loadInteraction := func(prof network.PublisherProfile) {
		if prof.IsFediverse() {
			loadActorRelationship(prof)
			return
		}
		loadSubscription(prof)
		loadRelationship(prof)
		loadFediverseStatus(prof)
	}

	seedActorID := ""
	if seed != nil {
		seedActorID = strings.TrimSpace(seed.ID)
	}
	var loadProfile func()
	loadProfile = func() {
		if !canLoadProfile || name == "" {
			st.profileLoading.Set(false)
			return
		}
		st.profileLoading.Set(true)
		st.profileErr.Set("")
		go func() {
			var (
				prof network.PublisherProfile
				err  error
			)
			if hasProfileSrc {
				prof, err = a.fetchPublisherProfile(ctx, profileSrc, name, seedActorID, authed)
			} else {
				var pub network.Publisher
				pub, err = pubSrc.GetPublisher(ctx, name)
				prof = network.PublisherProfile{Publisher: pub}
			}
			c.Post(func() {
				st.profileLoading.Set(false)
				if err != nil {
					st.profileErr.Set(err.Error())
					// A seeded publisher still fills the page; load what the
					// route name alone allows and keep the error visible.
					if seeded := st.profile.Peek(); seeded != nil {
						loadPosts()
						loadPinned(*seeded)
						loadCollections()
						loadPacks()
						loadSurveys()
						loadActivity(*seeded)
						loadInteraction(*seeded)
					}
					return
				}
				st.profile.Set(&prof)
				loadPosts()
				loadPinned(prof)
				loadCollections()
				loadPacks()
				loadSurveys()
				loadActivity(prof)
				loadInteraction(prof)
			})
		}()
	}

	// ---- collection posts --------------------------------------------------

	loadCollectionPosts := func(slug string) {
		if !hasCollPostsSrc {
			return
		}
		prof := st.profile.Peek()
		if prof == nil {
			return
		}
		pubName := strings.TrimSpace(prof.Name)
		slug = strings.TrimSpace(slug)
		if pubName == "" || slug == "" {
			return
		}
		st.collectionPostsErr.Set("")
		st.collectionPostsLoading.Set(true)
		go func() {
			page, err := collPostsSrc.ListCollectionPosts(ctx, pubName, slug, 0, pageSize)
			c.Post(func() {
				st.collectionPostsLoading.Set(false)
				if err != nil {
					st.collectionPostsErr.Set(err.Error())
					return
				}
				st.collectionPosts.Set(page.Posts)
			})
		}()
	}

	openCollection := func(col network.PostCollection) {
		cp := col
		st.collectionTarget.Set(&cp)
		st.collectionPosts.Set(nil)
		st.collectionPostsErr.Set("")
		collectionOpen.Set(true)
		loadCollectionPosts(cp.Slug)
	}

	// ---- actions -----------------------------------------------------------

	profileLink := func() string {
		if prof := st.profile.Peek(); prof != nil {
			if link := prof.WebURL(); link != "" {
				return link
			}
		}
		if name == "" {
			return ""
		}
		return network.PublisherWebURL(name)
	}

	copyText := func(value string) {
		value = strings.TrimSpace(value)
		if value == "" {
			return
		}
		c.WriteClipboard(value)
		showSnackbar(c, locales.Copied())
	}

	subscribe := func() {
		prof := st.profile.Peek()
		if prof == nil || st.acting.Peek() {
			return
		}
		if !authed {
			a.openLogin()
			return
		}
		if prof.IsFediverse() {
			actorID := publisherActorID(*prof, name)
			if !hasFediSrc || actorID == "" {
				return
			}
			st.acting.Set(true)
			go func() {
				err := fediSrc.FollowFediverseActor(ctx, actorID)
				c.Post(func() {
					st.acting.Set(false)
					if err != nil {
						showSnackbar(c, err.Error())
						return
					}
					loadActorRelationship(*prof)
				})
			}()
			return
		}
		pubName := strings.TrimSpace(prof.Name)
		if !hasSubsSrc || pubName == "" {
			return
		}
		st.acting.Set(true)
		go func() {
			status, err := subsSrc.SubscribePublisher(ctx, pubName)
			c.Post(func() {
				st.acting.Set(false)
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				st.subStatus.Set(&status)
			})
		}()
	}

	performUnsubscribe := func() {
		prof := st.profile.Peek()
		if prof == nil || st.acting.Peek() || !authed {
			return
		}
		if prof.IsFediverse() {
			actorID := publisherActorID(*prof, name)
			if !hasFediSrc || actorID == "" {
				return
			}
			st.acting.Set(true)
			go func() {
				err := fediSrc.UnfollowFediverseActor(ctx, actorID)
				c.Post(func() {
					st.acting.Set(false)
					if err != nil {
						showSnackbar(c, err.Error())
						return
					}
					loadActorRelationship(*prof)
				})
			}()
			return
		}
		pubName := strings.TrimSpace(prof.Name)
		if !hasSubsSrc || pubName == "" {
			return
		}
		st.acting.Set(true)
		go func() {
			status, err := subsSrc.UnsubscribePublisher(ctx, pubName)
			c.Post(func() {
				st.acting.Set(false)
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				st.subStatus.Set(&status)
			})
		}()
	}

	toggleNotify := func() {
		prof := st.profile.Peek()
		if prof == nil || st.acting.Peek() || !authed || !hasSubsSrc {
			return
		}
		cur := st.subStatus.Peek()
		pubName := strings.TrimSpace(prof.Name)
		if cur == nil || pubName == "" {
			return
		}
		next := !cur.NotifyEnabled()
		st.acting.Set(true)
		go func() {
			sub, err := subsSrc.SetPublisherSubscriptionNotify(ctx, pubName, next)
			c.Post(func() {
				st.acting.Set(false)
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				if cur := st.subStatus.Peek(); cur != nil {
					updated := *cur
					cp := sub
					updated.Subscription = &cp
					updated.Notify = sub.Notify
					st.subStatus.Set(&updated)
				}
			})
		}()
	}

	toggleRelation := func(block bool) {
		prof := st.profile.Peek()
		if prof == nil || st.acting.Peek() {
			return
		}
		if !authed {
			a.openLogin()
			return
		}
		if !hasRelSrc {
			return
		}
		pubName := strings.TrimSpace(prof.Name)
		if pubName == "" {
			return
		}
		rel := st.relationship.Peek()
		var apply func(context.Context, string) (network.PublisherRelationship, error)
		if block {
			if rel != nil && rel.IsBlocking {
				apply = relSrc.UnblockPublisher
			} else {
				apply = relSrc.BlockPublisher
			}
		} else {
			if rel != nil && rel.IsMuting {
				apply = relSrc.UnmutePublisher
			} else {
				apply = relSrc.MutePublisher
			}
		}
		st.acting.Set(true)
		go func() {
			updated, err := apply(ctx, pubName)
			c.Post(func() {
				st.acting.Set(false)
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				st.relationship.Set(&updated)
			})
		}()
	}

	st.act = publisherProfileActions{
		signIn:          a.openLogin,
		loadProfile:     loadProfile,
		loadPosts:       loadPosts,
		loadMorePosts:   loadMorePosts,
		loadCollections: loadCollections,
		loadSurveys:     loadSurveys,
		loadPacks:       loadPacks,
		loadMorePacks:   loadMorePacks,
		subscribe:       subscribe,
		unsubscribe:     func() { unsubOpen.Set(true) },
		toggleNotify:    toggleNotify,
		toggleBlock:     func() { toggleRelation(true) },
		toggleMute:      func() { toggleRelation(false) },
		copyText:        copyText,
		copyLink:        func() { copyText(profileLink()) },
		openInBrowser: func() {
			if link := profileLink(); link != "" {
				c.OpenURL(link)
			}
		},
		openAccount:    a.openAccount,
		openRealm:      a.openRealm,
		openCollection: openCollection,
		retryCollectionPost: func() {
			if col := st.collectionTarget.Peek(); col != nil {
				loadCollectionPosts(col.Slug)
			}
		},
	}

	if name != "" && canLoadProfile {
		loadProfile()
	}

	title := strings.TrimSpace(name)
	if seed != nil {
		title = seed.DisplayName()
	}
	if title == "" {
		title = locales.Publishers()
	}
	st.activeTab = ui.NewSignal(publisherTabPosts)

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(title, iui.GlyphIcon(icons.MaterialPerson), func() {
			a.publisherProfileHeaderMenu(st)
		})
		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)))
		host.Children(func() {
			sv := iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.Base100}, func() {
				ui.Dynamic(func() {
					prof := st.profile.Get()
					if prof == nil {
						a.publisherProfileEmptyBody(st)
						return
					}
					if wide() {
						// Wide layout: tabs and posts on the left, the header
						// card and activity widgets on the right.
						ui.Box().Style(s.Of(
							s.Width(s.Fill), s.Padding(4, 16, 32, 16), s.Align(s.Center),
						)).Children(func() {
							ui.Row().Style(s.Of(
								s.Direction(s.Horizontal), s.Width(s.Fill), s.MaxWidth(1200),
								s.Align(s.Start), s.Gap(16),
							)).Children(func() {
								ui.Box().Style(s.Of(s.Grow(4), s.Basis(0), s.MinWidth(0))).Children(func() {
									a.publisherProfileMain(st, *prof)
								})
								ui.Box().Style(s.Of(s.Grow(3), s.Basis(0), s.MinWidth(0))).Children(func() {
									a.publisherProfileSidebar(st)
								})
							})
						})
						return
					}
					ui.Box().Style(s.Of(
						s.Width(s.Fill), s.Padding(4, 12, 32, 12), s.Align(s.Center),
					)).Children(func() {
						ui.Column().Style(s.Of(
							s.Width(s.Fill), s.MaxWidth(feedColumnMaxWidth), s.Gap(12),
						)).Children(func() {
							a.publisherProfileSidebar(st)
							a.publisherProfileMain(st, *prof)
						})
					})
				})
			})
			sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
		})
	})

	// Collection detail sheet and the unsubscribe confirmation layer.
	a.publisherCollectionDialog(st, collectionOpen)
	iui.ConfirmAction(unsubOpen, iui.ConfirmOptions{
		Title:       locales.PublisherUnsubscribeConfirmTitle(),
		Body:        locales.PublisherUnsubscribeConfirmHint(),
		Action:      locales.PublisherUnsubscribe(),
		CancelLabel: locales.Cancel(),
		Tone:        iui.ToneDanger,
		OnConfirm: func() {
			unsubOpen.Set(false)
			performUnsubscribe()
		},
	})
}

// publisherProfileEmptyBody is the loading skeleton or the failed state shown
// while no profile is loaded yet.
func (a *App) publisherProfileEmptyBody(st *publisherProfileState) {
	if st.profileLoading.Get() {
		ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Padding(16, 16, 32, 16))).Children(func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.MaxWidth(feedColumnMaxWidth))).Children(func() {
				iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 4})
			})
		})
		return
	}
	msg := st.profileErr.Get()
	if msg == "" {
		msg = locales.PublisherLoadFailed()
	}
	iui.EmptyState(iui.EmptyStateOptions{
		Icon:  iui.GlyphIcon(icons.MaterialWarning),
		Title: locales.PublisherLoadFailed(),
		Body:  msg,
		Action: func() {
			iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{Size: iui.SizeSmall, OnClick: st.act.loadProfile})
		},
	})
}

// publisherProfileSidebar draws the header card and its activity widgets.
func (a *App) publisherProfileSidebar(st *publisherProfileState) {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(12))).Children(func() {
		ui.Dynamic(func() {
			if st.profile.Get() == nil {
				return
			}
			msg := st.profileErr.Get()
			if msg == "" {
				return
			}
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6))).Children(func() {
				iui.Note(iui.ToneWarning, msg)
				retry := iui.Button(locales.Retry(), iui.ButtonOptions{
					Kind: iui.KindQuiet, Size: iui.SizeSmall, OnClick: st.act.loadProfile,
				})
				retry.Style(s.Of(s.Align(s.Start)))
			})
		})
		a.publisherProfileHeader(st)
		a.publisherProfileHeatmap(st)
		a.publisherProfileFediverseInfo(st)
	})
}

// publisherProfileMain draws the tabs and active tab, or the actor timeline for
// a mirrored remote actor (which has no local publishing tabs).
func (a *App) publisherProfileMain(st *publisherProfileState, prof network.PublisherProfile) {
	if prof.IsFediverse() {
		a.publisherProfilePostsTab(st)
		return
	}
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(12))).Children(func() {
		a.publisherProfileTabs(st)
		a.publisherProfileTabContent(st)
	})
}

// publisherProfileHeaderMenu is the page's overflow menu: refresh, copy link,
// open in browser, and the block/mute toggles of the signed-in account.
func (a *App) publisherProfileHeaderMenu(st *publisherProfileState) {
	btn := ui.ButtonBase().Label(locales.MoreOptions()).Tooltip(locales.MoreOptions()).Style(s.Of(
		s.Width(40), s.Height(40), s.NoShrink(true), s.Radius(20),
		s.Align(s.Center), s.Justify(s.Center),
		s.Background(s.Transparent), s.TextColor(iui.BaseContent),
		s.Hover(s.Background(iui.PillBg)), s.Pressed(s.Background(iui.Base300)),
		headerMotion,
	))
	btn.Menu(func(m *ui.Menu) {
		m.Item(locales.Refresh()).OnClick(st.act.loadProfile)
		m.Separator()
		m.Item(locales.CopyLink()).OnClick(st.act.copyLink)
		m.Item(locales.OpenInBrowser()).OnClick(st.act.openInBrowser)
		prof := st.profile.Peek()
		if prof == nil || strings.TrimSpace(prof.Name) == "" {
			return
		}
		rel := st.relationship.Peek()
		m.Separator()
		if rel != nil && rel.IsBlocking {
			m.Item(locales.UnblockUser()).OnClick(st.act.toggleBlock)
		} else {
			m.Item(locales.BlockUser()).OnClick(st.act.toggleBlock)
		}
		if rel != nil && rel.IsMuting {
			m.Item(locales.UnmuteUser()).OnClick(st.act.toggleMute)
		} else {
			m.Item(locales.MuteUser()).OnClick(st.act.toggleMute)
		}
	})
	btn.Children(func() {
		iui.GlyphIcon(icons.MaterialMoreVert).Element(21).Style(s.Of(s.Width(21), s.Height(21), s.TextColor(iui.BaseContent)))
	})
}

// publisherOriginChipStyle is the pill of an origin chip (the account owning a
// publisher, its realm, or the home instance of a remote actor).
var publisherOriginChipStyle = s.Of(
	s.Direction(s.Horizontal), s.Width(s.Fit), s.Align(s.Center), s.Gap(5),
	s.Padding(3, 10), s.Radius(iui.RadiusCapsule), s.Background(iui.PillBg.Alpha(0.75)),
	s.Hover(s.Background(iui.Base300)), cardMotion,
)

// publisherProfileHeader draws the profile header card: banner, avatar, name
// with verification and bot badges, handle chip, origin chips, subscriber and
// member counts, the subscribe/follow row, and the bio.
func (a *App) publisherProfileHeader(st *publisherProfileState) {
	ui.Dynamic(func() {
		prof := st.profile.Get()
		if prof == nil {
			return
		}
		card := ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg), s.Overflow(s.Clip),
		))
		card.Children(func() {
			if prof.Background != nil {
				if bgURL := network.FileURL(a.session.server, prof.Background.ID, prof.Background.URL); bgURL != "" {
					img := netimage.Image(bgURL, netimage.Options{
						Placeholder: iui.Base300, Fit: ui.Cover, MaxSide: 1200,
					})
					img.Style(s.Of(s.Width(s.Fill), s.Height(140)))
				}
			}
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(16), s.Gap(10))).Children(func() {
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(12),
				)).Children(func() {
					a.publisherProfileAvatar(*prof, 56)
					ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(5))).Children(func() {
						ui.Row().Style(s.Of(
							s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.MinWidth(0),
						)).Children(func() {
							ui.Text(prof.DisplayName()).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(18), s.FontWeight(s.Bold),
								s.TextColor(iui.BaseContent), s.SingleLine(true), s.Grow(1), s.MinWidth(0),
							))
							if ver := prof.Verification; ver != nil {
								mark := strings.TrimSpace(ver.Title)
								if mark == "" {
									mark = strings.TrimSpace(ver.Description)
								}
								badge := iui.FilledGlyphIcon(icons.MaterialVerified).Element(17)
								badge.Style(s.Of(s.Width(17), s.Height(17), s.TextColor(iui.Primary), s.NoShrink(true)))
								if mark != "" {
									badge.Tooltip(mark)
								}
							}
							if prof.Actor != nil && prof.Actor.IsBot {
								ui.Box().Style(s.Of(
									s.Padding(1, 6), s.Radius(iui.RadiusChip), s.Background(iui.PrimarySoft),
								)).Children(func() {
									ui.Text("BOT").Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(iui.Primary),
									))
								})
							}
							if prof.Gatekept() {
								lock := iui.GlyphIcon(icons.MaterialLock).Element(15)
								lock.Style(s.Of(s.Width(15), s.Height(15), s.TextColor(iui.Warning), s.NoShrink(true)))
								lock.Tooltip(locales.PublisherFollowRequiresApprovalHint())
							}
						})
						if handle := prof.Handle(); handle != "" {
							chip := ui.ButtonBase().Label(handle).Tooltip(locales.CopyToClipboardTooltip()).Style(s.Of(
								s.Direction(s.Horizontal), s.Width(s.Fit), s.Align(s.Center), s.Gap(5),
								s.Padding(2, 8), s.Radius(iui.RadiusCapsule), s.Background(iui.PillBg.Alpha(0.75)),
								s.Hover(s.Background(iui.Base300)), cardMotion,
							))
							chip.OnClick(func() { st.act.copyText(handle) })
							chip.Children(func() {
								ui.Text(handle).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
								))
								iui.GlyphIcon(icons.MaterialContentCopy).Element(12).Style(s.Of(s.Width(12), s.Height(12), s.TextColor(iui.Faint), s.NoShrink(true)))
							})
						}
					})
				})
				a.publisherProfileOriginChips(st, *prof)
				ui.Dynamic(func() {
					chips := publisherProfileStatChips(st, *prof)
					if len(chips) == 0 {
						return
					}
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.GapX(6), s.GapY(6),
					)).Children(func() {
						for _, label := range chips {
							iui.Chip(label)
						}
					})
				})
				ui.Dynamic(func() {
					a.publisherProfileActionRow(st, *prof)
				})
				if bio := publisherBioText(*prof); bio != "" {
					a.markdownContent(bio)
				}
			})
		})
	})
}

// publisherProfileAvatar draws the publisher's picture in a round frame, or a
// rounded square for organization publishers.
func (a *App) publisherProfileAvatar(prof network.PublisherProfile, size float32) {
	box := ui.Box().Style(s.Of(
		s.Width(size), s.Height(size), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center),
		s.Background(iui.Base300.Alpha(0.60)), s.Overflow(s.Clip),
	))
	if prof.IsOrganization() {
		box.Style(s.Radius(iui.RadiusControl))
	} else {
		box.Style(s.Radius(size / 2))
	}
	box.Children(func() {
		remoteAvatar(prof.DisplayName(), network.PublisherAvatarURL(a.session.server, &prof.Publisher), iui.AvatarOptions{
			Size: iui.AvatarLg, Square: prof.IsOrganization(),
		})
	})
}

// publisherProfileOriginChips draws the rows naming where the publisher comes
// from: the owning account, its realm, or a remote actor's home instance.
func (a *App) publisherProfileOriginChips(st *publisherProfileState, prof network.PublisherProfile) {
	instance := ""
	account := ""
	if prof.IsFediverse() {
		instance = prof.Domain()
	} else {
		account = prof.AccountName()
	}
	realmSlug := ""
	if prof.Realm != nil {
		realmSlug = strings.TrimSpace(prof.Realm.Slug)
	}
	if instance == "" && account == "" && realmSlug == "" {
		return
	}
	row := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.GapX(6), s.GapY(6),
	))
	row.Children(func() {
		if instance != "" {
			text := locales.PublisherBelongsToInstance(instance)
			chip := ui.ButtonBase().Label(text).Style(publisherOriginChipStyle)
			chip.OnClick(func() { ui.Current().OpenURL("https://" + instance) })
			chip.Children(func() {
				iui.GlyphIcon(icons.MaterialPublic).Element(15).Style(s.Of(s.Width(15), s.Height(15), s.TextColor(iui.Dim), s.NoShrink(true)))
				ui.Text(text).Style(s.Of(s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true)))
			})
		}
		if account != "" {
			text := locales.PublisherBelongsTo("@" + account)
			chip := ui.ButtonBase().Label(text).Style(publisherOriginChipStyle)
			chip.OnClick(func() { st.act.openAccount(account) })
			chip.Children(func() {
				iui.GlyphIcon(icons.MaterialPerson).Element(15).Style(s.Of(s.Width(15), s.Height(15), s.TextColor(iui.Dim), s.NoShrink(true)))
				ui.Text(text).Style(s.Of(s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true)))
			})
		}
		if prof.Realm != nil && realmSlug != "" {
			realm := *prof.Realm
			text := locales.PublisherBelongsToRealm(realm.DisplayName())
			chip := ui.ButtonBase().Label(text).Style(publisherOriginChipStyle)
			chip.OnClick(func() { st.act.openRealm(realm) })
			chip.Children(func() {
				iui.GlyphIcon(icons.MaterialGroup).Element(15).Style(s.Of(s.Width(15), s.Height(15), s.TextColor(iui.Dim), s.NoShrink(true)))
				ui.Text(text).Style(s.Of(s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true)))
			})
		}
	})
}

// publisherProfileStatChips lists the subscriber, member, and post counts the
// header shows for the loaded profile.
func publisherProfileStatChips(st *publisherProfileState, prof network.PublisherProfile) []string {
	chips := make([]string, 0, 4)
	if prof.IsFediverse() {
		if prof.Actor != nil {
			chips = append(chips, locales.PublisherFediverseFollowers(prof.Actor.FollowersCount))
			if prof.Actor.PostCount > 0 {
				chips = append(chips, locales.PostCount(prof.Actor.PostCount))
			}
		}
		return chips
	}
	if stats := st.stats.Get(); stats != nil {
		chips = append(chips, locales.PublisherSubscribersCount(stats.SubscribersCount))
		if stats.PostsCreated > 0 {
			chips = append(chips, locales.PostCount(stats.PostsCreated))
		}
	}
	if n := st.membersCount.Get(); n > 0 {
		chips = append(chips, locales.PublisherMembersCount(n))
	}
	return chips
}

// publisherProfileActionRow draws the profile's primary action: subscribe or
// follow, with the notification toggle when following, a pending follow state,
// or the sign-in prompt when signed out.
func (a *App) publisherProfileActionRow(st *publisherProfileState, prof network.PublisherProfile) {
	acting := st.acting.Get()
	if !st.authed {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
		)).Children(func() {
			iui.Button(locales.SignIn(), iui.ButtonOptions{
				Kind: iui.KindPrimary, Size: iui.SizeSmall, OnClick: st.act.signIn,
			})
			ui.Text(locales.PublisherSignInToSubscribe()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim), s.Grow(1), s.MinWidth(0),
			))
		})
		return
	}
	if prof.IsFediverse() {
		if !st.caps.fediverse {
			return
		}
		rel := st.actorRel.Get()
		following := rel != nil && rel.IsFollowing
		pending := rel != nil && rel.IsPending && !following
		switch {
		case pending:
			iui.Button(locales.PublisherFollowPending(), iui.ButtonOptions{
				Kind: iui.KindOutline, Size: iui.SizeSmall, Disabled: acting, OnClick: st.act.unsubscribe,
			})
		case following:
			iui.Button(locales.PublisherUnfollow(), iui.ButtonOptions{
				Kind: iui.KindOutline, Size: iui.SizeSmall, Disabled: acting, OnClick: st.act.unsubscribe,
			})
		default:
			iui.Button(locales.PublisherFollow(), iui.ButtonOptions{
				Kind: iui.KindPrimary, Size: iui.SizeSmall, Disabled: acting, OnClick: st.act.subscribe,
			})
		}
		return
	}
	if !st.caps.subscription {
		return
	}
	status := st.subStatus.Get()
	switch {
	case status != nil && status.Pending():
		iui.Button(locales.PublisherFollowPending(), iui.ButtonOptions{
			Kind: iui.KindOutline, Size: iui.SizeSmall, Disabled: acting, OnClick: st.act.unsubscribe,
		})
	case status != nil && status.Following():
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
		)).Children(func() {
			iui.Button(locales.PublisherUnsubscribe(), iui.ButtonOptions{
				Kind: iui.KindOutline, Size: iui.SizeSmall, Disabled: acting, OnClick: st.act.unsubscribe,
			})
			label := locales.NotificationsEnabled()
			icon := iui.GlyphIcon(icons.MaterialNotifications)
			if !status.NotifyEnabled() {
				label = locales.NotificationsDisabled()
				icon = iui.GlyphIcon(icons.MaterialNotificationsOff)
			}
			iui.IconButton(label, icon, iui.ButtonOptions{
				Kind: iui.KindQuiet, Size: iui.SizeSmall, Disabled: acting, Tooltip: label, OnClick: st.act.toggleNotify,
			})
		})
	default:
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(4))).Children(func() {
			iui.Button(locales.PublisherSubscribe(), iui.ButtonOptions{
				Kind: iui.KindPrimary, Size: iui.SizeSmall, Disabled: acting, OnClick: st.act.subscribe,
			})
			if prof.Gatekept() {
				ui.Text(locales.PublisherFollowRequiresApprovalHint()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.LineHeight(1.4), s.TextColor(iui.Dim),
				))
			}
		})
	}
}

var (
	publisherHTMLTagPattern = regexp.MustCompile(`(?s)<[^>]*>`)
	publisherHrefPattern    = regexp.MustCompile(`href="([^"]*)"`)
)

// publisherBioText is the publisher's biography as the profile shows it:
// ActivityPub summaries are HTML, so their tags are stripped to plain text.
func publisherBioText(prof network.PublisherProfile) string {
	bio := strings.TrimSpace(prof.Bio)
	if bio == "" {
		bio = strings.TrimSpace(prof.Description)
	}
	if prof.IsFediverse() && strings.Contains(bio, "<") {
		bio = publisherHTMLToText(bio)
	}
	return bio
}

// publisherHTMLToText turns an ActivityPub HTML fragment into plain text.
func publisherHTMLToText(raw string) string {
	replaced := strings.NewReplacer(
		"<br>", "\n", "<br/>", "\n", "<br />", "\n", "</p>", "\n\n",
	).Replace(raw)
	text := publisherHTMLTagPattern.ReplaceAllString(replaced, "")
	return strings.TrimSpace(html.UnescapeString(text))
}

// publisherHeatmapDays is the length of the profile's activity grid: a quarter
// of a year, legible in both the narrow column and the wide sidebar.
const publisherHeatmapDays = 90

// publisherHeatmapColor maps a day's count to its cell color.
func publisherHeatmapColor(count, max int) s.Color {
	if count <= 0 {
		return iui.Base300.Alpha(0.60)
	}
	if max < 1 {
		max = 1
	}
	return iui.Success.Alpha(0.25 + 0.75*(float32(count)/float32(max)))
}

// publisherProfileHeatmap draws the publisher's activity heatmap once it
// loads. Remote actors have no local publishing activity, so the card stays
// hidden for them.
func (a *App) publisherProfileHeatmap(st *publisherProfileState) {
	ui.Dynamic(func() {
		prof := st.profile.Get()
		if prof == nil || prof.IsFediverse() {
			return
		}
		hm := st.heatmap.Get()
		if hm == nil || len(hm.Items) == 0 {
			return
		}
		a.publisherProfileHeatmapCard(st, *hm)
	})
}

func (a *App) publisherProfileHeatmapCard(st *publisherProfileState, hm network.Heatmap) {
	c := ui.Current()
	locale := c.Locale()
	now := c.Now()
	endDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	startDay := endDay.AddDate(0, 0, -(publisherHeatmapDays - 1))
	gridStart := startDay.AddDate(0, 0, -((int(startDay.Weekday()) + 6) % 7))
	weekCount := int(endDay.Sub(gridStart).Hours()/24)/7 + 1
	weeks := make([]time.Time, weekCount)
	for i := range weeks {
		weeks[i] = gridStart.AddDate(0, 0, i*7)
	}
	counts := make(map[string]int, len(hm.Items))
	maxCount := 1
	for _, item := range hm.Items {
		counts[item.Date.UTC().Format("2006-01-02")] = item.Count
		if item.Count > maxCount {
			maxCount = item.Count
		}
	}
	monthLabels := make([]string, weekCount)
	lastMonth := time.Month(0)
	for i, week := range weeks {
		day := week
		if day.Before(startDay) {
			day = startDay
		}
		if day.Month() != lastMonth {
			monthLabels[i] = i18n.FormatDate(locale, day, i18n.DateOptions{Skeleton: "MMM"})
			lastMonth = day.Month()
		}
	}
	weekdayLabels := [7]string{
		locales.EventHubWeekdayMon(), locales.EventHubWeekdayTue(), locales.EventHubWeekdayWed(),
		locales.EventHubWeekdayThu(), locales.EventHubWeekdayFri(), locales.EventHubWeekdaySat(),
		locales.EventHubWeekdaySun(),
	}

	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg), s.Padding(14, 16), s.Gap(6),
	))
	card.Children(func() {
		// Month labels, one per week column, aligned over the grid.
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(2),
		)).Children(func() {
			ui.Box().Style(s.Of(s.Width(30), s.NoShrink(true)))
			labels := ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Grow(1), s.MinWidth(0), s.Gap(2)))
			labels.Children(func() {
				for i := 0; i < weekCount; i++ {
					label := monthLabels[i]
					if label == "" {
						ui.Box().Style(s.Of(s.Grow(1), s.Basis(0)))
						continue
					}
					ui.Text(label).Style(s.Of(
						s.Grow(1), s.Basis(0), s.MinWidth(0), s.Font(iui.FontSans), s.FontSize(10.5),
						s.TextColor(iui.Faint), s.SingleLine(true),
					))
				}
			})
		})
		// One row per weekday, Monday first.
		for day := range 7 {
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(2),
			)).Children(func() {
				ui.Text(weekdayLabels[day]).Style(s.Of(
					s.Width(30), s.NoShrink(true), s.Font(iui.FontSans), s.FontSize(10.5),
					s.TextColor(iui.Faint), s.SingleLine(true),
				))
				cells := ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Grow(1), s.MinWidth(0), s.Gap(2)))
				cells.Children(func() {
					for w := 0; w < weekCount; w++ {
						date := weeks[w].AddDate(0, 0, day)
						inRange := !date.Before(startDay) && !date.After(endDay)
						count := 0
						color := iui.Base300.Alpha(0.30)
						if inRange {
							count = counts[date.Format("2006-01-02")]
							color = publisherHeatmapColor(count, maxCount)
						}
						cell := ui.Box().Style(s.Of(
							s.Grow(1), s.Basis(0), s.Height(14), s.Radius(3), s.Background(color),
						))
						if inRange {
							clickDate, clickCount := date, count
							cell.OnClick(func() {
								picked := network.HeatmapItem{Date: clickDate, Count: clickCount}
								st.heatmapSel.Set(&picked)
							})
						}
					}
				})
			})
		}
		// Legend, with the picked day's count when one is selected.
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(4), s.Padding(4, 0, 0, 0),
		)).Children(func() {
			selected := ""
			if sel := st.heatmapSel.Get(); sel != nil {
				selected = locales.ActivityHeatmapSelected(sel.Count, i18n.FormatDate(locale, sel.Date, i18n.DateOptions{Skeleton: "MMMd"}))
			}
			ui.Text(selected).Style(s.Of(
				s.Grow(1), s.MinWidth(0), s.Font(iui.FontSans), s.FontSize(11.5),
				s.TextColor(iui.Dim), s.SingleLine(true),
			))
			ui.Text(locales.ActivityHeatmapLess()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Faint), s.NoShrink(true),
			))
			for i := 1; i <= 5; i++ {
				ui.Box().Style(s.Of(
					s.Width(9), s.Height(9), s.NoShrink(true), s.Radius(2),
					s.Background(iui.Success.Alpha(float32(i)*0.2)),
				))
			}
			ui.Text(locales.ActivityHeatmapMore()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Faint), s.NoShrink(true),
			))
		})
	})
}

// publisherProfilePinned draws the publisher's pinned posts strip as a
// collapsible section over a horizontally scrolling row of preview cards.
func (a *App) publisherProfilePinned(st *publisherProfileState) {
	ui.Dynamic(func() {
		prof := st.profile.Get()
		if prof == nil || prof.IsFediverse() {
			return
		}
		list := st.pinned.Get()
		if len(list) == 0 {
			return
		}
		open := st.pinnedOpen.Get()
		card := ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg), s.Padding(10, 14), s.Gap(8),
		))
		card.Children(func() {
			head := ui.ButtonBase().Label(locales.PublisherPinnedPosts()).Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
				s.Padding(4, 4), s.Radius(iui.RadiusControl), s.Background(s.Transparent),
				s.Hover(s.Background(iui.CardBgHover)), cardMotion,
			))
			head.OnClick(func() { st.pinnedOpen.Set(!st.pinnedOpen.Peek()) })
			head.Children(func() {
				iui.FilledGlyphIcon(icons.MaterialPushPin).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Dim), s.NoShrink(true)))
				ui.Text(locales.PublisherPinnedPosts()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14.5), s.FontWeight(s.Semibold),
					s.TextColor(iui.BaseContent), s.Grow(1), s.MinWidth(0),
				))
				chevron := iui.GlyphIcon(icons.MaterialExpandMore)
				if open {
					chevron = iui.GlyphIcon(icons.MaterialExpandLess)
				}
				chevron.Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.Dim), s.NoShrink(true)))
			})
			if !open {
				return
			}
			now := ui.Current().Now()
			iui.HScroll(iui.HScrollOptions{
				Gap: 12, Extent: 20, Step: 280, Color: iui.CardBg, NoScrollButtons: true,
				Content: func() {
					for _, post := range list {
						a.publisherPinnedCard(post, now)
					}
				},
			})
		})
	})
}

// publisherPinnedCard is one pinned post preview in the strip.
func (a *App) publisherPinnedCard(post network.Post, now time.Time) {
	locale := ui.Current().Locale()
	title := strings.TrimSpace(post.Title)
	preview := strings.TrimSpace(post.Content)
	label := title
	if label == "" {
		label = preview
	}
	if label == "" {
		label = locales.PostBy(post.Publisher.DisplayName())
	}
	card := ui.ButtonBase().Label(label).Style(s.Of(
		s.Direction(s.Vertical), s.Align(s.Stretch), s.Width(280), s.NoShrink(true),
		s.Padding(12), s.Radius(iui.RadiusCard), s.Background(iui.Base200),
		s.Hover(s.Background(iui.Base300)), s.Pressed(s.Background(iui.PillBg)), cardMotion,
	))
	card.OnClick(func() { a.openPost(post, false) })
	card.Children(func() {
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6))).Children(func() {
			iui.FilledGlyphIcon(icons.MaterialPushPin).Element(13).Style(s.Of(s.Width(13), s.Height(13), s.TextColor(iui.Faint), s.NoShrink(true)))
			ui.Text(relativeTime(locale, now, post.When())).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Faint),
				s.Grow(1), s.MinWidth(0), s.SingleLine(true),
			))
		})
		if title != "" {
			ui.Text(title).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
				s.TextColor(iui.BaseContent), s.MaxLines(2),
			))
		}
		if preview != "" {
			ui.Text(preview).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12.5), s.LineHeight(1.4), s.TextColor(iui.Dim), s.MaxLines(3),
			))
		}
	})
}

// publisherProfileFediverseInfo draws the fediverse-only info cards of a
// mirrored remote actor.
func (a *App) publisherProfileFediverseInfo(st *publisherProfileState) {
	ui.Dynamic(func() {
		prof := st.profile.Get()
		if prof == nil || !prof.IsFediverse() {
			return
		}
		a.publisherFediverseCards(*prof)
	})
}

// publisherFediverseCards draws the remote actor's origin hint, followed
// message, hashtags and custom emojis, profile fields, and last activity.
func (a *App) publisherFediverseCards(prof network.PublisherProfile) {
	now := ui.Current().Now()
	locale := ui.Current().Locale()
	column := ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(12)))
	column.Children(func() {
		if msg := publisherMetadataString(prof.Metadata, "_misskey_followedMessage"); msg != "" {
			card := ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.PrimarySoft), s.Padding(12, 14), s.Gap(6),
			))
			card.Children(func() {
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6))).Children(func() {
					iui.FilledGlyphIcon(icons.MaterialFavorite).Element(15).Style(s.Of(s.Width(15), s.Height(15), s.TextColor(iui.Primary), s.NoShrink(true)))
					ui.Text(locales.FediverseProfileHint()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(iui.Primary),
					))
				})
				a.markdownContent(msg)
			})
		}
		if prof.Actor != nil {
			if webURL := strings.TrimSpace(prof.Actor.WebURL); webURL != "" {
				hint := ui.ButtonBase().Label(locales.ViewOnOriginalSite()).Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(12, 14), s.Align(s.Center), s.Gap(10),
					s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
					s.Hover(s.Background(iui.CardBgHover)), cardMotion,
				))
				hint.OnClick(func() { ui.Current().OpenURL(webURL) })
				hint.Children(func() {
					iui.GlyphIcon(icons.MaterialPublic).Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.Primary), s.NoShrink(true)))
					ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(1))).Children(func() {
						ui.Text(locales.FediverseProfileHint()).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
						))
						ui.Text(locales.ViewOnOriginalSite()).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(iui.Primary),
						))
					})
					iui.GlyphIcon(icons.MaterialOpenInNew).Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Primary), s.NoShrink(true)))
				})
			}
		}
		var emojis, hashtags []map[string]any
		for _, tag := range publisherMetadataList(prof.Metadata, "tag") {
			kind, _ := tag["type"].(string)
			switch kind {
			case "Emoji":
				emojis = append(emojis, tag)
			case "Hashtag":
				hashtags = append(hashtags, tag)
			}
		}
		if len(emojis) > 0 || len(hashtags) > 0 {
			card := ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg), s.Padding(12, 14), s.Gap(8),
			))
			card.Children(func() {
				if len(emojis) > 0 {
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.Gap(6),
					)).Children(func() {
						for _, emoji := range emojis {
							name, _ := emoji["name"].(string)
							icon, _ := emoji["icon"].(map[string]any)
							iconURL := ""
							if icon != nil {
								iconURL, _ = icon["url"].(string)
							}
							if strings.TrimSpace(iconURL) != "" {
								img := netimage.Image(strings.TrimSpace(iconURL), netimage.Options{
									Placeholder: s.Transparent, Fit: ui.Contain, MaxSide: 64,
								})
								img.Style(s.Of(s.Width(22), s.Height(22), s.NoShrink(true)))
								continue
							}
							if strings.TrimSpace(name) == "" {
								continue
							}
							ui.Text(":" + strings.TrimSpace(name) + ":").Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.BaseContent),
							))
						}
					})
				}
				if len(hashtags) > 0 {
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.Gap(6),
					)).Children(func() {
						for _, tag := range hashtags {
							name, _ := tag["name"].(string)
							name = strings.TrimSpace(name)
							if name == "" {
								continue
							}
							href, _ := tag["href"].(string)
							href = strings.TrimSpace(href)
							chip := ui.ButtonBase().Label(name).Style(publisherOriginChipStyle)
							if href != "" {
								link := href
								chip.OnClick(func() { ui.Current().OpenURL(link) })
							}
							chip.Children(func() {
								iui.GlyphIcon(icons.MaterialSell).Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(iui.Dim), s.NoShrink(true)))
								ui.Text(name).Style(s.Of(s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim)))
							})
						}
					})
				}
			})
		}
		if fields := publisherPropertyFields(publisherMetadataList(prof.Metadata, "attachment")); len(fields) > 0 {
			card := ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg), s.Padding(14, 16), s.Gap(8),
			))
			card.Children(func() {
				ui.Text(locales.ProfileFields()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
				))
				for _, field := range fields {
					field := field
					row := ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(10),
					))
					if field.Href != "" {
						row.OnClick(func() { ui.Current().OpenURL(field.Href) })
					}
					row.Children(func() {
						ui.Text(field.Name).Style(s.Of(
							s.Width(110), s.NoShrink(true), s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Faint),
						))
						if field.Href != "" {
							ui.Text(field.Value).Style(s.Of(
								s.Grow(1), s.MinWidth(0), s.Font(iui.FontSans), s.FontSize(12.5),
								s.LineHeight(1.4), s.TextColor(iui.Primary),
							))
							return
						}
						ui.Text(field.Value).Style(s.Of(
							s.Grow(1), s.MinWidth(0), s.Font(iui.FontSans), s.FontSize(12.5),
							s.LineHeight(1.4), s.TextColor(iui.BaseContent),
						))
					})
				}
			})
		}
		if prof.Actor != nil && prof.Actor.LastActivityAt != nil {
			row := ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg), s.Padding(10, 14),
			))
			row.Children(func() {
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))).Children(func() {
					iui.GlyphIcon(icons.MaterialSchedule).Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Dim), s.NoShrink(true)))
					ui.Text(locales.PublisherLastActive(relativeTime(locale, now, *prof.Actor.LastActivityAt))).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim), s.Grow(1), s.MinWidth(0),
					))
				})
			})
		}
	})
}

// publisherProfileField is one PropertyValue profile field of a remote actor.
type publisherProfileField struct {
	Name  string
	Value string
	Href  string
}

// publisherPropertyFields picks the PropertyValue attachments of an actor's
// profile fields.
func publisherPropertyFields(attachments []map[string]any) []publisherProfileField {
	out := make([]publisherProfileField, 0, len(attachments))
	for _, item := range attachments {
		if kind, _ := item["type"].(string); kind != "PropertyValue" {
			continue
		}
		name, _ := item["name"].(string)
		raw, _ := item["value"].(string)
		field := publisherProfileField{
			Name:  strings.TrimSpace(name),
			Value: publisherHTMLToText(raw),
		}
		if m := publisherHrefPattern.FindStringSubmatch(raw); len(m) > 1 {
			field.Href = strings.TrimSpace(m[1])
		}
		if field.Name == "" && field.Value == "" {
			continue
		}
		out = append(out, field)
	}
	return out
}

// publisherMetadataString reads a string entry of a publisher's metadata map.
func publisherMetadataString(meta map[string]any, key string) string {
	if meta == nil {
		return ""
	}
	value, _ := meta[key].(string)
	return strings.TrimSpace(value)
}

// publisherMetadataList reads a list of objects from a publisher's metadata
// map, as ActivityPub tag and attachment arrays arrive.
func publisherMetadataList(meta map[string]any, key string) []map[string]any {
	if meta == nil {
		return nil
	}
	switch value := meta[key].(type) {
	case []map[string]any:
		return value
	case []any:
		out := make([]map[string]any, 0, len(value))
		for _, item := range value {
			if m, ok := item.(map[string]any); ok {
				out = append(out, m)
			}
		}
		return out
	}
	return nil
}

// publisherProfileTabs draws the tab strip of a local publisher's profile.
func (a *App) publisherProfileTabs(st *publisherProfileState) {
	ui.Dynamic(func() {
		prof := st.profile.Get()
		if prof == nil || prof.IsFediverse() {
			return
		}
		iui.SegmentedTabs(st.activeTab, []iui.Tab{
			{Key: publisherTabPosts, Label: locales.PublisherPosts()},
			{Key: publisherTabCollections, Label: locales.Collections()},
			{Key: publisherTabSurveys, Label: locales.Surveys()},
			{Key: publisherTabStickers, Label: locales.Stickers()},
			{Key: publisherTabAbout, Label: locales.PublisherAbout()},
		}, iui.TabBoxOptions{Label: prof.DisplayName()})
	})
}

// publisherProfileTabContent draws the active tab of a local publisher.
func (a *App) publisherProfileTabContent(st *publisherProfileState) {
	ui.Dynamic(func() {
		switch st.activeTab.Get() {
		case publisherTabCollections:
			a.publisherProfileCollectionsTab(st)
		case publisherTabSurveys:
			a.publisherProfileSurveysTab(st)
		case publisherTabStickers:
			a.publisherProfileStickersTab(st)
		case publisherTabAbout:
			a.publisherProfileAboutTab(st)
		default:
			a.publisherProfilePostsTab(st)
		}
	})
}

// publisherProfilePostsTab draws the pinned posts strip and the publisher's
// post list (or the remote actor's timeline) with load-more paging.
func (a *App) publisherProfilePostsTab(st *publisherProfileState) {
	ui.Dynamic(func() {
		prof := st.profile.Get()
		if prof == nil {
			return
		}
		a.publisherProfilePinned(st)
		switch {
		case st.postsLoading.Get():
			iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 3})
		case st.postsErr.Get() != "":
			msg := st.postsErr.Get()
			iui.EmptyState(iui.EmptyStateOptions{
				Icon:  iui.GlyphIcon(icons.MaterialWarning),
				Title: locales.FailedPublisherPosts(),
				Body:  msg,
				Action: func() {
					iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{Size: iui.SizeSmall, OnClick: st.act.loadPosts})
				},
			})
		case len(st.posts.Get()) == 0:
			iui.EmptyState(iui.EmptyStateOptions{Icon: iui.GlyphIcon(icons.MaterialLightMode), Title: locales.NoPostsHere()})
		default:
			list := st.posts.Get()
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(12))).Children(func() {
				for _, post := range list {
					a.postCard(post)
				}
				if st.postsMore.Get() {
					more := iui.Button(locales.LoadMore(), iui.ButtonOptions{
						Kind: iui.KindNeutral, Size: iui.SizeSmall,
						Disabled: st.postsLoadingMore.Get(), OnClick: st.act.loadMorePosts,
					})
					more.Style(s.Of(s.Width(s.Fill)))
				}
			})
		}
	})
}

// publisherProfileCollectionsTab draws the publisher's collections.
func (a *App) publisherProfileCollectionsTab(st *publisherProfileState) {
	ui.Dynamic(func() {
		switch {
		case st.collectionsLoading.Get():
			iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 2})
		case st.collectionsErr.Get() != "":
			msg := st.collectionsErr.Get()
			iui.EmptyState(iui.EmptyStateOptions{
				Icon:  iui.GlyphIcon(icons.MaterialWarning),
				Title: locales.FailedLoad(),
				Body:  msg,
				Action: func() {
					iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{Size: iui.SizeSmall, OnClick: st.act.loadCollections})
				},
			})
		case len(st.collections.Get()) == 0:
			iui.EmptyState(iui.EmptyStateOptions{
				Icon:  iui.GlyphIcon(icons.MaterialFolder),
				Title: locales.CollectionsEmpty(),
				Body:  locales.CollectionsEmptyHint(),
			})
		default:
			list := st.collections.Get()
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(12))).Children(func() {
				for _, col := range list {
					a.publisherCollectionCard(col, func() { st.act.openCollection(col) })
				}
			})
		}
	})
}

// publisherCollectionCard draws one collection card: its banner when it has
// one, the icon, title and description.
func (a *App) publisherCollectionCard(col network.PostCollection, open func()) {
	card := ui.ButtonBase().Label(col.DisplayName()).Style(s.Of(
		s.Direction(s.Vertical), s.Align(s.Stretch), s.Width(s.Fill), s.Radius(iui.RadiusCard),
		s.Background(iui.CardBg), s.Overflow(s.Clip),
		s.Hover(s.Background(iui.CardBgHover)), cardMotion,
	))
	card.OnClick(open)
	card.Children(func() {
		if col.Background != nil {
			if bgURL := network.FileURL(a.session.server, col.Background.ID, col.Background.URL); bgURL != "" {
				img := netimage.Image(bgURL, netimage.Options{Placeholder: iui.Base300, Fit: ui.Cover, MaxSide: 900})
				img.Style(s.Of(s.Width(s.Fill), s.Height(110)))
			}
		}
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(12, 14), s.Align(s.Center), s.Gap(12),
		)).Children(func() {
			iconBox := ui.Box().Style(s.Of(
				s.Width(40), s.Height(40), s.NoShrink(true), s.Radius(iui.RadiusControl),
				s.Background(iui.Base300.Alpha(0.60)), s.Overflow(s.Clip), s.Align(s.Center), s.Justify(s.Center),
			))
			iconBox.Children(func() {
				if col.Icon != nil {
					if iconURL := network.FileURL(a.session.server, col.Icon.ID, col.Icon.URL); iconURL != "" {
						img := netimage.Image(iconURL, netimage.Options{Placeholder: s.Transparent, Fit: ui.Cover, MaxSide: 120})
						img.Style(s.Of(s.Width(s.Fill), s.Height(s.Fill)))
						return
					}
				}
				iui.GlyphIcon(icons.MaterialFolder).Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.Dim)))
			})
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
				ui.Text(col.DisplayName()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(15), s.FontWeight(s.Semibold),
					s.TextColor(iui.BaseContent), s.SingleLine(true),
				))
				if desc := strings.TrimSpace(col.Description); desc != "" {
					ui.Text(desc).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12.5), s.LineHeight(1.4),
						s.TextColor(iui.Dim), s.MaxLines(2),
					))
				}
			})
			iui.GlyphIcon(icons.MaterialChevronRight).Element(18).Style(s.Of(
				s.Width(18), s.Height(18), s.TextColor(iui.Faint), s.NoShrink(true),
			))
		})
	})
}

// publisherCollectionDialog draws the collection detail sheet: title,
// description, and the collection's posts.
func (a *App) publisherCollectionDialog(st *publisherProfileState, open *ui.Signal[bool]) {
	iui.Dialog(open, iui.DialogOptions{
		Title:      locales.Collections(),
		CloseLabel: locales.Close(),
		MaxWidth:   620,
		MaxHeight:  720,
	}, func() {
		ui.Dynamic(func() {
			col := st.collectionTarget.Get()
			if col == nil {
				return
			}
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(4, 14, 20, 14), s.Gap(10))).Children(func() {
				ui.Text(col.DisplayName()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
				))
				if desc := strings.TrimSpace(col.Description); desc != "" {
					ui.Text(desc).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13), s.LineHeight(1.45), s.TextColor(iui.Dim),
					))
				}
				ui.Dynamic(func() {
					switch {
					case st.collectionPostsLoading.Get():
						iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 2})
					case st.collectionPostsErr.Get() != "":
						msg := st.collectionPostsErr.Get()
						iui.EmptyState(iui.EmptyStateOptions{
							Icon:  iui.GlyphIcon(icons.MaterialWarning),
							Title: locales.FailedPosts(),
							Body:  msg,
							Action: func() {
								iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
									Size: iui.SizeSmall, OnClick: st.act.retryCollectionPost,
								})
							},
						})
					case len(st.collectionPosts.Get()) == 0:
						iui.EmptyState(iui.EmptyStateOptions{Icon: iui.GlyphIcon(icons.MaterialLightMode), Title: locales.CollectionPostsEmpty()})
					default:
						posts := st.collectionPosts.Get()
						ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(10))).Children(func() {
							for _, post := range posts {
								a.postCard(post)
							}
						})
					}
				})
			})
		})
	})
}

// publisherProfileAboutTab draws the publisher's details, counters, and
// federation state.
func (a *App) publisherProfileAboutTab(st *publisherProfileState) {
	ui.Dynamic(func() {
		prof := st.profile.Get()
		if prof == nil || prof.IsFediverse() {
			return
		}
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(12))).Children(func() {
			a.publisherProfileOriginChips(st, *prof)
			ui.Dynamic(func() {
				chips := publisherProfileStatChips(st, *prof)
				if len(chips) == 0 {
					return
				}
				card := ui.Column().Style(s.Of(
					s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg), s.Padding(14, 16), s.Gap(8),
				))
				card.Children(func() {
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.GapX(6), s.GapY(6),
					)).Children(func() {
						for _, label := range chips {
							iui.Chip(label)
						}
					})
				})
			})
			ui.Dynamic(func() {
				if status := st.fediStatus.Get(); status != nil {
					a.publisherFediverseStatusCard(*status)
				}
			})
		})
	})
}

// publisherFediverseStatusCard shows a local publisher's ActivityPub actor
// state: its handle, follower count, and actor URI.
func (a *App) publisherFediverseStatusCard(status network.FediverseStatus) {
	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg), s.Padding(14, 16), s.Gap(8),
	))
	card.Children(func() {
		ui.Text(locales.PublisherFediverseTitle()).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
		))
		if !status.Enabled {
			iui.Note(iui.ToneNeutral, locales.PublisherFediverseDisabled())
			return
		}
		if status.Actor != nil {
			if handle := status.Actor.Handle(); handle != "" {
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))).Children(func() {
					iui.GlyphIcon(icons.MaterialPublic).Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Dim), s.NoShrink(true)))
					ui.Text(handle).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.BaseContent), s.Grow(1), s.MinWidth(0),
					))
				})
			}
		}
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))).Children(func() {
			iui.GlyphIcon(icons.MaterialGroup).Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Dim), s.NoShrink(true)))
			ui.Text(locales.PublisherFediverseFollowers(status.FollowerCount)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.BaseContent), s.Grow(1), s.MinWidth(0),
			))
		})
		uri := ""
		if status.ActorURI != nil {
			uri = strings.TrimSpace(*status.ActorURI)
		}
		if uri == "" && status.Actor != nil {
			uri = status.Actor.WebURL()
		}
		if uri == "" {
			return
		}
		open := ui.ButtonBase().Label(uri).Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
		))
		link := uri
		open.OnClick(func() { ui.Current().OpenURL(link) })
		open.Children(func() {
			iui.GlyphIcon(icons.MaterialOpenInNew).Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(iui.Primary), s.NoShrink(true)))
			ui.Text(link).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Primary), s.SingleLine(true), s.Grow(1), s.MinWidth(0),
			))
		})
	})
}

// publisherProfileSurveysTab draws the publisher's surveys. The survey list
// belongs to the signed-in account's managed publishers, so a signed-out
// visitor gets the sign-in invitation.
func (a *App) publisherProfileSurveysTab(st *publisherProfileState) {
	ui.Dynamic(func() {
		if !st.authed {
			iui.EmptyState(iui.EmptyStateOptions{
				Icon:  iui.GlyphIcon(icons.MaterialLock),
				Title: locales.SignIn(),
				Body:  locales.SurveysSignInBody(),
				Action: func() {
					iui.ButtonPrimary(locales.SignIn(), iui.ButtonOptions{Size: iui.SizeSmall, OnClick: st.act.signIn})
				},
			})
			return
		}
		if !st.caps.surveys {
			iui.EmptyState(iui.EmptyStateOptions{Icon: iui.GlyphIcon(icons.MaterialQuiz), Title: locales.SurveysEmpty()})
			return
		}
		switch {
		case st.surveysLoading.Get():
			iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 2})
		case st.surveysErr.Get() != "":
			msg := st.surveysErr.Get()
			iui.EmptyState(iui.EmptyStateOptions{
				Icon:  iui.GlyphIcon(icons.MaterialWarning),
				Title: locales.FailedLoad(),
				Body:  msg,
				Action: func() {
					iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{Size: iui.SizeSmall, OnClick: st.act.loadSurveys})
				},
			})
		case len(st.surveys.Get()) == 0:
			iui.EmptyState(iui.EmptyStateOptions{
				Icon:  iui.GlyphIcon(icons.MaterialQuiz),
				Title: locales.SurveysEmpty(),
				Body:  locales.SurveysEmptyHint(),
			})
		default:
			now := ui.Current().Now()
			list := st.surveys.Get()
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(10))).Children(func() {
				for _, survey := range list {
					a.publisherSurveyCard(survey, now)
				}
			})
		}
	})
}

// publisherSurveyCard is one survey row of the profile's surveys tab: tapping
// it opens the survey's answer and feedback page.
func (a *App) publisherSurveyCard(survey network.Survey, now time.Time) {
	locale := ui.Current().Locale()
	card := ui.ButtonBase().Label(surveyTitleOr(survey)).Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(12, 14), s.Align(s.Start), s.Gap(12),
		s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		s.Hover(s.Background(iui.CardBgHover)), cardMotion,
	))
	card.OnClick(func() { a.openSurveyDetail(survey.ID) })
	card.Children(func() {
		ui.Box().Style(s.Of(
			s.Width(40), s.Height(40), s.NoShrink(true), s.Radius(iui.RadiusControl),
			s.Background(iui.Secondary.Alpha(0.14)), s.Align(s.Center), s.Justify(s.Center),
		)).Children(func() {
			iui.GlyphIcon(icons.MaterialQuiz).Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.Secondary)))
		})
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(4))).Children(func() {
			ui.Text(surveyTitleOr(survey)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(14.5), s.FontWeight(s.Semibold),
				s.TextColor(iui.BaseContent), s.SingleLine(true),
			))
			if desc := strings.TrimSpace(survey.Description); desc != "" {
				ui.Text(desc).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.LineHeight(1.4), s.TextColor(iui.Dim), s.MaxLines(2),
				))
			}
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.GapX(6), s.GapY(4),
			)).Children(func() {
				iui.Chip(strconv.Itoa(len(survey.Questions)) + " " + locales.SurveyQuestionsUnit())
				if survey.Ended(now) {
					iui.Chip(locales.SurveyEnded())
				} else if survey.EndedAt != nil {
					iui.Chip(locales.SurveyEnds() + " " + absoluteTime(locale, *survey.EndedAt))
				}
			})
		})
		iui.GlyphIcon(icons.MaterialChevronRight).Element(18).Style(s.Of(
			s.Width(18), s.Height(18), s.TextColor(iui.Faint), s.NoShrink(true),
		))
	})
}

// publisherProfileStickersTab draws the publisher's sticker packs with
// load-more paging.
func (a *App) publisherProfileStickersTab(st *publisherProfileState) {
	ui.Dynamic(func() {
		if !st.caps.stickers {
			iui.EmptyState(iui.EmptyStateOptions{Icon: iui.GlyphIcon(icons.MaterialStickyNote2), Title: locales.NoStickerPacks()})
			return
		}
		switch {
		case st.packsLoading.Get():
			iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 3})
		case st.packsErr.Get() != "" && len(st.packs.Get()) == 0:
			msg := st.packsErr.Get()
			iui.EmptyState(iui.EmptyStateOptions{
				Icon:  iui.GlyphIcon(icons.MaterialWarning),
				Title: locales.FailedLoad(),
				Body:  msg,
				Action: func() {
					iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{Size: iui.SizeSmall, OnClick: st.act.loadPacks})
				},
			})
		case len(st.packs.Get()) == 0:
			iui.EmptyState(iui.EmptyStateOptions{Icon: iui.GlyphIcon(icons.MaterialStickyNote2), Title: locales.NoStickerPacks()})
		default:
			list := st.packs.Get()
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(12))).Children(func() {
				for _, pack := range list {
					a.marketplacePackCard(pack)
				}
				if st.packsMore.Get() {
					more := iui.Button(locales.LoadMore(), iui.ButtonOptions{
						Kind: iui.KindNeutral, Size: iui.SizeSmall,
						Disabled: st.packsLoadingMore.Get(), OnClick: st.act.loadMorePacks,
					})
					more.Style(s.Of(s.Width(s.Fill)))
				}
			})
		}
	})
}
