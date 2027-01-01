package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// openPublisherTags pushes a publisher's owned-tags page.
func (a *App) openPublisherTags(name string) {
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	a.pushRoute(publisherTagsPath(name))
}

// publisherTagsPage renders Solian's CreatorTagManageScreen.
func (a *App) publisherTagsPage(pubName string, wide func() bool) {
	pubName = strings.TrimPrefix(strings.TrimSpace(pubName), "@")
	a.creatorSplitPage(wide, pubName, func() {
		a.publisherTagsContent(pubName)
	})
}

func publisherTagDisplayTitle(rec network.PublisherTagRecord) string {
	if rec.Name != nil {
		if name := strings.TrimSpace(*rec.Name); name != "" {
			return name
		}
	}
	return "#" + rec.Slug
}

func publisherTagRecordDescription(rec network.PublisherTagRecord) string {
	if rec.Description == nil {
		return ""
	}
	return strings.TrimSpace(*rec.Description)
}

func publisherTagEventLabel(rec network.PublisherTagRecord, locale string, now time.Time) string {
	if rec.EventEndsAt == nil {
		return locales.PublisherTagEvent()
	}
	if !rec.EventEndsAt.After(now) {
		return locales.PublisherTagEventExpired()
	}
	return locales.PublisherTagEventEnds(absoluteTime(locale, *rec.EventEndsAt))
}

func publisherTagRow(c *ui.Context, rec network.PublisherTagRecord, now time.Time, onEdit, onRelease func()) {
	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(12, 14), s.Radius(iui.RadiusCard),
		s.Background(iui.CardBg), s.Gap(4), s.Font(iui.FontSans),
	))
	card.Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(10),
		)).Children(func() {
			icon := iui.GlyphIcon(icons.MaterialSell)
			if rec.IsProtected {
				icon = iui.GlyphIcon(icons.MaterialLock)
			}
			ui.Box().Style(s.Of(
				s.Width(28), s.Height(28), s.NoShrink(true), s.Radius(14),
				s.Background(iui.Primary.Alpha(0.12)), s.Align(s.Center), s.Justify(s.Center),
			)).Children(func() {
				icon.Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Primary)))
			})
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(3))).Children(func() {
				ui.Text(publisherTagDisplayTitle(rec)).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
					s.TextColor(iui.BaseContent), s.SingleLine(true),
				))
				ui.Text("#" + rec.Slug).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
				))
				if desc := publisherTagRecordDescription(rec); desc != "" {
					ui.Text(desc).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12.5), s.LineHeight(1.4),
						s.TextColor(iui.Dim),
					))
				}
				if rec.IsProtected || rec.IsEvent {
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Wrap(true), s.Gap(6), s.Align(s.Center),
					)).Children(func() {
						if rec.IsProtected {
							iui.Chip(locales.PublisherTagProtected())
						}
						if rec.IsEvent {
							iui.Chip(publisherTagEventLabel(rec, c.Locale(), now))
						}
					})
				}
			})
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2), s.NoShrink(true),
			)).Children(func() {
				iui.IconButton(locales.EditPublisherTagNamed(rec.Slug), iui.GlyphIcon(icons.MaterialEdit), iui.ButtonOptions{
					Kind:    iui.KindQuiet,
					Size:    iui.SizeXSmall,
					OnClick: onEdit,
				})
				iui.IconButton(locales.ReleasePublisherTagNamed(rec.Slug), iui.GlyphIcon(icons.MaterialDelete), iui.ButtonOptions{
					Kind:    iui.KindQuiet,
					Size:    iui.SizeXSmall,
					OnClick: onRelease,
				})
			})
		})
	})
}

