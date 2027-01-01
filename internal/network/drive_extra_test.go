package network

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync"
	"testing"
)

type driveRecordedRequest struct {
	Method string
	Path   string
	Query  map[string][]string
	Auth   string
	Body   string
}

func newDriveTestServer(t *testing.T, respond func(w http.ResponseWriter, r *http.Request, body string)) (*httptest.Server, *[]driveRecordedRequest, *sync.Mutex) {
	t.Helper()
	var mu sync.Mutex
	recs := &[]driveRecordedRequest{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		rec := driveRecordedRequest{
			Method: r.Method,
			Path:   r.URL.Path,
			Query:  r.URL.Query(),
			Auth:   r.Header.Get("Authorization"),
			Body:   string(raw),
		}
		mu.Lock()
		*recs = append(*recs, rec)
		mu.Unlock()
		respond(w, r, string(raw))
	}))
	return srv, recs, &mu
}

func driveQueryValues(rec driveRecordedRequest, key string) []string {
	return rec.Query[key]
}

func TestDriveListingsQueryAndPaging(t *testing.T) {
	srv, recs, mu := newDriveTestServer(t, func(w http.ResponseWriter, r *http.Request, _ string) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/drive/files/me":
			w.Header().Set("X-Total", "12")
			_, _ = io.WriteString(w, `[{"id":"f-1","name":"cat.png","mime_type":"image/png","storage_url":"https://cdn/cat.png","is_folder":false,"children_count":0,"pool_id":"pool-1","object":{"id":"o-1","size":2048,"hash":"abc123","mime_type":"image/png","meta":{"width":1600,"height":900,"blurhash":"LB"}},"permission_status":{"readable":true,"writable":true,"manageable":true,"visibility":"private"}}]`)
		case "/drive/files/root/children":
			w.Header().Set("X-Total", "2")
			_, _ = io.WriteString(w, `[{"id":"folder-1","name":"照片","mime_type":"folder/folder","is_folder":true,"children_count":3},{"id":"f-2","name":"notes.txt","mime_type":"text/plain","is_folder":false,"size":12}]`)
		case "/drive/files/folder-1/children":
			w.Header().Set("X-Total", "1")
			_, _ = io.WriteString(w, `[{"id":"f-3","name":"inside.png","mime_type":"image/png","is_folder":false}]`)
		case "/drive/files/root/children-folders":
			// never reached; ListFolders reuses root/children
		default:
			http.NotFound(w, r)
		}
	})
	defer srv.Close()

	c := NewClient(srv.URL)
	c.SetToken("tok")
	ctx := context.Background()

	desc := false
	take := 30
	page, err := c.ListMyFiles(ctx, DriveListQuery{
		Offset:         5,
		Take:           take,
		Query:          "cat",
		Extension:      ".PNG",
		Order:          "date",
		OrderDesc:      &desc,
		PoolID:         "pool-1",
		Usage:          "avatar",
		ContentType:    "image/png",
		IsFolder:       new(false),
		HasThumbnail:   new(true),
		HasCompression: new(false),
		Recycled:       new(true),
	})
	if err != nil {
		t.Fatalf("ListMyFiles: %v", err)
	}
	if page.Total != 12 || len(page.Items) != 1 {
		t.Fatalf("ListMyFiles page = total %d items %d, want 12/1", page.Total, len(page.Items))
	}
	f := page.Items[0]
	if f.ID != "f-1" || f.Name != "cat.png" || f.IsDirectory() || f.ChildrenCount != 0 || f.PoolID != "pool-1" {
		t.Errorf("decoded file = %+v", f)
	}
	if f.FileSize() != 2048 || f.FileHash() != "abc123" || f.FileWidth() != 1600 || f.FileHeight() != 900 || f.FileBlurHash() != "LB" {
		t.Errorf("object metadata = size %d hash %q width %v height %v blur %q", f.FileSize(), f.FileHash(), f.FileWidth(), f.FileHeight(), f.FileBlurHash())
	}
	if f.PermissionStatus == nil || !f.PermissionStatus.Readable || f.PermissionStatus.Visibility != "private" {
		t.Errorf("permission status = %+v", f.PermissionStatus)
	}
	if f.StorageURL != "https://cdn/cat.png" {
		t.Errorf("storage url = %q", f.StorageURL)
	}

	root, err := c.ListRootChildren(ctx, DriveListQuery{})
	if err != nil {
		t.Fatalf("ListRootChildren: %v", err)
	}
	if root.Total != 2 || len(root.Items) != 2 {
		t.Fatalf("root page = total %d items %d, want 2/2", root.Total, len(root.Items))
	}
	if !root.Items[0].IsDirectory() || root.Items[0].ChildrenCount != 3 || root.Items[0].IsFolder != true {
		t.Errorf("root folder row = %+v", root.Items[0])
	}
	if root.Items[1].IsDirectory() {
		t.Errorf("notes.txt decoded as folder: %+v", root.Items[1])
	}

	children, err := c.ListFolderChildren(ctx, "folder-1", DriveListQuery{Take: 10})
	if err != nil {
		t.Fatalf("ListFolderChildren: %v", err)
	}
	if children.Total != 1 || len(children.Items) != 1 || children.Items[0].ID != "f-3" {
		t.Fatalf("children page = %+v", children)
	}

	folders, err := c.ListFolders(ctx, "folder-1", DriveListQuery{Take: 10})
	if err != nil {
		t.Fatalf("ListFolders(folder): %v", err)
	}
	if len(folders.Items) != 1 {
		t.Fatalf("folders(folder) items = %+v", folders.Items)
	}
	rootFolders, err := c.ListFolders(ctx, "", DriveListQuery{})
	if err != nil {
		t.Fatalf("ListFolders(root): %v", err)
	}
	if len(rootFolders.Items) != 2 {
		t.Fatalf("folders(root) items = %+v", rootFolders.Items)
	}

	if _, err := c.ListFolderChildren(ctx, " ", DriveListQuery{}); err == nil {
		t.Error("ListFolderChildren with blank id succeeded")
	}

	mu.Lock()
	got := append([]driveRecordedRequest(nil), (*recs)...)
	mu.Unlock()
	if len(got) != 5 {
		t.Fatalf("requests = %d, want 5: %+v", len(got), got)
	}
	me := got[0]
	if me.Method != http.MethodGet || me.Path != "/drive/files/me" || me.Auth != "Bearer tok" {
		t.Errorf("me request = %s %s auth %q", me.Method, me.Path, me.Auth)
	}
	wantMe := map[string]string{
		"offset": "5", "take": "30", "query": "cat", "extension": "png",
		"order": "date", "orderDesc": "false", "pool": "pool-1",
		"usage": "avatar", "content_type": "image/png", "is_folder": "false",
		"has_thumbnail": "true", "has_compression": "false", "recycled": "true",
	}
	for key, want := range wantMe {
		if values := driveQueryValues(me, key); len(values) != 1 || values[0] != want {
			t.Errorf("me query %s = %v, want [%s]", key, values, want)
		}
	}

	rootReq := got[1]
	if rootReq.Method != http.MethodGet || rootReq.Path != "/drive/files/root/children" {
		t.Errorf("root request = %s %s", rootReq.Method, rootReq.Path)
	}
	if values := driveQueryValues(rootReq, "offset"); len(values) != 1 || values[0] != "0" {
		t.Errorf("root offset = %v, want 0", values)
	}
	if values := driveQueryValues(rootReq, "take"); len(values) != 1 || values[0] != "50" {
		t.Errorf("root take = %v, want 50 (server default)", values)
	}
	if values := driveQueryValues(rootReq, "orderDesc"); len(values) != 1 || values[0] != "true" {
		t.Errorf("root orderDesc = %v, want true", values)
	}
	for _, key := range []string{"query", "pool", "is_folder", "recycled"} {
		if _, ok := rootReq.Query[key]; ok {
			t.Errorf("root listing unexpectedly sent %s=%v", key, rootReq.Query[key])
		}
	}

	childReq := got[2]
	if childReq.Path != "/drive/files/folder-1/children" {
		t.Errorf("children path = %q", childReq.Path)
	}
	if values := driveQueryValues(childReq, "take"); len(values) != 1 || values[0] != "10" {
		t.Errorf("children take = %v, want 10", values)
	}
	for _, key := range []string{"is_folder", "recycled"} {
		if _, ok := childReq.Query[key]; ok {
			t.Errorf("children listing unexpectedly sent %s=%v", key, childReq.Query[key])
		}
	}

	folderReq := got[3]
	if folderReq.Path != "/drive/files/folder-1/children" {
		t.Errorf("folders path = %q", folderReq.Path)
	}
	if values := driveQueryValues(folderReq, "is_folder"); len(values) != 1 || values[0] != "true" {
		t.Errorf("folders(folder) is_folder = %v, want true", values)
	}
	rootFolderReq := got[4]
	if rootFolderReq.Path != "/drive/files/root/children" {
		t.Errorf("folders(root) path = %q", rootFolderReq.Path)
	}
	if values := driveQueryValues(rootFolderReq, "is_folder"); len(values) != 1 || values[0] != "true" {
		t.Errorf("folders(root) is_folder = %v, want true", values)
	}
}

