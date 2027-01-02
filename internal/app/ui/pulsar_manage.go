package ui

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
	"src.solsynth.dev/islandui/iuf/ui/netimage"
)

// Pulsar page paths. accountSectionPage matches them inside the Account Hub
// shell as /me/pulsar and /me/pulsar/works/{id}.
const pathPulsarManage = "/account/me/pulsar"

// pulsarWorkPath is the catalog work detail page for id.
func pulsarWorkPath(id string) string {
	return pathPulsarManage + "/works/" + pathSegment(strings.TrimSpace(id))
}

// PulsarSource optionally supplies Pulsar (Solink) shelves, favourites,
// playback history, media stats, now playing, catalog search, reviews, and
// Bangumi sync settings.
type PulsarSource interface {
	ListPulsarCollections(ctx context.Context, q network.PulsarCollectionQuery) ([]network.PulsarCollection, int, error)
	ListPulsarDefaultCollections(ctx context.Context, domain string) ([]network.PulsarCollection, error)
	GetPulsarCollection(ctx context.Context, id string) (network.PulsarCollection, error)
	CreatePulsarCollection(ctx context.Context, in network.PulsarCollectionInput) (network.PulsarCollection, error)
	UpdatePulsarCollection(ctx context.Context, id string, upd network.PulsarCollectionUpdate) (network.PulsarCollection, error)
	DeletePulsarCollection(ctx context.Context, id string) error
	AddPulsarCollectionItem(ctx context.Context, collectionID string, in network.PulsarCollectionItemInput) (network.PulsarCollectionItem, error)
	UpdatePulsarCollectionItem(ctx context.Context, collectionID, itemID string, upd network.PulsarCollectionItemUpdate) (network.PulsarCollectionItem, error)
	RemovePulsarCollectionItem(ctx context.Context, collectionID, itemID string) error
	ListPulsarFavourites(ctx context.Context, domain string) ([]network.PulsarCollectionItem, error)
	SetPulsarFavourite(ctx context.Context, in network.PulsarFavouriteInput) (network.PulsarCollectionItem, error)
	UnsetPulsarFavourite(ctx context.Context, domain, catalogID string) error
	ListPulsarUserShelves(ctx context.Context, identifier string) ([]network.PulsarCollection, error)
	ListPulsarUserCollections(ctx context.Context, identifier, domain, kind string, offset, take int) ([]network.PulsarCollection, int, error)
	ListPulsarUserFavourites(ctx context.Context, identifier, domain string) ([]network.PulsarCollectionItem, error)
	ListPulsarMyHistory(ctx context.Context, domain string, offset, take int) ([]network.PulsarScrobble, int, error)
	ListPulsarUserHistory(ctx context.Context, identifier, domain string, offset, take int) ([]network.PulsarScrobble, int, error)
	SubmitPulsarScrobble(ctx context.Context, in network.PulsarScrobbleInput) error
	DeletePulsarScrobble(ctx context.Context, id string) error
	GetPulsarMyStats(ctx context.Context, domain string) (*network.PulsarMediaStats, error)
	GetPulsarUserStats(ctx context.Context, identifier, domain string) (*network.PulsarMediaStats, error)
	ListPulsarActiveSessions(ctx context.Context) ([]network.PulsarActiveSession, error)
	ListPulsarUserNowPlaying(ctx context.Context, identifier string) ([]network.PulsarActiveSession, error)
	GetPulsarCatalogItem(ctx context.Context, id string) (network.PulsarCatalogItem, error)
	SearchPulsarCatalog(ctx context.Context, q network.PulsarCatalogQuery) ([]network.PulsarCatalogItem, int, error)
	GetPulsarReviewStats(ctx context.Context, catalogID string) (network.PulsarReviewStats, error)
	ListPulsarReviews(ctx context.Context, q network.PulsarReviewQuery) ([]network.PulsarReview, int, error)
	GetPulsarMyReview(ctx context.Context, catalogID string) (*network.PulsarReview, error)
	SetPulsarReview(ctx context.Context, in network.PulsarReviewInput) (network.PulsarReview, error)
	DeletePulsarReview(ctx context.Context, id string) error
	GetPulsarBangumiConnection(ctx context.Context) (network.PulsarBangumiConnection, error)
	UpdatePulsarBangumiConnection(ctx context.Context, upd network.PulsarBangumiUpdate) (network.PulsarBangumiConnection, error)
	SyncPulsarBangumi(ctx context.Context) (network.PulsarBangumiSyncResult, error)
}

// Compile-time proof that the production client satisfies the Pulsar source.
var _ PulsarSource = (*network.Client)(nil)

const (
	pulsarHistoryPageSize = 10
	pulsarTabManage       = "manage"
	pulsarTabActivity     = "activity"
)

// pulsarManageState holds every signal the Pulsar manage page and its dialogs
// read and write. One instance lives for one mount of pathPulsarManage.
type pulsarManageState struct {
	tab *ui.Signal[string]

	// Shelves and favourites.
	colLoading      *ui.Signal[bool]
	colErr          *ui.Signal[string]
	collections     *ui.Signal[[]network.PulsarCollection]
	colDomainFilter *ui.Signal[string]
	colSeeAllOpen   *ui.Signal[bool]
	workFilter      *ui.Signal[string]
	workSeeAllOpen  *ui.Signal[bool]
	workSeeAllColID *ui.Signal[string]
	favDomain       *ui.Signal[string]
	favLoading      *ui.Signal[bool]
	favErr          *ui.Signal[string]
	favourites      *ui.Signal[[]network.PulsarCollectionItem]
	favSeeAllOpen   *ui.Signal[bool]

	// Bangumi sync settings.
	bangumiLoading *ui.Signal[bool]
	bangumiErr     *ui.Signal[string]
	bangumi        *ui.Signal[*network.PulsarBangumiConnection]
	bangumiBusy    *ui.Signal[bool]

	// Activity / profile.
	actLoading    *ui.Signal[bool]
	actErr        *ui.Signal[string]
	sessions      *ui.Signal[[]network.PulsarActiveSession]
	stats         *ui.Signal[*network.PulsarMediaStats]
	history       *ui.Signal[[]network.PulsarScrobble]
	historyDomain *ui.Signal[string]
	historyTotal  *ui.Signal[int]
	historyBusy   *ui.Signal[bool]
	historyErr    *ui.Signal[string]
	historyGen    int

	// Collection editor.
	colEditOpen    *ui.Signal[bool]
	colEditID      *ui.Signal[string]
	colEditName    *ui.Signal[string]
	colEditDesc    *ui.Signal[string]
	colEditArtwork *ui.Signal[string]
	colEditDomain  *ui.Signal[string]
	colEditKind    *ui.Signal[string]
	colEditPublic  *ui.Signal[bool]
	colEditBusy    *ui.Signal[bool]
	colEditErr     *ui.Signal[string]

	// Collection detail.
	detailOpen    *ui.Signal[bool]
	detailID      *ui.Signal[string]
	detail        *ui.Signal[*network.PulsarCollection]
	detailLoading *ui.Signal[bool]
	detailErr     *ui.Signal[string]

	// Item editor (add to a shelf / edit one tracked item).
	itemOpen       *ui.Signal[bool]
	itemCollection *ui.Signal[string]
	itemTargetID   *ui.Signal[string]
	itemTitle      *ui.Signal[string]
	itemSubtitle   *ui.Signal[string]
	itemArtwork    *ui.Signal[string]
	itemCatalogID  *ui.Signal[string]
	itemDomain     *ui.Signal[string]
	itemQuery      *ui.Signal[string]
	itemResults    *ui.Signal[[]network.PulsarCatalogItem]
	itemSearched   *ui.Signal[bool]
	itemSearching  *ui.Signal[bool]
	itemSearchErr  *ui.Signal[string]
	itemStatus     *ui.Signal[string]
	itemRating     *ui.Signal[string]
	itemProgress   *ui.Signal[string]
	itemVolume     *ui.Signal[string]
	itemNote       *ui.Signal[string]
	itemBusy       *ui.Signal[bool]
	itemErr        *ui.Signal[string]

	// Favourite dialog.
	favOpen        *ui.Signal[bool]
	favFormDomain  *ui.Signal[string]
	favFormKind    *ui.Signal[string]
	favFormTitle   *ui.Signal[string]
	favFormSub     *ui.Signal[string]
	favFormArt     *ui.Signal[string]
	favFormCatalog *ui.Signal[string]
	favBusy        *ui.Signal[bool]
	favFormErr     *ui.Signal[string]

	// Manual scrobble dialog.
	scrubOpen    *ui.Signal[bool]
	scrubDomain  *ui.Signal[string]
	scrubTitle   *ui.Signal[string]
	scrubSub     *ui.Signal[string]
	scrubCap     *ui.Signal[string]
	scrubMinutes *ui.Signal[string]
	scrubBusy    *ui.Signal[bool]
	scrubErr     *ui.Signal[string]

	// Track-work dialog.
	trackOpen       *ui.Signal[bool]
	trackCatalogID  *ui.Signal[string]
	trackTitle      *ui.Signal[string]
	trackSubtitle   *ui.Signal[string]
	trackArtwork    *ui.Signal[string]
	trackDomain     *ui.Signal[string]
	trackCollection *ui.Signal[string]
	trackStatus     *ui.Signal[string]
	trackRating     *ui.Signal[string]
	trackProgress   *ui.Signal[string]
	trackVolume     *ui.Signal[string]
	trackNote       *ui.Signal[string]
	trackBusy       *ui.Signal[bool]
	trackErr        *ui.Signal[string]

	// Generic confirmation dialog.
	confirmOpen       *ui.Signal[bool]
	confirmAction     *ui.Signal[string]
	confirmCollection *ui.Signal[string]
	confirmItem       *ui.Signal[string]
	confirmScrobble   *ui.Signal[string]
}

func newPulsarManageState(canFetch bool) *pulsarManageState {
	return &pulsarManageState{
		tab: ui.NewSignal(pulsarTabManage),

		colLoading:      ui.NewSignal(false),
		colErr:          ui.NewSignal(""),
		collections:     ui.NewSignalFunc[[]network.PulsarCollection](nil, nil),
		colDomainFilter: ui.NewSignal(""),
		colSeeAllOpen:   ui.NewSignal(false),
		workFilter:      ui.NewSignal(""),
		workSeeAllOpen:  ui.NewSignal(false),
		workSeeAllColID: ui.NewSignal(""),
		favDomain:       ui.NewSignal(network.PulsarDomainMusic),
		favLoading:      ui.NewSignal(false),
		favErr:          ui.NewSignal(""),
		favourites:      ui.NewSignalFunc[[]network.PulsarCollectionItem](nil, nil),
		favSeeAllOpen:   ui.NewSignal(false),

		bangumiLoading: ui.NewSignal(false),
		bangumiErr:     ui.NewSignal(""),
		bangumi:        ui.NewSignalFunc[*network.PulsarBangumiConnection](nil, nil),
		bangumiBusy:    ui.NewSignal(false),

		actLoading:    ui.NewSignal(false),
		actErr:        ui.NewSignal(""),
		sessions:      ui.NewSignalFunc[[]network.PulsarActiveSession](nil, nil),
		stats:         ui.NewSignalFunc[*network.PulsarMediaStats](nil, nil),
		history:       ui.NewSignalFunc[[]network.PulsarScrobble](nil, nil),
		historyDomain: ui.NewSignal(""),
		historyTotal:  ui.NewSignal(0),
		historyBusy:   ui.NewSignal(false),
		historyErr:    ui.NewSignal(""),

		colEditOpen:    ui.NewSignal(false),
		colEditID:      ui.NewSignal(""),
		colEditName:    ui.NewSignal(""),
		colEditDesc:    ui.NewSignal(""),
		colEditArtwork: ui.NewSignal(""),
		colEditDomain:  ui.NewSignal(network.PulsarDomainMusic),
		colEditKind:    ui.NewSignal(network.PulsarKindPlaylist),
		colEditPublic:  ui.NewSignal(true),
		colEditBusy:    ui.NewSignal(false),
		colEditErr:     ui.NewSignal(""),

		detailOpen:    ui.NewSignal(false),
		detailID:      ui.NewSignal(""),
		detail:        ui.NewSignalFunc[*network.PulsarCollection](nil, nil),
		detailLoading: ui.NewSignal(false),
		detailErr:     ui.NewSignal(""),

		itemOpen:       ui.NewSignal(false),
		itemCollection: ui.NewSignal(""),
		itemTargetID:   ui.NewSignal(""),
		itemTitle:      ui.NewSignal(""),
		itemSubtitle:   ui.NewSignal(""),
		itemArtwork:    ui.NewSignal(""),
		itemCatalogID:  ui.NewSignal(""),
		itemDomain:     ui.NewSignal(network.PulsarDomainMusic),
		itemQuery:      ui.NewSignal(""),
		itemResults:    ui.NewSignalFunc[[]network.PulsarCatalogItem](nil, nil),
		itemSearched:   ui.NewSignal(false),
		itemSearching:  ui.NewSignal(false),
		itemSearchErr:  ui.NewSignal(""),
		itemStatus:     ui.NewSignal(""),
		itemRating:     ui.NewSignal(""),
		itemProgress:   ui.NewSignal(""),
		itemVolume:     ui.NewSignal(""),
		itemNote:       ui.NewSignal(""),
		itemBusy:       ui.NewSignal(false),
		itemErr:        ui.NewSignal(""),

		favOpen:        ui.NewSignal(false),
		favFormDomain:  ui.NewSignal(network.PulsarDomainMusic),
		favFormKind:    ui.NewSignal(network.PulsarFavouriteTrack),
		favFormTitle:   ui.NewSignal(""),
		favFormSub:     ui.NewSignal(""),
		favFormArt:     ui.NewSignal(""),
		favFormCatalog: ui.NewSignal(""),
		favBusy:        ui.NewSignal(false),
		favFormErr:     ui.NewSignal(""),

		scrubOpen:    ui.NewSignal(false),
		scrubDomain:  ui.NewSignal(network.PulsarDomainMusic),
		scrubTitle:   ui.NewSignal(""),
		scrubSub:     ui.NewSignal(""),
		scrubCap:     ui.NewSignal(""),
		scrubMinutes: ui.NewSignal(""),
		scrubBusy:    ui.NewSignal(false),
		scrubErr:     ui.NewSignal(""),

		trackOpen:       ui.NewSignal(false),
		trackCatalogID:  ui.NewSignal(""),
		trackTitle:      ui.NewSignal(""),
		trackSubtitle:   ui.NewSignal(""),
		trackArtwork:    ui.NewSignal(""),
		trackDomain:     ui.NewSignal(network.PulsarDomainMusic),
		trackCollection: ui.NewSignal(""),
		trackStatus:     ui.NewSignal(""),
		trackRating:     ui.NewSignal(""),
		trackProgress:   ui.NewSignal(""),
		trackVolume:     ui.NewSignal(""),
		trackNote:       ui.NewSignal(""),
		trackBusy:       ui.NewSignal(false),
		trackErr:        ui.NewSignal(""),

		confirmOpen:       ui.NewSignal(false),
		confirmAction:     ui.NewSignal(""),
		confirmCollection: ui.NewSignal(""),
		confirmItem:       ui.NewSignal(""),
		confirmScrobble:   ui.NewSignal(""),
	}
}

// pulsarWorkState holds the signals of pulsarWorkDetailPage.
type pulsarWorkState struct {
	loading        *ui.Signal[bool]
	errMsg         *ui.Signal[string]
	work           *ui.Signal[*network.PulsarCatalogItem]
	stats          *ui.Signal[*network.PulsarReviewStats]
	reviews        *ui.Signal[[]network.PulsarReview]
	friendReviews  *ui.Signal[[]network.PulsarReview]
	myReview       *ui.Signal[*network.PulsarReview]
	collections    *ui.Signal[[]network.PulsarCollection]
	favourited     *ui.Signal[bool]
	favBusy        *ui.Signal[bool]
	trackBusy      *ui.Signal[bool]
	reviewAccounts map[string]*ui.Signal[*network.PublicAccount]

	rating            *ui.Signal[string]
	body              *ui.Signal[string]
	revBusy           *ui.Signal[bool]
	revErr            *ui.Signal[string]
	confirmReviewOpen *ui.Signal[bool]

	trackOpen     *ui.Signal[bool]
	trackStatus   *ui.Signal[string]
	trackRating   *ui.Signal[string]
	trackProgress *ui.Signal[string]
	trackVolume   *ui.Signal[string]
	trackNote     *ui.Signal[string]
	trackErr      *ui.Signal[string]
	trackSaveBusy *ui.Signal[bool]
}

func newPulsarWorkState() *pulsarWorkState {
	return &pulsarWorkState{
		loading:        ui.NewSignal(false),
		errMsg:         ui.NewSignal(""),
		work:           ui.NewSignalFunc[*network.PulsarCatalogItem](nil, nil),
		stats:          ui.NewSignalFunc[*network.PulsarReviewStats](nil, nil),
		reviews:        ui.NewSignalFunc[[]network.PulsarReview](nil, nil),
		friendReviews:  ui.NewSignalFunc[[]network.PulsarReview](nil, nil),
		myReview:       ui.NewSignalFunc[*network.PulsarReview](nil, nil),
		collections:    ui.NewSignalFunc[[]network.PulsarCollection](nil, nil),
		favourited:     ui.NewSignal(false),
		favBusy:        ui.NewSignal(false),
		trackBusy:      ui.NewSignal(false),
		reviewAccounts: map[string]*ui.Signal[*network.PublicAccount]{},

		rating:            ui.NewSignal(""),
		body:              ui.NewSignal(""),
		revBusy:           ui.NewSignal(false),
		revErr:            ui.NewSignal(""),
		confirmReviewOpen: ui.NewSignal(false),

		trackOpen:     ui.NewSignal(false),
		trackStatus:   ui.NewSignal(""),
		trackRating:   ui.NewSignal(""),
		trackProgress: ui.NewSignal(""),
		trackVolume:   ui.NewSignal(""),
		trackNote:     ui.NewSignal(""),
		trackErr:      ui.NewSignal(""),
		trackSaveBusy: ui.NewSignal(false),
	}
}

// openPulsarManage pushes the Pulsar (Solink) manage page.
func (a *App) openPulsarManage() {
	a.pushRoute(pathPulsarManage)
}

// openPulsarWork pushes the Pulsar catalog work detail page for id.
func (a *App) openPulsarWork(id string) {
	id = strings.TrimSpace(id)
	if id == "" {
		return
	}
	a.pushRoute(pulsarWorkPath(id))
}

// pulsarAuthed reports whether the app can call authenticated Pulsar routes.
func (a *App) pulsarAuthed() bool {
	return strings.TrimSpace(a.session.Token) != "" || (a.session.Source != nil && isStubSource(a.session.Source))
}

// ── Labels, icons, and formatting ────────────────────────────────────────

func pulsarDomainLabel(domain string) string {
	switch strings.ToLower(strings.TrimSpace(domain)) {
	case network.PulsarDomainMusic:
		return locales.PulsarDomainMusic()
	case network.PulsarDomainGaming:
		return locales.PulsarDomainGaming()
	case network.PulsarDomainVideo:
		return locales.PulsarDomainVideo()
	case network.PulsarDomainAnime:
		return locales.PulsarDomainAnime()
	case network.PulsarDomainBook:
		return locales.PulsarDomainBook()
	case network.PulsarDomainLiterature:
		return locales.PulsarDomainLiterature()
	default:
		return locales.PulsarDomainCustom()
	}
}

