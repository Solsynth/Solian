package app

import (
	"bytes"
	"context"
	"errors"
	"image"
	"mime"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf"
	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	"src.solsynth.dev/islandui/iuf/plugins/media"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/transfer"
	"src.solsynth.dev/islandui/iuf/ui"
	"src.solsynth.dev/islandui/iuf/ui/netimage"
)

// UploadSource optionally uploads files to Solar Drive. The network client
// implements it; stubs in tests may too.
type UploadSource interface {
	UploadFile(ctx context.Context, upload network.FileUpload, report network.UploadReport) (network.CloudFile, error)
}

// errUploadCancelled is what waiters see when an upload is cancelled.
var errUploadCancelled = errors.New("upload cancelled")

type attachmentState uint8

const (
	attachmentUploading attachmentState = iota
	attachmentUploaded
	attachmentFailed
	attachmentCancelled
)

// uploadEntry is one in-flight (or settled) attachment upload. Entries live
// in the app's uploadManager keyed by the attachment's local id, so a publish
// or send flow joins the upload that started when the file was picked instead
// of uploading the same bytes twice, as Solian's AttachmentUploadEntry does.
type uploadEntry struct {
	key    string
	name   string
	taskID string

	cancelFn context.CancelFunc
	done     chan struct{}

	// result and err are written before done is closed; read after <-done.
	result network.CloudFile
	err    error

	// Reactive state read by attachment cards and the task overlay.
	state         *ui.Signal[attachmentState]
	progress      *ui.Signal[float64]
	indeterminate *ui.Signal[bool]
	errText       *ui.Signal[string]

	mu         sync.Mutex
	adopted    bool
	onProgress func(float64)
	finished   bool
}

func (e *uploadEntry) setProgress(f float64) {
	if f < 0 {
		f = 0
	}
	if f > 1 {
		f = 1
	}
	if cur := e.progress.Peek(); f < cur {
		return
	}
	e.progress.Set(f)
	e.mu.Lock()
	sink := e.onProgress
	e.mu.Unlock()
	if sink != nil {
		sink(f)
	}
}

// applyStatus folds a network upload status into the card's progress and
// indeterminate preparation spinner.
func (e *uploadEntry) applyStatus(st network.UploadStatus) {
	switch st.Stage {
	case network.StagePreparing, network.StageHashing, network.StagePreparingMedia, network.StageCreatingUpload:
		e.indeterminate.Set(true)
	default:
		e.indeterminate.Set(false)
	}
	if st.Progress > 0 || st.Stage != network.StagePreparing {
		e.setProgress(st.Progress)
	}
}

// cloudFile returns the uploaded file once settled.
func (e *uploadEntry) cloudFile() (network.CloudFile, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.finished || e.err != nil || e.result.ID == "" {
		return network.CloudFile{}, false
	}
	return e.result, true
}

func (e *uploadEntry) finish(file network.CloudFile, err error) {
	e.mu.Lock()
	if e.finished {
		e.mu.Unlock()
		return
	}
	e.finished = true
	e.result = file
	e.err = err
	e.mu.Unlock()
	switch {
	case err == nil:
		e.indeterminate.Set(false)
		e.progress.Set(1)
		e.state.Set(attachmentUploaded)
	case errors.Is(err, context.Canceled) || errors.Is(err, errUploadCancelled):
		e.indeterminate.Set(false)
		e.state.Set(attachmentCancelled)
		e.errText.Set("")
	default:
		e.indeterminate.Set(false)
		e.state.Set(attachmentFailed)
		e.errText.Set(err.Error())
	}
	close(e.done)
}

// cancel aborts the transfer and unblocks waiters at once.
func (e *uploadEntry) cancel() {
	e.mu.Lock()
	if e.finished {
		e.mu.Unlock()
		return
	}
	e.finished = true
	e.err = errUploadCancelled
	e.mu.Unlock()
	if e.cancelFn != nil {
		e.cancelFn()
	}
	e.indeterminate.Set(false)
	e.state.Set(attachmentCancelled)
	e.errText.Set("")
	close(e.done)
}

// wait blocks until the upload settles and returns its cloud file.
func (e *uploadEntry) wait() (network.CloudFile, error) {
	<-e.done
	return e.result, e.err
}

// adoptProgress hands progress reporting to a send/publish flow, which then
// owns the task's progress for this file. Mirrors AttachmentUploadEntry.
func (e *uploadEntry) adoptProgress(sink func(float64)) {
	e.mu.Lock()
	e.adopted = true
	e.onProgress = sink
	cur := e.progress.Peek()
	e.mu.Unlock()
	if sink != nil && cur > 0 {
		sink(cur)
	}
}

