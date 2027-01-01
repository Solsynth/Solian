package app

import (
	"context"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
	"src.solsynth.dev/islandui/iuf/ui/netimage"
)

// AccountProfileSource optionally fetches the public account record and the
// publishers an account owns for the profile page. *network.Client implements
// it.
type AccountProfileSource interface {
	GetAccountByUsername(ctx context.Context, name string) (network.PublicAccount, error)
	GetAccountPublishers(ctx context.Context, accountID string) ([]network.Publisher, error)
}

// AccountRelationshipSource optionally reads the viewer's relationship with
// one account in addition to the RelationshipSource mutations.
// *network.Client implements it.
type AccountRelationshipSource interface {
	RelationshipSource
	GetRelationship(ctx context.Context, accountID string) (network.Relationship, error)
}

// AccountProfileTimelineSource optionally fetches an account's public
// activity timeline with presence activities and service events decoded.
type AccountProfileTimelineSource interface {
	ListAccountProfileTimeline(ctx context.Context, name string, offset, take int) (network.AccountProfileTimelinePage, error)
}

// AccountPresenceSource optionally fetches an account's active presence
// activities for the board's activity widget.
type AccountPresenceSource interface {
	ListAccountPresenceActivities(ctx context.Context, identifier string) ([]network.AccountPresenceActivity, error)
}

// AccountPulsarSource optionally supplies another account's public Pulsar
// (Solink) data and the signed-in account's owned shelves for the profile's
// Solink tab. *network.Client implements it.
type AccountPulsarSource interface {
	ListPulsarUserNowPlaying(ctx context.Context, identifier string) ([]network.PulsarActiveSession, error)
	GetPulsarUserStats(ctx context.Context, identifier, domain string) (*network.PulsarMediaStats, error)
	ListPulsarUserHistory(ctx context.Context, identifier, domain string, offset, take int) ([]network.PulsarScrobble, int, error)
	ListPulsarUserShelves(ctx context.Context, identifier string) ([]network.PulsarCollection, error)
	ListPulsarUserFavourites(ctx context.Context, identifier, domain string) ([]network.PulsarCollectionItem, error)
	ListPulsarCollections(ctx context.Context, q network.PulsarCollectionQuery) ([]network.PulsarCollection, int, error)
	GetPulsarCollection(ctx context.Context, id string) (network.PulsarCollection, error)
}

var (
	_ AccountRelationshipSource    = (*network.Client)(nil)
	_ AccountProfileSource         = (*network.Client)(nil)
	_ AccountProfileTimelineSource = (*network.Client)(nil)
	_ AccountPresenceSource        = (*network.Client)(nil)
	_ AccountPulsarSource          = (*network.Client)(nil)
)

const (
	profileTimelinePageSize = 20
	profileHistoryPageSize  = 10
)

// accountProfileState holds every signal and loader one mount of the account
// profile page uses.
type accountProfileState struct {
	app    *App
	c      *ui.Context
	ctx    context.Context
	name   string
	server string

	signedIn bool

	accountSrc     AccountSource
	hasAccountSrc  bool
	profileSrc     AccountProfileSource
	hasProfileSrc  bool
	timelineSrc    AccountProfileTimelineSource
	hasTimelineSrc bool
	presenceSrc    AccountPresenceSource
	hasPresenceSrc bool
	pulsarSrc      AccountPulsarSource
	hasPulsarSrc   bool
	relSrc         AccountRelationshipSource
	hasRelSrc      bool

	activeTab   *ui.Signal[string]
	bioExpanded *ui.Signal[bool]

	account        *ui.Signal[*network.PublicAccount]
	profileLoading *ui.Signal[bool]
	profileErr     *ui.Signal[string]
	status         *ui.Signal[*network.AccountStatus]
	credits        *ui.Signal[*float64]
	badges         *ui.Signal[[]network.AccountBadge]
	board          *ui.Signal[[]network.AccountBoardItem]
	boardLoaded    *ui.Signal[bool]
	boardErr       *ui.Signal[string]
	publishers     *ui.Signal[[]network.Publisher]
	activities     *ui.Signal[[]network.AccountPresenceActivity]
	overview       *ui.Signal[*network.Punishment]

	timeline        *ui.Signal[[]network.AccountProfileTimelineItem]
	timelineLoading *ui.Signal[bool]
	timelineBusy    *ui.Signal[bool]
	timelineErr     *ui.Signal[string]
	timelineHasMore *ui.Signal[bool]
	timelineOffset  *ui.Signal[int]
	timelineFilter  *ui.Signal[string]

	relationship *ui.Signal[*network.Relationship]
	relLoaded    *ui.Signal[bool]
	relLoading   *ui.Signal[bool]
	relBusy      *ui.Signal[bool]

	pulsarLoaded *ui.Signal[bool]
	npLoading    *ui.Signal[bool]
	nowPlaying   *ui.Signal[[]network.PulsarActiveSession]
	statsLoading *ui.Signal[bool]
	stats        *ui.Signal[*network.PulsarMediaStats]
	statsErr     *ui.Signal[string]
	histLoading  *ui.Signal[bool]
	histBusy     *ui.Signal[bool]
	histErr      *ui.Signal[string]
	history      *ui.Signal[[]network.PulsarScrobble]
	histTotal    *ui.Signal[int]
	histOffset   *ui.Signal[int]
	histDomain   *ui.Signal[string]
	shelfLoading *ui.Signal[bool]
	shelfErr     *ui.Signal[string]
	shelves      *ui.Signal[[]network.PulsarCollection]
	workShelves  *ui.Signal[[]network.PulsarCollection]
	favLoading   *ui.Signal[bool]
	favourites   *ui.Signal[[]network.PulsarCollectionItem]
}

func newAccountProfileState(a *App, c *ui.Context, ctx context.Context, name string) *accountProfileState {
	var as AccountSource
	hasAccountSrc := false
	if v, ok := a.session.source.(AccountSource); ok {
		as, hasAccountSrc = v, true
	}
	var ps AccountProfileSource
	hasProfileSrc := false
	if v, ok := a.session.source.(AccountProfileSource); ok {
		ps, hasProfileSrc = v, true
	}
	var ts AccountProfileTimelineSource
	hasTimelineSrc := false
	if v, ok := a.session.source.(AccountProfileTimelineSource); ok {
		ts, hasTimelineSrc = v, true
	}
	var pres AccountPresenceSource
	hasPresenceSrc := false
	if v, ok := a.session.source.(AccountPresenceSource); ok {
		pres, hasPresenceSrc = v, true
	}
	var pus AccountPulsarSource
	hasPulsarSrc := false
	if v, ok := a.session.source.(AccountPulsarSource); ok {
		pus, hasPulsarSrc = v, true
	}
	var rs AccountRelationshipSource
	hasRelSrc := false
	if v, ok := a.session.source.(AccountRelationshipSource); ok {
		rs, hasRelSrc = v, true
	}
	signedIn := strings.TrimSpace(a.session.token) != "" || (a.session.source != nil && isStubSource(a.session.source))
	canTimeline := name != "" && (hasTimelineSrc || hasAccountSrc)
	canBoard := name != "" && hasAccountSrc

	return &accountProfileState{
		app:            a,
		c:              c,
		ctx:            ctx,
		name:           name,
		server:         a.session.server,
		signedIn:       signedIn,
		accountSrc:     as,
		hasAccountSrc:  hasAccountSrc,
		profileSrc:     ps,
		hasProfileSrc:  hasProfileSrc,
		timelineSrc:    ts,
		hasTimelineSrc: hasTimelineSrc,
		presenceSrc:    pres,
		hasPresenceSrc: hasPresenceSrc,
		pulsarSrc:      pus,
		hasPulsarSrc:   hasPulsarSrc,
		relSrc:         rs,
		hasRelSrc:      hasRelSrc,

		activeTab:   ui.NewSignal("timeline"),
		bioExpanded: ui.NewSignal(false),

		account:        ui.NewSignalFunc[*network.PublicAccount](nil, nil),
		profileLoading: ui.NewSignal(name != "" && hasProfileSrc),
		profileErr:     ui.NewSignal(""),
		status:         ui.NewSignalFunc[*network.AccountStatus](nil, nil),
		credits:        ui.NewSignalFunc[*float64](nil, nil),
		badges:         ui.NewSignalFunc[[]network.AccountBadge](nil, nil),
		board:          ui.NewSignalFunc[[]network.AccountBoardItem](nil, nil),
		boardLoaded:    ui.NewSignal(!canBoard),
		boardErr:       ui.NewSignal(""),
		publishers:     ui.NewSignalFunc[[]network.Publisher](nil, nil),
		activities:     ui.NewSignalFunc[[]network.AccountPresenceActivity](nil, nil),
		overview:       ui.NewSignalFunc[*network.Punishment](nil, nil),

		timeline:        ui.NewSignalFunc[[]network.AccountProfileTimelineItem](nil, nil),
		timelineLoading: ui.NewSignal(canTimeline),
		timelineBusy:    ui.NewSignal(false),
		timelineErr:     ui.NewSignal(""),
		timelineHasMore: ui.NewSignal(false),
		timelineOffset:  ui.NewSignal(0),
		timelineFilter:  ui.NewSignal("all"),

		relationship: ui.NewSignalFunc[*network.Relationship](nil, nil),
		relLoaded:    ui.NewSignal(false),
		relLoading:   ui.NewSignal(false),
		relBusy:      ui.NewSignal(false),

		pulsarLoaded: ui.NewSignal(false),
		npLoading:    ui.NewSignal(false),
		nowPlaying:   ui.NewSignalFunc[[]network.PulsarActiveSession](nil, nil),
		statsLoading: ui.NewSignal(false),
		stats:        ui.NewSignalFunc[*network.PulsarMediaStats](nil, nil),
		statsErr:     ui.NewSignal(""),
		histLoading:  ui.NewSignal(false),
		histBusy:     ui.NewSignal(false),
		histErr:      ui.NewSignal(""),
		history:      ui.NewSignalFunc[[]network.PulsarScrobble](nil, nil),
		histTotal:    ui.NewSignal(0),
		histOffset:   ui.NewSignal(0),
		histDomain:   ui.NewSignal(""),
		shelfLoading: ui.NewSignal(false),
		shelfErr:     ui.NewSignal(""),
		shelves:      ui.NewSignalFunc[[]network.PulsarCollection](nil, nil),
		workShelves:  ui.NewSignalFunc[[]network.PulsarCollection](nil, nil),
		favLoading:   ui.NewSignal(false),
		favourites:   ui.NewSignalFunc[[]network.PulsarCollectionItem](nil, nil),
	}
}

// accountProfilePage renders Solian's AccountProfileScreen: the account
// summary, relationship actions, punishment overview card, and the Board,
// Timeline, Solink and Badges tabs.
func (a *App) accountProfilePage(name string, wide func() bool) {
	_ = wide
	c := ui.Current()
	cleanName := strings.TrimPrefix(strings.TrimSpace(name), "@")

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	st := newAccountProfileState(a, c, ctx, cleanName)
	pd := a.mountPunishmentDialogs(c)

	ui.Watch(st.activeTab.Get, func(tab, prev string) {
		if tab == prev {
			return
		}
		if tab == "pulsar" {
			st.loadPulsar()
		}
	})

	st.initialLoad()

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		link := network.AccountWebURL(cleanName)
		a.subPageHeader("@"+cleanName, iui.GlyphIcon(icons.MaterialPerson), func() {
			more := ui.ButtonBase().Label(locales.More()).Tooltip(locales.More()).Style(s.Of(
				s.Width(40), s.Height(40), s.NoShrink(true), s.Radius(20),
				s.Align(s.Center), s.Justify(s.Center),
				s.Background(s.Transparent), s.TextColor(iui.BaseContent),
				s.Hover(s.Background(iui.PillBg)),
				s.Pressed(s.Background(iui.Base300)),
				headerMotion,
			))
			more.Menu(func(m *ui.Menu) {
				m.Item(locales.CopyLink()).OnClick(func() {
					ui.Current().WriteClipboard(link)
					showSnackbar(ui.Current(), locales.LinkCopied())
				})
				m.Item(locales.OpenInBrowser()).OnClick(func() {
					ui.Current().OpenURL(link)
				})
			})
			more.Children(func() {
				iui.GlyphIcon(icons.MaterialMoreVert).Element(20).Style(s.Of(
					s.Width(20), s.Height(20), s.TextColor(iui.BaseContent),
				))
			})
		})

		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			feedColumn(func() {
				sv := iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.Base100}, func() {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(12), s.Padding(4, 0, 32, 0))).Children(func() {
						st.summaryCard()
						st.punishmentCard(pd, c)
						st.actionCard()
						iui.SegmentedTabs(st.activeTab, []iui.Tab{
							{Key: "board", Label: locales.TabBoard()},
							{Key: "timeline", Label: locales.TabTimeline()},
							{Key: "pulsar", Label: locales.AccountPulsar()},
							{Key: "badges", Label: locales.TabBadges()},
						}, iui.TabBoxOptions{Label: locales.AccountProfile()})
						ui.Dynamic(func() {
							switch st.activeTab.Get() {
							case "board":
								st.boardTab()
							case "pulsar":
								st.pulsarTab()
							case "badges":
								st.badgesTab()
							default:
								st.timelineTab()
							}
						})
					})
				})
				sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
			})
		})
	})
}

// ── Fetching ─────────────────────────────────────────────────────────────

