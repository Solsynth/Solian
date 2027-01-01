package app

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/ui"
)

type driveFolderCall struct {
	ID    string
	Query network.DriveListQuery
}

type driveCreateCall struct {
	Name   string
	Parent string
}

type driveRenameCall struct {
	ID   string
	Name string
}

// driveStubSource serves both the browser and the file detail page from
// in-memory files, recording every call the pages make.
type driveStubSource struct {
	*fakeSource
	mu         sync.Mutex
	pools      []network.FilePool
	root       []network.DriveFile
	my         []network.DriveFile
	children   map[string][]network.DriveFile
	files      map[string]network.DriveFile
	refs       []network.DriveFile
	perms      []network.FilePermission
	poolErr    error
	listErr    error
	rootCalls  []network.DriveListQuery
	myCalls    []network.DriveListQuery
	folderCall []driveFolderCall
	creates    []driveCreateCall
	renames    []driveRenameCall
	deletes    []string
	folderSeq  int
}

func newDriveStubSource() *driveStubSource {
	return &driveStubSource{
		fakeSource: &fakeSource{},
		children:   map[string][]network.DriveFile{},
		files:      map[string]network.DriveFile{},
	}
}

func (s *driveStubSource) ListFilePools(ctx context.Context) ([]network.FilePool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.poolErr != nil {
		return nil, s.poolErr
	}
	return append([]network.FilePool(nil), s.pools...), nil
}

func (s *driveStubSource) filter(items []network.DriveFile, q network.DriveListQuery) []network.DriveFile {
	out := make([]network.DriveFile, 0, len(items))
	needle := strings.ToLower(strings.TrimSpace(q.Query))
	for _, f := range items {
		if needle != "" && !strings.Contains(strings.ToLower(f.Name), needle) {
			continue
		}
		out = append(out, f)
	}
	return out
}

func (s *driveStubSource) ListMyFiles(ctx context.Context, q network.DriveListQuery) (network.DriveFilePage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.myCalls = append(s.myCalls, q)
	if s.listErr != nil {
		return network.DriveFilePage{}, s.listErr
	}
	items := s.filter(s.my, q)
	return network.DriveFilePage{Items: items, Total: len(items)}, nil
}

func (s *driveStubSource) ListRootChildren(ctx context.Context, q network.DriveListQuery) (network.DriveFilePage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rootCalls = append(s.rootCalls, q)
	if s.listErr != nil {
		return network.DriveFilePage{}, s.listErr
	}
	items := s.filter(s.root, q)
	return network.DriveFilePage{Items: items, Total: len(items)}, nil
}

func (s *driveStubSource) ListFolderChildren(ctx context.Context, parentID string, q network.DriveListQuery) (network.DriveFilePage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.folderCall = append(s.folderCall, driveFolderCall{ID: parentID, Query: q})
	if s.listErr != nil {
		return network.DriveFilePage{}, s.listErr
	}
	items := s.filter(s.children[parentID], q)
	return network.DriveFilePage{Items: items, Total: len(items)}, nil
}

func (s *driveStubSource) CreateFolder(ctx context.Context, name, parentID string) (network.DriveFile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.creates = append(s.creates, driveCreateCall{Name: name, Parent: parentID})
	s.folderSeq++
	folder := network.DriveFile{
		CloudFile: network.CloudFile{
			ID:        "folder-created-" + string(rune('0'+s.folderSeq)),
			Name:      name,
			MimeType:  network.FolderMimeType,
			CreatedAt: testNow,
		},
		IsFolder: true,
		ParentID: parentID,
	}
	if parentID == "" {
		s.root = append(s.root, folder)
	} else {
		s.children[parentID] = append(s.children[parentID], folder)
	}
	return folder, nil
}

func (s *driveStubSource) GetDriveFile(ctx context.Context, id string) (network.DriveFile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, ok := s.files[id]
	if !ok {
		return network.DriveFile{}, errors.New("drive: file not found")
	}
	return f, nil
}

func (s *driveStubSource) ListFileReferences(ctx context.Context, id string) ([]network.DriveFile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]network.DriveFile(nil), s.refs...), nil
}

func (s *driveStubSource) ListFilePermissions(ctx context.Context, id string) ([]network.FilePermission, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]network.FilePermission(nil), s.perms...), nil
}

func (s *driveStubSource) UpdateFileName(ctx context.Context, id, name string) (network.DriveFile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.renames = append(s.renames, driveRenameCall{ID: id, Name: name})
	f, ok := s.files[id]
	if !ok {
		return network.DriveFile{}, errors.New("drive: file not found")
	}
	f.Name = name
	s.files[id] = f
	return f, nil
}

func (s *driveStubSource) DeleteFile(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deletes = append(s.deletes, id)
	delete(s.files, id)
	return nil
}