// uploadManager tracks running attachment uploads for the whole app.
type uploadManager struct {
	app     *App
	mu      sync.Mutex
	entries map[string]*uploadEntry
	// probeMedia reads local video and audio metadata and thumbnails;
	// plugins/media's ProbeFile unless a test replaces it.
	probeMedia func(ctx context.Context, path string, o media.Options) (*media.Result, error)
}

func newUploadManager(a *App) *uploadManager {
	return &uploadManager{app: a, entries: map[string]*uploadEntry{}, probeMedia: media.ProbeFile}
}

func (m *uploadManager) entryFor(key string) *uploadEntry {
	if m == nil || key == "" {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.entries[key]
}

// prepareUploadMedia fills an upload's client_analysis and any client-made
// derivatives from the local file, as Solian's client media preparation
// does: pictures through analyzeMedia (dimensions, blurhash, compression
// derivative), videos through the media plugin (dimensions, duration,
// rotation, aspect ratio and a JPEG thumbnail) and audio through its
// metadata. A file that cannot be probed keeps the server's own analysis.
func (m *uploadManager) prepareUploadMedia(ctx context.Context, upload *network.FileUpload, apply func(network.UploadStatus)) {
	if upload == nil {
		return
	}
	mimeType := strings.ToLower(upload.MimeType)
	switch {
	case strings.HasPrefix(mimeType, "image/"):
		apply(network.UploadStatus{Stage: network.StagePreparingMedia, FileSize: upload.Size()})
		if analysis := analyzeMedia(upload.MimeType, upload.Path, upload.Data); analysis != nil {
			upload.Analysis = analysis.analysisPayload()
			upload.Compression = analysis.Compression
			upload.CompressionMime = analysis.CompressionMime
		}
	case strings.HasPrefix(mimeType, "video/"), strings.HasPrefix(mimeType, "audio/"):
		// The media plugin reads files by path; in-memory payloads keep
		// the server's analysis, as Solian's uploader does.
		if upload.Path == "" {
			return
		}
		apply(network.UploadStatus{Stage: network.StagePreparingMedia, FileSize: upload.Size()})
		probe := m.probeMedia
		if probe == nil {
			probe = media.ProbeFile
		}
		video := strings.HasPrefix(mimeType, "video/")
		res, err := probe(ctx, upload.Path, media.Options{
			Thumbnail: video,
			MaxWidth:  media.DefaultMaxWidth,
			Quality:   media.DefaultQuality,
		})
		if err != nil || res == nil {
			return
		}
		if video && res.HasVideo {
			upload.Analysis = videoAnalysisPayload(res.Info)
			if len(res.Thumbnail) > 0 {
				upload.Thumbnail = res.Thumbnail
				upload.ThumbnailMime = "image/jpeg"
			}
			return
		}
		if res.HasAudio {
			if payload := audioAnalysisPayload(res.Info); len(payload) > 0 {
				upload.Analysis = payload
			}
		}
	}
}

// videoAnalysisPayload is the client_analysis of a video upload, matching
// Solian's probeLocalVideo: coded dimensions, duration, display rotation and
// aspect ratio.
func videoAnalysisPayload(info media.Info) map[string]any {
	out := map[string]any{}
	if info.Width > 0 {
		out["width"] = info.Width
	}
	if info.Height > 0 {
		out["height"] = info.Height
	}
	if info.Duration > 0 {
		out["duration_ms"] = info.Duration.Milliseconds()
	}
	out["rotation"] = info.Rotation
	if ratio := info.AspectRatio(); ratio != "" {
		out["aspect_ratio"] = ratio
	}
	return out
}

// audioAnalysisPayload is the client_analysis of an audio upload, matching
// Solian's probeLocalAudio.
func audioAnalysisPayload(info media.Info) map[string]any {
	out := map[string]any{}
	if info.Duration > 0 {
		out["duration_ms"] = info.Duration.Milliseconds()
	}
	if info.SampleRate > 0 {
		out["sample_rate"] = info.SampleRate
	}
	if info.Channels > 0 {
		out["channels"] = info.Channels
	}
	return out
}

// start returns the running upload for key, launching upload when none exists.
// Must be called on the UI thread.
func (m *uploadManager) start(c *ui.Context, key string, upload network.FileUpload) *uploadEntry {
	if m == nil || key == "" {
		return nil
	}
	m.mu.Lock()
	if existing, ok := m.entries[key]; ok {
		m.mu.Unlock()
		return existing
	}
	ctx, cancel := context.WithCancel(context.Background())
	entry := &uploadEntry{
		key:           key,
		name:          upload.Name,
		cancelFn:      cancel,
		done:          make(chan struct{}),
		state:         ui.NewSignal(attachmentUploading),
		progress:      ui.NewSignal[float64](0),
		indeterminate: ui.NewSignal(true),
		errText:       ui.NewSignal(""),
	}
	m.entries[key] = entry
	m.mu.Unlock()

	taskID := ""
	if m.app != nil && m.app.tasks != nil {
		taskID = m.app.tasks.addTask(locales.TaskUploadingFile(upload.Name), taskTypeDriveUpload, taskInProgress, map[string]any{
			"fileSize":    upload.Size(),
			"stage":       string(network.StagePreparing),
			"totalChunks": 1,
		})
		m.app.tasks.setCancel(taskID, entry.cancel)
	}
	entry.taskID = taskID

	go func() {
		source, ok := m.app.querySource().(UploadSource)
		var (
			file network.CloudFile
			err  error
		)
		apply := func(st network.UploadStatus) {
			c.Post(func() {
				if entry.state.Peek() != attachmentUploading {
					return
				}
				entry.applyStatus(st)
				if m.app.tasks != nil && taskID != "" {
					m.app.tasks.updateTask(taskID, func(t *appTask) {
						applyUploadStatus(t, st)
					})
				}
			})
		}
		if !ok {
			err = errors.New("file uploads are not available")
		} else {
			// Client media analysis runs before the request so the prepare
			// call carries client_analysis and the thumbnail or compression
			// derivative.
			m.prepareUploadMedia(ctx, &upload, apply)
			file, err = source.UploadFile(ctx, upload, func(st network.UploadStatus) {
				apply(st)
			})
		}
		c.Post(func() {
			entry.finish(file, err)
			if m.app.tasks == nil || taskID == "" {
				return
			}
			if err != nil {
				msg := locales.TaskUploadFailed(upload.Name)
				if errors.Is(err, context.Canceled) || errors.Is(err, errUploadCancelled) {
					m.app.tasks.finishTask(taskID, taskCancelled, msg, "", nil)
				} else {
					m.app.tasks.finishTask(taskID, taskFailed, msg, err.Error(), nil)
				}
				return
			}
			m.app.tasks.finishTask(taskID, taskCompleted, locales.TaskUploadedFile(upload.Name), "", map[string]any{
				"fileId": file.ID,
			})
		})
	}()
	return entry
}

// restart forgets any settled entry for key and starts a fresh upload.
func (m *uploadManager) restart(c *ui.Context, key string, upload network.FileUpload) *uploadEntry {
	m.forget(key)
	return m.start(c, key, upload)
}

// cancel aborts the upload for key unless a send/publish flow adopted it.
func (m *uploadManager) cancel(key string) {
	if m == nil {
		return
	}
	m.mu.Lock()
	entry := m.entries[key]
	if entry == nil {
		m.mu.Unlock()
		return
	}
	entry.mu.Lock()
	adopted := entry.adopted
	entry.mu.Unlock()
	if adopted {
		m.mu.Unlock()
		return
	}
	delete(m.entries, key)
	m.mu.Unlock()
	entry.cancel()
	if m.app != nil && m.app.tasks != nil && entry.taskID != "" {
		m.app.tasks.finishTask(entry.taskID, taskCancelled, locales.TaskUploadCanceled(entry.name), "", nil)
	}
}

// forget drops the entry for key, cancelling it if it is still running.
func (m *uploadManager) forget(key string) {
	if m == nil {
		return
	}
	m.mu.Lock()
	entry := m.entries[key]
	delete(m.entries, key)
	m.mu.Unlock()
	if entry != nil {
		entry.cancel()
	}
}

// cancelMissing drops every entry whose key is not in kept.
func (m *uploadManager) cancelMissing(kept map[string]bool) {
	if m == nil {
		return
	}
	m.mu.Lock()
	var drop []*uploadEntry
	for key, entry := range m.entries {
		if kept[key] {
			continue
		}
		delete(m.entries, key)
		drop = append(drop, entry)
	}
	m.mu.Unlock()
	for _, entry := range drop {
		entry.mu.Lock()
		adopted := entry.adopted
		entry.mu.Unlock()
		if !adopted {
			entry.cancel()
		}
	}
}

// cancelTask cancels the upload owned by a task id, as the task sheet's
// cancel button does.
func (m *uploadManager) cancelTask(taskID string) {
	if m == nil || taskID == "" {
		return
	}
	m.mu.Lock()
	var target *uploadEntry
	for key, entry := range m.entries {
		if entry.taskID == taskID {
			target = entry
			delete(m.entries, key)
			break
		}
	}
	m.mu.Unlock()
	if target != nil {
		target.cancel()
	}
}

// composerAttachment is a local attachment of the post composer or the chat
// composer: the file it was picked or pasted from, its display metadata and
// the upload entry tracking it.
type composerAttachment struct {
	ID       string
	Name     string
	MimeType string
	Size     int64
	Path     string
	Data     []byte
	// Width, Height and Preview come from decoding the picture when the file
	// was picked, so the preview card has its shape before upload finishes.
	Width, Height int
	URL           string
	Preview       *ui.Bitmap
	Entry         *uploadEntry
}

func (a composerAttachment) kind() string {
	mimeType := strings.ToLower(a.MimeType)
	switch {
	case strings.HasPrefix(mimeType, "image/"):
		return "image"
	case strings.HasPrefix(mimeType, "video/"):
		return "video"
	case strings.HasPrefix(mimeType, "audio/"):
		return "audio"
	}
	return "file"
}

func (a composerAttachment) icon() iui.Icon {
	switch a.kind() {
	case "image":
		return iui.GlyphIcon(icons.MaterialImage)
	case "video":
		return iui.GlyphIcon(icons.MaterialMovie)
	case "audio":
		return iui.GlyphIcon(icons.MaterialMusicNote)
	}
	return iui.GlyphIcon(icons.MaterialDescription)
}

// ratio is the picture's width/height when known, zero otherwise.
func (a composerAttachment) ratio() float32 {
	if a.Width > 0 && a.Height > 0 {
		return float32(a.Width) / float32(a.Height)
	}
	return 0
}

// uploadFile builds the network upload request for the attachment.
func (a composerAttachment) uploadFile(usage string) network.FileUpload {
	return network.FileUpload{
		Name:     a.Name,
		MimeType: a.MimeType,
		Path:     a.Path,
		Data:     a.Data,
		Usage:    usage,
	}
}

// inspectAttachment reads the picture's dimensions and a scaled preview
// bitmap once, at attach time.
func inspectAttachment(att *composerAttachment) {
	if att.kind() != "image" {
		return
	}
	raw := readFileBytes(att.Path, att.Data)
	if len(raw) == 0 {
		return
	}
	if cfg, _, err := image.DecodeConfig(bytes.NewReader(raw)); err == nil {
		att.Width, att.Height = cfg.Width, cfg.Height
	}
	att.Preview = previewBitmap(att.MimeType, raw)
}

// pendingAttachment is a file picked or pasted, before it joins a composer's
// attachment list.
type pendingAttachment struct {
	Name     string
	MimeType string
	Path     string
	Data     []byte
	Size     int64
}

var attachmentSeq atomic.Uint64

func guessMimeType(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	if mt := mime.TypeByExtension(ext); mt != "" {
		if i := strings.IndexByte(mt, ';'); i >= 0 {
			mt = strings.TrimSpace(mt[:i])
		}
		return mt
	}
	switch ext {
	case ".md", ".markdown":
		return "text/markdown"
	case ".webp":
		return "image/webp"
	case ".heic":
		return "image/heic"
	}
	return "application/octet-stream"
}

// pendingFromPaths turns picked file paths into attachments, skipping
// unreadable ones.
func pendingFromPaths(paths []string) []pendingAttachment {
	var out []pendingAttachment
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil || info.IsDir() {
			continue
		}
		name := filepath.Base(path)
		out = append(out, pendingAttachment{
			Name:     name,
			MimeType: guessMimeType(name),
			Path:     path,
			Size:     info.Size(),
		})
	}
	return out
}

