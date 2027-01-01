package app

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"math/rand"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf"
	"src.solsynth.dev/islandui/iuf/plugins/media"
	"src.solsynth.dev/islandui/iuf/transfer"
	"src.solsynth.dev/islandui/iuf/ui"
)

// uploadStub wraps extendedSource with a fake Solar Drive uploader.
type uploadStub struct {
	*extendedSource
	mu       sync.Mutex
	uploads  []network.FileUpload
	progress []float64
	uploadFn func(ctx context.Context, up network.FileUpload, report network.UploadReport) (network.CloudFile, error)
	onUpload func(up network.FileUpload)
}

func (s *uploadStub) UploadFile(ctx context.Context, up network.FileUpload, report network.UploadReport) (network.CloudFile, error) {
	s.mu.Lock()
	s.uploads = append(s.uploads, up)
	fn := s.uploadFn
	s.mu.Unlock()
	if fn != nil {
		return fn(ctx, up, report)
	}
	if report != nil {
		report(network.UploadStatus{Stage: network.StageUploadingSource, Progress: 0.5, Source: 0.5, Transmission: 0.5, FileSize: up.Size()})
	}
	return network.CloudFile{
		ID:       "f-" + up.Name,
		Name:     up.Name,
		MimeType: up.MimeType,
		Object:   &network.CloudFileObject{Size: up.Size()},
	}, nil
}

func (s *uploadStub) lastUpload() (network.FileUpload, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.uploads) == 0 {
		return network.FileUpload{}, false
	}
	return s.uploads[len(s.uploads)-1], true
}

func (s *uploadStub) uploadCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.uploads)
}

func pngClipboardData() transfer.Data {
	// A tiny PNG-like payload is enough: the attachment is never decoded.
	return transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, []byte("\x89PNG\r\n\x1a\nfake"))))
}

func TestComposePasteImageUploadsAndPublishes(t *testing.T) {
	src := &uploadStub{extendedSource: &extendedSource{fakeSource: &fakeSource{}}}
	app, tt := newTestApp(src, 1280, 820)
	defer tt.Close()

	openComposeOption(t, tt, locales.ComposeOptionPost())
	pumpUntil(t, tt, "post overlay", func() bool { return tt.HasText(locales.ComposeMomentTitle()) })
	if err := tt.Focus(locales.ComposeBodyLabel()); err != nil {
		t.Fatalf("focus body: %v", err)
	}
	tt.SetClipboardData(pngClipboardData())
	tt.Key(ui.Cmd, ui.KeyV)
	pumpUntil(t, tt, "pasted image attachment", func() bool { return tt.HasText("image.png") })
	pumpUntil(t, tt, "upload started", func() bool { return src.uploadCount() == 1 })
	if up, _ := src.lastUpload(); up.Usage != "post" || up.MimeType != "image/png" || len(up.Data) == 0 {
		t.Errorf("upload request = %+v", up)
	}
	// The draft may hold only an attachment: publishing must accept it.
	if err := tt.Click(locales.ComposePublish()); err != nil {
		t.Fatalf("publish: %v", err)
	}
	pumpUntil(t, tt, "post published with attachment", func() bool {
		req, ok := src.lastCreatedPost()
		return ok && len(req.Attachments) == 1 && req.Attachments[0] == "f-image.png"
	})
	pumpUntil(t, tt, "post overlay closed", func() bool { return !tt.HasText(locales.ComposeMomentTitle()) })
	// A post publish task was created and completed.
	foundTask := false
	for _, task := range app.tasks.list() {
		if task.Type == taskTypePostPublish && task.Status == taskCompleted {
			foundTask = true
		}
	}
	if !foundTask {
		t.Errorf("no completed post.publish task in %+v", app.tasks.list())
	}
}

