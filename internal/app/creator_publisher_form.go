package app

import (
	"context"
	"strings"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf"
	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// openPublisherForm pushes the publisher create (empty name) or edit form.
func (a *App) openPublisherForm(name string) {
	a.pushRoute(publisherFormPath(name))
}

// publisherFormPage renders Solian's EditPublisherScreen for creating or
// editing a publisher.
func (a *App) publisherFormPage(editName string, wide func() bool) {
	editName = strings.TrimPrefix(strings.TrimSpace(editName), "@")
	a.creatorSplitPage(wide, editName, func() {
		a.publisherFormContent(editName)
	})
}

func (a *App) publisherFormContent(editName string) {
	c := ui.Current()
	editing := editName != ""
	hubSrc, hasHub := a.session.source.(CreatorHubSource)
	manageSrc, hasManage := a.session.source.(PublisherManageSource)
	authed := a.creatorAuthed()
	canLoad := hasHub && authed && editing
	canSave := hasManage && authed

	name := ui.NewSignal("")
	nick := ui.NewSignal("")
	bio := ui.NewSignal("")
	pictureID := ui.NewSignal("")
	backgroundID := ui.NewSignal("")
	loading := ui.NewSignal(canLoad)
	loadErr := ui.NewSignal("")
	saving := ui.NewSignal(false)
	formErr := ui.NewSignal("")
	uploading := ui.NewSignal("")

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	load := func() {
		if !canLoad {
			loading.Set(false)
			return
		}
		loading.Set(true)
		loadErr.Set("")
		go func() {
			item, err := hubSrc.GetPublisher(ctx, editName)
			c.Post(func() {
				loading.Set(false)
				if err != nil {
					loadErr.Set(err.Error())
					return
				}
				loadErr.Set("")
				name.Set(item.Name)
				nick.Set(item.Nick)
				bio.Set(item.Bio)
				if item.Picture != nil {
					pictureID.Set(item.Picture.ID)
				} else {
					pictureID.Set("")
				}
				if item.Background != nil {
					backgroundID.Set(item.Background.ID)
				} else {
					backgroundID.Set("")
				}
			})
		}()
	}
	if canLoad {
		load()
	}

	goBack := func() {
		if a.nav.router.CanGoBack() {
			a.popRoute()
			return
		}
		a.replaceRoute(pathCreators)
	}

	uploadAsset := func(position string) {
		if !authed || uploading.Peek() != "" {
			return
		}
		pick := a.shell.pickFiles
		if pick == nil {
			pick = defaultPickFiles
		}
		usage := "publisher_picture"
		label := locales.ChangeProfilePicture()
		if position == "background" {
			usage = "publisher_background"
			label = locales.ChangeBackgroundImage()
		}
		go func() {
			paths, err := pick(false, []iuf.FileFilter{{Name: locales.Image(), MIMETypes: []string{"image/*"}}})
			if err != nil || len(paths) == 0 {
				return
			}
			items := pendingFromPaths(paths)
			if len(items) == 0 {
				return
			}
			c.Post(func() {
				uploading.Set(label)
				it := items[0]
				att := &composerAttachment{
					Name: it.Name, MimeType: it.MimeType, Size: it.Size, Path: it.Path, Data: it.Data,
				}
				entry := a.uploads.start(c, "publisher-"+position+"-"+formatSeq(attachmentSeq.Add(1)), att.uploadFile(usage))
				go func() {
					file, err := entry.wait()
					c.Post(func() {
						uploading.Set("")
						if err != nil {
							showSnackbar(c, err.Error())
							return
						}
						if position == "background" {
							backgroundID.Set(file.ID)
						} else {
							pictureID.Set(file.ID)
						}
						showSnackbar(c, locales.Saved())
					})
				}()
			})
		}()
	}

	save := func() {
		if !canSave || saving.Peek() {
			return
		}
		pubName := strings.TrimSpace(name.Peek())
		if editing {
			pubName = editName
		}
		pubNick := strings.TrimSpace(nick.Peek())
		if pubName == "" || pubNick == "" {
			formErr.Set(locales.PublisherNameRequired())
			return
		}
		formErr.Set("")
		saving.Set(true)
		input := network.PublisherInput{
			Name:         pubName,
			Nick:         pubNick,
			Bio:          strings.TrimSpace(bio.Peek()),
			PictureID:    strings.TrimSpace(pictureID.Peek()),
			BackgroundID: strings.TrimSpace(backgroundID.Peek()),
		}
		go func() {
			var err error
			if editing {
				_, err = manageSrc.UpdatePublisher(ctx, editName, input)
			} else {
				_, err = manageSrc.CreatePublisher(ctx, input)
			}
			c.Post(func() {
				saving.Set(false)
				if err != nil {
					formErr.Set(err.Error())
					showSnackbar(c, err.Error())
					return
				}
				if editing {
					showSnackbar(c, locales.PublisherUpdated())
				} else {
					showSnackbar(c, locales.PublisherCreated())
				}
				if a.nav.router.CanGoBack() {
					a.popRoute()
				} else {
					a.replaceRoute(creatorHubPath(pubName))
				}
			})
		}()
	}

	title := locales.CreatePublisherTitle()
	if editing {
		title = locales.EditPublisher()
	}

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(title, iui.GlyphIcon(icons.MaterialStorefront), nil)
		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			feedColumn(func() {
				sv := iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.Base100}, func() {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(4, 0, 32, 96), s.Gap(12))).Children(func() {
						ui.Dynamic(func() {
							if !authed {
								a.creatorSignInEmpty()
								return
							}
							if editing && loading.Get() {
								iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonRows, Rows: 4, Rules: false})
								return
							}
							if msg := loadErr.Get(); msg != "" {
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialWarning),
									Title: locales.PublisherLoadFailed(),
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
							card := ui.Column().Style(s.Of(
								s.Width(s.Fill), s.Padding(16), s.Gap(12),
								s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
							))
							card.Children(func() {
								iui.TextField(name, iui.FieldOptions{
									Label:    locales.Username(),
									Hint:     locales.UsernameCannotChangeHint(),
									Disabled: editing,
									Size:     iui.FieldMedium,
								})
								iui.TextField(nick, iui.FieldOptions{
									Label: locales.Nickname(),
									Size:  iui.FieldMedium,
								})
								iui.TextArea(bio, iui.FieldOptions{
									Label:       locales.Bio(),
									Placeholder: locales.BioPlaceholder(),
									Size:        iui.FieldMedium,
								})
								ui.Dynamic(func() {
									ui.Row().Style(s.Of(
										s.Direction(s.Horizontal), s.Width(s.Fill), s.Gap(8), s.Align(s.Center),
									)).Children(func() {
										iui.Button(locales.ChangeProfilePicture(), iui.ButtonOptions{
											Size:     iui.SizeSmall,
											Disabled: uploading.Get() != "",
											OnClick:  func() { uploadAsset("picture") },
										})
										iui.Button(locales.ChangeBackgroundImage(), iui.ButtonOptions{
											Size:     iui.SizeSmall,
											Disabled: uploading.Get() != "",
											OnClick:  func() { uploadAsset("background") },
										})
									})
									if uploading.Get() != "" {
										ui.Text(locales.Processing()).Style(s.Of(
											s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
										))
									}
									if msg := formErr.Get(); msg != "" {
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
											OnClick: goBack,
										})
										label := locales.Save()
										if saving.Get() {
											label = locales.Processing()
										}
										iui.ButtonPrimary(label, iui.ButtonOptions{
											Size:     iui.SizeSmall,
											Disabled: saving.Get() || !canSave,
											OnClick:  save,
										})
									})
								})
							})
						})
					})
				})
				sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
			})
		})
	})
}
