package network

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestUploadFileS3DirectWithMediaDerivatives(t *testing.T) {
	var mu sync.Mutex
	var gotPut, gotPutAuth, gotCompleteAuth string
	var gotThumb, gotComp, gotThumbType, gotCompType string
	var gotPrepare map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.URL.Path == "/drive/files/upload/prepare":
			if r.Header.Get("Authorization") != "Bearer tok" {
				t.Errorf("prepare auth = %q", r.Header.Get("Authorization"))
			}
			_ = json.NewDecoder(r.Body).Decode(&gotPrepare)
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"task_id":"task-1","upload_url":"http://`+r.Host+`/s3/put?sign=abc","content_type":"image/png","thumbnail_upload_url":"http://`+r.Host+`/s3/thumb","compression_upload_url":"http://`+r.Host+`/s3/comp"}`)
		case r.URL.Path == "/s3/put":
			gotPutAuth = r.Header.Get("Authorization")
			body, _ := io.ReadAll(r.Body)
			gotPut = string(body)
			w.WriteHeader(http.StatusOK)
		case r.URL.Path == "/s3/thumb":
			gotThumbType = r.Header.Get("Content-Type")
			body, _ := io.ReadAll(r.Body)
			gotThumb = string(body)
			w.WriteHeader(http.StatusOK)
		case r.URL.Path == "/s3/comp":
			gotCompType = r.Header.Get("Content-Type")
			body, _ := io.ReadAll(r.Body)
			gotComp = string(body)
			w.WriteHeader(http.StatusOK)
		case r.URL.Path == "/drive/files/upload/task-1/complete":
			gotCompleteAuth = r.Header.Get("Authorization")
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"file":{"id":"f-1","name":"cat.png","mime_type":"image/png","storage_url":"https://cdn/cat.png","object":{"id":"o-1","size":4,"hash":"h","meta":{"width":2,"height":3,"blurhash":"LB"}}}}`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	c.SetToken("tok")
	var statuses []UploadStatus
	file, err := c.UploadFile(context.Background(), FileUpload{
		Name: "cat.png", MimeType: "image/png", Data: []byte("meow"), Usage: "post", PoolID: "pool-1",
		Analysis:        map[string]any{"width": 2, "height": 3, "blurhash": "LB"},
		Thumbnail:       []byte("thumb"),
		ThumbnailMime:   "image/jpeg",
		Compression:     []byte("comp"),
		CompressionMime: "image/jpeg",
	}, func(st UploadStatus) { statuses = append(statuses, st) })
	if err != nil {
		t.Fatalf("UploadFile: %v", err)
	}
	if file.ID != "f-1" || file.FileSize() != 4 || file.FileWidth() != 2 || file.FileHeight() != 3 || file.FileBlurHash() != "LB" {
		t.Fatalf("file = %+v", file)
	}
	att := file.Attachment()
	if att.ID != "f-1" || att.URL != "https://cdn/cat.png" || att.Size != 4 || att.Width != 2 || att.Height != 3 {
		t.Errorf("attachment = %+v", att)
	}
	if gotPut != "meow" {
		t.Errorf("PUT body = %q", gotPut)
	}
	if gotThumb != "thumb" || gotThumbType != "image/jpeg" {
		t.Errorf("thumbnail PUT body=%q type=%q", gotThumb, gotThumbType)
	}
	if gotComp != "comp" || gotCompType != "image/jpeg" {
		t.Errorf("compression PUT body=%q type=%q", gotComp, gotCompType)
	}
	if gotPutAuth != "" {
		t.Errorf("presigned PUT carried auth %q", gotPutAuth)
	}
	if gotCompleteAuth != "Bearer tok" {
		t.Errorf("complete auth = %q", gotCompleteAuth)
	}
	if gotPrepare["file_name"] != "cat.png" || gotPrepare["content_type"] != "image/png" || gotPrepare["usage"] != "post" || gotPrepare["pool_id"] != "pool-1" || gotPrepare["file_size"] != float64(4) {
		t.Errorf("prepare payload = %+v", gotPrepare)
	}
	if gotPrepare["hash"] == "" {
		t.Error("prepare payload has no hash")
	}
	if gotPrepare["want_thumbnail"] != true || gotPrepare["want_compression"] != true || gotPrepare["compression_mime_type"] != "image/jpeg" {
		t.Errorf("derivative flags = %+v", gotPrepare)
	}
	analysis, _ := gotPrepare["client_analysis"].(map[string]any)
	if analysis["width"] != float64(2) || analysis["height"] != float64(3) || analysis["blurhash"] != "LB" {
		t.Errorf("client_analysis = %+v", analysis)
	}

	// Stages run preparing → preparing_media → hashing → creating_upload →
	// uploading_* → finalizing → completed, with monotonic progress ending at 1.
	wantStages := []UploadStage{
		StagePreparing, StagePreparingMedia, StageHashing, StageCreatingUpload,
		StageUploadingThumbnail, StageUploadingSource, StageUploadingCompression,
		StageFinalizing, StageCompleted,
	}
	seen := map[UploadStage]bool{}
	last := 0.0
	for _, st := range statuses {
		seen[st.Stage] = true
		if st.Progress < last-1e-9 {
			t.Errorf("progress went backwards: %v after %v (%s)", st.Progress, last, st.Stage)
		}
		last = st.Progress
		if st.FileSize != 4 {
			t.Errorf("status file size = %d", st.FileSize)
		}
	}
	for _, stage := range wantStages {
		if !seen[stage] {
			t.Errorf("stage %q never reported; saw %v", stage, seen)
		}
	}
	if statuses[len(statuses)-1].Progress != 1 {
		t.Errorf("final progress = %v, want 1", statuses[len(statuses)-1].Progress)
	}
}

