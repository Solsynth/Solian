package app

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf"
	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
	"src.solsynth.dev/islandui/iuf/ui/netimage"
)

const (
	creatorStickerPageSize       = 20
	creatorStickerMaxPerPack     = 24
	creatorStickerPreviewCap     = 8 // LightHouse caps a pack's listed stickers at eight
	creatorStickerUploadUsage    = "sticker"
	creatorStickerPackImageKey   = "sticker-pack-cover"
	creatorStickerImageKey       = "sticker-image"
	creatorStickerImageMIMETypes = "image/*"
)

// creatorStickerCodePattern mirrors LightHouse's alphanumeric check for pack
// prefixes and sticker slugs.
var creatorStickerCodePattern = regexp.MustCompile(`^[a-zA-Z0-9]+$`)

// CreatorStickerSource supplies a publisher's sticker packs and the mutations
// that manage packs and their stickers. *network.Client implements it.
type CreatorStickerSource interface {
	ListPublisherStickerPacks(ctx context.Context, pubName string, q network.StickerPackQuery) (network.StickerPackPage, error)
	GetPublisherStickerPack(ctx context.Context, packID string) (network.CreatorStickerPack, error)
	CreateStickerPack(ctx context.Context, pubName string, in network.StickerPackInput) (network.StickerPack, error)
	UpdateStickerPack(ctx context.Context, packID string, in network.StickerPackInput) (network.StickerPack, error)
	DeleteStickerPack(ctx context.Context, packID string) error
	CreateSticker(ctx context.Context, packID string, in network.StickerInput) (network.Sticker, error)
	UpdateSticker(ctx context.Context, packID, stickerID string, in network.StickerInput) (network.Sticker, error)
	DeleteSticker(ctx context.Context, packID, stickerID string) error
	ReorderStickers(ctx context.Context, packID string, items []network.StickerOrderItem) error
}

var _ CreatorStickerSource = (*network.Client)(nil)

// openCreatorStickers pushes a publisher's sticker pack management list.
func (a *App) openCreatorStickers(pubName string) {
	pubName = strings.TrimPrefix(strings.TrimSpace(pubName), "@")
	if pubName == "" {
		return
	}
	a.pushRoute(creatorStickersPath(pubName))
}

// openCreatorStickerPack pushes one publisher sticker pack's detail page.
func (a *App) openCreatorStickerPack(pubName, packID string) {
	pubName = strings.TrimPrefix(strings.TrimSpace(pubName), "@")
	packID = strings.TrimSpace(packID)
	if pubName == "" || packID == "" {
		return
	}
	a.pushRoute(creatorStickerPackPath(pubName, packID))
}

// creatorStickersPage renders Solian's CreatorStickerListScreen: the
// selected publisher's sticker packs with create, edit, and delete.
func (a *App) creatorStickersPage(pubName string, wide func() bool) {
	pubName = strings.TrimPrefix(strings.TrimSpace(pubName), "@")
	a.creatorSplitPage(wide, pubName, func() {
		a.creatorStickersContent(pubName)
	})
}

// creatorStickerPackPage renders Solian's CreatorStickerPackDetailScreen: the
// pack's stickers with upload, edit, delete, and reorder.
func (a *App) creatorStickerPackPage(pubName, packID string, wide func() bool) {
	pubName = strings.TrimPrefix(strings.TrimSpace(pubName), "@")
	a.creatorSplitPage(wide, pubName, func() {
		a.creatorStickerPackContent(pubName, strings.TrimSpace(packID))
	})
}

// creatorStickerPackForm holds the signals and callbacks of the pack
// create/edit dialog shared by the pack list and the pack detail page.
type creatorStickerPackForm struct {
	open      *ui.Signal[bool]
	editing   *ui.Signal[bool]
	packID    *ui.Signal[string]
	name      *ui.Signal[string]
	desc      *ui.Signal[string]
	prefix    *ui.Signal[string]
	iconID    *ui.Signal[string]
	iconURL   *ui.Signal[string]
	errMsg    *ui.Signal[string]
	saving    *ui.Signal[bool]
	uploading *ui.Signal[bool]
	onUpload  func()
	onSubmit  func()
}

func newCreatorStickerPackForm() creatorStickerPackForm {
	return creatorStickerPackForm{
		open:      ui.NewSignal(false),
		editing:   ui.NewSignal(false),
		packID:    ui.NewSignal(""),
		name:      ui.NewSignal(""),
		desc:      ui.NewSignal(""),
		prefix:    ui.NewSignal(""),
		iconID:    ui.NewSignal(""),
		iconURL:   ui.NewSignal(""),
		errMsg:    ui.NewSignal(""),
		saving:    ui.NewSignal(false),
		uploading: ui.NewSignal(false),
	}
}

// reset fills the pack form for creating (pack nil) or editing a pack.
func (f creatorStickerPackForm) reset(server string, pack *network.StickerPack) {
	f.editing.Set(pack != nil)
	f.packID.Set("")
	f.name.Set("")
	f.desc.Set("")
	f.prefix.Set("")
	f.iconID.Set("")
	f.iconURL.Set("")
	if pack != nil {
		f.packID.Set(pack.ID)
		f.name.Set(pack.Name)
		f.desc.Set(pack.Description)
		f.prefix.Set(pack.Prefix)
		if pack.Icon != nil {
			f.iconID.Set(pack.Icon.ID)
			f.iconURL.Set(network.FileURL(server, pack.Icon.ID, pack.Icon.URL))
		}
	}
	f.errMsg.Set("")
	f.uploading.Set(false)
}

// creatorStickerForm holds the signals and callbacks of the sticker add/edit
// dialog on a pack's detail page.
type creatorStickerForm struct {
	open      *ui.Signal[bool]
	editing   *ui.Signal[bool]
	stickerID *ui.Signal[string]
	slug      *ui.Signal[string]
	name      *ui.Signal[string]
	imageID   *ui.Signal[string]
	imageURL  *ui.Signal[string]
	size      *ui.Signal[string]
	mode      *ui.Signal[string]
	errMsg    *ui.Signal[string]
	saving    *ui.Signal[bool]
	uploading *ui.Signal[bool]
	onUpload  func()
	onSubmit  func()
}

