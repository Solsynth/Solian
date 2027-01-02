package network

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	// driveDirectUploadMaxSize is the largest file the proxied direct
	// multipart upload carries; larger files use the chunked API, as
	// Solian's FileUploader does (two 5 MB chunks).
	driveDirectUploadMaxSize = 10 << 20
	// driveChunkSize is the default chunk of the chunked upload API.
	driveChunkSize = 5 << 20
	// driveChunkConcurrency is how many chunks upload at once.
	driveChunkConcurrency = 3
)

// UploadStage names a step of a drive upload, matching Solian's
// DriveUploadStage so task metadata carries the same words.
type UploadStage string

const (
	StagePreparing            UploadStage = "preparing"
	StageHashing              UploadStage = "hashing"
	StagePreparingMedia       UploadStage = "preparing_media"
	StageCreatingUpload       UploadStage = "creating_upload"
	StageUploadingSource      UploadStage = "uploading_source"
	StageUploadingThumbnail   UploadStage = "uploading_thumbnail"
	StageUploadingCompression UploadStage = "uploading_compression"
	StageFinalizing           UploadStage = "finalizing"
	StageFallingBack          UploadStage = "falling_back"
	StageCompleted            UploadStage = "completed"
)

// UploadStatus is one progress report from a drive upload. Progress is the
// overall weighted fraction (source 0.82, thumbnail 0.06, compression 0.07,
// finalizing 0.95-1), while the per-stage fields feed the task details card.
type UploadStatus struct {
	Stage          UploadStage
	Progress       float64
	StageProgress  float64
	Source         float64
	Transmission   float64
	Thumbnail      float64
	Compression    float64
	UploadedChunks int
	TotalChunks    int
	FileSize       int64
}

// UploadReport receives a drive upload's status as its stages change. It is
// called from the upload goroutine.
type UploadReport func(UploadStatus)

// CloudFileObject is the stored object of a cloud file: its size, hash and
// media metadata live here, while the file row carries the name and URL.
type CloudFileObject struct {
	ID             string         `json:"id"`
	Size           int64          `json:"size"`
	Meta           map[string]any `json:"meta"`
	MimeType       string         `json:"mime_type"`
	Hash           string         `json:"hash"`
	HasCompression bool           `json:"has_compression"`
	HasThumbnail   bool           `json:"has_thumbnail"`
}

// CloudFile is a file in Solar Drive (SnCloudFile).
type CloudFile struct {
	ID         string           `json:"id"`
	AccountID  string           `json:"account_id"`
	Name       string           `json:"name"`
	MimeType   string           `json:"mime_type"`
	StorageURL string           `json:"storage_url"`
	Usage      string           `json:"usage"`
	Object     *CloudFileObject `json:"object"`
	FileMeta   map[string]any   `json:"file_meta"`
	UserMeta   map[string]any   `json:"user_meta"`
	Size       int64            `json:"size"`
	Hash       string           `json:"hash"`
	Width      float64          `json:"width"`
	Height     float64          `json:"height"`
	Blurhash   string           `json:"blurhash"`
	CreatedAt  time.Time        `json:"created_at"`
}

// FileSize is the stored object's size, falling back to a top-level size.
func (f CloudFile) FileSize() int64 {
	if f.Object != nil && f.Object.Size > 0 {
		return f.Object.Size
	}
	return f.Size
}

// FileHash is the content hash of the stored object.
func (f CloudFile) FileHash() string {
	if f.Object != nil && strings.TrimSpace(f.Object.Hash) != "" {
		return f.Object.Hash
	}
	return f.Hash
}

// FileWidth is the media width from the object metadata.
func (f CloudFile) FileWidth() float64 {
	if f.Object != nil {
		if v, ok := f.Object.Meta["width"].(float64); ok {
			return v
		}
	}
	return f.Width
}

// FileHeight is the media height from the object metadata.
func (f CloudFile) FileHeight() float64 {
	if f.Object != nil {
		if v, ok := f.Object.Meta["height"].(float64); ok {
			return v
		}
	}
	return f.Height
}

// FileBlurHash is the blurhash placeholder from the object metadata.
func (f CloudFile) FileBlurHash() string {
	if f.Blurhash != "" {
		return f.Blurhash
	}
	for _, meta := range []map[string]any{f.FileMeta, f.objectMeta()} {
		for _, key := range []string{"blurhash", "blur"} {
			if h, ok := meta[key].(string); ok && strings.TrimSpace(h) != "" {
				return strings.TrimSpace(h)
			}
		}
	}
	return ""
}

