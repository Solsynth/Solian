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

// AccountBoardSource optionally reads and replaces the signed-in account's
// profile board.
type AccountBoardSource interface {
	GetMyAccountBoard(ctx context.Context) ([]network.AccountBoardItem, error)
	UpdateMyAccountBoard(ctx context.Context, items []network.AccountBoardItem) error
}

var boardPrebuiltOrder = []string{
	"activity", "badges", "leveling", "social_credits", "contacts",
	"connections", "publishers", "notable_days", "verification", "fortune",
}

func boardPrebuiltInfo(key string) (iui.Icon, string, string) {
	switch key {
	case "activity":
		return iui.GlyphIcon(icons.MaterialPodcasts), locales.ActivityPresence(), locales.ActivityBoardDescription()
	case "badges":
		return iui.GlyphIcon(icons.MaterialWorkspacePremium), locales.Badges(), locales.BadgesBoardDescription()
	case "leveling":
		return iui.GlyphIcon(icons.MaterialTrendingUp), locales.Leveling(), locales.LevelingBoardDescription()
	case "social_credits":
		return iui.GlyphIcon(icons.MaterialThumbUp), locales.BoardSocialCredits(), locales.SocialCreditsBoardDescription()
	case "contacts":
		return iui.GlyphIcon(icons.MaterialContactMail), locales.ContactMethod(), locales.ContactsBoardDescription()
	case "connections":
		return iui.GlyphIcon(icons.MaterialLink), locales.AccountConnections(), locales.AccountConnectionsDescription()
	case "publishers":
		return iui.GlyphIcon(icons.MaterialStorefront), locales.Publishers(), locales.PublishersBoardDescription()
	case "notable_days":
		return iui.GlyphIcon(icons.MaterialCalendarMonth), locales.NotableDay(), locales.NotableDaysBoardDescription()
	case "verification":
		return iui.FilledGlyphIcon(icons.MaterialVerified), locales.Verification(), locales.VerificationBoardDescription()
	case "fortune":
		return iui.GlyphIcon(icons.MaterialBolt), locales.FortuneGraph(), locales.FortuneBoardDescription()
	}
	return iui.GlyphIcon(icons.MaterialDescription), key, ""
}

func boardIsCustom(item network.AccountBoardItem) bool {
	if item.Kind == 1 {
		return true
	}
	return item.Kind == 0 && (item.WidgetKey == "text" || item.WidgetKey == "image")
}

// boardNormalize keeps the server order, fills in missing prebuilt widgets
// disabled, and clamps payload maps.
func boardNormalize(items []network.AccountBoardItem, fresh bool) []network.AccountBoardItem {
	seen := map[string]bool{}
	out := make([]network.AccountBoardItem, 0, len(items)+len(boardPrebuiltOrder))
	for _, it := range items {
		if it.Payload == nil {
			it.Payload = map[string]any{}
		}
		if !boardIsCustom(it) {
			if !seen[it.WidgetKey] {
				seen[it.WidgetKey] = true
				out = append(out, it)
			}
			continue
		}
		out = append(out, it)
	}
	for _, key := range boardPrebuiltOrder {
		if seen[key] {
			continue
		}
		out = append(out, network.AccountBoardItem{Kind: 0, WidgetKey: key, IsEnabled: fresh, Payload: map[string]any{}})
	}
	return out
}