func pulsarStatusLabel(status string) string {
	switch status {
	case network.PulsarStatusWatching:
		return locales.WorkStatusWatching()
	case network.PulsarStatusPlanToWatch:
		return locales.WorkStatusPlanToWatch()
	case network.PulsarStatusCompleted:
		return locales.WorkStatusCompleted()
	case network.PulsarStatusOnHold:
		return locales.WorkStatusOnHold()
	case network.PulsarStatusDropped:
		return locales.WorkStatusDropped()
	default:
		return locales.PulsarStatusNone()
	}
}

func pulsarStatusIcon(status string) iui.Icon {
	switch status {
	case network.PulsarStatusWatching:
		return iui.FilledGlyphIcon(icons.MaterialPlayCircle)
	case network.PulsarStatusPlanToWatch:
		return iui.FilledGlyphIcon(icons.MaterialBookmarkAdded)
	case network.PulsarStatusCompleted:
		return iui.FilledGlyphIcon(icons.MaterialCheckCircle)
	case network.PulsarStatusOnHold:
		return iui.FilledGlyphIcon(icons.MaterialPauseCircle)
	case network.PulsarStatusDropped:
		return iui.GlyphIcon(icons.MaterialCancel)
	default:
		return iui.GlyphIcon(icons.MaterialRadioButtonUnchecked)
	}
}

func pulsarStatusInk(status string) s.Color {
	switch status {
	case network.PulsarStatusWatching:
		return iui.Primary
	case network.PulsarStatusPlanToWatch:
		return iui.Secondary
	case network.PulsarStatusCompleted:
		return iui.Success
	case network.PulsarStatusOnHold:
		return iui.Warning
	case network.PulsarStatusDropped:
		return iui.Error
	default:
		return iui.Dim
	}
}

func pulsarKindLabel(kind string) string {
	switch kind {
	case network.PulsarKindPlaylist:
		return locales.PulsarCollectionKindPlaylist()
	case network.PulsarKindWatchlist:
		return locales.PulsarCollectionKindWatchlist()
	case network.PulsarKindBacklog:
		return locales.PulsarCollectionKindBacklog()
	case network.PulsarKindReading:
		return locales.PulsarCollectionKindReading()
	case network.PulsarKindFavorites:
		return locales.PulsarCollectionKindFavorites()
	default:
		return locales.PulsarCollectionKindCustom()
	}
}

func pulsarKindIcon(kind string) iui.Icon {
	switch kind {
	case network.PulsarKindPlaylist:
		return iui.GlyphIcon(icons.MaterialMusicNote)
	case network.PulsarKindWatchlist:
		return iui.FilledGlyphIcon(icons.MaterialBookmark)
	case network.PulsarKindBacklog:
		return iui.GlyphIcon(icons.MaterialInbox)
	case network.PulsarKindReading:
		return iui.GlyphIcon(icons.MaterialAutoStories)
	case network.PulsarKindFavorites:
		return iui.FilledGlyphIcon(icons.MaterialFavorite)
	default:
		return iui.GlyphIcon(icons.MaterialFolder)
	}
}

func pulsarFavouriteKindLabel(kind string) string {
	switch kind {
	case network.PulsarFavouriteAlbum:
		return locales.PulsarFavKindAlbum()
	case network.PulsarFavouritePlaylist:
		return locales.PulsarFavKindPlaylist()
	default:
		return locales.PulsarFavKindTrack()
	}
}

// pulsarFormatDuration renders a second count as "3h 20m" / "4m", matching
// Solian's _StatsCard._formatDuration.
func pulsarFormatDuration(totalSeconds int) string {
	if totalSeconds <= 0 {
		return "0m"
	}
	hours := totalSeconds / 3600
	mins := (totalSeconds % 3600) / 60
	if hours > 0 {
		return fmt.Sprintf("%dh %dm", hours, mins)
	}
	return fmt.Sprintf("%dm", mins)
}

// pulsarFormatOptionalInt renders a nullable counter as text, empty when nil.
func pulsarFormatOptionalInt(v *int) string {
	if v == nil {
		return ""
	}
	return strconv.Itoa(*v)
}

// pulsarParseOptionalInt parses a numeric form field. An empty field answers
// nil (unset); a non-numeric or out-of-range value answers an error.
func pulsarParseOptionalInt(raw string, min, max int) (*int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < min || n > max {
		return nil, errors.New(locales.PulsarNumberInvalid())
	}
	return &n, nil
}

// pulsarShelfName is the name used when the app auto-creates a tracking shelf
// for domain: a reading list for literature, otherwise "<domain> <kind>".
func pulsarShelfName(domain string) string {
	kind := network.PulsarCollectionKindForDomain(domain)
	if kind == network.PulsarKindReading {
		return locales.PulsarCollectionKindReading()
	}
	return pulsarDomainLabel(domain) + " " + pulsarKindLabel(kind)
}

// pulsarThumb is a square artwork tile: the picture when the record has one,
// otherwise a tinted fallback glyph. Used across collection, favourite,
// history, and work rows.
func pulsarThumb(url string, icon iui.Icon, size float32) ui.Element {
	box := ui.Box().Style(s.Of(
		s.Width(size), s.Height(size), s.NoShrink(true), s.Radius(10),
		s.Overflow(s.Clip), s.Background(iui.Base300.Alpha(0.6)),
		s.Align(s.Center), s.Justify(s.Center),
	))
	box.Children(func() {
		if strings.TrimSpace(url) != "" {
			netimage.Image(strings.TrimSpace(url), netimage.Options{
				Placeholder: iui.Base300, MaxSide: int(size * 3),
			}).Style(s.Of(s.Width(size), s.Height(size)))
			return
		}
		icon.Element(size * 0.48).Style(s.Of(s.Width(size*0.48), s.Height(size*0.48), s.TextColor(iui.Faint)))
	})
	return box
}

// pulsarCard is the tonal surface the manage and activity sections use.
func pulsarCard(children func()) ui.Element {
	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(14), s.Gap(10), s.Radius(iui.RadiusCard),
		s.Background(iui.CardBg), s.Font(iui.FontSans),
	))
	card.Children(children)
	return card
}

// pulsarSectionHeader is a section's title row: icon, label, optional trailing
// action.
func pulsarSectionHeader(icon iui.Icon, title string, trailing func()) ui.Element {
	row := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
	))
	row.Children(func() {
		icon.Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Primary)))
		ui.Text(title).Style(s.Of(
			s.Grow(1), s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
			s.TextColor(iui.BaseContent), s.SingleLine(true),
		))
		if trailing != nil {
			trailing()
		}
	})
	return row
}

func pulsarHint(text string) ui.Element {
	return ui.Text(text).Style(s.Of(
		s.Font(iui.FontSans), s.FontSize(12.5), s.LineHeight(1.45), s.TextColor(iui.Dim),
	))
}

func pulsarErrorText(msg string) ui.Element {
	return ui.Text(msg).Style(s.Of(
		s.Font(iui.FontSans), s.FontSize(12.5), s.LineHeight(1.4), s.TextColor(iui.Error),
	))
}

// pulsarCheckRow is a checkbox-like option row bound to a boolean signal.
func pulsarCheckRow(label, desc string, value *ui.Signal[bool]) ui.Element {
	row := ui.ButtonBase().Label(label).Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
		s.Padding(10, 12), s.Radius(iui.RadiusCard), s.Background(iui.Base100),
		s.Hover(s.Background(iui.CardBgHover)), cardMotion,
	))
	row.OnClick(func() { value.Set(!value.Peek()) })
	row.Children(func() {
		ui.Dynamic(func() {
			box := ui.Box().Style(s.Of(
				s.Width(20), s.Height(20), s.Radius(5), s.NoShrink(true),
				s.Align(s.Center), s.Justify(s.Center),
			))
			if value.Get() {
				box.Style(s.Of(s.Background(iui.Primary)))
				box.Children(func() {
					iui.GlyphIcon(icons.MaterialCheck).Element(15).Style(s.Of(s.Width(15), s.Height(15), s.TextColor(iui.PrimaryContent)))
				})
			} else {
				box.Style(s.Of(s.Background(iui.Base300)))
			}
		})
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			ui.Text(label).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent),
			))
			if desc != "" {
				ui.Text(desc).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.LineHeight(1.35),
				))
			}
		})
	})
	return row
}

// pulsarOptionChips renders a row of selectable filter chips. active says
// whether a key is selected and onSelect receives the clicked key.
func pulsarOptionChips(options [][2]string, active func(key string) bool, onSelect func(key string)) ui.Element {
	row := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Wrap(true), s.Gap(6), s.Align(s.Center), s.Width(s.Fill),
	))
	row.Children(func() {
		for _, opt := range options {
			k := opt[0]
			filterChip(opt[1], func() bool { return active(k) }, func() { onSelect(k) })
		}
	})
	return row
}

// pulsarChipGroup renders a row of selectable filter chips bound to val.
func pulsarChipGroup(val *ui.Signal[string], options [][2]string) ui.Element {
	return pulsarOptionChips(options, func(key string) bool {
		return val.Get() == key
	}, func(key string) {
		val.Set(key)
	})
}

// pulsarToggleRow is a checkbox-like row whose state is read from on and
// switched by onClick, for settings owned by the server (Bangumi background
// sync) where the row must not flip before the request succeeds.
func pulsarToggleRow(label, desc string, on func() bool, onClick func()) ui.Element {
	row := ui.ButtonBase().Label(label).Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
		s.Padding(10, 12), s.Radius(iui.RadiusCard), s.Background(iui.Base100),
		s.Hover(s.Background(iui.CardBgHover)), cardMotion,
	))
	if onClick != nil {
		row.OnClick(onClick)
	}
	row.Children(func() {
		ui.Dynamic(func() {
			box := ui.Box().Style(s.Of(
				s.Width(20), s.Height(20), s.Radius(5), s.NoShrink(true),
				s.Align(s.Center), s.Justify(s.Center),
			))
			if on() {
				box.Style(s.Of(s.Background(iui.Primary)))
				box.Children(func() {
					iui.GlyphIcon(icons.MaterialCheck).Element(15).Style(s.Of(s.Width(15), s.Height(15), s.TextColor(iui.PrimaryContent)))
				})
			} else {
				box.Style(s.Of(s.Background(iui.Base300)))
			}
		})
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			ui.Text(label).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent),
			))
			if desc != "" {
				ui.Text(desc).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.LineHeight(1.35),
				))
			}
		})
	})
	return row
}

// pulsarDomainOptions builds the domain chip options shared by dialogs.
func pulsarDomainOptions() [][2]string {
	out := make([][2]string, 0, len(network.PulsarMediaDomains))
	for _, d := range network.PulsarMediaDomains {
		out = append(out, [2]string{d, pulsarDomainLabel(d)})
	}
	return out
}

// pulsarStatusOptions builds the work-status chip options.
func pulsarStatusOptions() [][2]string {
	out := make([][2]string, 0, len(network.PulsarWorkStatuses))
	for _, st := range network.PulsarWorkStatuses {
		out = append(out, [2]string{st, pulsarStatusLabel(st)})
	}
	return out
}

// pulsarKindOptions builds the shelf-kind chip options.
func pulsarKindOptions() [][2]string {
	out := make([][2]string, 0, len(network.PulsarCollectionKinds))
	for _, k := range network.PulsarCollectionKinds {
		out = append(out, [2]string{k, pulsarKindLabel(k)})
	}
	return out
}

// pulsarCollectionDomain returns a shelf's domain, defaulting to custom.
func pulsarCollectionDomain(coll network.PulsarCollection) string {
	if strings.TrimSpace(coll.Domain) == "" {
		return network.PulsarDomainCustom
	}
	return strings.TrimSpace(coll.Domain)
}

// pulsarItemTitle returns the row title of a shelf item, falling back to the
// catalog record's ID when neither title is present.
func pulsarItemTitle(item network.PulsarCollectionItem) string {
	if title := strings.TrimSpace(item.DisplayTitle()); title != "" {
		return title
	}
	if id := strings.TrimSpace(item.CatalogID); id != "" {
		return id
	}
	return locales.PulsarCollectionItem()
}

// pulsarLoadCollections loads the signed-in account's shelves with their
// items, skipping the server-managed favourites shelf. The literature
// defaults request comes first so a fresh account sees its reading list.
func pulsarLoadCollections(ctx context.Context, src PulsarSource) ([]network.PulsarCollection, error) {
	_, _ = src.ListPulsarDefaultCollections(ctx, network.PulsarDomainLiterature)
	list, _, err := src.ListPulsarCollections(ctx, network.PulsarCollectionQuery{Take: 50})
	if err != nil {
		return nil, err
	}
	out := make([]network.PulsarCollection, 0, len(list))
	for _, summary := range list {
		if summary.Kind == network.PulsarKindFavorites {
			continue
		}
		full, err := src.GetPulsarCollection(ctx, summary.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, full)
	}
	return out, nil
}

// pulsarEnsureTrackCollection finds the shelf a work in domain should be
// tracked in, creating the domain's default shelf when none exists.
func pulsarEnsureTrackCollection(ctx context.Context, src PulsarSource, collections []network.PulsarCollection, domain string) (string, error) {
	if strings.TrimSpace(domain) == "" {
		domain = network.PulsarDomainCustom
	}
	for _, coll := range collections {
		if coll.Kind == network.PulsarKindFavorites {
			continue
		}
		if pulsarCollectionDomain(coll) == domain {
			return coll.ID, nil
		}
	}
	defaults, err := src.ListPulsarDefaultCollections(ctx, domain)
	if err == nil {
		for _, coll := range defaults {
			if coll.Kind != network.PulsarKindFavorites && coll.ID != "" {
				return coll.ID, nil
			}
		}
	}
	created, err := src.CreatePulsarCollection(ctx, network.PulsarCollectionInput{
		Name:   pulsarShelfName(domain),
		Domain: domain,
		Kind:   network.PulsarCollectionKindForDomain(domain),
	})
	if err != nil {
		return "", err
	}
	return created.ID, nil
}

// ── Loaders ──────────────────────────────────────────────────────────────

func (a *App) pulsarManageLoadShelves(st *pulsarManageState, c *ui.Context, src PulsarSource, ctx context.Context) {
	st.colLoading.Set(true)
	st.colErr.Set("")
	go func() {
		cols, err := pulsarLoadCollections(ctx, src)
		c.Post(func() {
			st.colLoading.Set(false)
			if err != nil {
				st.colErr.Set(err.Error())
				return
			}
			st.collections.Set(cols)
		})
	}()
}

func (a *App) pulsarManageLoadFavourites(st *pulsarManageState, c *ui.Context, src PulsarSource, ctx context.Context, domain string) {
	st.favLoading.Set(true)
	st.favErr.Set("")
	go func() {
		items, err := src.ListPulsarFavourites(ctx, domain)
		c.Post(func() {
			if st.favDomain.Peek() != domain {
				return
			}
			st.favLoading.Set(false)
			if err != nil {
				st.favErr.Set(err.Error())
				return
			}
			st.favourites.Set(items)
		})
	}()
}

func (a *App) pulsarManageLoadBangumi(st *pulsarManageState, c *ui.Context, src PulsarSource, ctx context.Context) {
	st.bangumiLoading.Set(true)
	st.bangumiErr.Set("")
	go func() {
		conn, err := src.GetPulsarBangumiConnection(ctx)
		c.Post(func() {
			st.bangumiLoading.Set(false)
			if err != nil {
				st.bangumiErr.Set(err.Error())
				return
			}
			st.bangumi.Set(&conn)
		})
	}()
}

func (a *App) pulsarManageLoadActivity(st *pulsarManageState, c *ui.Context, src PulsarSource, ctx context.Context) {
	st.actLoading.Set(true)
	st.actErr.Set("")
	domain := st.historyDomain.Peek()
	fail := func(err error) {
		c.Post(func() {
			st.actLoading.Set(false)
			st.actErr.Set(err.Error())
		})
	}
	go func() {
		sessions, err := src.ListPulsarActiveSessions(ctx)
		if err != nil {
			fail(err)
			return
		}
		stats, err := src.GetPulsarMyStats(ctx, "")
		if err != nil {
			fail(err)
			return
		}
		history, total, err := src.ListPulsarMyHistory(ctx, domain, 0, pulsarHistoryPageSize)
		if err != nil {
			fail(err)
			return
		}
		c.Post(func() {
			st.actLoading.Set(false)
			st.actErr.Set("")
			st.sessions.Set(sessions)
			st.stats.Set(stats)
			if st.historyDomain.Peek() == domain {
				st.history.Set(history)
				st.historyTotal.Set(total)
				st.historyErr.Set("")
			}
		})
	}()
}

func (a *App) pulsarManageLoadHistory(st *pulsarManageState, c *ui.Context, src PulsarSource, ctx context.Context, appendMode bool) {
	if appendMode && st.historyBusy.Peek() {
		return
	}
	domain := st.historyDomain.Peek()
	offset := 0
	if appendMode {
		offset = len(st.history.Peek())
	} else {
		st.historyErr.Set("")
	}
	st.historyGen++
	gen := st.historyGen
	st.historyBusy.Set(true)
	go func() {
		list, total, err := src.ListPulsarMyHistory(ctx, domain, offset, pulsarHistoryPageSize)
		c.Post(func() {
			if st.historyGen != gen || st.historyDomain.Peek() != domain {
				return
			}
			st.historyBusy.Set(false)
			if err != nil {
				st.historyErr.Set(err.Error())
				return
			}
			if appendMode {
				st.history.Set(append(append([]network.PulsarScrobble(nil), st.history.Peek()...), list...))
			} else {
				st.history.Set(list)
			}
			st.historyTotal.Set(total)
			st.historyErr.Set("")
		})
	}()
}

// ── Manage page ──────────────────────────────────────────────────────────