func (st *accountProfileState) initialLoad() {
	if st.name == "" {
		return
	}
	// Fill in the signed-in identity for the live client only: tests and stub
	// sources treat an unset app.session.me as signed out, and opening somebody else's
	// profile must not sign the app in on its behalf.
	if st.signedIn && st.app.session.me != nil && st.app.session.me.Peek() == nil && st.app.session.source != nil && !isStubSource(st.app.session.source) {
		if cs, ok := st.app.session.source.(CurrentAccountSource); ok {
			go func() {
				if me, err := cs.GetCurrentAccount(st.ctx); err == nil && strings.TrimSpace(me.Name) != "" {
					cp := me
					st.c.Post(func() { st.app.session.me.Set(&cp) })
				}
			}()
		}
	}
	if st.hasAccountSrc {
		if ps, ok := st.app.session.source.(PunishmentAdminSource); ok {
			go func() {
				if ov, err := ps.GetAccountPunishmentOverview(st.ctx, st.name); err == nil && ov != nil {
					st.c.Post(func() { st.overview.Set(ov) })
				}
			}()
		}
		st.goFetchStatus()
		st.goFetchCredits()
		st.goFetchBadges()
		st.goFetchBoard()
	}
	if st.hasProfileSrc {
		st.goFetchProfile()
	}
	if st.hasPresenceSrc {
		st.goFetchActivities()
	}
	if st.hasTimelineSrc || st.hasAccountSrc {
		st.goFetchTimeline(0, false)
	}
}

func (st *accountProfileState) goFetchStatus() {
	go func() {
		status, err := st.accountSrc.GetAccountStatus(st.ctx, st.name)
		st.c.Post(func() {
			if err != nil {
				return
			}
			cp := status
			st.status.Set(&cp)
			st.maybeLoadRelationship()
		})
	}()
}

func (st *accountProfileState) goFetchCredits() {
	go func() {
		cr, err := st.accountSrc.GetAccountCredits(st.ctx, st.name)
		if err != nil {
			return
		}
		st.c.Post(func() { st.credits.Set(&cr) })
	}()
}

func (st *accountProfileState) goFetchBadges() {
	go func() {
		list, err := st.accountSrc.GetAccountBadges(st.ctx, st.name)
		if err != nil {
			return
		}
		st.c.Post(func() { st.badges.Set(list) })
	}()
}

func (st *accountProfileState) goFetchBoard() {
	go func() {
		list, err := st.accountSrc.GetAccountBoard(st.ctx, st.name)
		st.c.Post(func() {
			st.boardLoaded.Set(true)
			if err != nil {
				st.boardErr.Set(err.Error())
				return
			}
			st.boardErr.Set("")
			st.board.Set(list)
		})
	}()
}

func (st *accountProfileState) goFetchProfile() {
	go func() {
		acc, err := st.profileSrc.GetAccountByUsername(st.ctx, st.name)
		var pubs []network.Publisher
		if err == nil && strings.TrimSpace(acc.ID) != "" {
			if list, perr := st.profileSrc.GetAccountPublishers(st.ctx, acc.ID); perr == nil {
				pubs = list
			}
		}
		st.c.Post(func() {
			st.profileLoading.Set(false)
			if err != nil {
				if st.account.Peek() == nil {
					st.profileErr.Set(err.Error())
				}
				return
			}
			st.profileErr.Set("")
			cp := acc
			st.account.Set(&cp)
			if len(pubs) > 0 {
				st.publishers.Set(pubs)
			}
			st.maybeLoadRelationship()
		})
	}()
}

func (st *accountProfileState) goFetchActivities() {
	go func() {
		list, err := st.presenceSrc.ListAccountPresenceActivities(st.ctx, st.name)
		if err != nil {
			return
		}
		st.c.Post(func() { st.activities.Set(list) })
	}()
}

func (st *accountProfileState) goFetchTimeline(off int, appendMode bool) {
	go func() {
		var items []network.AccountProfileTimelineItem
		total := 0
		var err error
		if st.hasTimelineSrc {
			var page network.AccountProfileTimelinePage
			page, err = st.timelineSrc.ListAccountProfileTimeline(st.ctx, st.name, off, profileTimelinePageSize)
			items, total = page.Items, page.Total
		} else if st.hasAccountSrc {
			var page network.AccountTimelinePage
			page, err = st.accountSrc.ListAccountTimeline(st.ctx, st.name, off, profileTimelinePageSize)
			total = page.Total
			for _, item := range page.Items {
				items = append(items, network.AccountProfileTimelineItem{
					ID:        item.ID,
					CreatedAt: item.CreatedAt,
					EventType: item.EventType,
					Status:    item.Status,
				})
			}
		}
		st.c.Post(func() {
			st.timelineLoading.Set(false)
			st.timelineBusy.Set(false)
			if err != nil {
				st.timelineErr.Set(err.Error())
				return
			}
			st.timelineErr.Set("")
			if appendMode {
				next := append(append([]network.AccountProfileTimelineItem(nil), st.timeline.Peek()...), items...)
				st.timeline.Set(accountTimelineDedupe(next))
			} else {
				st.timeline.Set(accountTimelineDedupe(items))
			}
			st.timelineOffset.Set(off + len(items))
			more := len(items) == profileTimelinePageSize
			if total > 0 {
				more = off+len(items) < total
			}
			st.timelineHasMore.Set(more)
		})
	}()
}

func (st *accountProfileState) reloadProfile() {
	if !st.hasProfileSrc {
		return
	}
	st.profileErr.Set("")
	st.profileLoading.Set(true)
	st.goFetchProfile()
}

func (st *accountProfileState) reloadBoard() {
	if !st.hasAccountSrc {
		return
	}
	st.boardErr.Set("")
	st.boardLoaded.Set(false)
	st.goFetchBoard()
}

func (st *accountProfileState) reloadTimeline() {
	if !st.hasTimelineSrc && !st.hasAccountSrc {
		return
	}
	st.timelineErr.Set("")
	st.timelineLoading.Set(true)
	st.timelineBusy.Set(false)
	st.goFetchTimeline(0, false)
}

func (st *accountProfileState) loadMoreTimeline() {
	if !st.hasTimelineSrc && !st.hasAccountSrc {
		return
	}
	if st.timelineBusy.Peek() || !st.timelineHasMore.Peek() {
		return
	}
	st.timelineBusy.Set(true)
	st.timelineErr.Set("")
	st.goFetchTimeline(st.timelineOffset.Peek(), true)
}

// ── Relationship state and actions ───────────────────────────────────────

func (st *accountProfileState) relationshipTargetID() string {
	if acc := st.account.Peek(); acc != nil && strings.TrimSpace(acc.ID) != "" {
		return strings.TrimSpace(acc.ID)
	}
	if sc := st.status.Peek(); sc != nil {
		if strings.TrimSpace(sc.AccountID) != "" {
			return strings.TrimSpace(sc.AccountID)
		}
		if sc.Account != nil && strings.TrimSpace(sc.Account.ID) != "" {
			return strings.TrimSpace(sc.Account.ID)
		}
	}
	return ""
}

func (st *accountProfileState) viewingSelfPeek() bool {
	if st.app.session.me == nil {
		return false
	}
	cur := st.app.session.me.Peek()
	if cur == nil {
		return false
	}
	if acc := st.account.Peek(); acc != nil {
		if strings.TrimSpace(acc.ID) != "" && acc.ID == cur.ID {
			return true
		}
		if strings.TrimSpace(acc.Name) != "" && strings.EqualFold(acc.Name, cur.Name) {
			return true
		}
	}
	return strings.EqualFold(st.name, cur.Name)
}

func (st *accountProfileState) viewingSelf() bool {
	if st.app.session.me == nil {
		return false
	}
	cur := st.app.session.me.Get()
	if cur == nil {
		return false
	}
	if acc := st.account.Get(); acc != nil {
		if strings.TrimSpace(acc.ID) != "" && acc.ID == cur.ID {
			return true
		}
		if strings.TrimSpace(acc.Name) != "" && strings.EqualFold(acc.Name, cur.Name) {
			return true
		}
	}
	return strings.EqualFold(st.name, cur.Name)
}

func (st *accountProfileState) myID() string {
	if st.app.session.me == nil {
		return ""
	}
	if cur := st.app.session.me.Peek(); cur != nil {
		return strings.TrimSpace(cur.ID)
	}
	return ""
}

func (st *accountProfileState) canActOnRelationship() bool {
	if !st.signedIn || !st.hasRelSrc || st.viewingSelfPeek() {
		return false
	}
	id := st.relationshipTargetID()
	return id != "" && id != st.myID()
}

func (st *accountProfileState) maybeLoadRelationship() {
	if st.relLoaded.Peek() || !st.canActOnRelationship() {
		return
	}
	st.loadRelationship()
}

func (st *accountProfileState) loadRelationship() {
	if !st.canActOnRelationship() {
		st.relLoaded.Set(true)
		return
	}
	id := st.relationshipTargetID()
	st.relLoaded.Set(true)
	st.relLoading.Set(true)
	go func() {
		rel, err := st.relSrc.GetRelationship(st.ctx, id)
		st.c.Post(func() {
			st.relLoading.Set(false)
			if err != nil {
				st.relationship.Set(nil)
				return
			}
			cp := rel
			st.relationship.Set(&cp)
		})
	}()
}

func (st *accountProfileState) runRelationshipAction(action func(context.Context, RelationshipSource, string) error, toast string) {
	if st.relBusy.Get() || !st.hasRelSrc {
		return
	}
	id := st.relationshipTargetID()
	if id == "" {
		return
	}
	st.relBusy.Set(true)
	go func() {
		err := action(st.ctx, st.relSrc, id)
		st.c.Post(func() {
			st.relBusy.Set(false)
			if err != nil {
				showSnackbar(st.c, err.Error())
				return
			}
			if toast != "" {
				showSnackbar(st.c, toast)
			}
			st.relLoaded.Set(false)
			st.loadRelationship()
		})
	}()
}

// ── Summary card ─────────────────────────────────────────────────────────

func (st *accountProfileState) badgesList() []network.AccountBadge {
	list := st.badges.Get()
	if len(list) > 0 {
		return list
	}
	if acc := st.account.Get(); acc != nil && len(acc.Badges) > 0 {
		return acc.Badges
	}
	return nil
}

func (st *accountProfileState) creditsValue() (float64, bool) {
	if cr := st.credits.Get(); cr != nil {
		return *cr, true
	}
	if acc := st.account.Get(); acc != nil && acc.Profile != nil {
		return acc.Profile.SocialCredits, true
	}
	return 0, false
}

func publicAccountPictureURL(server string, acc *network.PublicAccount) string {
	if acc == nil || acc.Profile == nil || acc.Profile.Picture == nil {
		return ""
	}
	return network.FileURL(server, acc.Profile.Picture.ID, acc.Profile.Picture.URL)
}

func publicAccountBackgroundURL(server string, acc *network.PublicAccount) string {
	if acc == nil || acc.Profile == nil || acc.Profile.Background == nil {
		return ""
	}
	return network.FileURL(server, acc.Profile.Background.ID, acc.Profile.Background.URL)
}

// accountNameForPublic renders a public account's display name with its
// username colour, membership tier and marks, mirroring accountNameForAccount.
func accountNameForPublic(acc *network.PublicAccount, fallback string, baseStyle s.Attr) ui.Element {
	name := ""
	var meta accountNameMeta
	if acc != nil {
		name = acc.DisplayName()
		meta.usernameColor = acc.EffectiveUsernameColor()
		meta.perkSubscription = acc.PerkSubscription
		meta.automated = acc.AutomatedID != nil && strings.TrimSpace(*acc.AutomatedID) != ""
		if acc.Profile != nil {
			meta.verification = acc.Profile.Verification
			meta.activeBadge = acc.Profile.ActiveBadge
		}
	}
	if name == "" {
		name = fallback
	}
	return renderAccountNameWithMarks(name, meta, baseStyle)
}

func (st *accountProfileState) summaryCard() ui.Element {
	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		s.Overflow(s.Clip),
	))
	card.Children(func() {
		ui.Dynamic(func() {
			acc := st.account.Get()
			bgURL := publicAccountBackgroundURL(st.server, acc)
			withBanner := bgURL != ""
			if withBanner {
				st.profileBanner(bgURL)
			}
			pad := ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Padding(16), s.Gap(10),
			))
			if withBanner {
				pad.Style(s.Of(s.PaddingTop(40)))
			}
			pad.Children(func() {
				st.identityRow(acc, withBanner)
				st.bioBlock(acc)
				st.profileInfoRows(acc)
				st.badgesRow()
				if acc != nil && acc.PostCount > 0 {
					row := ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(5),
					))
					row.Children(func() {
						iui.GlyphIcon(icons.MaterialDescription).Element(15).Style(s.Of(s.Width(15), s.Height(15), s.TextColor(iui.Faint)))
						ui.Text(locales.PostCount(acc.PostCount)).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
						))
					})
				}
				if st.profileLoading.Get() && acc == nil {
					iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonRows, Rows: 2})
				}
				if msg := st.profileErr.Get(); msg != "" && acc == nil {
					iui.Note(iui.ToneDanger, msg)
					ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.Start))).Children(func() {
						iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
							Size:    iui.SizeSmall,
							OnClick: st.reloadProfile,
						})
					})
				}
			})
		})
	})
	return card
}

func (st *accountProfileState) profileBanner(bgURL string) {
	banner := ui.Box().Style(s.Of(
		s.Width(s.Fill), s.AspectRatio(16.0/7.0), s.Position(s.Relative),
	))
	banner.Children(func() {
		frame := ui.Box().Style(s.Of(
			s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base300),
			s.Overflow(s.Clip), s.Radius(iui.RadiusCard, iui.RadiusCard, 0, 0),
		))
		frame.Children(func() {
			netimage.Image(bgURL, netimage.Options{MaxSide: 1200, Placeholder: iui.Base300}).
				Style(s.Of(s.Width(s.Fill), s.Height(s.Fill)))
		})
		avatar := ui.Box().Style(s.Of(
			s.Position(s.Absolute), s.Left(20), s.Bottom(-30), s.ZIndex(2),
		))
		avatar.Children(func() { st.profileAvatar(64) })
	})
}

func (st *accountProfileState) profileAvatar(px float32) {
	acc := st.account.Get()
	name := st.name
	if acc != nil {
		if n := acc.DisplayName(); n != "" {
			name = n
		}
	}
	ring := ui.Box().Style(s.Of(
		s.Width(px+6), s.Height(px+6), s.Radius((px+6)/2), s.NoShrink(true),
		s.Background(iui.CardBg), s.Align(s.Center), s.Justify(s.Center),
	))
	ring.Children(func() {
		dashCircleAvatar(name, publicAccountPictureURL(st.server, acc), px)
	})
}

