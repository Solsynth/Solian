package app

import (
	"context"
	"fmt"
	"strings"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
	"src.solsynth.dev/islandui/iuf/ui/netimage"
)

// DriveDetailSource supplies one file's detail page: the file itself, its
// references, its direct permissions, rename and delete. *network.Client
// implements it; stubs in tests may too.
type DriveDetailSource interface {
	GetDriveFile(ctx context.Context, id string) (network.DriveFile, error)
	ListFileReferences(ctx context.Context, id string) ([]network.DriveFile, error)
	ListFilePermissions(ctx context.Context, id string) ([]network.FilePermission, error)
	UpdateFileName(ctx context.Context, id, name string) (network.DriveFile, error)
	DeleteFile(ctx context.Context, id string) error
}

var _ DriveDetailSource = (*network.Client)(nil)

// driveFileShareURL is the canonical web address for a drive file, the
// address Solian's file detail copies and opens.
func driveFileShareURL(id string) string {
	return "https://fs.solian.app/files/" + strings.TrimSpace(id)
}

// driveFileAppendQuery adds one query parameter to a file URL, keeping any
// existing query string intact (signed storage URLs must not be rewritten).
func driveFileAppendQuery(raw, query string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || query == "" {
		return raw
	}
	sep := "?"
	if strings.Contains(raw, "?") {
		sep = "&"
	}
	return raw + sep + query
}

// driveFileThumbnailURL is the URL of a file's thumbnail variant.
func driveFileThumbnailURL(server string, f network.DriveFile) string {
	return driveFileAppendQuery(network.FileURL(server, f.ID, f.StorageURL), "thumbnail=true")
}

// driveFileDownloadURL is the URL that asks the server to send the file as
// an attachment.
func driveFileDownloadURL(server string, f network.DriveFile) string {
	return driveFileAppendQuery(network.FileURL(server, f.ID, f.StorageURL), "download=true")
}

// openFileDetail opens the file detail page for id.
func (a *App) openFileDetail(id string) {
	a.pushRoute(filePath(id))
}

// driveVisibilityLabel localizes the server's permission visibility.
func driveVisibilityLabel(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "public":
		return driveText("visibilityPublic")
	case "private":
		return driveText("visibilityPrivate")
	default:
		return strings.TrimSpace(v)
	}
}

// drivePermissionLabel localizes a direct permission row's verb.
func drivePermissionLabel(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "read":
		return driveText("filePermissionRead")
	case "write":
		return driveText("filePermissionWrite")
	case "delete":
		return driveText("filePermissionDelete")
	case "manage", "owner":
		return driveText("filePermissionManage")
	default:
		return strings.TrimSpace(raw)
	}
}

// driveDetailRow is one label/value line in the detail metadata panels.
func driveDetailRow(label, value string, mono bool) {
	if strings.TrimSpace(value) == "" {
		return
	}
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(12),
	)).Children(func() {
		ui.Text(label).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
			s.Width(108), s.NoShrink(true), s.LineHeight(1.45),
		))
		valueStyle := s.Of(
			s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.BaseContent),
			s.Grow(1), s.MinWidth(0), s.LineHeight(1.45),
		)
		if mono {
			valueStyle = s.Of(
				iui.MonoStyle, s.TextColor(iui.BaseContent),
				s.Grow(1), s.MinWidth(0), s.LineHeight(1.45),
			)
		}
		ui.Text(value).Style(valueStyle)
	})
}

// driveDetailPanel is the shared panel frame for the detail sections.
func driveDetailPanel(title string, icon iui.Icon, body func()) {
	iui.ConsolePanel(iui.PanelOptions{Title: title, Icon: icon, Flush: true}, func() {
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Padding(0, 20, 0, 20), s.Gap(8),
		)).Children(body)
	})
}