// pulsarManagePage renders Solian's PulsarManageScreen: the Manage tab holds
// shelves, favourites, tracked work statuses, and Bangumi sync settings; the
// Activity tab holds now playing, media stats, and playback history.
func (a *App) pulsarManagePage(wide func() bool) {
	c := ui.Current()
	src, hasSource := a.session.Source.(PulsarSource)
	canFetch := hasSource && a.pulsarAuthed()
	st := newPulsarManageState(canFetch)

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	if canFetch {
		a.pulsarManageLoadShelves(st, c, src, ctx)
		a.pulsarManageLoadFavourites(st, c, src, ctx, st.favDomain.Peek())
		a.pulsarManageLoadHistory(st, c, src, ctx, false)
		a.pulsarManageLoadBangumi(st, c, src, ctx)
	}

	ui.Watch(st.tab.Get, func(tab, prev string) {
		if tab == prev || !canFetch {
			return
		}
		if tab == pulsarTabActivity && !st.actLoading.Peek() && st.stats.Peek() == nil && st.sessions.Peek() == nil {
			a.pulsarManageLoadActivity(st, c, src, ctx)
		}
	})
	ui.Watch(st.favDomain.Get, func(domain, prev string) {
		if domain == prev || !canFetch {
			return
		}
		a.pulsarManageLoadFavourites(st, c, src, ctx, domain)
	})
	ui.Watch(st.historyDomain.Get, func(domain, prev string) {
		if domain == prev || !canFetch {
			return
		}
		a.pulsarManageLoadHistory(st, c, src, ctx, false)
	})

	refreshAll := func() {
		if !canFetch {
			return
		}
		a.pulsarManageLoadShelves(st, c, src, ctx)
		a.pulsarManageLoadFavourites(st, c, src, ctx, st.favDomain.Peek())
		a.pulsarManageLoadHistory(st, c, src, ctx, false)
		a.pulsarManageLoadBangumi(st, c, src, ctx)
		if st.tab.Peek() == pulsarTabActivity {
			a.pulsarManageLoadActivity(st, c, src, ctx)
		}
	}

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill),
	))
	page.Children(func() {
		a.subPageHeader(locales.AccountPulsar(), iui.GlyphIcon(icons.MaterialCloudSync), func() {
			headerIcon(locales.Refresh(), iui.GlyphIcon(icons.MaterialRefresh), refreshAll)
		})

		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			feedColumn(func() {
				if !canFetch {
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialLock),
						Title: locales.SignIn(),
						Body:  locales.PulsarSignInHint(),
						Action: func() {
							iui.ButtonPrimary(locales.SettingsTitle(), iui.ButtonOptions{
								Size:    iui.SizeSmall,
								OnClick: a.openSettings,
							})
						},
					})
					return
				}
				ui.Column().Style(s.Of(
					s.Width(s.Fill), s.Padding(4, 0, 8, 0), s.NoShrink(true),
				)).Children(func() {
					iui.SegmentedTabs(st.tab, []iui.Tab{
						{Key: pulsarTabManage, Label: locales.PulsarTabManage()},
						{Key: pulsarTabActivity, Label: locales.PulsarTabActivity()},
					}, iui.TabBoxOptions{Label: locales.AccountPulsar()})
				})
				sv := iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.Base100}, func() {
					ui.Column().Style(s.Of(
						s.Width(s.Fill), s.Padding(4, 0, 32, 24), s.Gap(12),
					)).Children(func() {
						ui.Show(func() bool { return st.tab.Get() == pulsarTabManage }, func() {
							a.pulsarCollectionsSection(st, c, src, ctx)
							a.pulsarFavouritesSection(st, c, src, ctx)
							a.pulsarWorkStatusesSection(st, c, src)
							a.pulsarManageHistorySection(st, c, src, ctx)
							a.pulsarBangumiSection(st, c, src, ctx)
						})
						ui.Show(func() bool { return st.tab.Get() == pulsarTabActivity }, func() {
							a.pulsarActivitySection(st, c, src, ctx)
						})
					})
				})
				sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
			})
		})

		a.pulsarCollectionsSeeAllDialog(st, c, src, ctx)
		a.pulsarFavouritesSeeAllDialog(st, c, src, ctx)
		a.pulsarWorkStatusesSeeAllDialog(st, c, src)
		a.pulsarCollectionEditorDialog(st, c, src, ctx)
		a.pulsarCollectionDetailDialog(st, c, src, ctx)
		a.pulsarItemEditorDialog(st, c, src, ctx)
		a.pulsarFavouriteDialog(st, c, src, ctx)
		a.pulsarScrobbleDialog(st, c, src, ctx)
		a.pulsarTrackDialog(st, c, src, ctx)
		a.pulsarConfirmDialog(st, c, src, ctx)
	})
}

// ── Manage tab sections ──────────────────────────────────────────────────

func (a *App) pulsarCollectionsSection(st *pulsarManageState, c *ui.Context, src PulsarSource, ctx context.Context) {
	openCreate := func() {
		st.colEditID.Set("")
		st.colEditName.Set("")
		st.colEditDesc.Set("")
		st.colEditArtwork.Set("")
		st.colEditDomain.Set(network.PulsarDomainMusic)
		st.colEditKind.Set(network.PulsarKindPlaylist)
		st.colEditPublic.Set(true)
		st.colEditErr.Set("")
		st.colEditBusy.Set(false)
		st.colEditOpen.Set(true)
	}
	pulsarCard(func() {
		pulsarSectionHeader(iui.GlyphIcon(icons.MaterialFolder), locales.PulsarCollections(), func() {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.NoShrink(true))).Children(func() {
				ui.Show(func() bool { return len(st.collections.Get()) > 0 }, func() {
					iui.Button(locales.PulsarSeeAll(), iui.ButtonOptions{
						Kind:    iui.KindQuiet,
						Size:    iui.SizeXSmall,
						OnClick: func() { st.colSeeAllOpen.Set(true) },
					})
				})
				iui.PillButton(locales.PulsarCreateCollection(), iui.GlyphIcon(icons.MaterialAdd), iui.ButtonOptions{
					Size:    iui.SizeXSmall,
					OnClick: openCreate,
				})
			})
		})
		options := append([][2]string{{"", locales.PulsarAll()}}, pulsarDomainOptions()...)
		pulsarScrollChipGroup(st.colDomainFilter, options)
		ui.Dynamic(func() {
			switch {
			case st.colLoading.Get():
				iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonRows, Rows: 2})
			case st.colErr.Get() != "":
				pulsarErrorText(st.colErr.Get())
				ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.Start))).Children(func() {
					iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
						Size: iui.SizeXSmall,
						OnClick: func() {
							a.pulsarManageLoadShelves(st, c, src, ctx)
						},
					})
				})
			default:
				filter := st.colDomainFilter.Get()
				var filtered []network.PulsarCollection
				for _, coll := range st.collections.Get() {
					if filter != "" && pulsarCollectionDomain(coll) != filter {
						continue
					}
					filtered = append(filtered, coll)
				}
				if len(filtered) == 0 {
					pulsarHint(locales.PulsarCollectionsEmpty())
					return
				}
				entries := make([]pulsarShelfEntry, 0, len(filtered))
				for _, coll := range filtered {
					coll := coll
					domain := pulsarCollectionDomain(coll)
					badge := locales.PulsarCollectionPrivate()
					badgeColor := iui.Dim
					if coll.IsPublic {
						badge = locales.PulsarCollectionPublic()
						badgeColor = iui.Success
					}
					entries = append(entries, pulsarShelfEntry{
						Title:        coll.Name,
						Subtitle:     fmt.Sprintf("%s · %s · %d", pulsarDomainLabel(domain), pulsarKindLabel(coll.Kind), len(coll.Items)),
						Artwork:      pulsarArtworkSlice(coll.ArtworkURL),
						FallbackIcon: pulsarKindIcon(coll.Kind),
						Badge:        badge,
						BadgeColor:   badgeColor,
						CornerLabel:  strconv.Itoa(len(coll.Items)),
						OnTap: func() {
							a.pulsarOpenCollectionDetail(st, c, src, ctx, coll.ID)
						},
					})
				}
				pulsarShelf(pulsarShelfOptions{
					Entries:     entries,
					TileWidth:   124,
					AspectRatio: 1.0,
				})
			}
		})
	})
}

func (a *App) pulsarCollectionRow(st *pulsarManageState, c *ui.Context, src PulsarSource, ctx context.Context, coll network.PulsarCollection) {
	row := ui.ButtonBase().Label(coll.Name).Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
		s.Padding(8, 10), s.Radius(iui.RadiusControl), s.Background(iui.Base100),
		s.Hover(s.Background(iui.CardBgHover)), cardMotion,
	))
	row.OnClick(func() {
		a.pulsarOpenCollectionDetail(st, c, src, ctx, coll.ID)
	})
	row.Children(func() {
		pulsarThumb(coll.ArtworkURL, pulsarKindIcon(coll.Kind), 40)
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			ui.Text(coll.Name).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
				s.TextColor(iui.BaseContent), s.SingleLine(true),
			))
			meta := fmt.Sprintf("%s · %s · %d", pulsarDomainLabel(pulsarCollectionDomain(coll)), pulsarKindLabel(coll.Kind), len(coll.Items))
			ui.Text(meta).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
			))
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(6), s.Align(s.Center))).Children(func() {
				visibility := locales.PulsarCollectionPrivate()
				if coll.IsPublic {
					visibility = locales.PulsarCollectionPublic()
				}
				iui.Chip(visibility)
			})
		})
		iui.GlyphIcon(icons.MaterialChevronRight).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Faint), s.NoShrink(true)))
	})
}

func (a *App) pulsarOpenCollectionDetail(st *pulsarManageState, c *ui.Context, src PulsarSource, ctx context.Context, id string) {
	id = strings.TrimSpace(id)
	if id == "" {
		return
	}
	st.detailID.Set(id)
	st.detail.Set(nil)
	st.detailErr.Set("")
	st.detailLoading.Set(true)
	st.detailOpen.Set(true)
	a.pulsarReloadCollectionDetail(st, c, src, ctx, id)
}

func (a *App) pulsarReloadCollectionDetail(st *pulsarManageState, c *ui.Context, src PulsarSource, ctx context.Context, id string) {
	st.detailLoading.Set(true)
	go func() {
		coll, err := src.GetPulsarCollection(ctx, id)
		c.Post(func() {
			if st.detailID.Peek() != id {
				return
			}
			st.detailLoading.Set(false)
			if err != nil {
				st.detailErr.Set(err.Error())
				return
			}
			st.detailErr.Set("")
			st.detail.Set(&coll)
		})
	}()
}

func (a *App) pulsarFavouritesSection(st *pulsarManageState, c *ui.Context, src PulsarSource, ctx context.Context) {
	openAdd := func() {
		st.favFormDomain.Set(st.favDomain.Peek())
		st.favFormKind.Set(network.PulsarFavouriteTrack)
		st.favFormTitle.Set("")
		st.favFormSub.Set("")
		st.favFormArt.Set("")
		st.favFormCatalog.Set("")
		st.favFormErr.Set("")
		st.favBusy.Set(false)
		st.favOpen.Set(true)
	}
	pulsarCard(func() {
		pulsarSectionHeader(iui.FilledGlyphIcon(icons.MaterialFavorite), locales.PulsarFavorites(), func() {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.NoShrink(true))).Children(func() {
				ui.Show(func() bool { return len(st.favourites.Get()) > 0 }, func() {
					iui.Button(locales.PulsarSeeAll(), iui.ButtonOptions{
						Kind:    iui.KindQuiet,
						Size:    iui.SizeXSmall,
						OnClick: func() { st.favSeeAllOpen.Set(true) },
					})
				})
				iui.PillButton(locales.PulsarAddFavorite(), iui.GlyphIcon(icons.MaterialAdd), iui.ButtonOptions{
					Size:    iui.SizeXSmall,
					OnClick: openAdd,
				})
			})
		})
		pulsarScrollChipGroup(st.favDomain, pulsarDomainOptions())
		ui.Dynamic(func() {
			switch {
			case st.favLoading.Get():
				iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonRows, Rows: 2})
			case st.favErr.Get() != "":
				pulsarErrorText(st.favErr.Get())
				ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.Start))).Children(func() {
					iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
						Size: iui.SizeXSmall,
						OnClick: func() {
							a.pulsarManageLoadFavourites(st, c, src, ctx, st.favDomain.Peek())
						},
					})
				})
			case len(st.favourites.Get()) == 0:
				pulsarHint(locales.PulsarFavoritesEmpty())
			default:
				domain := st.favDomain.Get()
				items := st.favourites.Get()
				entries := make([]pulsarShelfEntry, 0, len(items))
				for _, item := range items {
					item := item
					catalogID := pulsarItemCatalogID(item)
					itemDomain := item.DisplayDomain()
					if itemDomain == network.PulsarDomainCustom {
						itemDomain = domain
					}
					entry := pulsarShelfEntry{
						Title:        pulsarFirstNonEmpty(item.DisplayTitle(), item.CatalogID, locales.PulsarCollectionItem()),
						Subtitle:     item.DisplaySubtitle(),
						Artwork:      pulsarArtworkSlice(item.DisplayArtwork()),
						FallbackIcon: pulsarDomainIcon(itemDomain),
						CornerLabel:  pulsarFavouriteKindLabel(item.Kind),
					}
					if catalogID != "" {
						entry.OnTap = func() { a.openPulsarWork(catalogID) }
						entry.ActionLabel = locales.PulsarRemoveFavorite()
						entry.ActionIcon = pulsarIconPtr(iui.FilledGlyphIcon(icons.MaterialFavorite))
						entry.OnAction = func() {
							a.pulsarUnsetFavourite(st, c, src, ctx, domain, catalogID)
						}
					}
					entries = append(entries, entry)
				}
				pulsarShelf(pulsarShelfOptions{
					Entries:     entries,
					TileWidth:   pulsarShelfTileWidth(domain),
					AspectRatio: pulsarShelfAspect(domain),
				})
			}
		})
	})
}

func (a *App) pulsarFavouriteRow(st *pulsarManageState, c *ui.Context, src PulsarSource, ctx context.Context, domain string, item network.PulsarCollectionItem) {
	row := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
		s.Padding(8, 10), s.Radius(iui.RadiusControl), s.Background(iui.Base100),
	))
	row.Children(func() {
		pulsarThumb(item.DisplayArtwork(), pulsarDomainIcon(item.DisplayDomain()), 40)
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			title := pulsarFirstNonEmpty(item.DisplayTitle(), item.CatalogID)
			if title == "" {
				title = locales.PulsarCollectionItem()
			}
			var onClick func()
			if id := pulsarItemCatalogID(item); id != "" {
				onClick = func() {
					a.openPulsarWork(id)
				}
			}
			pulsarLinkText(title, onClick)
			if subtitle := item.DisplaySubtitle(); subtitle != "" {
				ui.Text(subtitle).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
				))
			}
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(6), s.Align(s.Center))).Children(func() {
				iui.Chip(pulsarFavouriteKindLabel(item.Kind))
			})
		})
		if catalogID := pulsarItemCatalogID(item); catalogID != "" {
			iui.IconButton(locales.PulsarRemoveFavorite(), iui.GlyphIcon(icons.MaterialDelete), iui.ButtonOptions{
				Kind: iui.KindQuiet,
				Size: iui.SizeXSmall,
				OnClick: func() {
					a.pulsarUnsetFavourite(st, c, src, ctx, domain, catalogID)
				},
			})
		}
	})
}

func (a *App) pulsarUnsetFavourite(st *pulsarManageState, c *ui.Context, src PulsarSource, ctx context.Context, domain, catalogID string) {
	go func() {
		err := src.UnsetPulsarFavourite(ctx, domain, catalogID)
		c.Post(func() {
			if err != nil {
				showSnackbar(c, err.Error())
				return
			}
			showSnackbar(c, locales.PulsarFavoriteRemoved())
			if st.favDomain.Peek() == domain {
				a.pulsarManageLoadFavourites(st, c, src, ctx, domain)
			}
		})
	}()
}

// pulsarAddFavouriteFromScrobble puts a history record into favourites for its
// domain: by catalog ID when the record carries one, otherwise inline.
func (a *App) pulsarAddFavouriteFromScrobble(st *pulsarManageState, c *ui.Context, src PulsarSource, ctx context.Context, sc network.PulsarScrobble) {
	artwork := sc.ArtworkURL
	if artwork == "" && sc.CatalogItem != nil {
		artwork = sc.CatalogItem.ArtworkURL
	}
	in := network.PulsarFavouriteInput{
		Domain:     pulsarFirstNonEmpty(sc.Domain, network.PulsarDomainMusic),
		CatalogID:  pulsarScrobbleCatalogID(sc),
		Title:      sc.Title,
		Subtitle:   sc.Subtitle,
		Caption:    sc.Caption,
		ArtworkURL: artwork,
		Kind:       network.PulsarFavouriteTrack,
	}
	if in.CatalogID == "" && strings.TrimSpace(in.Title) == "" {
		return
	}
	go func() {
		_, err := src.SetPulsarFavourite(ctx, in)
		c.Post(func() {
			if err != nil {
				showSnackbar(c, err.Error())
				return
			}
			showSnackbar(c, locales.PulsarAddedToFavorites())
			if st.favDomain.Peek() == in.Domain {
				a.pulsarManageLoadFavourites(st, c, src, ctx, in.Domain)
			}
		})
	}()
}

func (a *App) pulsarWorkStatusesSection(st *pulsarManageState, c *ui.Context, src PulsarSource) {
	pulsarCard(func() {
		pulsarSectionHeader(iui.GlyphIcon(icons.MaterialChecklist), locales.PulsarWorkStatuses(), func() {
			iui.PillButton(locales.PulsarTrackWork(), iui.GlyphIcon(icons.MaterialAdd), iui.ButtonOptions{
				Size: iui.SizeXSmall,
				OnClick: func() {
					a.pulsarOpenTrackDialog(st, "", "", "", "", network.PulsarDomainAnime)
				},
			})
		})
		pulsarScrollChipGroup(st.workFilter, append([][2]string{{"", locales.PulsarAll()}}, pulsarStatusOptions()...))
		ui.Dynamic(func() {
			switch {
			case st.colLoading.Get():
				iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonRows, Rows: 2})
			case st.colErr.Get() != "":
				pulsarHint(locales.PulsarWorkStatusesEmpty())
			default:
				filter := st.workFilter.Get()
				type workShelf struct {
					coll  network.PulsarCollection
					items []network.PulsarCollectionItem
				}
				var shelves []workShelf
				for _, coll := range st.collections.Get() {
					var items []network.PulsarCollectionItem
					for _, item := range coll.Items {
						if filter != "" && item.Status != filter {
							continue
						}
						if filter == "" && item.Status == "" && item.Rating == nil &&
							strings.TrimSpace(item.Note) == "" && coll.Kind == network.PulsarKindPlaylist {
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
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(16))).Children(func() {
					for _, shelf := range shelves {
						shelf := shelf
						domain := pulsarCollectionDomain(shelf.coll)
						entries := make([]pulsarShelfEntry, 0, len(shelf.items))
						for _, item := range shelf.items {
							item := item
							entry := pulsarShelfEntry{
								Title:        pulsarItemTitle(item),
								Subtitle:     item.DisplaySubtitle(),
								Artwork:      pulsarArtworkSlice(item.DisplayArtwork()),
								FallbackIcon: pulsarDomainIcon(item.DisplayDomain()),
								OnTap: func() {
									a.pulsarOpenItemEditor(st, c, src, shelf.coll, &item)
								},
							}
							if item.Status != "" {
								entry.Badge = pulsarStatusLabel(item.Status)
								entry.BadgeColor = pulsarStatusInk(item.Status)
							}
							if item.Rating != nil && *item.Rating > 0 {
								entry.CornerLabel = strconv.Itoa(*item.Rating)
								entry.CornerIcon = pulsarIconPtr(iui.FilledGlyphIcon(icons.MaterialStar))
							}
							entries = append(entries, entry)
						}
						shelfID := shelf.coll.ID
						pulsarShelf(pulsarShelfOptions{
							Title:       shelf.coll.Name,
							Icon:        pulsarIconPtr(pulsarDomainIcon(domain)),
							Count:       len(shelf.items),
							ShowCount:   true,
							Entries:     entries,
							TileWidth:   pulsarShelfTileWidth(domain),
							AspectRatio: pulsarShelfAspect(domain),
							OnSeeAll: func() {
								st.workSeeAllColID.Set(shelfID)
								st.workSeeAllOpen.Set(true)
							},
						})
					}
				})
			}
		})
	})
}

func (a *App) pulsarWorkStatusRow(st *pulsarManageState, c *ui.Context, src PulsarSource, coll network.PulsarCollection, item network.PulsarCollectionItem) {
	row := ui.ButtonBase().Label(pulsarItemTitle(item)).Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
		s.Padding(8, 10), s.Radius(iui.RadiusControl), s.Background(iui.Base100),
		s.Hover(s.Background(iui.CardBgHover)), cardMotion,
	))
	row.OnClick(func() {
		a.pulsarOpenItemEditor(st, c, src, coll, &item)
	})
	row.Children(func() {
		pulsarThumb(item.DisplayArtwork(), pulsarDomainIcon(item.DisplayDomain()), 40)
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(3))).Children(func() {
			ui.Text(pulsarItemTitle(item)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
				s.TextColor(iui.BaseContent), s.SingleLine(true),
			))
			if subtitle := item.DisplaySubtitle(); subtitle != "" {
				ui.Text(subtitle).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
				))
			}
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(6), s.Align(s.Center))).Children(func() {
				if item.Status != "" {
					pulsarStatusChip(item.Status)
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
		iui.GlyphIcon(icons.MaterialChevronRight).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Faint), s.NoShrink(true)))
	})
}