func newCreatorStickerForm() creatorStickerForm {
	return creatorStickerForm{
		open:      ui.NewSignal(false),
		editing:   ui.NewSignal(false),
		stickerID: ui.NewSignal(""),
		slug:      ui.NewSignal(""),
		name:      ui.NewSignal(""),
		imageID:   ui.NewSignal(""),
		imageURL:  ui.NewSignal(""),
		size:      ui.NewSignal("auto"),
		mode:      ui.NewSignal("sticker"),
		errMsg:    ui.NewSignal(""),
		saving:    ui.NewSignal(false),
		uploading: ui.NewSignal(false),
	}
}

// stickerSizeKey maps a sticker size to its form tab key.
func stickerSizeKey(size network.StickerSize) string {
	switch size {
	case network.StickerSizeSmall:
		return "small"
	case network.StickerSizeMedium:
		return "medium"
	case network.StickerSizeLarge:
		return "large"
	}
	return "auto"
}

// stickerSizeFromKey maps a form tab key back to a sticker size.
func stickerSizeFromKey(key string) network.StickerSize {
	switch key {
	case "small":
		return network.StickerSizeSmall
	case "medium":
		return network.StickerSizeMedium
	case "large":
		return network.StickerSizeLarge
	}
	return network.StickerSizeAuto
}

// stickerSizeLabel localizes a sticker size tab key.
func stickerSizeLabel(key string) string {
	switch key {
	case "small":
		return locales.StickerSizeSmall()
	case "medium":
		return locales.StickerSizeMedium()
	case "large":
		return locales.StickerSizeLarge()
	}
	return locales.StickerSizeAuto()
}

// stickerModeKey maps a sticker mode to its form tab key.
func stickerModeKey(mode network.StickerMode) string {
	if mode == network.StickerModeEmote {
		return "emote"
	}
	return "sticker"
}

// stickerModeFromKey maps a form tab key back to a sticker mode.
func stickerModeFromKey(key string) network.StickerMode {
	if key == "emote" {
		return network.StickerModeEmote
	}
	return network.StickerModeSticker
}

// stickerModeLabel localizes a sticker mode tab key.
func stickerModeLabel(key string) string {
	if key == "emote" {
		return locales.StickerModeEmote()
	}
	return locales.StickerModeSticker()
}

// creatorStickerPackStatus maps a pack to its status chip: every stored pack
// is live on the marketplace, so an empty pack is the only incomplete state.
func creatorStickerPackStatus(pack network.StickerPack) (s.Color, string) {
	if len(pack.Stickers) == 0 {
		return iui.Dim, locales.StickerPackStatusEmpty()
	}
	return iui.Success, locales.StickerPackStatusPublished()
}

// creatorStickerPackCountLabel counts a listed pack's stickers. The server
// truncates the preview to eight stickers, so eight reads as "8+".
func creatorStickerPackCountLabel(pack network.StickerPack) string {
	if len(pack.Stickers) >= creatorStickerPreviewCap {
		return locales.StickerPackCountMany(creatorStickerPreviewCap)
	}
	return locales.StickerPackCount(len(pack.Stickers))
}

// creatorStickerStatusChip renders a tinted status pill.
func creatorStickerStatusChip(label string, tone s.Color) {
	pill := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4),
		s.Padding(2, 8), s.Radius(iui.RadiusCapsule), s.NoShrink(true),
		s.Background(tone.Alpha(0.12)),
	))
	pill.Children(func() {
		ui.Text(label).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(11), s.FontWeight(s.Semibold),
			s.TextColor(tone), s.NoWrap(true),
		))
	})
}

// creatorStickerIconButton is one compact icon action inside a sticker card.
func creatorStickerIconButton(label string, icon iui.Icon, tone s.Color, disabled bool, onClick func()) ui.Element {
	btn := ui.ButtonBase().Label(label).Tooltip(label).Style(s.Of(
		s.Width(28), s.Height(28), s.Radius(14), s.NoShrink(true),
		s.Align(s.Center), s.Justify(s.Center),
		s.Background(s.Transparent), s.TextColor(tone),
		s.Hover(s.Background(iui.PillBg), s.TextColor(iui.BaseContent)),
		s.Disabled(s.Opacity(0.35)),
		iui.ButtonMotion,
	))
	if disabled {
		btn.Disabled(true)
	} else {
		btn.OnClick(onClick)
	}
	btn.Children(func() {
		icon.Element(16).Style(s.Of(s.Width(16), s.Height(16)))
	})
	return btn
}

// uploadCreatorStickerImage opens the system image picker and uploads the
// chosen picture to Solar Drive with the sticker usage, then reports the
// uploaded Drive file on the UI thread. Errors are toasted; a cancelled
// picker does nothing.
func (a *App) uploadCreatorStickerImage(c *ui.Context, keyPrefix string, uploading *ui.Signal[bool], onFile func(network.CloudFile)) {
	if c == nil || uploading == nil || uploading.Peek() {
		return
	}
	pick := a.shell.pickFiles
	if pick == nil {
		pick = defaultPickFiles
	}
	go func() {
		paths, err := pick(false, []iuf.FileFilter{{Name: locales.Image(), MIMETypes: []string{creatorStickerImageMIMETypes}}})
		if err != nil || len(paths) == 0 {
			return
		}
		items := pendingFromPaths(paths)
		if len(items) == 0 {
			return
		}
		c.Post(func() {
			uploading.Set(true)
			it := items[0]
			att := &composerAttachment{
				Name: it.Name, MimeType: it.MimeType, Size: it.Size, Path: it.Path, Data: it.Data,
			}
			entry := a.uploads.start(c, keyPrefix+"-"+formatSeq(attachmentSeq.Add(1)), att.uploadFile(creatorStickerUploadUsage))
			if entry == nil {
				uploading.Set(false)
				return
			}
			go func() {
				file, err := entry.wait()
				c.Post(func() {
					uploading.Set(false)
					if err != nil {
						showSnackbar(c, err.Error())
						return
					}
					onFile(file)
				})
			}()
		})
	}()
}

