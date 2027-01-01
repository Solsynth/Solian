package network

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestClientProgressionEndpoints(t *testing.T) {
	var paths []string
	var lastQuery, lastMethod, lastBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		lastQuery = r.URL.RawQuery
		lastMethod = r.Method
		raw, _ := io.ReadAll(r.Body)
		lastBody = string(raw)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/stargate/accounts/me/progression/achievements":
			if r.URL.Query().Get("query") != "" {
				w.Write([]byte(`[]`))
				return
			}
			w.Write([]byte(`[{"identifier":"first","title":"First","summary":"Once","icon":"ink","target_count":1,"progress_count":1,"is_completed":true,"reward":{"experience":50,"source_points":10,"badge":{"type":"t","label":"L"}}}]`))
		case "/stargate/accounts/me/progression/achievements/stats":
			w.Write([]byte(`{"total_count":10,"completed_count":4,"hidden_total_count":2,"hidden_completed_count":1,"completion_percentage":40}`))
		case "/stargate/accounts/me/progression/quests":
			w.Write([]byte(`[{"identifier":"q1","title":"Quest","period_key":"p","next_reset_at":"2027-01-02T00:00:00Z","schedule":{"repeatability":"daily"},"target_count":3,"progress_count":1}]`))
		case "/stargate/accounts/me/progression/grants":
			w.Header().Set("X-Total", "1")
			w.Write([]byte(`[{"id":"g1","definition_type":"achievement","definition_title":"First","reward":{"experience":50},"created_at":"2027-01-01T00:00:00Z"}]`))
		case "/stargate/accounts/me/badges/b1/active":
			w.WriteHeader(http.StatusOK)
		case "/.well-known/badges":
			w.Write([]byte(`{"badges":[{"identifier":"p1","label":"Label","color":"#fff","icon":"draw"}]}`))
		case "/stargate/accounts/me/leveling":
			w.Header().Set("X-Total", "2")
			w.Write([]byte(`[{"id":"e1","delta":50,"reason":"Posted","reason_type":"post","bonus_multiplier":1.5,"created_at":"2027-01-01T00:00:00Z"}]`))
		case "/stargate/accounts/me/credits/history":
			w.Header().Set("X-Total", "3")
			w.Write([]byte(`[{"id":"c1","delta":2.5,"reason":"Helpful","reason_type":"community","created_at":"2027-01-01T00:00:00Z"}]`))
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	c.SetToken("tok")

	ach, err := c.ListAchievements(context.Background(), "")
	if err != nil || len(ach) != 1 || ach[0].Title != "First" || !ach[0].IsCompleted || ach[0].Reward.Badge.Label != "L" {
		t.Fatalf("ListAchievements = %+v, %v", ach, err)
	}
	if _, err := c.ListAchievements(context.Background(), "zzz"); err != nil || !strings.Contains(lastQuery, "query=zzz") {
		t.Fatalf("ListAchievements search = %v, query %q", err, lastQuery)
	}
	stats, err := c.GetAchievementStats(context.Background())
	if err != nil || stats.CompletionPercentage != 40 || stats.CompletedCount != 4 {
		t.Fatalf("GetAchievementStats = %+v, %v", stats, err)
	}
	quests, err := c.ListQuests(context.Background())
	if err != nil || len(quests) != 1 || quests[0].Schedule == nil || quests[0].Schedule.Repeatability != "daily" || quests[0].NextResetAt == nil {
		t.Fatalf("ListQuests = %+v, %v", quests, err)
	}
	grants, total, err := c.ListProgressRewardGrants(context.Background(), 5, 20)
	if err != nil || len(grants) != 1 || grants[0].Reward.Experience != 50 || total != 1 {
		t.Fatalf("ListProgressRewardGrants = %+v total %d, %v", grants, total, err)
	}
	if !strings.Contains(lastQuery, "offset=5") || !strings.Contains(lastQuery, "take=20") {
		t.Fatalf("grants query = %q", lastQuery)
	}
	if err := c.ActivateBadge(context.Background(), "b1"); err != nil || lastPath(paths) != "/stargate/accounts/me/badges/b1/active" || lastMethod != http.MethodPost {
		t.Fatalf("ActivateBadge = %v, last %s %s", err, lastMethod, lastPath(paths))
	}
	man, err := c.GetBadgesManifest(context.Background())
	if err != nil || len(man) != 1 || man[0].Label != "Label" || man[0].Color != "#fff" {
		t.Fatalf("GetBadgesManifest = %+v, %v", man, err)
	}
	exp, expTotal, err := c.ListExperienceRecords(context.Background(), 0, 20)
	if err != nil || len(exp) != 1 || exp[0].Delta != 50 || exp[0].BonusMultiplier != 1.5 || expTotal != 2 {
		t.Fatalf("ListExperienceRecords = %+v total %d, %v", exp, expTotal, err)
	}
	credits, creditTotal, err := c.ListSocialCreditHistory(context.Background(), 0, 20)
	if err != nil || len(credits) != 1 || credits[0].Delta != 2.5 || creditTotal != 3 {
		t.Fatalf("ListSocialCreditHistory = %+v total %d, %v", credits, creditTotal, err)
	}
	_ = lastBody
}

