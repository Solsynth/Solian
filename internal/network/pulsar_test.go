package network

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestClientPulsarShelvesAndFavourites(t *testing.T) {
	type call struct {
		method string
		uri    string
		body   string
	}
	var calls []call
	record := func(r *http.Request) string {
		raw, _ := io.ReadAll(r.Body)
		body := strings.TrimSpace(string(raw))
		calls = append(calls, call{method: r.Method, uri: r.URL.RequestURI(), body: body})
		if got := r.Header.Get("Authorization"); got != "Bearer tok" {
			t.Errorf("%s %s authorization = %q", r.Method, r.URL.Path, got)
		}
		return body
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		record(r)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/pulsar/collections" && r.Method == http.MethodGet:
			if got := r.URL.Query().Get("take"); got != "50" {
				t.Errorf("collections take = %q, want default 50", got)
			}
			if got := r.URL.Query().Get("domain"); got != "anime" {
				t.Errorf("collections domain = %q", got)
			}
			w.Header().Set("X-Total", "2")
			fmt.Fprint(w, `[{"id":"c1","account_id":"a1","domain":"anime","kind":"watchlist","name":"Winter","is_public":true},{"id":"c2","account_id":"a1","domain":"anime","kind":"playlist","name":"OPs","is_public":false}]`)
		case r.URL.Path == "/pulsar/collections/defaults" && r.Method == http.MethodGet:
			if got := r.URL.Query().Get("domain"); got != "literature" {
				t.Errorf("defaults domain = %q", got)
			}
			fmt.Fprint(w, `[{"id":"d1","domain":"literature","kind":"reading","name":"Reading List","is_public":true}]`)
		case r.URL.Path == "/pulsar/collections/c1" && r.Method == http.MethodGet:
			fmt.Fprint(w, `{"id":"c1","account_id":"a1","domain":"anime","kind":"watchlist","name":"Winter","description":"Seasonals","is_public":true,"items":[{"id":"i1","collection_id":"c1","catalog_id":"cat1","position":1,"status":"watching","progress":3,"volume_progress":1,"rating":9,"note":"good","catalog_item":{"id":"cat1","domain":"anime","title":"Frieren","subtitle":"Madhouse","artwork_url":"https://cdn.example/f.png"}}]}`)
		case r.URL.Path == "/pulsar/collections" && r.Method == http.MethodPost:
			fmt.Fprint(w, `{"id":"c3","account_id":"a1","domain":"gaming","kind":"backlog","name":"Backlog","description":"Later","is_public":false,"artwork_url":"https://cdn.example/b.png"}`)
		case r.URL.Path == "/pulsar/collections/c1" && r.Method == http.MethodPut:
			fmt.Fprint(w, `{"id":"c1","account_id":"a1","domain":"anime","kind":"watchlist","name":"Spring","description":"","is_public":false}`)
		case r.URL.Path == "/pulsar/collections/c1" && r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/pulsar/collections/c1/items" && r.Method == http.MethodPost:
			fmt.Fprint(w, `{"id":"i2","collection_id":"c1","catalog_id":"cat2","position":0,"status":"completed","rating":8,"progress":12,"catalog_item":{"id":"cat2","domain":"anime","title":"Dungeon Meshi"}}`)
		case r.URL.Path == "/pulsar/collections/c1/items/i1" && r.Method == http.MethodPatch:
			fmt.Fprint(w, `{"id":"i1","collection_id":"c1","status":"completed","progress":28,"volume_progress":7,"rating":10,"note":"done","catalog_item":{"id":"cat1","domain":"anime","title":"Frieren"}}`)
		case r.URL.Path == "/pulsar/collections/c1/items/i1" && r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/pulsar/collections/favourites" && r.Method == http.MethodGet:
			if got := r.URL.Query().Get("domain"); got != "music" {
				t.Errorf("favourites domain = %q", got)
			}
			fmt.Fprint(w, `{"id":"f1","kind":"favorites","items":[{"id":"fi1","collection_id":"f1","catalog_id":"song1","kind":"track","catalog_item":{"id":"song1","domain":"music","title":"Blue","subtitle":"Yoko"}}],"total":1}`)
		case r.URL.Path == "/pulsar/collections/favourites" && r.Method == http.MethodPut:
			if got := r.URL.Query().Get("domain"); got != "music" {
				t.Errorf("set favourite domain = %q", got)
			}
			fmt.Fprint(w, `{"id":"fi2","collection_id":"f1","catalog_id":"song2","kind":"album","catalog_item":{"id":"song2","domain":"music","title":"Album"}}`)
		case r.URL.Path == "/pulsar/collections/favourites/song1" && r.Method == http.MethodDelete:
			if got := r.URL.Query().Get("domain"); got != "music" {
				t.Errorf("unset favourite domain = %q", got)
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.RequestURI())
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	c.SetToken("tok")
	ctx := context.Background()

	collections, total, err := c.ListPulsarCollections(ctx, PulsarCollectionQuery{Domain: "anime", Take: 0})
	if err != nil || len(collections) != 2 || total != 2 || collections[0].Name != "Winter" || collections[1].IsPublic {
		t.Fatalf("ListPulsarCollections = %+v total %d err %v", collections, total, err)
	}

	defaults, err := c.ListPulsarDefaultCollections(ctx, "literature")
	if err != nil || len(defaults) != 1 || defaults[0].Kind != PulsarKindReading {
		t.Fatalf("ListPulsarDefaultCollections = %+v, %v", defaults, err)
	}

	full, err := c.GetPulsarCollection(ctx, "c1")
	if err != nil || len(full.Items) != 1 {
		t.Fatalf("GetPulsarCollection = %+v, %v", full, err)
	}
	item := full.Items[0]
	if item.Status != PulsarStatusWatching || item.Progress == nil || *item.Progress != 3 || item.VolumeProgress == nil || *item.VolumeProgress != 1 ||
		item.Rating == nil || *item.Rating != 9 || item.DisplayTitle() != "Frieren" || item.DisplaySubtitle() != "Madhouse" ||
		item.DisplayArtwork() != "https://cdn.example/f.png" || item.DisplayDomain() != PulsarDomainAnime {
		t.Fatalf("collection item decoded wrong: %+v", item)
	}

	isPublic := false
	created, err := c.CreatePulsarCollection(ctx, PulsarCollectionInput{
		Name: " Backlog ", Domain: PulsarDomainGaming, Kind: PulsarKindBacklog,
		Description: "Later", IsPublic: &isPublic, ArtworkURL: "https://cdn.example/b.png",
	})
	if err != nil || created.ID != "c3" || created.IsPublic {
		t.Fatalf("CreatePulsarCollection = %+v, %v", created, err)
	}
	var createBody map[string]any
	if err := json.Unmarshal([]byte(calls[len(calls)-1].body), &createBody); err != nil {
		t.Fatalf("create body: %v (%q)", err, calls[len(calls)-1].body)
	}
	if createBody["name"] != "Backlog" || createBody["domain"] != "gaming" || createBody["kind"] != "backlog" ||
		createBody["description"] != "Later" || createBody["is_public"] != false || createBody["artwork_url"] != "https://cdn.example/b.png" {
		t.Fatalf("create payload = %v", createBody)
	}

	empty := ""
	public := true
	updated, err := c.UpdatePulsarCollection(ctx, "c1", PulsarCollectionUpdate{Name: "Spring", Description: &empty, IsPublic: &public})
	if err != nil || updated.Name != "Spring" || updated.IsPublic {
		t.Fatalf("UpdatePulsarCollection = %+v, %v", updated, err)
	}
	var updateBody map[string]any
	if err := json.Unmarshal([]byte(calls[len(calls)-1].body), &updateBody); err != nil {
		t.Fatalf("update body: %v", err)
	}
	if updateBody["name"] != "Spring" || updateBody["description"] != "" || updateBody["is_public"] != true {
		t.Fatalf("update payload = %v", updateBody)
	}
	if _, has := updateBody["artwork_url"]; has {
		t.Errorf("nil artwork_url should be omitted: %v", updateBody)
	}

	if err := c.DeletePulsarCollection(ctx, "c1"); err != nil {
		t.Fatalf("DeletePulsarCollection: %v", err)
	}

	progress := 12
	rating := 8
	added, err := c.AddPulsarCollectionItem(ctx, "c1", PulsarCollectionItemInput{
		CatalogID: "cat2", Title: "ignored inline", Status: PulsarStatusCompleted, Rating: &rating, Progress: &progress, Note: "note",
	})
	if err != nil || added.ID != "i2" || added.Status != PulsarStatusCompleted || added.Progress == nil || *added.Progress != 12 {
		t.Fatalf("AddPulsarCollectionItem = %+v, %v", added, err)
	}
	var addBody map[string]any
	if err := json.Unmarshal([]byte(calls[len(calls)-1].body), &addBody); err != nil {
		t.Fatalf("add body: %v", err)
	}
	if addBody["catalog_id"] != "cat2" || addBody["status"] != "completed" || addBody["rating"] != float64(8) ||
		addBody["progress"] != float64(12) || addBody["note"] != "note" {
		t.Fatalf("add item payload = %v", addBody)
	}
	if _, has := addBody["volume_progress"]; has {
		t.Errorf("nil volume_progress should be omitted: %v", addBody)
	}

	note := "done"
	status := PulsarStatusCompleted
	vol := 7
	chapter := 28
	score := 10
	patched, err := c.UpdatePulsarCollectionItem(ctx, "c1", "i1", PulsarCollectionItemUpdate{
		Note: &note, Rating: &score, Status: &status, Progress: &chapter, VolumeProgress: &vol,
	})
	if err != nil || patched.Status != PulsarStatusCompleted || patched.VolumeProgress == nil || *patched.VolumeProgress != 7 {
		t.Fatalf("UpdatePulsarCollectionItem = %+v, %v", patched, err)
	}
	var patchBody map[string]any
	if err := json.Unmarshal([]byte(calls[len(calls)-1].body), &patchBody); err != nil {
		t.Fatalf("patch body: %v", err)
	}
	if patchBody["note"] != "done" || patchBody["rating"] != float64(10) || patchBody["status"] != "completed" ||
		patchBody["progress"] != float64(28) || patchBody["volume_progress"] != float64(7) {
		t.Fatalf("patch item payload = %v", patchBody)
	}

	if err := c.RemovePulsarCollectionItem(ctx, "c1", "i1"); err != nil {
		t.Fatalf("RemovePulsarCollectionItem: %v", err)
	}

	favs, err := c.ListPulsarFavourites(ctx, "music")
	if err != nil || len(favs) != 1 || favs[0].ID != "fi1" || favs[0].Kind != PulsarFavouriteTrack || favs[0].DisplayTitle() != "Blue" {
		t.Fatalf("ListPulsarFavourites = %+v, %v", favs, err)
	}

	fav, err := c.SetPulsarFavourite(ctx, PulsarFavouriteInput{Domain: "music", CatalogID: "song2", Kind: PulsarFavouriteAlbum})
	if err != nil || fav.ID != "fi2" || fav.Kind != PulsarFavouriteAlbum {
		t.Fatalf("SetPulsarFavourite = %+v, %v", fav, err)
	}
	var favBody map[string]any
	if err := json.Unmarshal([]byte(calls[len(calls)-1].body), &favBody); err != nil {
		t.Fatalf("favourite body: %v", err)
	}
	if favBody["catalog_id"] != "song2" || favBody["kind"] != "album" {
		t.Fatalf("favourite payload = %v", favBody)
	}

	if err := c.UnsetPulsarFavourite(ctx, "music", "song1"); err != nil {
		t.Fatalf("UnsetPulsarFavourite: %v", err)
	}
}

func TestClientPulsarFavouritesAndDefaultsTolerate404(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	c.SetToken("tok")
	ctx := context.Background()

	if favs, err := c.ListPulsarFavourites(ctx, ""); err != nil || favs != nil {
		t.Fatalf("ListPulsarFavourites 404 = %+v, %v", favs, err)
	}
	if defaults, err := c.ListPulsarDefaultCollections(ctx, "literature"); err != nil || defaults != nil {
		t.Fatalf("ListPulsarDefaultCollections 404 = %+v, %v", defaults, err)
	}
	if now, err := c.ListPulsarUserNowPlaying(ctx, "nobody"); err != nil || now != nil {
		t.Fatalf("ListPulsarUserNowPlaying 404 = %+v, %v", now, err)
	}
	if hist, total, err := c.ListPulsarUserHistory(ctx, "nobody", "", 0, 10); err != nil || hist != nil || total != 0 {
		t.Fatalf("ListPulsarUserHistory 404 = %+v %d, %v", hist, total, err)
	}
	if stats, err := c.GetPulsarUserStats(ctx, "nobody", ""); err != nil || stats != nil {
		t.Fatalf("GetPulsarUserStats 404 = %+v, %v", stats, err)
	}
	if review, err := c.GetPulsarMyReview(ctx, "cat1"); err != nil || review != nil {
		t.Fatalf("GetPulsarMyReview 404 = %+v, %v", review, err)
	}
	if stats, err := c.GetPulsarReviewStats(ctx, "cat1"); err != nil || stats.Count != 0 {
		t.Fatalf("GetPulsarReviewStats 404 = %+v, %v", stats, err)
	}
	if shelves, err := c.ListPulsarUserShelves(ctx, "nobody"); err != nil || shelves != nil {
		t.Fatalf("ListPulsarUserShelves 404 = %+v, %v", shelves, err)
	}
}

func TestClientPulsarActivityAndProfile(t *testing.T) {
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.RequestURI())
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/pulsar/users/icat/shelves" && r.Method == http.MethodGet:
			fmt.Fprint(w, `[{"id":"c9","domain":"anime","kind":"watchlist","name":"Public shelf","is_public":true,"items":[{"id":"i9","collection_id":"c9","status":"watching","catalog_item":{"id":"cat9","domain":"anime","title":"Mushishi"}}]}]`)
		case r.URL.Path == "/pulsar/users/icat/collections" && r.Method == http.MethodGet:
			if r.URL.Query().Get("domain") != "anime" || r.URL.Query().Get("kind") != "watchlist" {
				t.Errorf("user collections query = %q", r.URL.RawQuery)
			}
			fmt.Fprint(w, `[{"id":"c9","domain":"anime","kind":"watchlist","name":"Public shelf","is_public":true}]`)
		case r.URL.Path == "/pulsar/users/icat/favourites" && r.Method == http.MethodGet:
			fmt.Fprint(w, `{"id":"f9","kind":"favorites","items":[{"id":"fi9","collection_id":"f9","catalog_id":"cat9","catalog_item":{"id":"cat9","domain":"music","title":"Song"}}],"total":1}`)
		case r.URL.Path == "/pulsar/history" && r.Method == http.MethodGet:
			if got := r.URL.Query().Get("domain"); got != "music" {
				t.Errorf("history domain = %q", got)
			}
			if got := r.URL.Query().Get("take"); got != "10" {
				t.Errorf("history take = %q", got)
			}
			w.Header().Set("X-Total", "1")
			fmt.Fprint(w, `[{"id":"s1","account_id":"a1","catalog_id":"cat9","domain":"music","client_name":"Solian","title":"Song","subtitle":"Artist","listened_seconds":120,"duration_seconds":180,"played_at":"2027-01-01T10:00:00Z","catalog_item":{"id":"cat9","domain":"music","title":"Song"}}]`)
		case r.URL.Path == "/pulsar/users/icat/history" && r.Method == http.MethodGet:
			w.Header().Set("X-Total", "1")
			fmt.Fprint(w, `[{"id":"s2","account_id":"a1","domain":"anime","client_name":"Solian","title":"Episode","played_at":"2027-01-01T10:00:00Z"}]`)
		case r.URL.Path == "/pulsar/stats" && r.Method == http.MethodGet:
			fmt.Fprint(w, `{"account_id":"a1","total_scrobbles":12,"total_seconds":3600,"top_items":[{"name":"Song","subtitle":"Artist","count":5,"seconds":900,"artwork_url":"https://cdn.example/s.png"}],"top_creators":[{"name":"Artist","count":5,"seconds":900}],"domain_breakdown":{"music":10,"anime":2},"days_active":4,"most_active_day":{"name":"2027-01-01","count":6}}`)
		case r.URL.Path == "/pulsar/users/icat/stats" && r.Method == http.MethodGet:
			fmt.Fprint(w, `{"account_id":"a1","total_scrobbles":3,"total_seconds":600,"days_active":2}`)
		case r.URL.Path == "/pulsar/sessions/active" && r.Method == http.MethodGet:
			fmt.Fprint(w, `[{"id":"ses1","account_id":"a1","catalog_id":"cat9","domain":"music","manual_id":"default","title":"Song","subtitle":"Artist","artwork_url":"https://cdn.example/s.png","progress_seconds":30,"duration_seconds":180,"is_paused":false,"lease_minutes":5,"catalog_item":{"id":"cat9","domain":"music","title":"Song"}}]`)
		case r.URL.Path == "/pulsar/users/icat/now-playing" && r.Method == http.MethodGet:
			fmt.Fprint(w, `[{"id":"ses2","account_id":"a1","domain":"music","manual_id":"default","title":"Other song"}]`)
		case r.URL.Path == "/pulsar/scrobbles" && r.Method == http.MethodPost:
			w.WriteHeader(http.StatusCreated)
			fmt.Fprint(w, `[{"id":"s3"}]`)
		case r.URL.Path == "/pulsar/scrobbles/s1" && r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.RequestURI())
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	c.SetToken("tok")
	ctx := context.Background()

	shelves, err := c.ListPulsarUserShelves(ctx, "icat")
	if err != nil || len(shelves) != 1 || len(shelves[0].Items) != 1 || shelves[0].Items[0].DisplayTitle() != "Mushishi" {
		t.Fatalf("ListPulsarUserShelves = %+v, %v", shelves, err)
	}
	userCols, total, err := c.ListPulsarUserCollections(ctx, "icat", "anime", "watchlist", 0, 0)
	if err != nil || len(userCols) != 1 || total != 0 {
		t.Fatalf("ListPulsarUserCollections = %+v total %d, %v", userCols, total, err)
	}
	userFavs, err := c.ListPulsarUserFavourites(ctx, "icat", "")
	if err != nil || len(userFavs) != 1 || userFavs[0].DisplayTitle() != "Song" {
		t.Fatalf("ListPulsarUserFavourites = %+v, %v", userFavs, err)
	}

	history, total, err := c.ListPulsarMyHistory(ctx, "music", 0, 10)
	if err != nil || len(history) != 1 || total != 1 || history[0].Title != "Song" || history[0].CatalogItem == nil ||
		history[0].ListenedSeconds != 120 || history[0].PlayedAt.IsZero() {
		t.Fatalf("ListPulsarMyHistory = %+v total %d, %v", history, total, err)
	}
	userHist, _, err := c.ListPulsarUserHistory(ctx, "icat", "", 0, 20)
	if err != nil || len(userHist) != 1 || userHist[0].Title != "Episode" {
		t.Fatalf("ListPulsarUserHistory = %+v, %v", userHist, err)
	}

	stats, err := c.GetPulsarMyStats(ctx, "")
	if err != nil || stats == nil || stats.TotalScrobbles != 12 || stats.TotalSeconds != 3600 || stats.DaysActive != 4 ||
		stats.DomainBreakdown["music"] != 10 || len(stats.TopItems) != 1 || stats.TopItems[0].Name != "Song" ||
		stats.TopItems[0].ArtworkURL != "https://cdn.example/s.png" || len(stats.TopCreators) != 1 ||
		stats.MostProductive == nil || stats.MostProductive.Count != 6 {
		t.Fatalf("GetPulsarMyStats = %+v, %v", stats, err)
	}
	userStats, err := c.GetPulsarUserStats(ctx, "icat", "")
	if err != nil || userStats == nil || userStats.TotalScrobbles != 3 {
		t.Fatalf("GetPulsarUserStats = %+v, %v", userStats, err)
	}

	active, err := c.ListPulsarActiveSessions(ctx)
	if err != nil || len(active) != 1 || active[0].Title != "Song" || active[0].ProgressSeconds != 30 || active[0].CatalogItem == nil {
		t.Fatalf("ListPulsarActiveSessions = %+v, %v", active, err)
	}
	now, err := c.ListPulsarUserNowPlaying(ctx, "icat")
	if err != nil || len(now) != 1 || now[0].Title != "Other song" {
		t.Fatalf("ListPulsarUserNowPlaying = %+v, %v", now, err)
	}

	if err := c.SubmitPulsarScrobble(ctx, PulsarScrobbleInput{
		Domain: "music", Title: " Song ", Subtitle: "Artist", ListenedSeconds: 180, DurationSeconds: 200, CatalogID: "cat9",
	}); err != nil {
		t.Fatalf("SubmitPulsarScrobble: %v", err)
	}
	raw := calls[len(calls)-1]
	if !strings.HasPrefix(raw, "POST /pulsar/scrobbles") {
		t.Fatalf("last call = %q", raw)
	}
	if err := c.DeletePulsarScrobble(ctx, "s1"); err != nil {
		t.Fatalf("DeletePulsarScrobble: %v", err)
	}
}