// creatorStickersContent renders the publisher's sticker pack list.
func (a *App) creatorStickersContent(pubName string) {
	c := ui.Current()
	src, hasSource := a.session.source.(CreatorStickerSource)
	authed := a.creatorAuthed()
	canFetch := hasSource && authed

	loading := ui.NewSignal(canFetch)
	loadingMore := ui.NewSignal(false)
	errMsg := ui.NewSignal("")
	packs := ui.NewSignalFunc[[]network.StickerPack](nil, nil)
	total := ui.NewSignal(0)

	form := newCreatorStickerPackForm()
	deleteOpen := ui.NewSignal(false)
	deleteTarget := ui.NewSignalFunc[*network.StickerPack](nil, nil)

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	load := func(offset int, appendMode bool) {
		if !canFetch {
			return
		}
		if appendMode {
			if loadingMore.Peek() {
				return
			}
			loadingMore.Set(true)
		} else {
			loading.Set(true)
			errMsg.Set("")
		}
		go func() {
			page, err := src.ListPublisherStickerPacks(ctx, pubName, network.StickerPackQuery{
				Offset: offset, Take: creatorStickerPageSize,
			})
			c.Post(func() {
				loading.Set(false)
				loadingMore.Set(false)
				if err != nil {
					if appendMode {
						showSnackbar(c, err.Error())
						return
					}
					errMsg.Set(err.Error())
					return
				}
				errMsg.Set("")
				total.Set(page.Total)
				if appendMode {
					next := append(append([]network.StickerPack(nil), packs.Peek()...), page.Packs...)
					packs.Set(next)
					return
				}
				packs.Set(page.Packs)
			})
		}()
	}
	if canFetch {
		load(0, false)
	}

	openForm := func(pack *network.StickerPack) {
		if !canFetch || form.saving.Peek() {
			return
		}
		form.reset(a.session.server, pack)
		form.open.Set(true)
	}

	form.onUpload = func() {
		if !canFetch {
			return
		}
		a.uploadCreatorStickerImage(c, creatorStickerPackImageKey, form.uploading, func(file network.CloudFile) {
			if !form.open.Peek() {
				return
			}
			form.iconID.Set(file.ID)
			form.iconURL.Set(network.FileURL(a.session.server, file.ID, file.StorageURL))
		})
	}

	form.onSubmit = func() {
		if !canFetch || form.saving.Peek() {
			return
		}
		name := strings.TrimSpace(form.name.Peek())
		prefix := strings.TrimSpace(form.prefix.Peek())
		if name == "" {
			form.errMsg.Set(locales.NameRequired())
			return
		}
		if prefix == "" {
			form.errMsg.Set(locales.StickerPackPrefixRequired())
			return
		}
		if !creatorStickerCodePattern.MatchString(prefix) {
			form.errMsg.Set(locales.StickerPackPrefixInvalid())
			return
		}
		editing := form.editing.Peek()
		packID := form.packID.Peek()
		input := network.StickerPackInput{
			IconID:      strings.TrimSpace(form.iconID.Peek()),
			Name:        name,
			Description: strings.TrimSpace(form.desc.Peek()),
			Prefix:      prefix,
		}
		form.errMsg.Set("")
		form.saving.Set(true)
		go func() {
			var err error
			if editing {
				_, err = src.UpdateStickerPack(ctx, packID, input)
			} else {
				_, err = src.CreateStickerPack(ctx, pubName, input)
			}
			c.Post(func() {
				form.saving.Set(false)
				if err != nil {
					form.errMsg.Set(err.Error())
					return
				}
				form.open.Set(false)
				if editing {
					showSnackbar(c, locales.StickerPackUpdated())
				} else {
					showSnackbar(c, locales.StickerPackCreated())
				}
				load(0, false)
			})
		}()
	}

	deletePack := func(pack network.StickerPack) {
		if !canFetch {
			return
		}
		go func() {
			err := src.DeleteStickerPack(ctx, pack.ID)
			c.Post(func() {
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				showSnackbar(c, locales.StickerPackDeleted())
				load(0, false)
			})
		}()
	}

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(locales.CreatorStickers(), iui.GlyphIcon(icons.MaterialStickyNote2), func() {
			iui.PillButton(locales.CreateStickerPack(), iui.GlyphIcon(icons.MaterialAdd), iui.ButtonOptions{
				Size:     iui.SizeSmall,
				Disabled: !canFetch,
				OnClick:  func() { openForm(nil) },
			})
		})
		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			feedColumn(func() {
				sv := iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.Base100}, func() {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(4, 0, 32, 96), s.Gap(12))).Children(func() {
						ui.Dynamic(func() {
							if !canFetch {
								a.creatorSignInEmpty()
								return
							}
							iui.ConsolePanel(iui.PanelOptions{
								Title:       locales.CreatorStickers(),
								Description: locales.StickerPackListHint(pubName),
								Icon:        iui.GlyphIcon(icons.MaterialStickyNote2),
							}, nil)
							if loading.Get() {
								iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 2})
								return
							}
							if msg := errMsg.Get(); msg != "" {
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialWarning),
									Title: locales.StickerPackLoadFailed(),
									Body:  msg,
									Action: func() {
										iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
											Size:    iui.SizeSmall,
											OnClick: func() { load(0, false) },
										})
									},
								})
								return
							}
							list := packs.Get()
							if len(list) == 0 {
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialStickyNote2),
									Title: locales.StickerPackEmpty(),
									Body:  locales.StickerPackEmptyHint(),
									Action: func() {
										iui.ButtonPrimary(locales.CreateStickerPack(), iui.ButtonOptions{
											Size:     iui.SizeSmall,
											Disabled: !canFetch,
											OnClick:  func() { openForm(nil) },
										})
									},
								})
								return
							}
							for i := range list {
								pack := list[i]
								a.creatorStickerPackRow(c, pack,
									func() { a.openCreatorStickerPack(pubName, pack.ID) },
									func() { openForm(&pack) },
									func() {
										target := pack
										deleteTarget.Set(&target)
										deleteOpen.Set(true)
									},
								)
							}
							if len(list) < total.Get() {
								more := iui.Button(locales.LoadMore(), iui.ButtonOptions{
									Kind:     iui.KindQuiet,
									Size:     iui.SizeSmall,
									Disabled: loadingMore.Get(),
									OnClick:  func() { load(len(list), true) },
								})
								more.Style(s.Of(s.Width(s.Fill)))
							}
						})
					})
				})
				sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
			})
		})

		a.creatorStickerPackFormDialog(form)

		// Delete-pack confirmation.
		ui.Dynamic(func() {
			target := deleteTarget.Get()
			body := ""
			if target != nil {
				body = locales.DeleteStickerPackConfirm(target.Name)
			}
			iui.ConfirmAction(deleteOpen, iui.ConfirmOptions{
				Title:       locales.DeleteStickerPack(),
				Body:        body,
				Action:      locales.Delete(),
				CancelLabel: locales.Cancel(),
				Tone:        iui.ToneDanger,
				OnConfirm: func() {
					deleteOpen.Set(false)
					if t := deleteTarget.Peek(); t != nil {
						deletePack(*t)
					}
				},
				OnCancel: func() { deleteOpen.Set(false) },
			})
		})
	})
}