// clipboardAttachments reads pasted pictures and files from the clipboard.
func clipboardAttachments(c *ui.Context) []pendingAttachment {
	if c == nil {
		return nil
	}
	data := c.Clipboard().Data(transfer.PNG, transfer.FileList, transfer.URIList)
	if len(data.Items()) == 0 {
		return nil
	}
	var out []pendingAttachment
	for _, item := range data.Items() {
		if png, err := item.Read(transfer.PNG); err == nil && len(png) > 0 {
			out = append(out, pendingAttachment{
				Name:     "image.png",
				MimeType: "image/png",
				Data:     png,
				Size:     int64(len(png)),
			})
		}
	}
	if paths, err := data.Files(); err == nil {
		out = append(out, pendingFromPaths(paths)...)
	}
	return out
}

// defaultPickFiles opens the system file picker for one or more files,
// limited to filters when any are given.
func defaultPickFiles(multiple bool, filters []iuf.FileFilter) ([]string, error) {
	paths, err := iuf.Dialog.Open(iuf.OpenDialogOptions{
		Title:    locales.AttachFiles(),
		Multiple: multiple,
		Filters:  filters,
	})
	return paths, err
}

// addAttachments appends picked or pasted files to a composer's attachment
// list and starts uploading each one immediately, as Solian's auto upload
// does. Must be called on the UI thread.
func (a *App) addAttachments(c *ui.Context, sig *ui.Signal[[]*composerAttachment], items []pendingAttachment, usage string) int {
	if sig == nil || len(items) == 0 {
		return 0
	}
	cur := sig.Peek()
	existingPaths := map[string]bool{}
	for _, att := range cur {
		if att.Path != "" {
			existingPaths[att.Path] = true
		}
	}
	next := append([]*composerAttachment(nil), cur...)
	added := 0
	for _, item := range items {
		if item.Path != "" && existingPaths[item.Path] {
			continue
		}
		existingPaths[item.Path] = true
		id := "file:" + item.Path
		if item.Path == "" {
			// A pasted picture has no path: give each paste its own key.
			id = "paste-" + formatSeq(attachmentSeq.Add(1))
		}
		att := &composerAttachment{
			ID:       id,
			Name:     item.Name,
			MimeType: item.MimeType,
			Size:     item.Size,
			Path:     item.Path,
			Data:     item.Data,
		}
		if att.MimeType == "" {
			att.MimeType = guessMimeType(att.Name)
		}
		inspectAttachment(att)
		att.Entry = a.uploads.start(c, att.ID, att.uploadFile(usage))
		next = append(next, att)
		added++
	}
	if added > 0 {
		sig.Set(next)
	}
	return added
}

