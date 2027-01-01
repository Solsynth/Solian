package app

import (
	"context"
	"fmt"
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

// Narrow optional interfaces satisfied by *network.Client for embed pickers
// and interactive embed modals.

type LocationSearchSource interface {
	SearchLocations(ctx context.Context, query string, limit int) ([]network.LocationSearchResult, error)
}

type SurveyListSource interface {
	ListMySurveys(ctx context.Context, publisher string, offset, take int) (network.SurveyPage, error)
}

type FundListSource interface {
	ListWalletFunds(ctx context.Context, offset, take int) ([]network.WalletFund, error)
}

type FundActionSource interface {
	GetWalletFund(ctx context.Context, id string) (network.WalletFundDetail, error)
	CreateFund(ctx context.Context, in network.CreateFundInput) (network.WalletFundDetail, error)
	ReceiveFund(ctx context.Context, fundID string) (network.Transaction, error)
	ContributeFund(ctx context.Context, fundID string, amount float64) (network.Transaction, error)
}

type CalendarListSource interface {
	ListCalendarEvents(ctx context.Context, accountID string, startTime, endTime *time.Time, query string, tags []string, offset, take int) (network.CalendarEventPage, error)
}

type PulsarCollectionListSource interface {
	ListPulsarCollections(ctx context.Context, q network.PulsarCollectionQuery) ([]network.PulsarCollection, int, error)
}

var (
	_ LocationSearchSource       = (*network.Client)(nil)
	_ SurveyListSource           = (*network.Client)(nil)
	_ FundListSource             = (*network.Client)(nil)
	_ FundActionSource           = (*network.Client)(nil)
	_ CalendarListSource         = (*network.Client)(nil)
	_ PulsarCollectionListSource = (*network.Client)(nil)
)

// embedStore owns the app-wide interactive embed detail modals (Fund Envelope,
// Location Detail, Work Status Note) and the composer embed picker modals
// (Survey, Fund, Location, Calendar Event, Work Status).
type embedStore struct {
	app *App

	// Fund detail modal
	fundOpen    *ui.Signal[bool]
	fundID      string
	fundLoading *ui.Signal[bool]
	fundBusy    *ui.Signal[bool]
	fundErr     *ui.Signal[string]
	fundDetail  *ui.Signal[*network.WalletFundDetail]
	fundAmount  *ui.Signal[string]
	fundCancel  context.CancelFunc

	// Location detail modal
	locOpen    *ui.Signal[bool]
	locName    *ui.Signal[string]
	locAddress *ui.Signal[string]
	locWKT     *ui.Signal[string]

	// Work status note modal
	noteOpen      *ui.Signal[bool]
	noteTitle     *ui.Signal[string]
	noteMeta      *ui.Signal[string]
	noteDomain    *ui.Signal[string]
	noteArtwork   *ui.Signal[string]
	noteStatus    *ui.Signal[string]
	noteRating    *ui.Signal[int]
	noteHasRating *ui.Signal[bool]
	noteText      *ui.Signal[string]

	// Composer embed picker modal
	pickerOpen   *ui.Signal[bool]
	pickerKind   *ui.Signal[string] // "survey" | "fund" | "location" | "calendar_event" | "work_status"
	pickerTab    *ui.Signal[int]
	pickerBusy   *ui.Signal[bool]
	pickerErr    *ui.Signal[string]
	pickerCancel context.CancelFunc
	onPick       func(map[string]any)

	// Picker data
	surveys         *ui.Signal[[]network.Survey]
	funds           *ui.Signal[[]network.WalletFund]
	calendarEvents  *ui.Signal[[]network.UserCalendarEvent]
	pulsarCols      *ui.Signal[[]network.PulsarCollection]
	locSearchQuery  *ui.Signal[string]
	locSearchBusy   *ui.Signal[bool]
	locResults      *ui.Signal[[]network.LocationSearchResult]
	locPickName     *ui.Signal[string]
	locPickAddress  *ui.Signal[string]
	locPickLat      *ui.Signal[string]
	locPickLon      *ui.Signal[string]
	fundCreateMode  *ui.Signal[string] // "fund" | "crowdfund"
	fundCreateAmt   *ui.Signal[string]
	fundCreateCurr  *ui.Signal[string]
	fundCreateCount *ui.Signal[string]
	fundCreateMsg   *ui.Signal[string]
	fundCreateBusy  *ui.Signal[bool]
}

func newEmbedStore(a *App) *embedStore {
	return &embedStore{
		app: a,

		fundOpen:    ui.NewSignal(false),
		fundLoading: ui.NewSignal(false),
		fundBusy:    ui.NewSignal(false),
		fundErr:     ui.NewSignal(""),
		fundDetail:  ui.NewSignalFunc[*network.WalletFundDetail](nil, nil),
		fundAmount:  ui.NewSignal(""),

		locOpen:    ui.NewSignal(false),
		locName:    ui.NewSignal(""),
		locAddress: ui.NewSignal(""),
		locWKT:     ui.NewSignal(""),

		noteOpen:      ui.NewSignal(false),
		noteTitle:     ui.NewSignal(""),
		noteMeta:      ui.NewSignal(""),
		noteDomain:    ui.NewSignal(""),
		noteArtwork:   ui.NewSignal(""),
		noteStatus:    ui.NewSignal(""),
		noteRating:    ui.NewSignal(0),
		noteHasRating: ui.NewSignal(false),
		noteText:      ui.NewSignal(""),

		pickerOpen: ui.NewSignal(false),
		pickerKind: ui.NewSignal(""),
		pickerTab:  ui.NewSignal(0),
		pickerBusy: ui.NewSignal(false),
		pickerErr:  ui.NewSignal(""),

		surveys:         ui.NewSignalFunc([]network.Survey(nil), nil),
		funds:           ui.NewSignalFunc([]network.WalletFund(nil), nil),
		calendarEvents:  ui.NewSignalFunc([]network.UserCalendarEvent(nil), nil),
		pulsarCols:      ui.NewSignalFunc([]network.PulsarCollection(nil), nil),
		locSearchQuery:  ui.NewSignal(""),
		locSearchBusy:   ui.NewSignal(false),
		locResults:      ui.NewSignalFunc([]network.LocationSearchResult(nil), nil),
		locPickName:     ui.NewSignal(""),
		locPickAddress:  ui.NewSignal(""),
		locPickLat:      ui.NewSignal(""),
		locPickLon:      ui.NewSignal(""),
		fundCreateMode:  ui.NewSignal("fund"),
		fundCreateAmt:   ui.NewSignal(""),
		fundCreateCurr:  ui.NewSignal("sun"),
		fundCreateCount: ui.NewSignal("1"),
		fundCreateMsg:   ui.NewSignal(""),
		fundCreateBusy:  ui.NewSignal(false),
	}
}

// ── Detail Modals ──────────────────────────────────────────────────────────

func (es *embedStore) openFundEmbed(c *ui.Context, id string) {
	id = strings.TrimSpace(id)
	if id == "" {
		return
	}
	es.fundID = id
	es.fundErr.Set("")
	es.fundAmount.Set("")
	es.fundBusy.Set(false)
	es.fundDetail.Set(nil)
	es.fundLoading.Set(true)
	es.fundOpen.Set(true)
	es.loadFundDetail(c)
}

func (es *embedStore) loadFundDetail(c *ui.Context) {
	if es.fundCancel != nil {
		es.fundCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	es.fundCancel = cancel
	id := es.fundID
	es.fundLoading.Set(true)
	es.fundErr.Set("")

	go func() {
		var detail network.WalletFundDetail
		var err error
		if src, ok := es.app.session.source.(FundActionSource); ok {
			detail, err = src.GetWalletFund(ctx, id)
		} else if src, ok := es.app.session.source.(EmbedSource); ok {
			f, ferr := src.GetFund(ctx, id)
			err = ferr
			if err == nil {
				detail = network.WalletFundDetail{WalletFund: f}
			}
		} else {
			err = fmt.Errorf("%s", locales.EmbedUnavailable())
		}
		if ctx.Err() != nil || c == nil {
			return
		}
		c.Post(func() {
			es.fundLoading.Set(false)
			if err != nil {
				es.fundErr.Set(err.Error())
				return
			}
			cp := detail
			es.fundDetail.Set(&cp)
		})
	}()
}

func (es *embedStore) submitFundAction(c *ui.Context) {
	if es.fundBusy.Peek() {
		return
	}
	fund := es.fundDetail.Peek()
	if fund == nil {
		return
	}
	src, ok := es.app.session.source.(FundActionSource)
	if !ok {
		es.fundErr.Set(locales.EmbedUnavailable())
		return
	}
	es.fundErr.Set("")
	if fund.IsRaising {
		var amount float64
		if fund.ContributionType == 1 && fund.ContributionAmount > 0 {
			amount = fund.ContributionAmount
		} else {
			parsed, err := strconv.ParseFloat(strings.TrimSpace(es.fundAmount.Peek()), 64)
			if err != nil || parsed <= 0 {
				es.fundErr.Set(locales.InvalidAmount())
				return
			}
			amount = parsed
		}
		es.fundBusy.Set(true)
		fundID := fund.ID
		go func() {
			_, err := src.ContributeFund(context.Background(), fundID, amount)
			if c == nil {
				return
			}
			c.Post(func() {
				es.fundBusy.Set(false)
				if err != nil {
					es.fundErr.Set(err.Error())
					return
				}
				es.fundAmount.Set("")
				showSnackbar(c, locales.WalletFundContributeSuccess())
				es.loadFundDetail(c)
			})
		}()
		return
	}

	es.fundBusy.Set(true)
	fundID := fund.ID
	go func() {
		_, err := src.ReceiveFund(context.Background(), fundID)
		if c == nil {
			return
		}
		c.Post(func() {
			es.fundBusy.Set(false)
			if err != nil {
				es.fundErr.Set(err.Error())
				return
			}
			showSnackbar(c, locales.FundClaimedSuccessfully())
			es.loadFundDetail(c)
		})
	}()
}

func (es *embedStore) openLocationEmbed(name, address, wkt string) {
	es.locName.Set(strings.TrimSpace(name))
	es.locAddress.Set(strings.TrimSpace(address))
	es.locWKT.Set(strings.TrimSpace(wkt))
	es.locOpen.Set(true)
}

func (es *embedStore) openWorkStatusNote(title, meta, domain, artwork, status string, rating int, hasRating bool, note string) {
	es.noteTitle.Set(title)
	es.noteMeta.Set(meta)
	es.noteDomain.Set(domain)
	es.noteArtwork.Set(artwork)
	es.noteStatus.Set(status)
	es.noteRating.Set(rating)
	es.noteHasRating.Set(hasRating)
	es.noteText.Set(note)
	es.noteOpen.Set(true)
}

// ── Composer Embed Pickers ─────────────────────────────────────────────────

func (es *embedStore) openPicker(c *ui.Context, kind string, onPick func(map[string]any)) {
	if es.pickerCancel != nil {
		es.pickerCancel()
	}
	es.onPick = onPick
	es.pickerKind.Set(kind)
	es.pickerTab.Set(0)
	es.pickerErr.Set("")
	es.pickerBusy.Set(false)
	es.pickerOpen.Set(true)

	switch kind {
	case "survey":
		es.loadSurveys(c)
	case "fund":
		es.fundCreateMode.Set("fund")
		es.fundCreateAmt.Set("")
		es.fundCreateCurr.Set("sun")
		es.fundCreateCount.Set("1")
		es.fundCreateMsg.Set("")
		es.fundCreateBusy.Set(false)
		es.loadFunds(c)
	case "location":
		es.locSearchQuery.Set("")
		es.locSearchBusy.Set(false)
		es.locResults.Set(nil)
		es.locPickName.Set("")
		es.locPickAddress.Set("")
		es.locPickLat.Set("")
		es.locPickLon.Set("")
	case "calendar_event":
		es.loadCalendarEvents(c)
	case "work_status":
		es.loadPulsarCollections(c)
	}
}

func (es *embedStore) pickAndClose(embed map[string]any) {
	cb := es.onPick
	es.pickerOpen.Set(false)
	if cb != nil {
		cb(embed)
	}
}

func (es *embedStore) loadSurveys(c *ui.Context) {
	src, ok := es.app.session.source.(SurveyListSource)
	if !ok {
		es.surveys.Set(nil)
		es.pickerErr.Set(locales.EmbedUnavailable())
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	es.pickerCancel = cancel
	es.pickerBusy.Set(true)
	es.pickerErr.Set("")
	go func() {
		page, err := src.ListMySurveys(ctx, "", 0, 50)
		if ctx.Err() != nil || c == nil {
			return
		}
		c.Post(func() {
			es.pickerBusy.Set(false)
			if err != nil {
				es.pickerErr.Set(err.Error())
				return
			}
			es.surveys.Set(page.Surveys)
		})
	}()
}

func (es *embedStore) loadFunds(c *ui.Context) {
	src, ok := es.app.session.source.(FundListSource)
	if !ok {
		es.funds.Set(nil)
		es.pickerErr.Set(locales.EmbedUnavailable())
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	es.pickerCancel = cancel
	es.pickerBusy.Set(true)
	es.pickerErr.Set("")
	go func() {
		list, err := src.ListWalletFunds(ctx, 0, 50)
		if ctx.Err() != nil || c == nil {
			return
		}
		c.Post(func() {
			es.pickerBusy.Set(false)
			if err != nil {
				es.pickerErr.Set(err.Error())
				return
			}
			es.funds.Set(list)
		})
	}()
}

func (es *embedStore) submitCreateFund(c *ui.Context) {
	if es.fundCreateBusy.Peek() {
		return
	}
	src, ok := es.app.session.source.(FundActionSource)
	if !ok {
		es.pickerErr.Set(locales.EmbedUnavailable())
		return
	}
	amt, err := strconv.ParseFloat(strings.TrimSpace(es.fundCreateAmt.Peek()), 64)
	if err != nil || amt <= 0 {
		es.pickerErr.Set(locales.InvalidAmount())
		return
	}
	count, err := strconv.Atoi(strings.TrimSpace(es.fundCreateCount.Peek()))
	if err != nil || count < 1 {
		count = 1
	}
	isRaising := es.fundCreateMode.Peek() == "raising"
	curr := strings.TrimSpace(es.fundCreateCurr.Peek())
	if curr == "" {
		curr = "sun"
	}
	open := true
	in := network.CreateFundInput{
		Currency:        curr,
		Message:         strings.TrimSpace(es.fundCreateMsg.Peek()),
		IsRaising:       isRaising,
		AmountOfSplits:  count,
		ExpirationHours: 24,
		IsOpen:          &open,
	}
	if isRaising {
		in.TargetAmount = amt
	} else {
		in.TotalAmount = amt
	}
	es.pickerErr.Set("")
	es.fundCreateBusy.Set(true)
	go func() {
		created, err := src.CreateFund(context.Background(), in)
		if c == nil {
			return
		}
		c.Post(func() {
			es.fundCreateBusy.Set(false)
			if err != nil {
				es.pickerErr.Set(err.Error())
				return
			}
			showSnackbar(c, locales.FundCreatedSuccessfully())
			es.pickAndClose(map[string]any{
				"type": "fund",
				"id":   created.ID,
			})
		})
	}()
}

func (es *embedStore) searchLocations(c *ui.Context) {
	q := strings.TrimSpace(es.locSearchQuery.Peek())
	if q == "" {
		es.locResults.Set(nil)
		return
	}
	src, ok := es.app.session.source.(LocationSearchSource)
	if !ok {
		return
	}
	if es.pickerCancel != nil {
		es.pickerCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	es.pickerCancel = cancel
	es.locSearchBusy.Set(true)
	es.pickerErr.Set("")
	go func() {
		results, err := src.SearchLocations(ctx, q, 5)
		if ctx.Err() != nil || c == nil {
			return
		}
		c.Post(func() {
			es.locSearchBusy.Set(false)
			if err != nil {
				es.pickerErr.Set(err.Error())
				return
			}
			es.locResults.Set(results)
		})
	}()
}

func (es *embedStore) confirmLocation() {
	name := strings.TrimSpace(es.locPickName.Peek())
	address := strings.TrimSpace(es.locPickAddress.Peek())
	latStr := strings.TrimSpace(es.locPickLat.Peek())
	lonStr := strings.TrimSpace(es.locPickLon.Peek())

	var wkt string
	if latStr != "" || lonStr != "" {
		lat, err1 := strconv.ParseFloat(latStr, 64)
		lon, err2 := strconv.ParseFloat(lonStr, 64)
		if err1 != nil || err2 != nil {
			es.pickerErr.Set(locales.EmbedLocationCoordinates())
			return
		}
		wkt = network.FormatWKTPoint(lat, lon)
	}
	if name == "" && address == "" && wkt == "" {
		return
	}
	embed := map[string]any{"type": "location"}
	if name != "" {
		embed["name"] = name
	}
	if address != "" {
		embed["address"] = address
	}
	if wkt != "" {
		embed["wkt"] = wkt
	}
	es.pickAndClose(embed)
}

func (es *embedStore) loadCalendarEvents(c *ui.Context) {
	src, ok := es.app.session.source.(CalendarListSource)
	if !ok {
		es.calendarEvents.Set(nil)
		es.pickerErr.Set(locales.EmbedUnavailable())
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	es.pickerCancel = cancel
	es.pickerBusy.Set(true)
	es.pickerErr.Set("")
	go func() {
		page, err := src.ListCalendarEvents(ctx, "", nil, nil, "", nil, 0, 50)
		if ctx.Err() != nil || c == nil {
			return
		}
		c.Post(func() {
			es.pickerBusy.Set(false)
			if err != nil {
				es.pickerErr.Set(err.Error())
				return
			}
			es.calendarEvents.Set(page.Events)
		})
	}()
}

func (es *embedStore) loadPulsarCollections(c *ui.Context) {
	src, ok := es.app.session.source.(PulsarCollectionListSource)
	if !ok {
		es.pulsarCols.Set(nil)
		es.pickerErr.Set(locales.EmbedUnavailable())
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	es.pickerCancel = cancel
	es.pickerBusy.Set(true)
	es.pickerErr.Set("")
	go func() {
		cols, _, err := src.ListPulsarCollections(ctx, network.PulsarCollectionQuery{Take: 50})
		if ctx.Err() != nil || c == nil {
			return
		}
		c.Post(func() {
			es.pickerBusy.Set(false)
			if err != nil {
				es.pickerErr.Set(err.Error())
				return
			}
			es.pulsarCols.Set(cols)
		})
	}()
}

// buildWorkStatusEmbed builds the wire embed payload matching Solian's
// buildWorkStatusEmbed in compose_work_status_sheet.dart.
func buildWorkStatusEmbed(col network.PulsarCollection, item network.PulsarCollectionItem, server string) map[string]any {
	domain := col.Domain
	if item.CatalogItem != nil && strings.TrimSpace(item.CatalogItem.Domain) != "" {
		domain = item.CatalogItem.Domain
	}
	title := item.DisplayTitle()
	subtitle := strings.TrimSpace(item.DisplaySubtitle())
	note := strings.TrimSpace(item.Note)
	artworkURLs := pulsarItemArtworkURLs(item, server)

	emb := map[string]any{
		"type":   "work_status",
		"domain": domain,
		"title":  title,
	}
	if item.ID != "" {
		emb["id"] = item.ID
	}
	if col.ID != "" {
		emb["collection_id"] = col.ID
	}
	if col.Name != "" {
		emb["collection_name"] = col.Name
	}
	if subtitle != "" {
		emb["subtitle"] = subtitle
	}
	if len(artworkURLs) > 0 {
		emb["artwork"] = artworkURLs[0]
	}
	if len(artworkURLs) > 1 {
		emb["artwork_urls"] = artworkURLs
	}
	if strings.TrimSpace(item.Status) != "" {
		emb["status"] = strings.TrimSpace(item.Status)
	}
	if item.Rating != nil {
		emb["rating"] = *item.Rating
	}
	if item.Progress != nil {
		emb["progress"] = *item.Progress
	}
	if item.VolumeProgress != nil {
		emb["volume_progress"] = *item.VolumeProgress
	}
	if note != "" {
		emb["note"] = note
	}
	if strings.TrimSpace(item.CatalogID) != "" {
		emb["catalog_id"] = strings.TrimSpace(item.CatalogID)
	}
	return emb
}

func pulsarItemArtworkURLs(item network.PulsarCollectionItem, server string) []string {
	var out []string
	add := func(u string) {
		u = strings.TrimSpace(u)
		if u == "" {
			return
		}
		if strings.HasPrefix(u, "/") && server != "" {
			u = server + u
		}
		for _, prev := range out {
			if prev == u {
				return
			}
		}
		out = append(out, u)
	}
	if item.CatalogItem != nil {
		if u := strings.TrimSpace(item.CatalogItem.ArtworkURL); u != "" {
			add(u)
		}
		if u := strings.TrimSpace(item.CatalogItem.BannerURL); u != "" {
			add(u)
		}
	}
	return out
}

// ── Shared Composer Embed Helpers (Chat + Posts) ───────────────────────────

// setEmbedInSignal replaces any existing embed of the same type in sig with
// embed, matching Solian's unified embeds list behaviour in both chat and post
// composers.
func setEmbedInSignal(sig *ui.Signal[[]map[string]any], embed map[string]any) {
	if sig == nil || embed == nil {
		return
	}
	typ, _ := embed["type"].(string)
	if typ == "" {
		return
	}
	cur := sig.Peek()
	next := make([]map[string]any, 0, len(cur)+1)
	for _, existing := range cur {
		if t, _ := existing["type"].(string); t != typ {
			next = append(next, existing)
		}
	}
	next = append(next, embed)
	sig.Set(next)
}

// removeEmbedInSignal removes any embed matching typ from sig.
func removeEmbedInSignal(sig *ui.Signal[[]map[string]any], typ string) {
	if sig == nil || typ == "" {
		return
	}
	cur := sig.Peek()
	if len(cur) == 0 {
		return
	}
	next := make([]map[string]any, 0, len(cur))
	for _, existing := range cur {
		if t, _ := existing["type"].(string); t != typ {
			next = append(next, existing)
		}
	}
	sig.Set(next)
}

// composerEmbedBanners renders the animated dismissible embed preview tiles
// shared by the chat input and post composers (Survey, Fund, Location,
// Calendar Event, Work Status).
func (a *App) composerEmbedBanners(embedsSig *ui.Signal[[]map[string]any]) {
	if embedsSig == nil {
		return
	}
	ui.Dynamic(func() {
		embeds := embedsSig.Get()
		if len(embeds) == 0 {
			return
		}
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(4), s.Padding(2, 4, 0, 4))).Children(func() {
			for _, emb := range embeds {
				typ, _ := emb["type"].(string)
				if typ == "" {
					continue
				}
				var icon iui.Icon
				title := ""
				subtitle := ""
				switch typ {
				case "survey":
					icon = iui.GlyphIcon(icons.MaterialHowToVote)
					title = locales.EmbedSurvey()
				case "fund":
					icon = iui.GlyphIcon(icons.MaterialCurrencyExchange)
					title = locales.Fund()
				case "location":
					icon = iui.GlyphIcon(icons.MaterialLocationOn)
					title = embedString(emb, "name")
					if title == "" {
						title = locales.Location()
					}
					subtitle = embedString(emb, "address")
				case "calendar_event":
					icon = iui.GlyphIcon(icons.MaterialCalendarMonth)
					title = locales.EmbedCalendarEventLinked()
				case "work_status":
					icon = iui.GlyphIcon(icons.MaterialChecklist)
					title = embedString(emb, "title")
					if title == "" {
						title = locales.PulsarWorkStatuses()
					}
					if status := embedString(emb, "status"); status != "" {
						title = title + " · " + status
					}
				default:
					continue
				}

				removeType := typ
				row := ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(7, 12), s.Gap(8),
					s.Align(s.Center), s.Radius(iui.RadiusControl), s.Background(iui.Base200),

					floatMotion,
					s.Enter(s.Opacity(0), s.Y(-6)),
					s.Exit(s.Opacity(0), s.Y(-6)),
				))
				row.Children(func() {
					icon.Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Primary), s.NoShrink(true)))
					ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(1))).Children(func() {
						ui.Text(title).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Medium),
							s.TextColor(iui.BaseContent), s.SingleLine(true),
						))
						if subtitle != "" {
							ui.Text(subtitle).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(11), s.TextColor(iui.Dim), s.SingleLine(true),
							))
						}
					})
					closeBtn := ui.ButtonBase().Label(locales.Close()).Style(s.Of(
						s.Width(24), s.Height(24), s.Radius(iui.RadiusCapsule),
						s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
						s.Background(s.Transparent), s.TextColor(iui.Dim),
						s.Hover(s.Background(iui.PillBg), s.TextColor(iui.BaseContent)),
						iui.ButtonMotion,
					))
					closeBtn.OnClick(func() { removeEmbedInSignal(embedsSig, removeType) })
					closeBtn.Children(func() {
						iui.GlyphIcon(icons.MaterialClose).Element(15).Style(s.Of(s.Width(15), s.Height(15)))
					})
				})
			}
		})
	})
}