func TestComposePickFileAttachment(t *testing.T) {
	src := &uploadStub{extendedSource: &extendedSource{fakeSource: &fakeSource{}}}
	app, tt := newTestApp(src, 1280, 820)
	defer tt.Close()

	dir := t.TempDir()
	path := filepath.Join(dir, "note.txt")
	if err := os.WriteFile(path, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	app.shell.pickFiles = func(multiple bool, filters []iuf.FileFilter) ([]string, error) {
		if !multiple {
			t.Error("file picker should allow multiple files")
		}
		return []string{path}, nil
	}

	openComposeOption(t, tt, locales.ComposeOptionPost())
	pumpUntil(t, tt, "post overlay", func() bool { return tt.HasText(locales.ComposeMomentTitle()) })
	if err := tt.Click(locales.AttachFiles()); err != nil {
		t.Fatalf("click attach: %v", err)
	}
	pumpUntil(t, tt, "picked file chip", func() bool { return tt.HasText("note.txt") })
	if err := tt.Focus(locales.ComposeBodyLabel()); err != nil {
		t.Fatalf("focus body: %v", err)
	}
	tt.Type("see attached")
	if err := tt.Click(locales.ComposePublish()); err != nil {
		t.Fatalf("publish: %v", err)
	}
	pumpUntil(t, tt, "post published with picked file", func() bool {
		req, ok := src.lastCreatedPost()
		return ok && len(req.Attachments) == 1 && req.Attachments[0] == "f-note.txt" && req.Content == "see attached"
	})
	up, _ := src.lastUpload()
	if up.Path != path || up.Usage != "post" || up.MimeType != "text/plain" {
		t.Errorf("upload request = %+v", up)
	}
}

func TestComposePasteFilesFromClipboard(t *testing.T) {
	src := &uploadStub{extendedSource: &extendedSource{fakeSource: &fakeSource{}}}
	_, tt := newTestApp(src, 1280, 820)
	defer tt.Close()

	dir := t.TempDir()
	path := filepath.Join(dir, "photo.jpg")
	if err := os.WriteFile(path, []byte("jpeg"), 0o600); err != nil {
		t.Fatal(err)
	}
	files, err := transfer.FileData(path)
	if err != nil {
		t.Fatal(err)
	}
	openComposeOption(t, tt, locales.ComposeOptionPost())
	pumpUntil(t, tt, "post overlay", func() bool { return tt.HasText(locales.ComposeMomentTitle()) })
	if err := tt.Focus(locales.ComposeBodyLabel()); err != nil {
		t.Fatalf("focus body: %v", err)
	}
	tt.SetClipboardData(files)
	tt.Key(ui.Cmd, ui.KeyV)
	pumpUntil(t, tt, "pasted file chip", func() bool { return tt.HasText("photo.jpg") })
	pumpUntil(t, tt, "file upload started", func() bool { return src.uploadCount() == 1 })
	if up, _ := src.lastUpload(); up.Path != path || up.Usage != "post" {
		t.Errorf("upload request = %+v", up)
	}
}

func TestChatPasteImageSendsAttachment(t *testing.T) {
	now := time.Date(2026, 12, 31, 14, 20, 0, 0, time.UTC)
	chat := sampleRichChatStub()
	src := &chatUploadStub{richChatStub: chat}
	a := NewApp(src, "https://api.solian.app")
	a.session.token = "test-token"
	a.openChat()

	tt := ui.NewTesterWith(a.View, 1200, 800, ui.TesterOptions{Now: now, Dark: true})
	defer tt.Close()

	pumpUntil(t, tt, "chat rooms", func() bool { return tt.HasText("Alice") })
	if err := tt.Click("Alice"); err != nil {
		t.Fatalf("open Alice room: %v", err)
	}
	pumpUntil(t, tt, "DM messages", func() bool {
		return tt.HasText("Hey! How is SolianNext coming along?")
	})
	placeholder := locales.ChatMessageHint("Alice")
	if err := tt.Focus(placeholder); err != nil {
		t.Fatalf("focus composer: %v", err)
	}
	tt.SetClipboardData(pngClipboardData())
	tt.Key(ui.Cmd, ui.KeyV)
	pumpUntil(t, tt, "pasted chat attachment", func() bool { return tt.HasText("image.png") })

	tt.Type("look at this")
	settleMotion(tt)
	if err := tt.Click(locales.ChatSend()); err != nil {
		t.Fatalf("send: %v", err)
	}
	pumpUntil(t, tt, "message sent with attachment", func() bool {
		chat.mu.Lock()
		defer chat.mu.Unlock()
		return len(chat.sent) == 1
	})
	chat.mu.Lock()
	req := chat.sent[0]
	chat.mu.Unlock()
	if req.Content != "look at this" || len(req.AttachmentsID) != 1 || req.AttachmentsID[0] != "f-image.png" {
		t.Errorf("sent request = %+v", req)
	}
	src.mu.Lock()
	var firstUpload network.FileUpload
	if len(src.uploads) > 0 {
		firstUpload = src.uploads[0]
	}
	src.mu.Unlock()
	if firstUpload.Usage != "chat_message" || firstUpload.MimeType != "image/png" {
		t.Errorf("upload request = %+v", firstUpload)
	}

	// An image pasted alone sends an attachment-only message.
	if err := tt.Focus(placeholder); err != nil {
		t.Fatalf("refocus composer: %v", err)
	}
	tt.SetClipboardData(pngClipboardData())
	tt.Key(ui.Cmd, ui.KeyV)
	pumpUntil(t, tt, "second pasted attachment", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.uploads) == 2
	})
	settleMotion(tt)
	if err := tt.Click(locales.ChatSend()); err != nil {
		t.Fatalf("send attachment-only: %v", err)
	}
	pumpUntil(t, tt, "attachment-only message sent", func() bool {
		chat.mu.Lock()
		defer chat.mu.Unlock()
		return len(chat.sent) == 2
	})
	chat.mu.Lock()
	second := chat.sent[1]
	chat.mu.Unlock()
	if second.Content != "" || len(second.AttachmentsID) != 1 {
		t.Errorf("second request = %+v", second)
	}
}

