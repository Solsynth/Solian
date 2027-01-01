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

func TestClientPublisherManagement(t *testing.T) {
	var bodies []string
	var paths []string
	record := func(r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		bodies = append(bodies, strings.TrimSpace(string(raw)))
		paths = append(paths, r.Method+" "+r.URL.RequestURI())
		if got := r.Header.Get("Authorization"); got != "Bearer tok" {
			t.Errorf("%s %s authorization = %q", r.Method, r.URL.Path, got)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		record(r)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/sphere/publishers" && r.Method == http.MethodGet:
			fmt.Fprint(w, `[{"id":"p1","name":"acme","nick":"Acme","bio":"Studio"}]`)
		case r.URL.Path == "/sphere/publishers/individual" && r.Method == http.MethodPost:
			fmt.Fprint(w, `{"id":"p2","name":"newpub","nick":"New Pub","bio":"Fresh"}`)
		case r.URL.Path == "/sphere/publishers/organization/solar" && r.Method == http.MethodPost:
			fmt.Fprint(w, `{"id":"p3","name":"solar-org","nick":"Solar Org","bio":"Realm"}`)
		case r.URL.Path == "/sphere/publishers/acme" && r.Method == http.MethodPatch:
			fmt.Fprint(w, `{"id":"p1","name":"acme","nick":"Acme Updated","bio":"New bio"}`)
		case r.URL.Path == "/sphere/publishers/acme" && r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/sphere/publishers/acme/domains" && r.Method == http.MethodGet:
			fmt.Fprint(w, `[{"id":"d1","publisher_id":"p1","domain":"blog.example.com","status":1,"verified_at":"2027-01-01T00:00:00Z","failed_attempts":0,"created_at":"2027-01-01T00:00:00Z"}]`)
		case r.URL.Path == "/sphere/publishers/acme/domains" && r.Method == http.MethodPost:
			fmt.Fprint(w, `{"id":"d2","publisher_id":"p1","domain":"news.example.com","status":0,"failed_attempts":0}`)
		case r.URL.Path == "/sphere/publishers/acme/domains/d1" && r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/sphere/publishers/acme/domains/d1/recheck" && r.Method == http.MethodPost:
			fmt.Fprint(w, `{"id":"d1","publisher_id":"p1","domain":"blog.example.com","status":1,"verified_at":"2027-01-01T01:00:00Z","last_checked_at":"2027-01-01T01:00:00Z","failed_attempts":0}`)
		case r.URL.Path == "/sphere/posts/tags/quota" && r.Method == http.MethodGet:
			if got := r.URL.Query().Get("pub"); got != "acme" {
				t.Errorf("quota pub = %q", got)
			}
			fmt.Fprint(w, `{"total":5,"used":1,"remaining":4,"level":0,"perk_level":1,"records":[{"id":"t1","slug":"golang","name":"Go","description":"Go language","is_protected":true,"is_event":false}]}`)
		case r.URL.Path == "/sphere/posts/tags" && r.Method == http.MethodPost:
			fmt.Fprint(w, `{"id":"t2","slug":"rust","name":"Rust","description":"Rust lang","owner_publisher_id":"p1","is_protected":false}`)
		case r.URL.Path == "/sphere/posts/tags/golang" && r.Method == http.MethodPatch:
			fmt.Fprint(w, `{"id":"t1","slug":"golang","name":"Golang","description":"Updated","owner_publisher_id":"p1","is_protected":true}`)
		case r.URL.Path == "/sphere/posts/tags/golang/release" && r.Method == http.MethodPost:
			fmt.Fprint(w, `{"id":"t1","slug":"golang","name":"Golang","description":"Updated","is_protected":false}`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.RequestURI())
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	c.SetToken("tok")
	ctx := context.Background()

	pubs, err := c.ListManagedPublishers(ctx)
	if err != nil || len(pubs) != 1 || pubs[0].Name != "acme" || pubs[0].Bio != "Studio" {
		t.Fatalf("ListManagedPublishers = %+v, %v", pubs, err)
	}

	created, err := c.CreatePublisher(ctx, PublisherInput{Name: " newpub ", Nick: " New Pub ", Bio: "Fresh", PictureID: "pic-1", BackgroundID: "bg-1"})
	if err != nil || created.ID != "p2" || created.Name != "newpub" {
		t.Fatalf("CreatePublisher = %+v, %v", created, err)
	}
	var createBody map[string]any
	if err := json.Unmarshal([]byte(bodies[len(bodies)-1]), &createBody); err != nil {
		t.Fatalf("create body: %v (%q)", err, bodies[len(bodies)-1])
	}
	if createBody["name"] != "newpub" || createBody["nick"] != "New Pub" || createBody["bio"] != "Fresh" || createBody["picture_id"] != "pic-1" || createBody["background_id"] != "bg-1" {
		t.Fatalf("create payload = %v", createBody)
	}

	org, err := c.CreateOrganizationPublisher(ctx, "solar", PublisherInput{Name: "solar-org", Nick: "Solar Org", Bio: "Realm"})
	if err != nil || org.ID != "p3" {
		t.Fatalf("CreateOrganizationPublisher = %+v, %v", org, err)
	}

	updated, err := c.UpdatePublisher(ctx, "acme", PublisherInput{Nick: "Acme Updated", Bio: "New bio", PictureID: "pic-2"})
	if err != nil || updated.Nick != "Acme Updated" || updated.Bio != "New bio" {
		t.Fatalf("UpdatePublisher = %+v, %v", updated, err)
	}
	var updateBody map[string]any
	if err := json.Unmarshal([]byte(bodies[len(bodies)-1]), &updateBody); err != nil {
		t.Fatalf("update body: %v (%q)", err, bodies[len(bodies)-1])
	}
	if _, hasName := updateBody["name"]; hasName {
		t.Errorf("update payload must not rename the publisher: %v", updateBody)
	}
	if updateBody["nick"] != "Acme Updated" || updateBody["bio"] != "New bio" || updateBody["picture_id"] != "pic-2" {
		t.Fatalf("update payload = %v", updateBody)
	}
	if _, hasBackground := updateBody["background_id"]; hasBackground {
		t.Errorf("empty background_id should be omitted: %v", updateBody)
	}

	if err := c.DeletePublisher(ctx, "acme"); err != nil {
		t.Fatalf("DeletePublisher: %v", err)
	}

	domains, err := c.ListPublisherDomains(ctx, "acme")
	if err != nil || len(domains) != 1 || domains[0].ID != "d1" || domains[0].Status != PublisherDomainVerified || domains[0].VerifiedAt == nil {
		t.Fatalf("ListPublisherDomains = %+v, %v", domains, err)
	}
	added, err := c.AddPublisherDomain(ctx, "acme", "News.Example.com")
	if err != nil || added.ID != "d2" || added.Domain != "news.example.com" || added.Status != PublisherDomainPending {
		t.Fatalf("AddPublisherDomain = %+v, %v", added, err)
	}
	var addBody map[string]any
	if err := json.Unmarshal([]byte(bodies[len(bodies)-1]), &addBody); err != nil || addBody["domain"] != "news.example.com" {
		t.Fatalf("add domain payload = %q (%v)", bodies[len(bodies)-1], err)
	}
	rechecked, err := c.RecheckPublisherDomain(ctx, "acme", "d1")
	if err != nil || rechecked.Status != PublisherDomainVerified || rechecked.LastCheckedAt == nil || rechecked.LastCheckedAt.Hour() != 1 {
		t.Fatalf("RecheckPublisherDomain = %+v, %v", rechecked, err)
	}
	if err := c.DeletePublisherDomain(ctx, "acme", "d1"); err != nil {
		t.Fatalf("DeletePublisherDomain: %v", err)
	}

	quota, err := c.ListPublisherTags(ctx, "acme")
	if err != nil || quota.Total != 5 || quota.Used != 1 || quota.Remaining != 4 || quota.PerkLevel != 1 || len(quota.Records) != 1 || quota.Records[0].Slug != "golang" || !quota.Records[0].IsProtected {
		t.Fatalf("ListPublisherTags = %+v, %v", quota, err)
	}
	tag, err := c.CreatePublisherTag(ctx, "acme", "Rust", "Rust", "Rust lang")
	if err != nil || tag.ID != "t2" || tag.Slug != "rust" || tag.Name == nil || *tag.Name != "Rust" {
		t.Fatalf("CreatePublisherTag = %+v, %v", tag, err)
	}
	var tagCreateBody map[string]any
	if err := json.Unmarshal([]byte(bodies[len(bodies)-1]), &tagCreateBody); err != nil || tagCreateBody["slug"] != "rust" || tagCreateBody["name"] != "Rust" || tagCreateBody["description"] != "Rust lang" {
		t.Fatalf("create tag payload = %q (%v)", bodies[len(bodies)-1], err)
	}
	edited, err := c.UpdatePublisherTag(ctx, "acme", "golang", "Golang", "Updated")
	if err != nil || edited.Name == nil || *edited.Name != "Golang" || edited.Description == nil || *edited.Description != "Updated" {
		t.Fatalf("UpdatePublisherTag = %+v, %v", edited, err)
	}
	var tagUpdateBody map[string]any
	if err := json.Unmarshal([]byte(bodies[len(bodies)-1]), &tagUpdateBody); err != nil || tagUpdateBody["name"] != "Golang" || tagUpdateBody["description"] != "Updated" {
		t.Fatalf("update tag payload = %q (%v)", bodies[len(bodies)-1], err)
	}
	// An empty display name keeps the existing name but still updates the description.
	if _, err := c.UpdatePublisherTag(ctx, "acme", "golang", "", ""); err != nil {
		t.Fatalf("UpdatePublisherTag clear description: %v", err)
	}
	var clearBody map[string]any
	if err := json.Unmarshal([]byte(bodies[len(bodies)-1]), &clearBody); err != nil {
		t.Fatalf("update tag clear payload: %v", err)
	}
	if _, hasName := clearBody["name"]; hasName {
		t.Errorf("empty display name should be omitted: %v", clearBody)
	}
	if desc, ok := clearBody["description"]; !ok || desc != "" {
		t.Errorf("description should be cleared: %v", clearBody)
	}
	released, err := c.ReleasePublisherTag(ctx, "acme", "golang")
	if err != nil || released.Slug != "golang" || released.IsProtected {
		t.Fatalf("ReleasePublisherTag = %+v, %v", released, err)
	}

	wantPaths := []string{
		"POST /sphere/publishers/individual",
		"POST /sphere/publishers/organization/solar",
		"PATCH /sphere/publishers/acme",
		"DELETE /sphere/publishers/acme",
		"GET /sphere/publishers/acme/domains",
		"POST /sphere/publishers/acme/domains",
		"POST /sphere/publishers/acme/domains/d1/recheck",
		"DELETE /sphere/publishers/acme/domains/d1",
		"GET /sphere/posts/tags/quota?pub=acme",
		"POST /sphere/posts/tags?pub=acme",
		"PATCH /sphere/posts/tags/golang?pub=acme",
		"PATCH /sphere/posts/tags/golang?pub=acme",
		"POST /sphere/posts/tags/golang/release?pub=acme",
	}
	if len(paths) < len(wantPaths) {
		t.Fatalf("paths = %v", paths)
	}
	offset := len(paths) - len(wantPaths)
	for i, want := range wantPaths {
		if paths[offset+i] != want {
			t.Errorf("request %d = %q, want %q", i, paths[offset+i], want)
		}
	}
}

func TestClientPublisherManageErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"code":"PUBLISHER_FORBIDDEN","message":"You are not a member."}`)
	}))
	defer srv.Close()
	c := NewClient(srv.URL)

	if _, err := c.ListPublisherDomains(context.Background(), "acme"); err == nil {
		t.Fatal("ListPublisherDomains should surface the server error")
	}
	if _, err := c.CreatePublisherTag(context.Background(), "acme", "rust", "Rust", ""); err == nil {
		t.Fatal("CreatePublisherTag should surface the server error")
	}
}