// creatorStickerPackRow renders one publisher pack: cover, name, description,
// sticker count, status, and its open, edit, and delete actions.
func (a *App) creatorStickerPackRow(c *ui.Context, pack network.StickerPack, onOpen, onEdit, onDelete func()) {
	row := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(12, 14),
		s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		s.Align(s.Center), s.Gap(12), s.Font(iui.FontSans),
	))
	row.Children(func() {
		a.stickerPackIcon(pack, 48, 10)
		info := ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(3)))
		info.Children(func() {
			ui.Text(pack.Name).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(14.5), s.FontWeight(s.Semibold),
				s.TextColor(iui.BaseContent), s.SingleLine(true),
			))
			if desc := strings.TrimSpace(pack.Description); desc != "" {
				ui.Text(desc).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
				))
			}
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.GapX(6), s.GapY(4),
			)).Children(func() {
				a.stickerMetaChip(iui.GlyphIcon(icons.MaterialSell), pack.Prefix)
				a.stickerMetaChip(iui.GlyphIcon(icons.MaterialStickyNote2), creatorStickerPackCountLabel(pack))
				tone, status := creatorStickerPackStatus(pack)
				creatorStickerStatusChip(status, tone)
			})
		})
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2), s.NoShrink(true),
		)).Children(func() {
			iui.IconButton(locales.OpenStickerPackNamed(pack.Name), iui.GlyphIcon(icons.MaterialChevronRight), iui.ButtonOptions{
				Kind:    iui.KindQuiet,
				Size:    iui.SizeXSmall,
				OnClick: onOpen,
			})
			iui.IconButton(locales.EditStickerPackNamed(pack.Name), iui.GlyphIcon(icons.MaterialEdit), iui.ButtonOptions{
				Kind:    iui.KindQuiet,
				Size:    iui.SizeXSmall,
				OnClick: onEdit,
			})
			iui.IconButton(locales.DeleteStickerPackNamed(pack.Name), iui.GlyphIcon(icons.MaterialDelete), iui.ButtonOptions{
				Kind:    iui.KindQuiet,
				Size:    iui.SizeXSmall,
				OnClick: onDelete,
			})
		})
	})
}

// creatorStickerPackFormDialog renders the shared pack create/edit dialog.
func (a *App) creatorStickerPackFormDialog(form creatorStickerPackForm) {
	ui.Dynamic(func() {
		title := locales.CreateStickerPack()
		submitLabel := locales.Create()
		if form.editing.Get() {
			title = locales.EditStickerPack()
			submitLabel = locales.SaveChanges()
		}
		iui.Dialog(form.open, iui.DialogOptions{
			Title:      title,
			CloseLabel: locales.Close(),
			MaxWidth:   460,
			MaxHeight:  560,
		}, func() {
			ui.Dynamic(func() {
				ui.Column().Style(s.Of(
					s.Width(s.Fill), s.Padding(14, 16, 16, 16), s.Gap(12),
				)).Children(func() {
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(12),
					)).Children(func() {
						cover := ui.Box().Style(s.Of(
							s.Width(72), s.Height(72), s.NoShrink(true), s.Radius(iui.RadiusControl),
							s.Background(iui.Base200), s.Overflow(s.Clip),
							s.Align(s.Center), s.Justify(s.Center),
						))
						cover.Children(func() {
							if url := strings.TrimSpace(form.iconURL.Get()); url != "" {
								netimage.Image(url, netimage.Options{
									Placeholder: s.Transparent, Fit: ui.Cover, MaxSide: 144,
								}).Style(s.Of(s.Width(s.Fill), s.Height(s.Fill)))
								return
							}
							iui.GlyphIcon(icons.MaterialImage).Element(26).Style(s.Of(
								s.Width(26), s.Height(26), s.TextColor(iui.Faint),
							))
						})
						ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(6))).Children(func() {
							ui.Text(locales.StickerPackCover()).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
								s.TextColor(iui.BaseContent),
							))
							label := locales.StickerChooseImage()
							if form.uploading.Get() {
								label = locales.Processing()
							}
							iui.Button(label, iui.ButtonOptions{
								Size:     iui.SizeXSmall,
								Disabled: form.uploading.Get() || form.saving.Get(),
								OnClick:  form.onUpload,
							})
						})
					})
					iui.TextField(form.name, iui.FieldOptions{
						Label: locales.Name(),
						Size:  iui.FieldMedium,
					})
					iui.TextArea(form.desc, iui.FieldOptions{
						Label: locales.Description(),
						Size:  iui.FieldMedium,
					})
					iui.TextField(form.prefix, iui.FieldOptions{
						Label: locales.StickerPackPrefix(),
						Hint:  locales.StickerPackPrefixHint(),
						Size:  iui.FieldMedium,
					})
					if msg := form.errMsg.Get(); msg != "" {
						ui.Text(msg).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Error),
						))
					}
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill),
						s.Justify(s.End), s.Align(s.Center), s.Gap(8),
					)).Children(func() {
						iui.Button(locales.Cancel(), iui.ButtonOptions{
							Kind:    iui.KindQuiet,
							Size:    iui.SizeXSmall,
							OnClick: func() { form.open.Set(false) },
						})
						if form.saving.Get() {
							submitLabel = locales.Processing()
						}
						iui.ButtonPrimary(submitLabel, iui.ButtonOptions{
							Size:     iui.SizeXSmall,
							Disabled: form.saving.Get(),
							OnClick:  form.onSubmit,
						})
					})
				})
			})
		})
	})
}

