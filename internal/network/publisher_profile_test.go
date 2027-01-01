package network

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestPublisherProfileDecodingAndHelpers(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/sphere/publishers/icat":
			fmt.Fprint(w, `{
				"id":"p1","type":0,"name":"icat","nick":"iCat","bio":"Cat on the internet",
				"verification":{"type":1,"title":"Verified","description":"Staff verified"},
				"realm":{"id":"r1","slug":"solar","name":"Solar Realm"},
				"activitypub":{"uri":"https://api.solian.app/activitypub/actors/icat","username":"icat","instance_domain":"api.solian.app","full_handle":"icat@api.solian.app","web_url":"https://api.solian.app/@icat"},
				"account":{"id":"a1","name":"icat"},
				"rating":120.5,
				"metadata":{"tag":[{"type":"Hashtag","name":"#go","href":"https://example.test/tags/go"}]}
			}`)
		case "/sphere/fediverse/actors/actor-uuid":
			fmt.Fprint(w, `{
				"id":"actor-uuid","type":2,"name":"alice","nick":"Alice","bio":"<p>Hello <b>fediverse</b></p>",
				"activitypub":{"username":"alice","instance_domain":"pleroma.example","full_handle":"alice@pleroma.example","web_url":"https://pleroma.example/@alice","is_bot":true,"followers_count":42,"post_count":7,"last_activity_at":"2026-12-30T10:00:00Z"},
				"metadata":{"_misskey_followedMessage":"Read the rules","tag":[{"type":"Emoji","name":"cat","icon":{"url":"https://cdn.example/cat.png"}},{"type":"Hashtag","name":"#news","href":"https://pleroma.example/tags/news"}],"attachment":[{"type":"PropertyValue","name":"Website","value":"<a href=\"https://blog.example\">blog.example</a>"}]}
			}`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	c.SetToken("tok")
	ctx := context.Background()

	pub, err := c.GetPublisherProfile(ctx, "icat")
	if err != nil {
		t.Fatalf("GetPublisherProfile: %v", err)
	}
	if pub.ID != "p1" || pub.Nick != "iCat" || pub.Bio != "Cat on the internet" || pub.Type != PublisherTypeIndividual {
		t.Fatalf("profile = %+v", pub)
	}
	if pub.IsFediverse() || pub.IsOrganization() {
		t.Fatalf("local publisher kind = fediverse %v organization %v", pub.IsFediverse(), pub.IsOrganization())
	}
	if !pub.Verified() || pub.Verification.Title != "Verified" {
		t.Fatalf("verification = %+v", pub.Verification)
	}
	if pub.Realm == nil || pub.Realm.Slug != "solar" || pub.Realm.DisplayName() != "Solar Realm" {
		t.Fatalf("realm = %+v", pub.Realm)
	}
	if pub.Handle() != "@icat" || pub.Username() != "icat" {
		t.Fatalf("handle = %q username = %q", pub.Handle(), pub.Username())
	}
	if pub.AccountName() != "icat" {
		t.Fatalf("AccountName = %q", pub.AccountName())
	}
	if pub.Actor == nil || pub.Domain() != "api.solian.app" {
		t.Fatalf("actor = %+v domain = %q", pub.Actor, pub.Domain())
	}
	if pub.WebURL() != PublisherWebURL("icat") {
		t.Fatalf("WebURL = %q", pub.WebURL())
	}
	if tags := publisherTestTags(pub.Metadata); len(tags) != 1 || tags[0]["name"] != "#go" {
		t.Fatalf("metadata = %+v", pub.Metadata)
	}

	actor, err := c.GetFediverseActor(ctx, "actor-uuid")
	if err != nil {
		t.Fatalf("GetFediverseActor: %v", err)
	}
	if !actor.IsFediverse() || actor.Type != PublisherTypeFediverse {
		t.Fatalf("actor kind = %d", actor.Type)
	}
	if actor.Handle() != "@alice@pleroma.example" {
		t.Fatalf("actor handle = %q", actor.Handle())
	}
	if actor.AccountName() != "" {
		t.Fatalf("remote actor AccountName = %q", actor.AccountName())
	}
	if actor.Actor == nil || actor.Actor.WebURL != "https://pleroma.example/@alice" || !actor.Actor.IsBot || actor.Actor.FollowersCount != 42 || actor.Actor.PostCount != 7 || actor.Actor.LastActivityAt == nil {
		t.Fatalf("actor identity = %+v", actor.Actor)
	}
	if actor.WebURL() != "https://pleroma.example/@alice" {
		t.Fatalf("actor WebURL = %q", actor.WebURL())
	}
}

func publisherTestTags(meta map[string]any) []map[string]any {
	raw, _ := meta["tag"].([]any)
	out := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		if m, ok := item.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func TestPublisherProfileHelpers(t *testing.T) {
	if got := PublisherWebURL("i cat"); got != "https://solian.app/publishers/i%20cat" {
		t.Fatalf("PublisherWebURL = %q", got)
	}
	var nilPub *PublisherProfile
	if nilPub.IsFediverse() || nilPub.Verified() || nilPub.Gatekept() || nilPub.Handle() != "" || nilPub.AccountName() != "" || nilPub.Domain() != "" {
		t.Fatalf("nil profile helpers must be safe")
	}
	gatekept := true
	pub := PublisherProfile{
		Publisher:       Publisher{Name: "gate"},
		GatekeptFollows: &gatekept,
		Actor:           &PublisherActor{Username: "gate", InstanceDomain: "local.test"},
	}
	if !pub.Gatekept() {
		t.Fatalf("Gatekept should follow gatekept_follows")
	}
	if pub.Handle() != "@gate" {
		t.Fatalf("local federated publisher handle = %q, want @gate", pub.Handle())
	}
}

func TestPublisherStatusHelpers(t *testing.T) {
	if (PublisherSubscriptionStatus{Status: "subscribed"}).Following() != true {
		t.Fatalf("status subscribed should be following")
	}
	if (PublisherSubscriptionStatus{Status: "none"}).Following() {
		t.Fatalf("status none should not be following")
	}
	if (PublisherSubscriptionStatus{Status: "pending"}).Pending() != true {
		t.Fatalf("status pending should be pending")
	}
	if !(PublisherSubscriptionStatus{FollowRequest: &PublisherSubscription{State: PublisherSubscriptionPending}}).Pending() {
		t.Fatalf("pending follow request should be pending")
	}
	if !(PublisherSubscriptionStatus{Notify: true}).NotifyEnabled() {
		t.Fatalf("top-level notify should be enabled")
	}
	if (PublisherSubscriptionStatus{Subscription: &PublisherSubscription{Notify: false}}).NotifyEnabled() {
		t.Fatalf("subscription notify false should disable notify")
	}
	if !(PublisherSubscriptionStatus{Subscription: &PublisherSubscription{State: PublisherSubscriptionAccepted}}).Following() {
		t.Fatalf("accepted subscription should be following")
	}
	ended := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	if (PublisherSubscriptionStatus{Subscription: &PublisherSubscription{State: PublisherSubscriptionAccepted, EndedAt: &ended}}).Following() {
		t.Fatalf("ended subscription should not be following")
	}
}

func TestPublisherProfileActivityEndpoints(t *testing.T) {
	var gotQueries []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQueries = append(gotQueries, r.Method+" "+r.URL.RequestURI())
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/sphere/publishers/icat/stats":
			fmt.Fprint(w, `{"posts_created":12,"sticker_packs_created":2,"stickers_created":8,"upvote_received":40,"downvote_received":1,"subscribers_count":5}`)
		case "/sphere/publishers/icat/heatmap":
			fmt.Fprint(w, `{"unit":"posts","period_start":"2026-01-01T00:00:00Z","period_end":"2027-01-01T00:00:00Z","items":[{"date":"2026-12-30T00:00:00Z","count":3}]}`)
		case "/sphere/publishers/icat/members":
			w.Header().Set("X-Total", "12")
			fmt.Fprint(w, `[{"publisher_id":"p1","account_id":"a1","role":100,"joined_at":"2026-01-01T00:00:00Z","account":{"id":"a1","name":"icat","nick":"iCat"}}]`)
		case "/sphere/publishers/icat/fediverse":
			fmt.Fprint(w, `{"enabled":true,"follower_count":9,"actor_uri":"https://api.solian.app/activitypub/actors/icat","actor":{"id":"p2","type":1,"name":"icat","nick":"iCat","activitypub":{"username":"icat","instance_domain":"api.solian.app","full_handle":"icat@api.solian.app"}}}`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	c.SetToken("tok")
	ctx := context.Background()

	stats, err := c.GetPublisherStats(ctx, "icat")
	if err != nil || stats.PostsCreated != 12 || stats.StickerPacksCreated != 2 || stats.StickersCreated != 8 || stats.UpvoteReceived != 40 || stats.DownvoteReceived != 1 || stats.SubscribersCount != 5 {
		t.Fatalf("GetPublisherStats = %+v, %v", stats, err)
	}

	heatmap, err := c.GetPublisherHeatmap(ctx, "icat")
	if err != nil || heatmap.Unit != "posts" || len(heatmap.Items) != 1 || heatmap.Items[0].Count != 3 || heatmap.PeriodEnd == nil {
		t.Fatalf("GetPublisherHeatmap = %+v, %v", heatmap, err)
	}
	if got := heatmap.Items[0].Date.UTC().Format("2006-01-02"); got != "2026-12-30" {
		t.Fatalf("heatmap item date = %q", got)
	}

	members, total, err := c.ListPublisherMembers(ctx, "icat", 5, 10)
	if err != nil || total != 12 || len(members) != 1 || members[0].Role != PublisherRoleOwner || members[0].Account == nil || members[0].Account.Name != "icat" {
		t.Fatalf("ListPublisherMembers = %+v, %d, %v", members, total, err)
	}
	if got := gotQueries[len(gotQueries)-1]; got != "GET /sphere/publishers/icat/members?offset=5&take=10" {
		t.Fatalf("members request = %q", got)
	}

	fedi, err := c.GetPublisherFediverseStatus(ctx, "icat")
	if err != nil || !fedi.Enabled || fedi.FollowerCount != 9 || fedi.ActorURI == nil || *fedi.ActorURI == "" || fedi.Actor == nil || fedi.Actor.Handle() != "@icat" {
		t.Fatalf("GetPublisherFediverseStatus = %+v, %v", fedi, err)
	}
}

func TestPublisherSubscriptionEndpoints(t *testing.T) {
	var bodies map[string]string
	var requests []string
	conflict := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.Method+" "+r.URL.Path)
		if got := r.Header.Get("Authorization"); got != "Bearer tok" {
			t.Errorf("%s %s authorization = %q", r.Method, r.URL.Path, got)
		}
		w.Header().Set("Content-Type", "application/json")
		decode := func() {
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body == nil {
				return
			}
			raw, _ := json.Marshal(body)
			if bodies == nil {
				bodies = map[string]string{}
			}
			bodies[r.Method+" "+r.URL.Path] = string(raw)
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /sphere/publishers/icat/subscription":
			fmt.Fprint(w, `{"status":"subscribed","is_active":true,"notify":true,"subscription":{"id":"s1","publisher_id":"p1","state":1,"notify":true,"is_active":true}}`)
		case "POST /sphere/publishers/icat/subscribe":
			if conflict {
				w.WriteHeader(http.StatusConflict)
				fmt.Fprint(w, `{"status":"subscribed","message":"Already subscribed to this publisher","subscription":{"id":"s1","publisher_id":"p1","state":1,"notify":true,"is_active":true}}`)
				return
			}
			fmt.Fprint(w, `{"status":"pending","message":"Follow request submitted","requires_approval":true,"is_pending":true,"follow_request":{"id":"f1","publisher_id":"p1","state":0,"is_pending":true}}`)
		case "POST /sphere/publishers/icat/unsubscribe":
			fmt.Fprint(w, `{"status":"none","message":"Subscription cancelled successfully","is_active":false}`)
		case "PATCH /sphere/publishers/icat/subscription/me/notify":
			decode()
			fmt.Fprint(w, `{"id":"s1","publisher_id":"p1","state":1,"notify":false,"is_active":true}`)
		case "GET /sphere/publishers/icat/relationship":
			fmt.Fprint(w, `{"is_blocking":true,"is_muting":false,"is_subscribed":true,"subscription":{"id":"s1","publisher_id":"p1","state":1,"is_blocking":true}}`)
		case "POST /sphere/publishers/icat/block":
			fmt.Fprint(w, `{"is_blocking":true,"is_muting":false,"is_subscribed":true}`)
		case "DELETE /sphere/publishers/icat/block":
			fmt.Fprint(w, `{"is_blocking":false,"is_muting":true,"is_subscribed":true}`)
		case "POST /sphere/publishers/icat/mute":
			fmt.Fprint(w, `{"is_blocking":false,"is_muting":true,"is_subscribed":true}`)
		case "DELETE /sphere/publishers/icat/mute":
			fmt.Fprint(w, `{"is_blocking":false,"is_muting":false,"is_subscribed":true}`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	c.SetToken("tok")
	ctx := context.Background()

	status, err := c.GetPublisherSubscription(ctx, "icat")
	if err != nil || !status.Following() || !status.NotifyEnabled() || status.Pending() {
		t.Fatalf("GetPublisherSubscription = %+v, %v", status, err)
	}

	pending, err := c.SubscribePublisher(ctx, "icat")
	if err != nil || !pending.Pending() || pending.Following() || pending.FollowRequest == nil || pending.FollowRequest.ID != "f1" {
		t.Fatalf("SubscribePublisher = %+v, %v", pending, err)
	}

	// A 409 already-subscribed answer resolves to the subscription status.
	conflict = true
	already, err := c.SubscribePublisher(ctx, "icat")
	if err != nil || !already.Following() {
		t.Fatalf("SubscribePublisher conflict = %+v, %v", already, err)
	}

	unsub, err := c.UnsubscribePublisher(ctx, "icat")
	if err != nil || unsub.Following() || unsub.Pending() {
		t.Fatalf("UnsubscribePublisher = %+v, %v", unsub, err)
	}

	sub, err := c.SetPublisherSubscriptionNotify(ctx, "icat", false)
	if err != nil || sub.Notify || !sub.IsActive {
		t.Fatalf("SetPublisherSubscriptionNotify = %+v, %v", sub, err)
	}
	if got := bodies["PATCH /sphere/publishers/icat/subscription/me/notify"]; got != `{"notify":false}` {
		t.Fatalf("notify body = %q", got)
	}

	rel, err := c.GetPublisherRelationship(ctx, "icat")
	if err != nil || !rel.IsBlocking || rel.IsMuting || !rel.IsSubscribed || rel.Subscription == nil {
		t.Fatalf("GetPublisherRelationship = %+v, %v", rel, err)
	}
	if blocked, err := c.BlockPublisher(ctx, "icat"); err != nil || !blocked.IsBlocking {
		t.Fatalf("BlockPublisher = %+v, %v", blocked, err)
	}
	if unblocked, err := c.UnblockPublisher(ctx, "icat"); err != nil || unblocked.IsBlocking || !unblocked.IsMuting {
		t.Fatalf("UnblockPublisher = %+v, %v", unblocked, err)
	}
	if muted, err := c.MutePublisher(ctx, "icat"); err != nil || !muted.IsMuting {
		t.Fatalf("MutePublisher = %+v, %v", muted, err)
	}
	if unmuted, err := c.UnmutePublisher(ctx, "icat"); err != nil || unmuted.IsMuting || unmuted.IsBlocking {
		t.Fatalf("UnmutePublisher = %+v, %v", unmuted, err)
	}
	for _, want := range []string{
		"POST /sphere/publishers/icat/block",
		"DELETE /sphere/publishers/icat/block",
		"POST /sphere/publishers/icat/mute",
		"DELETE /sphere/publishers/icat/mute",
	} {
		found := false
		for _, got := range requests {
			if got == want {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("missing request %q in %v", want, requests)
		}
	}
}

func TestFediverseActorEndpoints(t *testing.T) {
	var bodies map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		decode := func() {
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body == nil {
				return
			}
			raw, _ := json.Marshal(body)
			if bodies == nil {
				bodies = map[string]string{}
			}
			bodies[r.Method+" "+r.URL.Path] = string(raw)
		}
		switch r.URL.Path {
		case "/sphere/fediverse/actors/actor-uuid/relationship":
			fmt.Fprint(w, `{"actor_id":"actor-uuid","actor_username":"alice","actor_instance":"pleroma.example","actor_handle":"alice@pleroma.example","is_following":true,"is_followed_by":true,"is_pending":false}`)
		case "/sphere/fediverse/actors/actor-uuid/follow":
			decode()
			fmt.Fprint(w, `{"success":true,"message":"Follow request sent"}`)
		case "/sphere/fediverse/actors/actor-uuid/unfollow":
			decode()
			fmt.Fprint(w, `{"success":true,"message":"Unfollowed"}`)
		case "/sphere/fediverse/actors/actor-uuid/posts":
			if got := r.URL.Query().Get("offset"); got != "20" {
				t.Errorf("actor posts offset = %q", got)
			}
			if got := r.URL.Query().Get("take"); got != "10" {
				t.Errorf("actor posts take = %q", got)
			}
			w.Header().Set("X-Total", "31")
			fmt.Fprint(w, `[{"id":"rp1","title":"Remote post","content":"from the fediverse","created_at":"2026-12-30T08:00:00Z","updated_at":"2026-12-30T08:00:00Z"}]`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	c.SetToken("tok")
	ctx := context.Background()

	rel, err := c.GetFediverseActorRelationship(ctx, "actor-uuid")
	if err != nil || !rel.IsFollowing || rel.IsPending || !rel.IsFollowedBy || rel.ActorHandle != "alice@pleroma.example" {
		t.Fatalf("GetFediverseActorRelationship = %+v, %v", rel, err)
	}
	if err := c.FollowFediverseActor(ctx, "actor-uuid"); err != nil {
		t.Fatalf("FollowFediverseActor: %v", err)
	}
	if err := c.UnfollowFediverseActor(ctx, "actor-uuid"); err != nil {
		t.Fatalf("UnfollowFediverseActor: %v", err)
	}
	page, err := c.ListFediverseActorPosts(ctx, "actor-uuid", 20, 10)
	if err != nil || page.Total != 31 || len(page.Posts) != 1 || page.Posts[0].ID != "rp1" {
		t.Fatalf("ListFediverseActorPosts = %+v, %v", page, err)
	}
}

func TestPublisherProfileNotFoundIsAPIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, `{"code":"PUBLISHER_NOT_FOUND","message":"Publisher not found"}`)
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	_, err := c.GetPublisherProfile(context.Background(), "missing")
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusNotFound {
		t.Fatalf("GetPublisherProfile error = %v, want 404 APIError", err)
	}
}