func (st *accountProfileState) identityRow(acc *network.PublicAccount, withBanner bool) {
	row := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(12),
	))
	row.Children(func() {
		if !withBanner {
			st.profileAvatar(64)
		}
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(6))).Children(func() {
			nameRow := ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.Gap(8), s.MinWidth(0),
			))
			nameRow.Children(func() {
				if acc != nil {
					accountNameForPublic(acc, st.name, s.Of(
						s.Font(iui.FontSans), s.FontSize(20), s.FontWeight(s.Bold),
						s.LineHeight(1.15), s.TextColor(iui.BaseContent),
					))
					handle := strings.TrimSpace(acc.Name)
					if handle == "" {
						handle = st.name
					}
					handleChip := ui.Box().Style(s.Of(
						s.Padding(2, 8), s.Radius(iui.RadiusChip), s.Background(iui.Base200),
					))
					handleChip.Children(func() {
						ui.Text("@" + handle).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim), s.SingleLine(true),
						))
					})
					if acc.Profile != nil && strings.TrimSpace(acc.Profile.Pronouns) != "" {
						iui.Chip(strings.TrimSpace(acc.Profile.Pronouns))
					}
					if acc.AutomatedID != nil && strings.TrimSpace(*acc.AutomatedID) != "" {
						iui.FilledGlyphIcon(icons.MaterialSmartToy).Element(16).Style(s.Of(
							s.Width(16), s.Height(16), s.TextColor(iui.Dim), s.NoShrink(true),
						)).Tooltip("Automated")
					}
				} else {
					ui.Text("@" + st.name).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(18), s.FontWeight(s.Bold),
						s.TextColor(iui.BaseContent), s.SingleLine(true),
					))
				}
			})
			st.statusRow()
		})
	})
}

func (st *accountProfileState) statusRow() {
	sc := st.status.Get()
	label := locales.StatusOffline()
	dotColor := iui.Line
	if sc != nil {
		if sc.IsOnline && sc.IsIdle {
			label = locales.StatusIdle()
			dotColor = iui.Warning
		} else if sc.IsOnline {
			label = locales.StatusOnline()
			dotColor = iui.Online
		}
		if sc.IsNotDisturb {
			label = locales.StatusNotDisturb()
			dotColor = iui.Error
		} else if sc.Type == 1 {
			label = locales.StatusBusy()
			dotColor = iui.Warning
		}
	}
	row := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.Gap(8),
	))
	row.Children(func() {
		pill := ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5),
			s.Padding(2, 8), s.Radius(iui.RadiusCapsule), s.Background(iui.PillBg),
		))
		pill.Children(func() {
			ui.Box().Style(s.Of(s.Width(8), s.Height(8), s.Radius(4), s.Background(dotColor)))
			ui.Text(label).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim),
			))
		})
		if cr, ok := st.creditsValue(); ok {
			credits := ui.Box().Style(s.Of(
				s.Padding(2, 8), s.Radius(iui.RadiusCapsule), s.Background(iui.RailActiveBg),
			))
			credits.Children(func() {
				ui.Text(locales.SocialCredits(fmt.Sprintf("%.1f", cr))).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11.5), s.FontWeight(s.Semibold),
					s.TextColor(iui.RailActiveInk),
				))
			})
		}
	})
	if sc != nil && strings.TrimSpace(sc.Label) != "" {
		text := strings.TrimSpace(sc.Label)
		if sym := strings.TrimSpace(sc.Symbol); sym != "" {
			text = sym + " " + text
		}
		box := ui.Box().Style(s.Of(
			s.Width(s.Fill), s.Padding(8, 12), s.Radius(iui.RadiusControl), s.Background(iui.Base100),
		))
		box.Children(func() {
			ui.Text(text).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13.5), s.LineHeight(1.4), s.TextColor(iui.BaseContent),
			))
		})
	}
}

// bioBlock renders the collapsible biography: its first line while collapsed
// and the full Markdown document once expanded.
func (st *accountProfileState) bioBlock(acc *network.PublicAccount) {
	if acc == nil || acc.Profile == nil {
		return
	}
	bio := strings.TrimSpace(acc.Profile.Bio)
	if bio == "" {
		return
	}
	expanded := st.bioExpanded.Get()
	row := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(8),
	))
	row.Children(func() {
		body := ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0)))
		body.Children(func() {
			if expanded {
				st.app.markdownContent(bio)
				return
			}
			first := bio
			if idx := strings.IndexByte(first, '\n'); idx >= 0 {
				first = first[:idx]
			}
			ui.Text(strings.TrimSpace(first)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13.5), s.LineHeight(1.45),
				s.TextColor(iui.Dim),
			))
		})
		toggleLabel := locales.Expand()
		if expanded {
			toggleLabel = locales.Collapse()
		}
		toggle := ui.ButtonBase().Label(toggleLabel).Style(s.Of(
			s.Width(s.Fit), s.Padding(2, 2), s.Radius(6), s.Background(s.Transparent),
			s.Hover(s.Background(iui.PillBg)), cardMotion,
		))
		toggle.OnClick(func() { st.bioExpanded.Set(!st.bioExpanded.Peek()) })
		toggle.Children(func() {
			ui.Text(toggleLabel).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold),
				s.TextColor(iui.Primary),
			))
		})
	})
}

func (st *accountProfileState) profileInfoRows(acc *network.PublicAccount) {
	if acc == nil || acc.Profile == nil {
		return
	}
	p := acc.Profile
	infoRow := func(icon iui.Icon, text string) {
		r := ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(6),
		))
		r.Children(func() {
			icon.Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Faint), s.NoShrink(true)))
			ui.Text(text).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12.5), s.LineHeight(1.35), s.TextColor(iui.Dim),
			))
		})
	}
	if loc := strings.TrimSpace(p.Location); loc != "" {
		infoRow(iui.GlyphIcon(icons.MaterialLocationOn), loc)
	}
	if p.Birthday != nil {
		infoRow(iui.GlyphIcon(icons.MaterialEvent), locales.Birthday()+" · "+p.Birthday.Local().Format("2006-01-02"))
	}
	if tz := strings.TrimSpace(p.TimeZone); tz != "" {
		infoRow(iui.GlyphIcon(icons.MaterialSchedule), tz)
	}
}

func (st *accountProfileState) badgesRow() {
	list := st.badgesList()
	if len(list) == 0 {
		return
	}
	wrap := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(6),
	))
	wrap.Children(func() {
		for _, b := range list {
			bIcon, bCol := badgeVisual(b)
			chip := ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4),
				s.Padding(3, 8), s.Radius(iui.RadiusCapsule), s.Background(iui.RailActiveBg),
			))
			if capText := strings.TrimSpace(b.Caption); capText != "" {
				chip.Tooltip(capText)
			}
			chip.Children(func() {
				bIcon.Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(bCol), s.NoShrink(true)))
				ui.Text(b.DisplayLabel()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11.5), s.FontWeight(s.Semibold),
					s.TextColor(iui.RailActiveInk), s.SingleLine(true),
				))
			})
		}
	})
}

// ── Punishment overview card ─────────────────────────────────────────────

func (st *accountProfileState) punishmentCard(pd *punishmentDialogs, c *ui.Context) {
	ui.Dynamic(func() {
		ov := st.overview.Get()
		if ov == nil {
			return
		}
		title := punishmentOverviewTitle(ov.Type)
		card := ui.ButtonBase().Label(title).Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(12, 16), s.Gap(12),
			s.Align(s.Center), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
			s.Hover(s.Background(iui.CardBgHover)), cardMotion,
		))
		card.OnClick(func() {
			st.app.openUserPunishments(pd, c, st.name, ov)
		})
		card.Children(func() {
			iui.GlyphIcon(icons.MaterialWarning).Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.Error), s.NoShrink(true)))
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
				ui.Text(title).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent),
				))
				if reason := strings.TrimSpace(ov.Reason); reason != "" {
					ui.Text(reason).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim), s.SingleLine(true),
					))
				}
			})
			iui.GlyphIcon(icons.MaterialChevronRight).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Faint)))
		})
	})
}

// ── Relationship actions card ────────────────────────────────────────────

type profileCardButtonKind uint8

const (
	profileButtonTonal profileCardButtonKind = iota
	profileButtonOutline
	profileButtonDanger
)

func profileCardButton(label string, icon iui.Icon, kind profileCardButtonKind, disabled, fill bool, onClick func()) ui.Element {
	ink := iui.PrimaryContainerContent
	bg := iui.PrimaryContainer
	hover := iui.PrimaryContainer.Alpha(0.85)
	switch kind {
	case profileButtonOutline:
		ink = iui.BaseContent
		bg = iui.Base100
		hover = iui.PillBg
	case profileButtonDanger:
		ink = iui.Error
		bg = iui.Error.Alpha(0.14)
		hover = iui.Error.Alpha(0.24)
	}
	style := s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Gap(6),
		s.MinHeight(36), s.Padding(8, 12), s.Radius(iui.RadiusCapsule),
		s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
		s.TextColor(ink), s.Background(bg), s.NoShrink(true),
		s.Hover(s.Background(hover)), cardMotion,
	)
	if disabled {
		style = s.Of(style, s.Opacity(0.62))
	}
	if fill {
		style = s.Of(style, s.Grow(1), s.Basis(0), s.MinWidth(0))
	}
	btn := ui.ButtonBase().Label(label).Style(style)
	if kind == profileButtonOutline {
		btn.Style(s.Of(s.BorderWidth(1), s.BorderColor(iui.Line)))
	}
	if disabled {
		btn.Disabled(true)
	} else if onClick != nil {
		btn.OnClick(onClick)
	}
	btn.Children(func() {
		icon.Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(ink), s.NoShrink(true)))
		ui.Text(label).Style(s.Of(s.TextColor(ink)))
	})
	return btn
}

func (st *accountProfileState) actionCard() ui.Element {
	card := ui.Column().Style(s.Of(s.Width(s.Fill)))
	card.Children(func() {
		ui.Dynamic(func() {
			me := st.app.session.me.Get()
			// Reading the status signal keeps the action card reactive when it
			// arrives before the profile and supplies the target account ID.
			_ = st.status.Get()
			if !st.signedIn {
				st.signedOutActionCard()
				return
			}
			if st.viewingSelf() {
				return
			}
			if !st.hasRelSrc || st.relationshipTargetID() == "" {
				return
			}
			body := ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Padding(14), s.Gap(10),
				s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
			))
			myID := ""
			if me != nil {
				myID = strings.TrimSpace(me.ID)
			}
			rel := st.relationship.Get()
			busy := st.relBusy.Get()
			blocked := rel != nil && rel.Status <= network.RelationshipBlocked
			muted := rel != nil && rel.Status == network.RelationshipMuted
			friend := rel != nil && rel.Status >= network.RelationshipFriends
			closeFriend := rel != nil && rel.Status >= network.RelationshipCloseFriend
			pending := rel != nil && rel.Status == network.RelationshipPending
			incoming := pending && myID != "" && rel.RelatedID == myID
			outgoing := pending && !incoming
			friendName := st.profileDisplayName()

			blockAction := func() {
				st.runRelationshipAction(func(ctx context.Context, rs RelationshipSource, id string) error {
					return rs.BlockAccount(ctx, id, "", nil)
				}, locales.UserBlocked())
			}

			body.Children(func() {
				row1 := ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
				))
				row1.Children(func() {
					switch {
					case blocked:
						profileCardButton(locales.UnblockUser(), iui.GlyphIcon(icons.MaterialCheck), profileButtonTonal, busy, true, func() {
							st.runRelationshipAction(func(ctx context.Context, rs RelationshipSource, id string) error {
								return rs.UnblockAccount(ctx, id)
							}, "")
						})
					case incoming:
						profileCardButton(locales.AcceptRequest(), iui.GlyphIcon(icons.MaterialCheck), profileButtonTonal, busy, true, func() {
							st.runRelationshipAction(func(ctx context.Context, rs RelationshipSource, id string) error {
								return rs.AcceptFriendRequest(ctx, id)
							}, locales.FriendRequestAccepted(friendName))
						})
						profileCardButton(locales.DeclineRequest(), iui.GlyphIcon(icons.MaterialClose), profileButtonOutline, busy, true, func() {
							st.runRelationshipAction(func(ctx context.Context, rs RelationshipSource, id string) error {
								return rs.DeclineFriendRequest(ctx, id)
							}, locales.FriendRequestDeclined(friendName))
						})
					case outgoing:
						profileCardButton(locales.WaitingRequest(), iui.GlyphIcon(icons.MaterialSchedule), profileButtonTonal, true, true, nil)
						profileCardButton(locales.CancelRequest(), iui.GlyphIcon(icons.MaterialClose), profileButtonOutline, busy, true, func() {
							st.runRelationshipAction(func(ctx context.Context, rs RelationshipSource, id string) error {
								return rs.CancelFriendRequest(ctx, id)
							}, "")
						})
					case muted:
						profileCardButton(locales.UnmuteUser(), iui.GlyphIcon(icons.MaterialNotifications), profileButtonTonal, busy, true, func() {
							st.runRelationshipAction(func(ctx context.Context, rs RelationshipSource, id string) error {
								return rs.UnmuteAccount(ctx, id)
							}, locales.UserUnmuted())
						})
						profileCardButton(locales.BlockUser(), iui.GlyphIcon(icons.MaterialBlock), profileButtonOutline, busy, true, blockAction)
					case friend:
						profileCardButton(locales.RelationshipFriend(), iui.GlyphIcon(icons.MaterialCheck), profileButtonTonal, true, true, nil)
						profileCardButton(locales.BlockUser(), iui.GlyphIcon(icons.MaterialBlock), profileButtonOutline, busy, true, blockAction)
					default:
						profileCardButton(locales.AddFriend(), iui.GlyphIcon(icons.MaterialPersonAdd), profileButtonTonal, busy, true, func() {
							st.runRelationshipAction(func(ctx context.Context, rs RelationshipSource, id string) error {
								return rs.SendFriendRequest(ctx, id)
							}, locales.FriendRequestSent(friendName))
						})
						profileCardButton(locales.BlockUser(), iui.GlyphIcon(icons.MaterialBlock), profileButtonOutline, busy, true, blockAction)
					}
				})

				if rel != nil && !blocked && !pending {
					row2 := ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(8),
					))
					row2.Children(func() {
						if friend {
							if closeFriend {
								profileCardButton(locales.RemoveCloseFriend(), iui.FilledGlyphIcon(icons.MaterialFavorite), profileButtonOutline, busy, false, func() {
									st.runRelationshipAction(func(ctx context.Context, rs RelationshipSource, id string) error {
										return rs.RemoveCloseFriend(ctx, id)
									}, locales.CloseFriendRemoved())
								})
							} else {
								profileCardButton(locales.AddCloseFriend(), iui.FilledGlyphIcon(icons.MaterialFavorite), profileButtonOutline, busy, false, func() {
									st.runRelationshipAction(func(ctx context.Context, rs RelationshipSource, id string) error {
										return rs.AddCloseFriend(ctx, id)
									}, locales.CloseFriendAdded())
								})
							}
						}
						if !muted {
							profileCardButton(locales.MuteUser(), iui.GlyphIcon(icons.MaterialNotificationsOff), profileButtonOutline, busy, false, func() {
								st.runRelationshipAction(func(ctx context.Context, rs RelationshipSource, id string) error {
									return rs.MuteAccount(ctx, id, "")
								}, locales.UserMuted())
							})
						}
						if friend || muted {
							profileCardButton(locales.ForgotRelationship(), iui.GlyphIcon(icons.MaterialHeartBroken), profileButtonDanger, busy, false, func() {
								st.runRelationshipAction(func(ctx context.Context, rs RelationshipSource, id string) error {
									return rs.DeleteRelationship(ctx, id)
								}, locales.RelationshipDeleted())
							})
						}
					})
				}
				if st.relLoading.Get() {
					iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonRows, Rows: 1})
				}
			})
		})
	})
	return card
}