// driveDetailPreview draws the best in-app preview available for the file:
// image pixels through netimage, a video's thumbnail with a play glyph, and
// an icon card for audio, text and documents.
func (a *App) driveDetailPreview(f network.DriveFile) {
	mime := strings.ToLower(strings.TrimSpace(f.MimeType))
	switch {
	case strings.HasPrefix(mime, "image/"):
		url := network.FileURL(a.session.server, f.ID, f.StorageURL)
		ratio := float32(16.0 / 9.0)
		if w, h := f.FileWidth(), f.FileHeight(); w > 0 && h > 0 {
			ratio = float32(w / h)
		}
		if ratio < 0.66 {
			ratio = 0.66
		} else if ratio > 2.4 {
			ratio = 2.4
		}
		box := ui.Box().Style(s.Of(
			s.Width(s.Fill), s.AspectRatio(ratio), s.MaxHeight(460),
			s.Radius(iui.RadiusCard), s.Background(iui.Base200), s.Overflow(s.Clip),
		))
		box.Children(func() {
			if url == "" {
				iui.GlyphIcon(icons.MaterialImage).Element(36).Style(s.Of(
					s.Width(36), s.Height(36), s.TextColor(iui.Dim),
				))
				return
			}
			netimage.Image(url, netimage.Options{
				Placeholder: iui.Base300,
				Fit:         ui.Contain,
				MaxSide:     1400,
				Blurhash:    f.FileBlurHash(),
			}).Style(s.Of(s.Width(s.Fill), s.Height(s.Fill)))
		})
	case strings.HasPrefix(mime, "video/"):
		thumb := driveFileThumbnailURL(a.session.server, f)
		box := ui.Box().Style(s.Of(
			s.Width(s.Fill), s.AspectRatio(16.0/9.0), s.MaxHeight(380),
			s.Radius(iui.RadiusCard), s.Background(iui.Base300), s.Overflow(s.Clip),
		))
		box.Children(func() {
			if thumb != "" {
				netimage.Image(thumb, netimage.Options{
					Placeholder: iui.Base300,
					Fit:         ui.Cover,
					MaxSide:     1400,
				}).Style(s.Of(s.Width(s.Fill), s.Height(s.Fill)))
			}
			ui.Box().Style(s.Of(
				s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0),
				s.Align(s.Center), s.Justify(s.Center),
			)).Children(func() {
				iui.FilledGlyphIcon(icons.MaterialPlayCircle).Element(48).Style(s.Of(
					s.Width(48), s.Height(48), s.TextColor(iui.BaseContent),
				))
			})
		})
	default:
		card := ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Padding(28, 24), s.Gap(8), s.Align(s.Center),
			s.Justify(s.Center), s.Radius(iui.RadiusCard), s.Background(iui.Base200),
		))
		card.Children(func() {
			icon := driveFileIcon(f)
			box := ui.Box().Style(s.Of(
				s.Width(56), s.Height(56), s.Radius(14), s.Align(s.Center),
				s.Justify(s.Center), s.Background(iui.Primary.Alpha(0.14)),
			))
			box.Children(func() {
				icon.Element(30).Style(s.Of(
					s.Width(30), s.Height(30), s.TextColor(iui.Primary),
				))
			})
			ui.Text(driveDisplayName(f)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(15), s.FontWeight(s.Semibold),
				s.TextColor(iui.BaseContent), s.TextAlign(s.Center),
			))
			if strings.TrimSpace(f.MimeType) != "" {
				ui.Text(f.MimeType).Style(s.Of(
					iui.MonoStyle, s.TextAlign(s.Center),
				))
			}
		})
	}
}

// driveDetailReferenceRow renders one file sharing the same storage object;
// clicking it opens that file's detail page.
func (a *App) driveDetailReferenceRow(ref network.DriveFile) {
	name := driveDisplayName(ref)
	row := ui.ButtonBase().Label(name).Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(10, 12), s.Gap(10),
		s.Align(s.Center), s.Radius(iui.RadiusInput), s.Background(iui.CardBg),
		s.Hover(s.Background(iui.CardBgHover)), s.Pressed(s.Background(iui.Base300)),
		cardMotion,
	))
	if ref.ID != "" {
		row.OnClick(func() { a.openFileDetail(ref.ID) })
	}
	row.Children(func() {
		driveFileIcon(ref).Element(18).Style(s.Of(
			s.Width(18), s.Height(18), s.NoShrink(true), s.TextColor(iui.Dim),
		))
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			ui.Text(name).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
				s.TextColor(iui.BaseContent), s.SingleLine(true),
			))
			if id := strings.TrimSpace(ref.ID); id != "" {
				ui.Text(id).Style(s.Of(iui.MonoStyle, s.SingleLine(true)))
			}
		})
		iui.GlyphIcon(icons.MaterialChevronRight).Element(16).Style(s.Of(
			s.Width(16), s.Height(16), s.NoShrink(true), s.TextColor(iui.Faint),
		))
	})
}