func TestClientPulsarSubmitScrobbleBody(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/pulsar/scrobbles" || r.Method != http.MethodPost {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		w.WriteHeader(http.StatusCreated)
		fmt.Fprint(w, `[]`)
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	c.SetToken("tok")
	if err := c.SubmitPulsarScrobble(context.Background(), PulsarScrobbleInput{
		Domain: "gaming", Title: " Hades ", Subtitle: "Supergiant", Caption: "Run 12",
		ListenedSeconds: 1800, DurationSeconds: 3600,
	}); err != nil {
		t.Fatalf("SubmitPulsarScrobble: %v", err)
	}
	entries, _ := body["scrobbles"].([]any)
	if len(entries) != 1 {
		t.Fatalf("scrobbles = %v", body)
	}
	entry, _ := entries[0].(map[string]any)
	if entry["title"] != "Hades" || entry["domain"] != "gaming" || entry["client_name"] != "Solian" ||
		entry["subtitle"] != "Supergiant" || entry["caption"] != "Run 12" ||
		entry["listened_seconds"] != float64(1800) || entry["duration_seconds"] != float64(3600) {
		t.Fatalf("scrobble entry = %v", entry)
	}
	for _, key := range []string{"catalog_id", "urn", "artwork_url"} {
		if _, has := entry[key]; has {
			t.Errorf("empty %s should be omitted: %v", key, entry)
		}
	}
}