func (f CloudFile) objectMeta() map[string]any {
	if f.Object == nil {
		return nil
	}
	return f.Object.Meta
}

// Attachment converts an uploaded file to the attachment shape posts and chat
// messages carry, so a freshly uploaded file renders exactly like a fetched one.
func (f CloudFile) Attachment() Attachment {
	return Attachment{
		ID:       f.ID,
		Name:     f.Name,
		MimeType: f.MimeType,
		URL:      f.StorageURL,
		Width:    f.FileWidth(),
		Height:   f.FileHeight(),
		Size:     f.FileSize(),
		Blurhash: f.FileBlurHash(),
		FileMeta: f.FileMeta,
	}
}

// FilePool is a storage pool available to the signed-in account.
type FilePool struct {
	ID            string         `json:"id"`
	Name          string         `json:"name"`
	Description   string         `json:"description"`
	PolicyConfig  map[string]any `json:"policy_config"`
	BillingConfig map[string]any `json:"billing_config"`
}

// FileUpload is one file to upload to Solar Drive. Path names a file on disk;
// Data carries in-memory bytes (a pasted picture) when Path is empty. The
// media fields mirror Solian's client-side analysis: Analysis is the
// client_analysis payload (dimensions, blurhash), and Compression is an
// optional smaller derivative uploaded beside the source.
type FileUpload struct {
	Name            string
	MimeType        string
	Path            string
	Data            []byte
	Usage           string
	PoolID          string
	Analysis        map[string]any
	Compression     []byte
	CompressionMime string
	Thumbnail       []byte
	ThumbnailMime   string
}

// UploadProgress receives the fraction of the file sent, 0 to 1. Kept for
// callers that only care about the overall fraction.
type UploadProgress func(fraction float64)

func (u FileUpload) size() (int64, error) {
	if u.Path != "" {
		info, err := os.Stat(u.Path)
		if err != nil {
			return 0, err
		}
		return info.Size(), nil
	}
	return int64(len(u.Data)), nil
}

// Size is the file's byte length, zero when the path cannot be read.
func (u FileUpload) Size() int64 {
	n, _ := u.size()
	return n
}

func (u FileUpload) hasThumbnail() bool {
	return len(u.Thumbnail) > 0
}

func (u FileUpload) hasCompression() bool {
	if len(u.Compression) == 0 || strings.TrimSpace(u.CompressionMime) == "" {
		return false
	}
	// Video compression derivatives are made by the server, not the client.
	return !strings.HasPrefix(strings.ToLower(u.MimeType), "video/")
}

// source returns a readable stream of the file and its size. Close reports
// whether a disk file was opened.
func (u FileUpload) source() (io.ReadSeeker, func(), int64, error) {
	if u.Path != "" {
		f, err := os.Open(u.Path)
		if err != nil {
			return nil, nil, 0, err
		}
		info, err := f.Stat()
		if err != nil {
			_ = f.Close()
			return nil, nil, 0, err
		}
		return f, func() { _ = f.Close() }, info.Size(), nil
	}
	data := u.Data
	return bytes.NewReader(data), func() {}, int64(len(data)), nil
}

// resolveNameAndType fills the upload's display name and MIME type: explicit
// values win, then the extension, then a content sniff of the first bytes.
func (u FileUpload) resolveNameAndType() (string, string) {
	name := strings.TrimSpace(u.Name)
	if name == "" {
		if u.Path != "" {
			name = filepath.Base(u.Path)
		} else {
			name = "upload.bin"
		}
	}
	mimeType := strings.TrimSpace(u.MimeType)
	if mimeType == "" && u.Path != "" {
		mimeType = mime.TypeByExtension(strings.ToLower(filepath.Ext(name)))
	}
	if mimeType == "" {
		var head []byte
		if u.Path != "" {
			if f, err := os.Open(u.Path); err == nil {
				buf := make([]byte, 512)
				n, _ := f.Read(buf)
				_ = f.Close()
				head = buf[:n]
			}
		} else if len(u.Data) > 0 {
			head = u.Data[:min(len(u.Data), 512)]
		}
		if len(head) > 0 {
			mimeType = http.DetectContentType(head)
		}
	}
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}
	// mime.TypeByExtension may add parameters; the API stores the bare type.
	if i := strings.IndexByte(mimeType, ';'); i >= 0 {
		mimeType = strings.TrimSpace(mimeType[:i])
	}
	return name, mimeType
}