func pulsarStatusChip(status string) ui.Element {
	ink := pulsarStatusInk(status)
	chip := ui.Box().Style(s.Of(
		s.Padding(2, 8), s.Radius(iui.RadiusCapsule), s.Background(ink.Alpha(0.14)),
	))
	chip.Children(func() {
		ui.Text(pulsarStatusLabel(status)).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(ink),
		))
	})
	return chip
}

func (a *App) pulsarBangumiSection(st *pulsarManageState, c *ui.Context, src PulsarSource, ctx context.Context) {
	pulsarCard(func() {
		pulsarSectionHeader(iui.GlyphIcon(icons.MaterialCloudSync), locales.PulsarBangumiSync(), nil)
		ui.Dynamic(func() {
			switch {
			case st.bangumiLoading.Get():
				iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonRows, Rows: 1})
			case st.bangumiErr.Get() != "":
				pulsarErrorText(st.bangumiErr.Get())
				ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.Start))).Children(func() {
					iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
						Size: iui.SizeXSmall,
						OnClick: func() {
							a.pulsarManageLoadBangumi(st, c, src, ctx)
						},
					})
				})
			default:
				conn := st.bangumi.Get()
				if conn == nil || !conn.Configured {
					pulsarHint(locales.PulsarBangumiNotConfigured())
					return
				}
				pulsarHint(locales.PulsarBangumiDescription())
				if !conn.Linked {
					pulsarHint(locales.PulsarBangumiManageHint())
					return
				}
				if name := pulsarFirstNonEmpty(conn.Nickname, conn.RemoteUsername, conn.RemoteUserID); name != "" {
					ui.Text(name).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent),
					))
				}
				synced := locales.PulsarBangumiNeverSynced()
				if conn.LastSyncedAt != nil && !conn.LastSyncedAt.IsZero() {
					synced = locales.PulsarBangumiLastSynced() + " · " + relativeTime(c.Locale(), c.Now(), *conn.LastSyncedAt)
				}
				ui.Text(synced).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
				))
				if strings.TrimSpace(conn.LastError) != "" {
					pulsarErrorText(conn.LastError)
				}
				pulsarToggleRow(locales.PulsarBangumiSyncEnabled(), "", func() bool {
					cur := st.bangumi.Get()
					return cur != nil && cur.SyncEnabled
				}, func() {
					cur := st.bangumi.Peek()
					if cur == nil || st.bangumiBusy.Peek() {
						return
					}
					next := !cur.SyncEnabled
					a.pulsarBangumiUpdate(st, c, src, ctx, network.PulsarBangumiUpdate{SyncEnabled: &next})
				})
				ui.Text(locales.PulsarBangumiConflictPolicy()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(iui.Dim),
				))
				pulsarOptionChips([][2]string{
					{"remote", locales.PulsarBangumiConflictRemote()},
					{"local", locales.PulsarBangumiConflictLocal()},
					{"newest", locales.PulsarBangumiConflictNewest()},
				}, func(key string) bool {
					cur := st.bangumi.Get()
					return cur != nil && cur.ConflictPolicy == key
				}, func(key string) {
					cur := st.bangumi.Peek()
					if cur == nil || st.bangumiBusy.Peek() || cur.ConflictPolicy == key {
						return
					}
					policy := key
					a.pulsarBangumiUpdate(st, c, src, ctx, network.PulsarBangumiUpdate{ConflictPolicy: &policy})
				})
				if len(conn.Collections) > 0 {
					ui.Text(locales.PulsarBangumiCollections()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(iui.Dim),
					))
					iui.HScroll(iui.HScrollOptions{
						Extent:          20,
						Color:           iui.CardBg,
						Gap:             6,
						PaddingY:        2,
						NoScrollButtons: true,
						Content: func() {
							for _, col := range conn.Collections {
								name := pulsarFirstNonEmpty(col.Name, pulsarDomainLabel(col.Domain))
								iui.Chip(fmt.Sprintf("%s · %d", name, col.Items)).Style(s.Of(s.NoShrink(true)))
							}
						},
					})
				}
				ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.Start))).Children(func() {
					label := locales.PulsarBangumiSyncNow()
					if st.bangumiBusy.Get() {
						label = locales.Processing()
					}
					iui.PillButton(label, iui.GlyphIcon(icons.MaterialSyncAlt), iui.ButtonOptions{
						Size:     iui.SizeXSmall,
						Disabled: st.bangumiBusy.Get(),
						OnClick: func() {
							a.pulsarBangumiSyncNow(st, c, src, ctx)
						},
					})
				})
			}
		})
	})
}

func (a *App) pulsarBangumiUpdate(st *pulsarManageState, c *ui.Context, src PulsarSource, ctx context.Context, upd network.PulsarBangumiUpdate) {
	if st.bangumiBusy.Peek() {
		return
	}
	st.bangumiBusy.Set(true)
	go func() {
		conn, err := src.UpdatePulsarBangumiConnection(ctx, upd)
		c.Post(func() {
			st.bangumiBusy.Set(false)
			if err != nil {
				showSnackbar(c, err.Error())
				return
			}
			st.bangumi.Set(&conn)
			showSnackbar(c, locales.SettingsSaved())
		})
	}()
}

func (a *App) pulsarBangumiSyncNow(st *pulsarManageState, c *ui.Context, src PulsarSource, ctx context.Context) {
	if st.bangumiBusy.Peek() {
		return
	}
	st.bangumiBusy.Set(true)
	go func() {
		result, err := src.SyncPulsarBangumi(ctx)
		c.Post(func() {
			st.bangumiBusy.Set(false)
			if err != nil {
				showSnackbar(c, err.Error())
				return
			}
			showSnackbar(c, fmt.Sprintf("%s · %d↓ %d↑", locales.PulsarBangumiSyncDone(), result.Pulled, result.Pushed))
			a.pulsarManageLoadBangumi(st, c, src, ctx)
			a.pulsarManageLoadShelves(st, c, src, ctx)
		})
	}()
}

// ── Activity (profile-style) sections ────────────────────────────────────

func (a *App) pulsarActivitySection(st *pulsarManageState, c *ui.Context, src PulsarSource, ctx context.Context) {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(12))).Children(func() {
		ui.Dynamic(func() {
			switch {
			case st.actLoading.Get():
				iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 3})
				return
			case st.actErr.Get() != "":
				iui.EmptyState(iui.EmptyStateOptions{
					Icon:  iui.GlyphIcon(icons.MaterialWarning),
					Title: locales.FailedLoad(),
					Body:  st.actErr.Get(),
					Action: func() {
						iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
							Size: iui.SizeXSmall,
							OnClick: func() {
								a.pulsarManageLoadActivity(st, c, src, ctx)
							},
						})
					},
				})
				return
			}
			a.pulsarNowPlayingCard(st)
			a.pulsarStatsCard(st)
			a.pulsarHistorySection(st, c, src, ctx)
		})
		autoLoadMore(
			func() bool {
				if st.actLoading.Get() || st.actErr.Get() != "" {
					return false
				}
				n, total := len(st.history.Get()), st.historyTotal.Get()
				if n == 0 || n%pulsarHistoryPageSize != 0 {
					return false
				}
				return total == 0 || n < total
			},
			st.historyBusy.Get,
			func() int { return len(st.history.Get()) },
			func() { a.pulsarManageLoadHistory(st, c, src, ctx, true) },
		)
	})
}

func (a *App) pulsarNowPlayingCard(st *pulsarManageState) {
	sessions := st.sessions.Get()
	pulsarCard(func() {
		pulsarSectionHeader(iui.FilledGlyphIcon(icons.MaterialPlayCircle), locales.PulsarNowPlaying(), nil)
		if len(sessions) == 0 {
			pulsarHint(locales.PulsarNowPlayingEmpty())
			return
		}
		entries := make([]pulsarShelfEntry, 0, len(sessions))
		for _, sess := range sessions {
			sess := sess
			artwork := sess.ArtworkURL
			if artwork == "" {
				artwork = sess.LargeImage
			}
			if artwork == "" && sess.CatalogItem != nil {
				artwork = sess.CatalogItem.ArtworkURL
			}
			meta := strings.TrimSpace(sess.Subtitle)
			if meta == "" {
				meta = pulsarDomainLabel(pulsarFirstNonEmpty(sess.Domain, network.PulsarDomainCustom))
				if sess.DurationSeconds > 0 {
					meta += fmt.Sprintf(" · %s / %s", pulsarClock(sess.ProgressSeconds), pulsarClock(sess.DurationSeconds))
				} else if sess.ProgressSeconds > 0 {
					meta += " · " + pulsarClock(sess.ProgressSeconds)
				}
			}
			entry := pulsarShelfEntry{
				Title:        pulsarFirstNonEmpty(sess.Title, locales.PulsarCollectionItem()),
				Subtitle:     meta,
				Artwork:      pulsarArtworkSlice(artwork),
				FallbackIcon: pulsarDomainIcon(sess.Domain),
			}
			if sess.IsPaused {
				entry.Badge = locales.PulsarNowPlayingPaused()
				entry.BadgeColor = iui.Warning
			}
			if id := pulsarFirstNonEmpty(sess.CatalogID, pulsarCatalogID(sess.CatalogItem)); id != "" {
				entry.OnTap = func() { a.openPulsarWork(id) }
			}
			entries = append(entries, entry)
		}
		pulsarShelf(pulsarShelfOptions{
			Entries:     entries,
			TileWidth:   112,
			AspectRatio: 1.0,
		})
	})
}

// pulsarClock formats seconds as m:ss.
func pulsarClock(seconds int) string {
	if seconds < 0 {
		seconds = 0
	}
	return fmt.Sprintf("%d:%02d", seconds/60, seconds%60)
}

func (a *App) pulsarStatsCard(st *pulsarManageState) {
	stats := st.stats.Get()
	pulsarCard(func() {
		pulsarSectionHeader(iui.GlyphIcon(icons.MaterialTrendingUp), locales.PulsarStats(), nil)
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
			iui.HScroll(iui.HScrollOptions{
				Extent:          20,
				Color:           iui.CardBg,
				Gap:             6,
				PaddingY:        2,
				NoScrollButtons: true,
				Content: func() {
					for _, domain := range pulsarBreakdownOrder(stats.DomainBreakdown) {
						iui.Chip(fmt.Sprintf("%s · %d", pulsarDomainLabel(domain), stats.DomainBreakdown[domain])).Style(s.Of(s.NoShrink(true)))
					}
				},
			})
		}
		if len(stats.TopItems) > 0 {
			entries := make([]pulsarShelfEntry, 0, len(stats.TopItems))
			for _, item := range stats.TopItems {
				entries = append(entries, pulsarShelfEntry{
					Title:        item.Name,
					Subtitle:     item.Subtitle,
					Artwork:      pulsarArtworkSlice(item.ArtworkURL),
					FallbackIcon: pulsarDomainIcon(stats.Domain),
					CornerLabel:  fmt.Sprintf("%d×", item.Count),
				})
			}
			pulsarShelf(pulsarShelfOptions{
				Title:       locales.PulsarTopWorks(),
				Entries:     entries,
				TileWidth:   104,
				AspectRatio: 1.0,
			})
		}
		if len(stats.TopCreators) > 0 {
			ui.Text(locales.PulsarTopCreators()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(iui.Dim),
			))
			iui.HScroll(iui.HScrollOptions{
				Extent:          20,
				Color:           iui.CardBg,
				Gap:             6,
				PaddingY:        2,
				NoScrollButtons: true,
				Content: func() {
					for _, creator := range stats.TopCreators {
						iui.Chip(fmt.Sprintf("%s (%d)", creator.Name, creator.Count)).Style(s.Of(s.NoShrink(true)))
					}
				},
			})
		}
	})
}

// pulsarBreakdownOrder lists the domains of a stats breakdown in media-domain
// order, with any extra domain keys sorted after them.
func pulsarBreakdownOrder(breakdown map[string]int) []string {
	out := make([]string, 0, len(breakdown))
	seen := map[string]bool{}
	for _, domain := range network.PulsarMediaDomains {
		if _, ok := breakdown[domain]; ok {
			out = append(out, domain)
			seen[domain] = true
		}
	}
	var extra []string
	for key := range breakdown {
		if !seen[key] {
			extra = append(extra, key)
		}
	}
	sort.Strings(extra)
	return append(out, extra...)
}

func pulsarMetricTile(label, value string) ui.Element {
	tile := ui.Column().Style(s.Of(
		s.Grow(1), s.Basis(0), s.MinWidth(0), s.Padding(10, 12), s.Gap(2),
		s.Radius(iui.RadiusControl), s.Background(iui.Base100),
	))
	tile.Children(func() {
		ui.Text(value).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
		))
		ui.Text(label).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(11), s.TextColor(iui.Dim), s.SingleLine(true),
		))
	})
	return tile
}

func (a *App) pulsarHistorySection(st *pulsarManageState, c *ui.Context, src PulsarSource, ctx context.Context) {
	openManual := func() {
		st.scrubDomain.Set(network.PulsarDomainMusic)
		st.scrubTitle.Set("")
		st.scrubSub.Set("")
		st.scrubCap.Set("")
		st.scrubMinutes.Set("")
		st.scrubErr.Set("")
		st.scrubBusy.Set(false)
		st.scrubOpen.Set(true)
	}
	pulsarCard(func() {
		pulsarSectionHeader(iui.GlyphIcon(icons.MaterialHistory), locales.PulsarHistory(), func() {
			iui.PillButton(locales.PulsarManualScrobble(), iui.GlyphIcon(icons.MaterialAdd), iui.ButtonOptions{
				Size:    iui.SizeXSmall,
				OnClick: openManual,
			})
		})
		options := append([][2]string{{"", locales.PulsarAll()}}, pulsarDomainOptions()...)
		pulsarScrollChipGroup(st.historyDomain, options)
		ui.Dynamic(func() {
			if msg := st.historyErr.Get(); msg != "" && len(st.history.Get()) == 0 {
				pulsarErrorText(msg)
				ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.Start))).Children(func() {
					iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
						Size: iui.SizeXSmall,
						OnClick: func() {
							a.pulsarManageLoadHistory(st, c, src, ctx, false)
						},
					})
				})
				return
			}
			if st.historyBusy.Get() && len(st.history.Get()) == 0 {
				iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonRows, Rows: 3})
				return
			}
			list := st.history.Get()
			if len(list) == 0 {
				pulsarHint(locales.PulsarHistoryEmpty())
				return
			}
			for _, sc := range list {
				a.pulsarHistoryRow(st, c, src, ctx, sc)
			}
			if msg := st.historyErr.Get(); msg != "" {
				pulsarErrorText(msg)
			}
		})
	})
}

func (a *App) pulsarHistoryRow(st *pulsarManageState, c *ui.Context, src PulsarSource, ctx context.Context, sc network.PulsarScrobble) {
	artwork := sc.ArtworkURL
	if artwork == "" && sc.CatalogItem != nil {
		artwork = sc.CatalogItem.ArtworkURL
	}
	row := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(8, 10), s.Gap(8), s.Radius(iui.RadiusControl), s.Background(iui.Base100),
	))
	row.Children(func() {
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10))).Children(func() {
			pulsarThumb(artwork, pulsarDomainIcon(sc.Domain), 40)
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
				var onClick func()
				if id := pulsarScrobbleCatalogID(sc); id != "" {
					onClick = func() {
						a.openPulsarWork(id)
					}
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
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2), s.NoShrink(true))).Children(func() {
				iui.IconButton(locales.PulsarAddFavorite(), iui.FilledGlyphIcon(icons.MaterialFavorite), iui.ButtonOptions{
					Kind: iui.KindQuiet,
					Size: iui.SizeXSmall,
					OnClick: func() {
						a.pulsarAddFavouriteFromScrobble(st, c, src, ctx, sc)
					},
				})
				iui.IconButton(locales.PulsarTrackWork(), iui.FilledGlyphIcon(icons.MaterialBookmarkAdded), iui.ButtonOptions{
					Kind: iui.KindQuiet,
					Size: iui.SizeXSmall,
					OnClick: func() {
						a.pulsarOpenTrackDialog(st,
							pulsarScrobbleCatalogID(sc), sc.Title, sc.Subtitle, artwork, sc.Domain)
					},
				})
				iui.IconButton(locales.Delete(), iui.GlyphIcon(icons.MaterialDelete), iui.ButtonOptions{
					Kind: iui.KindQuiet,
					Size: iui.SizeXSmall,
					OnClick: func() {
						a.pulsarAskConfirm(st, "delete-scrobble", "", "", sc.ID)
					},
				})
			})
		})
	})
}

// ── Small shared helpers ─────────────────────────────────────────────────

func pulsarFirstNonEmpty(values ...string) string {
	for _, v := range values {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// pulsarItemCatalogID returns the catalog record ID a shelf item points at,
// either directly or through its embedded catalog record.
func pulsarItemCatalogID(i network.PulsarCollectionItem) string {
	return pulsarFirstNonEmpty(i.CatalogID, pulsarCatalogID(i.CatalogItem))
}

func pulsarCatalogID(item *network.PulsarCatalogItem) string {
	if item == nil {
		return ""
	}
	return strings.TrimSpace(item.ID)
}

func pulsarOptionalIntText(v *int) string {
	if v == nil {
		return ""
	}
	return strconv.Itoa(*v)
}

// pulsarFieldLabel is the caption above chip pickers inside dialogs.
func pulsarFieldLabel(text string) ui.Element {
	return ui.Text(text).Style(s.Of(
		s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(iui.Dim),
	))
}

// pulsarDialogActions is the Cancel/Save footer every Pulsar form dialog uses.
func pulsarDialogActions(cancelLabel, saveLabel string, disabled bool, onCancel, onSave func()) ui.Element {
	row := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Justify(s.End), s.Align(s.Center), s.Gap(8),
	))
	row.Children(func() {
		iui.Button(cancelLabel, iui.ButtonOptions{
			Kind:    iui.KindQuiet,
			Size:    iui.SizeXSmall,
			OnClick: onCancel,
		})
		iui.ButtonPrimary(saveLabel, iui.ButtonOptions{
			Size:     iui.SizeXSmall,
			Disabled: disabled,
			OnClick:  onSave,
		})
	})
	return row
}

// ── Dialogs ──────────────────────────────────────────────────────────────

// pulsarOpenCollectionEditor opens the shelf editor; nil creates a new shelf,
// a collection edits it in place.
func (a *App) pulsarOpenCollectionEditor(st *pulsarManageState, coll *network.PulsarCollection) {
	st.colEditErr.Set("")
	st.colEditBusy.Set(false)
	if coll == nil {
		st.colEditID.Set("")
		st.colEditName.Set("")
		st.colEditDesc.Set("")
		st.colEditArtwork.Set("")
		st.colEditDomain.Set(network.PulsarDomainMusic)
		st.colEditKind.Set(network.PulsarKindPlaylist)
		st.colEditPublic.Set(true)
	} else {
		st.colEditID.Set(coll.ID)
		st.colEditName.Set(coll.Name)
		st.colEditDesc.Set(coll.Description)
		st.colEditArtwork.Set(coll.ArtworkURL)
		st.colEditDomain.Set(pulsarCollectionDomain(*coll))
		st.colEditKind.Set(coll.Kind)
		st.colEditPublic.Set(coll.IsPublic)
	}
	st.colEditOpen.Set(true)
}