func TestClientPulsarCatalogReviewsAndBangumi(t *testing.T) {
	var calls []string
	var lastBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		lastBody = strings.TrimSpace(string(raw))
		calls = append(calls, r.Method+" "+r.URL.RequestURI())
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/pulsar/catalog/cat1" && r.Method == http.MethodGet:
			fmt.Fprint(w, `{"id":"cat1","domain":"anime","provider":"anilist","provider_key":"pk1","title":"Frieren","subtitle":"Madhouse","caption":"Season 1","description":"Journey","artwork_url":"https://cdn.example/f.png","duration_seconds":1440,"release_date":"2023-09-29"}`)
		case r.URL.Path == "/pulsar/catalog" && r.Method == http.MethodGet:
			if got := r.URL.Query().Get("q"); got != "frieren" {
				t.Errorf("catalog q = %q", got)
			}
			if got := r.URL.Query().Get("domain"); got != "anime" {
				t.Errorf("catalog domain = %q", got)
			}
			w.Header().Set("X-Total", "1")
			fmt.Fprint(w, `[{"id":"cat1","domain":"anime","provider":"anilist","title":"Frieren"}]`)
		case r.URL.Path == "/pulsar/reviews/stats" && r.Method == http.MethodGet:
			if got := r.URL.Query().Get("catalog_id"); got != "cat1" {
				t.Errorf("review stats catalog_id = %q", got)
			}
			fmt.Fprint(w, `{"average":8.5,"count":4,"review_count":5,"distribution":{"8":3,"10":1},"status_counts":{"watching":2,"completed":7},"tracker_count":9,"scrobble_count":20}`)
		case r.URL.Path == "/pulsar/reviews" && r.Method == http.MethodGet:
			if got := r.URL.Query().Get("catalog_id"); got != "cat1" {
				t.Errorf("reviews catalog_id = %q", got)
			}
			if got := r.URL.Query().Get("friends_only"); got != "true" {
				t.Errorf("reviews friends_only = %q", got)
			}
			w.Header().Set("X-Total", "1")
			fmt.Fprint(w, `[{"id":"r1","account_id":"a1","catalog_id":"cat1","rating":9,"body":"Great","created_at":"2027-01-01T00:00:00Z"}]`)
		case r.URL.Path == "/pulsar/reviews/me" && r.Method == http.MethodGet:
			fmt.Fprint(w, `{"id":"r2","account_id":"a1","catalog_id":"cat1","rating":10,"body":"Mine"}`)
		case r.URL.Path == "/pulsar/reviews" && r.Method == http.MethodPut:
			fmt.Fprint(w, `{"id":"r3","account_id":"a1","catalog_id":"cat1","rating":8,"body":"Good"}`)
		case r.URL.Path == "/pulsar/reviews/r3" && r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/pulsar/bangumi/connection" && r.Method == http.MethodGet:
			fmt.Fprint(w, `{"linked":true,"configured":true,"provider":"bangumi","remote_user_id":"42","remote_username":"icat","nickname":"iCat","sync_enabled":true,"conflict_policy":"remote","last_synced_at":"2027-01-01T10:00:00Z","collections":[{"domain":"anime","collection_id":"c1","name":"在看","scope":"watching","items":2}]}`)
		case r.URL.Path == "/pulsar/bangumi/connection" && r.Method == http.MethodPatch:
			fmt.Fprint(w, `{"linked":true,"configured":true,"provider":"bangumi","sync_enabled":false,"conflict_policy":"local","collections":[]}`)
		case r.URL.Path == "/pulsar/bangumi/sync" && r.Method == http.MethodPost:
			fmt.Fprint(w, `{"pulled":2,"pushed":1,"removed":0,"conflicts":1,"skipped":3,"failed":0,"collections":[]}`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.RequestURI())
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	c.SetToken("tok")
	ctx := context.Background()

	work, err := c.GetPulsarCatalogItem(ctx, "cat1")
	if err != nil || work.Title != "Frieren" || work.Subtitle != "Madhouse" || work.Caption != "Season 1" || work.Description != "Journey" ||
		work.ArtworkURL != "https://cdn.example/f.png" || work.DurationSeconds != 1440 || work.ReleaseDate != "2023-09-29" ||
		work.Provider != "anilist" || work.ProviderKey != "pk1" {
		t.Fatalf("GetPulsarCatalogItem = %+v, %v", work, err)
	}

	found, total, err := c.SearchPulsarCatalog(ctx, PulsarCatalogQuery{Query: "frieren", Domain: "anime"})
	if err != nil || len(found) != 1 || total != 1 || found[0].ID != "cat1" {
		t.Fatalf("SearchPulsarCatalog = %+v total %d, %v", found, total, err)
	}

	stats, err := c.GetPulsarReviewStats(ctx, "cat1")
	if err != nil || stats.Average != 8.5 || stats.Count != 4 || stats.ReviewCount != 5 || stats.Distribution[8] != 3 ||
		stats.Distribution[10] != 1 || stats.StatusCounts["completed"] != 7 || stats.TrackerCount != 9 || stats.ScrobbleCount != 20 {
		t.Fatalf("GetPulsarReviewStats = %+v, %v", stats, err)
	}

	reviews, total, err := c.ListPulsarReviews(ctx, PulsarReviewQuery{CatalogID: "cat1", FriendsOnly: true})
	if err != nil || len(reviews) != 1 || total != 1 || reviews[0].ID != "r1" || reviews[0].Rating == nil || *reviews[0].Rating != 9 ||
		reviews[0].Body != "Great" || reviews[0].CreatedAt == nil {
		t.Fatalf("ListPulsarReviews = %+v total %d, %v", reviews, total, err)
	}

	mine, err := c.GetPulsarMyReview(ctx, "cat1")
	if err != nil || mine == nil || mine.ID != "r2" || mine.Rating == nil || *mine.Rating != 10 || mine.Body != "Mine" {
		t.Fatalf("GetPulsarMyReview = %+v, %v", mine, err)
	}

	rating := 8
	body := " Good "
	saved, err := c.SetPulsarReview(ctx, PulsarReviewInput{CatalogID: "cat1", Rating: &rating, Body: &body})
	if err != nil || saved.ID != "r3" || saved.Rating == nil || *saved.Rating != 8 || saved.Body != "Good" {
		t.Fatalf("SetPulsarReview = %+v, %v", saved, err)
	}
	var reviewBody map[string]any
	if err := json.Unmarshal([]byte(lastBody), &reviewBody); err != nil {
		t.Fatalf("review body: %v (%q)", err, lastBody)
	}
	if reviewBody["catalog_id"] != "cat1" || reviewBody["rating"] != float64(8) || reviewBody["body"] != "Good" {
		t.Fatalf("review payload = %v", reviewBody)
	}

	if err := c.DeletePulsarReview(ctx, "r3"); err != nil {
		t.Fatalf("DeletePulsarReview: %v", err)
	}

	conn, err := c.GetPulsarBangumiConnection(ctx)
	if err != nil || !conn.Linked || !conn.Configured || conn.Provider != "bangumi" || conn.RemoteUsername != "icat" ||
		conn.Nickname != "iCat" || !conn.SyncEnabled || conn.ConflictPolicy != "remote" || conn.LastSyncedAt == nil ||
		len(conn.Collections) != 1 || conn.Collections[0].Domain != "anime" || conn.Collections[0].Items != 2 {
		t.Fatalf("GetPulsarBangumiConnection = %+v, %v", conn, err)
	}

	enabled := false
	policy := " LOCAL "
	updated, err := c.UpdatePulsarBangumiConnection(ctx, PulsarBangumiUpdate{SyncEnabled: &enabled, ConflictPolicy: &policy})
	if err != nil || updated.SyncEnabled || updated.ConflictPolicy != "local" {
		t.Fatalf("UpdatePulsarBangumiConnection = %+v, %v", updated, err)
	}
	var connBody map[string]any
	if err := json.Unmarshal([]byte(lastBody), &connBody); err != nil {
		t.Fatalf("bangumi body: %v", err)
	}
	if connBody["sync_enabled"] != false || connBody["conflict_policy"] != "local" {
		t.Fatalf("bangumi update payload = %v", connBody)
	}

	result, err := c.SyncPulsarBangumi(ctx)
	if err != nil || result.Pulled != 2 || result.Pushed != 1 || result.Conflicts != 1 || result.Skipped != 3 {
		t.Fatalf("SyncPulsarBangumi = %+v, %v", result, err)
	}
}

func TestClientPulsarReviewWithoutBodyOmitsBody(t *testing.T) {
	var raw string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		raw = strings.TrimSpace(string(b))
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"id":"r1","catalog_id":"cat1","rating":7}`)
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	c.SetToken("tok")
	rating := 7
	if _, err := c.SetPulsarReview(context.Background(), PulsarReviewInput{CatalogID: "cat1", Rating: &rating}); err != nil {
		t.Fatalf("SetPulsarReview: %v", err)
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		t.Fatalf("payload: %v", err)
	}
	if _, has := payload["body"]; has {
		t.Errorf("omitted body should not be sent: %v", payload)
	}
	if payload["rating"] != float64(7) {
		t.Errorf("rating = %v", payload["rating"])
	}
}
