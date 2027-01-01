package app

import (
	"context"
	"strings"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// DriveSource lists the signed-in account's storage pools, files and
// folders, and creates folders and deletes files. *network.Client
// implements it; stubs in tests may too.
type DriveSource interface {
	ListFilePools(ctx context.Context) ([]network.FilePool, error)
	ListMyFiles(ctx context.Context, q network.DriveListQuery) (network.DriveFilePage, error)
	ListRootChildren(ctx context.Context, q network.DriveListQuery) (network.DriveFilePage, error)
	ListFolderChildren(ctx context.Context, parentID string, q network.DriveListQuery) (network.DriveFilePage, error)
	CreateFolder(ctx context.Context, name, parentID string) (network.DriveFile, error)
}

var _ DriveSource = (*network.Client)(nil)

// driveText looks a drive label up in the shared catalog. The drive keys
// live in locales/en.json and locales/zh-Hans.json; resolving them through
// the catalog keeps the pages working whether or not a generated accessor
// has landed yet.
func driveText(key string) string {
	return locales.Catalog.Say(key, nil)
}

// driveFormat formats a drive message with its named arguments.
func driveFormat(key string, args map[string]any) string {
	return locales.Catalog.Say(key, args)
}

// driveCrumb is one ancestor folder in the browser's path row.
type driveCrumb struct {
	ID   string
	Name string
}

// openDrive opens Solar Drive's browser page.
func (a *App) openDrive() {
	a.pushRoute(pathDrive)
}

// driveDisplayName is the file's name with Solian's "Untitled" fallback.
func driveDisplayName(f network.DriveFile) string {
	if name := strings.TrimSpace(f.Name); name != "" {
		return name
	}
	return driveText("untitled")
}

// driveFileIcon picks the row/preview glyph for a file's kind.
func driveFileIcon(f network.DriveFile) iui.Icon {
	if f.IsDirectory() {
		return iui.GlyphIcon(icons.MaterialFolder)
	}
	mime := strings.ToLower(strings.TrimSpace(f.MimeType))
	switch {
	case strings.HasPrefix(mime, "image/"):
		return iui.GlyphIcon(icons.MaterialImage)
	case strings.HasPrefix(mime, "video/"):
		return iui.GlyphIcon(icons.MaterialMovie)
	case strings.HasPrefix(mime, "audio/"):
		return iui.GlyphIcon(icons.MaterialMusicNote)
	case strings.HasPrefix(mime, "text/"), mime == "application/pdf":
		return iui.GlyphIcon(icons.MaterialDescription)
	default:
		return iui.GlyphIcon(icons.MaterialAttachFile)
	}
}

// driveRowMeta is the secondary line under a browser row's name: the child
// count for folders, or size and age for files.
func driveRowMeta(locale string, now time.Time, f network.DriveFile) string {
	if f.IsDirectory() {
		if f.ChildrenCount > 0 {
			return driveFormat("folderItemCount", map[string]any{"count": f.ChildrenCount})
		}
		return driveText("folder")
	}
	parts := make([]string, 0, 2)
	if size := f.FileSize(); size > 0 {
		parts = append(parts, formatFileSize(size))
	}
	if !f.CreatedAt.IsZero() {
		parts = append(parts, relativeTime(locale, now, f.CreatedAt))
	}
	return strings.Join(parts, " · ")
}

// driveFilterChip is the selectable pill used for pool filters and view
// tabs inside the browser toolbar.
func driveFilterChip(label string, active bool, onClick func()) ui.Element {
	btn := ui.ButtonBase().Label(label).Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Padding(6, 11),
		s.Radius(iui.RadiusCapsule), s.Background(iui.CardBg), s.TextColor(iui.Dim),
		s.Hover(s.Background(iui.CardBgHover)), navMotion,
	))
	if active {
		btn.Style(s.Of(s.Background(iui.Primary.Alpha(0.16)), s.TextColor(iui.Primary)))
	}
	btn.OnClick(onClick)
	btn.Children(func() {
		ui.Text(label).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold), s.NoShrink(true),
		))
	})
	return btn
}