// driveDetailPermissionRow renders one direct permission grant:
// subject_type:subject_id and its localized permission verb.
func driveDetailPermissionRow(p network.FilePermission) {
	subject := strings.TrimSpace(p.SubjectType)
	if id := strings.TrimSpace(p.SubjectID); id != "" {
		if subject != "" {
			subject += ":"
		}
		subject += id
	}
	if subject == "" {
		subject = p.ID
	}
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
		s.Padding(8, 10), s.Radius(iui.RadiusInput), s.Background(iui.CardBg),
	)).Children(func() {
		iui.GlyphIcon(icons.MaterialLock).Element(16).Style(s.Of(
			s.Width(16), s.Height(16), s.NoShrink(true), s.TextColor(iui.Dim),
		))
		ui.Text(subject).Style(s.Of(
			iui.MonoStyle, s.Grow(1), s.MinWidth(0), s.SingleLine(true),
		))
		ui.Text(drivePermissionLabel(p.Permission)).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold),
			s.TextColor(iui.Primary), s.NoShrink(true),
		))
	})
}

// driveDetailContent renders the loaded file detail: preview, actions,
// share link, metadata, permissions and references.
func (a *App) driveDetailContent(c *ui.Context, f network.DriveFile, refs []network.DriveFile, perms []network.FilePermission, refsErr, permsErr string, openFile, downloadFile, openRename, askDelete func()) {
	shareURL := driveFileShareURL(f.ID)

	a.driveDetailPreview(f)

	// Primary actions.
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Wrap(true),
		s.Align(s.Center), s.GapX(8), s.GapY(8),
	)).Children(func() {
		iui.Button(driveText("filePreviewOpenFile"), iui.ButtonOptions{
			Size: iui.SizeSmall, OnClick: openFile,
		})
		iui.Button(driveText("download"), iui.ButtonOptions{
			Size: iui.SizeSmall, OnClick: downloadFile,
		})
		iui.Button(driveText("rename"), iui.ButtonOptions{
			Size: iui.SizeSmall, OnClick: openRename,
		})
		iui.ButtonDanger(driveText("deleteFile"), iui.ButtonOptions{
			Size: iui.SizeSmall, OnClick: askDelete,
		})
	})

	// Share link.
	driveDetailPanel(driveText("shareFileLink"), iui.GlyphIcon(icons.MaterialShare), func() {
		ui.Text(shareURL).Style(s.Of(
			iui.MonoStyle, s.TextColor(iui.BaseContent), s.Width(s.Fill),
		))
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Wrap(true),
			s.Align(s.Center), s.Gap(8),
		)).Children(func() {
			iui.CopyButton(shareURL, iui.CopyOptions{
				Label:       driveText("copyFileLinkToClipboard"),
				CopiedLabel: locales.CopiedToClipboard(),
			})
			iui.Button(driveText("openFileInWebBrowser"), iui.ButtonOptions{
				Size: iui.SizeSmall,
				OnClick: func() {
					if shareURL != "" {
						c.OpenURL(shareURL)
					}
				},
			})
		})
	})

	// File metadata.
	driveDetailPanel(driveText("fileInfoTitle"), iui.GlyphIcon(icons.MaterialInfo), func() {
		driveDetailRow(driveText("fileName"), driveDisplayName(f), false)
		if size := f.FileSize(); size > 0 {
			driveDetailRow(driveText("fileSize"), formatFileSize(size), true)
		}
		if mime := strings.TrimSpace(f.MimeType); mime != "" {
			driveDetailRow(driveText("mimeType"), mime, true)
		}
		if w, h := f.FileWidth(), f.FileHeight(); w > 0 && h > 0 {
			driveDetailRow(driveText("dimensions"), fmt.Sprintf("%.0f × %.0f", w, h), true)
		}
		driveDetailRow(driveText("fileHash"), f.FileHash(), true)
		if usage := strings.TrimSpace(f.Usage); usage != "" {
			driveDetailRow(driveText("fileUsage"), usage, false)
		}
		driveDetailRow(driveText("fileOwner"), f.AccountID, false)
		driveDetailRow(driveText("fileId"), f.ID, true)
		if !f.CreatedAt.IsZero() {
			driveDetailRow(driveText("fileCreated"), absoluteTime(c.Locale(), f.CreatedAt), false)
		}
		if !f.UpdatedAt.IsZero() && !f.UpdatedAt.Equal(f.CreatedAt) {
			driveDetailRow(driveText("fileUpdated"), absoluteTime(c.Locale(), f.UpdatedAt), false)
		}
		if ps := f.PermissionStatus; ps != nil {
			driveDetailRow(driveText("visibility"), driveVisibilityLabel(ps.Visibility), false)
		}
	})

	// Effective and direct permissions.
	driveDetailPanel(driveText("permissions"), iui.GlyphIcon(icons.MaterialSecurity), func() {
		if ps := f.PermissionStatus; ps != nil {
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Wrap(true), s.GapX(6), s.GapY(6),
			)).Children(func() {
				if ps.Readable {
					iui.Chip(driveText("filePermissionRead"))
				}
				if ps.Writable {
					iui.Chip(driveText("filePermissionWrite"))
				}
				if ps.Deletable {
					iui.Chip(driveText("filePermissionDelete"))
				}
				if ps.Manageable {
					iui.Chip(driveText("filePermissionManage"))
				}
			})
		}
		if permsErr != "" {
			ui.Text(permsErr).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Error), s.LineHeight(1.45),
			))
		} else if len(perms) == 0 {
			ui.Text(driveText("noPermissions")).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim), s.LineHeight(1.45),
			))
		} else {
			driveDetailRow(driveText("filePermissionCurrentRules"), fmt.Sprintf("%d", len(perms)), true)
			for _, p := range perms {
				driveDetailPermissionRow(p)
			}
		}
	})

	// Files sharing the same storage object.
	driveDetailPanel(driveText("references"), iui.GlyphIcon(icons.MaterialAttachFile), func() {
		if refsErr != "" {
			ui.Text(refsErr).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Error), s.LineHeight(1.45),
			))
			return
		}
		if len(refs) == 0 {
			ui.Text(driveText("noReferences")).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim), s.LineHeight(1.45),
			))
			return
		}
		for _, ref := range refs {
			r := ref
			a.driveDetailReferenceRow(r)
		}
	})
}