func lastPath(paths []string) string {
	if len(paths) == 0 {
		return ""
	}
	return paths[len(paths)-1]
}

func TestClientRelationshipEndpoints(t *testing.T) {
	var gotMethod, gotPath, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		raw, _ := io.ReadAll(r.Body)
		gotBody = string(raw)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/stargate/relationships" && r.Method == http.MethodGet:
			w.Header().Set("X-Total", "2")
			w.Write([]byte(`[{"account_id":"u1","related_id":"u2","status":100,"related":{"id":"u2","name":"bob","nick":"Bob"}}]`))
		case r.URL.Path == "/stargate/relationships/requests":
			w.Write([]byte(`[{"account_id":"u3","related_id":"u1","status":0}]`))
		case r.URL.Path == "/stargate/accounts/search":
			if r.URL.Query().Get("query") != "ali" {
				t.Errorf("search query = %q", r.URL.RawQuery)
			}
			w.Write([]byte(`[{"id":"u6","name":"alice","nick":"Alice"}]`))
		case r.URL.Path == "/stargate/relationships/u2" && r.Method == http.MethodPatch:
			w.Write([]byte(`{}`))
		case r.URL.Path == "/stargate/relationships/u2" && r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusOK)
		case strings.HasSuffix(r.URL.Path, "/friends") && (r.Method == http.MethodPost || r.Method == http.MethodDelete):
			w.WriteHeader(http.StatusOK)
		case strings.HasSuffix(r.URL.Path, "/friends/accept") && r.Method == http.MethodPost:
			w.WriteHeader(http.StatusOK)
		case strings.HasSuffix(r.URL.Path, "/friends/decline") && r.Method == http.MethodPost:
			w.WriteHeader(http.StatusOK)
		case strings.HasSuffix(r.URL.Path, "/block") && (r.Method == http.MethodPost || r.Method == http.MethodDelete):
			w.WriteHeader(http.StatusOK)
		case strings.HasSuffix(r.URL.Path, "/mute") && r.Method == http.MethodPost:
			w.WriteHeader(http.StatusOK)
		case strings.HasSuffix(r.URL.Path, "/mute") && r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusOK)
		case strings.HasSuffix(r.URL.Path, "/close-friend") && (r.Method == http.MethodPost || r.Method == http.MethodDelete):
			w.WriteHeader(http.StatusOK)
		case strings.HasSuffix(r.URL.Path, "/alias") && r.Method == http.MethodPatch:
			w.WriteHeader(http.StatusOK)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	c.SetToken("tok")
	ctx := context.Background()

	rels, total, err := c.ListRelationships(ctx, 0, 20)
	if err != nil || len(rels) != 1 || rels[0].Status != RelationshipFriends || rels[0].Related.Name != "bob" || total != 2 {
		t.Fatalf("ListRelationships = %+v total %d, %v", rels, total, err)
	}
	if _, err := c.ListRelationshipRequests(ctx); err != nil {
		t.Fatalf("ListRelationshipRequests: %v", err)
	}
	page, err := c.SearchAccounts(ctx, "ali", 0, 20)
	if err != nil || len(page.Accounts) != 1 || page.Accounts[0].Name != "alice" {
		t.Fatalf("SearchAccounts = %+v, %v", page, err)
	}
	if err := c.UpdateRelationship(ctx, "u2", 50); err != nil || gotMethod != http.MethodPatch || !strings.Contains(gotBody, `"status":50`) {
		t.Fatalf("UpdateRelationship = %v, %s %s body %s", err, gotMethod, gotPath, gotBody)
	}
	if err := c.DeleteRelationship(ctx, "u2"); err != nil || gotMethod != http.MethodDelete {
		t.Fatalf("DeleteRelationship = %v, %s %s", err, gotMethod, gotPath)
	}
	if err := c.SendFriendRequest(ctx, "u2"); err != nil || gotPath != "/stargate/relationships/u2/friends" {
		t.Fatalf("SendFriendRequest = %v, %s", err, gotPath)
	}
	if err := c.AcceptFriendRequest(ctx, "u2"); err != nil || gotPath != "/stargate/relationships/u2/friends/accept" {
		t.Fatalf("AcceptFriendRequest = %v, %s", err, gotPath)
	}
	if err := c.DeclineFriendRequest(ctx, "u2"); err != nil || gotPath != "/stargate/relationships/u2/friends/decline" {
		t.Fatalf("DeclineFriendRequest = %v, %s", err, gotPath)
	}
	if err := c.CancelFriendRequest(ctx, "u2"); err != nil || gotMethod != http.MethodDelete || gotPath != "/stargate/relationships/u2/friends" {
		t.Fatalf("CancelFriendRequest = %v, %s %s", err, gotMethod, gotPath)
	}
	degrade := RelationshipMuted
	if err := c.BlockAccount(ctx, "u2", "1h", &degrade); err != nil || gotPath != "/stargate/relationships/u2/block" || !strings.Contains(gotBody, `"expires_in":"1h"`) || !strings.Contains(gotBody, `"degrade_to":-50`) {
		t.Fatalf("BlockAccount = %v, %s body %q", err, gotPath, gotBody)
	}
	if err := c.BlockAccount(ctx, "u2", "", nil); err != nil || gotBody != "" {
		t.Fatalf("BlockAccount permanent = %v, body %q", err, gotBody)
	}
	if err := c.UnblockAccount(ctx, "u2"); err != nil || gotPath != "/stargate/relationships/u2/block" || gotMethod != http.MethodDelete {
		t.Fatalf("UnblockAccount = %v, %s %s", err, gotMethod, gotPath)
	}
	if err := c.MuteAccount(ctx, "u2", "24h"); err != nil || gotPath != "/stargate/relationships/u2/mute" || !strings.Contains(gotBody, `"expires_in":"24h"`) {
		t.Fatalf("MuteAccount = %v, %s body %q", err, gotPath, gotBody)
	}
	if err := c.UnmuteAccount(ctx, "u2"); err != nil || gotPath != "/stargate/relationships/u2/mute" || gotMethod != http.MethodDelete {
		t.Fatalf("UnmuteAccount = %v, %s %s", err, gotMethod, gotPath)
	}
	if err := c.AddCloseFriend(ctx, "u2"); err != nil || gotPath != "/stargate/relationships/u2/close-friend" || gotMethod != http.MethodPost {
		t.Fatalf("AddCloseFriend = %v, %s %s", err, gotMethod, gotPath)
	}
	if err := c.RemoveCloseFriend(ctx, "u2"); err != nil || gotPath != "/stargate/relationships/u2/close-friend" || gotMethod != http.MethodDelete {
		t.Fatalf("RemoveCloseFriend = %v, %s %s", err, gotMethod, gotPath)
	}
	if err := c.UpdateRelationshipAlias(ctx, "u2", new("Bestie")); err != nil || gotPath != "/stargate/relationships/u2/alias" || !strings.Contains(gotBody, `"alias":"Bestie"`) {
		t.Fatalf("UpdateRelationshipAlias = %v, %s body %q", err, gotPath, gotBody)
	}
	if err := c.UpdateRelationshipAlias(ctx, "u2", nil); err != nil || !strings.Contains(gotBody, `"alias":null`) {
		t.Fatalf("clear alias = %v, body %q", err, gotBody)
	}
}