// accountBoardEditorPage renders the profile board editor: toggle and
// reorder widgets, add text/image widgets, and save.
func (a *App) accountBoardEditorPage(wide func() bool) {
	c := ui.Current()
	src, hasSource := a.session.source.(AccountBoardSource)
	authed := strings.TrimSpace(a.session.token) != "" || (a.session.source != nil && isStubSource(a.session.source))
	canSave := hasSource && authed

	items := ui.NewSignalFunc[[]network.AccountBoardItem](nil, nil)
	loading := ui.NewSignal(canSave)
	loaded := ui.NewSignal(false)
	errMsg := ui.NewSignal("")
	saving := ui.NewSignal(false)
	uploading := ui.NewSignal(false)

	addOpen := ui.NewSignal(false)
	textOpen := ui.NewSignal(false)
	textIndex := ui.NewSignal(-1)
	textContent := ui.NewSignal("")
	textErr := ui.NewSignal("")

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	load := func() {
		if !canSave {
			loading.Set(false)
			loaded.Set(true)
			items.Set(boardNormalize(nil, true))
			return
		}
		loading.Set(true)
		errMsg.Set("")
		go func() {
			list, err := src.GetMyAccountBoard(ctx)
			c.Post(func() {
				loading.Set(false)
				loaded.Set(true)
				if err != nil {
					errMsg.Set(err.Error())
					return
				}
				items.Set(boardNormalize(list, len(list) == 0))
			})
		}()
	}
	load()

	save := func() {
		if !canSave || saving.Peek() {
			return
		}
		saving.Set(true)
		errMsg.Set("")
		next := append([]network.AccountBoardItem(nil), items.Peek()...)
		go func() {
			err := src.UpdateMyAccountBoard(ctx, next)
			c.Post(func() {
				saving.Set(false)
				if err != nil {
					errMsg.Set(err.Error())
					showSnackbar(c, err.Error())
					return
				}
				showSnackbar(c, locales.SettingsSaved())
			})
		}()
	}

	openTextEditor := func(index int) {
		textIndex.Set(index)
		textErr.Set("")
		if index >= 0 && index < len(items.Peek()) {
			if content, ok := items.Peek()[index].Payload["content"].(string); ok {
				textContent.Set(content)
			} else {
				textContent.Set("")
			}
		} else {
			textContent.Set("")
		}
		textOpen.Set(true)
	}

	addImage := func() {
		if !canSave || uploading.Peek() {
			return
		}
		pick := a.shell.pickFiles
		if pick == nil {
			pick = defaultPickFiles
		}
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
				uploading.Set(true)
				it := pending[0]
				att := &composerAttachment{
					Name: it.Name, MimeType: it.MimeType, Size: it.Size, Path: it.Path, Data: it.Data,
				}
				entry := a.uploads.start(c, "board-image-"+formatSeq(attachmentSeq.Add(1)), att.uploadFile("board"))
				go func() {
					file, err := entry.wait()
					c.Post(func() {
						uploading.Set(false)
						if err != nil {
							showSnackbar(c, err.Error())
							return
						}
						next := append([]network.AccountBoardItem(nil), items.Peek()...)
						next = append(next, network.AccountBoardItem{
							Kind: 0, WidgetKey: "image", IsEnabled: true,
							Payload: map[string]any{"file_id": file.ID, "file_ids": []string{file.ID}},
						})
						items.Set(next)
					})
				}()
			})
		}()
	}

	moveItem := func(index, delta int) {
		list := append([]network.AccountBoardItem(nil), items.Peek()...)
		target := index + delta
		if index < 0 || index >= len(list) || target < 0 || target >= len(list) {
			return
		}
		list[index], list[target] = list[target], list[index]
		items.Set(list)
	}

	removeItem := func(index int) {
		list := append([]network.AccountBoardItem(nil), items.Peek()...)
		if index < 0 || index >= len(list) {
			return
		}
		list = append(list[:index], list[index+1:]...)
		items.Set(list)
	}

	toggleItem := func(index int) {
		list := append([]network.AccountBoardItem(nil), items.Peek()...)
		if index < 0 || index >= len(list) {
			return
		}
		list[index].IsEnabled = !list[index].IsEnabled
		items.Set(list)
	}

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(locales.EditBoard(), iui.GlyphIcon(icons.MaterialDashboardCustomize), func() {
			ui.Dynamic(func() {
				headerIcon(locales.SaveChanges(), iui.GlyphIcon(icons.MaterialCheck), save)
			})
		})
		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			col := ui.Column().Style(s.Of(s.Width(s.Fill), s.MaxWidth(680), s.Height(s.Fill), s.MinHeight(0), s.PaddingX(12)))
			col.Children(func() {
				sv := iui.ScrollView(iui.ScrollOptions{Extent: 24, Color: iui.Base100}, func() {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(4, 0, 32, 24), s.Gap(12))).Children(func() {
						if !canSave {
							iui.EmptyState(iui.EmptyStateOptions{
								Icon:  iui.GlyphIcon(icons.MaterialDashboardCustomize),
								Title: locales.SignIn(),
								Body:  locales.EditBoardDescription(),
							})
							return
						}
						ui.Text(locales.EditBoardDescription()).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Dim), s.LineHeight(1.4),
						))
						if msg := errMsg.Get(); msg != "" && !loading.Get() {
							ui.Text(msg).Style(s.Of(s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Error)))
						}
						ui.Dynamic(func() {
							switch {
							case loading.Get() && !loaded.Get():
								iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonRows, Rows: 6})
							default:
								list := items.Get()
								for i := range list {
									idx := i
									it := list[i]
									a.boardItemRow(c, it, idx, len(list), moveItem, removeItem, openTextEditor, toggleItem)
								}
								if uploading.Get() {
									ui.Text(locales.Processing()).Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.PaddingTop(4),
									))
								}
								ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.PaddingTop(4))).Children(func() {
									iui.Button(locales.BoardAddCustomWidget(), iui.ButtonOptions{
										Size:    iui.SizeSmall,
										OnClick: func() { addOpen.Set(true) },
									})
								})
							}
						})
					})
				})
				sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
			})
		})
	})

	// Add custom widget chooser.
	iui.Dialog(addOpen, iui.DialogOptions{
		Title:      locales.BoardAddCustomWidget(),
		CloseLabel: locales.Close(),
		MaxWidth:   420,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(10, 10, 14, 12), s.Gap(6))).Children(func() {
			a.boardAddOption(iui.GlyphIcon(icons.MaterialDescription), locales.BoardTextWidgetTitle(), locales.BoardTextWidgetDescription(), func() {
				addOpen.Set(false)
				openTextEditor(-1)
			})
			a.boardAddOption(iui.GlyphIcon(icons.MaterialImage), locales.BoardImageWidgetTitle(), locales.BoardImageWidgetDescription(), func() {
				addOpen.Set(false)
				addImage()
			})
		})
	})

	// Text widget editor.
	ui.Dynamic(func() {
		title := locales.BoardTextWidgetTitle()
		iui.Dialog(textOpen, iui.DialogOptions{
			Title:      title,
			CloseLabel: locales.Close(),
			MaxWidth:   460,
		}, func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(12, 14, 16, 16), s.Gap(12))).Children(func() {
				fe := iui.TextArea(textContent, iui.FieldOptions{
					Label: locales.BoardTextContent(), Size: iui.FieldMedium,
				})
				fe.Style(s.Of(s.Width(s.Fill)))
				if msg := textErr.Get(); msg != "" {
					ui.Text(msg).Style(s.Of(s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Error)))
				}
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Justify(s.End), s.Gap(8),
				)).Children(func() {
					iui.Button(locales.Cancel(), iui.ButtonOptions{
						Size:    iui.SizeSmall,
						OnClick: func() { textOpen.Set(false) },
					})
					iui.ButtonPrimary(locales.Save(), iui.ButtonOptions{
						Size: iui.SizeSmall,
						OnClick: func() {
							content := strings.TrimSpace(textContent.Peek())
							if content == "" {
								textErr.Set(locales.BoardTextContent())
								return
							}
							next := append([]network.AccountBoardItem(nil), items.Peek()...)
							if idx := textIndex.Peek(); idx >= 0 && idx < len(next) {
								next[idx].Payload = map[string]any{"content": content}
							} else {
								next = append(next, network.AccountBoardItem{
									Kind: 0, WidgetKey: "text", IsEnabled: true,
									Payload: map[string]any{"content": content},
								})
							}
							items.Set(next)
							textOpen.Set(false)
						},
					})
				})
			})
		})
	})
}