// composerFeatureTiles renders the shared feature picker tiles (Survey, Fund,
// Location when !isE2EE, Calendar Event, Work Statuses) used by both the chat
// composer Features tab and the post composer Features panel.
func (a *App) composerFeatureTiles(isE2EE bool, onPick func(map[string]any)) {
	c := ui.Current()
	type featureTile struct {
		label string
		icon  iui.Icon
		kind  string
	}
	actions := []featureTile{
		{locales.EmbedSurvey(), iui.GlyphIcon(icons.MaterialPoll), "survey"},
		{locales.Fund(), iui.GlyphIcon(icons.MaterialCurrencyExchange), "fund"},
	}
	if !isE2EE {
		actions = append(actions, featureTile{locales.Location(), iui.GlyphIcon(icons.MaterialLocationOn), "location"})
	}
	actions = append(actions,
		featureTile{locales.CalendarEvent(), iui.GlyphIcon(icons.MaterialCalendarMonth), "calendar_event"},
		featureTile{locales.PulsarWorkStatuses(), iui.GlyphIcon(icons.MaterialChecklist), "work_status"},
	)
	for _, act := range actions {
		item := act
		chatComposerTile(item.label, item.icon, func() {
			if a.embeds != nil {
				a.embeds.openPicker(c, item.kind, onPick)
			}
		})
	}
}