func (a *App) pulsarCollectionEditorDialog(st *pulsarManageState, c *ui.Context, src PulsarSource, ctx context.Context) {
	submit := func() {
		if st.colEditBusy.Peek() {
			return
		}
		name := strings.TrimSpace(st.colEditName.Peek())
		if name == "" {
			st.colEditErr.Set(locales.PulsarNameRequired())
			return
		}
		st.colEditBusy.Set(true)
		st.colEditErr.Set("")
		editID := st.colEditID.Peek()
		desc := strings.TrimSpace(st.colEditDesc.Peek())
		artwork := strings.TrimSpace(st.colEditArtwork.Peek())
		public := st.colEditPublic.Peek()
		domain := st.colEditDomain.Peek()
		kind := st.colEditKind.Peek()
		go func() {
			var err error
			if editID == "" {
				_, err = src.CreatePulsarCollection(ctx, network.PulsarCollectionInput{
					Name: name, Domain: domain, Kind: kind, Description: desc,
					IsPublic: &public, ArtworkURL: artwork,
				})
			} else {
				_, err = src.UpdatePulsarCollection(ctx, editID, network.PulsarCollectionUpdate{
					Name: name, Description: &desc, IsPublic: &public, ArtworkURL: &artwork,
				})
			}
			c.Post(func() {
				st.colEditBusy.Set(false)
				if err != nil {
					st.colEditErr.Set(err.Error())
					return
				}
				st.colEditOpen.Set(false)
				if editID == "" {
					showSnackbar(c, locales.CollectionCreated())
				} else {
					showSnackbar(c, locales.CollectionUpdated())
				}
				a.pulsarManageLoadShelves(st, c, src, ctx)
				if st.detailOpen.Peek() && st.detailID.Peek() == editID {
					a.pulsarReloadCollectionDetail(st, c, src, ctx, editID)
				}
			})
		}()
	}

	iui.Dialog(st.colEditOpen, iui.DialogOptions{
		Title:      locales.PulsarCollection(),
		CloseLabel: locales.Close(),
		MaxWidth:   480,
		MaxHeight:  640,
	}, func() {
		ui.Dynamic(func() {
			editID := st.colEditID.Get()
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Padding(14, 16, 16, 16), s.Gap(12),
			)).Children(func() {
				heading := locales.PulsarCreateCollection()
				if editID != "" {
					heading = locales.PulsarEditCollection()
				}
				ui.Text(heading).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
				))
				nameFe := iui.TextField(st.colEditName, iui.FieldOptions{
					Label: locales.Name(), Size: iui.FieldMedium,
				})
				nameFe.Style(s.Of(s.Width(s.Fill)))
				if editID == "" {
					pulsarFieldLabel(locales.PulsarDomain())
					pulsarOptionChips(pulsarDomainOptions(), func(key string) bool {
						return st.colEditDomain.Get() == key
					}, func(key string) {
						previous := st.colEditDomain.Peek()
						previousDefault := pulsarDefaultCreateKind(previous)
						if st.colEditKind.Peek() == previousDefault || st.colEditKind.Peek() == "" {
							st.colEditKind.Set(pulsarDefaultCreateKind(key))
						}
						st.colEditDomain.Set(key)
					})
					pulsarFieldLabel(locales.PulsarCollectionKind())
					pulsarChipGroup(st.colEditKind, pulsarKindOptions())
				} else {
					ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(6), s.Align(s.Center))).Children(func() {
						iui.Chip(pulsarDomainLabel(st.colEditDomain.Get()))
						iui.Chip(pulsarKindLabel(st.colEditKind.Get()))
					})
				}
				descFe := iui.TextArea(st.colEditDesc, iui.FieldOptions{
					Label: locales.Description(), Size: iui.FieldMedium,
				})
				descFe.Style(s.Of(s.Width(s.Fill)))
				artFe := iui.TextField(st.colEditArtwork, iui.FieldOptions{
					Label: locales.PulsarCollectionArtworkUrl(), Size: iui.FieldMedium,
				})
				artFe.Style(s.Of(s.Width(s.Fill)))
				pulsarCheckRow(locales.PulsarCollectionPublic(), locales.PulsarCollectionPublicHint(), st.colEditPublic)
				if msg := st.colEditErr.Get(); msg != "" {
					pulsarErrorText(msg)
				}
				saveLabel := locales.Save()
				if st.colEditBusy.Get() {
					saveLabel = locales.Processing()
				}
				pulsarDialogActions(locales.Cancel(), saveLabel, st.colEditBusy.Get(), func() {
					st.colEditOpen.Set(false)
				}, submit)
			})
		})
	})
}

// pulsarDefaultCreateKind is the shelf kind the server would pick when a
// collection is created for domain without an explicit kind.
func pulsarDefaultCreateKind(domain string) string {
	if domain == network.PulsarDomainLiterature {
		return network.PulsarKindReading
	}
	return network.PulsarKindPlaylist
}

func (a *App) pulsarCollectionDetailDialog(st *pulsarManageState, c *ui.Context, src PulsarSource, ctx context.Context) {
	iui.Dialog(st.detailOpen, iui.DialogOptions{
		Title:      locales.PulsarCollection(),
		CloseLabel: locales.Close(),
		MaxWidth:   560,
		MaxHeight:  680,
	}, func() {
		ui.Dynamic(func() {
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Padding(14, 16, 16, 16), s.Gap(12),
			)).Children(func() {
				switch {
				case st.detailLoading.Get() && st.detail.Get() == nil:
					iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonRows, Rows: 3})
					return
				case st.detailErr.Get() != "":
					pulsarErrorText(st.detailErr.Get())
					id := st.detailID.Get()
					iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
						Size: iui.SizeXSmall,
						OnClick: func() {
							a.pulsarReloadCollectionDetail(st, c, src, ctx, id)
						},
					})
					return
				}
				coll := st.detail.Get()
				if coll == nil {
					pulsarHint(locales.PulsarCollectionsEmpty())
					return
				}
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(12))).Children(func() {
					pulsarThumb(coll.ArtworkURL, pulsarKindIcon(coll.Kind), 48)
					ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(3))).Children(func() {
						ui.Text(coll.Name).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(16), s.FontWeight(s.Bold),
							s.TextColor(iui.BaseContent), s.SingleLine(true),
						))
						ui.Text(fmt.Sprintf("%s · %s", pulsarDomainLabel(pulsarCollectionDomain(*coll)), pulsarKindLabel(coll.Kind))).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
						))
						if desc := strings.TrimSpace(coll.Description); desc != "" {
							ui.Text(desc).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(12.5), s.LineHeight(1.45), s.TextColor(iui.Dim),
							))
						}
					})
				})
				pulsarToggleRow(locales.PulsarCollectionPublic(), locales.PulsarCollectionPublicHint(), func() bool {
					cur := st.detail.Get()
					return cur != nil && cur.IsPublic
				}, func() {
					cur := st.detail.Peek()
					if cur == nil {
						return
					}
					next := !cur.IsPublic
					collID := cur.ID
					name := cur.Name
					go func() {
						updated, err := src.UpdatePulsarCollection(ctx, collID, network.PulsarCollectionUpdate{
							Name:     name,
							IsPublic: &next,
						})
						c.Post(func() {
							if err != nil {
								showSnackbar(c, err.Error())
								return
							}
							if st.detailID.Peek() == collID {
								updated.Items = cur.Items
								st.detail.Set(&updated)
							}
							a.pulsarManageLoadShelves(st, c, src, ctx)
						})
					}()
				})
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.Gap(8))).Children(func() {
					if coll.IsPublic {
						iui.Chip(locales.PulsarCollectionPublic())
					} else {
						iui.Chip(locales.PulsarCollectionPrivate())
					}
					iui.PillButton(locales.PulsarAddCollectionItem(), iui.GlyphIcon(icons.MaterialAdd), iui.ButtonOptions{
						Size: iui.SizeXSmall,
						OnClick: func() {
							a.pulsarOpenItemEditor(st, c, src, *coll, nil)
						},
					})
					iui.Button(locales.PulsarEditCollection(), iui.ButtonOptions{
						Size: iui.SizeXSmall,
						OnClick: func() {
							a.pulsarOpenCollectionEditor(st, coll)
						},
					})
					iui.ButtonDanger(locales.Delete(), iui.ButtonOptions{
						Size: iui.SizeXSmall,
						OnClick: func() {
							a.pulsarAskConfirm(st, "delete-collection", coll.ID, "", "")
						},
					})
				})
				if len(coll.Items) == 0 {
					pulsarHint(locales.PulsarCollectionEmpty())
					return
				}
				for _, item := range coll.Items {
					a.pulsarCollectionItemRow(st, c, src, coll, item)
				}
			})
		})
	})
}

func (a *App) pulsarCollectionItemRow(st *pulsarManageState, c *ui.Context, src PulsarSource, coll *network.PulsarCollection, item network.PulsarCollectionItem) {
	row := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(8, 10), s.Gap(6), s.Radius(iui.RadiusControl), s.Background(iui.Base100),
	))
	row.Children(func() {
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10))).Children(func() {
			pulsarThumb(item.DisplayArtwork(), pulsarDomainIcon(item.DisplayDomain()), 40)
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
				var onClick func()
				if id := pulsarItemCatalogID(item); id != "" {
					onClick = func() {
						a.openPulsarWork(id)
					}
				}
				pulsarLinkText(pulsarItemTitle(item), onClick)
				if subtitle := item.DisplaySubtitle(); subtitle != "" {
					ui.Text(subtitle).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
					))
				}
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(6), s.Align(s.Center))).Children(func() {
					if item.Status != "" {
						pulsarStatusChip(item.Status)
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
				if note := strings.TrimSpace(item.Note); note != "" {
					ui.Text(note).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.LineHeight(1.4),
					))
				}
			})
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2), s.NoShrink(true))).Children(func() {
				iui.IconButton(locales.Edit(), iui.GlyphIcon(icons.MaterialEdit), iui.ButtonOptions{
					Kind: iui.KindQuiet,
					Size: iui.SizeXSmall,
					OnClick: func() {
						item := item
						a.pulsarOpenItemEditor(st, c, src, *coll, &item)
					},
				})
				iui.IconButton(locales.PulsarRemoveItem(), iui.GlyphIcon(icons.MaterialDelete), iui.ButtonOptions{
					Kind: iui.KindQuiet,
					Size: iui.SizeXSmall,
					OnClick: func() {
						a.pulsarAskConfirm(st, "remove-item", coll.ID, item.ID, "")
					},
				})
			})
		})
	})
}

// pulsarOpenItemEditor opens the item dialog; item == nil adds a new item to
// coll, otherwise it edits the tracked item's status, rating, progress, note.
func (a *App) pulsarOpenItemEditor(st *pulsarManageState, c *ui.Context, src PulsarSource, coll network.PulsarCollection, item *network.PulsarCollectionItem) {
	st.itemCollection.Set(coll.ID)
	st.itemDomain.Set(pulsarCollectionDomain(coll))
	st.itemQuery.Set("")
	st.itemResults.Set(nil)
	st.itemSearched.Set(false)
	st.itemSearchErr.Set("")
	st.itemSearching.Set(false)
	st.itemErr.Set("")
	st.itemBusy.Set(false)
	if item == nil {
		st.itemTargetID.Set("")
		st.itemTitle.Set("")
		st.itemSubtitle.Set("")
		st.itemArtwork.Set("")
		st.itemCatalogID.Set("")
		st.itemStatus.Set("")
		st.itemRating.Set("")
		st.itemProgress.Set("")
		st.itemVolume.Set("")
		st.itemNote.Set("")
	} else {
		st.itemTargetID.Set(item.ID)
		st.itemTitle.Set(pulsarItemTitle(*item))
		st.itemSubtitle.Set(item.DisplaySubtitle())
		st.itemArtwork.Set(item.DisplayArtwork())
		st.itemCatalogID.Set(pulsarItemCatalogID(*item))
		st.itemStatus.Set(item.Status)
		st.itemRating.Set(pulsarOptionalIntText(item.Rating))
		st.itemProgress.Set(pulsarOptionalIntText(item.Progress))
		st.itemVolume.Set(pulsarOptionalIntText(item.VolumeProgress))
		st.itemNote.Set(item.Note)
	}
	st.itemOpen.Set(true)
}

func (a *App) pulsarItemEditorDialog(st *pulsarManageState, c *ui.Context, src PulsarSource, ctx context.Context) {
	search := func() {
		query := strings.TrimSpace(st.itemQuery.Peek())
		if query == "" || st.itemSearching.Peek() {
			return
		}
		st.itemSearching.Set(true)
		st.itemSearchErr.Set("")
		st.itemSearched.Set(false)
		st.itemResults.Set(nil)
		domain := st.itemDomain.Peek()
		go func() {
			items, _, err := src.SearchPulsarCatalog(ctx, network.PulsarCatalogQuery{
				Query: query, Domain: domain, Take: 10,
			})
			c.Post(func() {
				st.itemSearching.Set(false)
				if err != nil {
					st.itemSearchErr.Set(err.Error())
					return
				}
				st.itemResults.Set(items)
				st.itemSearched.Set(true)
			})
		}()
	}

	submit := func() {
		if st.itemBusy.Peek() {
			return
		}
		collectionID := st.itemCollection.Peek()
		targetID := st.itemTargetID.Peek()
		catalogID := strings.TrimSpace(st.itemCatalogID.Peek())
		title := strings.TrimSpace(st.itemTitle.Peek())
		if targetID == "" && catalogID == "" && title == "" {
			st.itemErr.Set(locales.PulsarTitleRequired())
			return
		}
		rating, err := pulsarParseOptionalInt(st.itemRating.Peek(), 0, 10)
		if err != nil {
			st.itemErr.Set(err.Error())
			return
		}
		progress, err := pulsarParseOptionalInt(st.itemProgress.Peek(), 0, 100000)
		if err != nil {
			st.itemErr.Set(err.Error())
			return
		}
		volume, err := pulsarParseOptionalInt(st.itemVolume.Peek(), 0, 100000)
		if err != nil {
			st.itemErr.Set(err.Error())
			return
		}
		status := strings.TrimSpace(st.itemStatus.Peek())
		note := strings.TrimSpace(st.itemNote.Peek())
		st.itemBusy.Set(true)
		st.itemErr.Set("")
		go func() {
			if targetID != "" {
				upd := network.PulsarCollectionItemUpdate{
					Note: &note, Rating: rating, Progress: progress, VolumeProgress: volume,
				}
				if status != "" {
					upd.Status = &status
				}
				_, err := src.UpdatePulsarCollectionItem(ctx, collectionID, targetID, upd)
				c.Post(func() {
					st.itemBusy.Set(false)
					if err != nil {
						st.itemErr.Set(err.Error())
						return
					}
					st.itemOpen.Set(false)
					showSnackbar(c, locales.PulsarItemSaved())
					a.pulsarAfterItemChange(st, c, src, ctx)
				})
				return
			}
			in := network.PulsarCollectionItemInput{
				CatalogID:  catalogID,
				Title:      title,
				Subtitle:   strings.TrimSpace(st.itemSubtitle.Peek()),
				ArtworkURL: strings.TrimSpace(st.itemArtwork.Peek()),
				Status:     status,
				Note:       note,
			}
			if catalogID != "" {
				in.Title = ""
				in.Subtitle = ""
				in.ArtworkURL = ""
			}
			if rating != nil && *rating > 0 {
				in.Rating = rating
			}
			if progress != nil {
				in.Progress = progress
			}
			if volume != nil {
				in.VolumeProgress = volume
			}
			_, err := src.AddPulsarCollectionItem(ctx, collectionID, in)
			c.Post(func() {
				st.itemBusy.Set(false)
				if err != nil {
					st.itemErr.Set(err.Error())
					return
				}
				st.itemOpen.Set(false)
				showSnackbar(c, locales.PulsarItemAdded())
				a.pulsarAfterItemChange(st, c, src, ctx)
			})
		}()
	}

	iui.Dialog(st.itemOpen, iui.DialogOptions{
		Title:      locales.PulsarCollectionItem(),
		CloseLabel: locales.Close(),
		MaxWidth:   520,
		MaxHeight:  680,
	}, func() {
		ui.Dynamic(func() {
			targetID := st.itemTargetID.Get()
			catalogID := st.itemCatalogID.Get()
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Padding(14, 16, 16, 16), s.Gap(12),
			)).Children(func() {
				heading := locales.PulsarAddCollectionItem()
				if targetID != "" {
					heading = locales.Edit()
				}
				ui.Text(heading).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
				))
				if targetID != "" {
					ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10))).Children(func() {
						pulsarThumb(st.itemArtwork.Get(), pulsarDomainIcon(st.itemDomain.Get()), 40)
						ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
							ui.Text(st.itemTitle.Get()).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
								s.TextColor(iui.BaseContent), s.SingleLine(true),
							))
							if subtitle := st.itemSubtitle.Get(); subtitle != "" {
								ui.Text(subtitle).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
								))
							}
						})
						if catalogID != "" {
							iui.PillButton(locales.PulsarOpenWork(), iui.GlyphIcon(icons.MaterialOpenInNew), iui.ButtonOptions{
								Size: iui.SizeXSmall,
								OnClick: func() {
									st.itemOpen.Set(false)
									a.openPulsarWork(catalogID)
								},
							})
						}
					})
				} else if catalogID != "" {
					ui.Column().Style(s.Of(
						s.Width(s.Fill), s.Padding(10, 12), s.Gap(4), s.Radius(iui.RadiusControl), s.Background(iui.Base100),
					)).Children(func() {
						ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8))).Children(func() {
							ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
								ui.Text(st.itemTitle.Get()).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
									s.TextColor(iui.BaseContent), s.SingleLine(true),
								))
								if subtitle := st.itemSubtitle.Get(); subtitle != "" {
									ui.Text(subtitle).Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
									))
								}
							})
							iui.PillButton(locales.ClearSearch(), iui.GlyphIcon(icons.MaterialClose), iui.ButtonOptions{
								Size: iui.SizeXSmall,
								OnClick: func() {
									st.itemCatalogID.Set("")
									st.itemTitle.Set("")
									st.itemSubtitle.Set("")
									st.itemArtwork.Set("")
									st.itemSearched.Set(false)
								},
							})
						})
					})
				} else {
					ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8))).Children(func() {
						queryFe := iui.TextField(st.itemQuery, iui.FieldOptions{
							Label: locales.PulsarSearchMetadata(), Placeholder: locales.PulsarSearchHint(), Size: iui.FieldSmall,
						})
						queryFe.Style(s.Of(s.Grow(1), s.MinWidth(0)))
						iui.PillButton(locales.PulsarSearch(), iui.GlyphIcon(icons.MaterialSearch), iui.ButtonOptions{
							Size:    iui.SizeXSmall,
							OnClick: search,
						})
					})
					if msg := st.itemSearchErr.Get(); msg != "" {
						pulsarErrorText(msg)
					}
					if st.itemSearching.Get() {
						iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonRows, Rows: 1})
					} else if results := st.itemResults.Get(); len(results) > 0 {
						for _, result := range results {
							result := result
							btn := ui.ButtonBase().Label(result.Title).Style(s.Of(
								s.Width(s.Fill), s.Padding(8, 10), s.Radius(iui.RadiusControl),
								s.Background(iui.Base100), s.Hover(s.Background(iui.CardBgHover)), cardMotion,
							))
							btn.OnClick(func() {
								st.itemCatalogID.Set(result.ID)
								st.itemTitle.Set(result.Title)
								st.itemSubtitle.Set(result.Subtitle)
								st.itemArtwork.Set(result.ArtworkURL)
								st.itemResults.Set(nil)
								st.itemSearched.Set(false)
								st.itemQuery.Set("")
							})
							btn.Children(func() {
								ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
									ui.Text(result.Title).Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
										s.TextColor(iui.BaseContent), s.SingleLine(true),
									))
									ui.Text(fmt.Sprintf("%s · %s", pulsarDomainLabel(result.Domain), pulsarFirstNonEmpty(result.Subtitle, result.Provider))).Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim), s.SingleLine(true),
									))
								})
							})
						}
					} else if st.itemSearched.Get() {
						pulsarHint(locales.PulsarNoResults())
					}
					ui.Text(locales.PulsarOrEnterManually()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Faint), s.MarginTop(2),
					))
					titleFe := iui.TextField(st.itemTitle, iui.FieldOptions{
						Label: locales.PulsarWorkTitle(), Size: iui.FieldMedium,
					})
					titleFe.Style(s.Of(s.Width(s.Fill)))
					subFe := iui.TextField(st.itemSubtitle, iui.FieldOptions{
						Label: locales.PulsarWorkSubtitle(), Size: iui.FieldMedium,
					})
					subFe.Style(s.Of(s.Width(s.Fill)))
				}
				pulsarFieldLabel(locales.PulsarStatus())
				pulsarChipGroup(st.itemStatus, pulsarStatusOptions())
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8))).Children(func() {
					ratingFe := iui.TextField(st.itemRating, iui.FieldOptions{
						Label: locales.PulsarRating(), Placeholder: "1-10", Size: iui.FieldSmall,
					})
					ratingFe.Style(s.Of(s.Grow(1), s.MinWidth(0)))
					chapterFe := iui.TextField(st.itemProgress, iui.FieldOptions{
						Label: locales.PulsarProgressChapters(), Size: iui.FieldSmall,
					})
					chapterFe.Style(s.Of(s.Grow(1), s.MinWidth(0)))
					volumeFe := iui.TextField(st.itemVolume, iui.FieldOptions{
						Label: locales.PulsarProgressVolumes(), Size: iui.FieldSmall,
					})
					volumeFe.Style(s.Of(s.Grow(1), s.MinWidth(0)))
				})
				noteFe := iui.TextArea(st.itemNote, iui.FieldOptions{
					Label: locales.PulsarNote(), Size: iui.FieldMedium,
				})
				noteFe.Style(s.Of(s.Width(s.Fill)))
				if msg := st.itemErr.Get(); msg != "" {
					pulsarErrorText(msg)
				}
				saveLabel := locales.Save()
				if st.itemBusy.Get() {
					saveLabel = locales.Processing()
				}
				pulsarDialogActions(locales.Cancel(), saveLabel, st.itemBusy.Get(), func() {
					st.itemOpen.Set(false)
				}, submit)
			})
		})
	})
}