// chatUploadStub adds the drive uploader to the rich chat stub.
type chatUploadStub struct {
	*richChatStub
	mu      sync.Mutex
	uploads []network.FileUpload
}

func (s *chatUploadStub) UploadFile(ctx context.Context, up network.FileUpload, report network.UploadReport) (network.CloudFile, error) {
	s.mu.Lock()
	s.uploads = append(s.uploads, up)
	s.mu.Unlock()
	if report != nil {
		report(network.UploadStatus{Stage: network.StageUploadingSource, Progress: 1, Source: 1, Transmission: 1, FileSize: up.Size()})
	}
	return network.CloudFile{
		ID:       "f-" + up.Name,
		Name:     up.Name,
		MimeType: up.MimeType,
		Object:   &network.CloudFileObject{Size: up.Size()},
	}, nil
}

func TestTaskStoreLifecycleAndSnapshot(t *testing.T) {
	store := newTaskStore()
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	store.nowFn = func() time.Time { return now }

	id := store.addTask("Uploading a.png", taskTypeDriveUpload, taskInProgress, nil)
	if got := store.active(); len(got) != 1 || got[0].ID != id {
		t.Fatalf("active = %+v", got)
	}
	store.setProgress(id, 0.4, "uploading")
	if t1, _ := store.get(id); t1.Progress != 0.4 || t1.Status != taskInProgress {
		t.Errorf("after progress = %+v", t1)
	}
	snap := buildTaskOverlaySnapshot(store.list(), now)
	if snap.primary == nil || snap.primary.ID != id || snap.progress != 0.4 || !snap.hasActive {
		t.Errorf("snapshot = %+v", snap)
	}

	// A finished task shows briefly, then drops out of the overlay window.
	store.finishTask(id, taskCompleted, "", "", nil)
	snap = buildTaskOverlaySnapshot(store.list(), now)
	if len(snap.visible) != 1 || snap.progress != 1 || snap.hasActive {
		t.Errorf("finished snapshot = %+v", snap)
	}
	snap = buildTaskOverlaySnapshot(store.list(), now.Add(taskCompletedRetention+time.Second))
	if len(snap.visible) != 0 {
		t.Errorf("expired task still visible: %+v", snap)
	}

	// Primary prefers the running task over pending and finished ones.
	pendingID := store.addTask("queued", taskTypePostPublish, taskPending, nil)
	now = now.Add(time.Second)
	runningID := store.addTask("running", taskTypeDriveUpload, taskInProgress, nil)
	snap = buildTaskOverlaySnapshot(store.list(), now)
	if snap.primary == nil || snap.primary.ID != runningID {
		t.Errorf("primary = %+v, want running task", snap.primary)
	}
	_ = pendingID
	store.clearFinished()
	for _, task := range store.list() {
		if task.Status.isFinished() {
			t.Errorf("clearFinished kept %+v", task)
		}
	}
}