// creatorStickerPackContent renders one publisher pack and its stickers.
func (a *App) creatorStickerPackContent(pubName, packID string) {
	c := ui.Current()
	src, hasSource := a.session.source.(CreatorStickerSource)
	authed := a.creatorAuthed()
	canFetch := hasSource && authed

	loading := ui.NewSignal(canFetch)
	errMsg := ui.NewSignal("")
	packSig := ui.NewSignalFunc[*network.StickerPack](nil, nil)
	stickers := ui.NewSignalFunc[[]network.Sticker](nil, nil)
	pendingOrder := ui.NewSignalFunc[[]string](nil, nil)
	savingOrder := ui.NewSignal(false)

	packForm := newCreatorStickerPackForm()
	packDeleteOpen := ui.NewSignal(false)
	stickerForm := newCreatorStickerForm()
	stickerDeleteOpen := ui.NewSignal(false)
	stickerDeleteTarget := ui.NewSignalFunc[*network.Sticker](nil, nil)

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	load := func() {
		if !canFetch {
			loading.Set(false)
			return
		}
		loading.Set(true)
		errMsg.Set("")
		go func() {
			full, err := src.GetPublisherStickerPack(ctx, packID)
			c.Post(func() {
				loading.Set(false)
				if err != nil {
					errMsg.Set(err.Error())
					return
				}
				errMsg.Set("")
				pack := full.Pack
				packSig.Set(&pack)
				stickers.Set(full.Stickers)
				pendingOrder.Set(nil)
			})
		}()
	}
	if canFetch {
		load()
	}

	// orderStickers applies an unsaved reorder over the loaded stickers,
	// keeping any sticker the pending order did not mention.
	orderStickers := func(list []network.Sticker, order []string) []network.Sticker {
		if len(order) == 0 {
			return list
		}
		byID := make(map[string]network.Sticker, len(list))
		for _, st := range list {
			byID[st.ID] = st
		}
		out := make([]network.Sticker, 0, len(list))
		seen := make(map[string]bool, len(order))
		for _, id := range order {
			if st, ok := byID[id]; ok && !seen[id] {
				seen[id] = true
				out = append(out, st)
			}
		}
		for _, st := range list {
			if !seen[st.ID] {
				out = append(out, st)
			}
		}
		return out
	}

	stickerOrderMatches := func(ids []string, list []network.Sticker) bool {
		if len(ids) != len(list) {
			return false
		}
		for i, st := range list {
			if ids[i] != st.ID {
				return false
			}
		}
		return true
	}

	// moveSticker moves one sticker up or down in the display list, staging
	// the new order for saveOrder; moving back to the server order clears it.
	moveSticker := func(list []network.Sticker, from, to int) {
		if from == to || from < 0 || to < 0 || from >= len(list) || to >= len(list) {
			return
		}
		rest := make([]string, 0, len(list))
		for i, st := range list {
			if i != from {
				rest = append(rest, st.ID)
			}
		}
		ids := make([]string, 0, len(list))
		ids = append(ids, rest[:to]...)
		ids = append(ids, list[from].ID)
		ids = append(ids, rest[to:]...)
		if stickerOrderMatches(ids, stickers.Peek()) {
			pendingOrder.Set(nil)
			return
		}
		pendingOrder.Set(ids)
	}

	saveOrder := func() {
		if !canFetch || savingOrder.Peek() {
			return
		}
		order := pendingOrder.Peek()
		if len(order) == 0 {
			return
		}
		items := make([]network.StickerOrderItem, len(order))
		for i, id := range order {
			items[i] = network.StickerOrderItem{ID: id, Order: i}
		}
		savingOrder.Set(true)
		go func() {
			err := src.ReorderStickers(ctx, packID, items)
			c.Post(func() {
				savingOrder.Set(false)
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				showSnackbar(c, locales.StickerOrderSaved())
				load()
			})
		}()
	}

	openPackForm := func() {
		pack := packSig.Peek()
		if !canFetch || pack == nil || packForm.saving.Peek() {
			return
		}
		packForm.reset(a.session.server, pack)
		packForm.open.Set(true)
	}

	packForm.onUpload = func() {
		if !canFetch {
			return
		}
		a.uploadCreatorStickerImage(c, creatorStickerPackImageKey, packForm.uploading, func(file network.CloudFile) {
			if !packForm.open.Peek() {
				return
			}
			packForm.iconID.Set(file.ID)
			packForm.iconURL.Set(network.FileURL(a.session.server, file.ID, file.StorageURL))
		})
	}

	packForm.onSubmit = func() {
		if !canFetch || packForm.saving.Peek() {
			return
		}
		name := strings.TrimSpace(packForm.name.Peek())
		prefix := strings.TrimSpace(packForm.prefix.Peek())
		if name == "" {
			packForm.errMsg.Set(locales.NameRequired())
			return
		}
		if prefix == "" {
			packForm.errMsg.Set(locales.StickerPackPrefixRequired())
			return
		}
		if !creatorStickerCodePattern.MatchString(prefix) {
			packForm.errMsg.Set(locales.StickerPackPrefixInvalid())
			return
		}
		input := network.StickerPackInput{
			IconID:      strings.TrimSpace(packForm.iconID.Peek()),
			Name:        name,
			Description: strings.TrimSpace(packForm.desc.Peek()),
			Prefix:      prefix,
		}
		packForm.errMsg.Set("")
		packForm.saving.Set(true)
		go func() {
			_, err := src.UpdateStickerPack(ctx, packID, input)
			c.Post(func() {
				packForm.saving.Set(false)
				if err != nil {
					packForm.errMsg.Set(err.Error())
					return
				}
				packForm.open.Set(false)
				showSnackbar(c, locales.StickerPackUpdated())
				load()
			})
		}()
	}

	deletePack := func() {
		if !canFetch {
			return
		}
		go func() {
			err := src.DeleteStickerPack(ctx, packID)
			c.Post(func() {
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				showSnackbar(c, locales.StickerPackDeleted())
				if a.nav.router.CanGoBack() {
					a.popRoute()
					return
				}
				a.replaceRoute(creatorStickersPath(pubName))
			})
		}()
	}

	openStickerForm := func(sticker *network.Sticker) {
		if !canFetch || stickerForm.saving.Peek() {
			return
		}
		stickerForm.editing.Set(sticker != nil)
		stickerForm.stickerID.Set("")
		stickerForm.slug.Set("")
		stickerForm.name.Set("")
		stickerForm.imageID.Set("")
		stickerForm.imageURL.Set("")
		stickerForm.size.Set("auto")
		stickerForm.mode.Set("sticker")
		if sticker != nil {
			stickerForm.stickerID.Set(sticker.ID)
			stickerForm.slug.Set(sticker.Slug)
			stickerForm.name.Set(sticker.Name)
			if sticker.Image != nil {
				stickerForm.imageID.Set(sticker.Image.ID)
				stickerForm.imageURL.Set(network.FileURL(a.session.server, sticker.Image.ID, sticker.Image.URL))
			}
			stickerForm.size.Set(stickerSizeKey(sticker.Size))
			stickerForm.mode.Set(stickerModeKey(sticker.Mode))
		}
		stickerForm.errMsg.Set("")
		stickerForm.uploading.Set(false)
		stickerForm.open.Set(true)
	}

	stickerForm.onUpload = func() {
		if !canFetch {
			return
		}
		a.uploadCreatorStickerImage(c, creatorStickerImageKey, stickerForm.uploading, func(file network.CloudFile) {
			if !stickerForm.open.Peek() {
				return
			}
			stickerForm.imageID.Set(file.ID)
			stickerForm.imageURL.Set(network.FileURL(a.session.server, file.ID, file.StorageURL))
		})
	}

	stickerForm.onSubmit = func() {
		if !canFetch || stickerForm.saving.Peek() {
			return
		}
		slug := strings.TrimSpace(stickerForm.slug.Peek())
		name := strings.TrimSpace(stickerForm.name.Peek())
		imageID := strings.TrimSpace(stickerForm.imageID.Peek())
		editing := stickerForm.editing.Peek()
		existingID := strings.TrimSpace(stickerForm.stickerID.Peek())
		if slug == "" {
			stickerForm.errMsg.Set(locales.StickerSlugRequired())
			return
		}
		if !creatorStickerCodePattern.MatchString(slug) {
			stickerForm.errMsg.Set(locales.StickerSlugInvalid())
			return
		}
		if imageID == "" {
			stickerForm.errMsg.Set(locales.StickerImageRequired())
			return
		}
		input := network.StickerInput{
			Slug:    slug,
			Name:    name,
			ImageID: imageID,
			Size:    stickerSizeFromKey(stickerForm.size.Peek()),
			Mode:    stickerModeFromKey(stickerForm.mode.Peek()),
		}
		stickerForm.errMsg.Set("")
		stickerForm.saving.Set(true)
		go func() {
			var err error
			if editing {
				_, err = src.UpdateSticker(ctx, packID, existingID, input)
			} else {
				_, err = src.CreateSticker(ctx, packID, input)
			}
			c.Post(func() {
				stickerForm.saving.Set(false)
				if err != nil {
					stickerForm.errMsg.Set(err.Error())
					return
				}
				stickerForm.open.Set(false)
				if editing {
					showSnackbar(c, locales.StickerUpdated())
				} else {
					showSnackbar(c, locales.StickerCreated())
				}
				load()
			})
		}()
	}

	deleteSticker := func(sticker network.Sticker) {
		if !canFetch {
			return
		}
		go func() {
			err := src.DeleteSticker(ctx, packID, sticker.ID)
			c.Post(func() {
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				showSnackbar(c, locales.StickerDeleted())
				load()
			})
		}()
	}

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(locales.StickerPackTitle(), iui.GlyphIcon(icons.MaterialStickyNote2), func() {
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4),
			)).Children(func() {
				iui.PillButton(locales.AddSticker(), iui.GlyphIcon(icons.MaterialAdd), iui.ButtonOptions{
					Size:     iui.SizeSmall,
					Disabled: !canFetch,
					OnClick:  func() { openStickerForm(nil) },
				})
				iui.IconButton(locales.EditStickerPack(), iui.GlyphIcon(icons.MaterialEdit), iui.ButtonOptions{
					Kind:     iui.KindQuiet,
					Size:     iui.SizeSmall,
					Disabled: !canFetch,
					OnClick:  openPackForm,
				})
				iui.IconButton(locales.DeleteStickerPack(), iui.GlyphIcon(icons.MaterialDelete), iui.ButtonOptions{
					Kind:     iui.KindQuiet,
					Size:     iui.SizeSmall,
					Disabled: !canFetch,
					OnClick: func() {
						if packSig.Peek() == nil {
							return
						}
						packDeleteOpen.Set(true)
					},
				})
			})
		})
		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			feedColumn(func() {
				sv := iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.Base100}, func() {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(4, 0, 32, 96), s.Gap(12))).Children(func() {
						ui.Dynamic(func() {
							if !canFetch {
								a.creatorSignInEmpty()
								return
							}
							if loading.Get() {
								iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonRows, Rows: 3})
								return
							}
							if msg := errMsg.Get(); msg != "" {
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialWarning),
									Title: locales.StickerPackUnavailable(),
									Body:  msg,
									Action: func() {
										iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
											Size:    iui.SizeSmall,
											OnClick: load,
										})
									},
								})
								return
							}
							pack := packSig.Get()
							if pack == nil {
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialStickyNote2),
									Title: locales.StickerPackNotFound(),
								})
								return
							}
							list := orderStickers(stickers.Get(), pendingOrder.Get())
							a.creatorStickerPackHeader(*pack, len(list))
							if len(list) == 0 {
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialStickyNote2),
									Title: locales.NoStickersInPack(),
									Body:  locales.StickerPackEmptyHint(),
									Action: func() {
										iui.ButtonPrimary(locales.AddSticker(), iui.ButtonOptions{
											Size:    iui.SizeSmall,
											OnClick: func() { openStickerForm(nil) },
										})
									},
								})
							} else {
								grid := ui.Row().Style(s.Of(
									s.Direction(s.Horizontal), s.Width(s.Fill), s.Wrap(true),
									s.GapX(10), s.GapY(10),
								))
								grid.Children(func() {
									for i := range list {
										idx := i
										sticker := list[i]
										a.creatorStickerCard(c, *pack, sticker, idx, len(list),
											func() { moveSticker(list, idx, idx-1) },
											func() { moveSticker(list, idx, idx+1) },
											func() { openStickerForm(&sticker) },
											func() {
												target := sticker
												stickerDeleteTarget.Set(&target)
												stickerDeleteOpen.Set(true)
											},
										)
									}
								})
							}
							if pendingOrder.Get() != nil {
								bar := ui.Row().Style(s.Of(
									s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(10, 12),
									s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
									s.Align(s.Center), s.Gap(8),
								))
								bar.Children(func() {
									ui.Text(locales.StickerOrderPending()).Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold),
										s.TextColor(iui.BaseContent),
									))
									ui.Box().Style(s.Of(s.Grow(1)))
									iui.Button(locales.StickerResetOrder(), iui.ButtonOptions{
										Kind:     iui.KindQuiet,
										Size:     iui.SizeXSmall,
										Disabled: savingOrder.Get(),
										OnClick:  func() { pendingOrder.Set(nil) },
									})
									label := locales.StickerSaveOrder()
									if savingOrder.Get() {
										label = locales.Processing()
									}
									iui.ButtonPrimary(label, iui.ButtonOptions{
										Size:     iui.SizeXSmall,
										Disabled: savingOrder.Get(),
										OnClick:  saveOrder,
									})
								})
							}
						})
					})
				})
				sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
			})
		})

		a.creatorStickerPackFormDialog(packForm)
		a.creatorStickerFormDialog(stickerForm)

		// Delete-pack confirmation.
		ui.Dynamic(func() {
			pack := packSig.Get()
			body := ""
			if pack != nil {
				body = locales.DeleteStickerPackConfirm(pack.Name)
			}
			iui.ConfirmAction(packDeleteOpen, iui.ConfirmOptions{
				Title:       locales.DeleteStickerPack(),
				Body:        body,
				Action:      locales.Delete(),
				CancelLabel: locales.Cancel(),
				Tone:        iui.ToneDanger,
				OnConfirm: func() {
					packDeleteOpen.Set(false)
					deletePack()
				},
				OnCancel: func() { packDeleteOpen.Set(false) },
			})
		})

		// Delete-sticker confirmation.
		ui.Dynamic(func() {
			target := stickerDeleteTarget.Get()
			body := ""
			if target != nil {
				body = locales.DeleteStickerConfirm(target.DisplayName())
			}
			iui.ConfirmAction(stickerDeleteOpen, iui.ConfirmOptions{
				Title:       locales.DeleteSticker(),
				Body:        body,
				Action:      locales.Delete(),
				CancelLabel: locales.Cancel(),
				Tone:        iui.ToneDanger,
				OnConfirm: func() {
					stickerDeleteOpen.Set(false)
					if t := stickerDeleteTarget.Peek(); t != nil {
						deleteSticker(*t)
					}
				},
				OnCancel: func() { stickerDeleteOpen.Set(false) },
			})
		})
	})
}