// pulsarAfterItemChange refreshes the open collection detail and the shelf
// list after an item add/update/remove.
func (a *App) pulsarAfterItemChange(st *pulsarManageState, c *ui.Context, src PulsarSource, ctx context.Context) {
	a.pulsarManageLoadShelves(st, c, src, ctx)
	if st.detailOpen.Peek() {
		if id := st.detailID.Peek(); id != "" {
			a.pulsarReloadCollectionDetail(st, c, src, ctx, id)
		}
	}
}

func (a *App) pulsarFavouriteDialog(st *pulsarManageState, c *ui.Context, src PulsarSource, ctx context.Context) {
	submit := func() {
		if st.favBusy.Peek() {
			return
		}
		title := strings.TrimSpace(st.favFormTitle.Peek())
		catalogID := strings.TrimSpace(st.favFormCatalog.Peek())
		if title == "" && catalogID == "" {
			st.favFormErr.Set(locales.PulsarTitleRequired())
			return
		}
		in := network.PulsarFavouriteInput{
			Domain:     st.favFormDomain.Peek(),
			Kind:       st.favFormKind.Peek(),
			CatalogID:  catalogID,
			Title:      title,
			Subtitle:   strings.TrimSpace(st.favFormSub.Peek()),
			ArtworkURL: strings.TrimSpace(st.favFormArt.Peek()),
		}
		st.favBusy.Set(true)
		st.favFormErr.Set("")
		go func() {
			_, err := src.SetPulsarFavourite(ctx, in)
			c.Post(func() {
				st.favBusy.Set(false)
				if err != nil {
					st.favFormErr.Set(err.Error())
					return
				}
				st.favOpen.Set(false)
				showSnackbar(c, locales.PulsarAddedToFavorites())
				if st.favDomain.Peek() == in.Domain {
					a.pulsarManageLoadFavourites(st, c, src, ctx, in.Domain)
				} else {
					st.favDomain.Set(in.Domain)
				}
			})
		}()
	}

	iui.Dialog(st.favOpen, iui.DialogOptions{
		Title:      locales.PulsarAddFavorite(),
		CloseLabel: locales.Close(),
		MaxWidth:   480,
		MaxHeight:  640,
	}, func() {
		ui.Dynamic(func() {
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Padding(14, 16, 16, 16), s.Gap(12),
			)).Children(func() {
				pulsarFieldLabel(locales.PulsarDomain())
				pulsarChipGroup(st.favFormDomain, pulsarDomainOptions())
				pulsarFieldLabel(locales.PulsarCollectionKind())
				pulsarChipGroup(st.favFormKind, [][2]string{
					{network.PulsarFavouriteTrack, locales.PulsarFavKindTrack()},
					{network.PulsarFavouriteAlbum, locales.PulsarFavKindAlbum()},
					{network.PulsarFavouritePlaylist, locales.PulsarFavKindPlaylist()},
				})
				titleFe := iui.TextField(st.favFormTitle, iui.FieldOptions{
					Label: locales.PulsarWorkTitle(), Size: iui.FieldMedium,
				})
				titleFe.Style(s.Of(s.Width(s.Fill)))
				subFe := iui.TextField(st.favFormSub, iui.FieldOptions{
					Label: locales.PulsarWorkSubtitle(), Size: iui.FieldMedium,
				})
				subFe.Style(s.Of(s.Width(s.Fill)))
				artFe := iui.TextField(st.favFormArt, iui.FieldOptions{
					Label: locales.PulsarCollectionArtworkUrl(), Size: iui.FieldMedium,
				})
				artFe.Style(s.Of(s.Width(s.Fill)))
				catalogFe := iui.TextField(st.favFormCatalog, iui.FieldOptions{
					Label: locales.PulsarCatalogID(), Size: iui.FieldMedium,
				})
				catalogFe.Style(s.Of(s.Width(s.Fill)))
				if msg := st.favFormErr.Get(); msg != "" {
					pulsarErrorText(msg)
				}
				saveLabel := locales.Save()
				if st.favBusy.Get() {
					saveLabel = locales.Processing()
				}
				pulsarDialogActions(locales.Cancel(), saveLabel, st.favBusy.Get(), func() {
					st.favOpen.Set(false)
				}, submit)
			})
		})
	})
}

func (a *App) pulsarScrobbleDialog(st *pulsarManageState, c *ui.Context, src PulsarSource, ctx context.Context) {
	submit := func() {
		if st.scrubBusy.Peek() {
			return
		}
		title := strings.TrimSpace(st.scrubTitle.Peek())
		if title == "" {
			st.scrubErr.Set(locales.PulsarTitleRequired())
			return
		}
		minutes, err := pulsarParseOptionalInt(st.scrubMinutes.Peek(), 0, 1440)
		if err != nil {
			st.scrubErr.Set(err.Error())
			return
		}
		seconds := 0
		if minutes != nil {
			seconds = *minutes * 60
		}
		in := network.PulsarScrobbleInput{
			Domain:          st.scrubDomain.Peek(),
			Title:           title,
			Subtitle:        strings.TrimSpace(st.scrubSub.Peek()),
			Caption:         strings.TrimSpace(st.scrubCap.Peek()),
			ListenedSeconds: seconds,
			DurationSeconds: seconds,
		}
		st.scrubBusy.Set(true)
		st.scrubErr.Set("")
		go func() {
			err := src.SubmitPulsarScrobble(ctx, in)
			c.Post(func() {
				st.scrubBusy.Set(false)
				if err != nil {
					st.scrubErr.Set(err.Error())
					return
				}
				st.scrubOpen.Set(false)
				showSnackbar(c, locales.PulsarScrobbleLogged())
				a.pulsarManageLoadActivity(st, c, src, ctx)
			})
		}()
	}

	iui.Dialog(st.scrubOpen, iui.DialogOptions{
		Title:      locales.PulsarManualScrobble(),
		CloseLabel: locales.Close(),
		MaxWidth:   480,
		MaxHeight:  620,
	}, func() {
		ui.Dynamic(func() {
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Padding(14, 16, 16, 16), s.Gap(12),
			)).Children(func() {
				pulsarFieldLabel(locales.PulsarDomain())
				pulsarChipGroup(st.scrubDomain, pulsarDomainOptions())
				titleFe := iui.TextField(st.scrubTitle, iui.FieldOptions{
					Label: locales.PulsarWorkTitle(), Size: iui.FieldMedium,
				})
				titleFe.Style(s.Of(s.Width(s.Fill)))
				subFe := iui.TextField(st.scrubSub, iui.FieldOptions{
					Label: locales.PulsarWorkSubtitle(), Size: iui.FieldMedium,
				})
				subFe.Style(s.Of(s.Width(s.Fill)))
				capFe := iui.TextField(st.scrubCap, iui.FieldOptions{
					Label: locales.PulsarWorkCaption(), Size: iui.FieldMedium,
				})
				capFe.Style(s.Of(s.Width(s.Fill)))
				minFe := iui.TextField(st.scrubMinutes, iui.FieldOptions{
					Label: locales.PulsarDurationMinutes(), Size: iui.FieldMedium,
				})
				minFe.Style(s.Of(s.Width(s.Fill)))
				if msg := st.scrubErr.Get(); msg != "" {
					pulsarErrorText(msg)
				}
				saveLabel := locales.Save()
				if st.scrubBusy.Get() {
					saveLabel = locales.Processing()
				}
				pulsarDialogActions(locales.Cancel(), saveLabel, st.scrubBusy.Get(), func() {
					st.scrubOpen.Set(false)
				}, submit)
			})
		})
	})
}

// pulsarOpenTrackDialog opens the add-work-status dialog prefilled from a
// catalog record or a history row.
func (a *App) pulsarOpenTrackDialog(st *pulsarManageState, catalogID, title, subtitle, artwork, domain string) {
	if strings.TrimSpace(domain) == "" {
		domain = network.PulsarDomainMusic
	}
	st.trackCatalogID.Set(strings.TrimSpace(catalogID))
	st.trackTitle.Set(strings.TrimSpace(title))
	st.trackSubtitle.Set(strings.TrimSpace(subtitle))
	st.trackArtwork.Set(strings.TrimSpace(artwork))
	st.trackDomain.Set(domain)
	st.trackCollection.Set("")
	st.trackStatus.Set("")
	st.trackRating.Set("")
	st.trackProgress.Set("")
	st.trackVolume.Set("")
	st.trackNote.Set("")
	st.trackErr.Set("")
	st.trackBusy.Set(false)
	st.trackOpen.Set(true)
}

func (a *App) pulsarTrackDialog(st *pulsarManageState, c *ui.Context, src PulsarSource, ctx context.Context) {
	submit := func() {
		if st.trackBusy.Peek() {
			return
		}
		catalogID := strings.TrimSpace(st.trackCatalogID.Peek())
		title := strings.TrimSpace(st.trackTitle.Peek())
		if catalogID == "" && title == "" {
			st.trackErr.Set(locales.PulsarTitleRequired())
			return
		}
		rating, err := pulsarParseOptionalInt(st.trackRating.Peek(), 0, 10)
		if err != nil {
			st.trackErr.Set(err.Error())
			return
		}
		progress, err := pulsarParseOptionalInt(st.trackProgress.Peek(), 0, 100000)
		if err != nil {
			st.trackErr.Set(err.Error())
			return
		}
		volume, err := pulsarParseOptionalInt(st.trackVolume.Peek(), 0, 100000)
		if err != nil {
			st.trackErr.Set(err.Error())
			return
		}
		domain := st.trackDomain.Peek()
		collectionID := st.trackCollection.Peek()
		collections := st.collections.Peek()
		in := network.PulsarCollectionItemInput{
			CatalogID:  catalogID,
			Title:      title,
			Subtitle:   strings.TrimSpace(st.trackSubtitle.Peek()),
			ArtworkURL: strings.TrimSpace(st.trackArtwork.Peek()),
			Status:     strings.TrimSpace(st.trackStatus.Peek()),
			Note:       strings.TrimSpace(st.trackNote.Peek()),
		}
		if catalogID != "" {
			in.Title = ""
			in.Subtitle = ""
			in.ArtworkURL = ""
		}
		if rating != nil && *rating > 0 {
			in.Rating = rating
		}
		if progress != nil {
			in.Progress = progress
		}
		if volume != nil {
			in.VolumeProgress = volume
		}
		st.trackBusy.Set(true)
		st.trackErr.Set("")
		go func() {
			target := collectionID
			if target == "" {
				id, err := pulsarEnsureTrackCollection(ctx, src, collections, domain)
				if err != nil {
					c.Post(func() {
						st.trackBusy.Set(false)
						st.trackErr.Set(err.Error())
					})
					return
				}
				target = id
			}
			_, err := src.AddPulsarCollectionItem(ctx, target, in)
			c.Post(func() {
				st.trackBusy.Set(false)
				if err != nil {
					st.trackErr.Set(err.Error())
					return
				}
				st.trackOpen.Set(false)
				showSnackbar(c, locales.PulsarWorkTracked())
				a.pulsarAfterItemChange(st, c, src, ctx)
			})
		}()
	}

	iui.Dialog(st.trackOpen, iui.DialogOptions{
		Title:      locales.PulsarTrackWork(),
		CloseLabel: locales.Close(),
		MaxWidth:   520,
		MaxHeight:  680,
	}, func() {
		ui.Dynamic(func() {
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Padding(14, 16, 16, 16), s.Gap(12),
			)).Children(func() {
				pulsarFieldLabel(locales.PulsarDomain())
				pulsarChipGroup(st.trackDomain, pulsarDomainOptions())
				pulsarFieldLabel(locales.PulsarCollection())
				options := [][2]string{{"", locales.PulsarAutoCreateWatchlist()}}
				for _, coll := range st.collections.Get() {
					options = append(options, [2]string{coll.ID, coll.Name})
				}
				pulsarChipGroup(st.trackCollection, options)
				titleFe := iui.TextField(st.trackTitle, iui.FieldOptions{
					Label: locales.PulsarWorkTitle(), Size: iui.FieldMedium,
				})
				titleFe.Style(s.Of(s.Width(s.Fill)))
				subFe := iui.TextField(st.trackSubtitle, iui.FieldOptions{
					Label: locales.PulsarWorkSubtitle(), Size: iui.FieldMedium,
				})
				subFe.Style(s.Of(s.Width(s.Fill)))
				pulsarFieldLabel(locales.PulsarStatus())
				pulsarChipGroup(st.trackStatus, pulsarStatusOptions())
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8))).Children(func() {
					ratingFe := iui.TextField(st.trackRating, iui.FieldOptions{
						Label: locales.PulsarRating(), Placeholder: "1-10", Size: iui.FieldSmall,
					})
					ratingFe.Style(s.Of(s.Grow(1), s.MinWidth(0)))
					chapterFe := iui.TextField(st.trackProgress, iui.FieldOptions{
						Label: locales.PulsarProgressChapters(), Size: iui.FieldSmall,
					})
					chapterFe.Style(s.Of(s.Grow(1), s.MinWidth(0)))
					volumeFe := iui.TextField(st.trackVolume, iui.FieldOptions{
						Label: locales.PulsarProgressVolumes(), Size: iui.FieldSmall,
					})
					volumeFe.Style(s.Of(s.Grow(1), s.MinWidth(0)))
				})
				noteFe := iui.TextArea(st.trackNote, iui.FieldOptions{
					Label: locales.PulsarNote(), Size: iui.FieldMedium,
				})
				noteFe.Style(s.Of(s.Width(s.Fill)))
				if msg := st.trackErr.Get(); msg != "" {
					pulsarErrorText(msg)
				}
				saveLabel := locales.Save()
				if st.trackBusy.Get() {
					saveLabel = locales.Processing()
				}
				pulsarDialogActions(locales.Cancel(), saveLabel, st.trackBusy.Get(), func() {
					st.trackOpen.Set(false)
				}, submit)
			})
		})
	})
}

// pulsarAskConfirm opens the shared confirmation dialog. action is
// "delete-collection", "remove-item", or "delete-scrobble".
func (a *App) pulsarAskConfirm(st *pulsarManageState, action, collectionID, itemID, scrobbleID string) {
	st.confirmAction.Set(action)
	st.confirmCollection.Set(collectionID)
	st.confirmItem.Set(itemID)
	st.confirmScrobble.Set(scrobbleID)
	st.confirmOpen.Set(true)
}

func (a *App) pulsarConfirmDialog(st *pulsarManageState, c *ui.Context, src PulsarSource, ctx context.Context) {
	ui.Dynamic(func() {
		action := st.confirmAction.Get()
		title := locales.Delete()
		body := ""
		actionLabel := locales.Delete()
		switch action {
		case "delete-collection":
			title = locales.PulsarDeleteCollection()
			body = locales.PulsarDeleteCollectionConfirm()
		case "remove-item":
			title = locales.PulsarRemoveItem()
			body = locales.PulsarRemoveItemConfirm()
		case "delete-scrobble":
			title = locales.PulsarScrobbleDelete()
			body = locales.PulsarScrobbleDeleteConfirm()
		}
		iui.ConfirmAction(st.confirmOpen, iui.ConfirmOptions{
			Title:       title,
			Body:        body,
			Action:      actionLabel,
			CancelLabel: locales.Cancel(),
			Tone:        iui.ToneDanger,
			OnConfirm: func() {
				st.confirmOpen.Set(false)
				collectionID := st.confirmCollection.Peek()
				itemID := st.confirmItem.Peek()
				scrobbleID := st.confirmScrobble.Peek()
				switch action {
				case "delete-collection":
					go func() {
						err := src.DeletePulsarCollection(ctx, collectionID)
						c.Post(func() {
							if err != nil {
								showSnackbar(c, err.Error())
								return
							}
							showSnackbar(c, locales.CollectionDeleted())
							if st.detailID.Peek() == collectionID {
								st.detailOpen.Set(false)
								st.detail.Set(nil)
							}
							a.pulsarManageLoadShelves(st, c, src, ctx)
						})
					}()
				case "remove-item":
					go func() {
						err := src.RemovePulsarCollectionItem(ctx, collectionID, itemID)
						c.Post(func() {
							if err != nil {
								showSnackbar(c, err.Error())
								return
							}
							showSnackbar(c, locales.PulsarItemRemoved())
							a.pulsarAfterItemChange(st, c, src, ctx)
						})
					}()
				case "delete-scrobble":
					go func() {
						err := src.DeletePulsarScrobble(ctx, scrobbleID)
						c.Post(func() {
							if err != nil {
								showSnackbar(c, err.Error())
								return
							}
							showSnackbar(c, locales.PulsarScrobbleDeleted())
							a.pulsarManageLoadHistory(st, c, src, ctx, false)
						})
					}()
				}
			},
			OnCancel: func() {
				st.confirmOpen.Set(false)
			},
		})
	})
}

func pulsarScrobbleCatalogID(sc network.PulsarScrobble) string {
	id := strings.TrimSpace(sc.CatalogID)
	if id == "" {
		id = pulsarCatalogID(sc.CatalogItem)
	}
	return id
}

// pulsarLinkText renders a title that opens a work when onClick is set, and
// plain text otherwise.
func pulsarLinkText(label string, onClick func()) ui.Element {
	textStyle := s.Of(
		s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
		s.TextColor(iui.BaseContent), s.SingleLine(true),
	)
	if onClick == nil {
		return ui.Text(label).Style(textStyle)
	}
	btn := ui.ButtonBase().Label(label).Style(s.Of(
		s.Align(s.Start), s.Padding(0), s.Background(s.Transparent),
		s.Hover(s.TextColor(iui.Primary)), cardMotion,
	))
	btn.OnClick(onClick)
	btn.Children(func() {
		ui.Text(label).Style(textStyle)
	})
	return btn
}

// ── Work detail page ─────────────────────────────────────────────────────