func TestUploadFileDirectFallbackWithStages(t *testing.T) {
	var gotPool, gotUsage, gotFile, gotName string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/drive/files/upload/prepare":
			_, _ = io.WriteString(w, `{"use_proxied_upload":true}`)
		case "/drive/files/upload/direct":
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				t.Errorf("ParseMultipartForm: %v", err)
				return
			}
			gotPool = r.FormValue("pool_id")
			gotUsage = r.FormValue("usage")
			file, header, err := r.FormFile("file")
			if err != nil {
				t.Errorf("FormFile: %v", err)
				return
			}
			defer file.Close()
			gotName = header.Filename
			b, _ := io.ReadAll(file)
			gotFile = string(b)
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"id":"f-2","name":"note.txt","mime_type":"text/plain","object":{"size":5}}`)
		default:
			t.Errorf("unexpected %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	c.SetToken("tok")
	var statuses []UploadStatus
	file, err := c.UploadFile(context.Background(), FileUpload{
		Name: "note.txt", MimeType: "text/plain", Data: []byte("hello"), Usage: "chat_message", PoolID: "p1",
	}, func(st UploadStatus) { statuses = append(statuses, st) })
	if err != nil {
		t.Fatalf("UploadFile: %v", err)
	}
	if file.ID != "f-2" {
		t.Errorf("file = %+v", file)
	}
	if gotPool != "p1" || gotUsage != "chat_message" || gotName != "note.txt" || gotFile != "hello" {
		t.Errorf("direct form = pool %q usage %q name %q file %q", gotPool, gotUsage, gotName, gotFile)
	}
	seen := map[UploadStage]bool{}
	for _, st := range statuses {
		seen[st.Stage] = true
	}
	if !seen[StageFallingBack] || !seen[StageUploadingSource] || !seen[StageFinalizing] || !seen[StageCompleted] {
		t.Errorf("stages = %v", seen)
	}
	if statuses[len(statuses)-1].Progress != 1 {
		t.Errorf("last progress = %v, want 1", statuses[len(statuses)-1].Progress)
	}
}

func TestUploadFileChunkedPollsUntilComplete(t *testing.T) {
	var chunks []string
	var completeCalled bool
	var polls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/drive/files/upload/create":
			var payload map[string]any
			_ = json.NewDecoder(r.Body).Decode(&payload)
			if payload["chunk_size"] != float64(driveChunkSize) {
				t.Errorf("chunk_size = %v", payload["chunk_size"])
			}
			_, _ = io.WriteString(w, `{"task_id":"t-9","chunk_size":3}`)
		case strings.HasPrefix(r.URL.Path, "/drive/files/upload/chunk/t-9/"):
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				t.Errorf("ParseMultipartForm: %v", err)
				return
			}
			f, _, err := r.FormFile("chunk")
			if err != nil {
				t.Errorf("FormFile: %v", err)
				return
			}
			b, _ := io.ReadAll(f)
			_ = f.Close()
			chunks = append(chunks, r.URL.Path+"="+string(b))
			w.WriteHeader(http.StatusOK)
		case r.URL.Path == "/drive/files/upload/complete/t-9":
			completeCalled = true
			w.WriteHeader(http.StatusAccepted)
		case r.URL.Path == "/drive/files/upload/progress/t-9":
			polls++
			if polls < 2 {
				_, _ = io.WriteString(w, `{"status":"Running"}`)
				return
			}
			_, _ = io.WriteString(w, `{"status":"Completed","file":{"id":"f-9","name":"big.bin","object":{"size":8}}}`)
		default:
			t.Errorf("unexpected %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	c.SetToken("tok")
	var statuses []UploadStatus
	tracker := newUploadTracker(func(st UploadStatus) { statuses = append(statuses, st) }, 8, false, false)
	upload := FileUpload{Name: "big.bin", MimeType: "application/octet-stream"}
	file, err := c.uploadChunked(context.Background(), upload, strings.NewReader("abcdefgh"), 8, "hash", tracker)
	if err != nil {
		t.Fatalf("uploadChunked: %v", err)
	}
	if file.ID != "f-9" || !completeCalled || polls != 2 {
		t.Errorf("file=%+v complete=%v polls=%d", file, completeCalled, polls)
	}
	if len(chunks) != 3 {
		t.Fatalf("chunks = %v, want 3", chunks)
	}
	got := map[string]string{}
	for _, entry := range chunks {
		path, data, _ := strings.Cut(entry, "=")
		got[path] = data
	}
	if got["/drive/files/upload/chunk/t-9/0"] != "abc" || got["/drive/files/upload/chunk/t-9/1"] != "def" || got["/drive/files/upload/chunk/t-9/2"] != "gh" {
		t.Errorf("chunk bodies = %v", got)
	}
	sawChunks, sawFinalizing, sawSource := false, false, false
	for _, st := range statuses {
		if st.TotalChunks == 3 {
			sawChunks = true
		}
		if st.Stage == StageFinalizing {
			sawFinalizing = true
		}
		if st.Stage == StageUploadingSource {
			sawSource = true
		}
	}
	if !sawChunks || !sawFinalizing || !sawSource {
		t.Errorf("chunk statuses = %+v", statuses)
	}
}

func TestUploadFileChunkedReturnsExistingFile(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/drive/files/upload/create" {
			t.Errorf("unexpected %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = io.WriteString(w, `{"file_exists":true,"file":{"id":"dup","name":"same.bin","object":{"size":1}}}`)
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	tracker := newUploadTracker(nil, 1, false, false)
	file, err := c.uploadChunked(context.Background(), FileUpload{Name: "same.bin"}, strings.NewReader("x"), 1, "h", tracker)
	if err != nil || file.ID != "dup" {
		t.Fatalf("file=%+v err=%v", file, err)
	}
}

func TestListFilePools(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/drive/pools" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = io.WriteString(w, `[{"id":"p1","name":"Main"},{"id":"p2","name":"Backup"}]`)
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	pools, err := c.ListFilePools(context.Background())
	if err != nil || len(pools) != 2 || c.DefaultPoolID(context.Background()) != "p1" {
		t.Fatalf("pools=%+v err=%v", pools, err)
	}
}

func TestPostAndChatRequestsCarryAttachments(t *testing.T) {
	post, err := json.Marshal(CreatePostRequest{Content: "hi", Attachments: []string{"a1", "a2"}})
	if err != nil || !strings.Contains(string(post), `"attachments":["a1","a2"]`) {
		t.Errorf("post payload = %s err=%v", post, err)
	}
	msg, err := json.Marshal(SendChatMessageRequest{Content: "hi", AttachmentsID: []string{"a1"}})
	if err != nil || !strings.Contains(string(msg), `"attachments_id":["a1"]`) {
		t.Errorf("chat payload = %s err=%v", msg, err)
	}
}