func TestDriveFileInfoReferencesPermissionsRename(t *testing.T) {
	srv, recs, mu := newDriveTestServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/drive/files/f-1/info":
			_, _ = io.WriteString(w, `{"id":"f-1","account_id":"acc-1","name":"report.pdf","mime_type":"application/pdf","is_folder":false,"description":"Quarterly","object":{"id":"o-1","size":4096,"hash":"hash-1","mime_type":"application/pdf"},"created_at":"2026-12-01T08:00:00Z","updated_at":"2026-12-02T09:30:00Z","permission_status":{"readable":true,"writable":true,"manageable":true,"visibility":"private"}}`)
		case r.Method == http.MethodGet && r.URL.Path == "/drive/files/f-1/references":
			_, _ = io.WriteString(w, `[{"id":"f-1","name":"report.pdf"},{"id":"f-9","name":"copy.pdf"}]`)
		case r.Method == http.MethodGet && r.URL.Path == "/drive/files/f-1/permissions":
			_, _ = io.WriteString(w, `[{"id":"perm-1","file_id":"f-1","subject_type":"account","subject_id":"acc-2","permission":"read"}]`)
		case r.Method == http.MethodPatch && r.URL.Path == "/drive/files/f-1":
			var payload map[string]any
			_ = json.Unmarshal([]byte(body), &payload)
			_, _ = io.WriteString(w, `{"id":"f-1","name":"`+payload["name"].(string)+`","mime_type":"application/pdf","is_folder":false}`)
		case r.Method == http.MethodPut && r.URL.Path == "/drive/files/f-1/permissions":
			_, _ = io.WriteString(w, `{"ok":true}`)
		default:
			http.NotFound(w, r)
		}
	})
	defer srv.Close()

	c := NewClient(srv.URL)
	c.SetToken("tok")
	ctx := context.Background()

	file, err := c.GetDriveFile(ctx, "f-1")
	if err != nil {
		t.Fatalf("GetDriveFile: %v", err)
	}
	if file.ID != "f-1" || file.Name != "report.pdf" || file.Description != "Quarterly" || file.MimeType != "application/pdf" {
		t.Errorf("file = %+v", file)
	}
	if file.AccountID != "acc-1" || file.FileSize() != 4096 || file.FileHash() != "hash-1" {
		t.Errorf("file owner/object = %+v", file)
	}
	if file.CreatedAt.IsZero() || file.UpdatedAt.IsZero() || !file.UpdatedAt.After(file.CreatedAt) {
		t.Errorf("file dates created=%v updated=%v", file.CreatedAt, file.UpdatedAt)
	}
	if file.PermissionStatus == nil || !file.PermissionStatus.Manageable {
		t.Errorf("permission status = %+v", file.PermissionStatus)
	}

	refs, err := c.ListFileReferences(ctx, "f-1")
	if err != nil {
		t.Fatalf("ListFileReferences: %v", err)
	}
	if len(refs) != 2 || refs[1].ID != "f-9" || refs[1].Name != "copy.pdf" {
		t.Errorf("references = %+v", refs)
	}

	perms, err := c.ListFilePermissions(ctx, "f-1")
	if err != nil {
		t.Fatalf("ListFilePermissions: %v", err)
	}
	if len(perms) != 1 || perms[0].ID != "perm-1" || perms[0].FileID != "f-1" || perms[0].SubjectType != "account" || perms[0].SubjectID != "acc-2" || perms[0].Permission != "read" {
		t.Errorf("permissions = %+v", perms)
	}

	renamed, err := c.UpdateFileName(ctx, "f-1", "renamed.pdf")
	if err != nil {
		t.Fatalf("UpdateFileName: %v", err)
	}
	if renamed.ID != "f-1" || renamed.Name != "renamed.pdf" {
		t.Errorf("renamed = %+v", renamed)
	}

	if err := c.UpdateFilePermissions(ctx, "f-1", []FilePermission{{
		FileID: "f-1", SubjectType: "account", SubjectID: "acc-3", Permission: "write",
	}}); err != nil {
		t.Fatalf("UpdateFilePermissions: %v", err)
	}

	mu.Lock()
	got := append([]driveRecordedRequest(nil), (*recs)...)
	mu.Unlock()
	if len(got) != 5 {
		t.Fatalf("requests = %d, want 5", len(got))
	}
	for i, want := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/drive/files/f-1/info"},
		{http.MethodGet, "/drive/files/f-1/references"},
		{http.MethodGet, "/drive/files/f-1/permissions"},
		{http.MethodPatch, "/drive/files/f-1"},
		{http.MethodPut, "/drive/files/f-1/permissions"},
	} {
		if got[i].Method != want.method || got[i].Path != want.path {
			t.Errorf("request %d = %s %s, want %s %s", i, got[i].Method, got[i].Path, want.method, want.path)
		}
		if got[i].Auth != "Bearer tok" {
			t.Errorf("request %d auth = %q", i, got[i].Auth)
		}
	}
	var patchBody map[string]any
	if err := json.Unmarshal([]byte(got[3].Body), &patchBody); err != nil {
		t.Fatalf("patch body %q: %v", got[3].Body, err)
	}
	if !reflect.DeepEqual(patchBody, map[string]any{"name": "renamed.pdf"}) {
		t.Errorf("patch body = %#v, want only name", patchBody)
	}
	var putBody struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal([]byte(got[4].Body), &putBody); err != nil {
		t.Fatalf("put body %q: %v", got[4].Body, err)
	}
	if len(putBody.Items) != 1 || putBody.Items[0]["file_id"] != "f-1" || putBody.Items[0]["subject_type"] != "account" || putBody.Items[0]["subject_id"] != "acc-3" || putBody.Items[0]["permission"] != "write" {
		t.Errorf("put body items = %#v", putBody.Items)
	}
}