func TestClientBookmarksAndUserReactions(t *testing.T) {
	var paths, queries []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		queries = append(queries, r.URL.RawQuery)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Total", "2")
		switch r.URL.Path {
		case "/sphere/posts/bookmarks":
			w.Write([]byte(`[{"id":"p1","title":"Saved","content":"Body"}]`))
		case "/sphere/posts/reactions/users/alice":
			w.Write([]byte(`[{"reaction":{"id":"r1","symbol":"party","attitude":0,"post_id":"p2","created_at":"2027-01-01T00:00:00Z"},"post":{"id":"p2","title":"Reacted","content":"Body"}}]`))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	c.SetToken("tok")
	ctx := context.Background()

	page, err := c.ListBookmarks(ctx, 0, 20)
	if err != nil || len(page.Posts) != 1 || page.Posts[0].Title != "Saved" || page.Total != 2 {
		t.Fatalf("ListBookmarks = %+v, %v", page, err)
	}
	reacted, err := c.ListUserReactions(ctx, "alice", 0, 20)
	if err != nil || len(reacted.Items) != 1 || reacted.Items[0].Post.Title != "Reacted" || reacted.Items[0].Reaction.Symbol != "party" || reacted.Total != 2 {
		t.Fatalf("ListUserReactions = %+v, %v", reacted, err)
	}
	if paths[0] != "/sphere/posts/bookmarks" || paths[1] != "/sphere/posts/reactions/users/alice" {
		t.Fatalf("paths = %q", paths)
	}
	if !strings.Contains(queries[0], "order=created") || !strings.Contains(queries[1], "order=created") {
		t.Fatalf("queries = %q", queries)
	}
}