func (a *App) publisherTagsContent(pubName string) {
	c := ui.Current()
	src, hasSource := a.session.source.(PublisherTagSource)
	authed := a.creatorAuthed()
	canFetch := hasSource && authed

	loading := ui.NewSignal(canFetch)
	errMsg := ui.NewSignal("")
	quota := ui.NewSignalFunc[*network.PublisherTagQuota](nil, nil)

	createOpen := ui.NewSignal(false)
	createSlug := ui.NewSignal("")
	createName := ui.NewSignal("")
	createDesc := ui.NewSignal("")
	creating := ui.NewSignal(false)
	createErr := ui.NewSignal("")

	editOpen := ui.NewSignal(false)
	editSlug := ui.NewSignal("")
	editName := ui.NewSignal("")
	editDesc := ui.NewSignal("")
	savingEdit := ui.NewSignal(false)
	editErr := ui.NewSignal("")

	releaseOpen := ui.NewSignal(false)
	releaseTarget := ui.NewSignalFunc[*network.PublisherTagRecord](nil, nil)

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	load := func() {
		if !canFetch {
			return
		}
		loading.Set(true)
		errMsg.Set("")
		go func() {
			q, err := src.ListPublisherTags(ctx, pubName)
			c.Post(func() {
				loading.Set(false)
				if err != nil {
					errMsg.Set(err.Error())
					return
				}
				errMsg.Set("")
				quota.Set(&q)
			})
		}()
	}
	if canFetch {
		load()
	}

	openCreate := func() {
		if !canFetch {
			return
		}
		createSlug.Set("")
		createName.Set("")
		createDesc.Set("")
		createErr.Set("")
		creating.Set(false)
		createOpen.Set(true)
	}

	submitCreate := func() {
		if !canFetch || creating.Peek() {
			return
		}
		slug := strings.ToLower(strings.TrimSpace(createSlug.Peek()))
		if slug == "" {
			createErr.Set(locales.PublisherTagSlugRequired())
			return
		}
		creating.Set(true)
		createErr.Set("")
		name := strings.TrimSpace(createName.Peek())
		desc := strings.TrimSpace(createDesc.Peek())
		go func() {
			_, err := src.CreatePublisherTag(ctx, pubName, slug, name, desc)
			c.Post(func() {
				creating.Set(false)
				if err != nil {
					createErr.Set(err.Error())
					return
				}
				createOpen.Set(false)
				showSnackbar(c, locales.PublisherTagCreated())
				load()
			})
		}()
	}

	openEdit := func(rec network.PublisherTagRecord) {
		name, desc := "", ""
		if rec.Name != nil {
			name = *rec.Name
		}
		if rec.Description != nil {
			desc = *rec.Description
		}
		editSlug.Set(rec.Slug)
		editName.Set(name)
		editDesc.Set(desc)
		editErr.Set("")
		savingEdit.Set(false)
		editOpen.Set(true)
	}

	submitEdit := func() {
		if !canFetch || savingEdit.Peek() {
			return
		}
		slug := strings.TrimSpace(editSlug.Peek())
		if slug == "" {
			return
		}
		savingEdit.Set(true)
		editErr.Set("")
		name := strings.TrimSpace(editName.Peek())
		desc := strings.TrimSpace(editDesc.Peek())
		go func() {
			_, err := src.UpdatePublisherTag(ctx, pubName, slug, name, desc)
			c.Post(func() {
				savingEdit.Set(false)
				if err != nil {
					editErr.Set(err.Error())
					return
				}
				editOpen.Set(false)
				showSnackbar(c, locales.PublisherTagUpdated())
				load()
			})
		}()
	}

	releaseTag := func(rec network.PublisherTagRecord) {
		if !canFetch {
			return
		}
		go func() {
			_, err := src.ReleasePublisherTag(ctx, pubName, rec.Slug)
			c.Post(func() {
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				showSnackbar(c, locales.PublisherTagReleased())
				load()
			})
		}()
	}

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(locales.PublisherTags(), iui.GlyphIcon(icons.MaterialSell), func() {
			iui.PillButton(locales.CreatePublisherTag(), iui.GlyphIcon(icons.MaterialAdd), iui.ButtonOptions{
				Size:     iui.SizeSmall,
				Disabled: !canFetch,
				OnClick:  openCreate,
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
							q := quota.Get()
							if q != nil {
								iui.ConsolePanel(iui.PanelOptions{
									Title:       locales.ProtectedTagQuota(),
									Note:        fmt.Sprintf("%d/%d", q.Used, q.Total),
									Description: locales.ProtectedTagQuotaDesc(),
									Icon:        iui.GlyphIcon(icons.MaterialLock),
								}, func() {
									ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
										ratio := 0.0
										if q.Total > 0 {
											ratio = float64(q.Used) / float64(q.Total)
											if ratio > 1 {
												ratio = 1
											}
										}
										ui.ProgressBar(func() float64 { return ratio }).Style(s.Of(
											s.Width(s.Fill), s.Height(6),
										))
										ui.Text(locales.ProtectedTagQuotaHint(q.Remaining, q.PerkLevel)).Style(s.Of(
											s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
										))
									})
								})
							}
							if loading.Get() {
								iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 2})
								return
							}
							if msg := errMsg.Get(); msg != "" {
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialWarning),
									Title: locales.FailedPublisherTags(),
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
							var records []network.PublisherTagRecord
							if q != nil {
								records = q.Records
							}
							if len(records) == 0 {
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialSell),
									Title: locales.PublisherTagsEmpty(),
									Body:  locales.PublisherTagsEmptyHint(),
								})
								return
							}
							now := c.Now()
							for i := range records {
								rec := records[i]
								publisherTagRow(c, rec, now, func() {
									openEdit(rec)
								}, func() {
									target := rec
									releaseTarget.Set(&target)
									releaseOpen.Set(true)
								})
							}
						})
					})
				})
				sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
			})
		})

		// Create-tag dialog.
		iui.Dialog(createOpen, iui.DialogOptions{
			Title:      locales.CreatePublisherTagTitle(),
			CloseLabel: locales.Close(),
			MaxWidth:   460,
			MaxHeight:  560,
		}, func() {
			ui.Dynamic(func() {
				ui.Column().Style(s.Of(
					s.Width(s.Fill), s.Padding(14, 16, 16, 16), s.Gap(12),
				)).Children(func() {
					iui.TextField(createSlug, iui.FieldOptions{
						Label:       locales.PublisherTagSlug(),
						Placeholder: locales.PublisherTagSlugHint(),
						Size:        iui.FieldMedium,
					})
					iui.TextField(createName, iui.FieldOptions{
						Label: locales.PublisherTagName(),
						Size:  iui.FieldMedium,
					})
					iui.TextArea(createDesc, iui.FieldOptions{
						Label: locales.PublisherTagDescription(),
						Size:  iui.FieldMedium,
					})
					if msg := createErr.Get(); msg != "" {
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
							OnClick: func() { createOpen.Set(false) },
						})
						label := locales.Create()
						if creating.Get() {
							label = locales.Processing()
						}
						iui.ButtonPrimary(label, iui.ButtonOptions{
							Size:     iui.SizeXSmall,
							Disabled: creating.Get(),
							OnClick:  submitCreate,
						})
					})
				})
			})
		})

		// Edit-tag dialog.
		iui.Dialog(editOpen, iui.DialogOptions{
			Title:      locales.EditPublisherTag(),
			CloseLabel: locales.Close(),
			MaxWidth:   460,
			MaxHeight:  560,
		}, func() {
			ui.Dynamic(func() {
				ui.Column().Style(s.Of(
					s.Width(s.Fill), s.Padding(14, 16, 16, 16), s.Gap(12),
				)).Children(func() {
					ui.Text("#" + editSlug.Get()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
					))
					iui.TextField(editName, iui.FieldOptions{
						Label: locales.PublisherTagName(),
						Size:  iui.FieldMedium,
					})
					iui.TextArea(editDesc, iui.FieldOptions{
						Label: locales.PublisherTagDescription(),
						Size:  iui.FieldMedium,
					})
					if msg := editErr.Get(); msg != "" {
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
							OnClick: func() { editOpen.Set(false) },
						})
						label := locales.Save()
						if savingEdit.Get() {
							label = locales.Processing()
						}
						iui.ButtonPrimary(label, iui.ButtonOptions{
							Size:     iui.SizeXSmall,
							Disabled: savingEdit.Get(),
							OnClick:  submitEdit,
						})
					})
				})
			})
		})

		// Release-tag confirmation.
		ui.Dynamic(func() {
			target := releaseTarget.Get()
			body := ""
			if target != nil {
				body = locales.PublisherTagReleaseConfirm(target.Slug)
			}
			iui.ConfirmAction(releaseOpen, iui.ConfirmOptions{
				Title:       locales.ReleasePublisherTag(),
				Body:        body,
				Action:      locales.ReleasePublisherTag(),
				CancelLabel: locales.Cancel(),
				Tone:        iui.ToneDanger,
				OnConfirm: func() {
					releaseOpen.Set(false)
					if t := releaseTarget.Peek(); t != nil {
						releaseTag(*t)
					}
				},
				OnCancel: func() { releaseOpen.Set(false) },
			})
		})
	})
}