func TestTaskOverlayPillOpensSheetAndAutoClears(t *testing.T) {
	src := &uploadStub{extendedSource: &extendedSource{fakeSource: &fakeSource{}}}
	app, tt := newTestApp(src, 1280, 820)
	defer tt.Close()
	tt.Frame()

	id := app.tasks.addTask("Uploading a.png", taskTypeDriveUpload, taskInProgress, nil)
	pumpUntil(t, tt, "task pill", func() bool { return tt.HasText("Uploading a.png") })
	tt.Advance(600 * time.Millisecond) // lane in (320 ms) then the sentence unfolds (200 + 300 ms)
	tt.Frame()
	if err := tt.Click("Uploading a.png"); err != nil {
		t.Fatalf("open task sheet: %v", err)
	}
	pumpUntil(t, tt, "task sheet", func() bool {
		return tt.HasText(locales.TasksTitle()) && tt.HasText(locales.TaskTypeDriveUpload())
	})
	if err := tt.Click("Uploading a.png"); err != nil {
		t.Fatalf("expand task: %v", err)
	}
	pumpUntil(t, tt, "task details", func() bool { return tt.HasText(locales.TasksCancel()) })
	if err := tt.Click(locales.TasksCancel()); err != nil {
		t.Fatalf("cancel task: %v", err)
	}
	pumpUntil(t, tt, "task cancelled", func() bool {
		task, ok := app.tasks.get(id)
		return ok && task.Status == taskCancelled
	})
	pumpUntil(t, tt, "clear finished", func() bool { return tt.HasText(locales.TasksClearFinished()) })
	if err := tt.Click(locales.TasksClearFinished()); err != nil {
		t.Fatalf("clear finished: %v", err)
	}
	pumpUntil(t, tt, "tasks emptied", func() bool { return tt.HasText(locales.TasksEmpty()) })
	tt.Key(0, ui.KeyEscape)

	// A completed task clears itself after the retention window.
	id2 := app.tasks.addTask("Publishing", taskTypePostPublish, taskInProgress, nil)
	pumpUntil(t, tt, "second task pill", func() bool { return tt.HasText("Publishing") })
	app.tasks.finishTask(id2, taskCompleted, "", "", nil)
	tt.Frame()
	tt.Advance(taskCompletedRetention + 100*time.Millisecond)
	pumpUntil(t, tt, "finished task auto-cleared", func() bool {
		_, ok := app.tasks.get(id2)
		return !ok
	})
}

func TestUploadManagerJoinsAndCancels(t *testing.T) {
	release := make(chan struct{})
	src := &uploadStub{extendedSource: &extendedSource{fakeSource: &fakeSource{}}}
	src.uploadFn = func(ctx context.Context, up network.FileUpload, report network.UploadReport) (network.CloudFile, error) {
		if report != nil {
			report(network.UploadStatus{Stage: network.StageUploadingSource, Progress: 0.5, Source: 0.5, Transmission: 0.5, FileSize: up.Size()})
		}
		select {
		case <-release:
		case <-ctx.Done():
			return network.CloudFile{}, ctx.Err()
		}
		return network.CloudFile{ID: "f-joined", Name: up.Name}, nil
	}
	app, tt := newTestApp(src, 1280, 820)
	defer tt.Close()
	tt.Frame()
	c := app.realtime.ctx
	if c == nil {
		t.Fatal("app view did not record its context")
	}

	up := network.FileUpload{Name: "big.bin", Data: []byte("x"), Usage: "post"}
	first := app.uploads.start(c, "key-1", up)
	second := app.uploads.start(c, "key-1", up)
	if first != second {
		t.Fatal("second start did not join the running upload")
	}
	pumpUntil(t, tt, "upload started", func() bool { return src.uploadCount() == 1 })
	tt.Frame()
	if src.uploadCount() != 1 {
		t.Fatalf("uploads = %d, want 1", src.uploadCount())
	}
	close(release)
	pumpUntil(t, tt, "upload finished", func() bool {
		select {
		case <-first.done:
			return true
		default:
			return false
		}
	})
	file, err := first.wait()
	if err != nil || file.ID != "f-joined" {
		t.Fatalf("wait: file=%+v err=%v", file, err)
	}

	// cancelMissing drops entries not kept, cancelling their transfer.
	app.uploads.forget("key-1")
	if app.uploads.entryFor("key-1") != nil {
		t.Error("forget left the entry behind")
	}
	canceled := app.uploads.start(c, "key-2", up)
	app.uploads.cancelMissing(map[string]bool{})
	if _, err := canceled.wait(); err == nil {
		t.Error("cancelMissing did not cancel the dropped upload")
	}
}