// ── Root Modals View ───────────────────────────────────────────────────────

func (a *App) embedModalsView() {
	es := a.embeds
	if es == nil {
		return
	}
	es.fundDetailDialog()
	es.locationDetailDialog()
	es.workStatusNoteDialog()
	es.pickerDialog()
}

func (es *embedStore) fundDetailDialog() {
	c := ui.Current()
	iui.Dialog(es.fundOpen, iui.DialogOptions{
		Title:      locales.FundDetails(),
		CloseLabel: locales.Close(),
		MaxWidth:   480,
		MaxHeight:  720,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(12, 16, 16, 16), s.Gap(12))).Children(func() {
			ui.Dynamic(func() {
				if es.fundLoading.Get() {
					iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 3})
					return
				}
				fund := es.fundDetail.Get()
				if fund == nil {
					if msg := es.fundErr.Get(); msg != "" {
						iui.Note(iui.ToneDanger, msg)
					}
					walletDialogFooter(locales.Close(), locales.Retry(), es.fundBusy.Get(), func() {
						es.fundOpen.Set(false)
					}, func() {
						es.loadFundDetail(c)
					})
					return
				}

				short := accountQRCurrencyShort(fund.Currency)
				amountText := fmt.Sprintf("%s %s", walletFormatAmount(fund.TotalAmount), short)
				if fund.IsRaising {
					amountText = fmt.Sprintf("%s / %s %s",
						walletFormatAmount(fund.RaisedAmount), walletFormatAmount(fund.TargetAmount), short)
				}
				ui.Column().Style(s.Of(
					s.Width(s.Fill), s.Padding(16, 18), s.Gap(6),
					s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
				)).Children(func() {
					ui.Text(amountText).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(22), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
					))
					if msg := strings.TrimSpace(fund.Message); msg != "" {
						ui.Text(msg).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Dim), s.LineHeight(1.45),
						))
					}
				})

				settingsSection(locales.FundDetails(), func() {
					infoRow(locales.TransactionStatus(), walletFundStatusLabel(fund.Status))
					if fund.IsRaising {
						infoRow(locales.Raised(), fmt.Sprintf("%s %s", walletFormatAmount(fund.RaisedAmount), short))
						infoRow(locales.TargetAmount(), fmt.Sprintf("%s %s", walletFormatAmount(fund.TargetAmount), short))
					} else {
						infoRow(locales.FundAmount(), fmt.Sprintf("%s %s", walletFormatAmount(fund.TotalAmount), short))
					}
					if len(fund.Recipients) > 0 {
						claimed := 0
						for _, r := range fund.Recipients {
							if r.IsReceived {
								claimed++
							}
						}
						infoRow(locales.Recipients(), fmt.Sprintf("%d/%d", claimed, len(fund.Recipients)))
					}
				})

				if msg := es.fundErr.Get(); msg != "" {
					iui.Note(iui.ToneDanger, msg)
				}

				_, canAct := es.app.session.source.(FundActionSource)
				active := fund.Status == 0 || fund.Status == 1
				if canAct && active {
					if fund.IsRaising {
						if fund.ContributionType == 1 && fund.ContributionAmount > 0 {
							infoRow(locales.WalletFundContributeAmount(),
								fmt.Sprintf("%s %s", walletFormatAmount(fund.ContributionAmount), short))
						} else {
							walletField(es.fundAmount, locales.WalletFundContributeAmount(), "0.00", false)
						}
						walletDialogFooter(locales.Close(), locales.WalletFundContribute(), es.fundBusy.Get(), func() {
							es.fundOpen.Set(false)
						}, func() {
							es.submitFundAction(c)
						})
					} else {
						walletDialogFooter(locales.Close(), locales.EmbedFundClaim(), es.fundBusy.Get(), func() {
							es.fundOpen.Set(false)
						}, func() {
							es.submitFundAction(c)
						})
					}
				} else {
					ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Justify(s.End))).Children(func() {
						btn := iui.PillButton(locales.Close(), iui.Icon{})
						btn.OnClick(func() { es.fundOpen.Set(false) })
					})
				}
			})
		})
	})
}

