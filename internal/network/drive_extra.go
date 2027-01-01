package network

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// DriveFile is a Solar Drive file row with the hierarchy, permission and
// metadata fields the browser and the file detail screen read. The common
// fields (name, mime type, storage URL, object metadata, timestamps) come
// from CloudFile.
type DriveFile struct {
	CloudFile
	Description        string                `json:"description"`
	Indexed            bool                  `json:"indexed"`
	IsFolder           bool                  `json:"is_folder"`
	IsMarkedRecycle    bool                  `json:"is_marked_recycle"`
	ParentID           string                `json:"parent_id"`
	PoolID             string                `json:"pool_id"`
	ResourceIdentifier string                `json:"resource_identifier"`
	ApplicationType    string                `json:"application_type"`
	SensitiveMarks     []int                 `json:"sensitive_marks"`
	Children           []DriveFile           `json:"children,omitempty"`
	ChildrenCount      int                   `json:"children_count"`
	PermissionStatus   *FilePermissionStatus `json:"permission_status"`
	UploadedAt         *time.Time            `json:"uploaded_at"`
	ExpiredAt          *time.Time            `json:"expired_at"`
	UpdatedAt          time.Time             `json:"updated_at"`
	DeletedAt          *time.Time            `json:"deleted_at"`
}

// FolderMimeType is the MIME type the file server gives folders.
const FolderMimeType = "folder/folder"

// IsDirectory reports whether the row is a folder. The server marks folders
// with is_folder and also serves them the folder MIME type; accept either so
// a partial response still navigates.
func (f DriveFile) IsDirectory() bool {
	return f.IsFolder || strings.EqualFold(f.MimeType, FolderMimeType)
}

// FilePermissionStatus is the caller's effective permission on a file, as
// the server evaluates it for the signed-in account.
type FilePermissionStatus struct {
	Readable      bool   `json:"readable"`
	Writable      bool   `json:"writable"`
	Deletable     bool   `json:"deletable"`
	Shareable     bool   `json:"shareable"`
	Manageable    bool   `json:"manageable"`
	Visibility    string `json:"visibility"`
	InheritACL    bool   `json:"inherit_acl"`
	EffectiveMask uint32 `json:"effective_mask"`
	InheritedFrom string `json:"inherited_from"`
}

// FilePermission is one direct permission grant on a file
// (SnFilePermission on the wire).
type FilePermission struct {
	ID          string     `json:"id,omitempty"`
	FileID      string     `json:"file_id"`
	SubjectType string     `json:"subject_type"`
	SubjectID   string     `json:"subject_id"`
	Permission  string     `json:"permission"`
	CreatedAt   *time.Time `json:"created_at,omitempty"`
	UpdatedAt   *time.Time `json:"updated_at,omitempty"`
	DeletedAt   *time.Time `json:"deleted_at,omitempty"`
}

// DriveFilePage is one page of a drive listing, with the server's X-Total
// in Total when it sent the header.
type DriveFilePage struct {
	Items []DriveFile
	Total int
}

// DriveListQuery is the filter/paging shape the drive listing endpoints
// share: GET /drive/files/me, /drive/files/root/children and
// /drive/files/{id}/children.
type DriveListQuery struct {
	Offset         int
	Take           int
	Query          string
	Extension      string
	Order          string
	OrderDesc      *bool
	PoolID         string
	Usage          string
	ContentType    string
	IsFolder       *bool
	HasThumbnail   *bool
	HasCompression *bool
	Recycled       *bool
}

// values builds the query parameters the server's parseListQuery reads.
func (q DriveListQuery) values(defaultTake int) url.Values {
	v := url.Values{}
	offset := q.Offset
	if offset < 0 {
		offset = 0
	}
	v.Set("offset", strconv.Itoa(offset))
	take := q.Take
	if take <= 0 {
		take = defaultTake
	}
	v.Set("take", strconv.Itoa(take))
	if s := strings.TrimSpace(q.Query); s != "" {
		v.Set("query", s)
	}
	if s := strings.TrimSpace(q.Extension); s != "" {
		v.Set("extension", strings.TrimPrefix(strings.ToLower(s), "."))
	}
	if s := strings.TrimSpace(q.Order); s != "" {
		v.Set("order", s)
	}
	desc := true
	if q.OrderDesc != nil {
		desc = *q.OrderDesc
	}
	v.Set("orderDesc", strconv.FormatBool(desc))
	if s := strings.TrimSpace(q.PoolID); s != "" {
		v.Set("pool", s)
	}
	if s := strings.TrimSpace(q.Usage); s != "" {
		v.Set("usage", s)
	}
	if s := strings.TrimSpace(q.ContentType); s != "" {
		v.Set("content_type", s)
	}
	if q.IsFolder != nil {
		v.Set("is_folder", strconv.FormatBool(*q.IsFolder))
	}
	if q.HasThumbnail != nil {
		v.Set("has_thumbnail", strconv.FormatBool(*q.HasThumbnail))
	}
	if q.HasCompression != nil {
		v.Set("has_compression", strconv.FormatBool(*q.HasCompression))
	}
	if q.Recycled != nil {
		v.Set("recycled", strconv.FormatBool(*q.Recycled))
	}
	return v
}