// creatorStickerPackHeader renders the pack's cover, name, description, and
// its prefix, capacity, and ID metadata.
func (a *App) creatorStickerPackHeader(pack network.StickerPack, count int) {
	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(14), s.Radius(iui.RadiusCard),
		s.Background(iui.CardBg), s.Gap(10), s.Font(iui.FontSans),
	))
	card.Children(func() {
		row := ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(14),
		))
		row.Children(func() {
			a.stickerPackIcon(pack, 56, 12)
			info := ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(4)))
			info.Children(func() {
				ui.Text(pack.Name).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(16), s.FontWeight(s.Bold),
					s.TextColor(iui.BaseContent), s.SingleLine(true),
				))
				if desc := strings.TrimSpace(pack.Description); desc != "" {
					ui.Text(desc).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12.5), s.LineHeight(1.4),
						s.TextColor(iui.Dim),
					))
				}
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.GapX(6), s.GapY(4),
				)).Children(func() {
					a.stickerMetaChip(iui.GlyphIcon(icons.MaterialSell), pack.Prefix)
					a.stickerMetaChip(iui.GlyphIcon(icons.MaterialFolder), fmt.Sprintf("%d/%d", count, creatorStickerMaxPerPack))
					a.stickerMetaChip(iui.GlyphIcon(icons.MaterialTitle), pack.ID)
				})
			})
		})
	})
}