func formatSeq(n uint64) string {
	const digits = "0123456789"
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = digits[n%10]
		n /= 10
	}
	return string(buf[i:])
}

// pickAndAttach opens the system file picker off the UI thread and adds the
// chosen files to the composer.
func (a *App) pickAndAttach(c *ui.Context, sig *ui.Signal[[]*composerAttachment], usage string, filters []iuf.FileFilter) {
	if c == nil || sig == nil {
		return
	}
	pick := a.shell.pickFiles
	if pick == nil {
		pick = defaultPickFiles
	}
	go func() {
		paths, err := pick(true, filters)
		if err != nil || len(paths) == 0 {
			return
		}
		items := pendingFromPaths(paths)
		if len(items) == 0 {
			return
		}
		c.Post(func() {
			a.addAttachments(c, sig, items, usage)
		})
	}()
}

// attachPasted attaches clipboard pictures and files. It reports whether the
// paste was consumed: when the clipboard also holds text, the caller keeps
// letting the text paste as usual.
func (a *App) attachPasted(c *ui.Context, sig *ui.Signal[[]*composerAttachment], usage, text string) bool {
	items := clipboardAttachments(c)
	if len(items) == 0 {
		return false
	}
	a.addAttachments(c, sig, items, usage)
	return strings.TrimSpace(text) == ""
}