// FilePoolCreate is the payload that creates a storage pool. The server
// requires a name and a storage_config; the other fields are optional.
type FilePoolCreate struct {
	Name          string         `json:"name"`
	Description   string         `json:"description,omitempty"`
	StorageConfig map[string]any `json:"storage_config"`
	BillingConfig map[string]any `json:"billing_config,omitempty"`
	PolicyConfig  map[string]any `json:"policy_config,omitempty"`
	IsHidden      bool           `json:"is_hidden,omitempty"`
}

func (c *Client) driveFilePage(ctx context.Context, path string, q DriveListQuery, defaultTake int) (DriveFilePage, error) {
	var items []DriveFile
	total, err := c.getJSON(ctx, path, q.values(defaultTake), &items)
	if err != nil {
		return DriveFilePage{}, err
	}
	if items == nil {
		items = []DriveFile{}
	}
	return DriveFilePage{Items: items, Total: total}, nil
}

// ListMyFiles lists every file the signed-in account owns, regardless of
// the folder hierarchy (GET /drive/files/me).
func (c *Client) ListMyFiles(ctx context.Context, q DriveListQuery) (DriveFilePage, error) {
	return c.driveFilePage(ctx, "/drive/files/me", q, 20)
}

// ListRootChildren lists the files and folders at the root of the folder
// hierarchy (GET /drive/files/root/children).
func (c *Client) ListRootChildren(ctx context.Context, q DriveListQuery) (DriveFilePage, error) {
	return c.driveFilePage(ctx, "/drive/files/root/children", q, 50)
}

// ListFolderChildren lists the files and folders inside parentID
// (GET /drive/files/{parentID}/children).
func (c *Client) ListFolderChildren(ctx context.Context, parentID string, q DriveListQuery) (DriveFilePage, error) {
	parentID = strings.TrimSpace(parentID)
	if parentID == "" {
		return DriveFilePage{}, errors.New("drive: folder id is required")
	}
	return c.driveFilePage(ctx, "/drive/files/"+url.PathEscape(parentID)+"/children", q, 50)
}

// ListFolders lists only folders: at the root when parentID is empty, inside
// parentID otherwise. The server has no dedicated folder endpoint; folders
// are the children listing narrowed with is_folder=true.
func (c *Client) ListFolders(ctx context.Context, parentID string, q DriveListQuery) (DriveFilePage, error) {
	isFolder := true
	q.IsFolder = &isFolder
	parentID = strings.TrimSpace(parentID)
	if parentID == "" {
		return c.ListRootChildren(ctx, q)
	}
	return c.ListFolderChildren(ctx, parentID, q)
}

// GetDriveFile fetches one file's full metadata (GET /drive/files/{id}/info).
func (c *Client) GetDriveFile(ctx context.Context, id string) (DriveFile, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return DriveFile{}, errors.New("drive: file id is required")
	}
	var file DriveFile
	if _, err := c.getJSON(ctx, "/drive/files/"+url.PathEscape(id)+"/info", nil, &file); err != nil {
		return DriveFile{}, err
	}
	return file, nil
}

// ListFileReferences lists every cloud file sharing the same underlying
// storage object (GET /drive/files/{id}/references).
func (c *Client) ListFileReferences(ctx context.Context, id string) ([]DriveFile, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, errors.New("drive: file id is required")
	}
	var items []DriveFile
	if _, err := c.getJSON(ctx, "/drive/files/"+url.PathEscape(id)+"/references", nil, &items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []DriveFile{}
	}
	return items, nil
}

// ListFilePermissions lists the direct permission rows on a file
// (GET /drive/files/{id}/permissions).
func (c *Client) ListFilePermissions(ctx context.Context, id string) ([]FilePermission, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, errors.New("drive: file id is required")
	}
	var items []FilePermission
	if _, err := c.getJSON(ctx, "/drive/files/"+url.PathEscape(id)+"/permissions", nil, &items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []FilePermission{}
	}
	return items, nil
}