// driveFileDetailPage renders Solian's file detail page: a preview, the
// file's actions (open, download, rename, delete), share link, metadata,
// permissions, references, and the rename and delete dialogs.
func (a *App) driveFileDetailPage(fileID string, wide func() bool) {
	c := ui.Current()
	src, hasSource := a.session.source.(DriveDetailSource)
	authed := strings.TrimSpace(a.session.token) != "" || (hasSource && a.session.source != nil && isStubSource(a.session.source))
	canFetch := hasSource && authed

	file := ui.NewSignalFunc[*network.DriveFile](nil, nil)
	refs := ui.NewSignalFunc([]network.DriveFile(nil), nil)
	perms := ui.NewSignalFunc([]network.FilePermission(nil), nil)
	loading := ui.NewSignal(canFetch)
	errMsg := ui.NewSignal("")
	refsErr := ui.NewSignal("")
	permsErr := ui.NewSignal("")

	renameOpen := ui.NewSignal(false)
	renameDraft := ui.NewSignal("")
	renameErr := ui.NewSignal("")
	savingName := ui.NewSignal(false)

	deleteOpen := ui.NewSignal(false)
	deleting := ui.NewSignal(false)

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	load := func(reset bool) {
		if !canFetch {
			return
		}
		if reset {
			loading.Set(true)
			errMsg.Set("")
		}
		go func() {
			item, err := src.GetDriveFile(ctx, fileID)
			if err != nil {
				c.Post(func() {
					loading.Set(false)
					errMsg.Set(err.Error())
				})
				return
			}
			refList, rErr := src.ListFileReferences(ctx, fileID)
			permList, pErr := src.ListFilePermissions(ctx, fileID)
			c.Post(func() {
				loading.Set(false)
				errMsg.Set("")
				cp := item
				file.Set(&cp)
				if rErr != nil {
					refsErr.Set(rErr.Error())
					refs.Set([]network.DriveFile{})
				} else {
					refsErr.Set("")
					if refList == nil {
						refList = []network.DriveFile{}
					}
					refs.Set(refList)
				}
				if pErr != nil {
					permsErr.Set(pErr.Error())
					perms.Set([]network.FilePermission{})
				} else {
					permsErr.Set("")
					if permList == nil {
						permList = []network.FilePermission{}
					}
					perms.Set(permList)
				}
			})
		}()
	}
	if canFetch {
		load(false)
	}

	openFile := func() {
		f := file.Peek()
		if f == nil {
			return
		}
		if u := network.FileURL(a.session.server, f.ID, f.StorageURL); u != "" {
			c.OpenURL(u)
		}
	}
	downloadFile := func() {
		f := file.Peek()
		if f == nil {
			return
		}
		if u := driveFileDownloadURL(a.session.server, *f); u != "" {
			c.OpenURL(u)
		}
	}
	openRename := func() {
		f := file.Peek()
		if f == nil {
			return
		}
		renameDraft.Set(f.Name)
		renameErr.Set("")
		renameOpen.Set(true)
	}
	submitRename := func() {
		if savingName.Peek() {
			return
		}
		name := strings.TrimSpace(renameDraft.Peek())
		if name == "" {
			renameErr.Set(driveText("fileNameRequired"))
			return
		}
		savingName.Set(true)
		go func() {
			updated, err := src.UpdateFileName(ctx, fileID, name)
			c.Post(func() {
				savingName.Set(false)
				if err != nil {
					renameErr.Set(err.Error())
					return
				}
				cp := updated
				if cp.ID == "" {
					cp.ID = fileID
				}
				if cp.Name == "" {
					cp.Name = name
				}
				file.Set(&cp)
				renameOpen.Set(false)
				renameErr.Set("")
				showSnackbar(c, driveText("fileRenamed"))
			})
		}()
	}
	askDelete := func() {
		if file.Peek() == nil {
			return
		}
		deleteOpen.Set(true)
	}
	confirmDelete := func() {
		if deleting.Peek() {
			return
		}
		deleting.Set(true)
		go func() {
			err := src.DeleteFile(ctx, fileID)
			c.Post(func() {
				deleting.Set(false)
				deleteOpen.Set(false)
				if err != nil {
					showSnackbar(c, driveText("failedToDeleteFile")+" · "+err.Error())
					return
				}
				showSnackbar(c, driveFormat("deletedFilesCount", map[string]any{"count": 1}))
				file.Set(nil)
				a.popRoute()
			})
		}()
	}

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		title := driveText("filePreviewDetailsTitle")
		if f := file.Get(); f != nil && strings.TrimSpace(f.Name) != "" {
			title = f.Name
		}
		a.subPageHeader(title, iui.GlyphIcon(icons.MaterialDescription), func() {
			headerIcon(locales.Refresh(), iui.GlyphIcon(icons.MaterialRefresh), func() { load(true) })
		})

		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			feedColumn(func() {
				if !canFetch {
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialDescription),
						Title: locales.SignIn(),
						Body:  driveText("driveSignInBody"),
						Action: func() {
							iui.ButtonPrimary(locales.SettingsTitle(), iui.ButtonOptions{
								Size:    iui.SizeSmall,
								OnClick: a.openSettings,
							})
						},
					})
					return
				}
				sv := iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.Base100}, func() {
					ui.Column().Style(s.Of(
						s.Width(s.Fill), s.Padding(4, 0, 28, 0), s.Gap(12),
					)).Children(func() {
						ui.Dynamic(func() {
							switch {
							case loading.Get():
								iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 4})
							case errMsg.Get() != "":
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialWarning),
									Title: locales.FailedLoad(),
									Body:  driveFormat("failedToFetchFile", map[string]any{"error": errMsg.Get()}),
									Action: func() {
										iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
											Size:    iui.SizeSmall,
											OnClick: func() { load(true) },
										})
									},
								})
							case file.Get() == nil:
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialDescription),
									Title: driveText("fileInfoTitle"),
								})
							default:
								f := *file.Get()
								a.driveDetailContent(c, f, refs.Get(), perms.Get(), refsErr.Get(), permsErr.Get(), openFile, downloadFile, openRename, askDelete)
							}
						})
					})
				})
				sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
			})
		})
	})

	// Rename dialog.
	iui.Dialog(renameOpen, iui.DialogOptions{
		Title:      driveText("rename"),
		CloseLabel: locales.Close(),
		MaxWidth:   420,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(16, 20), s.Gap(12))).Children(func() {
			field := iui.TextField(renameDraft, iui.FieldOptions{
				Label:   driveText("fileName"),
				Invalid: renameErr.Get() != "",
			})
			field.Style(s.Of(s.Width(s.Fill)))
			if msg := renameErr.Get(); msg != "" {
				ui.Text(msg).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Error),
				))
			}
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Justify(s.End), s.Gap(8),
			)).Children(func() {
				iui.Button(locales.Cancel(), iui.ButtonOptions{
					Size:    iui.SizeSmall,
					OnClick: func() { renameOpen.Set(false) },
				})
				label := locales.Save()
				if savingName.Get() {
					label = locales.Processing()
				}
				iui.ButtonPrimary(label, iui.ButtonOptions{
					Size:     iui.SizeSmall,
					Disabled: savingName.Get(),
					OnClick:  submitRename,
				})
			})
		})
	})

	// Destructive delete confirmation.
	iui.ConfirmAction(deleteOpen, iui.ConfirmOptions{
		Title:        driveText("deleteFile"),
		Body:         driveText("confirmDeleteFile"),
		Action:       driveText("deleteFile"),
		Tone:         iui.ToneDanger,
		Busy:         deleting.Get(),
		CancelLabel:  locales.Cancel(),
		WorkingLabel: locales.Processing(),
		OnConfirm:    confirmDelete,
		OnCancel:     func() { deleteOpen.Set(false) },
	})
}