// removeAttachment drops one attachment from a composer list and cancels its
// upload when nothing else needs it.
func (a *App) removeAttachment(sig *ui.Signal[[]*composerAttachment], id string) {
	if sig == nil {
		return
	}
	cur := sig.Peek()
	next := make([]*composerAttachment, 0, len(cur))
	for _, att := range cur {
		if att.ID == id {
			a.uploads.cancel(id)
			continue
		}
		next = append(next, att)
	}
	sig.Set(next)
}

// retryAttachment restarts a failed or cancelled upload in place.
func (a *App) retryAttachment(c *ui.Context, sig *ui.Signal[[]*composerAttachment], id, usage string) {
	if c == nil || sig == nil {
		return
	}
	cur := sig.Peek()
	next := append([]*composerAttachment(nil), cur...)
	for i, att := range next {
		if att.ID != id || att.Entry == nil {
			continue
		}
		state := att.Entry.state.Peek()
		if state == attachmentUploading || state == attachmentUploaded {
			return
		}
		cp := *att
		cp.Entry = a.uploads.restart(c, att.ID, att.uploadFile(usage))
		next[i] = &cp
		sig.Set(next)
		return
	}
}

// clearAttachments drops every attachment of a composer, cancelling uploads
// that no send flow adopted.
func (a *App) clearAttachments(sig *ui.Signal[[]*composerAttachment]) {
	if sig == nil {
		return
	}
	cur := sig.Peek()
	sig.Set(nil)
	for _, att := range cur {
		a.uploads.cancel(att.ID)
	}
}