func hashReader(r io.Reader) (string, error) {
	h := sha256.New()
	if _, err := io.Copy(h, r); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// progressReader reports how many bytes were read from it, throttled to
// whole percents so a fast transfer does not flood the UI.
type progressReader struct {
	r        io.Reader
	total    int64
	sent     int64
	lastPct  int
	progress func(float64)
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	if n > 0 && p.progress != nil && p.total > 0 {
		p.sent += int64(n)
		pct := int(p.sent * 100 / p.total)
		if pct > 100 {
			pct = 100
		}
		if pct != p.lastPct {
			p.lastPct = pct
			p.progress(float64(pct) / 100)
		}
	}
	return n, err
}

// uploadTracker folds the per-stage progress of one upload into the single
// status stream the task overlay shows, with the same weightings Solian's
// uploader uses (source 82%, thumbnail 6%, compression 7%, finalizing 5%).
type uploadTracker struct {
	mu       sync.Mutex
	report   UploadReport
	status   UploadStatus
	last     float64
	hasThumb bool
	hasComp  bool
}

func newUploadTracker(report UploadReport, size int64, hasThumb, hasComp bool) *uploadTracker {
	t := &uploadTracker{hasThumb: hasThumb, hasComp: hasComp}
	t.status = UploadStatus{Stage: StagePreparing, FileSize: size}
	if report != nil {
		// Wrap so the callback runs outside the tracker's lock.
		inner := report
		t.report = func(st UploadStatus) { inner(st) }
	}
	return t
}

func (t *uploadTracker) overallLocked() float64 {
	st := t.status
	switch st.Stage {
	case StageCompleted:
		return 1
	case StageFinalizing:
		return 0.95 + 0.05*clamp01(st.StageProgress)
	case StageUploadingSource, StageUploadingThumbnail, StageUploadingCompression, StageFallingBack:
		p := 0.82 * clamp01(st.Source)
		if t.hasThumb {
			p += 0.06 * clamp01(st.Thumbnail)
		}
		if t.hasComp {
			p += 0.07 * clamp01(st.Compression)
		}
		return p
	}
	return t.last
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func (t *uploadTracker) update(fn func(*UploadStatus)) {
	if t == nil {
		return
	}
	t.mu.Lock()
	fn(&t.status)
	if t.status.Stage == StageCompleted {
		t.status.Progress = 1
	} else {
		p := t.overallLocked()
		if p < t.last {
			p = t.last
		}
		t.status.Progress = p
	}
	t.last = t.status.Progress
	st := t.status
	report := t.report
	t.mu.Unlock()
	if report != nil {
		report(st)
	}
}

func (t *uploadTracker) begin(stage UploadStage) {
	t.update(func(st *UploadStatus) {
		st.Stage = stage
		st.StageProgress = 0
	})
}

func (t *uploadTracker) beginDone(stage UploadStage) {
	t.update(func(st *UploadStatus) {
		st.Stage = stage
		st.StageProgress = 1
	})
}

func (t *uploadTracker) source(p float64) {
	t.update(func(st *UploadStatus) {
		st.Stage = StageUploadingSource
		st.Source = clamp01(p)
		st.Transmission = clamp01(p)
		st.StageProgress = clamp01(p)
	})
}

func (t *uploadTracker) thumbnail(p float64) {
	t.update(func(st *UploadStatus) {
		st.Stage = StageUploadingThumbnail
		st.Thumbnail = clamp01(p)
		st.StageProgress = clamp01(p)
	})
}

func (t *uploadTracker) compression(p float64) {
	t.update(func(st *UploadStatus) {
		st.Stage = StageUploadingCompression
		st.Compression = clamp01(p)
		st.StageProgress = clamp01(p)
	})
}

func (t *uploadTracker) chunks(uploaded, total int) {
	t.update(func(st *UploadStatus) {
		st.UploadedChunks = uploaded
		st.TotalChunks = total
	})
}

func (t *uploadTracker) finalizing(p float64) {
	t.update(func(st *UploadStatus) {
		st.Stage = StageFinalizing
		st.StageProgress = clamp01(p)
	})
}

func (t *uploadTracker) complete() {
	t.update(func(st *UploadStatus) {
		st.Stage = StageCompleted
		st.StageProgress = 1
		if st.Source == 0 {
			st.Source = 1
			st.Transmission = 1
		}
	})
}

// uploadHTTPClient returns the client used for upload bodies and presigned
// PUTs: the client's transport, with no whole-request timeout (the context
// bounds the transfer instead of a 20 s read window).
func (c *Client) uploadHTTPClient() *http.Client {
	var transport http.RoundTripper
	if c.HTTP != nil {
		transport = c.HTTP.Transport
	}
	return &http.Client{Transport: transport}
}

func (c *Client) newUploadRequestWithToken(ctx context.Context, method, endpoint string, body io.Reader, length int64, contentType, token string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return nil, err
	}
	if length >= 0 {
		req.ContentLength = length
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "SolianNext/0.1 (IUF)")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	return req, nil
}

func (c *Client) newUploadRequest(ctx context.Context, method, endpoint string, body io.Reader, length int64, contentType string, auth bool) (*http.Request, error) {
	token := ""
	if auth {
		token = c.ensureValidToken(ctx)
	}
	return c.newUploadRequestWithToken(ctx, method, endpoint, body, length, contentType, token)
}

// uploadJSON sends a JSON body and reads the response, returning the status
// and body so callers can branch on 202 or fall back on 404.
func (c *Client) uploadJSON(ctx context.Context, method, path string, payload any) (int, []byte, error) {
	var reqBody []byte
	var length int64 = -1
	if payload != nil {
		var err error
		reqBody, err = json.Marshal(payload)
		if err != nil {
			return 0, nil, err
		}
		length = int64(len(reqBody))
	}
	resp, err := c.doWithAuthRetry(ctx, c.uploadHTTPClient(), true, func(tok string) (*http.Request, error) {
		var body io.Reader
		if reqBody != nil {
			body = bytes.NewReader(reqBody)
		}
		return c.newUploadRequestWithToken(ctx, method, c.Server+path, body, length, "application/json", tok)
	})
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return resp.StatusCode, nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return resp.StatusCode, raw, newAPIError(resp, raw, path)
	}
	return resp.StatusCode, raw, nil
}