func TestDriveDeleteBatchMoveFoldersAndPools(t *testing.T) {
	srv, recs, mu := newDriveTestServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodDelete && r.URL.Path == "/drive/files/f-1":
			_, _ = io.WriteString(w, `{"ok":true}`)
		case r.Method == http.MethodPost && r.URL.Path == "/drive/files/delete/batch":
			var payload map[string]any
			_ = json.Unmarshal([]byte(body), &payload)
			ids, _ := payload["file_ids"].([]any)
			_ = json.NewEncoder(w).Encode(map[string]any{"count": len(ids)})
		case r.Method == http.MethodPost && r.URL.Path == "/drive/files/move/batch":
			_, _ = io.WriteString(w, `{"count":1}`)
		case r.Method == http.MethodPost && r.URL.Path == "/drive/files/folders":
			_, _ = io.WriteString(w, `{"id":"folder-9","name":"相册","mime_type":"folder/folder","is_folder":true,"parent_id":"folder-1"}`)
		case r.Method == http.MethodGet && r.URL.Path == "/drive/pools/pool-1":
			_, _ = io.WriteString(w, `{"id":"pool-1","name":"主存储","description":"本地","policy_config":{"public":true},"billing_config":{"free":true}}`)
		case r.Method == http.MethodPost && r.URL.Path == "/drive/pools":
			_, _ = io.WriteString(w, `{"id":"pool-2","name":"备份","description":"S3"}`)
		case r.Method == http.MethodDelete && r.URL.Path == "/drive/pools/pool-2":
			_, _ = io.WriteString(w, `{"ok":true}`)
		default:
			http.NotFound(w, r)
		}
	})
	defer srv.Close()

	c := NewClient(srv.URL)
	c.SetToken("tok")
	ctx := context.Background()

	if err := c.DeleteFile(ctx, "f-1"); err != nil {
		t.Fatalf("DeleteFile: %v", err)
	}
	count, err := c.BatchDeleteFiles(ctx, []string{"a", "b"})
	if err != nil {
		t.Fatalf("BatchDeleteFiles: %v", err)
	}
	if count != 2 {
		t.Errorf("BatchDeleteFiles count = %d, want 2", count)
	}
	if emptyCount, err := c.BatchDeleteFiles(ctx, nil); err != nil || emptyCount != 0 {
		t.Errorf("BatchDeleteFiles(nil) = %d, %v; want 0, nil", emptyCount, err)
	}

	if err := c.MoveFile(ctx, "f-1", "", nil); err != nil {
		t.Fatalf("MoveFile(root): %v", err)
	}
	indexed := true
	if err := c.MoveFile(ctx, "f-1", "folder-1", &indexed); err != nil {
		t.Fatalf("MoveFile(folder): %v", err)
	}

	folder, err := c.CreateFolder(ctx, "相册", "")
	if err != nil {
		t.Fatalf("CreateFolder(root): %v", err)
	}
	if folder.ID != "folder-9" || folder.Name != "相册" || !folder.IsDirectory() || folder.ParentID != "folder-1" {
		t.Errorf("created folder = %+v", folder)
	}
	if _, err := c.CreateFolder(ctx, "子相册", "folder-1"); err != nil {
		t.Fatalf("CreateFolder(parent): %v", err)
	}

	pool, err := c.GetFilePool(ctx, "pool-1")
	if err != nil {
		t.Fatalf("GetFilePool: %v", err)
	}
	if pool.ID != "pool-1" || pool.Name != "主存储" || pool.Description != "本地" {
		t.Errorf("pool = %+v", pool)
	}
	if pool.PolicyConfig["public"] != true || pool.BillingConfig["free"] != true {
		t.Errorf("pool configs = policy %v billing %v", pool.PolicyConfig, pool.BillingConfig)
	}

	createdPool, err := c.CreateFilePool(ctx, FilePoolCreate{
		Name:          "备份",
		Description:   "S3",
		StorageConfig: map[string]any{"endpoint": "s3.example.com", "bucket": "backup", "enable_ssl": true},
	})
	if err != nil {
		t.Fatalf("CreateFilePool: %v", err)
	}
	if createdPool.ID != "pool-2" || createdPool.Name != "备份" {
		t.Errorf("created pool = %+v", createdPool)
	}
	if err := c.DeleteFilePool(ctx, "pool-2"); err != nil {
		t.Fatalf("DeleteFilePool: %v", err)
	}

	// Local validation: no request leaves the client.
	if _, err := c.BatchDeleteFiles(ctx, []string{}); err != nil {
		t.Errorf("BatchDeleteFiles(empty slice): %v", err)
	}
	if _, err := c.CreateFilePool(ctx, FilePoolCreate{}); err == nil {
		t.Error("CreateFilePool without name/storage succeeded")
	}
	if _, err := c.CreateFilePool(ctx, FilePoolCreate{Name: "x"}); err == nil {
		t.Error("CreateFilePool without storage config succeeded")
	}
	if err := c.MoveFile(ctx, " ", "", nil); err == nil {
		t.Error("MoveFile with blank id succeeded")
	}
	if _, err := c.GetFilePool(ctx, ""); err == nil {
		t.Error("GetFilePool with blank id succeeded")
	}
	if err := c.DeleteFilePool(ctx, ""); err == nil {
		t.Error("DeleteFilePool with blank id succeeded")
	}

	mu.Lock()
	got := append([]driveRecordedRequest(nil), (*recs)...)
	mu.Unlock()
	if len(got) != 9 {
		t.Fatalf("requests = %d, want 9: %+v", len(got), got)
	}
	type wantReq struct {
		method string
		path   string
		body   map[string]any
	}
	wants := []wantReq{
		{method: http.MethodDelete, path: "/drive/files/f-1"},
		{method: http.MethodPost, path: "/drive/files/delete/batch", body: map[string]any{"file_ids": []any{"a", "b"}}},
		{method: http.MethodPost, path: "/drive/files/move/batch", body: map[string]any{"file_ids": []any{"f-1"}, "parent_id": nil}},
		{method: http.MethodPost, path: "/drive/files/move/batch", body: map[string]any{"file_ids": []any{"f-1"}, "parent_id": "folder-1", "indexed": true}},
		{method: http.MethodPost, path: "/drive/files/folders", body: map[string]any{"name": "相册"}},
		{method: http.MethodPost, path: "/drive/files/folders", body: map[string]any{"name": "子相册", "parent_id": "folder-1"}},
		{method: http.MethodGet, path: "/drive/pools/pool-1"},
		{method: http.MethodPost, path: "/drive/pools", body: map[string]any{
			"name": "备份", "description": "S3",
			"storage_config": map[string]any{"endpoint": "s3.example.com", "bucket": "backup", "enable_ssl": true},
		}},
		{method: http.MethodDelete, path: "/drive/pools/pool-2"},
	}
	if len(got) != len(wants) {
		t.Fatalf("recorded %d requests, want %d: %+v", len(got), len(wants), got)
	}
	for i, want := range wants {
		if got[i].Method != want.method || got[i].Path != want.path {
			t.Errorf("request %d = %s %s, want %s %s", i, got[i].Method, got[i].Path, want.method, want.path)
		}
		if got[i].Auth != "Bearer tok" {
			t.Errorf("request %d auth = %q", i, got[i].Auth)
		}
		if want.body != nil {
			var body map[string]any
			if err := json.Unmarshal([]byte(got[i].Body), &body); err != nil {
				t.Fatalf("request %d body %q: %v", i, got[i].Body, err)
			}
			if !reflect.DeepEqual(body, want.body) {
				t.Errorf("request %d body = %#v, want %#v", i, body, want.body)
			}
		}
	}
}

func TestDriveExtraErrorsSurfaceAPIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, `{"code":"FORBIDDEN","error":"forbidden","message":"forbidden"}`)
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	c.SetToken("tok")

	if _, err := c.GetDriveFile(context.Background(), "f-1"); err == nil {
		t.Fatal("GetDriveFile succeeded on 403")
	} else {
		apiErr, ok := err.(*APIError)
		if !ok || apiErr.Status != http.StatusForbidden {
			t.Errorf("GetDriveFile error = %#v, want APIError 403", err)
		}
	}
	if _, err := c.ListMyFiles(context.Background(), DriveListQuery{}); err == nil {
		t.Error("ListMyFiles succeeded on 403")
	}
	if _, err := c.UpdateFileName(context.Background(), "f-1", "x"); err == nil {
		t.Error("UpdateFileName succeeded on 403")
	}
	if _, err := c.ListFileReferences(context.Background(), "f-1"); err == nil {
		t.Error("ListFileReferences succeeded on 403")
	}
	if _, err := c.ListFilePermissions(context.Background(), "f-1"); err == nil {
		t.Error("ListFilePermissions succeeded on 403")
	}
	if _, err := c.ListFolderChildren(context.Background(), "folder-1", DriveListQuery{}); err == nil {
		t.Error("ListFolderChildren succeeded on 403")
	}
}
