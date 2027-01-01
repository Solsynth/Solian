package network

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPublisherHubEndpoints(t *testing.T) {
	var requests []string
	var bodies = map[string]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.Method+" "+r.URL.RequestURI())
		if got := r.Header.Get("Authorization"); got != "Bearer tok" {
			t.Errorf("%s %s authorization = %q", r.Method, r.URL.Path, got)
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/sphere/publishers/quota":
			fmt.Fprint(w, `{"total":9,"used":5,"remaining":4,"level":12,"perk_level":2,"records":[{"id":"p1","name":"acme","nick":"Acme","type":1,"realm_id":"r1"}]}`)
		case r.Method == http.MethodGet && r.URL.Path == "/sphere/publishers/invites":
			fmt.Fprint(w, `[{"publisher_id":"p2","account_id":"a1","role":50,"publisher":{"id":"p2","name":"petal","nick":"Petal"}}]`)
		case r.Method == http.MethodPost && (r.URL.Path == "/sphere/publishers/invites/petal/accept" || r.URL.Path == "/sphere/publishers/invites/petal/decline"):
			fmt.Fprint(w, `{"publisher_id":"p2","account_id":"a1","role":50}`)
		case r.Method == http.MethodGet && r.URL.Path == "/sphere/publishers/acme/content-stats":
			fmt.Fprint(w, `{"posts_count":795,"words_count":12000,"attachments_count":45,"days_posted_count":127,"longest_streak_days":31,"first_posted_at":"2024-03-16T08:41:00Z","last_posted_at":"2027-01-01T05:37:00Z"}`)
		case r.Method == http.MethodGet && r.URL.Path == "/sphere/publishers/acme/rating/overview":
			fmt.Fprint(w, `{"rating":1755.0,"rank":1,"total_publishers":800,"percentile":99.9,"grade":"S++"}`)
		case r.Method == http.MethodGet && r.URL.Path == "/sphere/publishers/unranked/rating/overview":
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"code":"NOT_FOUND","message":"Publisher not found"}`)
		case r.Method == http.MethodGet && r.URL.Path == "/sphere/publishers/acme/features":
			fmt.Fprint(w, `{"followRequiresApproval":true,"postsRequireFollow":false}`)
		case (r.Method == http.MethodPost || r.Method == http.MethodDelete) && r.URL.Path == "/sphere/publishers/acme/features":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			raw, _ := json.Marshal(body)
			bodies[r.Method+" "+r.URL.RequestURI()] = string(raw)
			fmt.Fprint(w, `{}`)
		case r.Method == http.MethodGet && r.URL.Path == "/sphere/publishers/acme/subscribers":
			w.Header().Set("X-Total", "2")
			fmt.Fprint(w, `[{"subscription":{"id":"s1","account_id":"a2","publisher_id":"p1","state":1,"notify":true,"is_active":true},"account":{"id":"a2","name":"bob","nick":"Bob"}}]`)
		case r.Method == http.MethodDelete && r.URL.Path == "/sphere/publishers/acme/subscribers/a2":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPatch && r.URL.Path == "/sphere/publishers/acme/fediverse":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			raw, _ := json.Marshal(body)
			bodies["PATCH "+r.URL.Path] = string(raw)
			fmt.Fprint(w, `{"enabled":true,"follower_count":9,"actor_uri":"https://api.solian.app/activitypub/actors/acme","actor":{"id":"p1","name":"acme","activitypub":{"actor_type":"Service","is_locked":true,"is_discoverable":false}}}`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.RequestURI())
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	c.SetToken("tok")
	ctx := context.Background()

	quota, err := c.GetPublisherQuota(ctx)
	if err != nil || quota.Total != 9 || quota.Used != 5 || quota.Remaining != 4 || quota.Level != 12 || quota.PerkLevel != 2 || len(quota.Records) != 1 || quota.Records[0].Name != "acme" {
		t.Fatalf("GetPublisherQuota = %+v, %v", quota, err)
	}

	invites, err := c.ListPublisherInvites(ctx)
	if err != nil || len(invites) != 1 || invites[0].Role != PublisherRoleEditor || invites[0].Publisher == nil || invites[0].Publisher.Name != "petal" {
		t.Fatalf("ListPublisherInvites = %+v, %v", invites, err)
	}
	if err := c.AcceptPublisherInvite(ctx, "petal"); err != nil {
		t.Fatalf("AcceptPublisherInvite: %v", err)
	}
	if err := c.DeclinePublisherInvite(ctx, "petal"); err != nil {
		t.Fatalf("DeclinePublisherInvite: %v", err)
	}

	content, err := c.GetPublisherContentStats(ctx, "acme")
	if err != nil || content.PostsCount != 795 || content.WordsCount != 12000 || content.AttachmentsCount != 45 || content.DaysPostedCount != 127 || content.LongestStreakDays != 31 || content.FirstPostedAt == nil || content.LastPostedAt == nil {
		t.Fatalf("GetPublisherContentStats = %+v, %v", content, err)
	}
	if got := content.FirstPostedAt.UTC().Format("2006-01-02"); got != "2024-03-16" {
		t.Fatalf("first posted at = %q", got)
	}

	overview, err := c.GetPublisherRatingOverview(ctx, "acme")
	if err != nil || overview == nil || overview.Rating != 1755 || overview.Rank != 1 || overview.TotalPublishers != 800 || overview.Percentile != 99.9 || overview.Grade != "S++" {
		t.Fatalf("GetPublisherRatingOverview = %+v, %v", overview, err)
	}
	if missing, err := c.GetPublisherRatingOverview(ctx, "unranked"); err != nil || missing != nil {
		t.Fatalf("unranked overview = %+v, %v", missing, err)
	}

	features, err := c.GetPublisherFeatures(ctx, "acme")
	if err != nil || !features[PublisherFeatureFollowRequiresApproval] || features[PublisherFeaturePostsRequireFollow] {
		t.Fatalf("GetPublisherFeatures = %+v, %v", features, err)
	}
	if err := c.EnablePublisherFeature(ctx, "acme", PublisherFeaturePostsRequireFollow); err != nil {
		t.Fatalf("EnablePublisherFeature: %v", err)
	}
	if err := c.DisablePublisherFeature(ctx, "acme", PublisherFeaturePostsRequireFollow); err != nil {
		t.Fatalf("DisablePublisherFeature: %v", err)
	}
	if got := bodies["POST /sphere/publishers/acme/features"]; got != `{"flag":"postsRequireFollow"}` {
		t.Fatalf("enable feature body = %q", got)
	}

	subs, total, err := c.ListPublisherSubscribers(ctx, "acme", 5, 10)
	if err != nil || total != 2 || len(subs) != 1 || subs[0].Account == nil || subs[0].Account.Name != "bob" || subs[0].Subscription.Notify != true {
		t.Fatalf("ListPublisherSubscribers = %+v, %d, %v", subs, total, err)
	}
	if err := c.RemovePublisherSubscriber(ctx, "acme", "a2"); err != nil {
		t.Fatalf("RemovePublisherSubscriber: %v", err)
	}

	actorType := "Service"
	locked := true
	discoverable := false
	status, err := c.UpdatePublisherFediverseSettings(ctx, "acme", PublisherFediverseSettings{
		ActorType: &actorType, IsLocked: &locked, IsDiscoverable: &discoverable,
	})
	if err != nil || !status.Enabled || status.Actor == nil || status.Actor.Actor == nil || status.Actor.Actor.ActorType != "Service" || !status.Actor.Actor.IsLocked {
		t.Fatalf("UpdatePublisherFediverseSettings = %+v, %v", status, err)
	}
	if got := bodies["PATCH /sphere/publishers/acme/fediverse"]; got != `{"actor_type":"Service","is_discoverable":false,"is_locked":true}` && got != `{"actor_type":"Service","is_locked":true,"is_discoverable":false}` {
		t.Fatalf("fediverse patch body = %q", got)
	}
	_ = requests
}