// creatorStickerCard renders one sticker in the pack's grid with its preview,
// name, code, size and mode, and its move, copy, edit, and delete actions.
func (a *App) creatorStickerCard(
	c *ui.Context,
	pack network.StickerPack,
	sticker network.Sticker,
	idx, count int,
	moveUp, moveDown, onEdit, onDelete func(),
) {
	cell := ui.Column().Style(s.Of(
		s.Width(168), s.Padding(10), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		s.Gap(6), s.Font(iui.FontSans),
	))
	cell.Children(func() {
		preview := ui.Box().Style(s.Of(
			s.Width(s.Fill), s.Height(96), s.Radius(8), s.Background(iui.Base200),
			s.Overflow(s.Clip), s.Align(s.Center), s.Justify(s.Center),
		))
		preview.Children(func() {
			if url := network.StickerImageURL(a.session.server, sticker); url != "" {
				netimage.Image(url, netimage.Options{
					Placeholder: s.Transparent, Fit: ui.Contain, MaxSide: 192,
				}).Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(6)))
				return
			}
			iui.GlyphIcon(icons.MaterialStickyNote2).Element(28).Style(s.Of(
				s.Width(28), s.Height(28), s.TextColor(iui.Faint),
			))
		})
		ui.Text(sticker.DisplayName()).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
			s.TextColor(iui.BaseContent), s.SingleLine(true),
		))
		ui.Text(sticker.Placeholder(pack.Prefix)).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim), s.SingleLine(true),
		))
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.GapX(4), s.GapY(4),
		)).Children(func() {
			a.stickerMetaChip(iui.GlyphIcon(icons.MaterialZoomOut), stickerSizeLabel(stickerSizeKey(sticker.Size)))
			a.stickerMetaChip(iui.GlyphIcon(icons.MaterialMood), stickerModeLabel(stickerModeKey(sticker.Mode)))
		})
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(2),
		)).Children(func() {
			creatorStickerIconButton(locales.MoveStickerUpNamed(sticker.Slug), iui.GlyphIcon(icons.MaterialArrowUpward), iui.Dim, idx == 0, moveUp)
			creatorStickerIconButton(locales.MoveStickerDownNamed(sticker.Slug), iui.GlyphIcon(icons.MaterialArrowDownward), iui.Dim, idx >= count-1, moveDown)
			creatorStickerIconButton(locales.CopyStickerCodeNamed(sticker.Slug), iui.GlyphIcon(icons.MaterialContentCopy), iui.Dim, false, func() {
				if c == nil {
					return
				}
				c.WriteClipboard(sticker.Placeholder(pack.Prefix))
				showSnackbar(c, locales.StickerCodeCopied())
			})
			creatorStickerIconButton(locales.EditStickerNamed(sticker.Slug), iui.GlyphIcon(icons.MaterialEdit), iui.Dim, false, onEdit)
			creatorStickerIconButton(locales.DeleteStickerNamed(sticker.Slug), iui.GlyphIcon(icons.MaterialDelete), iui.Error, false, onDelete)
		})
	})
}