// uploadedAttachmentIDs waits for the uploads of atts (joining running ones)
// and returns the cloud file ids in order. onProgress, when set, receives the
// overall fraction across the attachments.
func (a *App) uploadedAttachmentIDs(atts []*composerAttachment, onProgress func(done, total int, fraction float64)) ([]string, error) {
	if len(atts) == 0 {
		return nil, nil
	}
	ids := make([]string, 0, len(atts))
	for i, att := range atts {
		entry := att.Entry
		if entry == nil {
			if strings.TrimSpace(att.ID) == "" {
				return nil, errors.New("attachment has no upload")
			}
			if onProgress != nil {
				onProgress(i, len(atts), 1)
			}
			ids = append(ids, att.ID)
			continue
		}
		if onProgress != nil {
			idx := i
			entry.adoptProgress(func(f float64) {
				onProgress(idx, len(atts), f)
			})
		}
		file, err := entry.wait()
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(file.ID) == "" {
			return nil, errors.New("upload returned no file")
		}
		ids = append(ids, file.ID)
	}
	return ids, nil
}

// attachmentStrip renders the composer's local attachments as a wrapped row
// of preview cards, each with its thumbnail, upload progress and actions.
func (a *App) attachmentStrip(sig *ui.Signal[[]*composerAttachment], usage string, compact bool) {
	if sig == nil {
		return
	}
	ui.Dynamic(func() {
		atts := sig.Get()
		if len(atts) == 0 {
			return
		}
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Gap(8),
			s.Wrap(true), s.Align(s.Center),
		)).Children(func() {
			for _, att := range atts {
				a.attachmentChip(sig, att, usage, compact)
			}
		})
	})
}

// attachmentTileWidth is the card width: 196 DIPs in the post composer, 168
// in the narrower chat composer.
func attachmentTileWidth(compact bool) float32 {
	if compact {
		return 168
	}
	return 196
}

const attachmentTileHeight float32 = 112

