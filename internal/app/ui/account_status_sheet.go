package ui

import (
	"context"
	"strings"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf"
	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
	"src.solsynth.dev/islandui/iuf/ui/netimage"
)

// Status clear-time presets, mirroring Solian's _ClearPreset.
const (
	statusClearNever = iota
	statusClear30Minutes
	statusClear1Hour
	statusClear4Hours
	statusClearCustom
)

func resolveStatusClearedAt(now time.Time, preset int, custom *time.Time) *time.Time {
	switch preset {
	case statusClear30Minutes:
		t := now.Add(30 * time.Minute)
		return &t
	case statusClear1Hour:
		t := now.Add(time.Hour)
		return &t
	case statusClear4Hours:
		t := now.Add(4 * time.Hour)
		return &t
	case statusClearCustom:
		if custom == nil {
			return nil
		}
		t := *custom
		return &t
	default:
		return nil
	}
}

func statusSheetSection(title string) ui.Element {
	return ui.Text(title).Style(s.Of(
		s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold),
		s.TextColor(iui.Faint), s.PaddingBottom(8), s.LetterSpacing(0.4),
	))
}

func statusImagePreview(server string, f *network.File, size float32) ui.Element {
	box := ui.Box().Style(s.Of(
		s.Width(size), s.Height(size), s.NoShrink(true), s.Radius(8),
		s.Overflow(s.Clip), s.Background(iui.Base300),
	))
	box.Children(func() {
		netimage.Image(statusFileURL(server, f), netimage.Options{
			Placeholder: iui.Base300, Fit: ui.Cover, MaxSide: 240,
		}).Style(s.Of(s.Width(s.Fill), s.Height(s.Fill)))
	})
	return box
}

func statusAssetTile(label string, icon iui.Icon, file *network.File, server string, onTap, onRemove func()) ui.Element {
	row := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Grow(1), s.Basis(0), s.MinWidth(0), s.Align(s.Center), s.Gap(6),
	))
	row.Children(func() {
		tile := ui.ButtonBase().Label(label).Style(s.Of(
			s.Direction(s.Horizontal), s.Grow(1), s.Basis(0), s.MinWidth(0),
			s.Align(s.Center), s.Gap(10), s.Padding(10, 12), s.Radius(12),
			s.Background(iui.Base300.Alpha(0.55)), s.Hover(s.Background(iui.Base300.Alpha(0.75))),
			cardMotion,
		))
		tile.OnClick(onTap)
		tile.Children(func() {
			if file != nil && statusFileURL(server, file) != "" {
				statusImagePreview(server, file, 38)
			} else {
				box := ui.Box().Style(s.Of(
					s.Width(38), s.Height(38), s.NoShrink(true), s.Radius(8),
					s.Background(iui.PrimaryContainer.Alpha(0.65)),
					s.Align(s.Center), s.Justify(s.Center),
				))
				box.Children(func() {
					icon.Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Primary)))
				})
			}
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(1))).Children(func() {
				ui.Text(label).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
					s.TextColor(iui.BaseContent), s.SingleLine(true),
				))
				if file == nil {
					ui.Text(locales.StatusTapToUpload()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim), s.SingleLine(true),
					))
				} else if name := strings.TrimSpace(file.Name); name != "" {
					ui.Text(name).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim), s.SingleLine(true),
					))
				}
			})
		})
		if onRemove != nil && file != nil {
			remove := iui.IconButton(locales.Delete(), iui.GlyphIcon(icons.MaterialClose), iui.ButtonOptions{
				Kind: iui.KindQuiet, Size: iui.SizeXSmall, OnClick: onRemove,
			})
			remove.Style(s.Of(s.NoShrink(true), s.Width(26), s.Height(26)))
		}
	})
	return row
}