func (st *accountProfileState) signedOutActionCard() {
	row := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
		s.Padding(14), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
	))
	row.Children(func() {
		iui.Button(locales.SignIn(), iui.ButtonOptions{
			Kind: iui.KindPrimary, Size: iui.SizeSmall, OnClick: st.app.openLogin,
		})
		ui.Text(locales.RelationshipsSignInBody()).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(12.5), s.LineHeight(1.4), s.TextColor(iui.Dim),
			s.Grow(1), s.MinWidth(0),
		))
	})
}

func (st *accountProfileState) profileDisplayName() string {
	if acc := st.account.Peek(); acc != nil {
		if n := acc.DisplayName(); n != "" {
			return n
		}
	}
	return st.name
}

// ── Tabs: badges ─────────────────────────────────────────────────────────

func (st *accountProfileState) badgesTab() {
	ui.Dynamic(func() {
		list := st.badgesList()
		if len(list) == 0 {
			if st.profileLoading.Get() {
				iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonRows, Rows: 2})
				return
			}
			iui.EmptyState(iui.EmptyStateOptions{
				Icon:  iui.GlyphIcon(icons.MaterialCelebration),
				Title: locales.NoBadges(),
			})
			return
		}
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
			for _, b := range list {
				bIcon, bCol := badgeVisual(b)
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(12, 16), s.Gap(12),
					s.Align(s.Center), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
				)).Children(func() {
					bIcon.Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(bCol), s.NoShrink(true)))
					ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
						ui.Text(b.DisplayLabel()).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent),
						))
						if capText := strings.TrimSpace(b.Caption); capText != "" {
							ui.Text(capText).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim),
							))
						}
					})
				})
			}
		})
	})
}

// ── Tabs: timeline ───────────────────────────────────────────────────────

type accountTimelineGroup struct {
	items    []network.AccountProfileTimelineItem
	duration time.Duration
}

func accountTimelineDedupe(items []network.AccountProfileTimelineItem) []network.AccountProfileTimelineItem {
	seen := make(map[string]bool, len(items))
	out := make([]network.AccountProfileTimelineItem, 0, len(items))
	for _, item := range items {
		if item.ID != "" {
			if seen[item.ID] {
				continue
			}
			seen[item.ID] = true
		}
		out = append(out, item)
	}
	return out
}

func accountTimelineSameGroup(a, b network.AccountProfileTimelineItem) bool {
	if a.EventType != b.EventType || a.EventType == 0 {
		return false
	}
	if a.EventType != 1 || a.Activity == nil || b.Activity == nil {
		return false
	}
	actA, actB := a.Activity, b.Activity
	if actA.ManualID == "spotify" || actB.ManualID == "spotify" {
		return false
	}
	if actA.ManualID != actB.ManualID || actA.Kind() != actB.Kind() {
		return false
	}
	if actA.ManualID == "steam" && actA.Meta != nil && actB.Meta != nil {
		return fmt.Sprint(actA.Meta["game_id"]) == fmt.Sprint(actB.Meta["game_id"])
	}
	return strings.TrimSpace(actA.Title) == strings.TrimSpace(actB.Title)
}

func accountTimelineGroups(items []network.AccountProfileTimelineItem, now time.Time) []accountTimelineGroup {
	groups := make([]accountTimelineGroup, 0, len(items))
	for _, item := range items {
		if len(groups) > 0 {
			last := &groups[len(groups)-1]
			if accountTimelineSameGroup(last.items[0], item) {
				last.items = append(last.items, item)
				continue
			}
		}
		groups = append(groups, accountTimelineGroup{items: []network.AccountProfileTimelineItem{item}})
	}
	for i := range groups {
		end := now
		if i > 0 {
			end = groups[i-1].items[0].CreatedAt
		}
		groups[i].duration = end.Sub(groups[i].items[0].CreatedAt)
	}
	return groups
}

func accountTimelineFilterGroups(groups []accountTimelineGroup, filter string) []accountTimelineGroup {
	if filter == "" || filter == "all" {
		return groups
	}
	out := make([]accountTimelineGroup, 0, len(groups))
	for _, g := range groups {
		item := g.items[0]
		kind := ""
		if item.Activity != nil {
			kind = item.Activity.Kind()
		}
		keep := false
		switch filter {
		case "status":
			keep = item.EventType == 0
		case "gaming":
			keep = item.EventType == 1 && kind == "gaming"
		case "music":
			keep = item.EventType == 1 && kind == "music"
		case "workout":
			keep = item.EventType == 1 && (kind == "workout" || kind == "fitness")
		case "other":
			keep = item.EventType == 2 ||
				(item.EventType == 1 && (item.Activity == nil ||
					(kind != "gaming" && kind != "music" && kind != "workout" && kind != "fitness")))
		default:
			keep = true
		}
		if keep {
			out = append(out, g)
		}
	}
	return out
}

func (st *accountProfileState) timelineTab() {
	ui.Dynamic(func() {
		c := st.c
		now := c.Now()
		locale := c.Locale()
		items := st.timeline.Get()
		switch {
		case st.timelineLoading.Get() && len(items) == 0:
			iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 3})
			return
		case st.timelineErr.Get() != "" && len(items) == 0:
			iui.EmptyState(iui.EmptyStateOptions{
				Icon:  iui.GlyphIcon(icons.MaterialWarning),
				Title: locales.FailedLoad(),
				Body:  st.timelineErr.Get(),
				Action: func() {
					iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
						Size:    iui.SizeSmall,
						OnClick: st.reloadTimeline,
					})
				},
			})
			return
		case len(items) == 0:
			iui.EmptyState(iui.EmptyStateOptions{
				Icon:  iui.GlyphIcon(icons.MaterialLightMode),
				Title: locales.NoTimelineItems(),
			})
			return
		}
		groups := accountTimelineGroups(items, now)
		filter := st.timelineFilter.Get()
		filtered := accountTimelineFilterGroups(groups, filter)

		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(10))).Children(func() {
			options := [][2]string{
				{"all", locales.All()},
				{"status", locales.PulsarStatus()},
				{"gaming", locales.PresenceTypeGaming()},
				{"music", locales.PresenceTypeMusic()},
				{"workout", locales.PresenceTypeWorkout()},
				{"other", locales.Unknown()},
			}
			pulsarOptionChips(options,
				func(key string) bool { return filter == key },
				func(key string) { st.timelineFilter.Set(key) },
			)
			if len(filtered) == 0 {
				iui.EmptyState(iui.EmptyStateOptions{
					Icon:  iui.GlyphIcon(icons.MaterialInbox),
					Title: locales.DataEmpty(),
				})
			} else {
				for _, g := range filtered {
					st.timelineRow(now, locale, g)
				}
			}
			if st.timelineHasMore.Get() {
				if msg := st.timelineErr.Get(); msg != "" {
					pulsarErrorText(msg)
				}
				label := locales.LoadMore()
				if st.timelineBusy.Get() {
					label = locales.Processing()
				}
				ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.Center))).Children(func() {
					iui.Button(label, iui.ButtonOptions{
						Kind:     iui.KindNeutral,
						Size:     iui.SizeSmall,
						Disabled: st.timelineBusy.Get(),
						OnClick:  st.loadMoreTimeline,
					})
				})
			}
		})
	})
}

func timelineMetaLine(now time.Time, locale string, createdAt time.Time) string {
	if createdAt.IsZero() {
		return ""
	}
	parts := []string{relativeTime(locale, now, createdAt)}
	if abs := absoluteTime(locale, createdAt); strings.TrimSpace(abs) != "" {
		parts = append(parts, abs)
	}
	return strings.Join(parts, " · ")
}

func timelineDurationText(d time.Duration) string {
	if d <= 0 {
		return ""
	}
	return pulsarFormatDuration(int(d.Seconds()))
}

func profileAnyString(v any) string {
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case float64:
		return strings.TrimSpace(fmt.Sprintf("%.0f", t))
	case int:
		return strconv.Itoa(t)
	default:
		return ""
	}
}

func profileSteamID(v any) string {
	id := profileAnyString(v)
	if id == "" {
		return ""
	}
	for _, r := range id {
		if r < '0' || r > '9' {
			return ""
		}
	}
	return id
}

func profilePresenceArtworkURL(server string, act *network.AccountPresenceActivity) string {
	if act == nil {
		return ""
	}
	provider, _ := act.Meta["provider"].(string)
	gameID := profileSteamID(act.Meta["game_id"])
	if gameID == "" {
		gameID = profileSteamID(act.Meta["app_id"])
	}
	if act.ManualID == "steam" || strings.EqualFold(provider, "steam") {
		if gameID != "" {
			return "https://cdn.cloudflare.steamstatic.com/steam/apps/" + gameID + "/library_600x900.jpg"
		}
	}
	for _, raw := range []string{act.LargeImage, act.SmallImage} {
		if url := resolvePresenceImage(server, raw); url != "" {
			return url
		}
	}
	return ""
}

func (st *accountProfileState) timelineRow(now time.Time, locale string, g accountTimelineGroup) {
	item := g.items[0]
	switch item.EventType {
	case 0:
		st.timelineStatusRow(now, locale, g, item)
	case 1:
		st.timelineActivityRow(now, locale, g, item)
	case 2:
		st.timelineServiceEventRow(now, locale, g, item)
	default:
		card := ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
			s.Padding(12, 16), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		))
		card.Children(func() {
			iui.GlyphIcon(icons.MaterialBolt).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Faint), s.NoShrink(true)))
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
				ui.Text(locales.Unknown()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent),
				))
				if meta := timelineMetaLine(now, locale, item.CreatedAt); meta != "" {
					ui.Text(meta).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(11), s.TextColor(iui.Faint),
					))
				}
			})
		})
	}
}

func profileStatusVisual(sc network.AccountStatus) (iui.Icon, s.Color) {
	switch sc.Type {
	case 1:
		return iui.GlyphIcon(icons.MaterialCancel), iui.Error
	case 2:
		return iui.GlyphIcon(icons.MaterialNotificationsOff), iui.Warning
	case 3:
		return iui.GlyphIcon(icons.MaterialVisibilityOff), iui.Faint
	default:
		if sc.IsNotDisturb {
			return iui.GlyphIcon(icons.MaterialNotificationsOff), iui.Warning
		}
		if sc.IsInvisible {
			return iui.GlyphIcon(icons.MaterialVisibilityOff), iui.Faint
		}
		return iui.GlyphIcon(icons.MaterialRadioButtonUnchecked), iui.Success
	}
}

