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
	"time"
)

func TestClientWebDAVTokenEndpoints(t *testing.T) {
	type request struct {
		method string
		path   string
		auth   string
		body   string
	}
	var reqs []request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		reqs = append(reqs, request{
			method: r.Method,
			path:   r.URL.Path,
			auth:   r.Header.Get("Authorization"),
			body:   string(raw),
		})
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/drive/webdav/tokens" && r.Method == http.MethodGet:
			fmt.Fprint(w, `[{"id":"wd1","label":"MacBook","account_id":"u1","created_at":"2026-12-01T09:30:00Z","updated_at":"2026-12-01T09:30:00Z"}]`)
		case r.URL.Path == "/drive/webdav/tokens" && r.Method == http.MethodPost:
			w.WriteHeader(http.StatusCreated)
			fmt.Fprint(w, `{"id":"wd2","label":"Work Desktop","secret":"wd-raw-token-123","created_at":"2026-12-02T10:00:00Z"}`)
		case r.URL.Path == "/drive/webdav/tokens/wd1" && r.Method == http.MethodDelete:
			fmt.Fprint(w, `{"ok":true}`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	c.SetToken("tok")
	ctx := context.Background()

	list, err := c.ListWebDAVTokens(ctx)
	if err != nil || len(list) != 1 {
		t.Fatalf("ListWebDAVTokens = %+v, %v", list, err)
	}
	if list[0].ID != "wd1" || list[0].Label != "MacBook" || list[0].Secret != "" ||
		!list[0].CreatedAt.Equal(time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC)) {
		t.Fatalf("decoded webdav token = %+v", list[0])
	}

	created, err := c.CreateWebDAVToken(ctx, "  Work Desktop  ")
	if err != nil {
		t.Fatalf("CreateWebDAVToken: %v", err)
	}
	if created.ID != "wd2" || created.Label != "Work Desktop" || created.Secret != "wd-raw-token-123" {
		t.Fatalf("created webdav token = %+v", created)
	}

	if err := c.DeleteWebDAVToken(ctx, "wd1"); err != nil {
		t.Fatalf("DeleteWebDAVToken: %v", err)
	}

	want := []request{
		{http.MethodGet, "/drive/webdav/tokens", "Bearer tok", ""},
		{http.MethodPost, "/drive/webdav/tokens", "Bearer tok", `{"label":"Work Desktop"}`},
		{http.MethodDelete, "/drive/webdav/tokens/wd1", "Bearer tok", ""},
	}
	if len(reqs) != len(want) {
		t.Fatalf("requests = %+v, want %d", reqs, len(want))
	}
	for i, w := range want {
		if reqs[i] != w {
			t.Fatalf("request %d = %+v, want %+v", i, reqs[i], w)
		}
	}

	// Empty label and ID are rejected before touching the network.
	if _, err := c.CreateWebDAVToken(ctx, "   "); err == nil {
		t.Fatal("CreateWebDAVToken(empty label) = nil error, want error")
	}
	if err := c.DeleteWebDAVToken(ctx, " "); err == nil {
		t.Fatal("DeleteWebDAVToken(empty id) = nil error, want error")
	}
	if len(reqs) != 3 {
		t.Fatalf("invalid calls reached the server: %+v", reqs[3:])
	}
}

func TestClientS3TokenEndpoints(t *testing.T) {
	type request struct {
		method string
		path   string
		auth   string
		body   map[string]any
		raw    string
	}
	var reqs []request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		rec := request{method: r.Method, path: r.URL.Path, auth: r.Header.Get("Authorization"), raw: string(raw)}
		if len(raw) > 0 {
			_ = json.Unmarshal(raw, &rec.body)
		}
		reqs = append(reqs, rec)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/drive/s3/tokens" && r.Method == http.MethodGet:
			fmt.Fprint(w, `[{"id":"s3a","label":"rclone","pool_id":"pool-1","created_at":"2026-12-03T08:00:00Z"},{"id":"s3b","label":"AWS CLI","pool_id":null,"created_at":"2026-12-04T08:00:00Z"}]`)
		case r.URL.Path == "/drive/s3/tokens" && r.Method == http.MethodPost:
			w.WriteHeader(http.StatusCreated)
			fmt.Fprint(w, `{"id":"s3c","label":"rclone backup","pool_id":"pool-1","access_key":"AKIA123","secret_key":"s3-secret-key-456","created_at":"2026-12-05T08:00:00Z"}`)
		case r.URL.Path == "/drive/s3/tokens/s3a" && r.Method == http.MethodDelete:
			fmt.Fprint(w, `{"ok":true}`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	c.SetToken("tok")
	ctx := context.Background()

	list, err := c.ListS3Tokens(ctx)
	if err != nil || len(list) != 2 {
		t.Fatalf("ListS3Tokens = %+v, %v", list, err)
	}
	if list[0].ID != "s3a" || list[0].Label != "rclone" || list[0].PoolID == nil || *list[0].PoolID != "pool-1" ||
		list[0].AccessKey != "" || list[0].SecretKey != "" {
		t.Fatalf("decoded restricted s3 token = %+v", list[0])
	}
	if list[1].ID != "s3b" || list[1].PoolID != nil ||
		!list[1].CreatedAt.Equal(time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)) {
		t.Fatalf("decoded unrestricted s3 token = %+v", list[1])
	}

	created, err := c.CreateS3Token(ctx, " rclone backup ", " pool-1 ")
	if err != nil {
		t.Fatalf("CreateS3Token: %v", err)
	}
	if created.ID != "s3c" || created.AccessKey != "AKIA123" || created.SecretKey != "s3-secret-key-456" ||
		created.PoolID == nil || *created.PoolID != "pool-1" {
		t.Fatalf("created s3 token = %+v", created)
	}

	// Without a pool the request carries only the label.
	if _, err := c.CreateS3Token(ctx, "CLI", ""); err != nil {
		t.Fatalf("CreateS3Token(no pool): %v", err)
	}
	if err := c.DeleteS3Token(ctx, "s3a"); err != nil {
		t.Fatalf("DeleteS3Token: %v", err)
	}

	if len(reqs) != 4 {
		t.Fatalf("requests = %+v, want 4", reqs)
	}
	if reqs[0].method != http.MethodGet || reqs[0].path != "/drive/s3/tokens" || reqs[0].auth != "Bearer tok" {
		t.Fatalf("list request = %+v", reqs[0])
	}
	if reqs[1].method != http.MethodPost || reqs[1].path != "/drive/s3/tokens" ||
		reqs[1].body["label"] != "rclone backup" || reqs[1].body["pool_id"] != "pool-1" {
		t.Fatalf("create restricted request = %+v", reqs[1])
	}
	if reqs[2].method != http.MethodPost || reqs[2].path != "/drive/s3/tokens" ||
		!strings.Contains(reqs[2].raw, `"label":"CLI"`) || strings.Contains(reqs[2].raw, "pool_id") {
		t.Fatalf("create unrestricted request = %+v", reqs[2])
	}
	if reqs[3].method != http.MethodDelete || reqs[3].path != "/drive/s3/tokens/s3a" || reqs[3].auth != "Bearer tok" {
		t.Fatalf("delete request = %+v", reqs[3])
	}

	if _, err := c.CreateS3Token(ctx, "  ", ""); err == nil {
		t.Fatal("CreateS3Token(empty label) = nil error, want error")
	}
	if err := c.DeleteS3Token(ctx, ""); err == nil {
		t.Fatal("DeleteS3Token(empty id) = nil error, want error")
	}
	if len(reqs) != 4 {
		t.Fatalf("invalid calls reached the server: %+v", reqs[4:])
	}
}