// UpdateFileName renames a file (PATCH /drive/files/{id}) and returns the
// updated row.
func (c *Client) UpdateFileName(ctx context.Context, id, name string) (DriveFile, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return DriveFile{}, errors.New("drive: file id is required")
	}
	var file DriveFile
	if err := c.patchJSON(ctx, "/drive/files/"+url.PathEscape(id), map[string]any{"name": name}, &file); err != nil {
		return DriveFile{}, err
	}
	return file, nil
}

// UpdateFilePermissions replaces the direct permission set of a file
// (PUT /drive/files/{id}/permissions).
func (c *Client) UpdateFilePermissions(ctx context.Context, id string, items []FilePermission) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return errors.New("drive: file id is required")
	}
	if items == nil {
		items = []FilePermission{}
	}
	return c.putJSON(ctx, "/drive/files/"+url.PathEscape(id)+"/permissions", map[string]any{"items": items}, nil)
}

// DeleteFile permanently deletes a file (DELETE /drive/files/{id}).
func (c *Client) DeleteFile(ctx context.Context, id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return errors.New("drive: file id is required")
	}
	return c.deleteJSON(ctx, "/drive/files/"+url.PathEscape(id), nil, nil)
}

type batchDeleteResponse struct {
	Count int `json:"count"`
}

// BatchDeleteFiles permanently deletes several files
// (POST /drive/files/delete/batch) and returns how many were deleted.
func (c *Client) BatchDeleteFiles(ctx context.Context, ids []string) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	var resp batchDeleteResponse
	if err := c.postJSON(ctx, "/drive/files/delete/batch", map[string]any{"file_ids": ids}, &resp); err != nil {
		return 0, err
	}
	return resp.Count, nil
}

type batchMoveResponse struct {
	Count int `json:"count"`
}

// MoveFile moves a file into parentID, or to the root when parentID is empty
// (POST /drive/files/move/batch with one file id). indexed, when set, also
// toggles whether the file is listed in the folder hierarchy.
func (c *Client) MoveFile(ctx context.Context, id, parentID string, indexed *bool) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return errors.New("drive: file id is required")
	}
	payload := map[string]any{
		"file_ids":  []string{id},
		"parent_id": nil,
	}
	if parent := strings.TrimSpace(parentID); parent != "" {
		payload["parent_id"] = parent
	}
	if indexed != nil {
		payload["indexed"] = *indexed
	}
	var resp batchMoveResponse
	if err := c.postJSON(ctx, "/drive/files/move/batch", payload, &resp); err != nil {
		return err
	}
	if resp.Count == 0 {
		return errors.New("drive: move affected no files")
	}
	return nil
}

// CreateFolder creates a virtual folder, at the root when parentID is empty
// (POST /drive/files/folders).
func (c *Client) CreateFolder(ctx context.Context, name, parentID string) (DriveFile, error) {
	payload := map[string]any{"name": name}
	if parent := strings.TrimSpace(parentID); parent != "" {
		payload["parent_id"] = parent
	}
	var folder DriveFile
	if err := c.postJSON(ctx, "/drive/files/folders", payload, &folder); err != nil {
		return DriveFile{}, err
	}
	return folder, nil
}

// GetFilePool fetches one storage pool (GET /drive/pools/{id}).
func (c *Client) GetFilePool(ctx context.Context, id string) (FilePool, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return FilePool{}, errors.New("drive: pool id is required")
	}
	var pool FilePool
	if _, err := c.getJSON(ctx, "/drive/pools/"+url.PathEscape(id), nil, &pool); err != nil {
		return FilePool{}, err
	}
	return pool, nil
}

// CreateFilePool creates a storage pool (POST /drive/pools). The server
// answers 201 with the created pool.
func (c *Client) CreateFilePool(ctx context.Context, req FilePoolCreate) (FilePool, error) {
	if strings.TrimSpace(req.Name) == "" {
		return FilePool{}, errors.New("drive: pool name is required")
	}
	if len(req.StorageConfig) == 0 {
		return FilePool{}, errors.New("drive: pool storage config is required")
	}
	var pool FilePool
	if err := c.postJSON(ctx, "/drive/pools", req, &pool); err != nil {
		return FilePool{}, err
	}
	return pool, nil
}

// DeleteFilePool deletes a storage pool (DELETE /drive/pools/{id}).
func (c *Client) DeleteFilePool(ctx context.Context, id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return errors.New("drive: pool id is required")
	}
	return c.deleteJSON(ctx, "/drive/pools/"+url.PathEscape(id), nil, nil)
}