// attachmentChip is one attachment preview card, after Solian's
// AttachmentPreview: a picture thumbnail (local or uploaded) or a file card,
// a scrim with the upload progress while uploading, a status chip that
// cancels or retries the upload, and a delete button.
func (a *App) attachmentChip(sig *ui.Signal[[]*composerAttachment], att *composerAttachment, usage string, compact bool) {
	width := attachmentTileWidth(compact)
	card := ui.ButtonBase().Label(att.Name).Style(s.Of(
		s.Direction(s.Vertical), s.Width(width), s.Height(attachmentTileHeight), s.NoShrink(true),
		s.Radius(iui.RadiusControl), s.Overflow(s.Clip),
		s.Background(iui.CardBg),
		s.Padding(0),
	))

	// Clicking an uploaded image opens the same lightbox posts use.
	if att.kind() == "image" {
		hero := composeHeroTag{att: att}
		ui.Hero(hero, card, ui.HeroOptions{Animation: iui.HeroMotion, ScaleContent: true})
		card.OnClick(func() {
			if att.Entry == nil {
				if strings.TrimSpace(att.ID) == "" {
					return
				}
				existing := network.Attachment{
					ID: att.ID, Name: att.Name, MimeType: att.MimeType,
					URL: att.URL, Width: float64(att.Width), Height: float64(att.Height),
					Size: att.Size,
				}
				if network.AttachmentURL(a.session.server, existing) == "" {
					return
				}
				a.openLightbox([]network.Attachment{existing}, 0, hero)
				return
			}
			file, ok := att.Entry.cloudFile()
			if !ok {
				return
			}
			url := network.AttachmentURL(a.session.server, file.Attachment())
			if url == "" {
				return
			}
			a.openLightbox([]network.Attachment{file.Attachment()}, 0, hero)
		})
	}

	card.Children(func() {
		a.attachmentCardBackdrop(att)
		// Scrim with the upload progress while the transfer runs.
		ui.Dynamic(func() {
			if att.Entry == nil {
				return
			}
			state := att.Entry.state.Get()
			if state != attachmentUploading {
				if state == attachmentFailed {
					ui.Box().Style(s.Of(
						s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0),
						s.Padding(6, 8), s.Background(s.RGBA(0, 0, 0, 0.55)),
						s.Align(s.Center), s.Justify(s.Center),
					)).Children(func() {
						ui.Text(att.Entry.errText.Get()).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(10.5), s.TextColor(s.RGB(255, 255, 255)),
							s.MaxLines(2),
						))
					})
				}
				return
			}
			progress := att.Entry.progress.Get()
			ui.Box().Style(s.Of(
				s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0),
				s.Padding(8, 10), s.Background(s.RGBA(0, 0, 0, 0.52)),
				s.Align(s.Center), s.Justify(s.Center), s.Gap(4),
			)).Children(func() {
				if att.Entry.indeterminate.Get() {
					iui.ProgressRing(iui.ProgressRingOptions{
						Size:   18,
						Stroke: 2,
						Color:  s.RGB(255, 255, 255),
						Track:  s.Transparent,
						Value:  func() float32 { return -1 },
						Label:  locales.UploadingPercent(""),
					})
				} else {
					ui.ProgressBar(func() float64 { return att.Entry.progress.Get() }).Style(s.Of(
						s.Width(width-32), s.Height(4), s.TextColor(s.RGB(255, 255, 255)),
					))
				}
				ui.Text(locales.UploadingPercent(formatSeq(uint64(int(progress*100 + 0.5))))).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(10.5), s.FontWeight(s.Semibold),
					s.TextColor(s.RGB(255, 255, 255)),
				))
			})
		})

		// Top row: status chip on the left, delete on the right.
		ui.Row().Style(s.Of(
			s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0),
			s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween),
			s.Padding(6, 6), s.Gap(4),
		)).Children(func() {
			a.attachmentStatusChip(sig, att, usage, compact)
			remove := ui.ButtonBase().Label(locales.RemoveAttachment(att.Name)).Tooltip(locales.RemoveAttachment(att.Name)).Style(s.Of(
				s.Width(24), s.Height(24), s.NoShrink(true), s.Radius(12),
				s.Align(s.Center), s.Justify(s.Center),
				s.Background(s.RGBA(0, 0, 0, 0.45)), s.TextColor(s.RGB(255, 255, 255)),
				s.Hover(s.Background(s.RGBA(0, 0, 0, 0.65))),
				iui.ButtonMotion,
			))
			remove.OnClick(func() { a.removeAttachment(sig, att.ID) })
			remove.Children(func() {
				iui.GlyphIcon(icons.MaterialClose).Element(14).Style(s.Of(s.Width(14), s.Height(14)))
			})
		})
	})
}

// attachmentCardBackdrop paints the picture (local preview or uploaded file)
// or the non-image file card behind the tile's overlays.
func (a *App) attachmentCardBackdrop(att *composerAttachment) {
	file, uploaded := network.CloudFile{}, false
	if att.Entry != nil {
		file, uploaded = att.Entry.cloudFile()
	}
	if att.kind() == "image" {
		shown := false
		if uploaded {
			url := network.AttachmentURL(a.session.server, file.Attachment())
			if url != "" {
				ui.Box().Style(s.Of(
					s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0),
				)).Children(func() {
					netimage.Image(url, netimage.Options{
						Fit:      ui.Cover,
						Blurhash: file.FileBlurHash(),
					}).Style(s.Of(s.Width(s.Fill), s.Height(s.Fill)))
				})
				shown = true
			}
		}
		if !shown && att.Entry == nil && strings.TrimSpace(att.ID) != "" {
			existing := network.Attachment{
				ID: att.ID, Name: att.Name, MimeType: att.MimeType,
				URL: att.URL, Width: float64(att.Width), Height: float64(att.Height),
				Size: att.Size,
			}
			if url := network.AttachmentURL(a.session.server, existing); url != "" {
				ui.Box().Style(s.Of(
					s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0),
				)).Children(func() {
					netimage.Image(url, netimage.Options{Fit: ui.Cover}).Style(s.Of(
						s.Width(s.Fill), s.Height(s.Fill),
					))
				})
				shown = true
			}
		}
		if !shown && att.Preview != nil {
			ui.Box().Style(s.Of(
				s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0),
			)).Children(func() {
				ui.Image(att.Preview).Fit(ui.Cover).Style(s.Of(s.Width(s.Fill), s.Height(s.Fill)))
			})
			shown = true
		}
		if !shown {
			ui.Box().Style(s.Of(
				s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0),
				s.Background(iui.PrimarySoft), s.TextColor(iui.Primary),
				s.Align(s.Center), s.Justify(s.Center),
			)).Children(func() {
				att.icon().Element(28).Style(s.Of(s.Width(28), s.Height(28)))
			})
		}
		return
	}
	ui.Column().Style(s.Of(
		s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0),
		s.Align(s.Center), s.Justify(s.Center), s.Gap(6), s.Padding(10, 26, 8, 8),
	)).Children(func() {
		ui.Box().Style(s.Of(
			s.Width(36), s.Height(36), s.Radius(10), s.Background(iui.PrimarySoft),
			s.TextColor(iui.Primary), s.Align(s.Center), s.Justify(s.Center),
		)).Children(func() {
			att.icon().Element(18).Style(s.Of(s.Width(18), s.Height(18)))
		})
		ui.Text(att.Name).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(11.5), s.FontWeight(s.Semibold),
			s.TextColor(iui.BaseContent), s.SingleLine(true), s.MaxWidth(140),
		))
		ui.Text(formatFileSize(att.Size)).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(10), s.TextColor(iui.Dim),
		))
	})
}