// parseCloudFileResponse unwraps the shapes an upload endpoint answers with:
// the file itself, or wrapped in file / file_info / data.
func parseCloudFileResponse(raw []byte) (CloudFile, error) {
	var wrapper map[string]json.RawMessage
	if err := json.Unmarshal(raw, &wrapper); err != nil {
		return CloudFile{}, err
	}
	for _, key := range []string{"file", "file_info"} {
		if inner, ok := wrapper[key]; ok && len(bytes.TrimSpace(inner)) > 0 && string(bytes.TrimSpace(inner)) != "null" {
			var file CloudFile
			if err := json.Unmarshal(inner, &file); err == nil && file.ID != "" {
				return file, nil
			}
		}
	}
	if data, ok := wrapper["data"]; ok && len(bytes.TrimSpace(data)) > 0 && string(bytes.TrimSpace(data)) != "null" {
		if file, err := parseCloudFileResponse(data); err == nil {
			return file, nil
		}
	}
	var file CloudFile
	if err := json.Unmarshal(raw, &file); err != nil {
		return CloudFile{}, err
	}
	if file.ID == "" {
		return CloudFile{}, errors.New("upload response carried no file")
	}
	return file, nil
}

// ListFilePools lists the storage pools the signed-in account may upload to.
func (c *Client) ListFilePools(ctx context.Context) ([]FilePool, error) {
	var pools []FilePool
	if _, err := c.getJSON(ctx, "/drive/pools", nil, &pools); err != nil {
		return nil, err
	}
	return pools, nil
}

// DefaultPoolID picks the first pool the server lists, as Solian's
// resolveDefaultPoolId does when no pool is configured.
func (c *Client) DefaultPoolID(ctx context.Context) string {
	pools, err := c.ListFilePools(ctx)
	if err != nil || len(pools) == 0 {
		return ""
	}
	return pools[0].ID
}