// driveFileRow renders one browser row: folder or file glyph, name, size or
// count plus age, and a chevron. Clicking it calls onOpen.
func (a *App) driveFileRow(locale string, now time.Time, f network.DriveFile, onOpen func()) {
	name := driveDisplayName(f)
	meta := driveRowMeta(locale, now, f)
	row := ui.ButtonBase().Label(name).Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(10, 12), s.Gap(12),
		s.Align(s.Center), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		s.Hover(s.Background(iui.CardBgHover)), s.Pressed(s.Background(iui.Base300)),
		cardMotion,
	))
	if onOpen != nil {
		row.OnClick(onOpen)
	}
	row.Children(func() {
		folder := f.IsDirectory()
		ink := iui.Primary
		if !folder {
			ink = iui.Dim
		}
		ui.Box().Style(s.Of(
			s.Width(40), s.Height(40), s.NoShrink(true), s.Radius(10),
			s.Background(ink.Alpha(0.14)), s.Align(s.Center), s.Justify(s.Center),
		)).Children(func() {
			driveFileIcon(f).Element(22).Style(s.Of(
				s.Width(22), s.Height(22), s.TextColor(ink),
			))
		})
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			ui.Text(name).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
				s.TextColor(iui.BaseContent), s.SingleLine(true),
			))
			if meta != "" {
				ui.Text(meta).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
				))
			}
		})
		iui.GlyphIcon(icons.MaterialChevronRight).Element(16).Style(s.Of(
			s.Width(16), s.Height(16), s.NoShrink(true), s.TextColor(iui.Faint),
		))
	})
}