func (st *accountProfileState) timelineStatusRow(now time.Time, locale string, g accountTimelineGroup, item network.AccountProfileTimelineItem) {
	sc := network.AccountStatus{}
	if item.Status != nil {
		sc = *item.Status
	}
	icon, color := profileStatusVisual(sc)
	label := strings.TrimSpace(sc.Label)
	if label == "" {
		label = locales.StatusUpdated()
	}
	card := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(12),
		s.Padding(12, 16), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
	))
	card.Children(func() {
		iconWrap := ui.Box().Style(s.Of(
			s.Width(36), s.Height(36), s.NoShrink(true), s.Radius(18),
			s.Background(color.Alpha(0.14)), s.Align(s.Center), s.Justify(s.Center),
			s.Position(s.Relative),
		))
		iconWrap.Children(func() {
			icon.Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(color)))
			dotColor := iui.Line
			if sc.IsOnline {
				dotColor = iui.Online
			}
			ui.Box().Style(s.Of(
				s.Position(s.Absolute), s.Right(-2), s.Bottom(-2),
				s.Width(12), s.Height(12), s.Radius(6), s.Background(dotColor),
				s.BorderWidth(2), s.BorderColor(iui.CardBg),
			))
		})
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(4))).Children(func() {
			titleRow := ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(6),
			))
			titleRow.Children(func() {
				if sym := strings.TrimSpace(sc.Symbol); sym != "" {
					ui.Text(sym).Style(s.Of(s.Font(iui.FontSans), s.FontSize(15), s.TextColor(iui.BaseContent)))
				}
				ui.Text(label).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Medium), s.LineHeight(1.35),
					s.TextColor(iui.BaseContent), s.MaxLines(2),
				))
			})
			metaRow := ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.Gap(6),
			))
			metaRow.Children(func() {
				if meta := timelineMetaLine(now, locale, item.CreatedAt); meta != "" {
					ui.Text(meta).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(11), s.TextColor(iui.Faint),
					))
				}
				if app := strings.TrimSpace(sc.AppIdentifier); app != "" {
					appChip := ui.Box().Style(s.Of(
						s.Padding(1, 6), s.Radius(5), s.Background(iui.Base200), s.MaxWidth(220),
					))
					appChip.Children(func() {
						ui.Text(app).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(10), s.TextColor(iui.Dim), s.SingleLine(true),
						))
					})
				}
				if d := timelineDurationText(g.duration.Abs()); d != "" {
					ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2))).Children(func() {
						iui.GlyphIcon(icons.MaterialSchedule).Element(12).Style(s.Of(s.Width(12), s.Height(12), s.TextColor(iui.Faint)))
						ui.Text(d).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(10), s.TextColor(iui.Faint),
						))
					})
				}
			})
		})
		if sc.IsAutomated {
			profileChip("Automated", iui.GlyphIcon(icons.MaterialSmartToy), iui.Secondary)
		}
		if g.count() > 1 {
			profileChip(fmt.Sprintf("x%d", g.count()), iui.Icon{}, iui.Primary)
		}
	})
}

func (g accountTimelineGroup) count() int {
	if len(g.items) == 0 {
		return 0
	}
	return len(g.items)
}

func profileChip(label string, icon iui.Icon, ink s.Color) ui.Element {
	chip := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(3),
		s.Padding(3, 8), s.Radius(iui.RadiusCapsule),
		s.Background(ink.Alpha(0.14)), s.NoShrink(true),
	))
	chip.Children(func() {
		if icon != (iui.Icon{}) {
			icon.Element(13).Style(s.Of(s.Width(13), s.Height(13), s.TextColor(ink)))
		}
		ui.Text(label).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(ink),
			s.SingleLine(true),
		))
	})
	return chip
}

func profileExternalLink(url string) ui.Element {
	btn := ui.ButtonBase().Label(locales.OpenInBrowser()).Tooltip(locales.OpenInBrowser()).Style(s.Of(
		s.Width(22), s.Height(22), s.NoShrink(true), s.Radius(11),
		s.Align(s.Center), s.Justify(s.Center), s.Background(s.Transparent),
		s.Hover(s.Background(iui.PillBg)), cardMotion,
	))
	btn.OnClick(func() { ui.Current().OpenURL(url) })
	btn.Children(func() {
		iui.GlyphIcon(icons.MaterialOpenInNew).Element(13).Style(s.Of(s.Width(13), s.Height(13), s.TextColor(iui.Faint)))
	})
	return btn
}

func (st *accountProfileState) timelineActivityRow(now time.Time, locale string, g accountTimelineGroup, item network.AccountProfileTimelineItem) {
	act := item.Activity
	if act == nil {
		st.timelineStatusRow(now, locale, g, item)
		return
	}
	kind := act.Kind()
	color := presenceActivityColor(kind)
	icon := presenceActivityIcon(kind)
	title := strings.TrimSpace(act.Title)
	if title == "" {
		title = locales.Unknown()
	}
	subtitle := strings.TrimSpace(act.Subtitle)
	caption := strings.TrimSpace(act.Caption)
	artURL := profilePresenceArtworkURL(st.server, act)

	card := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(12),
		s.Padding(12, 16), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
	))
	card.Children(func() {
		iconWrap := ui.Box().Style(s.Of(
			s.Width(36), s.Height(36), s.NoShrink(true), s.Radius(18),
			s.Background(color.Alpha(0.14)), s.Align(s.Center), s.Justify(s.Center),
		))
		iconWrap.Children(func() {
			icon.Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(color)))
		})
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(3))).Children(func() {
			topRow := ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.Gap(6),
			))
			topRow.Children(func() {
				profileChip(presenceActivityLabel(kind, true), iui.Icon{}, color)
				if g.count() > 1 && act.ManualID != "spotify" {
					profileChip(fmt.Sprintf("x%d", g.count()), iui.Icon{}, iui.Primary)
				}
				if d := timelineDurationText(g.duration.Abs()); d != "" {
					ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2))).Children(func() {
						iui.GlyphIcon(icons.MaterialSchedule).Element(12).Style(s.Of(s.Width(12), s.Height(12), s.TextColor(iui.Faint)))
						ui.Text(d).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(10), s.TextColor(iui.Faint),
						))
					})
				}
			})
			titleRow := ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(4), s.MinWidth(0),
			))
			titleRow.Children(func() {
				ui.Text(title).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
					s.TextColor(iui.BaseContent), s.SingleLine(true),
				))
				if u := strings.TrimSpace(act.TitleURL); u != "" {
					profileExternalLink(u)
				}
			})
			if subtitle != "" {
				subRow := ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(4), s.MinWidth(0),
				))
				subRow.Children(func() {
					ui.Text(subtitle).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
					))
					if u := strings.TrimSpace(act.SubtitleURL); u != "" {
						profileExternalLink(u)
					}
				})
			}
			if caption != "" && caption != subtitle {
				ui.Text(caption).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11), s.TextColor(iui.Faint), s.SingleLine(true),
				))
			}
			if meta := timelineMetaLine(now, locale, item.CreatedAt); meta != "" {
				ui.Text(meta).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11), s.TextColor(iui.Faint), s.SingleLine(true),
				))
			}
		})
		if artURL != "" {
			thumb := ui.Box().Style(s.Of(
				s.Width(48), s.Height(48), s.NoShrink(true),
				s.Radius(iui.RadiusInput), s.Overflow(s.Clip), s.Background(iui.Base300),
			))
			thumb.Children(func() {
				netimage.Image(artURL, netimage.Options{
					Placeholder: iui.Base300, Fit: ui.Cover, MaxSide: 160,
				}).Style(s.Of(s.Width(s.Fill), s.Height(s.Fill)))
			})
		}
	})
}

func (st *accountProfileState) timelineServiceEventRow(now time.Time, locale string, g accountTimelineGroup, item network.AccountProfileTimelineItem) {
	eventType := ""
	var payload map[string]any
	if item.Event != nil {
		eventType = strings.TrimSpace(item.Event.EventType)
		payload = item.Event.Payload
	}
	workStatus := profileAnyString(payload["status"])
	color := serviceEventAccentColor(eventType, workStatus)
	icon := serviceEventIcon(eventType, workStatus)
	label := serviceEventLabel(eventType)

	card := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(12),
		s.Padding(12, 16), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
	))
	card.Children(func() {
		iconWrap := ui.Box().Style(s.Of(
			s.Width(36), s.Height(36), s.NoShrink(true), s.Radius(18),
			s.Background(color.Alpha(0.14)), s.Align(s.Center), s.Justify(s.Center),
		))
		iconWrap.Children(func() {
			icon.Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(color)))
		})
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			titleRow := ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.Gap(6),
			))
			titleRow.Children(func() {
				ui.Text(label).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
					s.TextColor(iui.BaseContent), s.SingleLine(true),
				))
				if ws := workStatusLabel(workStatus); ws != "" {
					profileChip(ws, iui.Icon{}, color)
				}
				if g.count() > 1 {
					profileChip(fmt.Sprintf("x%d", g.count()), iui.Icon{}, iui.Primary)
				}
			})
			sub := []string{}
			if item.Event != nil && strings.TrimSpace(item.Event.Source) != "" {
				sub = append(sub, strings.TrimSpace(item.Event.Source))
			}
			if meta := timelineMetaLine(now, locale, item.CreatedAt); meta != "" {
				sub = append(sub, meta)
			}
			if len(sub) > 0 {
				ui.Text(strings.Join(sub, " · ")).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11), s.TextColor(iui.Faint), s.SingleLine(true),
				))
			}
		})
	})
}

// ── Tabs: board ──────────────────────────────────────────────────────────

func boardPayloadValue(payload map[string]any, key string) any {
	if payload == nil {
		return nil
	}
	value, ok := payload[key]
	if !ok {
		return nil
	}
	if envelope, ok := value.(map[string]any); ok {
		if inner, has := envelope["value"]; has {
			return inner
		}
	}
	return value
}

func boardPayloadString(payload map[string]any, key string) string {
	switch v := boardPayloadValue(payload, key).(type) {
	case string:
		return strings.TrimSpace(v)
	default:
		return ""
	}
}

func boardPayloadBool(payload map[string]any, key string, fallback bool) bool {
	switch v := boardPayloadValue(payload, key).(type) {
	case bool:
		return v
	case string:
		if parsed, err := strconv.ParseBool(strings.TrimSpace(v)); err == nil {
			return parsed
		}
	}
	return fallback
}

func boardPayloadStrings(payload map[string]any, key string) []string {
	var out []string
	switch v := boardPayloadValue(payload, key).(type) {
	case []any:
		for _, item := range v {
			if text, ok := item.(string); ok && strings.TrimSpace(text) != "" {
				out = append(out, strings.TrimSpace(text))
			}
		}
	case []string:
		for _, item := range v {
			if text := strings.TrimSpace(item); text != "" {
				out = append(out, text)
			}
		}
	}
	return out
}

func boardFileIDs(payload map[string]any) []string {
	if ids := boardPayloadStrings(payload, "file_ids"); len(ids) > 0 {
		return ids
	}
	if id := boardPayloadString(payload, "file_id"); id != "" {
		return []string{id}
	}
	return nil
}

func boardLinkTarget(raw string) string {
	value := strings.TrimSpace(raw)
	if value == "" {
		return ""
	}
	if strings.HasPrefix(value, "http://") || strings.HasPrefix(value, "https://") {
		return value
	}
	return "https://" + strings.TrimPrefix(value, "//")
}

func boardLinkHost(raw string) string {
	target := boardLinkTarget(raw)
	if target == "" {
		return ""
	}
	parsed, err := url.Parse(target)
	if err != nil || parsed.Host == "" {
		return raw
	}
	return strings.TrimPrefix(parsed.Host, "www.")
}

// boardImageURL resolves a widget image source to a URL: an absolute http(s)
// URL stays as it is, any other value is a drive file ID.
func (st *accountProfileState) boardImageURL(raw string) string {
	value := strings.TrimSpace(raw)
	if value == "" {
		return ""
	}
	if strings.HasPrefix(value, "http://") || strings.HasPrefix(value, "https://") {
		return value
	}
	return network.FileURL(st.server, value, "")
}

func (st *accountProfileState) boardTab() {
	ui.Dynamic(func() {
		if !st.hasAccountSrc {
			iui.EmptyState(iui.EmptyStateOptions{
				Icon:  iui.GlyphIcon(icons.MaterialGridView),
				Title: locales.NoBoardItems(),
			})
			return
		}
		if !st.boardLoaded.Get() {
			iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 2})
			return
		}
		if msg := st.boardErr.Get(); msg != "" && len(st.board.Get()) == 0 {
			iui.EmptyState(iui.EmptyStateOptions{
				Icon:  iui.GlyphIcon(icons.MaterialWarning),
				Title: locales.FailedLoad(),
				Body:  msg,
				Action: func() {
					iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
						Size:    iui.SizeSmall,
						OnClick: st.reloadBoard,
					})
				},
			})
			return
		}
		items := st.board.Get()
		if len(items) == 0 {
			// Solian falls back to the default board when an account saved none.
			items = boardNormalize(nil, true)
		} else {
			items = boardNormalize(items, false)
		}
		visible := make([]network.AccountBoardItem, 0, len(items))
		for _, item := range items {
			if item.IsEnabled {
				visible = append(visible, item)
			}
		}
		sort.SliceStable(visible, func(i, j int) bool { return visible[i].Order < visible[j].Order })
		// Solian folds legacy `connections` items into the single links section.
		filtered := visible[:0]
		hasLinks := false
		for _, item := range visible {
			if item.Kind == 0 && (item.WidgetKey == "links" || item.WidgetKey == "connections") {
				if hasLinks {
					continue
				}
				hasLinks = true
			}
			filtered = append(filtered, item)
		}
		visible = filtered
		if len(visible) == 0 {
			iui.EmptyState(iui.EmptyStateOptions{
				Icon:  iui.GlyphIcon(icons.MaterialGridView),
				Title: locales.NoBoardItems(),
			})
			return
		}
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(12))).Children(func() {
			for _, item := range visible {
				st.boardWidget(item)
			}
		})
	})
}

// boardWidgetCard wraps a widget body in the board card look: an optional
// banner image and background image from the widget payload.
func (st *accountProfileState) boardWidgetCard(item network.AccountBoardItem, body func()) {
	payload := item.Payload
	background := st.boardImageURL(boardPayloadString(payload, "background"))
	image := st.boardImageURL(boardPayloadString(payload, "image"))

	content := func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(16), s.Gap(10))).Children(body)
	}

	if image != "" {
		card := ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg), s.Overflow(s.Clip),
		))
		card.Children(func() {
			banner := ui.Box().Style(s.Of(
				s.Width(s.Fill), s.AspectRatio(16.0/5.0), s.Background(iui.Base300),
			))
			banner.Children(func() {
				netimage.Image(image, netimage.Options{MaxSide: 1024, Placeholder: iui.Base300}).
					Style(s.Of(s.Width(s.Fill), s.Height(s.Fill)))
			})
			content()
		})
		return
	}

	card := ui.Box().Style(s.Of(
		s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		s.Overflow(s.Clip), s.Position(s.Relative),
	))
	if background != "" {
		card.Children(func() {
			backdrop := ui.Box().Style(s.Of(
				s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0),
				s.Background(iui.Base300),
			))
			backdrop.Children(func() {
				netimage.Image(background, netimage.Options{MaxSide: 1024, Placeholder: iui.Base300}).
					Style(s.Of(s.Width(s.Fill), s.Height(s.Fill)))
			})
			ui.Box().Style(s.Of(
				s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0),
				s.Background(iui.Base100.Alpha(0.85)),
			))
			content()
		})
		return
	}
	card.Children(content)
}

