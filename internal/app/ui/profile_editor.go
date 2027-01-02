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
)

// ProfileSource optionally updates the signed-in account's basic info and
// profile fields.
type ProfileSource interface {
	UpdateCurrentAccountBasicInfo(ctx context.Context, req network.UpdateAccountBasicInfoRequest) error
	UpdateCurrentAccountProfile(ctx context.Context, req network.UpdateProfileRequest) error
}

func (a *App) refreshCurrentAccount(c *ui.Context) {
	src, ok := a.session.Source.(CurrentAccountSource)
	if !ok {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		acc, err := src.GetCurrentAccount(ctx)
		if err != nil {
			return
		}
		c.Post(func() {
			cp := acc
			a.session.Me.Set(&cp)
		})
	}()
}

// accountProfileEditorPage renders Solian's AccountUpdateProfileScreen:
// profile images, basic info, and profile details.
func (a *App) accountProfileEditorPage(wide func() bool) {
	c := ui.Current()
	me := a.session.Me.Peek()
	if me == nil {
		iui.EmptyState(iui.EmptyStateOptions{
			Icon:  iui.GlyphIcon(icons.MaterialPerson),
			Title: locales.SignIn(),
		})
		return
	}
	prof := network.CurrentAccountProfile{}
	if me.Profile != nil {
		prof = *me.Profile
	}
	src, hasSource := a.session.Source.(ProfileSource)
	authed := strings.TrimSpace(a.session.Token) != "" || (a.session.Source != nil && isStubSource(a.session.Source))
	canSave := hasSource && authed

	nick := ui.NewSignal(me.Nick)
	language := ui.NewSignal(defaultString(me.Language, "en-us"))
	region := ui.NewSignal(defaultString(me.Region, "US"))
	firstName := ui.NewSignal(prof.FirstName)
	middleName := ui.NewSignal(prof.MiddleName)
	lastName := ui.NewSignal(prof.LastName)
	bio := ui.NewSignal(prof.Bio)
	gender := ui.NewSignal(prof.Gender)
	pronouns := ui.NewSignal(prof.Pronouns)
	location := ui.NewSignal(prof.Location)
	timeZone := ui.NewSignal(prof.TimeZone)
	birthday := ui.NewSignal("")
	if prof.Birthday != nil {
		birthday.Set(prof.Birthday.Local().Format("2006-01-02"))
	}
	colorType := ui.NewSignal("plain")
	colorValue := ui.NewSignal("")
	colorColors := ui.NewSignal("")
	colorDirection := ui.NewSignal("")
	if prof.UsernameColor != nil {
		if prof.UsernameColor.Type != "" {
			colorType.Set(prof.UsernameColor.Type)
		}
		colorValue.Set(prof.UsernameColor.Value)
		colorColors.Set(strings.Join(prof.UsernameColor.Colors, ", "))
		colorDirection.Set(prof.UsernameColor.Direction)
	}
	links := ui.NewSignalFunc[[]network.ProfileLink](append([]network.ProfileLink(nil), prof.Links...), nil)
	savingBasic := ui.NewSignal(false)
	basicErr := ui.NewSignal("")
	savingProfile := ui.NewSignal(false)
	profileErr := ui.NewSignal("")
	uploading := ui.NewSignal("")

	linkOpen := ui.NewSignal(false)
	linkIndex := ui.NewSignal(-1)
	linkName := ui.NewSignal("")
	linkURL := ui.NewSignal("")
	linkErr := ui.NewSignal("")

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	saveBasic := func() {
		if !canSave || savingBasic.Peek() {
			return
		}
		savingBasic.Set(true)
		basicErr.Set("")
		req := network.UpdateAccountBasicInfoRequest{
			Nick: strings.TrimSpace(nick.Peek()), Language: language.Peek(), Region: region.Peek(),
		}
		go func() {
			err := src.UpdateCurrentAccountBasicInfo(ctx, req)
			c.Post(func() {
				savingBasic.Set(false)
				if err != nil {
					basicErr.Set(err.Error())
					return
				}
				showSnackbar(c, locales.Saved())
				a.refreshCurrentAccount(c)
			})
		}()
	}

	saveProfile := func() {
		if !canSave || savingProfile.Peek() {
			return
		}
		var bday *time.Time
		if raw := strings.TrimSpace(birthday.Peek()); raw != "" {
			if t, err := time.Parse("2006-01-02", raw); err == nil {
				bday = &t
			} else if t, err := time.Parse(time.RFC3339, raw); err == nil {
				bday = &t
			} else {
				profileErr.Set(locales.InvalidDateFormat())
				return
			}
		}
		for _, l := range links.Peek() {
			if !strings.HasPrefix(l.URL, "http://") && !strings.HasPrefix(l.URL, "https://") {
				profileErr.Set(locales.ProfileLinksMustBeHTTP())
				return
			}
		}
		uc := &network.UsernameColor{Type: colorType.Peek()}
		if uc.Type == "gradient" {
			uc.Direction = strings.TrimSpace(colorDirection.Peek())
			for _, col := range strings.Split(colorColors.Peek(), ",") {
				if col = strings.TrimSpace(col); col != "" {
					uc.Colors = append(uc.Colors, col)
				}
			}
		} else if v := strings.TrimSpace(colorValue.Peek()); v != "" {
			uc.Value = v
		}
		req := network.UpdateProfileRequest{
			Bio: strings.TrimSpace(bio.Peek()), FirstName: strings.TrimSpace(firstName.Peek()),
			MiddleName: strings.TrimSpace(middleName.Peek()), LastName: strings.TrimSpace(lastName.Peek()),
			Gender: strings.TrimSpace(gender.Peek()), Pronouns: strings.TrimSpace(pronouns.Peek()),
			Location: strings.TrimSpace(location.Peek()), TimeZone: strings.TrimSpace(timeZone.Peek()),
			Birthday: bday, UsernameColor: uc,
			Links: append([]network.ProfileLink(nil), links.Peek()...),
		}
		savingProfile.Set(true)
		profileErr.Set("")
		go func() {
			err := src.UpdateCurrentAccountProfile(ctx, req)
			c.Post(func() {
				savingProfile.Set(false)
				if err != nil {
					profileErr.Set(err.Error())
					return
				}
				showSnackbar(c, locales.Saved())
				a.refreshCurrentAccount(c)
			})
		}()
	}

	uploadAsset := func(position string) {
		if !canSave || uploading.Peek() != "" {
			return
		}
		pick := a.shell.pickFiles
		if pick == nil {
			pick = defaultPickFiles
		}
		usage := "profile_picture"
		label := locales.ChangeProfilePicture()
		if position == "background" {
			usage = "profile_background"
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
				entry := a.uploads.start(c, "profile-"+position+"-"+formatSeq(attachmentSeq.Add(1)), att.uploadFile(usage))
				go func() {
					file, err := entry.wait()
					c.Post(func() {
						uploading.Set("")
						if err != nil {
							showSnackbar(c, err.Error())
							return
						}
						req := network.UpdateProfileRequest{}
						if position == "background" {
							req.BackgroundID = file.ID
						} else {
							req.PictureID = file.ID
						}
						go func() {
							err := src.UpdateCurrentAccountProfile(ctx, req)
							c.Post(func() {
								if err != nil {
									showSnackbar(c, err.Error())
									return
								}
								showSnackbar(c, locales.Saved())
								a.refreshCurrentAccount(c)
							})
						}()
					})
				}()
			})
		}()
	}

	openLinkDialog := func(index int) {
		linkIndex.Set(index)
		linkErr.Set("")
		if index >= 0 && index < len(links.Peek()) {
			l := links.Peek()[index]
			linkName.Set(l.Name)
			linkURL.Set(l.URL)
		} else {
			linkName.Set("")
			linkURL.Set("")
		}
		linkOpen.Set(true)
	}

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill),
	))
	page.Children(func() {
		a.subPageHeader(locales.UpdateYourProfile(), iui.GlyphIcon(icons.MaterialAccountCircle), nil)
		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			col := ui.Column().Style(s.Of(s.Width(s.Fill), s.MaxWidth(680), s.Height(s.Fill), s.MinHeight(0), s.PaddingX(12)))
			col.Children(func() {
				sv := iui.ScrollView(iui.ScrollOptions{Extent: 24, Color: iui.Base100}, func() {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(4, 0, 32, 24), s.Gap(16))).Children(func() {
						// Images card.
						imgCard := ui.Column().Style(s.Of(
							s.Width(s.Fill), s.Gap(12), s.Padding(14, 16), s.Radius(iui.RadiusCard),
							s.Background(iui.CardBg),
						))
						imgCard.Children(func() {
							ui.Text(locales.AccountProfileImages()).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
							))
							ui.Row().Style(s.Of(
								s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(14),
							)).Children(func() {
								av := ui.Box().Style(s.Of(s.Width(64), s.Height(64), s.NoShrink(true)))
								av.Children(func() {
									remoteAvatar(me.DisplayName(), network.CurrentAccountPictureURL(a.session.Server, me), iui.AvatarOptions{Size: iui.AvatarLg, Blurhash: network.CurrentAccountPictureBlurHash(me)})
								})
								ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(8))).Children(func() {
									ui.Row().Style(s.Of(
										s.Direction(s.Horizontal), s.Wrap(true), s.Gap(8),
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
									if msg := uploading.Get(); msg != "" {
										ui.Text(locales.UploadingFile(msg)).Style(s.Of(
											s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
										))
									}
								})
							})
						})

						// Basic info.
						basicCard := ui.Column().Style(s.Of(
							s.Width(s.Fill), s.Gap(12), s.Padding(14, 16), s.Radius(iui.RadiusCard),
							s.Background(iui.CardBg),
						))
						basicCard.Children(func() {
							ui.Text(locales.AccountBasicInfo()).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
							))
							userName := ui.NewSignal(me.Name)
							nameField := iui.TextField(userName, iui.FieldOptions{
								Label: locales.Username(), Disabled: true, Size: iui.FieldMedium,
							})
							nameField.Style(s.Of(s.Width(s.Fill)))
							nickField := iui.TextField(nick, iui.FieldOptions{
								Label: locales.Nickname(), Size: iui.FieldMedium,
							})
							nickField.Style(s.Of(s.Width(s.Fill)))
							a.profileChoiceRow(locales.Language(), language, []string{"en-us", "zh-hans"}, locales.AccountLanguageHint())
							a.profileChoiceRow(locales.Region(), region, []string{"US", "JP", "CN"}, locales.AccountRegionHint())
							if msg := basicErr.Get(); msg != "" {
								ui.Text(msg).Style(s.Of(s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Error)))
							}
							ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.End))).Children(func() {
								label := locales.SaveChanges()
								if savingBasic.Get() {
									label = locales.Processing()
								}
								iui.ButtonPrimary(label, iui.ButtonOptions{
									Size:     iui.SizeSmall,
									Disabled: savingBasic.Get() || !canSave,
									OnClick:  saveBasic,
								})
							})
						})

						// Profile details.
						detCard := ui.Column().Style(s.Of(
							s.Width(s.Fill), s.Gap(12), s.Padding(14, 16), s.Radius(iui.RadiusCard),
							s.Background(iui.CardBg),
						))
						detCard.Children(func() {
							ui.Text(locales.AccountProfile()).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
							))
							a.profileFieldRow(func() {
								fe := iui.TextField(firstName, iui.FieldOptions{Label: locales.FirstName(), Size: iui.FieldMedium})
								fe.Style(s.Of(s.Width(s.Fill)))
							}, func() {
								fe := iui.TextField(middleName, iui.FieldOptions{Label: locales.MiddleName(), Size: iui.FieldMedium})
								fe.Style(s.Of(s.Width(s.Fill)))
							}, func() {
								fe := iui.TextField(lastName, iui.FieldOptions{Label: locales.LastName(), Size: iui.FieldMedium})
								fe.Style(s.Of(s.Width(s.Fill)))
							})
							bioField := iui.TextArea(bio, iui.FieldOptions{
								Label: locales.Bio(), Placeholder: locales.BioPlaceholder(), Size: iui.FieldMedium,
							})
							bioField.Style(s.Of(s.Width(s.Fill)))
							a.profileFieldRow(func() {
								fe := iui.TextField(gender, iui.FieldOptions{Label: locales.Gender(), Size: iui.FieldMedium})
								fe.Style(s.Of(s.Width(s.Fill)))
							}, func() {
								fe := iui.TextField(pronouns, iui.FieldOptions{Label: locales.Pronouns(), Size: iui.FieldMedium})
								fe.Style(s.Of(s.Width(s.Fill)))
							})
							a.profileFieldRow(func() {
								fe := iui.TextField(location, iui.FieldOptions{Label: locales.Location(), Size: iui.FieldMedium})
								fe.Style(s.Of(s.Width(s.Fill)))
							}, func() {
								fe := iui.TextField(timeZone, iui.FieldOptions{Label: locales.TimeZone(), Size: iui.FieldMedium})
								fe.Style(s.Of(s.Width(s.Fill)))
							})
							bdayField := iui.TextField(birthday, iui.FieldOptions{
								Label: locales.Birthday(), Placeholder: "YYYY-MM-DD", Size: iui.FieldMedium,
							})
							bdayField.Style(s.Of(s.Width(s.Fill)))

							ui.Text(locales.ColorType()).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(iui.Dim),
							))
							ui.Row().Style(s.Of(
								s.Direction(s.Horizontal), s.Wrap(true), s.Gap(8),
							)).Children(func() {
								for _, typ := range []string{"plain", "gradient"} {
									key := typ
									label := locales.ColorTypePlain()
									if key == "gradient" {
										label = locales.ColorTypeGradient()
									}
									btn := ui.ButtonBase().Label(label).Style(s.Of(
										s.Direction(s.Horizontal), s.Align(s.Center), s.Padding(5, 11),
										s.Radius(iui.RadiusCapsule), s.Hover(s.Background(iui.CardBgHover)), navMotion,
									))
									btn.OnClick(func() { colorType.Set(key) })
									btn.Children(func() {
										ui.Dynamic(func() {
											active := colorType.Get() == key
											if active {
												btn.Style(s.Of(s.Background(iui.Primary.Alpha(0.16))))
											} else {
												btn.Style(s.Of(s.Background(iui.Base200)))
											}
											ui.Text(label).Style(s.Of(
												s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold),
												s.TextColor(inkFor(active)),
											))
										})
									})
								}
							})
							ui.Dynamic(func() {
								if colorType.Get() == "gradient" {
									a.profileFieldRow(func() {
										fe := iui.TextField(colorColors, iui.FieldOptions{
											Label: locales.ColorValue(), Placeholder: "#ff0000, #00ff00", Size: iui.FieldMedium,
										})
										fe.Style(s.Of(s.Width(s.Fill)))
									}, func() {
										fe := iui.TextField(colorDirection, iui.FieldOptions{
											Label: locales.GradientDirection(), Placeholder: "to right", Size: iui.FieldMedium,
										})
										fe.Style(s.Of(s.Width(s.Fill)))
									})
									return
								}
								fe := iui.TextField(colorValue, iui.FieldOptions{
									Label: locales.ColorValue(), Placeholder: "#ffffff", Size: iui.FieldMedium,
								})
								fe.Style(s.Of(s.Width(s.Fill)))
							})

							// Links editor.
							ui.Text(locales.Links()).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(iui.Dim),
							))
							ui.Dynamic(func() {
								for i, l := range links.Get() {
									idx := i
									row := ui.Row().Style(s.Of(
										s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
										s.Padding(8, 10), s.Radius(iui.RadiusControl), s.Background(iui.Base200),
									))
									row.Children(func() {
										edit := ui.ButtonBase().Label(l.Name).Style(s.Of(
											s.Direction(s.Horizontal), s.Grow(1), s.MinWidth(0), s.Align(s.Center),
											s.Gap(8), s.Padding(4, 4), s.Background(s.Transparent),
										))
										edit.OnClick(func() { openLinkDialog(idx) })
										edit.Children(func() {
											ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(1))).Children(func() {
												ui.Text(l.Name).Style(s.Of(
													s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
													s.TextColor(iui.BaseContent), s.SingleLine(true),
												))
												ui.Text(l.URL).Style(s.Of(
													s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim), s.SingleLine(true),
												))
											})
										})
										del := ui.ButtonBase().Label(locales.Delete()).Style(s.Of(
											s.Width(32), s.Height(32), s.Radius(16), s.Align(s.Center),
											s.Justify(s.Center), s.Hover(s.Background(iui.CardBgHover)), cardMotion,
										))
										del.OnClick(func() {
											next := append([]network.ProfileLink(nil), links.Peek()...)
											if idx >= 0 && idx < len(next) {
												next = append(next[:idx], next[idx+1:]...)
												links.Set(next)
											}
										})
										del.Children(func() {
											iui.GlyphIcon(icons.MaterialDelete).Element(17).Style(s.Of(s.Width(17), s.Height(17), s.TextColor(iui.Error)))
										})
									})
								}
							})
							ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.Start))).Children(func() {
								iui.Button(locales.AddLink(), iui.ButtonOptions{
									Size:    iui.SizeSmall,
									OnClick: func() { openLinkDialog(-1) },
								})
							})

							if msg := profileErr.Get(); msg != "" {
								ui.Text(msg).Style(s.Of(s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Error)))
							}
							ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.End))).Children(func() {
								label := locales.SaveChanges()
								if savingProfile.Get() {
									label = locales.Processing()
								}
								iui.ButtonPrimary(label, iui.ButtonOptions{
									Size:     iui.SizeSmall,
									Disabled: savingProfile.Get() || !canSave,
									OnClick:  saveProfile,
								})
							})
						})
					})
				})
				sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
			})
		})
	})

	// Link editor dialog.
	ui.Dynamic(func() {
		title := locales.AddLink()
		if linkIndex.Get() >= 0 {
			title = locales.EditLink()
		}
		iui.Dialog(linkOpen, iui.DialogOptions{
			Title:      title,
			CloseLabel: locales.Close(),
			MaxWidth:   420,
		}, func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(12, 14, 16, 16), s.Gap(12))).Children(func() {
				nameFe := iui.TextField(linkName, iui.FieldOptions{Label: locales.LinkKey(), Size: iui.FieldMedium})
				nameFe.Style(s.Of(s.Width(s.Fill)))
				urlFe := iui.TextField(linkURL, iui.FieldOptions{
					Label: locales.LinkValue(), Placeholder: "https://", Size: iui.FieldMedium,
				})
				urlFe.Style(s.Of(s.Width(s.Fill)))
				if msg := linkErr.Get(); msg != "" {
					ui.Text(msg).Style(s.Of(s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Error)))
				}
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Justify(s.End), s.Gap(8),
				)).Children(func() {
					iui.Button(locales.Cancel(), iui.ButtonOptions{
						Size:    iui.SizeSmall,
						OnClick: func() { linkOpen.Set(false) },
					})
					iui.ButtonPrimary(locales.Save(), iui.ButtonOptions{
						Size: iui.SizeSmall,
						OnClick: func() {
							n := strings.TrimSpace(linkName.Peek())
							u := strings.TrimSpace(linkURL.Peek())
							if n == "" {
								linkErr.Set(locales.LinkKeyRequired())
								return
							}
							if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
								linkErr.Set(locales.ProfileLinksMustBeHTTP())
								return
							}
							next := append([]network.ProfileLink(nil), links.Peek()...)
							if idx := linkIndex.Peek(); idx >= 0 && idx < len(next) {
								next[idx] = network.ProfileLink{Name: n, URL: u}
							} else {
								next = append(next, network.ProfileLink{Name: n, URL: u})
							}
							links.Set(next)
							linkOpen.Set(false)
						},
					})
				})
			})
		})
	})
	_ = linkIndex
}