// driveBrowserPage renders the Solar Drive browser: pool filter chips, a
// search box, the root/folder hierarchy with breadcrumbs, "My files" and
// folder creation. Files open the detail page, folders navigate into their
// children.
func (a *App) driveBrowserPage(wide func() bool) {
	c := ui.Current()
	src, hasSource := a.session.source.(DriveSource)
	authed := strings.TrimSpace(a.session.token) != "" || (hasSource && a.session.source != nil && isStubSource(a.session.source))
	canFetch := hasSource && authed

	// mode is "all" (root of the folder hierarchy), "mine" (every owned
	// file) or "folder" (children of folderID).
	mode := ui.NewSignal("all")
	folderID := ui.NewSignal("")
	crumbs := ui.NewSignalFunc([]driveCrumb(nil), nil)
	poolID := ui.NewSignal("")
	query := ui.NewSignal("")

	pools := ui.NewSignalFunc[[]network.FilePool](nil, nil)
	poolsErr := ui.NewSignal("")
	items := ui.NewSignalFunc([]network.DriveFile(nil), nil)
	loading := ui.NewSignal(canFetch)
	errMsg := ui.NewSignal("")

	createOpen := ui.NewSignal(false)
	createDraft := ui.NewSignal("")
	createErr := ui.NewSignal("")
	creating := ui.NewSignal(false)

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	fetch := func(reset bool) {
		if !canFetch {
			return
		}
		if reset {
			// Keep the current rows on a refresh; only show the skeleton
			// when there is nothing on screen yet.
			loading.Set(len(items.Peek()) == 0)
			errMsg.Set("")
		}
		q := network.DriveListQuery{
			Take:   50,
			Query:  strings.TrimSpace(query.Peek()),
			PoolID: poolID.Peek(),
		}
		view := mode.Peek()
		parent := folderID.Peek()
		go func() {
			var page network.DriveFilePage
			var err error
			switch view {
			case "mine":
				page, err = src.ListMyFiles(ctx, q)
			case "folder":
				page, err = src.ListFolderChildren(ctx, parent, q)
			default:
				page, err = src.ListRootChildren(ctx, q)
			}
			c.Post(func() {
				loading.Set(false)
				if err != nil {
					errMsg.Set(err.Error())
					return
				}
				errMsg.Set("")
				if page.Items == nil {
					items.Set([]network.DriveFile{})
				} else {
					items.Set(page.Items)
				}
			})
		}()
	}

	if canFetch {
		go func() {
			list, err := src.ListFilePools(ctx)
			c.Post(func() {
				if err != nil {
					poolsErr.Set(err.Error())
					return
				}
				poolsErr.Set("")
				if list == nil {
					list = []network.FilePool{}
				}
				pools.Set(list)
			})
		}()
	}

	// Switching tabs reloads, and the watch's first run loads the initial
	// root page. Entering a folder keeps its crumbs.
	ui.Watch(mode.Get, func(m, prev string) {
		if m == prev {
			return
		}
		if m != "folder" {
			folderID.Set("")
			crumbs.Set(nil)
		}
		fetch(true)
	})
	ui.Watch(query.Get, func(q, prev string) {
		if q == prev {
			return
		}
		fetch(true)
	})

	openFolder := func(f network.DriveFile) {
		next := append(append([]driveCrumb(nil), crumbs.Peek()...), driveCrumb{ID: f.ID, Name: driveDisplayName(f)})
		crumbs.Set(next)
		folderID.Set(f.ID)
		if mode.Peek() == "folder" {
			fetch(true)
			return
		}
		mode.Set("folder")
	}

	gotoCrumb := func(index int) {
		stack := crumbs.Peek()
		if index < 0 || index >= len(stack) {
			return
		}
		cr := stack[index]
		crumbs.Set(append([]driveCrumb(nil), stack[:index+1]...))
		folderID.Set(cr.ID)
		fetch(true)
	}

	openCreate := func() {
		createDraft.Set("")
		createErr.Set("")
		createOpen.Set(true)
	}

	submitCreate := func() {
		if creating.Peek() {
			return
		}
		name := strings.TrimSpace(createDraft.Peek())
		if name == "" {
			createErr.Set(driveText("folderNameRequired"))
			return
		}
		parent := ""
		inFolder := mode.Peek() == "folder"
		if inFolder {
			parent = folderID.Peek()
		}
		creating.Set(true)
		go func() {
			_, err := src.CreateFolder(ctx, name, parent)
			c.Post(func() {
				creating.Set(false)
				if err != nil {
					createErr.Set(driveFormat("folderCreationFailed", map[string]any{"error": err.Error()}))
					return
				}
				createErr.Set("")
				createOpen.Set(false)
				showSnackbar(c, driveText("folderCreated"))
				if inFolder {
					fetch(true)
				} else if mode.Peek() == "mine" {
					mode.Set("all")
				} else {
					fetch(true)
				}
			})
		}()
	}

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(driveText("drive"), iui.GlyphIcon(icons.MaterialFolder), func() {
			headerIcon(locales.Refresh(), iui.GlyphIcon(icons.MaterialRefresh), func() { fetch(true) })
		})

		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			feedColumn(func() {
				if !canFetch {
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialFolder),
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

				// Search + new folder toolbar (wraps cleanly on narrow mobile screens).
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Wrap(true), s.Align(s.Center),
					s.GapX(8), s.GapY(8), s.PaddingTop(8), s.PaddingBottom(8), s.NoShrink(true),
				)).Children(func() {
					search := iui.SearchField(query, iui.SearchOptions{
						Placeholder: driveText("searchFiles"),
						Label:       driveText("searchFiles"),
						ClearLabel:  locales.ClearSearch(),
					})
					search.Style(s.Of(s.Grow(1), s.MinWidth(180)))
					iui.Button(driveText("createNewFolder"), iui.ButtonOptions{
						Size:    iui.SizeSmall,
						OnClick: openCreate,
					})
				})

				// View tabs.
				iui.SegmentedTabs(mode, []iui.Tab{
					{Key: "all", Label: driveText("allFiles")},
					{Key: "mine", Label: driveText("personalFiles")},
				}, iui.TabBoxOptions{Label: driveText("drive")})

				// Pool filter chips.
				ui.Dynamic(func() {
					if poolsErr.Get() != "" && len(pools.Get()) == 0 {
						ui.Text(poolsErr.Get()).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
							s.Padding(2, 4),
						))
						return
					}
					list := pools.Get()
					if len(list) == 0 {
						return
					}
					row := ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill), s.Wrap(true),
						s.GapX(6), s.GapY(6), s.Padding(2, 0),
					))
					row.Children(func() {
						driveFilterChip(driveText("allPools"), poolID.Get() == "", func() {
							if poolID.Peek() == "" {
								return
							}
							poolID.Set("")
							fetch(true)
						})
						for _, pool := range list {
							p := pool
							driveFilterChip(p.Name, poolID.Get() == p.ID, func() {
								if poolID.Peek() == p.ID || p.ID == "" {
									return
								}
								poolID.Set(p.ID)
								fetch(true)
							})
						}
					})
				})

				// Breadcrumbs while inside a folder.
				ui.Dynamic(func() {
					if mode.Get() != "folder" {
						return
					}
					stack := crumbs.Get()
					row := ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill), s.Wrap(true),
						s.Align(s.Center), s.Gap(4), s.Padding(2, 0),
					))
					row.Children(func() {
						root := ui.ButtonBase().Label(driveText("rootFolder")).Style(s.Of(
							s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4),
							s.Padding(4, 8), s.Radius(iui.RadiusCapsule),
							s.Hover(s.Background(iui.PillBg)),
							iui.ButtonMotion,
						))
						root.OnClick(func() { mode.Set("all") })
						root.Children(func() {
							iui.GlyphIcon(icons.MaterialFolder).Element(14).Style(s.Of(
								s.Width(14), s.Height(14), s.TextColor(iui.Dim),
							))
							ui.Text(driveText("rootFolder")).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(12.5),
								s.FontWeight(s.Semibold), s.TextColor(iui.Dim),
							))
						})
						for i, cr := range stack {
							idx := i
							entryName := strings.TrimSpace(cr.Name)
							if entryName == "" {
								entryName = driveText("untitled")
							}
							iui.GlyphIcon(icons.MaterialChevronRight).Element(14).Style(s.Of(
								s.Width(14), s.Height(14), s.TextColor(iui.Faint),
							))
							crumb := ui.ButtonBase().Label(entryName).Style(s.Of(
								s.Padding(4, 8), s.Radius(iui.RadiusCapsule),
								s.Hover(s.Background(iui.PillBg)),
								iui.ButtonMotion,
							))
							crumb.OnClick(func() { gotoCrumb(idx) })
							crumb.Children(func() {
								last := idx == len(stack)-1
								color := iui.Dim
								if last {
									color = iui.BaseContent
								}
								ui.Text(entryName).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(12.5),
									s.FontWeight(s.Semibold), s.TextColor(color), s.SingleLine(true),
								))
							})
						}
					})
				})

				sv := iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.Base100}, func() {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(4, 0, 28, 0), s.Gap(8))).Children(func() {
						ui.Dynamic(func() {
							switch {
							case loading.Get():
								iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 4})
							case errMsg.Get() != "":
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialWarning),
									Title: locales.FailedLoad(),
									Body:  errMsg.Get(),
									Action: func() {
										iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
											Size:    iui.SizeSmall,
											OnClick: func() { fetch(true) },
										})
									},
								})
							case len(items.Get()) == 0:
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialFolder),
									Title: driveText("noFiles"),
									Body:  driveText("noFilesHint"),
									Action: func() {
										iui.Button(locales.Refresh(), iui.ButtonOptions{
											Size:    iui.SizeSmall,
											OnClick: func() { fetch(true) },
										})
									},
								})
							default:
								now := c.Now()
								locale := c.Locale()
								for _, item := range items.Get() {
									f := item
									var onOpen func()
									if f.IsDirectory() {
										onOpen = func() { openFolder(f) }
									} else {
										onOpen = func() { a.openFileDetail(f.ID) }
									}
									a.driveFileRow(locale, now, f, onOpen)
								}
							}
						})
					})
				})
				sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
			})
		})
	})

	// New-folder dialog.
	iui.Dialog(createOpen, iui.DialogOptions{
		Title:      driveText("createNewFolder"),
		CloseLabel: locales.Close(),
		MaxWidth:   420,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(16, 20), s.Gap(12))).Children(func() {
			field := iui.TextField(createDraft, iui.FieldOptions{
				Label:       driveText("folderName"),
				Placeholder: driveText("folderNameHint"),
				Invalid:     createErr.Get() != "",
			})
			field.Style(s.Of(s.Width(s.Fill)))
			if msg := createErr.Get(); msg != "" {
				ui.Text(msg).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Error),
				))
			}
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Justify(s.End), s.Gap(8),
			)).Children(func() {
				iui.Button(locales.Cancel(), iui.ButtonOptions{
					Size:    iui.SizeSmall,
					OnClick: func() { createOpen.Set(false) },
				})
				label := locales.Create()
				if creating.Get() {
					label = locales.Processing()
				}
				iui.ButtonPrimary(label, iui.ButtonOptions{
					Size:     iui.SizeSmall,
					Disabled: creating.Get(),
					OnClick:  submitCreate,
				})
			})
		})
	})
}