func realPNGClipboardData(t *testing.T) transfer.Data {
	t.Helper()
	// A random 640×400 picture: PNG of noise is large enough that the JPEG
	// quality-80 derivative actually saves bytes.
	img := image.NewNRGBA(image.Rect(0, 0, 640, 400))
	rng := rand.New(rand.NewSource(1))
	for i := range img.Pix {
		img.Pix[i] = uint8(rng.Intn(256))
	}
	for i := 3; i < len(img.Pix); i += 4 {
		img.Pix[i] = 255
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, buf.Bytes())))
}

func TestUploadTaskStagesAndCancelRetryFromCard(t *testing.T) {
	release := make(chan struct{})
	var calls atomic.Int32
	src := &uploadStub{extendedSource: &extendedSource{fakeSource: &fakeSource{}}}
	src.uploadFn = func(ctx context.Context, up network.FileUpload, report network.UploadReport) (network.CloudFile, error) {
		call := calls.Add(1)
		if callback := src.onUpload; callback != nil {
			callback(up)
		}
		if call == 1 {
			if report != nil {
				report(network.UploadStatus{Stage: network.StagePreparingMedia, FileSize: up.Size()})
				report(network.UploadStatus{
					Stage: network.StageUploadingSource, Progress: 0.247, StageProgress: 0.3,
					Source: 0.3, Transmission: 0.3, Thumbnail: 0.5, Compression: 0.2,
					UploadedChunks: 1, TotalChunks: 3, FileSize: up.Size(),
				})
			}
			select {
			case <-release:
			case <-ctx.Done():
				return network.CloudFile{}, ctx.Err()
			}
		}
		if report != nil {
			report(network.UploadStatus{Stage: network.StageUploadingSource, Progress: 1, Source: 1, Transmission: 1, FileSize: up.Size()})
		}
		return network.CloudFile{ID: "f-" + up.Name, Name: up.Name, MimeType: up.MimeType, Object: &network.CloudFileObject{Size: up.Size()}}, nil
	}
	app, tt := newTestApp(src, 1280, 820)
	defer tt.Close()

	openComposeOption(t, tt, locales.ComposeOptionPost())
	pumpUntil(t, tt, "post overlay", func() bool { return tt.HasText(locales.ComposeMomentTitle()) })
	if err := tt.Focus(locales.ComposeBodyLabel()); err != nil {
		t.Fatalf("focus body: %v", err)
	}
	tt.SetClipboardData(realPNGClipboardData(t))
	tt.Key(ui.Cmd, ui.KeyV)
	pumpUntil(t, tt, "attachment card with cancel chip", func() bool {
		return tt.HasText("image.png") && tt.HasText(locales.CancelUpload())
	})
	// The upload task carries the stage metadata the details card reads.
	pumpUntil(t, tt, "task stage metadata", func() bool {
		for _, task := range app.tasks.list() {
			if task.Type == taskTypeDriveUpload && task.metaString("stage") == string(network.StageUploadingSource) {
				return true
			}
		}
		return false
	})
	var task appTask
	for _, candidate := range app.tasks.list() {
		if candidate.Type == taskTypeDriveUpload {
			task = candidate
		}
	}
	if task.StatusMessage != locales.TaskStageUploadingSource() {
		t.Errorf("status message = %q, want %q", task.StatusMessage, locales.TaskStageUploadingSource())
	}
	if v, _ := task.metaFloat("thumbnailProgress"); v != 0.5 {
		t.Errorf("thumbnailProgress = %v, want 0.5", v)
	}
	if v, _ := task.metaFloat("compressionProgress"); v != 0.2 {
		t.Errorf("compressionProgress = %v, want 0.2", v)
	}
	if u, _ := task.metaInt("uploadedChunks"); u != 1 {
		t.Errorf("uploadedChunks = %d, want 1", u)
	}
	if tot, _ := task.metaInt("totalChunks"); tot != 3 {
		t.Errorf("totalChunks = %d, want 3", tot)
	}
	up, _ := src.lastUpload()
	if up.Analysis["width"] != 640 || up.Analysis["height"] != 400 || up.Analysis["blurhash"] == nil {
		t.Errorf("upload analysis = %+v", up.Analysis)
	}
	if len(up.Compression) == 0 || up.CompressionMime != "image/jpeg" {
		t.Errorf("upload compression = %d bytes mime %q", len(up.Compression), up.CompressionMime)
	}

	// Cancelling from the card cancels the transfer and the drive.upload task.
	if err := tt.Click(locales.CancelUpload()); err != nil {
		t.Fatalf("cancel upload chip: %v", err)
	}
	pumpUntil(t, tt, "task cancelled", func() bool {
		cur, ok := app.tasks.get(task.ID)
		return ok && cur.Status == taskCancelled
	})
	pumpUntil(t, tt, "retry chip", func() bool { return tt.HasText(locales.RetryUpload()) })

	// Retrying starts a fresh upload that completes and shows "On cloud".
	if err := tt.Click(locales.RetryUpload()); err != nil {
		t.Fatalf("retry chip: %v", err)
	}
	pumpUntil(t, tt, "second upload completed", func() bool {
		return tt.HasText(locales.AttachmentOnCloud()) && calls.Load() == 2
	})
	pumpUntil(t, tt, "retry task completed", func() bool {
		done := 0
		for _, cur := range app.tasks.list() {
			if cur.Type == taskTypeDriveUpload && cur.Status == taskCompleted {
				done++
			}
		}
		return done == 1
	})
	close(release)
	// The cancelled task auto-clears while the finished one lingers.
	tt.Advance(taskCompletedRetention + 200*time.Millisecond)
	pumpUntil(t, tt, "cancelled task auto-cleared", func() bool {
		_, ok := app.tasks.get(task.ID)
		return !ok
	})
}