func defaultString(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

// profileChoiceRow renders a labelled row of selection chips.
func (a *App) profileChoiceRow(label string, value *ui.Signal[string], choices []string, hint string) {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6))).Children(func() {
		ui.Text(label).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(iui.Dim),
		))
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(8))).Children(func() {
			for _, choice := range choices {
				ch := choice
				btn := ui.ButtonBase().Label(ch).Style(s.Of(
					s.Direction(s.Horizontal), s.Align(s.Center), s.Padding(5, 11),
					s.Radius(iui.RadiusCapsule), s.Hover(s.Background(iui.CardBgHover)), navMotion,
				))
				btn.OnClick(func() { value.Set(ch) })
				btn.Children(func() {
					ui.Dynamic(func() {
						active := value.Get() == ch
						if active {
							btn.Style(s.Of(s.Background(iui.Primary.Alpha(0.16))))
						} else {
							btn.Style(s.Of(s.Background(iui.Base200)))
						}
						ui.Text(ch).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold),
							s.TextColor(inkFor(active)),
						))
					})
				})
			}
		})
		if hint != "" {
			ui.Text(hint).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim),
			))
		}
	})
}

func (a *App) profileFieldRow(fields ...func()) {
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(10),
	)).Children(func() {
		for _, field := range fields {
			ui.Box().Style(s.Of(s.Grow(1), s.MinWidth(0))).Children(field)
		}
	})
}