func (st *accountProfileState) boardWidget(item network.AccountBoardItem) {
	if item.Kind == 1 {
		st.boardCustomWidget(item)
		return
	}
	key := strings.TrimSpace(item.WidgetKey)
	payload := item.Payload
	switch key {
	case "badges":
		st.boardWidgetCard(item, func() { st.boardBadgesWidget(payload) })
	case "bio":
		st.boardWidgetCard(item, func() { st.boardBioWidget(payload) })
	case "links", "connections":
		st.boardWidgetCard(item, func() { st.boardLinksWidget() })
	case "notable_days":
		st.boardWidgetCard(item, func() { st.boardNotableDaysWidget(payload) })
	case "social_credits":
		st.boardWidgetCard(item, func() { st.boardSocialCreditsWidget(payload) })
	case "leveling":
		st.boardWidgetCard(item, func() { st.boardLevelingWidget() })
	case "contacts":
		st.boardWidgetCard(item, func() { st.boardContactsWidget() })
	case "publishers":
		st.boardWidgetCard(item, func() { st.boardPublishersWidget() })
	case "fortune":
		st.boardWidgetCard(item, func() { st.boardFortuneWidget() })
	case "verification":
		st.boardWidgetCard(item, func() { st.boardVerificationWidget() })
	case "activity":
		st.boardWidgetCard(item, func() { st.boardActivityWidget() })
	case "text":
		st.boardWidgetCard(item, func() {
			if content := boardPayloadString(payload, "content"); content != "" {
				st.app.markdownContent(content)
			} else {
				pulsarHint(locales.DataEmpty())
			}
		})
	case "image":
		st.boardWidgetCard(item, func() { st.boardImageWidgets(payload) })
	default:
		title := key
		if title == "" {
			title = "Widget"
		}
		st.boardWidgetCard(item, func() {
			_, label, desc := boardPrebuiltInfo(key)
			text := title
			if label != "" && label != key {
				text = label
			}
			pulsarSectionHeader(iui.GlyphIcon(icons.MaterialDescription), text, func() {
				if key != "" && text != key {
					iui.Chip(key)
				}
			})
			if desc != "" {
				pulsarHint(desc)
			} else {
				pulsarHint(locales.DataEmpty())
			}
		})
	}
}

func (st *accountProfileState) boardCustomWidget(item network.AccountBoardItem) {
	payment := item.Payload
	appID := strings.TrimSpace(derefString(item.CustomAppID))
	widgetKey := strings.TrimSpace(derefString(item.CustomAppWidgetKey))
	if appID == "" {
		switch widgetKey {
		case "text":
			st.boardWidgetCard(item, func() {
				if content := boardPayloadString(payment, "content"); content != "" {
					st.app.markdownContent(content)
				} else {
					pulsarHint(locales.DataEmpty())
				}
			})
			return
		case "attachment":
			st.boardWidgetCard(item, func() { st.boardImageWidgets(payment) })
			return
		}
	}
	title := widgetKey
	if title == "" {
		title = locales.BoardCustomAppWidget()
	}
	st.boardWidgetCard(item, func() {
		pulsarSectionHeader(iui.GlyphIcon(icons.MaterialDashboardCustomize), title, nil)
		pulsarHint(locales.BoardWidgetNotConfigured())
	})
}

func (st *accountProfileState) boardImageWidgets(payload map[string]any) {
	ids := boardFileIDs(payload)
	if len(ids) == 0 {
		pulsarHint(locales.DataEmpty())
		return
	}
	for _, id := range ids {
		url := st.boardImageURL(id)
		if url == "" {
			continue
		}
		box := ui.Box().Style(s.Of(
			s.Width(s.Fill), s.AspectRatio(16.0/9.0), s.Radius(12),
			s.Overflow(s.Clip), s.Background(iui.Base300),
		))
		box.Children(func() {
			netimage.Image(url, netimage.Options{MaxSide: 1024, Placeholder: iui.Base300}).
				Style(s.Of(s.Width(s.Fill), s.Height(s.Fill)))
		})
	}
}

func (st *accountProfileState) boardBadgesWidget(payload map[string]any) {
	showCount := boardPayloadBool(payload, "show_count", true)
	list := st.badgesList()
	pulsarSectionHeader(iui.GlyphIcon(icons.MaterialWorkspacePremium), locales.Badges(), func() {
		if showCount && len(list) > 0 {
			iui.Chip(strconv.Itoa(len(list)))
		}
	})
	if len(list) == 0 {
		pulsarHint(locales.NoBadges())
		return
	}
	wrap := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(6),
	))
	wrap.Children(func() {
		for _, b := range list {
			bIcon, bCol := badgeVisual(b)
			chip := ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4),
				s.Padding(4, 9), s.Radius(iui.RadiusCapsule), s.Background(iui.RailActiveBg),
			))
			if capText := strings.TrimSpace(b.Caption); capText != "" {
				chip.Tooltip(capText)
			}
			chip.Children(func() {
				bIcon.Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(bCol), s.NoShrink(true)))
				ui.Text(b.DisplayLabel()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold),
					s.TextColor(iui.RailActiveInk), s.SingleLine(true),
				))
			})
		}
	})
}

func (st *accountProfileState) boardBioWidget(payload map[string]any) {
	pulsarSectionHeader(iui.GlyphIcon(icons.MaterialDescription), locales.Bio(), nil)
	acc := st.account.Get()
	if acc == nil || acc.Profile == nil || strings.TrimSpace(acc.Profile.Bio) == "" {
		pulsarHint(locales.AccountDescriptionNone())
		return
	}
	st.app.markdownContent(strings.TrimSpace(acc.Profile.Bio))
}

func (st *accountProfileState) boardLinksWidget() {
	pulsarSectionHeader(iui.GlyphIcon(icons.MaterialLink), locales.Links(), nil)
	acc := st.account.Get()
	if acc == nil || acc.Profile == nil || len(acc.Profile.Links) == 0 {
		pulsarHint(locales.DataEmpty())
		return
	}
	for _, link := range acc.Profile.Links {
		target := boardLinkTarget(link.URL)
		name := strings.TrimSpace(link.Name)
		if name == "" {
			name = boardLinkHost(link.URL)
		}
		if name == "" {
			continue
		}
		row := ui.ButtonBase().Label(name).Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
			s.Padding(9, 12), s.Radius(iui.RadiusControl), s.Background(iui.Base100),
			s.Hover(s.Background(iui.CardBgHover)), cardMotion,
		))
		if target != "" {
			row.OnClick(func() { ui.Current().OpenURL(target) })
		}
		row.Children(func() {
			iui.GlyphIcon(icons.MaterialOpenInNew).Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(iui.Primary), s.NoShrink(true)))
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(1))).Children(func() {
				ui.Text(name).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Medium),
					s.TextColor(iui.BaseContent), s.SingleLine(true),
				))
				if host := boardLinkHost(link.URL); host != "" {
					ui.Text(host).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim), s.SingleLine(true),
					))
				}
			})
			iui.GlyphIcon(icons.MaterialChevronRight).Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Faint)))
		})
	}
}

func (st *accountProfileState) boardNotableDaysWidget(payload map[string]any) {
	showBirthday := boardPayloadBool(payload, "show_birthday", true)
	showJoined := boardPayloadBool(payload, "show_joined", true)
	pulsarSectionHeader(iui.GlyphIcon(icons.MaterialCalendarMonth), locales.NotableDay(), nil)
	acc := st.account.Get()
	row := func(icon iui.Icon, title, date string) {
		r := ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
			s.Padding(8, 10), s.Radius(iui.RadiusControl), s.Background(iui.Base100),
		))
		r.Children(func() {
			icon.Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Primary), s.NoShrink(true)))
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(1))).Children(func() {
				ui.Text(title).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Medium), s.TextColor(iui.BaseContent),
				))
				if date != "" {
					ui.Text(date).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim),
					))
				}
			})
		})
	}
	shown := false
	if acc != nil && showJoined && !acc.CreatedAt.IsZero() {
		row(iui.GlyphIcon(icons.MaterialCalendarMonth), "Solar Network", acc.CreatedAt.Local().Format("2006-01-02"))
		shown = true
	}
	if acc != nil && showBirthday && acc.Profile != nil && acc.Profile.Birthday != nil {
		row(iui.GlyphIcon(icons.MaterialEvent), locales.Birthday(), acc.Profile.Birthday.Local().Format("2006-01-02"))
		shown = true
	}
	if !shown {
		pulsarHint(locales.DataEmpty())
	}
}

func socialCreditsLevel(value float64) int {
	switch {
	case value < 100:
		return -1
	case value < 200:
		return 0
	case value < 300:
		return 1
	default:
		return 2
	}
}

func (st *accountProfileState) boardSocialCreditsWidget(payload map[string]any) {
	showGraph := boardPayloadBool(payload, "show_graph", false)
	pulsarSectionHeader(iui.GlyphIcon(icons.MaterialThumbUp), locales.BoardSocialCredits(), nil)
	value, ok := st.creditsValue()
	if !ok {
		pulsarHint(locales.DataEmpty())
		return
	}
	level := socialCreditsLevel(value)
	if acc := st.account.Get(); acc != nil && acc.Profile != nil {
		level = acc.Profile.SocialCreditsLevel
	}
	levelLabel := locales.SocialCreditsNormal()
	levelColor := iui.Primary
	switch level {
	case -1:
		levelLabel = locales.SocialCreditsPoor()
		levelColor = iui.Error
	case 0:
		levelLabel = locales.SocialCreditsNormal()
		levelColor = iui.Primary
	case 1:
		levelLabel = locales.SocialCreditsGood()
		levelColor = iui.Success
	default:
		levelLabel = locales.SocialCreditsExcellent()
		levelColor = iui.Warning
	}
	row := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(12),
	))
	row.Children(func() {
		tile := ui.Box().Style(s.Of(
			s.Width(56), s.Height(56), s.NoShrink(true), s.Radius(16),
			s.Background(levelColor.Alpha(0.15)), s.Align(s.Center), s.Justify(s.Center),
		))
		tile.Children(func() {
			iui.FilledGlyphIcon(icons.MaterialStar).Element(26).Style(s.Of(s.Width(26), s.Height(26), s.TextColor(levelColor)))
		})
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			ui.Text(fmt.Sprintf("%.2f", value)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(22), s.FontWeight(s.Bold), s.TextColor(levelColor),
			))
			ui.Text(levelLabel).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
			))
		})
	})
	if showGraph {
		ratio := value / 100.0
		if ratio < 0 {
			ratio = 0
		}
		if ratio > 1 {
			ratio = 1
		}
		ui.ProgressBar(func() float64 { return ratio }).Style(s.Of(
			s.Width(s.Fill), s.Height(6), s.TextColor(levelColor),
		))
	}
}

func (st *accountProfileState) boardLevelingWidget() {
	pulsarSectionHeader(iui.GlyphIcon(icons.MaterialTrendingUp), locales.Leveling(), nil)
	acc := st.account.Get()
	if acc == nil || acc.Profile == nil {
		pulsarHint(locales.DataEmpty())
		return
	}
	profile := acc.Profile
	row := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(12),
	))
	row.Children(func() {
		badge := ui.Box().Style(s.Of(
			s.Width(56), s.Height(56), s.NoShrink(true), s.Radius(16),
			s.Background(iui.PrimaryContainer), s.Align(s.Center), s.Justify(s.Center),
		))
		badge.Children(func() {
			ui.Text(strconv.Itoa(profile.Level)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(22), s.FontWeight(s.Bold),
				s.TextColor(iui.PrimaryContainerContent),
			))
		})
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(4))).Children(func() {
			ui.Text(locales.LevelingProgressLevel(profile.Level)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent),
			))
			progress := profile.LevelingProgress
			if progress < 0 {
				progress = 0
			}
			if progress > 1 {
				progress = 1
			}
			ui.ProgressBar(func() float64 { return progress }).Style(s.Of(
				s.Width(s.Fill), s.Height(6), s.TextColor(levelingStageColor(profile.Level)),
			))
			ui.Text(formatCompactExp(profile.Experience) + " XP").Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim),
			))
		})
	})
}

func boardContactTypeLabel(kind int) string {
	switch kind {
	case 0:
		return locales.ContactMethodTypeEmail()
	case 1:
		return locales.ContactMethodTypePhone()
	default:
		return locales.ContactMethodTypeAddress()
	}
}

func (st *accountProfileState) boardContactsWidget() {
	pulsarSectionHeader(iui.GlyphIcon(icons.MaterialContactMail), locales.ContactMethod(), nil)
	acc := st.account.Get()
	if acc == nil {
		pulsarHint(locales.ContactsEmpty())
		return
	}
	shown := false
	for _, contact := range acc.Contacts {
		if !contact.IsPublic {
			continue
		}
		content := strings.TrimSpace(contact.Content)
		if content == "" {
			continue
		}
		shown = true
		row := ui.ButtonBase().Label(content).Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
			s.Padding(8, 10), s.Radius(iui.RadiusControl), s.Background(iui.Base100),
			s.Hover(s.Background(iui.CardBgHover)), cardMotion,
		))
		kind := contact.Type
		row.OnClick(func() {
			switch kind {
			case 0:
				ui.Current().OpenURL("mailto:" + content)
			case 1:
				ui.Current().OpenURL("tel:" + content)
			default:
				ui.Current().WriteClipboard(content)
			}
		})
		row.Children(func() {
			icon := iui.GlyphIcon(icons.MaterialContactMail)
			if kind == 1 {
				icon = iui.GlyphIcon(icons.MaterialContactMail)
			}
			icon.Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Primary), s.NoShrink(true)))
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(1))).Children(func() {
				ui.Text(content).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Medium),
					s.TextColor(iui.BaseContent), s.SingleLine(true),
				))
				ui.Text(boardContactTypeLabel(kind)).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11), s.TextColor(iui.Dim),
				))
			})
			iui.GlyphIcon(icons.MaterialChevronRight).Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Faint)))
		})
	}
	if !shown {
		pulsarHint(locales.ContactsEmpty())
	}
}