// creatorStickerFormDialog renders the add/edit sticker dialog.
func (a *App) creatorStickerFormDialog(form creatorStickerForm) {
	ui.Dynamic(func() {
		title := locales.AddSticker()
		submitLabel := locales.Create()
		if form.editing.Get() {
			title = locales.EditSticker()
			submitLabel = locales.SaveChanges()
		}
		iui.Dialog(form.open, iui.DialogOptions{
			Title:      title,
			CloseLabel: locales.Close(),
			MaxWidth:   460,
			MaxHeight:  620,
		}, func() {
			ui.Dynamic(func() {
				ui.Column().Style(s.Of(
					s.Width(s.Fill), s.Padding(14, 16, 16, 16), s.Gap(12),
				)).Children(func() {
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(12),
					)).Children(func() {
						preview := ui.Box().Style(s.Of(
							s.Width(88), s.Height(88), s.NoShrink(true), s.Radius(iui.RadiusControl),
							s.Background(iui.Base200), s.Overflow(s.Clip),
							s.Align(s.Center), s.Justify(s.Center),
						))
						preview.Children(func() {
							if url := strings.TrimSpace(form.imageURL.Get()); url != "" {
								netimage.Image(url, netimage.Options{
									Placeholder: s.Transparent, Fit: ui.Contain, MaxSide: 176,
								}).Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(5)))
								return
							}
							iui.GlyphIcon(icons.MaterialStickyNote2).Element(28).Style(s.Of(
								s.Width(28), s.Height(28), s.TextColor(iui.Faint),
							))
						})
						ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(6))).Children(func() {
							ui.Text(locales.Image()).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
								s.TextColor(iui.BaseContent),
							))
							label := locales.StickerChooseImage()
							if form.uploading.Get() {
								label = locales.Processing()
							}
							iui.Button(label, iui.ButtonOptions{
								Size:     iui.SizeXSmall,
								Disabled: form.uploading.Get() || form.saving.Get(),
								OnClick:  form.onUpload,
							})
						})
					})
					iui.TextField(form.slug, iui.FieldOptions{
						Label: locales.Slug(),
						Hint:  locales.StickerSlugHint(),
						Size:  iui.FieldMedium,
					})
					iui.TextField(form.name, iui.FieldOptions{
						Label: locales.Name(),
						Hint:  locales.StickerNameHint(),
						Size:  iui.FieldMedium,
					})
					ui.Text(locales.StickerSize()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold),
						s.TextColor(iui.Dim),
					))
					iui.SegmentedTabs(form.size, []iui.Tab{
						{Key: "auto", Label: locales.StickerSizeAuto()},
						{Key: "small", Label: locales.StickerSizeSmall()},
						{Key: "medium", Label: locales.StickerSizeMedium()},
						{Key: "large", Label: locales.StickerSizeLarge()},
					}, iui.TabBoxOptions{Label: locales.StickerSize()})
					ui.Text(locales.StickerMode()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold),
						s.TextColor(iui.Dim),
					))
					iui.SegmentedTabs(form.mode, []iui.Tab{
						{Key: "sticker", Label: locales.StickerModeSticker()},
						{Key: "emote", Label: locales.StickerModeEmote()},
					}, iui.TabBoxOptions{Label: locales.StickerMode()})
					if msg := form.errMsg.Get(); msg != "" {
						ui.Text(msg).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Error),
						))
					}
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill),
						s.Justify(s.End), s.Align(s.Center), s.Gap(8),
					)).Children(func() {
						iui.Button(locales.Cancel(), iui.ButtonOptions{
							Kind:    iui.KindQuiet,
							Size:    iui.SizeXSmall,
							OnClick: func() { form.open.Set(false) },
						})
						if form.saving.Get() {
							submitLabel = locales.Processing()
						}
						iui.ButtonPrimary(submitLabel, iui.ButtonOptions{
							Size:     iui.SizeXSmall,
							Disabled: form.saving.Get(),
							OnClick:  form.onSubmit,
						})
					})
				})
			})
		})
	})
}