func (es *embedStore) locationDetailDialog() {
	c := ui.Current()
	iui.Dialog(es.locOpen, iui.DialogOptions{
		Title:      locales.Location(),
		CloseLabel: locales.Close(),
		MaxWidth:   440,
		MaxHeight:  620,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(12, 16, 16, 16), s.Gap(12))).Children(func() {
			ui.Dynamic(func() {
				name := es.locName.Get()
				address := es.locAddress.Get()
				wkt := es.locWKT.Get()
				lat, lon, hasCoords := parseWKTPoint(wkt)

				if name == "" {
					name = locales.Location()
				}
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(12),
					s.Padding(14, 16), s.Radius(iui.RadiusCard), s.Background(iui.RailActiveBg),
				)).Children(func() {
					iui.GlyphIcon(icons.MaterialLocationOn).Element(26).Style(s.Of(
						s.Width(26), s.Height(26), s.TextColor(iui.RailActiveInk), s.NoShrink(true),
					))
					ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(3))).Children(func() {
						ui.Text(name).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(15), s.FontWeight(s.Semibold),
							s.TextColor(iui.RailActiveInk),
						))
						if address != "" {
							ui.Text(address).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.RailActiveInk),
							))
						}
					})
				})

				if hasCoords {
					settingsSection(locales.EmbedLocationCoordinates(), func() {
						infoRow(locales.EmbedLocationLatitude(), fmt.Sprintf("%.6f", lat))
						infoRow(locales.EmbedLocationLongitude(), fmt.Sprintf("%.6f", lon))
					})

					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill), s.Justify(s.End), s.Gap(8),
					)).Children(func() {
						copyBtn := iui.PillButton(locales.Copy(), iui.GlyphIcon(icons.MaterialContentCopy))
						copyBtn.OnClick(func() {
							if c != nil {
								c.WriteClipboard(fmt.Sprintf("%.6f, %.6f", lat, lon))
								showSnackbar(c, locales.Copied())
							}
						})
						openBtn := ui.ButtonBase().Label(locales.EmbedOpenMap()).Style(s.Of(
							s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
							s.Padding(8, 16), s.Radius(iui.RadiusCapsule),
							s.Background(iui.Primary), s.TextColor(iui.PrimaryContent),
							s.Hover(s.Background(iui.Primary.Alpha(0.9))), iui.ButtonMotion,
						))
						mapURL := fmt.Sprintf("https://www.openstreetmap.org/?mlat=%.6f&mlon=%.6f#map=15/%.6f/%.6f", lat, lon, lat, lon)
						openBtn.OnClick(func() {
							if c != nil {
								c.OpenURL(mapURL)
							}
						})
						openBtn.Children(func() {
							iui.GlyphIcon(icons.MaterialMap).Element(16).Style(s.Of(s.Width(16), s.Height(16)))
							ui.Text(locales.EmbedOpenMap()).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
							))
						})
					})
				}
			})
		})
	})
}