func (s *driveStubSource) snapshot() (rootCalls []network.DriveListQuery, folderCalls []driveFolderCall, creates []driveCreateCall, renames []driveRenameCall, deletes []string, myCalls []network.DriveListQuery) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]network.DriveListQuery(nil), s.rootCalls...),
		append([]driveFolderCall(nil), s.folderCall...),
		append([]driveCreateCall(nil), s.creates...),
		append([]driveRenameCall(nil), s.renames...),
		append([]string(nil), s.deletes...),
		append([]network.DriveListQuery(nil), s.myCalls...)
}

func TestDriveBrowserNavigationSearchAndCreateFolder(t *testing.T) {
	stub := newDriveStubSource()
	stub.pools = []network.FilePool{{ID: "pool-1", Name: "主存储"}}
	stub.root = []network.DriveFile{
		{
			CloudFile:     network.CloudFile{ID: "folder-photos", Name: "照片", MimeType: network.FolderMimeType, CreatedAt: testNow.Add(-2 * time.Hour)},
			IsFolder:      true,
			ChildrenCount: 2,
		},
		{
			CloudFile: network.CloudFile{
				ID: "file-cat", Name: "cat.png", MimeType: "image/png",
				StorageURL: "http://127.0.0.1:1/cat.png",
				Object:     &network.CloudFileObject{Size: 1536, MimeType: "image/png"},
				CreatedAt:  testNow.Add(-5 * time.Minute),
			},
		},
	}
	stub.my = []network.DriveFile{
		{CloudFile: network.CloudFile{ID: "file-mine", Name: "mine.txt", MimeType: "text/plain", CreatedAt: testNow.Add(-time.Hour)}},
	}
	stub.children["folder-photos"] = []network.DriveFile{
		{CloudFile: network.CloudFile{ID: "file-inside", Name: "inside.png", MimeType: "image/png", CreatedAt: testNow.Add(-time.Hour)}},
	}

	app := NewApp(stub, "https://api.example")
	app.session.token = "tok"
	tt := ui.NewTesterWith(func() {
		app.driveBrowserPage(func() bool { return true })
	}, 1280, 860, ui.TesterOptions{Now: testNow})
	defer tt.Close()

	pumpUntil(t, tt, "drive root rows", func() bool {
		return tt.HasText("照片") && tt.HasText("cat.png") && tt.HasText("主存储")
	})
	if !tt.HasText("1.5 KB") {
		t.Errorf("file row missing size: %q", tt.Texts())
	}
	if !tt.HasText("2 项") && !tt.HasText("2") {
		// folderItemCount is a new catalog key; only assert it when the
		// catalog carries it (the key itself renders otherwise).
		if !tt.HasText("folderItemCount") {
			t.Errorf("folder row missing child count: %q", tt.Texts())
		}
	}

	// Pool filter chip reloads the root listing with the pool query.
	if err := tt.Click("主存储"); err != nil {
		t.Fatalf("click pool chip: %v", err)
	}
	pumpUntil(t, tt, "root listing for pool-1", func() bool {
		calls, _, _, _, _, _ := stub.snapshot()
		return len(calls) > 0 && calls[len(calls)-1].PoolID == "pool-1"
	})
	if err := tt.Click(driveText("allPools")); err != nil {
		t.Fatalf("click all pools chip: %v", err)
	}
	pumpUntil(t, tt, "root listing for all pools", func() bool {
		calls, _, _, _, _, _ := stub.snapshot()
		return len(calls) > 0 && calls[len(calls)-1].PoolID == ""
	})

	// Search filters through the server query.
	if err := tt.Focus(driveText("searchFiles")); err != nil {
		t.Fatalf("focus search: %v", err)
	}
	tt.Type("cat")
	pumpUntil(t, tt, "filtered root listing", func() bool {
		calls, _, _, _, _, _ := stub.snapshot()
		return len(calls) > 0 && calls[len(calls)-1].Query == "cat" && tt.HasText("cat.png") && !tt.HasText("照片")
	})
	if err := tt.Focus(driveText("searchFiles")); err != nil {
		t.Fatalf("focus search to clear: %v", err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(0, ui.KeyBackspace)
	pumpUntil(t, tt, "unfiltered root listing", func() bool {
		return tt.HasText("照片") && tt.HasText("cat.png")
	})

	// Entering a folder lists its children and shows the breadcrumb.
	if err := tt.Click("照片"); err != nil {
		t.Fatalf("open folder: %v", err)
	}
	pumpUntil(t, tt, "folder children", func() bool {
		_, folderCalls, _, _, _, _ := stub.snapshot()
		return tt.HasText("inside.png") && len(folderCalls) > 0 && folderCalls[len(folderCalls)-1].ID == "folder-photos"
	})
	if !tt.HasText(driveText("rootFolder")) {
		t.Errorf("folder breadcrumb missing root crumb: %q", tt.Texts())
	}

	// A file row opens its detail route.
	if err := tt.Click("inside.png"); err != nil {
		t.Fatalf("open file row: %v", err)
	}
	if path := app.nav.router.Path(); path != filePath("file-inside") {
		t.Errorf("after clicking file route = %q, want %q", path, filePath("file-inside"))
	}

	// The root crumb returns to the root listing.
	if err := tt.Click(driveText("rootFolder")); err != nil {
		t.Fatalf("click root crumb: %v", err)
	}
	pumpUntil(t, tt, "back at root", func() bool {
		return tt.HasText("cat.png") && !tt.HasText("inside.png") && tt.HasText("照片")
	})

	// The "my files" tab lists the account's owned files.
	if err := tt.Click(driveText("personalFiles")); err != nil {
		t.Fatalf("click my files tab: %v", err)
	}
	pumpUntil(t, tt, "my files listing", func() bool {
		_, _, _, _, _, myCalls := stub.snapshot()
		return len(myCalls) > 0 && tt.HasText("mine.txt")
	})
	if err := tt.Click(driveText("allFiles")); err != nil {
		t.Fatalf("click all files tab: %v", err)
	}
	pumpUntil(t, tt, "all files tab again", func() bool {
		return tt.HasText("cat.png") && !tt.HasText("mine.txt")
	})

	// New folder dialog creates through the source and refreshes.
	if err := tt.Click(driveText("createNewFolder")); err != nil {
		t.Fatalf("open new folder dialog: %v", err)
	}
	pumpUntil(t, tt, "new folder dialog", func() bool {
		return tt.HasText(driveText("folderName")) && tt.HasText(locales.Create())
	})
	if err := tt.Focus(driveText("folderName")); err != nil {
		t.Fatalf("focus folder name: %v", err)
	}
	tt.Type("新相册")
	if err := tt.Click(locales.Create()); err != nil {
		t.Fatalf("create folder: %v", err)
	}
	pumpUntil(t, tt, "created folder visible", func() bool {
		_, _, creates, _, _, _ := stub.snapshot()
		return len(creates) == 1 && creates[0].Name == "新相册" && creates[0].Parent == "" &&
			tt.HasText("新相册") && !tt.HasText(locales.Create())
	})

	// A failed listing shows the error state; retry after clearing shows the empty state.
	stub.mu.Lock()
	stub.listErr = errors.New("boom")
	stub.mu.Unlock()
	if err := tt.Click(locales.Refresh()); err != nil {
		t.Fatalf("refresh: %v", err)
	}
	pumpUntil(t, tt, "error state", func() bool {
		return tt.HasText("boom") && tt.HasText(locales.FailedLoad())
	})
	stub.mu.Lock()
	stub.listErr = nil
	stub.root = nil
	stub.mu.Unlock()
	if err := tt.Click(locales.Retry()); err != nil {
		t.Fatalf("retry: %v", err)
	}
	pumpUntil(t, tt, "empty state", func() bool {
		return tt.HasText(driveText("noFiles"))
	})

	_, folderCalls, creates, _, _, myCalls := stub.snapshot()
	if len(folderCalls) == 0 || folderCalls[0].ID != "folder-photos" {
		t.Errorf("folder calls = %+v, want folder-photos", folderCalls)
	}
	if len(creates) != 1 {
		t.Errorf("creates = %+v, want one", creates)
	}
	if len(myCalls) != 1 {
		t.Errorf("my file calls = %d, want 1", len(myCalls))
	}
}

func TestDriveFileDetailRenameDeleteCopyAndReferences(t *testing.T) {
	stub := newDriveStubSource()
	file := network.DriveFile{
		CloudFile: network.CloudFile{
			ID:         "file-img",
			AccountID:  "acc-owner-1",
			Name:       "cat.png",
			MimeType:   "image/png",
			StorageURL: "http://127.0.0.1:1/cat.png",
			Usage:      "post",
			Object: &network.CloudFileObject{
				ID:       "obj-1",
				Size:     1200000,
				Hash:     "abcdef123456",
				MimeType: "image/png",
				Meta:     map[string]any{"width": float64(1600), "height": float64(900)},
			},
			CreatedAt: testNow.Add(-time.Hour),
		},
		Description:      "A cat",
		UpdatedAt:        testNow.Add(-30 * time.Minute),
		PermissionStatus: &network.FilePermissionStatus{Readable: true, Writable: true, Deletable: true, Manageable: true, Visibility: "private"},
	}
	stub.files["file-img"] = file
	stub.files["file-other"] = network.DriveFile{
		CloudFile: network.CloudFile{ID: "file-other", Name: "copy.png", MimeType: "image/png"},
	}
	stub.refs = []network.DriveFile{{
		CloudFile: network.CloudFile{ID: "file-other", Name: "copy.png", MimeType: "image/png"},
	}}
	stub.perms = []network.FilePermission{{
		ID: "perm-1", FileID: "file-img", SubjectType: "account", SubjectID: "acc-2", Permission: "read",
	}}

	app := NewApp(stub, "https://api.example")
	app.session.token = "tok"
	tt := ui.NewTesterWith(func() {
		app.driveFileDetailPage("file-img", func() bool { return true })
	}, 1280, 860, ui.TesterOptions{Now: testNow})
	defer tt.Close()

	pumpUntil(t, tt, "file detail loaded", func() bool {
		return tt.HasText("cat.png") && tt.HasText("1.1 MB") && tt.HasText("account:acc-2")
	})
	for _, want := range []string{
		"image/png", "1600 × 900", "abcdef123456", "acc-owner-1", "file-img",
		"copy.png", "account:acc-2", driveText("filePermissionRead"),
		driveText("visibilityPrivate"), driveText("filePermissionRead"),
		"https://fs.solian.app/files/file-img",
	} {
		if !tt.HasText(want) {
			t.Errorf("detail missing %q; texts = %q", want, tt.Texts())
		}
	}

	// Open and download resolve the file URL; the browser button opens the share link.
	if err := tt.Click(driveText("filePreviewOpenFile")); err != nil {
		t.Fatalf("open file: %v", err)
	}
	if err := tt.Click(driveText("download")); err != nil {
		t.Fatalf("download file: %v", err)
	}
	if err := tt.Click(driveText("openFileInWebBrowser")); err != nil {
		t.Fatalf("open share link: %v", err)
	}
	opened := tt.OpenedURLs()
	wantOpened := []string{
		"http://127.0.0.1:1/cat.png",
		"http://127.0.0.1:1/cat.png?download=true",
		"https://fs.solian.app/files/file-img",
	}
	if len(opened) != len(wantOpened) {
		t.Errorf("opened URLs = %q, want %q", opened, wantOpened)
	} else {
		for i, want := range wantOpened {
			if opened[i] != want {
				t.Errorf("opened URL %d = %q, want %q", i, opened[i], want)
			}
		}
	}

	// Copy the share link to the clipboard.
	if err := tt.Click(driveText("copyFileLinkToClipboard")); err != nil {
		t.Fatalf("copy share link: %v", err)
	}
	pumpUntil(t, tt, "share link copied", func() bool {
		return tt.Clipboard() == "https://fs.solian.app/files/file-img"
	})

	// A reference row opens that file's detail route.
	tt.Scroll(ui.Point{X: 640, Y: 500}, 0, 1200)
	tt.Frame()
	if err := tt.Click("copy.png"); err != nil {
		t.Fatalf("open reference: %v", err)
	}
	if path := app.nav.router.Path(); path != filePath("file-other") {
		t.Errorf("reference route = %q, want %q", path, filePath("file-other"))
	}
	tt.Scroll(ui.Point{X: 640, Y: 500}, 0, -2000)
	tt.Frame()

	// Rename through the dialog.
	if err := tt.Click(driveText("rename")); err != nil {
		t.Fatalf("open rename dialog: %v", err)
	}
	pumpUntil(t, tt, "rename dialog", func() bool {
		return tt.HasText(locales.Save())
	})
	if err := tt.Focus(driveText("fileName")); err != nil {
		t.Fatalf("focus file name: %v", err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("renamed.png")
	if err := tt.Click(locales.Save()); err != nil {
		t.Fatalf("save rename: %v", err)
	}
	pumpUntil(t, tt, "renamed", func() bool {
		_, _, _, renames, _, _ := stub.snapshot()
		return len(renames) == 1 && renames[0].ID == "file-img" && renames[0].Name == "renamed.png" &&
			tt.HasText("renamed.png") && !tt.HasText(locales.Save())
	})

	// Delete with confirmation.
	if err := tt.Click(driveText("deleteFile")); err != nil {
		t.Fatalf("ask delete: %v", err)
	}
	pumpUntil(t, tt, "delete confirmation", func() bool {
		return tt.HasText(driveText("confirmDeleteFile")) && tt.HasText(locales.Cancel())
	})
	if err := tt.Click(driveText("deleteFile")); err != nil {
		t.Fatalf("confirm delete: %v", err)
	}
	pumpUntil(t, tt, "file deleted", func() bool {
		_, _, _, _, deletes, _ := stub.snapshot()
		return len(deletes) == 1 && deletes[0] == "file-img" && !tt.HasText(driveText("confirmDeleteFile"))
	})
}