func (st *accountProfileState) boardPublishersWidget() {
	pulsarSectionHeader(iui.GlyphIcon(icons.MaterialStorefront), locales.Publishers(), nil)
	list := st.publishers.Get()
	if len(list) == 0 {
		pulsarHint(locales.DescriptionNone())
		return
	}
	for i := range list {
		pub := list[i]
		name := strings.TrimSpace(pub.Nick)
		if name == "" {
			name = strings.TrimSpace(pub.Name)
		}
		if name == "" {
			name = locales.UnknownPublisher()
		}
		row := ui.ButtonBase().Label(name).Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
			s.Padding(8, 10), s.Radius(iui.RadiusControl), s.Background(iui.Base100),
			s.Hover(s.Background(iui.CardBgHover)), cardMotion,
		))
		row.OnClick(func() { st.app.openPublisher(&pub) })
		row.Children(func() {
			av := ui.Box().Style(s.Of(s.Width(36), s.Height(36), s.NoShrink(true)))
			av.Children(func() {
				remoteAvatar(name, network.PublisherAvatarURL(st.server, &pub), iui.AvatarOptions{Size: iui.AvatarSm})
			})
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(1))).Children(func() {
				ui.Text(name).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Medium),
					s.TextColor(iui.BaseContent), s.SingleLine(true),
				))
				if slug := strings.TrimSpace(pub.Name); slug != "" && slug != name {
					ui.Text("@" + slug).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim), s.SingleLine(true),
					))
				}
			})
			iui.GlyphIcon(icons.MaterialChevronRight).Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Faint)))
		})
	}
}

func (st *accountProfileState) boardFortuneWidget() {
	pulsarSectionHeader(iui.GlyphIcon(icons.MaterialBolt), locales.FortuneGraph(), nil)
	pulsarHint(locales.DataEmpty())
}

func (st *accountProfileState) boardVerificationWidget() {
	pulsarSectionHeader(iui.FilledGlyphIcon(icons.MaterialVerified), locales.Verification(), nil)
	acc := st.account.Get()
	if acc == nil || acc.Profile == nil || acc.Profile.Verification == nil {
		pulsarHint(locales.DataEmpty())
		return
	}
	mark := acc.Profile.Verification
	icon, color := verificationMarkVisual(mark)
	row := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(10),
		s.Padding(10, 12), s.Radius(iui.RadiusControl), s.Background(iui.Base100),
	))
	row.Children(func() {
		icon.Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(color), s.NoShrink(true)))
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			title := strings.TrimSpace(mark.Title)
			if title == "" {
				title = locales.Verification()
			}
			ui.Text(title).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent),
			))
			if desc := strings.TrimSpace(mark.Description); desc != "" {
				ui.Text(desc).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.LineHeight(1.4), s.TextColor(iui.Dim),
				))
			}
		})
	})
}

func (st *accountProfileState) boardActivityWidget() {
	pulsarSectionHeader(iui.GlyphIcon(icons.MaterialPodcasts), locales.ActivityPresence(), nil)
	list := st.activities.Get()
	if len(list) == 0 {
		if !st.hasPresenceSrc {
			pulsarHint(locales.DataEmpty())
			return
		}
		pulsarHint(locales.DataEmpty())
		return
	}
	for i := range list {
		act := list[i]
		kind := act.Kind()
		color := presenceActivityColor(kind)
		icon := presenceActivityIcon(kind)
		title := strings.TrimSpace(act.Title)
		if title == "" {
			title = locales.Unknown()
		}
		row := ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
			s.Padding(8, 10), s.Radius(iui.RadiusControl), s.Background(iui.Base100),
		))
		row.Children(func() {
			iconWrap := ui.Box().Style(s.Of(
				s.Width(36), s.Height(36), s.NoShrink(true), s.Radius(18),
				s.Background(color.Alpha(0.14)), s.Align(s.Center), s.Justify(s.Center),
			))
			iconWrap.Children(func() {
				icon.Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(color)))
			})
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
				titleRow := ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(4), s.MinWidth(0),
				))
				titleRow.Children(func() {
					ui.Text(title).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
						s.TextColor(iui.BaseContent), s.SingleLine(true),
					))
					if u := strings.TrimSpace(act.TitleURL); u != "" {
						profileExternalLink(u)
					}
				})
				subtitle := strings.TrimSpace(act.Subtitle)
				if subtitle == "" {
					subtitle = presenceActivityLabel(kind, true)
				}
				ui.Text(subtitle).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
				))
				if caption := strings.TrimSpace(act.Caption); caption != "" && caption != subtitle {
					ui.Text(caption).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(11), s.TextColor(iui.Faint), s.SingleLine(true),
					))
				}
			})
			if artURL := profilePresenceArtworkURL(st.server, &act); artURL != "" {
				thumb := ui.Box().Style(s.Of(
					s.Width(40), s.Height(40), s.NoShrink(true), s.Radius(10),
					s.Overflow(s.Clip), s.Background(iui.Base300),
				))
				thumb.Children(func() {
					netimage.Image(artURL, netimage.Options{
						Placeholder: iui.Base300, Fit: ui.Cover, MaxSide: 140,
					}).Style(s.Of(s.Width(s.Fill), s.Height(s.Fill)))
				})
			}
		})
	}
}

// ── Tabs: Solink (Pulsar) ────────────────────────────────────────────────

func (st *accountProfileState) loadPulsar() {
	if st.pulsarLoaded.Peek() {
		return
	}
	st.pulsarLoaded.Set(true)
	if !st.hasPulsarSrc || st.name == "" {
		return
	}
	st.goNowPlaying()
	st.goStats()
	st.reloadPulsarHistory()
	if st.viewingSelfPeek() && st.signedIn {
		st.shelfLoading.Set(true)
		st.goWorkShelves()
	} else {
		st.shelfLoading.Set(true)
		st.goPublicShelves()
		st.favLoading.Set(true)
		st.goFavourites()
	}
}

func (st *accountProfileState) goNowPlaying() {
	st.npLoading.Set(true)
	go func() {
		list, err := st.pulsarSrc.ListPulsarUserNowPlaying(st.ctx, st.name)
		st.c.Post(func() {
			st.npLoading.Set(false)
			if err == nil {
				st.nowPlaying.Set(list)
			}
		})
	}()
}

func (st *accountProfileState) goStats() {
	st.statsLoading.Set(true)
	st.statsErr.Set("")
	go func() {
		stats, err := st.pulsarSrc.GetPulsarUserStats(st.ctx, st.name, "")
		st.c.Post(func() {
			st.statsLoading.Set(false)
			if err != nil {
				st.statsErr.Set(err.Error())
				return
			}
			st.stats.Set(stats)
		})
	}()
}

func (st *accountProfileState) reloadPulsarHistory() {
	if !st.hasPulsarSrc {
		return
	}
	st.histErr.Set("")
	st.histLoading.Set(true)
	st.histBusy.Set(false)
	st.goHistory(0, false)
}

func (st *accountProfileState) loadMorePulsarHistory() {
	if !st.hasPulsarSrc || st.histBusy.Get() {
		return
	}
	st.histBusy.Set(true)
	st.histErr.Set("")
	st.goHistory(st.histOffset.Peek(), true)
}

func (st *accountProfileState) goHistory(off int, appendMode bool) {
	domain := st.histDomain.Peek()
	go func() {
		items, total, err := st.pulsarSrc.ListPulsarUserHistory(st.ctx, st.name, domain, off, profileHistoryPageSize)
		st.c.Post(func() {
			st.histLoading.Set(false)
			st.histBusy.Set(false)
			if err != nil {
				st.histErr.Set(err.Error())
				return
			}
			st.histErr.Set("")
			if appendMode {
				next := append(append([]network.PulsarScrobble(nil), st.history.Peek()...), items...)
				st.history.Set(next)
			} else {
				st.history.Set(items)
			}
			st.histOffset.Set(off + len(items))
			st.histTotal.Set(total)
		})
	}()
}

func (st *accountProfileState) goPublicShelves() {
	go func() {
		list, err := st.pulsarSrc.ListPulsarUserShelves(st.ctx, st.name)
		st.c.Post(func() {
			st.shelfLoading.Set(false)
			if err != nil {
				st.shelfErr.Set(err.Error())
				return
			}
			st.shelfErr.Set("")
			st.shelves.Set(list)
		})
	}()
}

func (st *accountProfileState) goFavourites() {
	go func() {
		items, err := st.pulsarSrc.ListPulsarUserFavourites(st.ctx, st.name, network.PulsarDomainMusic)
		st.c.Post(func() {
			st.favLoading.Set(false)
			if err == nil {
				st.favourites.Set(items)
			}
		})
	}()
}

func (st *accountProfileState) goWorkShelves() {
	go func() {
		list, _, err := st.pulsarSrc.ListPulsarCollections(st.ctx, network.PulsarCollectionQuery{Take: 50})
		full := make([]network.PulsarCollection, 0, len(list))
		if err == nil {
			for i := range list {
				coll := list[i]
				if len(coll.Items) == 0 && strings.TrimSpace(coll.ID) != "" {
					if detail, derr := st.pulsarSrc.GetPulsarCollection(st.ctx, coll.ID); derr == nil {
						coll = detail
					}
				}
				full = append(full, coll)
			}
		}
		st.c.Post(func() {
			st.shelfLoading.Set(false)
			if err != nil {
				st.shelfErr.Set(err.Error())
				return
			}
			st.shelfErr.Set("")
			st.workShelves.Set(full)
		})
	}()
}

func (st *accountProfileState) retryPublicShelves() {
	if !st.hasPulsarSrc {
		return
	}
	st.shelfErr.Set("")
	st.shelfLoading.Set(true)
	if st.viewingSelfPeek() && st.signedIn {
		st.goWorkShelves()
	} else {
		st.goPublicShelves()
	}
}

func pulsarSessionArtworkURL(server string, s network.PulsarActiveSession) string {
	if art := strings.TrimSpace(s.ArtworkURL); art != "" {
		if strings.HasPrefix(art, "sha256:") {
			if root := strings.TrimRight(strings.TrimSpace(server), "/"); root != "" {
				return root + "/stargate/presence/artworks/" + art
			}
		}
		if strings.HasPrefix(art, "http://") || strings.HasPrefix(art, "https://") || strings.HasPrefix(art, "//") {
			if strings.HasPrefix(art, "//") {
				return "https:" + art
			}
			return art
		}
		return art
	}
	for _, raw := range []string{s.LargeImage, s.SmallImage} {
		if u := resolvePresenceImage(server, raw); u != "" {
			return u
		}
	}
	return ""
}

func (st *accountProfileState) pulsarTab() {
	ui.Dynamic(func() {
		if !st.hasPulsarSrc {
			iui.EmptyState(iui.EmptyStateOptions{
				Icon:  iui.GlyphIcon(icons.MaterialPodcasts),
				Title: locales.DataEmpty(),
			})
			return
		}
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(12))).Children(func() {
			st.pulsarNowPlayingCard()
			if st.viewingSelf() {
				st.pulsarWorkStatusesCard()
			} else {
				st.pulsarPublicShelvesCard()
				st.pulsarFavouritesCard()
			}
			st.pulsarStatsCard()
			st.pulsarHistoryCard()
		})
	})
}

func (st *accountProfileState) pulsarNowPlayingCard() {
	sessions := st.nowPlaying.Get()
	if len(sessions) == 0 {
		return
	}
	pulsarCard(func() {
		pulsarSectionHeader(iui.GlyphIcon(icons.MaterialPodcasts), locales.PulsarNowPlaying(), func() {
			iui.Chip(strconv.Itoa(len(sessions)))
		})
		for _, session := range sessions {
			row := ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
			))
			row.Children(func() {
				pulsarThumb(pulsarSessionArtworkURL(st.server, session), pulsarDomainIcon(session.Domain), 52)
				ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(3))).Children(func() {
					title := strings.TrimSpace(session.Title)
					if title == "" {
						title = locales.Unknown()
					}
					ui.Text(title).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
						s.TextColor(iui.BaseContent), s.SingleLine(true),
					))
					subtitle := strings.TrimSpace(session.Subtitle)
					if subtitle == "" {
						subtitle = strings.TrimSpace(session.Caption)
					}
					if subtitle != "" {
						ui.Text(subtitle).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
						))
					}
					metaRow := ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.Gap(6),
					))
					metaRow.Children(func() {
						domain := session.Domain
						if domain == "" {
							domain = network.PulsarDomainCustom
						}
						iui.Chip(pulsarDomainLabel(domain))
						if session.IsPaused {
							iui.Chip(locales.PulsarNowPlayingPaused())
						}
						if session.DurationSeconds > 0 {
							ui.Text(pulsarClock(session.ProgressSeconds) + " / " + pulsarClock(session.DurationSeconds)).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(11), s.TextColor(iui.Faint),
							))
						}
					})
					if session.DurationSeconds > 0 {
						ratio := float64(session.ProgressSeconds) / float64(session.DurationSeconds)
						if ratio < 0 {
							ratio = 0
						}
						if ratio > 1 {
							ratio = 1
						}
						ui.ProgressBar(func() float64 { return ratio }).Style(s.Of(
							s.Width(s.Fill), s.Height(4), s.TextColor(iui.Primary),
						))
					}
				})
			})
		}
	})
}