type uploadPrepareResponse struct {
	TaskID               string `json:"task_id"`
	UploadURL            string `json:"upload_url"`
	ContentType          string `json:"content_type"`
	UseProxiedUpload     bool   `json:"use_proxied_upload"`
	ThumbnailUploadURL   string `json:"thumbnail_upload_url"`
	CompressionUploadURL string `json:"compression_upload_url"`
	CompressionMimeType  string `json:"compression_mime_type"`
}

type uploadCreateResponse struct {
	FileExists bool       `json:"file_exists"`
	File       *CloudFile `json:"file"`
	TaskID     string     `json:"task_id"`
	ChunkSize  int        `json:"chunk_size"`
}

type uploadProgressResponse struct {
	Status string     `json:"status"`
	Error  string     `json:"error"`
	File   *CloudFile `json:"file"`
}

// UploadFile uploads one file to Solar Drive and returns the created cloud
// file. It follows Solian's FileUploader: the presigned S3 direct flow first
// (falling back when the pool is proxied), the direct multipart endpoint for
// files up to two chunks, and the chunked API for larger ones. report sees
// the stage transitions the task overlay and details card show.
func (c *Client) UploadFile(ctx context.Context, upload FileUpload, report UploadReport) (CloudFile, error) {
	name, mimeType := upload.resolveNameAndType()
	upload.Name = name
	upload.MimeType = mimeType

	source, closeSource, size, err := upload.source()
	if err != nil {
		return CloudFile{}, err
	}
	defer closeSource()

	tracker := newUploadTracker(report, size, upload.hasThumbnail(), upload.hasCompression())
	tracker.begin(StagePreparing)

	if len(upload.Analysis) > 0 || len(upload.Compression) > 0 || len(upload.Thumbnail) > 0 {
		tracker.beginDone(StagePreparingMedia)
	}
	tracker.begin(StageHashing)
	hash, err := hashReader(source)
	if err != nil {
		return CloudFile{}, err
	}
	if _, err := source.Seek(0, io.SeekStart); err != nil {
		return CloudFile{}, err
	}
	tracker.beginDone(StageHashing)

	file, supported, err := c.uploadViaS3Direct(ctx, upload, source, size, hash, tracker)
	if err != nil {
		return CloudFile{}, err
	}
	if supported {
		tracker.complete()
		return file, nil
	}
	tracker.begin(StageFallingBack)

	if size <= driveDirectUploadMaxSize {
		file, err := c.uploadDirect(ctx, upload, source, size, tracker)
		if err == nil {
			tracker.complete()
			return file, nil
		}
		var apiErr *APIError
		if !errors.As(err, &apiErr) || (apiErr.Status != http.StatusRequestEntityTooLarge && apiErr.Status != http.StatusUnsupportedMediaType) {
			return CloudFile{}, err
		}
		if _, err := source.Seek(0, io.SeekStart); err != nil {
			return CloudFile{}, err
		}
	}

	file, err = c.uploadChunked(ctx, upload, source, size, hash, tracker)
	if err != nil {
		return CloudFile{}, err
	}
	tracker.complete()
	return file, nil
}

// putUploadBytes PUTs a buffered body to a presigned or derivative URL with
// no auth header, reporting progress through onProgress.
func (c *Client) putUploadBytes(ctx context.Context, endpoint string, data []byte, contentType string, onProgress func(float64)) error {
	reader := &progressReader{r: bytes.NewReader(data), total: int64(len(data)), progress: onProgress}
	req, err := c.newUploadRequest(ctx, http.MethodPut, endpoint, reader, int64(len(data)), contentType, false)
	if err != nil {
		return err
	}
	resp, err := c.uploadHTTPClient().Do(req)
	if err != nil {
		return err
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	_ = resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return newAPIError(resp, raw, "upload")
	}
	if onProgress != nil {
		onProgress(1)
	}
	return nil
}