func (es *embedStore) workStatusNoteDialog() {
	iui.Dialog(es.noteOpen, iui.DialogOptions{
		Title:      locales.PulsarNote(),
		CloseLabel: locales.Close(),
		MaxWidth:   460,
		MaxHeight:  640,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(12, 16, 16, 16), s.Gap(12))).Children(func() {
			ui.Dynamic(func() {
				title := es.noteTitle.Get()
				meta := es.noteMeta.Get()
				domain := es.noteDomain.Get()
				artwork := es.noteArtwork.Get()
				status := es.noteStatus.Get()
				rating := es.noteRating.Get()
				hasRating := es.noteHasRating.Get()
				note := es.noteText.Get()
				icon := pulsarDomainIcon(domain)

				coverH := float32(78)
				if strings.EqualFold(domain, "music") {
					coverH = 54
				}
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(12))).Children(func() {
					if artwork != "" {
						pic := netimage.Image(artwork, netimage.Options{
							Placeholder: iui.Base300,
							Fit:         ui.Cover,
							MaxSide:     240,
						})
						pic.Style(s.Of(s.Width(54), s.Height(coverH), s.Radius(iui.RadiusMark), s.NoShrink(true)))
					} else {
						ui.Box().Style(s.Of(
							s.Width(54), s.Height(coverH), s.Radius(iui.RadiusMark),
							s.Background(iui.Base300), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
						)).Children(func() {
							icon.Element(22).Style(s.Of(s.Width(22), s.Height(22), s.TextColor(iui.Dim)))
						})
					}
					ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(4))).Children(func() {
						ui.Text(title).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent),
						))
						if meta != "" {
							ui.Text(meta).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim),
							))
						}
						if status != "" || hasRating {
							ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.GapX(6), s.GapY(4))).Children(func() {
								if status != "" {
									ui.Box().Style(s.Of(
										s.Padding(2, 8), s.Radius(iui.RadiusCapsule), s.Background(iui.RailActiveBg),
									)).Children(func() {
										ui.Text(status).Style(s.Of(
											s.Font(iui.FontSans), s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(iui.RailActiveInk),
										))
									})
								}
								if hasRating {
									ui.Row().Style(s.Of(
										s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(3),
										s.Padding(2, 8), s.Radius(iui.RadiusCapsule), s.Background(iui.PillBg),
									)).Children(func() {
										iui.FilledGlyphIcon(icons.MaterialStar).Element(12).Style(s.Of(s.Width(12), s.Height(12), s.TextColor(iui.Primary)))
										ui.Textf("%d/10", rating).Style(s.Of(
											s.Font(iui.FontSans), s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent),
										))
									})
								}
							})
						}
					})
				})

				ui.Box().Style(s.Of(
					s.Width(s.Fill), s.Padding(12, 14), s.Radius(iui.RadiusControl), s.Background(iui.Base200),
				)).Children(func() {
					ui.Text(note).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13.5), s.LineHeight(1.5), s.TextColor(iui.BaseContent),
					))
				})
			})
		})
	})
}