func (st *accountProfileState) pulsarStatsCard() {
	pulsarCard(func() {
		pulsarSectionHeader(iui.GlyphIcon(icons.MaterialTrendingUp), locales.PulsarStats(), func() {
			if st.statsErr.Get() != "" || st.stats.Get() == nil {
				iui.IconButton(locales.Refresh(), iui.GlyphIcon(icons.MaterialRefresh), iui.ButtonOptions{
					Kind: iui.KindQuiet, Size: iui.SizeXSmall, Tooltip: locales.Refresh(),
					OnClick: st.goStats,
				})
			}
		})
		if st.statsLoading.Get() && st.stats.Get() == nil {
			iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonRows, Rows: 2})
			return
		}
		if msg := st.statsErr.Get(); msg != "" {
			pulsarErrorText(msg)
			ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.Start))).Children(func() {
				iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
					Size: iui.SizeXSmall, OnClick: st.goStats,
				})
			})
			return
		}
		stats := st.stats.Get()
		if stats == nil || stats.TotalScrobbles == 0 {
			pulsarHint(locales.PulsarStatsEmpty())
			return
		}
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Stretch), s.Gap(8))).Children(func() {
			pulsarMetricTile(locales.PulsarTotalScrobbles(), strconv.Itoa(stats.TotalScrobbles))
			pulsarMetricTile(locales.PulsarTotalTime(), pulsarFormatDuration(stats.TotalSeconds))
			pulsarMetricTile(locales.PulsarDaysActive(), strconv.Itoa(stats.DaysActive))
		})
		if len(stats.DomainBreakdown) > 0 {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(6), s.Align(s.Center))).Children(func() {
				for _, domain := range pulsarBreakdownOrder(stats.DomainBreakdown) {
					iui.Chip(fmt.Sprintf("%s · %d", pulsarDomainLabel(domain), stats.DomainBreakdown[domain]))
				}
			})
		}
		if len(stats.TopItems) > 0 {
			ui.Text(locales.PulsarTopWorks()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(iui.Dim),
			))
			for _, item := range stats.TopItems {
				row := ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
				))
				row.Children(func() {
					pulsarThumb(item.ArtworkURL, pulsarDomainIcon(stats.Domain), 34)
					ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(1))).Children(func() {
						ui.Text(item.Name).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
							s.TextColor(iui.BaseContent), s.SingleLine(true),
						))
						if strings.TrimSpace(item.Subtitle) != "" {
							ui.Text(strings.TrimSpace(item.Subtitle)).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim), s.SingleLine(true),
							))
						}
					})
					ui.Text(fmt.Sprintf("%d×", item.Count)).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(iui.Dim),
					))
				})
			}
		}
		if len(stats.TopCreators) > 0 {
			ui.Text(locales.PulsarTopCreators()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(iui.Dim),
			))
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(6), s.Align(s.Center))).Children(func() {
				for _, creator := range stats.TopCreators {
					iui.Chip(fmt.Sprintf("%s (%d)", creator.Name, creator.Count))
				}
			})
		}
	})
}

func (st *accountProfileState) pulsarHistoryCard() {
	pulsarCard(func() {
		pulsarSectionHeader(iui.GlyphIcon(icons.MaterialHistory), locales.PulsarHistory(), func() {
			iui.IconButton(locales.Refresh(), iui.GlyphIcon(icons.MaterialRefresh), iui.ButtonOptions{
				Kind: iui.KindQuiet, Size: iui.SizeXSmall, Tooltip: locales.Refresh(),
				OnClick: st.reloadPulsarHistory,
			})
		})
		options := append([][2]string{{"", locales.PulsarAll()}}, pulsarDomainOptions()...)
		current := st.histDomain.Get()
		pulsarOptionChips(options,
			func(key string) bool { return current == key },
			func(key string) {
				if st.histDomain.Peek() == key {
					return
				}
				st.histDomain.Set(key)
				st.reloadPulsarHistory()
			},
		)
		switch {
		case st.histLoading.Get() && len(st.history.Get()) == 0:
			iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonRows, Rows: 3})
			return
		case st.histErr.Get() != "" && len(st.history.Get()) == 0:
			pulsarErrorText(st.histErr.Get())
			ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.Start))).Children(func() {
				iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
					Size: iui.SizeXSmall, OnClick: st.reloadPulsarHistory,
				})
			})
			return
		}
		items := st.history.Get()
		if len(items) == 0 {
			pulsarHint(locales.PulsarHistoryEmpty())
			return
		}
		c := st.c
		for _, sc := range items {
			st.pulsarHistoryRow(c, sc)
		}
		if msg := st.histErr.Get(); msg != "" {
			pulsarErrorText(msg)
		}
		total := st.histTotal.Get()
		hasMore := len(items) < total || (total == 0 && len(items) >= profileHistoryPageSize)
		if hasMore && len(items)%profileHistoryPageSize == 0 {
			label := locales.LoadMore()
			if st.histBusy.Get() {
				label = locales.Processing()
			}
			ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.Center))).Children(func() {
				iui.Button(label, iui.ButtonOptions{
					Kind: iui.KindNeutral, Size: iui.SizeXSmall,
					Disabled: st.histBusy.Get(), OnClick: st.loadMorePulsarHistory,
				})
			})
		}
	})
}

func (st *accountProfileState) pulsarHistoryRow(c *ui.Context, sc network.PulsarScrobble) {
	artwork := strings.TrimSpace(sc.ArtworkURL)
	if artwork == "" && sc.CatalogItem != nil {
		artwork = strings.TrimSpace(sc.CatalogItem.ArtworkURL)
	}
	row := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
		s.Padding(8, 10), s.Radius(iui.RadiusControl), s.Background(iui.Base100),
	))
	row.Children(func() {
		pulsarThumb(artwork, pulsarDomainIcon(sc.Domain), 40)
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			var onClick func()
			if id := pulsarScrobbleCatalogID(sc); id != "" {
				onClick = func() { st.app.openPulsarWork(id) }
			}
			pulsarLinkText(pulsarFirstNonEmpty(sc.Title, locales.PulsarCollectionItem()), onClick)
			if subtitle := strings.TrimSpace(sc.Subtitle); subtitle != "" {
				ui.Text(subtitle).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
				))
			}
			meta := pulsarDomainLabel(pulsarFirstNonEmpty(sc.Domain, network.PulsarDomainCustom))
			if !sc.PlayedAt.IsZero() {
				meta += " · " + relativeTime(c.Locale(), c.Now(), sc.PlayedAt)
			}
			if sc.ListenedSeconds > 0 {
				meta += " · " + pulsarFormatDuration(sc.ListenedSeconds)
			}
			ui.Text(meta).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Faint), s.SingleLine(true),
			))
		})
	})
}

func (st *accountProfileState) pulsarWorkStatusesCard() {
	pulsarCard(func() {
		pulsarSectionHeader(iui.GlyphIcon(icons.MaterialChecklist), locales.PulsarWorkStatuses(), func() {
			iui.IconButton(locales.Refresh(), iui.GlyphIcon(icons.MaterialRefresh), iui.ButtonOptions{
				Kind: iui.KindQuiet, Size: iui.SizeXSmall, Tooltip: locales.Refresh(),
				OnClick: st.retryPublicShelves,
			})
		})
		if st.shelfLoading.Get() && len(st.workShelves.Get()) == 0 {
			iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonRows, Rows: 2})
			return
		}
		if msg := st.shelfErr.Get(); msg != "" && len(st.workShelves.Get()) == 0 {
			pulsarErrorText(msg)
			ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.Start))).Children(func() {
				iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
					Size: iui.SizeXSmall, OnClick: st.retryPublicShelves,
				})
			})
			return
		}
		type workShelf struct {
			coll  network.PulsarCollection
			items []network.PulsarCollectionItem
		}
		var shelves []workShelf
		for _, coll := range st.workShelves.Get() {
			var items []network.PulsarCollectionItem
			for _, item := range coll.Items {
				if strings.TrimSpace(item.Status) == "" && item.Rating == nil && strings.TrimSpace(item.Note) == "" {
					continue
				}
				items = append(items, item)
			}
			if len(items) > 0 {
				shelves = append(shelves, workShelf{coll: coll, items: items})
			}
		}
		if len(shelves) == 0 {
			pulsarHint(locales.PulsarWorkStatusesEmpty())
			return
		}
		for _, shelf := range shelves {
			domain := pulsarCollectionDomain(shelf.coll)
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(6),
			)).Children(func() {
				pulsarDomainIcon(domain).Element(15).Style(s.Of(
					s.Width(15), s.Height(15), s.TextColor(iui.Primary), s.NoShrink(true),
				))
				ui.Text(shelf.coll.Name).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(iui.Dim),
				))
				iui.Chip(strconv.Itoa(len(shelf.items)))
			})
			for _, item := range shelf.items {
				st.pulsarWorkItemRow(domain, item)
			}
		}
	})
}

func (st *accountProfileState) pulsarWorkItemRow(domain string, item network.PulsarCollectionItem) {
	title := pulsarItemTitle(item)
	artwork := item.DisplayArtwork()
	if artwork == "" && item.CatalogItem != nil {
		artwork = strings.TrimSpace(item.CatalogItem.ArtworkURL)
	}
	row := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(8, 10), s.Gap(4),
		s.Radius(iui.RadiusControl), s.Background(iui.Base100),
	))
	row.Children(func() {
		top := ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
		))
		top.Children(func() {
			pulsarThumb(artwork, pulsarDomainIcon(domain), 40)
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
				ui.Text(title).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
					s.TextColor(iui.BaseContent), s.SingleLine(true),
				))
				if subtitle := item.DisplaySubtitle(); subtitle != "" {
					ui.Text(subtitle).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
					))
				}
				chips := ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.Gap(6),
				))
				chips.Children(func() {
					if status := strings.TrimSpace(item.Status); status != "" {
						pulsarStatusChip(status)
					}
					if item.Rating != nil && *item.Rating > 0 {
						iui.Chip("★ " + strconv.Itoa(*item.Rating))
					}
					if item.Progress != nil {
						iui.Chip(fmt.Sprintf("%s %d", locales.PulsarProgressChapters(), *item.Progress))
					}
					if item.VolumeProgress != nil {
						iui.Chip(fmt.Sprintf("%s %d", locales.PulsarProgressVolumes(), *item.VolumeProgress))
					}
				})
			})
			if id := pulsarItemCatalogID(item); id != "" {
				iui.IconButton(locales.PulsarOpenWork(), iui.GlyphIcon(icons.MaterialChevronRight), iui.ButtonOptions{
					Kind: iui.KindQuiet, Size: iui.SizeXSmall, Tooltip: locales.PulsarOpenWork(),
					OnClick: func() { st.app.openPulsarWork(id) },
				})
			}
		})
		if note := strings.TrimSpace(item.Note); note != "" {
			ui.Text(note).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.LineHeight(1.4), s.TextColor(iui.Dim),
			))
		}
	})
}

func (st *accountProfileState) pulsarPublicShelvesCard() {
	if msg := st.shelfErr.Get(); msg != "" && len(st.shelves.Get()) == 0 {
		pulsarCard(func() {
			pulsarSectionHeader(iui.GlyphIcon(icons.MaterialFolder), locales.PulsarCollections(), func() {
				iui.IconButton(locales.Refresh(), iui.GlyphIcon(icons.MaterialRefresh), iui.ButtonOptions{
					Kind: iui.KindQuiet, Size: iui.SizeXSmall, Tooltip: locales.Refresh(),
					OnClick: st.retryPublicShelves,
				})
			})
			pulsarErrorText(msg)
			ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.Start))).Children(func() {
				iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
					Size: iui.SizeXSmall, OnClick: st.retryPublicShelves,
				})
			})
		})
		return
	}
	if st.shelfLoading.Get() && len(st.shelves.Get()) == 0 {
		return
	}
	list := st.shelves.Get()
	if len(list) == 0 {
		return
	}
	pulsarCard(func() {
		pulsarSectionHeader(iui.GlyphIcon(icons.MaterialFolder), locales.PulsarCollections(), func() {
			iui.Chip(strconv.Itoa(len(list)))
		})
		for _, coll := range list {
			domain := pulsarCollectionDomain(coll)
			header := ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(6),
			))
			header.Children(func() {
				pulsarKindIcon(coll.Kind).Element(15).Style(s.Of(
					s.Width(15), s.Height(15), s.TextColor(iui.Primary), s.NoShrink(true),
				))
				ui.Text(coll.Name).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold),
					s.TextColor(iui.Dim), s.SingleLine(true),
				))
				iui.Chip(pulsarDomainLabel(domain))
				if len(coll.Items) > 0 {
					iui.Chip(strconv.Itoa(len(coll.Items)))
				}
			})
			if len(coll.Items) == 0 {
				pulsarHint(locales.PulsarCollectionEmpty())
				continue
			}
			for _, item := range coll.Items {
				st.pulsarPublicItemRow(domain, item)
			}
		}
	})
}

func (st *accountProfileState) pulsarPublicItemRow(domain string, item network.PulsarCollectionItem) {
	title := pulsarItemTitle(item)
	artwork := item.DisplayArtwork()
	row := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
		s.Padding(8, 10), s.Radius(iui.RadiusControl), s.Background(iui.Base100),
	))
	row.Children(func() {
		pulsarThumb(artwork, pulsarDomainIcon(domain), 40)
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			ui.Text(title).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
				s.TextColor(iui.BaseContent), s.SingleLine(true),
			))
			if subtitle := item.DisplaySubtitle(); subtitle != "" {
				ui.Text(subtitle).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
				))
			}
			if status := strings.TrimSpace(item.Status); status != "" {
				pulsarStatusChip(status)
			}
		})
		if id := pulsarItemCatalogID(item); id != "" {
			iui.IconButton(locales.PulsarOpenWork(), iui.GlyphIcon(icons.MaterialChevronRight), iui.ButtonOptions{
				Kind: iui.KindQuiet, Size: iui.SizeXSmall, Tooltip: locales.PulsarOpenWork(),
				OnClick: func() { st.app.openPulsarWork(id) },
			})
		}
	})
}

func (st *accountProfileState) pulsarFavouritesCard() {
	list := st.favourites.Get()
	if len(list) == 0 {
		return
	}
	pulsarCard(func() {
		pulsarSectionHeader(iui.FilledGlyphIcon(icons.MaterialFavorite), locales.PulsarFavorites(), func() {
			iui.Chip(strconv.Itoa(len(list)))
		})
		for _, item := range list {
			st.pulsarPublicItemRow(item.DisplayDomain(), item)
		}
	})
}