func (a *App) boardAddOption(icon iui.Icon, title, subtitle string, onClick func()) {
	btn := ui.ButtonBase().Label(title).Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(12),
		s.Padding(10, 12), s.Radius(iui.RadiusControl), s.Background(iui.CardBg),
		s.Hover(s.Background(iui.CardBgHover)), cardMotion,
	))
	btn.OnClick(onClick)
	btn.Children(func() {
		icon.Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.Primary)))
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			ui.Text(title).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent),
			))
			ui.Text(subtitle).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
			))
		})
	})
}

func (a *App) boardItemRow(
	c *ui.Context,
	it network.AccountBoardItem,
	index, total int,
	move func(index, delta int),
	remove func(index int),
	editText func(index int),
	toggle func(index int),
) {
	icon := iui.GlyphIcon(icons.MaterialDescription)
	title := it.WidgetKey
	subtitle := ""
	enabled := it.IsEnabled
	custom := boardIsCustom(it)
	switch {
	case boardIsCustom(it) && it.WidgetKey == "text":
		icon = iui.GlyphIcon(icons.MaterialDescription)
		title = locales.BoardTextWidgetTitle()
		if content, ok := it.Payload["content"].(string); ok {
			subtitle = content
		}
	case boardIsCustom(it) && it.WidgetKey == "image":
		icon = iui.GlyphIcon(icons.MaterialImage)
		title = locales.BoardImageWidgetTitle()
		if id, ok := it.Payload["file_id"].(string); ok && id != "" {
			subtitle = id
		} else {
			subtitle = locales.BoardImageWidgetDescription()
		}
	case boardIsCustom(it):
		icon = iui.GlyphIcon(icons.MaterialConstruction)
		title = locales.BoardCustomAppWidget()
		subtitle = locales.BoardCustomAppWidgetDescription()
	default:
		icon, title, subtitle = boardPrebuiltInfo(it.WidgetKey)
	}

	row := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
		s.Padding(6, 10), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
	))
	row.Children(func() {
		main := ui.ButtonBase().Label(title).Style(s.Of(
			s.Direction(s.Horizontal), s.Grow(1), s.MinWidth(0), s.Align(s.Center),
			s.Gap(12), s.Padding(4, 4), s.Radius(iui.RadiusControl),
			s.Background(s.Transparent), s.Hover(s.Background(iui.CardBgHover)), cardMotion,
		))
		if custom {
			main.OnClick(func() {
				if it.WidgetKey == "text" {
					editText(index)
				}
			})
		} else {
			main.OnClick(func() { toggle(index) })
		}
		main.Children(func() {
			box := ui.Box().Style(s.Of(
				s.Width(38), s.Height(38), s.NoShrink(true), s.Radius(iui.RadiusControl),
				s.Align(s.Center), s.Justify(s.Center),
			))
			if enabled || custom {
				box.Style(s.Of(s.Background(iui.Primary.Alpha(0.16))))
			} else {
				box.Style(s.Of(s.Background(iui.Base300)))
			}
			box.Children(func() {
				ink := iui.Dim
				if enabled || custom {
					ink = iui.Primary
				}
				icon.Element(19).Style(s.Of(s.Width(19), s.Height(19), s.TextColor(ink)))
			})
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
				ui.Text(title).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
					s.TextColor(iui.BaseContent), s.SingleLine(true),
				))
				if subtitle != "" {
					ui.Text(subtitle).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim), s.SingleLine(true),
					))
				}
			})
		})
		// Reorder up/down.
		up := ui.ButtonBase().Label(locales.BoardUp()).Tooltip(locales.BoardUp()).Style(s.Of(
			s.Width(32), s.Height(32), s.NoShrink(true), s.Radius(16), s.Align(s.Center),
			s.Justify(s.Center), s.Hover(s.Background(iui.CardBgHover)), cardMotion,
		))
		up.OnClick(func() { move(index, -1) })
		up.Children(func() {
			iui.GlyphIcon(icons.MaterialKeyboardArrowUp).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Dim)))
		})
		down := ui.ButtonBase().Label(locales.BoardDown()).Tooltip(locales.BoardDown()).Style(s.Of(
			s.Width(32), s.Height(32), s.NoShrink(true), s.Radius(16), s.Align(s.Center),
			s.Justify(s.Center), s.Hover(s.Background(iui.CardBgHover)), cardMotion,
		))
		down.OnClick(func() { move(index, 1) })
		down.Children(func() {
			iui.GlyphIcon(icons.MaterialExpandMore).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Dim)))
		})
		if custom {
			del := ui.ButtonBase().Label(locales.Delete()).Tooltip(locales.Delete()).Style(s.Of(
				s.Width(32), s.Height(32), s.NoShrink(true), s.Radius(16), s.Align(s.Center),
				s.Justify(s.Center), s.Hover(s.Background(iui.CardBgHover)), cardMotion,
			))
			del.OnClick(func() { remove(index) })
			del.Children(func() {
				iui.GlyphIcon(icons.MaterialDelete).Element(17).Style(s.Of(s.Width(17), s.Height(17), s.TextColor(iui.Error)))
			})
		}
	})
	_ = c
	_ = total
}