// ── Picker Dialog ──────────────────────────────────────────────────────────

func (es *embedStore) pickerDialog() {
	c := ui.Current()
	iui.Dialog(es.pickerOpen, iui.DialogOptions{
		Title:      locales.ChatComposerFeatures(),
		CloseLabel: locales.Close(),
		MaxWidth:   500,
		MaxHeight:  640,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(8, 16, 16, 16), s.Gap(12))).Children(func() {
			ui.Dynamic(func() {
				switch es.pickerKind.Get() {
				case "survey":
					es.surveyPickerContent(c)
				case "fund":
					es.fundPickerContent(c)
				case "location":
					es.locationPickerContent(c)
				case "calendar_event":
					es.calendarEventPickerContent()
				case "work_status":
					es.workStatusPickerContent()
				}
			})
		})
	})
}

func (es *embedStore) pickerTabBar(firstLabel, secondLabel string) {
	ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Gap(8))).Children(func() {
		filterChip(firstLabel, func() bool { return es.pickerTab.Get() == 0 }, func() { es.pickerTab.Set(0) })
		filterChip(secondLabel, func() bool { return es.pickerTab.Get() == 1 }, func() { es.pickerTab.Set(1) })
	})
}

func (es *embedStore) surveyPickerContent(c *ui.Context) {
	es.pickerTabBar(locales.EmbedSurveysRecent(), locales.SurveyCreate())

	ui.Dynamic(func() {
		if es.pickerTab.Get() == 1 {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(12), s.Padding(8, 0))).Children(func() {
				ui.Text(locales.SurveysEmptyHint()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Dim), s.LineHeight(1.45),
				))
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Justify(s.End))).Children(func() {
					btn := ui.ButtonBase().Label(locales.SurveyCreate()).Style(s.Of(
						s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
						s.Padding(8, 16), s.Radius(iui.RadiusCapsule),
						s.Background(iui.Primary), s.TextColor(iui.PrimaryContent),
						s.Hover(s.Background(iui.Primary.Alpha(0.9))), iui.ButtonMotion,
					))
					btn.OnClick(func() {
						es.pickerOpen.Set(false)
						es.app.openNewSurvey("")
					})
					btn.Children(func() {
						iui.GlyphIcon(icons.MaterialAddCircle).Element(16).Style(s.Of(s.Width(16), s.Height(16)))
						ui.Text(locales.SurveyCreate()).Style(s.Of(s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold)))
					})
				})
			})
			return
		}

		if es.pickerBusy.Get() {
			iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 3})
			return
		}
		if msg := es.pickerErr.Get(); msg != "" {
			iui.Note(iui.ToneDanger, msg)
			return
		}
		items := es.surveys.Get()
		if len(items) == 0 {
			iui.EmptyState(iui.EmptyStateOptions{
				Icon:  iui.GlyphIcon(icons.MaterialPoll),
				Title: locales.SurveysEmpty(),
			})
			return
		}
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
			for _, sv := range items {
				survey := sv
				title := strings.TrimSpace(survey.Title)
				if title == "" {
					title = locales.SurveyUntitledSurvey()
				}
				var previewParts []string
				for i, q := range survey.Questions {
					if i >= 3 {
						break
					}
					if t := strings.TrimSpace(q.Title); t != "" {
						previewParts = append(previewParts, t)
					}
				}
				btn := ui.ButtonBase().Label(title).Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
					s.Padding(10, 12), s.Radius(iui.RadiusControl), s.Background(iui.Base200),
					s.Hover(s.Background(iui.Base300)), cardMotion,
				))
				btn.OnClick(func() {
					es.pickAndClose(map[string]any{
						"type": "survey",
						"id":   survey.ID,
					})
				})
				btn.Children(func() {
					iui.GlyphIcon(icons.MaterialHowToVote).Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.Primary), s.NoShrink(true)))
					ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
						ui.Text(title).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
							s.TextColor(iui.BaseContent), s.SingleLine(true),
						))
						if len(previewParts) > 0 {
							ui.Text(strings.Join(previewParts, " · ")).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
							))
						}
					})
					iui.GlyphIcon(icons.MaterialChevronRight).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Faint), s.NoShrink(true)))
				})
			}
		})
	})
}