func TestTaskStoreEventsAndClearAll(t *testing.T) {
	store := newTaskStore()
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	store.nowFn = func() time.Time { return now }

	var events []appTaskEvent
	unsub := store.subscribe(func(ev appTaskEvent) { events = append(events, ev) })

	id := store.addTask("Uploading a.png", taskTypeDriveUpload, taskInProgress, nil)
	store.setProgress(id, 0.4, "stage one")
	store.finishTask(id, taskCompleted, "done", "", map[string]any{"fileId": "f-1"})
	failID := store.addTask("Publishing", taskTypePostPublish, taskInProgress, nil)
	store.finishTask(failID, taskFailed, "", "boom", nil)

	kinds := map[appTaskEventKind]int{}
	for _, ev := range events {
		kinds[ev.Kind]++
	}
	if kinds[taskEventCreated] != 2 || kinds[taskEventProgress] == 0 || kinds[taskEventCompleted] != 1 || kinds[taskEventFailed] != 1 {
		t.Fatalf("events = %+v", events)
	}
	for _, ev := range events {
		if ev.TaskID == id && ev.Kind == taskEventCompleted && ev.Result["fileId"] != "f-1" {
			t.Errorf("completed event result = %+v", ev.Result)
		}
		if ev.TaskID == failID && ev.Kind == taskEventFailed && ev.ErrorMessage != "boom" {
			t.Errorf("failed event error = %q", ev.ErrorMessage)
		}
	}
	unsub()
	events = nil
	store.setProgress(failID, 0.9, "ignored")
	if len(events) != 0 {
		t.Errorf("events after unsubscribe = %+v", events)
	}

	// clearCompletedOlderThan keeps active tasks and recent completions.
	now = now.Add(time.Minute)
	oldID := store.addTask("old", taskTypeDriveUpload, taskInProgress, nil)
	store.finishTask(oldID, taskCompleted, "", "", nil)
	now = now.Add(time.Minute)
	recentID := store.addTask("recent", taskTypeDriveUpload, taskInProgress, nil)
	store.finishTask(recentID, taskCompleted, "", "", nil)
	activeID := store.addTask("active", taskTypeDriveUpload, taskInProgress, nil)
	store.clearCompletedOlderThan(now.Add(-30 * time.Second))
	remaining := map[string]bool{}
	for _, task := range store.list() {
		remaining[task.ID] = true
	}
	if remaining[oldID] || !remaining[recentID] || !remaining[activeID] {
		t.Errorf("clearCompletedOlderThan left %v", remaining)
	}
	store.clearAll()
	if len(store.list()) != 0 {
		t.Errorf("clearAll left %+v", store.list())
	}
}