// uploadViaS3Direct runs the presigned flow: prepare, PUT the bytes (and any
// client-made thumbnail/compression derivatives) straight to the pool, then
// complete. supported is false when the pool answers use_proxied_upload (or
// does not implement prepare), telling the caller to fall back.
func (c *Client) uploadViaS3Direct(ctx context.Context, upload FileUpload, source io.ReadSeeker, size int64, hash string, tracker *uploadTracker) (file CloudFile, supported bool, err error) {
	payload := map[string]any{
		"file_name":    upload.Name,
		"file_size":    size,
		"content_type": upload.MimeType,
		"hash":         hash,
	}
	if upload.PoolID != "" {
		payload["pool_id"] = upload.PoolID
	}
	if upload.Usage != "" {
		payload["usage"] = upload.Usage
	}
	if len(upload.Analysis) > 0 {
		payload["client_analysis"] = upload.Analysis
	}
	if upload.hasThumbnail() {
		payload["want_thumbnail"] = true
	}
	if upload.hasCompression() {
		payload["want_compression"] = true
		payload["compression_mime_type"] = upload.CompressionMime
	}
	tracker.begin(StageCreatingUpload)
	status, raw, err := c.uploadJSON(ctx, http.MethodPost, "/drive/files/upload/prepare", payload)
	if err != nil {
		var apiErr *APIError
		if errors.As(err, &apiErr) && (apiErr.Status == http.StatusNotFound || apiErr.Status == http.StatusMethodNotAllowed || apiErr.Status == http.StatusNotImplemented) {
			return CloudFile{}, false, nil
		}
		return CloudFile{}, false, err
	}
	_ = status
	var prepared uploadPrepareResponse
	if err := json.Unmarshal(raw, &prepared); err != nil {
		return CloudFile{}, false, nil
	}
	if prepared.UseProxiedUpload || prepared.UploadURL == "" || prepared.TaskID == "" {
		return CloudFile{}, false, nil
	}
	tracker.beginDone(StageCreatingUpload)

	contentType := prepared.ContentType
	if strings.TrimSpace(contentType) == "" {
		contentType = upload.MimeType
	}
	if _, err := source.Seek(0, io.SeekStart); err != nil {
		return CloudFile{}, false, err
	}

	putCtx, cancelPut := context.WithCancel(ctx)
	defer cancelPut()
	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		firstErr error
	)
	recordErr := func(e error) {
		mu.Lock()
		if firstErr == nil {
			firstErr = e
			cancelPut()
		}
		mu.Unlock()
	}
	derive := func(url, mimeType string, data []byte, report func(float64)) {
		if url == "" || len(data) == 0 {
			return
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			report(0)
			if err := c.putUploadBytes(putCtx, url, data, mimeType, report); err != nil {
				recordErr(err)
			}
		}()
	}
	thumbnailURL := prepared.ThumbnailUploadURL
	if upload.hasThumbnail() && thumbnailURL != "" {
		mimeType := upload.ThumbnailMime
		if mimeType == "" {
			mimeType = "image/jpeg"
		}
		derive(thumbnailURL, mimeType, upload.Thumbnail, tracker.thumbnail)
	}
	compressionURL := prepared.CompressionUploadURL
	if upload.hasCompression() && compressionURL != "" {
		mimeType := upload.CompressionMime
		if prepared.CompressionMimeType != "" {
			mimeType = prepared.CompressionMimeType
		}
		derive(compressionURL, mimeType, upload.Compression, tracker.compression)
	}

	// The source PUT streams from disk and reports progress as it sends.
	tracker.source(0)
	wg.Add(1)
	go func() {
		defer wg.Done()
		reader := &progressReader{r: source, total: size, progress: tracker.source}
		req, err := c.newUploadRequest(putCtx, http.MethodPut, prepared.UploadURL, reader, size, contentType, false)
		if err != nil {
			recordErr(err)
			return
		}
		resp, err := c.uploadHTTPClient().Do(req)
		if err != nil {
			recordErr(err)
			return
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		_ = resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			recordErr(newAPIError(resp, body, "upload"))
			return
		}
		tracker.source(1)
	}()
	wg.Wait()
	if firstErr != nil {
		return CloudFile{}, false, firstErr
	}

	tracker.finalizing(0)
	completeStatus, completeRaw, err := c.uploadJSON(ctx, http.MethodPost, "/drive/files/upload/"+url.PathEscape(prepared.TaskID)+"/complete", nil)
	if err != nil {
		return CloudFile{}, false, err
	}
	if completeStatus == http.StatusAccepted {
		file, err = c.waitForUploadComplete(ctx, prepared.TaskID, tracker)
	} else {
		file, err = parseCloudFileResponse(completeRaw)
	}
	if err != nil {
		return CloudFile{}, false, err
	}
	tracker.finalizing(1)
	return file, true, nil
}