func (es *embedStore) fundPickerContent(c *ui.Context) {
	es.pickerTabBar(locales.EmbedFundsRecent(), locales.CreateFund())

	ui.Dynamic(func() {
		if es.pickerTab.Get() == 1 {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(10))).Children(func() {
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(8))).Children(func() {
					filterChip(locales.Fund(),
						func() bool { return es.fundCreateMode.Get() == "fund" },
						func() { es.fundCreateMode.Set("fund") })
					filterChip(locales.RaisingMode(),
						func() bool { return es.fundCreateMode.Get() == "raising" },
						func() { es.fundCreateMode.Set("raising") })
				})
				walletCurrencyChips(es.fundCreateCurr)
				walletField(es.fundCreateAmt, locales.FundAmount(), "10.00", false)
				walletField(es.fundCreateCount, locales.Recipients(), "1", false)
				walletField(es.fundCreateMsg, locales.PersonalMessage(), "", false)
				if msg := es.pickerErr.Get(); msg != "" {
					iui.Note(iui.ToneDanger, msg)
				}
				walletDialogFooter(locales.Cancel(), locales.CreateFund(), es.fundCreateBusy.Get(),
					func() { es.pickerOpen.Set(false) },
					func() { es.submitCreateFund(c) })
			})
			return
		}

		if es.pickerBusy.Get() {
			iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 3})
			return
		}
		if msg := es.pickerErr.Get(); msg != "" {
			iui.Note(iui.ToneDanger, msg)
			return
		}
		items := es.funds.Get()
		if len(items) == 0 {
			iui.EmptyState(iui.EmptyStateOptions{
				Icon:  iui.GlyphIcon(icons.MaterialCurrencyExchange),
				Title: locales.WalletEmptyFunds(),
			})
			return
		}
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
			for _, f := range items {
				fund := f
				short := accountQRCurrencyShort(fund.Currency)
				amountLine := fmt.Sprintf("%s %s", walletFormatAmount(fund.TotalAmount), short)
				if fund.IsRaising {
					amountLine = fmt.Sprintf("%s / %s %s",
						walletFormatAmount(fund.RaisedAmount), walletFormatAmount(fund.TargetAmount), short)
				}
				label := amountLine
				if msg := strings.TrimSpace(fund.Message); msg != "" {
					label = msg
				}
				btn := ui.ButtonBase().Label(label).Style(s.Of(
					s.Direction(s.Vertical), s.Align(s.Stretch), s.Width(s.Fill), s.Gap(4),
					s.Padding(10, 12), s.Radius(iui.RadiusControl), s.Background(iui.Base200),
					s.Hover(s.Background(iui.Base300)), cardMotion,
				))
				btn.OnClick(func() {
					es.pickAndClose(map[string]any{
						"type": "fund",
						"id":   fund.ID,
					})
				})
				btn.Children(func() {
					ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8))).Children(func() {
						iui.GlyphIcon(icons.MaterialCurrencyExchange).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Primary), s.NoShrink(true)))
						ui.Text(amountLine).Style(s.Of(
							s.Grow(1), s.MinWidth(0), s.Font(iui.FontSans), s.FontSize(14),
							s.FontWeight(s.Bold), s.TextColor(iui.Primary), s.SingleLine(true),
						))
						ui.Box().Style(s.Of(
							s.Padding(2, 8), s.Radius(iui.RadiusCapsule), s.Background(iui.PillBg),
						)).Children(func() {
							ui.Text(walletFundStatusLabel(fund.Status)).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(iui.Dim),
							))
						})
					})
					if msg := strings.TrimSpace(fund.Message); msg != "" {
						ui.Text(msg).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.BaseContent), s.SingleLine(true),
						))
					}
				})
			}
		})
	})
}