func TestTaskSheetCountAndClearAll(t *testing.T) {
	src := &uploadStub{extendedSource: &extendedSource{fakeSource: &fakeSource{}}}
	app, tt := newTestApp(src, 1280, 820)
	defer tt.Close()
	tt.Frame()

	app.tasks.addTask("Uploading a.png", taskTypeDriveUpload, taskInProgress, nil)
	app.tasks.addTask("Publishing", taskTypePostPublish, taskInProgress, nil)
	pumpUntil(t, tt, "task pill", func() bool {
		return tt.HasText("Uploading a.png") && tt.HasText(locales.TaskMoreCount("1"))
	})
	tt.Advance(600 * time.Millisecond) // lane in (320 ms) then the sentence unfolds (200 + 300 ms)
	tt.Frame()
	if err := tt.Click("Uploading a.png"); err != nil {
		t.Fatalf("open task sheet: %v", err)
	}
	pumpUntil(t, tt, "task sheet count", func() bool { return tt.HasText(locales.TasksTotalCount("2")) })
	if err := tt.Click(locales.TasksClearAll()); err != nil {
		t.Fatalf("clear all: %v", err)
	}
	pumpUntil(t, tt, "tasks emptied", func() bool {
		return len(app.tasks.list()) == 0 && tt.HasText(locales.TasksEmpty())
	})
}