func statusAttitudeSegment(icon iui.Icon, label string, selected bool, onTap func()) ui.Element {
	ink := iui.Dim
	iconInk := iui.Dim
	bg := s.Color{}
	weight := s.Weight(500)
	if selected {
		bg = iui.SecondaryContainer
		ink = iui.SecondaryContainerContent
		iconInk = iui.Primary
		weight = s.Semibold
	}
	btn := ui.ButtonBase().Label(label).Style(s.Of(
		s.Direction(s.Horizontal), s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(44),
		s.Align(s.Center), s.Justify(s.Center), s.Gap(6), s.PaddingX(8),
		s.Radius(8), s.Background(bg), s.Hover(s.Background(iui.PillBg)), cardMotion,
	))
	btn.OnClick(onTap)
	btn.Children(func() {
		icon.Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iconInk), s.NoShrink(true)))
		ui.Text(label).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(12.5), s.SingleLine(true),
			s.TextColor(ink), s.FontWeight(weight),
		))
	})
	return btn
}

func statusVisibilityTile(label string, dot s.Color, selected bool, onTap func()) ui.Element {
	bg := iui.Base300.Alpha(0.55)
	ink := iui.BaseContent
	weight := s.Weight(500)
	if selected {
		bg = iui.SecondaryContainer
		ink = iui.SecondaryContainerContent
		weight = s.Semibold
	}
	btn := ui.ButtonBase().Label(label).Style(s.Of(
		s.Direction(s.Horizontal), s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(44),
		s.Align(s.Center), s.Gap(10), s.PaddingX(12), s.Radius(12),
		s.Background(bg), s.Hover(s.Background(iui.PillBg)), cardMotion,
	))
	btn.OnClick(onTap)
	btn.Children(func() {
		ui.Box().Style(s.Of(s.Width(9), s.Height(9), s.Radius(4.5), s.Background(dot), s.NoShrink(true)))
		ui.Text(label).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(13.5), s.SingleLine(true),
			s.TextColor(ink), s.FontWeight(weight),
		))
	})
	return btn
}

func statusClearPill(label string, icon iui.Icon, selected bool, onTap func()) ui.Element {
	bg := iui.Base300.Alpha(0.55)
	ink := iui.BaseContent
	iconInk := iui.Dim
	weight := s.Weight(500)
	if selected {
		bg = iui.SecondaryContainer
		ink = iui.SecondaryContainerContent
		iconInk = iui.SecondaryContainerContent
		weight = s.Semibold
	}
	btn := ui.ButtonBase().Label(label).Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
		s.Padding(8, 14), s.Radius(iui.RadiusCapsule), s.Background(bg),
		s.Hover(s.Background(iui.PillBg)), cardMotion, s.NoShrink(true),
	))
	btn.OnClick(onTap)
	btn.Children(func() {
		if !icon.Empty() {
			icon.Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iconInk)))
		}
		ui.Text(label).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(13), s.TextColor(ink), s.FontWeight(weight),
		))
	})
	return btn
}