// attachmentStatusChip is the card's "Cancel upload" / "Retry" / "On cloud"
// affordance, matching Solian's AttachmentPreview status chip.
func (a *App) attachmentStatusChip(sig *ui.Signal[[]*composerAttachment], att *composerAttachment, usage string, compact bool) {
	if att.Entry == nil {
		if strings.TrimSpace(att.ID) == "" {
			return
		}
		chip := ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4),
			s.Height(24), s.Padding(0, 7), s.Radius(10),
			s.Background(iui.Success), s.TextColor(s.RGB(255, 255, 255)),
		))
		chip.Children(func() {
			iui.GlyphIcon(icons.MaterialCloudDone).Element(13).Style(s.Of(s.Width(13), s.Height(13)))
			if !compact {
				ui.Text(locales.AttachmentOnCloud()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(10.5), s.FontWeight(s.Semibold),
				))
			}
		})
		return
	}
	ui.Dynamic(func() {
		state := att.Entry.state.Get()
		switch state {
		case attachmentUploaded:
			chip := ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4),
				s.Height(24), s.Padding(0, 7), s.Radius(10),
				s.Background(iui.Success), s.TextColor(s.RGB(255, 255, 255)),
			))
			chip.Children(func() {
				iui.GlyphIcon(icons.MaterialCloudDone).Element(13).Style(s.Of(s.Width(13), s.Height(13)))
				if !compact {
					ui.Text(locales.AttachmentOnCloud()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(10.5), s.FontWeight(s.Semibold),
					))
				}
			})
			return
		case attachmentUploading:
			cancelBtn := ui.ButtonBase().Label(locales.CancelUpload()).Tooltip(locales.CancelUpload()).Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4),
				s.Height(24), s.Padding(0, 7), s.Radius(10),
				s.Background(iui.Error), s.TextColor(s.RGB(255, 255, 255)),
			))
			cancelBtn.OnClick(func() {
				if att.Entry != nil {
					att.Entry.cancel()
				}
			})
			cancelBtn.Children(func() {
				iui.GlyphIcon(icons.MaterialClose).Element(13).Style(s.Of(s.Width(13), s.Height(13)))
				if !compact {
					ui.Text(locales.CancelUpload()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(10.5), s.FontWeight(s.Semibold),
					))
				}
			})
		default:
			retry := ui.ButtonBase().Label(locales.RetryUpload()).Tooltip(locales.RetryUpload()).Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4),
				s.Height(24), s.Padding(0, 7), s.Radius(10),
				s.Background(iui.Primary), s.TextColor(s.RGB(255, 255, 255)),
			))
			retry.OnClick(func() {
				a.retryAttachment(ui.Current(), sig, att.ID, usage)
			})
			retry.Children(func() {
				iui.GlyphIcon(icons.MaterialRefresh).Element(13).Style(s.Of(s.Width(13), s.Height(13)))
				if !compact {
					ui.Text(locales.RetryUpload()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(10.5), s.FontWeight(s.Semibold),
					))
				}
			})
		}
	})
}