// uploadDirect posts the file as one multipart form to the proxied direct
// endpoint. The body streams through a pipe so a large file is not held in
// memory; progress follows the bytes the transport pulls.
func (c *Client) uploadDirect(ctx context.Context, upload FileUpload, source io.ReadSeeker, size int64, tracker *uploadTracker) (CloudFile, error) {
	if _, err := source.Seek(0, io.SeekStart); err != nil {
		return CloudFile{}, err
	}
	pr, pw := io.Pipe()
	mw := multipart.NewWriter(pw)
	go func() {
		err := func() error {
			if upload.PoolID != "" {
				if err := mw.WriteField("pool_id", upload.PoolID); err != nil {
					return err
				}
			}
			if upload.Usage != "" {
				if err := mw.WriteField("usage", upload.Usage); err != nil {
					return err
				}
			}
			header := make(textproto.MIMEHeader)
			header.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename="%s"`, escapeMultipartName(upload.Name)))
			header.Set("Content-Type", upload.MimeType)
			part, err := mw.CreatePart(header)
			if err != nil {
				return err
			}
			reader := &progressReader{r: source, total: size, progress: func(p float64) {
				tracker.source(p)
			}}
			if _, err := io.Copy(part, reader); err != nil {
				return err
			}
			return mw.Close()
		}()
		_ = pw.CloseWithError(err)
	}()

	tracker.source(0)
	req, err := c.newUploadRequest(ctx, http.MethodPost, c.Server+"/drive/files/upload/direct", pr, -1, mw.FormDataContentType(), true)
	if err != nil {
		_ = pr.Close()
		return CloudFile{}, err
	}
	resp, err := c.uploadHTTPClient().Do(req)
	if err != nil {
		_ = pr.Close()
		return CloudFile{}, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return CloudFile{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return CloudFile{}, newAPIError(resp, raw, "/drive/files/upload/direct")
	}
	tracker.source(1)
	tracker.finalizing(0.5)
	return parseCloudFileResponse(raw)
}

func escapeMultipartName(name string) string {
	name = strings.ReplaceAll(name, `\`, `\\`)
	name = strings.ReplaceAll(name, `"`, `\"`)
	name = strings.ReplaceAll(name, "\r", "")
	name = strings.ReplaceAll(name, "\n", "")
	return name
}

// uploadChunked creates an upload task, sends its chunks concurrently and
// completes it, polling progress when the server finalizes asynchronously.
func (c *Client) uploadChunked(ctx context.Context, upload FileUpload, source io.ReadSeeker, size int64, hash string, tracker *uploadTracker) (CloudFile, error) {
	payload := map[string]any{
		"hash":         hash,
		"file_name":    upload.Name,
		"file_size":    size,
		"content_type": upload.MimeType,
		"chunk_size":   driveChunkSize,
	}
	if upload.PoolID != "" {
		payload["pool_id"] = upload.PoolID
	}
	if upload.Usage != "" {
		payload["usage"] = upload.Usage
	}
	if len(upload.Analysis) > 0 {
		payload["client_analysis"] = upload.Analysis
	}
	tracker.begin(StageCreatingUpload)
	_, raw, err := c.uploadJSON(ctx, http.MethodPost, "/drive/files/upload/create", payload)
	if err != nil {
		return CloudFile{}, err
	}
	var created uploadCreateResponse
	if err := json.Unmarshal(raw, &created); err != nil {
		return CloudFile{}, &DecodeError{Path: "/drive/files/upload/create", Err: err}
	}
	if created.FileExists && created.File != nil {
		tracker.source(1)
		return *created.File, nil
	}
	if created.TaskID == "" {
		return CloudFile{}, errors.New("upload task carried no id")
	}
	chunkSize := created.ChunkSize
	if chunkSize <= 0 {
		chunkSize = driveChunkSize
	}
	totalChunks := int((size + int64(chunkSize) - 1) / int64(chunkSize))
	if totalChunks < 1 {
		totalChunks = 1
	}
	tracker.beginDone(StageCreatingUpload)
	tracker.chunks(0, totalChunks)
	tracker.source(0)

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var (
		wg       sync.WaitGroup
		sem      = make(chan struct{}, driveChunkConcurrency)
		mu       sync.Mutex
		firstErr error
		sent     int64
		uploaded int
	)
	for index := 0; ; index++ {
		buf := make([]byte, chunkSize)
		n, readErr := io.ReadFull(source, buf)
		if n > 0 {
			chunk := buf[:n]
			wg.Add(1)
			sem <- struct{}{}
			go func(idx int, data []byte) {
				defer wg.Done()
				defer func() { <-sem }()
				if err := c.uploadChunk(ctx, created.TaskID, idx, data); err != nil {
					mu.Lock()
					if firstErr == nil {
						firstErr = err
						cancel()
					}
					mu.Unlock()
					return
				}
				mu.Lock()
				sent += int64(len(data))
				uploaded++
				p := 0.0
				if size > 0 {
					p = clamp01(float64(sent) / float64(size))
				}
				count := uploaded
				mu.Unlock()
				tracker.chunks(count, totalChunks)
				tracker.source(p)
			}(index, chunk)
		}
		if readErr == io.EOF || readErr == io.ErrUnexpectedEOF {
			break
		}
		if readErr != nil {
			wg.Wait()
			return CloudFile{}, readErr
		}
	}
	wg.Wait()
	if firstErr != nil {
		return CloudFile{}, firstErr
	}
	tracker.source(1)
	tracker.chunks(totalChunks, totalChunks)
	tracker.finalizing(0)

	status, completeRaw, err := c.uploadJSON(ctx, http.MethodPost, "/drive/files/upload/complete/"+url.PathEscape(created.TaskID), nil)
	if err != nil {
		return CloudFile{}, err
	}
	if status == http.StatusAccepted {
		file, err := c.waitForUploadComplete(ctx, created.TaskID, tracker)
		if err != nil {
			return CloudFile{}, err
		}
		tracker.finalizing(1)
		return file, nil
	}
	file, err := parseCloudFileResponse(completeRaw)
	if err != nil {
		return CloudFile{}, err
	}
	tracker.finalizing(1)
	return file, nil
}

func (c *Client) uploadChunk(ctx context.Context, taskID string, index int, data []byte) error {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	header := make(textproto.MIMEHeader)
	header.Set("Content-Disposition", fmt.Sprintf(`form-data; name="chunk"; filename="chunk_%d"`, index))
	header.Set("Content-Type", "application/octet-stream")
	part, err := mw.CreatePart(header)
	if err != nil {
		return err
	}
	if _, err := part.Write(data); err != nil {
		return err
	}
	if err := mw.Close(); err != nil {
		return err
	}
	path := fmt.Sprintf("/drive/files/upload/chunk/%s/%d", url.PathEscape(taskID), index)
	chunkData := buf.Bytes()
	resp, err := c.doWithAuthRetry(ctx, c.uploadHTTPClient(), true, func(tok string) (*http.Request, error) {
		return c.newUploadRequestWithToken(ctx, http.MethodPost, c.Server+path, bytes.NewReader(chunkData), int64(len(chunkData)), mw.FormDataContentType(), tok)
	})
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return newAPIError(resp, raw, path)
	}
	return nil
}

func (c *Client) waitForUploadComplete(ctx context.Context, taskID string, tracker *uploadTracker) (CloudFile, error) {
	path := "/drive/files/upload/progress/" + url.PathEscape(taskID)
	for {
		if err := ctx.Err(); err != nil {
			return CloudFile{}, err
		}
		_, raw, err := c.uploadJSON(ctx, http.MethodGet, path, nil)
		if err != nil {
			return CloudFile{}, err
		}
		var progress uploadProgressResponse
		if err := json.Unmarshal(raw, &progress); err != nil {
			return CloudFile{}, &DecodeError{Path: path, Err: err}
		}
		switch strings.ToLower(progress.Status) {
		case "completed":
			if progress.File != nil {
				return *progress.File, nil
			}
			return CloudFile{}, errors.New("upload completed without a file")
		case "failed":
			msg := strings.TrimSpace(progress.Error)
			if msg == "" {
				msg = "upload failed"
			}
			return CloudFile{}, errors.New(msg)
		}
		if tracker != nil {
			tracker.finalizing(0.5)
		}
		select {
		case <-ctx.Done():
			return CloudFile{}, ctx.Err()
		case <-time.After(time.Second):
		}
	}
}