// TestUploadPreparesVideoAndAudioMedia proves the upload manager hands local
// video and audio files to the media plugin before the request: a video's
// metadata and JPEG thumbnail land on the FileUpload's client analysis and
// derivatives, an audio file's parameters in its analysis, and a file the
// plugin cannot probe still uploads.
func TestUploadPreparesVideoAndAudioMedia(t *testing.T) {
	cases := []struct {
		name     string
		mimeType string
		result   *media.Result
		err      error
		wantOpts media.Options
		check    func(t *testing.T, up network.FileUpload)
	}{
		{
			name:     "video",
			mimeType: "video/mp4",
			result: &media.Result{
				Info: media.Info{
					Width: 1920, Height: 1080, Rotation: 270, HasVideo: true, HasAudio: true,
					Duration: 5 * time.Second, SampleRate: 44100, Channels: 2,
				},
				Thumbnail: []byte("\xff\xd8thumb"),
			},
			wantOpts: media.Options{Thumbnail: true, MaxWidth: 320, Quality: 50},
			check: func(t *testing.T, up network.FileUpload) {
				if up.Analysis["width"] != 1920 || up.Analysis["height"] != 1080 {
					t.Errorf("video analysis size = %v", up.Analysis)
				}
				if up.Analysis["duration_ms"] != int64(5000) || up.Analysis["rotation"] != 270 {
					t.Errorf("video analysis timing = %v", up.Analysis)
				}
				// 1920x1080 turned a quarter is a 9:16 portrait clip.
				if up.Analysis["aspect_ratio"] != "9:16" {
					t.Errorf("video aspect_ratio = %v, want 9:16", up.Analysis["aspect_ratio"])
				}
				if string(up.Thumbnail) != "\xff\xd8thumb" || up.ThumbnailMime != "image/jpeg" {
					t.Errorf("thumbnail = %q %q", up.Thumbnail, up.ThumbnailMime)
				}
			},
		},
		{
			name:     "audio",
			mimeType: "audio/mp4",
			result: &media.Result{
				Info: media.Info{
					Duration: 500 * time.Millisecond, HasAudio: true, SampleRate: 44100, Channels: 1,
				},
			},
			wantOpts: media.Options{Thumbnail: false, MaxWidth: 320, Quality: 50},
			check: func(t *testing.T, up network.FileUpload) {
				if up.Analysis["duration_ms"] != int64(500) || up.Analysis["sample_rate"] != 44100 || up.Analysis["channels"] != 1 {
					t.Errorf("audio analysis = %v", up.Analysis)
				}
				if len(up.Thumbnail) != 0 {
					t.Errorf("audio upload carried a %d-byte thumbnail", len(up.Thumbnail))
				}
			},
		},
		{
			name:     "probe fails",
			mimeType: "video/mp4",
			err:      errors.New("no decoder"),
			wantOpts: media.Options{Thumbnail: true, MaxWidth: 320, Quality: 50},
			check: func(t *testing.T, up network.FileUpload) {
				if len(up.Analysis) != 0 || len(up.Thumbnail) != 0 {
					t.Errorf("failed probe left analysis=%v thumbnail=%d", up.Analysis, len(up.Thumbnail))
				}
			},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			src := &uploadStub{extendedSource: &extendedSource{fakeSource: &fakeSource{}}}
			app, tt := newTestApp(src, 1280, 820)
			defer tt.Close()
			tt.Frame()
			path := filepath.Join(t.TempDir(), "clip.bin")
			if err := os.WriteFile(path, []byte("media-bytes"), 0o600); err != nil {
				t.Fatal(err)
			}
			var gotPath string
			var gotOpts media.Options
			called := make(chan struct{})
			app.uploads.probeMedia = func(ctx context.Context, p string, o media.Options) (*media.Result, error) {
				gotPath, gotOpts = p, o
				close(called)
				return c.result, c.err
			}
			entry := app.uploads.start(app.realtime.ctx, "key-"+c.name, network.FileUpload{
				Name: "clip.bin", MimeType: c.mimeType, Path: path, Usage: "post",
			})
			pumpUntil(t, tt, "upload done", func() bool {
				select {
				case <-entry.done:
					return true
				default:
					return false
				}
			})
			select {
			case <-called:
			default:
				t.Fatal("media probe was not called")
			}
			if gotPath != path || gotOpts != c.wantOpts {
				t.Errorf("probe args = %q %+v, want %q %+v", gotPath, gotOpts, path, c.wantOpts)
			}
			up, ok := src.lastUpload()
			if !ok {
				t.Fatal("upload did not reach the network source")
			}
			c.check(t, up)
		})
	}
}

// TestUploadSkipsProbeForInMemoryMedia proves a pasted payload without a
// path is uploaded as-is: the plugin reads files, so there is nothing to
// probe.
func TestUploadSkipsProbeForInMemoryMedia(t *testing.T) {
	src := &uploadStub{extendedSource: &extendedSource{fakeSource: &fakeSource{}}}
	app, tt := newTestApp(src, 1280, 820)
	defer tt.Close()
	tt.Frame()
	app.uploads.probeMedia = func(context.Context, string, media.Options) (*media.Result, error) {
		t.Error("probe called for an in-memory payload")
		return nil, nil
	}
	entry := app.uploads.start(app.realtime.ctx, "key-mem", network.FileUpload{
		Name: "clip.mp4", MimeType: "video/mp4", Data: []byte("video"), Usage: "post",
	})
	pumpUntil(t, tt, "upload done", func() bool {
		select {
		case <-entry.done:
			return true
		default:
			return false
		}
	})
	up, ok := src.lastUpload()
	if !ok || len(up.Analysis) != 0 || len(up.Thumbnail) != 0 {
		t.Errorf("in-memory upload = %+v (present=%v)", up, ok)
	}
}