// pulsarWorkDetailPage renders Solian's WorkDetailScreen: the catalog work's
// hero, quick track status + progress editor, the account's review editor,
// rating stats with a 1-10 histogram, friends' reviews, and all site-wide
// reviews. Public visitors can read the work, stats, and reviews; mutations
// require authentication. routes.go wires "/account/me/pulsar/works/{id}" to
// this method through accountSectionPage.
func (a *App) pulsarWorkDetailPage(id string, wide func() bool) {
	c := ui.Current()
	id = strings.TrimSpace(id)
	src, hasSource := a.session.Source.(PulsarSource)
	canRead := hasSource
	canMutate := hasSource && a.pulsarAuthed()
	st := newPulsarWorkState()

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	if canRead {
		a.pulsarWorkLoad(st, c, src, ctx, id, canMutate)
	}

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill),
	))
	page.Children(func() {
		ui.Dynamic(func() {
			title := locales.WorkDetailTitle()
			if w := st.work.Get(); w != nil && strings.TrimSpace(w.Title) != "" {
				title = strings.TrimSpace(w.Title)
			}
			a.subPageHeader(title, iui.GlyphIcon(icons.MaterialAutoStories), func() {
				headerIcon(locales.Refresh(), iui.GlyphIcon(icons.MaterialRefresh), func() {
					if canRead {
						a.pulsarWorkLoad(st, c, src, ctx, id, canMutate)
					}
				})
			})
		})
		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			feedColumn(func() {
				if !canRead {
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialLock),
						Title: locales.SignIn(),
						Body:  locales.PulsarSignInHint(),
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
					ui.Column().Style(s.Of(
						s.Width(s.Fill), s.Padding(4, 0, 32, 24), s.Gap(12),
					)).Children(func() {
						ui.Dynamic(func() {
							if st.loading.Get() && st.work.Get() == nil {
								iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 2})
								return
							}
							if msg := st.errMsg.Get(); msg != "" && st.work.Get() == nil {
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialWarning),
									Title: locales.FailedLoad(),
									Body:  msg,
									Action: func() {
										iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
											Size: iui.SizeXSmall,
											OnClick: func() {
												a.pulsarWorkLoad(st, c, src, ctx, id, canMutate)
											},
										})
									},
								})
								return
							}
							work := st.work.Get()
							if work == nil {
								return
							}
							a.pulsarWorkHeroCard(st, c, src, ctx, id, work, canMutate)
							if canMutate {
								a.pulsarWorkTrackCard(st, c, src, ctx, id)
							}
							a.pulsarWorkStatsCard(st)
							a.pulsarWorkFriendReviewsCard(st, c, ctx)
							a.pulsarWorkReviewsCard(st, c, ctx)
						})
					})
				})
				sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
			})
		})

		if canMutate {
			a.pulsarWorkTrackDialog(st, c, src, ctx, id)
			ui.Dynamic(func() {
				iui.ConfirmAction(st.confirmReviewOpen, iui.ConfirmOptions{
					Title:       locales.WorkDetailDeleteReview(),
					Action:      locales.WorkDetailDeleteReview(),
					CancelLabel: locales.Cancel(),
					Tone:        iui.ToneDanger,
					OnConfirm: func() {
						st.confirmReviewOpen.Set(false)
						a.pulsarWorkDeleteReview(st, c, src, ctx, id)
					},
					OnCancel: func() {
						st.confirmReviewOpen.Set(false)
					},
				})
			})
		}
	})
}

func (a *App) pulsarWorkLoad(st *pulsarWorkState, c *ui.Context, src PulsarSource, ctx context.Context, id string, canMutate bool) {
	st.loading.Set(true)
	st.errMsg.Set("")
	go func() {
		fail := func(err error) {
			c.Post(func() {
				st.loading.Set(false)
				st.errMsg.Set(err.Error())
			})
		}
		work, err := src.GetPulsarCatalogItem(ctx, id)
		if err != nil {
			fail(err)
			return
		}
		stats, err := src.GetPulsarReviewStats(ctx, id)
		if err != nil {
			fail(err)
			return
		}
		reviews, _, err := src.ListPulsarReviews(ctx, network.PulsarReviewQuery{CatalogID: id, Take: 30})
		if err != nil {
			fail(err)
			return
		}
		var friendReviews []network.PulsarReview
		var mine *network.PulsarReview
		var collections []network.PulsarCollection
		favourited := false
		if canMutate {
			if fr, _, frErr := src.ListPulsarReviews(ctx, network.PulsarReviewQuery{CatalogID: id, FriendsOnly: true, Take: 30}); frErr == nil {
				friendReviews = fr
			}
			if m, mErr := src.GetPulsarMyReview(ctx, id); mErr == nil {
				mine = m
			}
			collections, _ = pulsarLoadCollections(ctx, src)
			domain := pulsarFirstNonEmpty(work.Domain, network.PulsarDomainCustom)
			if favs, favErr := src.ListPulsarFavourites(ctx, domain); favErr == nil {
				for _, fav := range favs {
					if pulsarItemCatalogID(fav) == id {
						favourited = true
						break
					}
				}
			}
		}
		c.Post(func() {
			st.loading.Set(false)
			st.errMsg.Set("")
			st.work.Set(&work)
			st.stats.Set(&stats)
			st.reviews.Set(reviews)
			st.friendReviews.Set(friendReviews)
			st.myReview.Set(mine)
			st.collections.Set(collections)
			st.favourited.Set(favourited)
			if mine != nil {
				st.rating.Set(pulsarOptionalIntText(mine.Rating))
				st.body.Set(mine.Body)
			}
		})
	}()
}

// pulsarWorkAccountSignal lazily fetches and caches a reviewer's public
// account record so review cards show avatars and display names without
// duplicate requests.
func (a *App) pulsarWorkAccountSignal(st *pulsarWorkState, c *ui.Context, ctx context.Context, accountID string) *ui.Signal[*network.PublicAccount] {
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return nil
	}
	if sig, ok := st.reviewAccounts[accountID]; ok {
		return sig
	}
	sig := ui.NewSignalFunc[*network.PublicAccount](nil, nil)
	st.reviewAccounts[accountID] = sig
	lookup, ok := a.session.Source.(AccountLookupSource)
	if !ok {
		return sig
	}
	go func() {
		acct, err := lookup.GetAccountByID(ctx, accountID)
		if err != nil {
			return
		}
		c.Post(func() {
			sig.Set(&acct)
		})
	}()
	return sig
}

// pulsarTrackedEntry finds the shelf item tracking catalogID across the
// account's shelves, or (nil, nil) when the work is untracked.
func pulsarTrackedEntry(catalogID string, collections []network.PulsarCollection) (*network.PulsarCollection, *network.PulsarCollectionItem) {
	for i := range collections {
		for j := range collections[i].Items {
			if pulsarItemCatalogID(collections[i].Items[j]) == catalogID {
				return &collections[i], &collections[i].Items[j]
			}
		}
	}
	return nil, nil
}

// pulsarWorkReloadTracking refreshes the account's shelves and the work's
// aggregate stats after a tracking change.
func (a *App) pulsarWorkReloadTracking(st *pulsarWorkState, c *ui.Context, src PulsarSource, ctx context.Context, id string) {
	go func() {
		cols, colErr := pulsarLoadCollections(ctx, src)
		stats, statErr := src.GetPulsarReviewStats(ctx, id)
		c.Post(func() {
			if colErr == nil {
				st.collections.Set(cols)
			}
			if statErr == nil {
				st.stats.Set(&stats)
			}
		})
	}()
}

// pulsarWorkMarkStatus sets one quick status on the work, creating or finding
// the domain's tracking shelf when the work is not tracked yet.
func (a *App) pulsarWorkMarkStatus(st *pulsarWorkState, c *ui.Context, src PulsarSource, ctx context.Context, id, status string) {
	if st.trackBusy.Peek() {
		return
	}
	work := st.work.Peek()
	collections := st.collections.Peek()
	_, tracked := pulsarTrackedEntry(id, collections)
	st.trackBusy.Set(true)
	st.trackErr.Set("")
	go func() {
		var err error
		if tracked != nil {
			_, err = src.UpdatePulsarCollectionItem(ctx, tracked.CollectionID, tracked.ID, network.PulsarCollectionItemUpdate{Status: &status})
		} else {
			domain := network.PulsarDomainCustom
			if work != nil && strings.TrimSpace(work.Domain) != "" {
				domain = work.Domain
			}
			collectionID, cerr := pulsarEnsureTrackCollection(ctx, src, collections, domain)
			if cerr != nil {
				err = cerr
			} else {
				_, err = src.AddPulsarCollectionItem(ctx, collectionID, network.PulsarCollectionItemInput{
					CatalogID: id, Status: status,
				})
			}
		}
		c.Post(func() {
			st.trackBusy.Set(false)
			if err != nil {
				st.trackErr.Set(err.Error())
				return
			}
			st.trackErr.Set("")
			a.pulsarWorkReloadTracking(st, c, src, ctx, id)
		})
	}()
}

func (a *App) pulsarWorkHeroCard(st *pulsarWorkState, c *ui.Context, src PulsarSource, ctx context.Context, id string, work *network.PulsarCatalogItem, canMutate bool) {
	coverW, coverH := float32(84), float32(120)
	if strings.EqualFold(strings.TrimSpace(work.Domain), network.PulsarDomainMusic) {
		coverW, coverH = 92, 92
	}
	pulsarCard(func() {
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(14))).Children(func() {
			cover := ui.Box().Style(s.Of(
				s.Width(coverW), s.Height(coverH), s.NoShrink(true), s.Radius(10),
				s.Overflow(s.Clip), s.Background(iui.Base300.Alpha(0.6)),
				s.Align(s.Center), s.Justify(s.Center),
			))
			cover.Children(func() {
				if url := strings.TrimSpace(work.ArtworkURL); url != "" {
					netimage.Image(url, netimage.Options{
						Placeholder: iui.Base300, Fit: ui.Cover, MaxSide: 320,
					}).Style(s.Of(s.Width(coverW), s.Height(coverH)))
					return
				}
				pulsarDomainIcon(work.Domain).Element(30).Style(s.Of(
					s.Width(30), s.Height(30), s.TextColor(iui.Faint),
				))
			})
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(4))).Children(func() {
				badge := ui.Box().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fit), s.Align(s.Center), s.Gap(4),
					s.Padding(2, 8), s.Radius(iui.RadiusCapsule), s.Background(iui.Base300.Alpha(0.65)),
				))
				badge.Children(func() {
					pulsarDomainIcon(work.Domain).Element(13).Style(s.Of(
						s.Width(13), s.Height(13), s.TextColor(iui.Dim),
					))
					ui.Text(pulsarDomainLabel(work.Domain)).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(iui.Dim),
					))
				})
				ui.Text(pulsarFirstNonEmpty(work.Title, locales.PulsarCollectionItem())).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(19), s.FontWeight(s.Bold),
					s.TextColor(iui.BaseContent), s.LineHeight(1.22),
				))
				sub := strings.TrimSpace(work.Subtitle)
				if sub != "" {
					ui.Text(sub).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.Dim), s.SingleLine(true),
					))
				}
				if caption := strings.TrimSpace(work.Caption); caption != "" && caption != sub {
					ui.Text(caption).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim), s.LineHeight(1.4),
					))
				}
				release := strings.TrimSpace(work.ReleaseDate)
				provider := strings.TrimSpace(work.Provider)
				if release != "" || work.DurationSeconds > 0 || provider != "" {
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Wrap(true), s.Gap(10), s.Align(s.Center), s.MarginTop(4),
					)).Children(func() {
						if release != "" {
							pulsarWorkMetaDatum(iui.GlyphIcon(icons.MaterialCalendarToday), locales.WorkDetailReleaseDate()+": "+release)
						}
						if work.DurationSeconds > 0 {
							pulsarWorkMetaDatum(iui.GlyphIcon(icons.MaterialSchedule), locales.WorkDetailDuration()+": "+pulsarFormatDuration(work.DurationSeconds))
						}
						if provider != "" {
							pulsarWorkMetaDatum(iui.GlyphIcon(icons.MaterialCloudSync), locales.WorkDetailSource()+": "+provider)
						}
					})
				}
			})
		})
		if desc := strings.TrimSpace(work.Description); desc != "" {
			ui.Text(desc).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13), s.LineHeight(1.5), s.TextColor(iui.Dim),
			))
		}
		if canMutate {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.Gap(8))).Children(func() {
				favLabel := locales.PulsarAddFavorite()
				if st.favourited.Get() {
					favLabel = locales.PulsarRemoveFavorite()
				}
				iui.PillButton(favLabel, iui.FilledGlyphIcon(icons.MaterialFavorite), iui.ButtonOptions{
					Size:     iui.SizeXSmall,
					Disabled: st.favBusy.Get(),
					OnClick: func() {
						a.pulsarWorkToggleFavourite(st, c, src, ctx, id)
					},
				})
				iui.PillButton(locales.PulsarTrackWork(), iui.FilledGlyphIcon(icons.MaterialBookmarkAdded), iui.ButtonOptions{
					Size: iui.SizeXSmall,
					OnClick: func() {
						a.pulsarWorkOpenTrackDialog(st, id)
					},
				})
			})
		}
	})
}

func pulsarWorkMetaDatum(icon iui.Icon, label string) ui.Element {
	row := ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4)))
	row.Children(func() {
		icon.Element(13).Style(s.Of(s.Width(13), s.Height(13), s.TextColor(iui.Faint), s.NoShrink(true)))
		ui.Text(label).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim), s.SingleLine(true),
		))
	})
	return row
}

// pulsarRatingBar renders Solian's compact 1-10 horizontal rating bar.
// Clicking the active rating clears it. Each tile keeps the accessible label
// "★ N" so keyboard/screen-reader users and tests identify scores unambiguously.
func pulsarRatingBar(rating *ui.Signal[string], disabled bool) ui.Element {
	row := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(4),
	))
	row.Children(func() {
		for n := 1; n <= 10; n++ {
			val := strconv.Itoa(n)
			active := rating.Get() == val
			bg := iui.Base100
			ink := iui.Dim
			border := s.Transparent
			weight := s.Medium
			if active {
				bg = iui.Warning.Alpha(0.20)
				ink = iui.Warning
				border = iui.Warning.Alpha(0.60)
				weight = s.Bold
			}
			btn := ui.ButtonBase().Label("★ " + val).Style(s.Of(
				s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(30),
				s.Align(s.Center), s.Justify(s.Center),
				s.Radius(8), s.Background(bg),
				s.BorderWidth(1), s.BorderColor(border),
				s.Hover(s.Background(iui.Warning.Alpha(0.14))), cardMotion,
			))
			if !disabled {
				btn.OnClick(func() {
					if rating.Peek() == val {
						rating.Set("")
					} else {
						rating.Set(val)
					}
				})
			}
			btn.Children(func() {
				ui.Text(val).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(weight), s.TextColor(ink),
				))
			})
		}
	})
	return row
}

func (a *App) pulsarWorkTrackCard(st *pulsarWorkState, c *ui.Context, src PulsarSource, ctx context.Context, id string) {
	_, tracked := pulsarTrackedEntry(id, st.collections.Get())
	activeStatus := ""
	if tracked != nil {
		activeStatus = tracked.Status
	}
	pulsarCard(func() {
		pulsarSectionHeader(iui.GlyphIcon(icons.MaterialChecklist), locales.PulsarWorkStatuses(), func() {
			iui.Button(locales.Edit(), iui.ButtonOptions{
				Size: iui.SizeXSmall,
				OnClick: func() {
					a.pulsarWorkOpenTrackDialog(st, id)
				},
			})
		})
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Wrap(true), s.Gap(6), s.Align(s.Center), s.Width(s.Fill),
		)).Children(func() {
			for _, status := range network.PulsarWorkStatuses {
				status := status
				selected := activeStatus == status
				ink := pulsarStatusInk(status)
				bg := iui.Base100
				fg := iui.Dim
				border := s.Transparent
				weight := s.Medium
				if selected {
					bg = ink.Alpha(0.16)
					fg = ink
					border = ink.Alpha(0.55)
					weight = s.Bold
				}
				btn := ui.ButtonBase().Label(pulsarStatusLabel(status)).Style(s.Of(
					s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5),
					s.Padding(6, 10), s.Radius(iui.RadiusCapsule),
					s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
					s.Hover(s.Background(ink.Alpha(0.12))), cardMotion,
				))
				if !st.trackBusy.Get() {
					btn.OnClick(func() {
						a.pulsarWorkMarkStatus(st, c, src, ctx, id, status)
					})
				}
				btn.Children(func() {
					pulsarStatusIcon(status).Element(14).Style(s.Of(
						s.Width(14), s.Height(14), s.TextColor(fg), s.NoShrink(true),
					))
					ui.Text(pulsarStatusLabel(status)).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(weight), s.TextColor(fg),
					))
				})
			}
		})
		if tracked != nil {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(6), s.Align(s.Center))).Children(func() {
				if tracked.Rating != nil && *tracked.Rating > 0 {
					iui.Chip("★ " + strconv.Itoa(*tracked.Rating))
				}
				if tracked.Progress != nil {
					iui.Chip(fmt.Sprintf("%s %d", locales.PulsarProgressChapters(), *tracked.Progress))
				}
				if tracked.VolumeProgress != nil {
					iui.Chip(fmt.Sprintf("%s %d", locales.PulsarProgressVolumes(), *tracked.VolumeProgress))
				}
			})
			if note := strings.TrimSpace(tracked.Note); note != "" {
				ui.Text(note).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.LineHeight(1.45), s.TextColor(iui.Dim),
				))
			}
		} else {
			pulsarHint(locales.PulsarWorkStatusesEmpty())
		}
		if msg := st.trackErr.Get(); msg != "" {
			pulsarErrorText(msg)
		}

		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.MarginTop(4))).Children(func() {
			iui.FilledGlyphIcon(icons.MaterialStar).Element(15).Style(s.Of(
				s.Width(15), s.Height(15), s.TextColor(iui.Warning),
			))
			ui.Text(locales.WorkDetailRatingLabel()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(iui.Dim),
			))
			if cur := strings.TrimSpace(st.rating.Get()); cur != "" && cur != "0" {
				ui.Text(cur + "/10").Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(iui.Warning),
				))
			}
		})
		pulsarRatingBar(st.rating, st.revBusy.Get())
		bodyFe := iui.TextArea(st.body, iui.FieldOptions{
			Label: locales.WorkDetailReviewHint(), Size: iui.FieldMedium,
		})
		bodyFe.Style(s.Of(s.Width(s.Fill)))
		if msg := st.revErr.Get(); msg != "" {
			pulsarErrorText(msg)
		}
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Width(s.Fill), s.Align(s.Center), s.Gap(8))).Children(func() {
			saveLabel := locales.Save()
			if st.revBusy.Get() {
				saveLabel = locales.Processing()
			}
			iui.ButtonPrimary(saveLabel, iui.ButtonOptions{
				Size:     iui.SizeXSmall,
				Disabled: st.revBusy.Get(),
				OnClick: func() {
					a.pulsarWorkSaveReview(st, c, src, ctx, id)
				},
			})
			if mine := st.myReview.Get(); mine != nil {
				iui.ButtonDanger(locales.WorkDetailDeleteReview(), iui.ButtonOptions{
					Size:     iui.SizeXSmall,
					Disabled: st.revBusy.Get(),
					OnClick: func() {
						st.confirmReviewOpen.Set(true)
					},
				})
			}
		})
	})
}