// accountStatusSheet mounts the status-creation sheet plus its asset picker,
// custom clear-time picker and delete confirmation.
func (a *App) accountStatusSheet(c *ui.Context, ctx context.Context, open *ui.Signal[bool], statusSig *ui.Signal[*network.AccountStatus]) {
	editing := ui.NewSignal(false)
	labelDraft := ui.NewSignal("")
	symbolDraft := ui.NewSignal("")
	attitude := ui.NewSignal(network.StatusAttitudeNeutral)
	typeDraft := ui.NewSignal(network.StatusTypeDefault)
	clearPreset := ui.NewSignal(statusClearNever)
	customCleared := ui.NewSignalFunc[*time.Time](nil, nil)
	iconFile := ui.NewSignalFunc[*network.File](nil, nil)
	backgroundFile := ui.NewSignalFunc[*network.File](nil, nil)
	submitting := ui.NewSignal(false)
	confirmDelete := ui.NewSignal(false)

	pickerOpen := ui.NewSignal(false)
	pickerForBackground := ui.NewSignal(false)
	pickerLoading := ui.NewSignal(false)
	pickerErr := ui.NewSignal("")
	pickerItems := ui.NewSignalFunc([]network.DriveFile(nil), nil)
	pickerQuery := ui.NewSignal("")

	customOpen := ui.NewSignal(false)
	customDate := ui.NewSignal(c.Now())

	ui.Effect(func() {
		if !open.Get() {
			return
		}
		var st *network.AccountStatus
		if statusSig != nil {
			st = statusSig.Peek()
		}
		isEdit := st != nil && st.IsCustomized
		editing.Set(isEdit)
		if isEdit {
			labelDraft.Set(st.Label)
			symbolDraft.Set(st.Symbol)
			attitude.Set(st.Attitude)
			typeDraft.Set(st.Type)
			if st.ClearedAt != nil {
				clearPreset.Set(statusClearCustom)
				cp := *st.ClearedAt
				customCleared.Set(&cp)
			} else {
				clearPreset.Set(statusClearNever)
				customCleared.Set(nil)
			}
			iconFile.Set(st.Icon)
			backgroundFile.Set(st.Background)
		} else {
			labelDraft.Set("")
			symbolDraft.Set("")
			attitude.Set(network.StatusAttitudeNeutral)
			typeDraft.Set(network.StatusTypeDefault)
			clearPreset.Set(statusClearNever)
			customCleared.Set(nil)
			iconFile.Set(nil)
			backgroundFile.Set(nil)
		}
		submitting.Set(false)
	})

	loadPicker := func() {
		src, ok := a.session.Source.(DriveSource)
		if !ok {
			pickerItems.Set([]network.DriveFile{})
			pickerErr.Set("")
			pickerLoading.Set(false)
			return
		}
		pickerLoading.Set(true)
		pickerErr.Set("")
		go func() {
			page, err := src.ListMyFiles(ctx, network.DriveListQuery{Offset: 0, Take: 100})
			c.Post(func() {
				pickerLoading.Set(false)
				if err != nil {
					pickerErr.Set(err.Error())
					return
				}
				items := make([]network.DriveFile, 0, len(page.Items))
				for _, item := range page.Items {
					if item.IsDirectory() {
						continue
					}
					if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(item.MimeType)), "image/") {
						continue
					}
					items = append(items, item)
				}
				pickerItems.Set(items)
			})
		}()
	}

	openPicker := func(forBackground bool) {
		pickerForBackground.Set(forBackground)
		pickerQuery.Set("")
		pickerItems.Set(nil)
		pickerErr.Set("")
		pickerLoading.Set(false)
		pickerOpen.Set(true)
	}
	ui.Effect(func() {
		if pickerOpen.Get() {
			loadPicker()
		}
	})

	setAsset := func(f *network.File) {
		if pickerForBackground.Peek() {
			backgroundFile.Set(f)
		} else {
			iconFile.Set(f)
		}
		pickerOpen.Set(false)
	}

	uploadAsset := func() {
		pick := a.shell.pickFiles
		if pick == nil {
			pick = defaultPickFiles
		}
		pickerErr.Set("")
		go func() {
			paths, err := pick(false, []iuf.FileFilter{{Name: locales.Image(), MIMETypes: []string{"image/*"}}})
			if err != nil || len(paths) == 0 {
				return
			}
			pending := pendingFromPaths(paths)
			if len(pending) == 0 {
				return
			}
			c.Post(func() {
				it := pending[0]
				att := &composerAttachment{
					Name: it.Name, MimeType: it.MimeType, Size: it.Size, Path: it.Path, Data: it.Data,
				}
				entry := a.uploads.start(c, "status-"+formatSeq(attachmentSeq.Add(1)), att.uploadFile("status"))
				if entry == nil {
					pickerErr.Set(locales.FailedLoad())
					return
				}
				go func() {
					file, err := entry.wait()
					c.Post(func() {
						if err != nil {
							pickerErr.Set(err.Error())
							return
						}
						setAsset(&network.File{ID: file.ID, Name: file.Name, URL: file.StorageURL})
					})
				}()
			})
		}()
	}

	saveStatus := func() {
		if submitting.Peek() {
			return
		}
		mut, ok := a.session.Source.(AccountStatusMutationSource)
		if !ok {
			showSnackbar(c, locales.StatusUnavailable())
			return
		}
		isEdit := editing.Peek()
		now := c.Now()
		req := network.SetAccountStatusRequest{
			Attitude:  attitude.Peek(),
			Type:      typeDraft.Peek(),
			Label:     strings.TrimSpace(labelDraft.Peek()),
			Symbol:    strings.TrimSpace(symbolDraft.Peek()),
			ClearedAt: resolveStatusClearedAt(now, clearPreset.Peek(), customCleared.Peek()),
		}
		if f := iconFile.Peek(); f != nil && strings.TrimSpace(f.ID) != "" {
			id := strings.TrimSpace(f.ID)
			req.IconID = &id
		}
		if f := backgroundFile.Peek(); f != nil && strings.TrimSpace(f.ID) != "" {
			id := strings.TrimSpace(f.ID)
			req.BackgroundID = &id
		}
		submitting.Set(true)
		go func() {
			updated, err := mut.SetAccountStatus(ctx, req, isEdit)
			c.Post(func() {
				submitting.Set(false)
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				if updated.ID == "" {
					updated = network.AccountStatus{}
					if cur := statusSig.Peek(); cur != nil {
						updated = *cur
					}
					updated.Attitude = req.Attitude
					updated.Type = req.Type
					updated.Label = req.Label
					updated.Symbol = req.Symbol
					updated.ClearedAt = req.ClearedAt
					updated.Icon = iconFile.Peek()
					updated.Background = backgroundFile.Peek()
				}
				updated.IsCustomized = true
				statusSig.Set(&updated)
				open.Set(false)
				showSnackbar(c, locales.StatusSaved())
			})
		}()
	}

	deleteStatus := func() {
		if submitting.Peek() {
			return
		}
		mut, ok := a.session.Source.(AccountStatusMutationSource)
		if !ok {
			return
		}
		submitting.Set(true)
		go func() {
			err := mut.DeleteAccountStatus(ctx)
			c.Post(func() {
				submitting.Set(false)
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				statusSig.Set(nil)
				open.Set(false)
				showSnackbar(c, locales.StatusCleared())
			})
		}()
	}

	ui.Dynamic(func() {
		iui.ConfirmAction(confirmDelete, iui.ConfirmOptions{
			Title:       locales.Delete(),
			Body:        locales.StatusDeleteHint(),
			Action:      locales.Delete(),
			CancelLabel: locales.Cancel(),
			Tone:        iui.ToneDanger,
			OnConfirm: func() {
				confirmDelete.Set(false)
				deleteStatus()
			},
			OnCancel: func() { confirmDelete.Set(false) },
		})
	})

	iui.Dialog(customOpen, iui.DialogOptions{
		Title:      locales.StatusClearTime(),
		CloseLabel: locales.Close(),
		MaxWidth:   360,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(16, 20, 20, 20), s.Gap(14))).Children(func() {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))).Children(func() {
				ui.DateInput(customDate).Style(s.Of(s.BorderWidth(0)))
				ui.TimeInput(customDate).Label(locales.StatusClearTime()).Style(s.Of(s.BorderWidth(0)))
			})
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Justify(s.End), s.Gap(8),
			)).Children(func() {
				iui.Button(locales.Cancel(), iui.ButtonOptions{
					Size:    iui.SizeSmall,
					OnClick: func() { customOpen.Set(false) },
				})
				iui.ButtonPrimary(locales.Confirm(), iui.ButtonOptions{
					Size: iui.SizeSmall,
					OnClick: func() {
						now := c.Now()
						picked := customDate.Peek()
						if !picked.After(now) {
							picked = now.Add(5 * time.Minute)
						}
						cp := picked
						customCleared.Set(&cp)
						clearPreset.Set(statusClearCustom)
						customOpen.Set(false)
					},
				})
			})
		})
	})

	ui.Dynamic(func() {
		title := locales.StatusIcon()
		if pickerForBackground.Get() {
			title = locales.StatusBackground()
		}
		iui.SheetScaffold(pickerOpen, iui.SheetScaffoldOptions{
			Title:        title,
			CloseLabel:   locales.Close(),
			MaxWidth:     620,
			HeightFactor: 0.7,
		}, func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(0, 20, 16, 20), s.Gap(10))).Children(func() {
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8))).Children(func() {
					search := iui.SearchField(pickerQuery, iui.SearchOptions{
						Placeholder: locales.Image(),
						Label:       locales.Image(),
						ClearLabel:  locales.ClearSearch(),
					})
					search.Style(s.Of(s.Grow(1)))
					iui.Button(locales.StatusTapToUpload(), iui.ButtonOptions{
						Size:    iui.SizeSmall,
						OnClick: uploadAsset,
					})
				})
				ui.Dynamic(func() {
					if msg := pickerErr.Get(); msg != "" {
						iui.Note(iui.ToneWarning, msg)
					}
					if pickerLoading.Get() {
						iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 3})
						return
					}
					q := strings.ToLower(strings.TrimSpace(pickerQuery.Get()))
					items := pickerItems.Get()
					filtered := make([]network.DriveFile, 0, len(items))
					for _, it := range items {
						if q != "" && !strings.Contains(strings.ToLower(driveDisplayName(it)), q) {
							continue
						}
						filtered = append(filtered, it)
					}
					if len(filtered) == 0 {
						iui.EmptyState(iui.EmptyStateOptions{
							Icon:  iui.GlyphIcon(icons.MaterialImage),
							Title: locales.DataEmpty(),
						})
						return
					}
					for _, f := range filtered {
						item := f
						row := ui.ButtonBase().Label(driveDisplayName(item)).Style(s.Of(
							s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
							s.Gap(10), s.Padding(8, 10), s.Radius(iui.RadiusControl),
							s.Background(iui.CardBg), s.Hover(s.Background(iui.CardBgHover)), cardMotion,
						))
						row.OnClick(func() {
							setAsset(&network.File{ID: item.ID, Name: item.Name, URL: item.StorageURL})
						})
						row.Children(func() {
							statusImagePreview(a.session.Server, &network.File{ID: item.ID, URL: item.StorageURL}, 40)
							ui.Text(driveDisplayName(item)).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.BaseContent),
								s.Grow(1), s.MinWidth(0), s.SingleLine(true),
							))
						})
					}
				})
			})
		})
	})

	ui.Dynamic(func() {
		title := locales.StatusCreate()
		if editing.Get() {
			title = locales.StatusUpdate()
		}
		iui.SheetScaffold(open, iui.SheetScaffoldOptions{
			Title:        title,
			CloseLabel:   locales.Close(),
			MaxWidth:     520,
			HeightFactor: 0.88,
			Actions: func() {
				ui.Dynamic(func() {
					busy := submitting.Get()
					if editing.Get() {
						del := iui.IconButton(locales.Delete(), iui.GlyphIcon(icons.MaterialDelete), iui.ButtonOptions{
							Kind:     iui.KindQuiet,
							Size:     iui.SizeXSmall,
							Disabled: busy,
							OnClick:  func() { confirmDelete.Set(true) },
						})
						del.Style(s.Of(s.TextColor(iui.Error)))
					}
					submitLabel := locales.Create()
					if editing.Get() {
						submitLabel = locales.Update()
					}
					submit := ui.ButtonBase().Label(submitLabel).Style(s.Of(
						s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
						s.Padding(6, 12), s.Radius(iui.RadiusCapsule),
						s.Background(iui.Primary), s.TextColor(iui.PrimaryContent),
						s.Hover(s.Background(iui.Primary.Alpha(0.86))), cardMotion,
					))
					if busy {
						submit.Disabled(true)
					} else {
						submit.OnClick(saveStatus)
					}
					submit.Children(func() {
						if busy {
							spinner := ui.Box().Style(s.Of(s.Width(16), s.Height(16), s.NoShrink(true)))
							spinner.Children(func() {
								iui.OutlineSpinner(iui.OutlineSpinnerOptions{Radius: 8, Stroke: 2, Color: iui.PrimaryContent})
							})
						} else {
							iui.GlyphIcon(icons.MaterialCheck).Element(18).Style(s.Of(
								s.Width(18), s.Height(18), s.TextColor(iui.PrimaryContent),
							))
						}
						ui.Text(submitLabel).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
							s.TextColor(iui.PrimaryContent),
						))
					})
				})
			},
		}, func() {
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Padding(4, 20, 28, 20), s.Gap(18),
			)).Children(func() {
				ui.Dynamic(func() {
					now := c.Now()
					locale := c.Locale()
					label := strings.TrimSpace(labelDraft.Get())
					symbol := strings.TrimSpace(symbolDraft.Get())
					typeValue := typeDraft.Get()
					attitudeValue := attitude.Get()
					cleared := resolveStatusClearedAt(now, clearPreset.Get(), customCleared.Peek())
					icon := iconFile.Get()
					background := backgroundFile.Get()
					typeLabel := statusTypeDraftLabel(typeValue)
					title := label
					if title == "" {
						title = typeLabel
					}
					hasMedia := icon != nil || background != nil
					if !hasMedia {
						meta := ""
						if cleared != nil {
							meta = statusClearTimeLabel(locale, cleared)
						} else if symbol != "" {
							meta = symbol
						}
						preview := ui.Box().Style(s.Of(
							s.Width(s.Fill), s.Radius(iui.RadiusCard),
							s.Background(iui.Base300.Alpha(0.55)),
						))
						preview.Children(func() {
							statusInlineView(statusInlineOptions{
								Title:          title,
								Attitude:       attitudeValue,
								HasAttitude:    true,
								Meta:           meta,
								IndicatorColor: statusTypeColor(typeValue),
								PaddingX:       16,
								PaddingY:       14,
							})
						})
					} else {
						trailing := ""
						var trailingIcon iui.Icon
						if cleared != nil {
							trailing = statusClearTimeLabel(locale, cleared)
							trailingIcon = iui.GlyphIcon(icons.MaterialSchedule)
						}
						statusCardView(statusCardOptions{
							Server:         a.session.Server,
							Title:          title,
							Subtitle:       symbol,
							TrailingText:   trailing,
							TrailingIcon:   trailingIcon,
							Icon:           icon,
							Background:     background,
							IndicatorColor: statusTypeColor(typeValue),
							Attitude:       attitudeValue,
							HasAttitude:    true,
						})
					}
				})

				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(12),
				)).Children(func() {
					labelBox := ui.Box().Style(s.Of(s.Grow(5), s.Basis(0), s.MinWidth(0)))
					labelBox.Children(func() {
						iui.TextField(labelDraft, iui.FieldOptions{
							Label:       locales.StatusLabel(),
							Placeholder: locales.StatusCreateHint(),
						})
					})
					symbolBox := ui.Box().Style(s.Of(s.Grow(3), s.Basis(0), s.MinWidth(0)))
					symbolBox.Children(func() {
						iui.TextField(symbolDraft, iui.FieldOptions{
							Label: locales.StatusSymbol(),
						})
					})
				})

				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(2))).Children(func() {
					statusSheetSection(locales.StatusAppearance())
					ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Gap(12))).Children(func() {
						ui.Dynamic(func() {
							icon := iconFile.Get()
							statusAssetTile(locales.StatusIcon(), iui.FilledGlyphIcon(icons.MaterialImage), icon, a.session.Server, func() {
								openPicker(false)
							}, func() { iconFile.Set(nil) })
						})
						ui.Dynamic(func() {
							background := backgroundFile.Get()
							statusAssetTile(locales.StatusBackground(), iui.FilledGlyphIcon(icons.MaterialWallpaper), background, a.session.Server, func() {
								openPicker(true)
							}, func() { backgroundFile.Set(nil) })
						})
					})
				})

				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(2))).Children(func() {
					statusSheetSection(locales.StatusAttitude())
					ui.Dynamic(func() {
						cur := attitude.Get()
						ui.Row().Style(s.Of(
							s.Direction(s.Horizontal), s.Width(s.Fill), s.Gap(4),
							s.Padding(4), s.Radius(12), s.Background(iui.Base300.Alpha(0.45)),
						)).Children(func() {
							statusAttitudeSegment(iui.FilledGlyphIcon(icons.MaterialSunny), locales.AttitudePositive(),
								cur == network.StatusAttitudePositive, func() { attitude.Set(network.StatusAttitudePositive) })
							statusAttitudeSegment(iui.FilledGlyphIcon(icons.MaterialCircle), locales.AttitudeNeutral(),
								cur == network.StatusAttitudeNeutral, func() { attitude.Set(network.StatusAttitudeNeutral) })
							statusAttitudeSegment(iui.FilledGlyphIcon(icons.MaterialRainy), locales.AttitudeNegative(),
								cur == network.StatusAttitudeNegative, func() { attitude.Set(network.StatusAttitudeNegative) })
						})
					})
				})

				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(2))).Children(func() {
					statusSheetSection(locales.StatusVisibility())
					ui.Dynamic(func() {
						cur := typeDraft.Get()
						opts := []struct {
							value int
							label string
						}{
							{network.StatusTypeDefault, locales.StatusOnline()},
							{network.StatusTypeBusy, locales.StatusBusy()},
							{network.StatusTypeDoNotDisturb, locales.StatusNotDisturb()},
							{network.StatusTypeInvisible, locales.StatusInvisible()},
						}
						ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
							for row := 0; row < 2; row++ {
								ui.Row().Style(s.Of(
									s.Direction(s.Horizontal), s.Width(s.Fill), s.Gap(8),
								)).Children(func() {
									for col := 0; col < 2; col++ {
										o := opts[row*2+col]
										value := o.value
										statusVisibilityTile(o.label, statusTypeColor(value), cur == value, func() {
											typeDraft.Set(value)
										})
									}
								})
							}
						})
						ui.Text(statusVisibilityDescription(cur)).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12), s.LineHeight(1.4),
							s.TextColor(iui.Dim), s.PaddingTop(6),
						))
					})
				})

				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(2))).Children(func() {
					statusSheetSection(locales.StatusClearTime())
					ui.Dynamic(func() {
						cur := clearPreset.Get()
						locale := c.Locale()
						customLabel := locales.Custom()
						if cur == statusClearCustom {
							if t := customCleared.Get(); t != nil {
								customLabel = statusClearTimeLabel(locale, t)
							}
						}
						opts := []struct {
							preset int
							label  string
							icon   iui.Icon
						}{
							{statusClearNever, locales.StatusNoAutoClear(), iui.Icon{}},
							{statusClear30Minutes, statusMinutesAbbrev(30), iui.Icon{}},
							{statusClear1Hour, statusHoursAbbrev(1), iui.Icon{}},
							{statusClear4Hours, statusHoursAbbrev(4), iui.Icon{}},
							{statusClearCustom, customLabel, iui.GlyphIcon(icons.MaterialSchedule)},
						}
						iui.HScroll(iui.HScrollOptions{
							NoScrollButtons: true,
							Content: func() {
								for _, o := range opts {
									option := o
									statusClearPill(option.label, option.icon, cur == option.preset, func() {
										if option.preset == statusClearCustom {
											now := c.Now()
											seed := now.Add(time.Hour)
											if prev := customCleared.Peek(); prev != nil && prev.After(now) {
												seed = *prev
											}
											customDate.Set(seed)
											customOpen.Set(true)
										} else {
											clearPreset.Set(option.preset)
										}
									})
								}
							},
						})
					})
				})
			})
		})
	})
}

func statusTypeDraftLabel(t int) string {
	switch t {
	case network.StatusTypeBusy:
		return locales.StatusBusy()
	case network.StatusTypeDoNotDisturb:
		return locales.StatusNotDisturb()
	case network.StatusTypeInvisible:
		return locales.StatusInvisible()
	default:
		return locales.StatusOnline()
	}
}

func statusVisibilityDescription(t int) string {
	switch t {
	case network.StatusTypeBusy:
		return locales.StatusBusyDescription()
	case network.StatusTypeDoNotDisturb:
		return locales.StatusNotDisturbDescription()
	case network.StatusTypeInvisible:
		return locales.StatusInvisibleDescription()
	default:
		return locales.StatusVisibleDescription()
	}
}