func (es *embedStore) locationPickerContent(c *ui.Context) {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(10))).Children(func() {
		// Search bar
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8))).Children(func() {
			ui.TextInput(es.locSearchQuery).
				Placeholder(locales.EmbedLocationSearchHint()).
				OnSubmit(func() { es.searchLocations(c) }).
				Style(s.Of(
					s.Grow(1), s.MinWidth(0), s.Height(38), s.Padding(8, 12),
					s.Radius(iui.RadiusControl), s.Background(iui.Base200), s.BorderWidth(0),
					s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.BaseContent),
				))
			searchBtn := iui.PillButton(locales.EmbedSearch(), iui.GlyphIcon(icons.MaterialSearch))
			searchBtn.OnClick(func() { es.searchLocations(c) })
		})

		ui.Dynamic(func() {
			if es.locSearchBusy.Get() {
				iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 2})
				return
			}
			results := es.locResults.Get()
			if len(results) == 0 {
				return
			}
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Gap(4), s.Padding(6),
				s.Radius(iui.RadiusControl), s.Background(iui.Base200),
			)).Children(func() {
				for _, r := range results {
					res := r
					title := res.Name
					if title == "" {
						title = res.DisplayName
					}
					row := ui.ButtonBase().Label(title).Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
						s.Padding(8, 10), s.Radius(iui.RadiusMark), s.Background(s.Transparent),
						s.Hover(s.Background(iui.Base300)), cardMotion,
					))
					row.OnClick(func() {
						if res.Name != "" {
							es.locPickName.Set(res.Name)
						}
						if res.Address != "" {
							es.locPickAddress.Set(res.Address)
						}
						es.locPickLat.Set(fmt.Sprintf("%.6f", res.Latitude))
						es.locPickLon.Set(fmt.Sprintf("%.6f", res.Longitude))
						es.locResults.Set(nil)
					})
					row.Children(func() {
						iui.GlyphIcon(icons.MaterialLocationOn).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Primary), s.NoShrink(true)))
						ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(1))).Children(func() {
							ui.Text(title).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
								s.TextColor(iui.BaseContent), s.SingleLine(true),
							))
							if res.Address != "" {
								ui.Text(res.Address).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim), s.SingleLine(true),
								))
							}
						})
					})
				}
			})
		})

		walletField(es.locPickName, locales.EmbedLocationNameHint(), locales.EmbedLocationNameHint(), false)
		walletField(es.locPickAddress, locales.EmbedLocationAddressHint(), locales.EmbedLocationAddressHint(), false)
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Gap(8))).Children(func() {
			ui.Box().Style(s.Of(s.Grow(1), s.MinWidth(0))).Children(func() {
				walletField(es.locPickLat, locales.EmbedLocationLatitude(), "25.0330", false)
			})
			ui.Box().Style(s.Of(s.Grow(1), s.MinWidth(0))).Children(func() {
				walletField(es.locPickLon, locales.EmbedLocationLongitude(), "121.5654", false)
			})
		})

		if msg := es.pickerErr.Get(); msg != "" {
			iui.Note(iui.ToneDanger, msg)
		}

		walletDialogFooter(locales.Cancel(), locales.Confirm(), false,
			func() { es.pickerOpen.Set(false) },
			es.confirmLocation)
	})
}

func (es *embedStore) calendarEventPickerContent() {
	if es.pickerBusy.Get() {
		iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 3})
		return
	}
	if msg := es.pickerErr.Get(); msg != "" {
		iui.Note(iui.ToneDanger, msg)
		return
	}
	items := es.calendarEvents.Get()
	if len(items) == 0 {
		iui.EmptyState(iui.EmptyStateOptions{
			Icon:  iui.GlyphIcon(icons.MaterialCalendarMonth),
			Title: locales.NoCalendarEvents(),
		})
		return
	}
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
		for _, ev := range items {
			event := ev
			btn := ui.ButtonBase().Label(event.Title).Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
				s.Padding(10, 12), s.Radius(iui.RadiusControl), s.Background(iui.Base200),
				s.Hover(s.Background(iui.Base300)), cardMotion,
			))
			btn.OnClick(func() {
				es.pickAndClose(map[string]any{
					"type": "calendar_event",
					"id":   event.ID,
				})
			})
			btn.Children(func() {
				ui.Box().Style(s.Of(
					s.Width(36), s.Height(36), s.Radius(18), s.Background(iui.RailActiveBg),
					s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
				)).Children(func() {
					iui.GlyphIcon(icons.MaterialCalendarMonth).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.RailActiveInk)))
				})
				ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
					ui.Text(event.Title).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
						s.TextColor(iui.BaseContent), s.SingleLine(true),
					))
					if !event.StartTime.IsZero() {
						ui.Text(event.StartTime.Format("2006/01/02")).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
						))
					}
					if desc := strings.TrimSpace(event.Description); desc != "" {
						ui.Text(desc).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
						))
					}
				})
				iui.GlyphIcon(icons.MaterialChevronRight).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Faint), s.NoShrink(true)))
			})
		}
	})
}

func (es *embedStore) workStatusPickerContent() {
	if es.pickerBusy.Get() {
		iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 3})
		return
	}
	if msg := es.pickerErr.Get(); msg != "" {
		iui.Note(iui.ToneDanger, msg)
		return
	}
	cols := es.pulsarCols.Get()
	type shelf struct {
		col   network.PulsarCollection
		items []network.PulsarCollectionItem
	}
	var shelves []shelf
	for _, col := range cols {
		var items []network.PulsarCollectionItem
		for _, it := range col.Items {
			if strings.TrimSpace(it.Status) != "" || it.Rating != nil || strings.TrimSpace(it.Note) != "" {
				items = append(items, it)
			}
		}
		if len(items) > 0 {
			shelves = append(shelves, shelf{col: col, items: items})
		}
	}
	if len(shelves) == 0 {
		iui.EmptyState(iui.EmptyStateOptions{
			Icon:  iui.GlyphIcon(icons.MaterialChecklist),
			Title: locales.PulsarWorkStatusesEmpty(),
		})
		return
	}
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(10))).Children(func() {
		for _, sh := range shelves {
			col := sh.col
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(6))).Children(func() {
				pulsarDomainIcon(col.Domain).Element(15).Style(s.Of(s.Width(15), s.Height(15), s.TextColor(iui.Primary)))
				ui.Text(col.Name).Style(s.Of(
					s.Grow(1), s.MinWidth(0), s.Font(iui.FontSans), s.FontSize(13),
					s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent), s.SingleLine(true),
				))
				ui.Textf("%d", len(sh.items)).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Faint),
				))
			})
			for _, it := range sh.items {
				item := it
				title := item.DisplayTitle()
				subtitle := strings.TrimSpace(item.DisplaySubtitle())
				btn := ui.ButtonBase().Label(title).Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
					s.Padding(10, 12), s.Radius(iui.RadiusControl), s.Background(iui.Base200),
					s.Hover(s.Background(iui.Base300)), cardMotion,
				))
				btn.OnClick(func() {
					es.pickAndClose(buildWorkStatusEmbed(col, item, es.app.session.server))
				})
				btn.Children(func() {
					ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(3))).Children(func() {
						ui.Text(title).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
							s.TextColor(iui.BaseContent), s.SingleLine(true),
						))
						if subtitle != "" {
							ui.Text(subtitle).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
							))
						}
						if item.Status != "" || item.Rating != nil {
							ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6))).Children(func() {
								if item.Status != "" {
									ui.Box().Style(s.Of(
										s.Padding(2, 8), s.Radius(iui.RadiusCapsule), s.Background(iui.RailActiveBg),
									)).Children(func() {
										ui.Text(item.Status).Style(s.Of(
											s.Font(iui.FontSans), s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(iui.RailActiveInk),
										))
									})
								}
								if item.Rating != nil {
									ui.Textf("★ %d/10", *item.Rating).Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(iui.Primary),
									))
								}
							})
						}
					})
					iui.GlyphIcon(icons.MaterialChevronRight).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Faint), s.NoShrink(true)))
				})
			}
		}
	})
}