func (a *App) pulsarWorkStatsCard(st *pulsarWorkState) {
	stats := st.stats.Get()
	pulsarCard(func() {
		pulsarSectionHeader(iui.GlyphIcon(icons.MaterialTrendingUp), locales.WorkDetailOverview(), nil)
		if stats == nil || (stats.Count == 0 && stats.ReviewCount == 0 && stats.TrackerCount == 0 && stats.ScrobbleCount == 0) {
			pulsarHint(locales.WorkDetailNoReviews())
			return
		}
		maxBucket := 1
		for _, count := range stats.Distribution {
			if count > maxBucket {
				maxBucket = count
			}
		}
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.End), s.Gap(16))).Children(func() {
			ui.Column().Style(s.Of(s.NoShrink(true), s.Gap(3))).Children(func() {
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.End), s.Gap(4))).Children(func() {
					iui.FilledGlyphIcon(icons.MaterialStar).Element(22).Style(s.Of(
						s.Width(22), s.Height(22), s.TextColor(iui.Warning),
					))
					avg := "—"
					if stats.Count > 0 {
						avg = fmt.Sprintf("%.1f", stats.Average)
					}
					ui.Text(avg).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(26), s.FontWeight(s.Bold),
						s.TextColor(iui.BaseContent), s.LineHeight(1.0),
					))
					if stats.Count > 0 {
						ui.Text("/10").Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
						))
					}
				})
				ui.Text(fmt.Sprintf("%s · %d", locales.PulsarRatingsCount(), stats.Count)).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11), s.TextColor(iui.Dim),
				))
			})
			// 1..10 vertical bar histogram matching Solian's _DistributionBar.
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Grow(1), s.MinWidth(0), s.Height(62),
				s.Align(s.End), s.Gap(4),
			)).Children(func() {
				for score := 1; score <= 10; score++ {
					count := stats.Distribution[score]
					ratio := float32(0.08)
					barColor := iui.Base300
					if count > 0 {
						ratio = float32(count) / float32(maxBucket)
						if ratio < 0.14 {
							ratio = 0.14
						}
						barColor = iui.Warning.Alpha(0.85)
					}
					barH := ratio * 44
					ui.Column().Style(s.Of(
						s.Grow(1), s.Basis(0), s.MinWidth(0), s.Align(s.Center), s.Justify(s.End), s.Gap(3),
					)).Tooltip(fmt.Sprintf("%d/10: %d", score, count)).Children(func() {
						ui.Box().Style(s.Of(
							s.Width(s.Fill), s.Height(barH), s.Radius(3), s.Background(barColor),
						))
						ui.Text(strconv.Itoa(score)).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(9.5), s.TextColor(iui.Faint), s.LineHeight(1.0),
						))
					})
				}
			})
		})
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(12), s.Align(s.Center))).Children(func() {
			pulsarWorkMetaDatum(iui.GlyphIcon(icons.MaterialRateReview), fmt.Sprintf("%s · %d", locales.WorkDetailAllReviews(), stats.ReviewCount))
			if stats.TrackerCount > 0 {
				pulsarWorkMetaDatum(iui.GlyphIcon(icons.MaterialBookmark), fmt.Sprintf("%s · %d", locales.PulsarTrackers(), stats.TrackerCount))
			}
			if stats.ScrobbleCount > 0 {
				pulsarWorkMetaDatum(iui.GlyphIcon(icons.MaterialPlayArrow), fmt.Sprintf("%s · %d", locales.PulsarTotalScrobbles(), stats.ScrobbleCount))
			}
		})
		if len(stats.StatusCounts) > 0 {
			keys := make([]string, 0, len(stats.StatusCounts))
			for _, status := range network.PulsarWorkStatuses {
				if stats.StatusCounts[status] > 0 {
					keys = append(keys, status)
				}
			}
			var extra []string
			for key, count := range stats.StatusCounts {
				if count <= 0 {
					continue
				}
				known := false
				for _, status := range network.PulsarWorkStatuses {
					if status == key {
						known = true
						break
					}
				}
				if !known {
					extra = append(extra, key)
				}
			}
			sort.Strings(extra)
			keys = append(keys, extra...)
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(6), s.Align(s.Center))).Children(func() {
				for _, status := range keys {
					ink := pulsarStatusInk(status)
					pill := ui.Box().Style(s.Of(
						s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4),
						s.Padding(3, 8), s.Radius(iui.RadiusCapsule), s.Background(ink.Alpha(0.14)),
					))
					pill.Children(func() {
						pulsarStatusIcon(status).Element(13).Style(s.Of(
							s.Width(13), s.Height(13), s.TextColor(ink),
						))
						ui.Text(fmt.Sprintf("%s · %d", pulsarStatusLabel(status), stats.StatusCounts[status])).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(ink),
						))
					})
				}
			})
		}
	})
}

func (a *App) pulsarWorkFriendReviewsCard(st *pulsarWorkState, c *ui.Context, ctx context.Context) {
	friends := st.friendReviews.Get()
	if len(friends) == 0 {
		return
	}
	myID := ""
	if me := a.session.Me.Peek(); me != nil {
		myID = me.ID
	}
	pulsarCard(func() {
		pulsarSectionHeader(iui.GlyphIcon(icons.MaterialGroup), locales.WorkDetailFriendsReviews(), func() {
			iui.Chip(strconv.Itoa(len(friends)))
		})
		for _, rev := range friends {
			a.pulsarWorkReviewRow(st, c, ctx, rev, true, myID != "" && rev.AccountID == myID)
		}
	})
}

func (a *App) pulsarWorkReviewsCard(st *pulsarWorkState, c *ui.Context, ctx context.Context) {
	reviews := st.reviews.Get()
	friendIDs := map[string]bool{}
	for _, fr := range st.friendReviews.Get() {
		friendIDs[fr.AccountID] = true
	}
	myID := ""
	if me := a.session.Me.Peek(); me != nil {
		myID = me.ID
	}
	pulsarCard(func() {
		pulsarSectionHeader(iui.GlyphIcon(icons.MaterialRateReview), locales.WorkDetailAllReviews(), func() {
			if len(reviews) > 0 {
				iui.Chip(strconv.Itoa(len(reviews)))
			}
		})
		if len(reviews) == 0 {
			pulsarHint(locales.WorkDetailNoReviewsHint())
			return
		}
		for _, rev := range reviews {
			a.pulsarWorkReviewRow(st, c, ctx, rev, friendIDs[rev.AccountID], myID != "" && rev.AccountID == myID)
		}
	})
}

func (a *App) pulsarWorkReviewRow(st *pulsarWorkState, c *ui.Context, ctx context.Context, rev network.PulsarReview, isFriend, isOwn bool) {
	acctSig := a.pulsarWorkAccountSignal(st, c, ctx, rev.AccountID)
	row := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(10, 12), s.Gap(6), s.Radius(iui.RadiusControl), s.Background(iui.Base100),
	))
	row.Children(func() {
		ui.Dynamic(func() {
			var acct *network.PublicAccount
			if acctSig != nil {
				acct = acctSig.Get()
			}
			avatarName := "?"
			picURL := ""
			if acct != nil {
				avatarName = pulsarFirstNonEmpty(acct.Nick, acct.Name, "?")
				if acct.Profile != nil && acct.Profile.Picture != nil {
					picURL = network.FileURL(a.session.Server, acct.Profile.Picture.ID, acct.Profile.Picture.URL)
				}
			}
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10))).Children(func() {
				ui.Box().Style(s.Of(s.Width(32), s.Height(32), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center))).Children(func() {
					remoteAvatar(avatarName, picURL, iui.AvatarOptions{Size: 32})
				})
				ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(1))).Children(func() {
					ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.MinWidth(0))).Children(func() {
						if acct != nil {
							display := pulsarFirstNonEmpty(acct.Nick, acct.Name)
							if handle := strings.TrimSpace(acct.Name); handle != "" {
								pulsarLinkText(display, func() { a.openAccount(handle) })
							} else {
								ui.Text(display).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
									s.TextColor(iui.BaseContent), s.SingleLine(true),
								))
							}
						} else {
							ui.Text("…").Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Faint),
							))
						}
						if isOwn {
							pulsarReviewerTag(locales.WorkDetailYourReview(), iui.Primary)
						} else if isFriend {
							pulsarReviewerTag(locales.WorkDetailFriendBadge(), iui.Secondary)
						}
					})
					when := rev.UpdatedAt
					if when == nil {
						when = rev.CreatedAt
					}
					if when != nil && !when.IsZero() {
						ui.Text(relativeTime(c.Locale(), c.Now(), *when)).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(11), s.TextColor(iui.Faint), s.SingleLine(true),
						))
					}
				})
				if rev.Rating != nil {
					pill := ui.Box().Style(s.Of(
						s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(3), s.NoShrink(true),
						s.Padding(2, 8), s.Radius(iui.RadiusCapsule), s.Background(iui.Warning.Alpha(0.14)),
					))
					pill.Children(func() {
						iui.FilledGlyphIcon(icons.MaterialStar).Element(13).Style(s.Of(
							s.Width(13), s.Height(13), s.TextColor(iui.Warning),
						))
						ui.Text(fmt.Sprintf("%d/10", *rev.Rating)).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(iui.Warning),
						))
					})
				}
			})
		})
		if body := strings.TrimSpace(rev.Body); body != "" {
			ui.Text(body).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13), s.LineHeight(1.45), s.TextColor(iui.BaseContent),
			))
		}
	})
}

func pulsarReviewerTag(label string, color s.Color) ui.Element {
	tag := ui.Box().Style(s.Of(
		s.Padding(1, 6), s.Radius(iui.RadiusCapsule), s.Background(color.Alpha(0.14)), s.NoShrink(true),
	))
	tag.Children(func() {
		ui.Text(label).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(10), s.FontWeight(s.Semibold), s.TextColor(color),
		))
	})
	return tag
}

func (a *App) pulsarWorkOpenTrackDialog(st *pulsarWorkState, id string) {
	_, tracked := pulsarTrackedEntry(id, st.collections.Peek())
	st.trackStatus.Set("")
	st.trackRating.Set("")
	st.trackProgress.Set("")
	st.trackVolume.Set("")
	st.trackNote.Set("")
	if tracked != nil {
		st.trackStatus.Set(tracked.Status)
		st.trackRating.Set(pulsarOptionalIntText(tracked.Rating))
		st.trackProgress.Set(pulsarOptionalIntText(tracked.Progress))
		st.trackVolume.Set(pulsarOptionalIntText(tracked.VolumeProgress))
		st.trackNote.Set(tracked.Note)
	} else if mine := st.myReview.Peek(); mine != nil {
		st.trackRating.Set(pulsarOptionalIntText(mine.Rating))
	}
	st.trackErr.Set("")
	st.trackSaveBusy.Set(false)
	st.trackOpen.Set(true)
}

func (a *App) pulsarWorkTrackDialog(st *pulsarWorkState, c *ui.Context, src PulsarSource, ctx context.Context, id string) {
	submit := func() {
		a.pulsarWorkSaveTrack(st, c, src, ctx, id)
	}
	iui.Dialog(st.trackOpen, iui.DialogOptions{
		Title:      locales.PulsarTrackWork(),
		CloseLabel: locales.Close(),
		MaxWidth:   480,
		MaxHeight:  620,
	}, func() {
		ui.Dynamic(func() {
			_, tracked := pulsarTrackedEntry(id, st.collections.Get())
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Padding(14, 16, 16, 16), s.Gap(12),
			)).Children(func() {
				heading := locales.PulsarTrackWork()
				if tracked != nil {
					heading = locales.Edit() + " · " + locales.PulsarWorkStatuses()
				}
				ui.Text(heading).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
				))
				pulsarFieldLabel(locales.PulsarStatus())
				pulsarChipGroup(st.trackStatus, pulsarStatusOptions())
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8))).Children(func() {
					ratingFe := iui.TextField(st.trackRating, iui.FieldOptions{
						Label: locales.PulsarRating(), Placeholder: "1-10", Size: iui.FieldSmall,
					})
					ratingFe.Style(s.Of(s.Grow(1), s.MinWidth(0)))
					chapterFe := iui.TextField(st.trackProgress, iui.FieldOptions{
						Label: locales.PulsarProgressChapters(), Size: iui.FieldSmall,
					})
					chapterFe.Style(s.Of(s.Grow(1), s.MinWidth(0)))
				})
				volumeFe := iui.TextField(st.trackVolume, iui.FieldOptions{
					Label: locales.PulsarProgressVolumes(), Size: iui.FieldSmall,
				})
				volumeFe.Style(s.Of(s.Width(s.Fill)))
				noteFe := iui.TextArea(st.trackNote, iui.FieldOptions{
					Label: locales.PulsarNote(), Size: iui.FieldMedium,
				})
				noteFe.Style(s.Of(s.Width(s.Fill)))
				if msg := st.trackErr.Get(); msg != "" {
					pulsarErrorText(msg)
				}
				saveLabel := locales.Save()
				if st.trackSaveBusy.Get() {
					saveLabel = locales.Processing()
				}
				pulsarDialogActions(locales.Cancel(), saveLabel, st.trackSaveBusy.Get(), func() {
					st.trackOpen.Set(false)
				}, submit)
			})
		})
	})
}

func (a *App) pulsarWorkSaveTrack(st *pulsarWorkState, c *ui.Context, src PulsarSource, ctx context.Context, id string) {
	if st.trackSaveBusy.Peek() {
		return
	}
	rating, err := pulsarParseOptionalInt(st.trackRating.Peek(), 0, 10)
	if err != nil {
		st.trackErr.Set(err.Error())
		return
	}
	progress, err := pulsarParseOptionalInt(st.trackProgress.Peek(), 0, 100000)
	if err != nil {
		st.trackErr.Set(err.Error())
		return
	}
	volume, err := pulsarParseOptionalInt(st.trackVolume.Peek(), 0, 100000)
	if err != nil {
		st.trackErr.Set(err.Error())
		return
	}
	status := strings.TrimSpace(st.trackStatus.Peek())
	note := strings.TrimSpace(st.trackNote.Peek())
	work := st.work.Peek()
	collections := st.collections.Peek()
	_, tracked := pulsarTrackedEntry(id, collections)
	st.trackSaveBusy.Set(true)
	st.trackErr.Set("")
	go func() {
		var err error
		if tracked != nil {
			upd := network.PulsarCollectionItemUpdate{
				Note: &note, Rating: rating, Progress: progress, VolumeProgress: volume,
			}
			if status != "" {
				upd.Status = &status
			}
			_, err = src.UpdatePulsarCollectionItem(ctx, tracked.CollectionID, tracked.ID, upd)
		} else {
			domain := network.PulsarDomainCustom
			if work != nil && strings.TrimSpace(work.Domain) != "" {
				domain = work.Domain
			}
			collectionID, cerr := pulsarEnsureTrackCollection(ctx, src, collections, domain)
			if cerr != nil {
				err = cerr
			} else {
				in := network.PulsarCollectionItemInput{CatalogID: id, Status: status, Note: note}
				if rating != nil && *rating > 0 {
					in.Rating = rating
				}
				if progress != nil {
					in.Progress = progress
				}
				if volume != nil {
					in.VolumeProgress = volume
				}
				_, err = src.AddPulsarCollectionItem(ctx, collectionID, in)
			}
		}
		c.Post(func() {
			st.trackSaveBusy.Set(false)
			if err != nil {
				st.trackErr.Set(err.Error())
				return
			}
			st.trackOpen.Set(false)
			showSnackbar(c, locales.PulsarItemSaved())
			a.pulsarWorkReloadTracking(st, c, src, ctx, id)
		})
	}()
}

func (a *App) pulsarWorkToggleFavourite(st *pulsarWorkState, c *ui.Context, src PulsarSource, ctx context.Context, id string) {
	if st.favBusy.Peek() {
		return
	}
	work := st.work.Peek()
	domain := network.PulsarDomainCustom
	if work != nil && strings.TrimSpace(work.Domain) != "" {
		domain = work.Domain
	}
	wasFavourite := st.favourited.Peek()
	st.favBusy.Set(true)
	go func() {
		var err error
		if wasFavourite {
			err = src.UnsetPulsarFavourite(ctx, domain, id)
		} else {
			in := network.PulsarFavouriteInput{
				Domain: domain, CatalogID: id, Kind: network.PulsarFavouriteTrack,
			}
			if work != nil {
				in.Title = work.Title
				in.Subtitle = work.Subtitle
				in.ArtworkURL = work.ArtworkURL
			}
			_, err = src.SetPulsarFavourite(ctx, in)
		}
		c.Post(func() {
			st.favBusy.Set(false)
			if err != nil {
				showSnackbar(c, err.Error())
				return
			}
			st.favourited.Set(!wasFavourite)
			msg := locales.PulsarAddedToFavorites()
			if wasFavourite {
				msg = locales.PulsarFavoriteRemoved()
			}
			showSnackbar(c, msg)
		})
	}()
}

func (a *App) pulsarWorkSaveReview(st *pulsarWorkState, c *ui.Context, src PulsarSource, ctx context.Context, id string) {
	if st.revBusy.Peek() {
		return
	}
	ratingText := strings.TrimSpace(st.rating.Peek())
	body := strings.TrimSpace(st.body.Peek())
	var rating *int
	if ratingText != "" && ratingText != "0" {
		parsed, err := pulsarParseOptionalInt(ratingText, 1, 10)
		if err != nil {
			st.revErr.Set(err.Error())
			return
		}
		rating = parsed
	}
	if rating == nil && body == "" {
		st.revErr.Set(locales.PulsarReviewRequired())
		return
	}
	in := network.PulsarReviewInput{CatalogID: id, Rating: rating}
	if body != "" {
		in.Body = &body
	}
	st.revBusy.Set(true)
	st.revErr.Set("")
	go func() {
		_, err := src.SetPulsarReview(ctx, in)
		c.Post(func() {
			st.revBusy.Set(false)
			if err != nil {
				st.revErr.Set(err.Error())
				return
			}
			st.revErr.Set("")
			showSnackbar(c, locales.PulsarReviewSaved())
			a.pulsarWorkReloadReviews(st, c, src, ctx, id)
		})
	}()
}

func (a *App) pulsarWorkDeleteReview(st *pulsarWorkState, c *ui.Context, src PulsarSource, ctx context.Context, id string) {
	mine := st.myReview.Peek()
	if mine == nil || strings.TrimSpace(mine.ID) == "" || st.revBusy.Peek() {
		return
	}
	st.revBusy.Set(true)
	st.revErr.Set("")
	go func() {
		err := src.DeletePulsarReview(ctx, mine.ID)
		c.Post(func() {
			st.revBusy.Set(false)
			if err != nil {
				st.revErr.Set(err.Error())
				return
			}
			st.myReview.Set(nil)
			st.rating.Set("")
			st.body.Set("")
			showSnackbar(c, locales.PulsarReviewDeleted())
			a.pulsarWorkReloadReviews(st, c, src, ctx, id)
		})
	}()
}

func (a *App) pulsarWorkReloadReviews(st *pulsarWorkState, c *ui.Context, src PulsarSource, ctx context.Context, id string) {
	go func() {
		stats, statErr := src.GetPulsarReviewStats(ctx, id)
		reviews, _, listErr := src.ListPulsarReviews(ctx, network.PulsarReviewQuery{CatalogID: id, Take: 30})
		friends, _, friendErr := src.ListPulsarReviews(ctx, network.PulsarReviewQuery{CatalogID: id, FriendsOnly: true, Take: 30})
		mine, mineErr := src.GetPulsarMyReview(ctx, id)
		c.Post(func() {
			if statErr == nil {
				st.stats.Set(&stats)
			}
			if listErr == nil {
				st.reviews.Set(reviews)
			}
			if friendErr == nil {
				st.friendReviews.Set(friends)
			}
			if mineErr == nil {
				st.myReview.Set(mine)
				if mine != nil {
					st.rating.Set(pulsarOptionalIntText(mine.Rating))
					st.body.Set(mine.Body)
				}
			}
		})
	}()
}
