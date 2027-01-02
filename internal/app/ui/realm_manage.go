package ui

import (
	"context"
	"strconv"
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

// RealmManageSource supplies the realm management surfaces: settings,
// members, labels, boosts and realm chat. *network.Client implements it.
type RealmManageSource interface {
	GetRealm(ctx context.Context, slug string) (network.Realm, error)
	UpdateRealm(ctx context.Context, slug string, req network.RealmUpdateRequest) (network.Realm, error)
	DeleteRealm(ctx context.Context, slug string) error
	QueryRealmMembers(ctx context.Context, slug string, q network.RealmMemberQuery) (network.RealmMemberPage, error)
	UpdateRealmMemberRole(ctx context.Context, slug, accountID string, role int) (network.RealmMember, error)
	RemoveRealmMember(ctx context.Context, slug, accountID string) error
	UpdateRealmMemberLabel(ctx context.Context, slug, accountID string, labelID *string) (network.RealmMemberDetail, error)
	ListRealmLabels(ctx context.Context, slug string) ([]network.RealmLabel, error)
	CreateRealmLabel(ctx context.Context, slug string, req network.RealmLabelRequest) (network.RealmLabel, error)
	UpdateRealmLabel(ctx context.Context, slug, labelID string, req network.RealmLabelRequest) (network.RealmLabel, error)
	DeleteRealmLabel(ctx context.Context, slug, labelID string) error
	GetRealmBoostStatus(ctx context.Context, slug string) (network.RealmBoostStatus, error)
	BoostRealm(ctx context.Context, slug string, shares int, currency string) (network.RealmBoostOrder, error)
	ListRealmBoostLeaderboard(ctx context.Context, slug string, take int) ([]network.RealmBoostLeader, error)
	ListRealmChatRooms(ctx context.Context, slug string) ([]network.ChatRoom, error)
}

// *network.Client implements every management operation the page makes.
var _ RealmManageSource = (*network.Client)(nil)

// openRealmManage opens the realm management screen for slug. The shared
// route wiring provides routeRealmManage (key "realm-manage:"+slug) and renders
// realmManagePage(r.slug, wide).
func (a *App) openRealmManage(slug string) {
	slug = strings.TrimSpace(slug)
	if slug == "" {
		return
	}
	a.pushRoute(realmManagePath(slug))
}

// realmManageRoleLabel is the role tier badge text for a realm member.
func realmManageRoleLabel(role int) string {
	switch {
	case role >= 100:
		return locales.RealmRoleOwner()
	case role >= 50:
		return locales.RealmRoleAdmin()
	default:
		return locales.RealmRoleMember()
	}
}

// realmManageHexColor parses a label's stored hex color, if it is valid.
func realmManageHexColor(raw string) (s.Color, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return s.Color{}, false
	}
	col, err := s.ParseHex(raw)
	if err != nil {
		return s.Color{}, false
	}
	return col, true
}

// realmManageFilterChip is one selectable filter pill in the manage tabs.
func (a *App) realmManageFilterChip(label string, active bool, onClick func()) {
	btn := ui.ButtonBase().Label(label).Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Padding(5, 11),
		s.Radius(iui.RadiusCapsule), s.Hover(s.Background(iui.CardBgHover)), navMotion,
	))
	btn.OnClick(onClick)
	btn.Children(func() {
		ui.Dynamic(func() {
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

// realmManagePage matches Solian's RealmManageScreen: a settings form, the
// member browser with role/label/removal actions, and the label editor for the
// realm identified by slug.
func (a *App) realmManagePage(slug string, wide func() bool) {
	c := ui.Current()
	slug = strings.TrimSpace(slug)
	src, hasSrc := a.session.Source.(RealmManageSource)
	canWrite := hasSrc && (strings.TrimSpace(a.session.Token) != "" || (a.session.Source != nil && isStubSource(a.session.Source)))

	realmSig := ui.NewSignal(network.Realm{Slug: slug})
	currentSlug := ui.NewSignal(slug)
	loading := ui.NewSignal(hasSrc)
	loadErr := ui.NewSignal("")

	activeTab := ui.NewSignal("settings")

	name := ui.NewSignal("")
	slugVal := ui.NewSignal(slug)
	desc := ui.NewSignal("")
	isPublic := ui.NewSignal(true)
	isCommunity := ui.NewSignal(false)
	savingSettings := ui.NewSignal(false)
	settingsErr := ui.NewSignal("")
	uploading := ui.NewSignal("")
	deleting := ui.NewSignal(false)
	deleteOpen := ui.NewSignal(false)

	searchInput := ui.NewSignal("")
	membersQuery := ui.NewSignal("")
	memberLabelFilter := ui.NewSignal("")
	members := ui.NewSignalFunc[[]network.RealmMemberDetail](nil, nil)
	membersTotal := ui.NewSignal(0)
	membersLoading := ui.NewSignal(true)
	membersMoreLoading := ui.NewSignal(false)
	membersErr := ui.NewSignal("")
	const membersTake = 50

	labels := ui.NewSignalFunc[[]network.RealmLabel](nil, nil)
	labelsLoading := ui.NewSignal(true)
	labelsErr := ui.NewSignal("")
	boost := ui.NewSignalFunc[*network.RealmBoostStatus](nil, nil)

	roleOpen := ui.NewSignal(false)
	roleAccountID := ui.NewSignal("")
	roleName := ui.NewSignal("")
	roleValue := ui.NewSignal("0")
	roleErr := ui.NewSignal("")
	roleSaving := ui.NewSignal(false)

	assignOpen := ui.NewSignal(false)
	assignAccountID := ui.NewSignal("")
	assignName := ui.NewSignal("")
	assignSaving := ui.NewSignal(false)

	removeOpen := ui.NewSignal(false)
	removeAccountID := ui.NewSignal("")

	labelOpen := ui.NewSignal(false)
	labelEditingID := ui.NewSignal("")
	labelName := ui.NewSignal("")
	labelDesc := ui.NewSignal("")
	labelColor := ui.NewSignal("")
	labelIcon := ui.NewSignal("")
	labelErr := ui.NewSignal("")
	labelSaving := ui.NewSignal(false)

	labelDeleteOpen := ui.NewSignal(false)
	labelDeleteID := ui.NewSignal("")
	labelDeleteName := ui.NewSignal("")

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	slugNow := func() string {
		if s := strings.TrimSpace(currentSlug.Peek()); s != "" {
			return s
		}
		return slug
	}

	boostLevel := func() int {
		if st := boost.Get(); st != nil {
			return st.BoostLevel
		}
		return realmSig.Get().BoostLevel
	}
	labelCap := func() int {
		if st := boost.Get(); st != nil {
			return st.LabelCap
		}
		return 0
	}
	// initial fetches: start goroutines only, never write signals while the
	// view is being built.
	fetchRealm := func() {
		if !hasSrc {
			return
		}
		go func() {
			r, err := src.GetRealm(ctx, slug)
			c.Post(func() {
				loading.Set(false)
				if err != nil {
					loadErr.Set(err.Error())
					return
				}
				if r.Slug == "" {
					r.Slug = slug
				}
				realmSig.Set(r)
				currentSlug.Set(r.Slug)
				name.Set(r.Name)
				slugVal.Set(r.Slug)
				desc.Set(r.Description)
				isPublic.Set(r.IsPublic)
				isCommunity.Set(r.IsCommunity)
			})
		}()
	}
	fetchMembers := func(offset int) {
		if offset > 0 {
			if membersMoreLoading.Peek() {
				return
			}
			membersMoreLoading.Set(true)
		}
		cur := slugNow()
		q := network.RealmMemberQuery{
			Offset: offset, Take: membersTake,
			AccountName: membersQuery.Peek(), LabelID: memberLabelFilter.Peek(),
		}
		go func() {
			page, err := src.QueryRealmMembers(ctx, cur, q)
			c.Post(func() {
				membersLoading.Set(false)
				if offset > 0 {
					membersMoreLoading.Set(false)
				}
				if err != nil {
					membersErr.Set(err.Error())
					return
				}
				if offset <= 0 {
					members.Set(page.Members)
				} else {
					merged := append([]network.RealmMemberDetail(nil), members.Peek()...)
					members.Set(append(merged, page.Members...))
				}
				membersTotal.Set(page.Total)
			})
		}()
	}
	fetchLabels := func() {
		cur := slugNow()
		go func() {
			lbs, err := src.ListRealmLabels(ctx, cur)
			c.Post(func() {
				labelsLoading.Set(false)
				if err != nil {
					labelsErr.Set(err.Error())
					return
				}
				labels.Set(lbs)
			})
		}()
	}
	fetchBoost := func() {
		cur := slugNow()
		go func() {
			st, err := src.GetRealmBoostStatus(ctx, cur)
			if err != nil {
				return
			}
			c.Post(func() {
				boost.Set(&st)
			})
		}()
	}

	reloadRealm := func() {
		loading.Set(true)
		loadErr.Set("")
		fetchRealm()
	}
	reloadMembers := func() {
		membersLoading.Set(true)
		membersErr.Set("")
		membersTotal.Set(0)
		fetchMembers(0)
	}
	reloadLabels := func() {
		labelsLoading.Set(true)
		labelsErr.Set("")
		fetchLabels()
	}

	saveSettings := func() {
		if !canWrite || savingSettings.Peek() {
			return
		}
		nameV := strings.TrimSpace(name.Peek())
		slugV := strings.TrimSpace(slugVal.Peek())
		if nameV == "" {
			settingsErr.Set(locales.NameRequired())
			return
		}
		if slugV == "" {
			settingsErr.Set(locales.SlugRequired())
			return
		}
		descV := strings.TrimSpace(desc.Peek())
		pub, comm := isPublic.Peek(), isCommunity.Peek()
		req := network.RealmUpdateRequest{
			Slug: &slugV, Name: &nameV, Description: &descV,
			IsPublic: &pub, IsCommunity: &comm,
		}
		cur := slugNow()
		savingSettings.Set(true)
		settingsErr.Set("")
		go func() {
			r, err := src.UpdateRealm(ctx, cur, req)
			c.Post(func() {
				savingSettings.Set(false)
				if err != nil {
					settingsErr.Set(err.Error())
					return
				}
				if r.Slug == "" {
					r.Slug = slugV
				}
				realmSig.Set(r)
				currentSlug.Set(r.Slug)
				name.Set(r.Name)
				slugVal.Set(r.Slug)
				desc.Set(r.Description)
				isPublic.Set(r.IsPublic)
				isCommunity.Set(r.IsCommunity)
				showSnackbar(c, locales.Saved())
			})
		}()
	}

	deleteRealm := func() {
		if !canWrite || deleting.Peek() {
			return
		}
		cur := slugNow()
		deleting.Set(true)
		go func() {
			err := src.DeleteRealm(ctx, cur)
			c.Post(func() {
				deleting.Set(false)
				deleteOpen.Set(false)
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				a.replaceRoute(pathRealms)
			})
		}()
	}

	uploadArtwork := func(position string) {
		if !canWrite || uploading.Peek() != "" {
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
			items := pendingFromPaths(paths)
			if len(items) == 0 {
				return
			}
			c.Post(func() {
				uploading.Set(locales.UploadingFile(items[0].Name))
				it := items[0]
				att := &composerAttachment{Name: it.Name, MimeType: it.MimeType, Size: it.Size, Path: it.Path, Data: it.Data}
				entry := a.uploads.start(c, "realm-"+position+"-"+formatSeq(attachmentSeq.Add(1)), att.uploadFile(""))
				if entry == nil {
					uploading.Set("")
					return
				}
				go func() {
					file, err := entry.wait()
					c.Post(func() {
						uploading.Set("")
						if err != nil {
							showSnackbar(c, err.Error())
							return
						}
						req := network.RealmUpdateRequest{}
						fileID := file.ID
						if position == "background" {
							req.BackgroundID = &fileID
						} else {
							req.PictureID = &fileID
						}
						cur := slugNow()
						go func() {
							r, err := src.UpdateRealm(ctx, cur, req)
							c.Post(func() {
								if err != nil {
									showSnackbar(c, err.Error())
									return
								}
								realmSig.Set(r)
								showSnackbar(c, locales.Saved())
							})
						}()
					})
				}()
			})
		}()
	}

	updateMemberInList := func(accountID string, update func(*network.RealmMemberDetail)) {
		list := append([]network.RealmMemberDetail(nil), members.Peek()...)
		changed := false
		for i := range list {
			if list[i].AccountID == accountID {
				update(&list[i])
				changed = true
			}
		}
		if changed {
			members.Set(list)
		}
	}

	submitRole := func() {
		if !canWrite || roleSaving.Peek() {
			return
		}
		raw := strings.TrimSpace(roleValue.Peek())
		role, err := strconv.Atoi(raw)
		if err != nil || role < 0 || role > 100 {
			roleErr.Set(locales.MemberRoleOutOfRange())
			return
		}
		accountID := roleAccountID.Peek()
		if accountID == "" {
			return
		}
		cur := slugNow()
		roleSaving.Set(true)
		roleErr.Set("")
		go func() {
			updated, err := src.UpdateRealmMemberRole(ctx, cur, accountID, role)
			c.Post(func() {
				roleSaving.Set(false)
				if err != nil {
					roleErr.Set(err.Error())
					return
				}
				updateMemberInList(accountID, func(m *network.RealmMemberDetail) {
					m.Role = updated.Role
				})
				roleOpen.Set(false)
				showSnackbar(c, locales.Saved())
			})
		}()
	}

	assignMemberLabel := func(labelID string) {
		if !canWrite || assignSaving.Peek() {
			return
		}
		accountID := assignAccountID.Peek()
		if accountID == "" {
			return
		}
		var lid *string
		if labelID != "" {
			cp := labelID
			lid = &cp
		}
		cur := slugNow()
		assignSaving.Set(true)
		assignOpen.Set(false)
		go func() {
			updated, err := src.UpdateRealmMemberLabel(ctx, cur, accountID, lid)
			c.Post(func() {
				assignSaving.Set(false)
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				updateMemberInList(accountID, func(m *network.RealmMemberDetail) {
					if updated.LabelID != nil {
						cp := *updated.LabelID
						m.LabelID = &cp
					} else {
						m.LabelID = lid
					}
				})
				showSnackbar(c, locales.Saved())
			})
		}()
	}

	removeMember := func() {
		if !canWrite {
			return
		}
		accountID := removeAccountID.Peek()
		if accountID == "" {
			return
		}
		cur := slugNow()
		go func() {
			err := src.RemoveRealmMember(ctx, cur, accountID)
			c.Post(func() {
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				list := append([]network.RealmMemberDetail(nil), members.Peek()...)
				out := list[:0]
				for _, m := range list {
					if m.AccountID != accountID {
						out = append(out, m)
					}
				}
				members.Set(out)
				if total := membersTotal.Peek(); total > 0 {
					membersTotal.Set(total - 1)
				}
				showSnackbar(c, locales.Saved())
			})
		}()
	}

	openLabelEditor := func(lb *network.RealmLabel) {
		labelErr.Set("")
		if lb == nil {
			labelEditingID.Set("")
			labelName.Set("")
			labelDesc.Set("")
			labelColor.Set("")
			labelIcon.Set("")
		} else {
			labelEditingID.Set(lb.ID)
			labelName.Set(lb.Name)
			labelDesc.Set(lb.Description)
			labelColor.Set(lb.Color)
			labelIcon.Set(lb.Icon)
		}
		labelOpen.Set(true)
	}

	saveLabel := func() {
		if !canWrite || labelSaving.Peek() {
			return
		}
		nameV := strings.TrimSpace(labelName.Peek())
		if nameV == "" {
			labelErr.Set(locales.NameRequired())
			return
		}
		req := network.RealmLabelRequest{Name: nameV}
		if v := strings.TrimSpace(labelDesc.Peek()); v != "" {
			req.Description = &v
		}
		if v := strings.TrimSpace(labelColor.Peek()); v != "" {
			req.Color = &v
		}
		if v := strings.TrimSpace(labelIcon.Peek()); v != "" {
			req.Icon = &v
		}
		editingID := labelEditingID.Peek()
		cur := slugNow()
		labelSaving.Set(true)
		labelErr.Set("")
		go func() {
			var lb network.RealmLabel
			var err error
			if editingID == "" {
				lb, err = src.CreateRealmLabel(ctx, cur, req)
			} else {
				lb, err = src.UpdateRealmLabel(ctx, cur, editingID, req)
			}
			c.Post(func() {
				labelSaving.Set(false)
				if err != nil {
					labelErr.Set(err.Error())
					return
				}
				list := append([]network.RealmLabel(nil), labels.Peek()...)
				if editingID == "" {
					list = append(list, lb)
				} else {
					for i := range list {
						if list[i].ID == editingID {
							list[i] = lb
						}
					}
				}
				labels.Set(list)
				labelOpen.Set(false)
				showSnackbar(c, locales.Saved())
			})
		}()
	}

	deleteLabel := func() {
		if !canWrite {
			return
		}
		id := labelDeleteID.Peek()
		if id == "" {
			return
		}
		cur := slugNow()
		go func() {
			err := src.DeleteRealmLabel(ctx, cur, id)
			c.Post(func() {
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				list := append([]network.RealmLabel(nil), labels.Peek()...)
				out := list[:0]
				for _, lb := range list {
					if lb.ID != id {
						out = append(out, lb)
					}
				}
				labels.Set(out)
				// Clear the assignment shown on member rows carrying this label.
				mlist := append([]network.RealmMemberDetail(nil), members.Peek()...)
				for i := range mlist {
					if mlist[i].LabelID != nil && *mlist[i].LabelID == id {
						mlist[i].LabelID = nil
					}
				}
				members.Set(mlist)
				showSnackbar(c, locales.Saved())
			})
		}()
	}

	// Start loading once the view is built. The fetch helpers only launch
	// goroutines; every signal write happens in their c.Post callbacks.
	if hasSrc {
		fetchRealm()
		fetchMembers(0)
		fetchLabels()
		fetchBoost()
	}

	// ── tabs ────────────────────────────────────────────────────────────

	toggleRow := func(title, subtitle string, value *ui.Signal[bool]) {
		row := ui.ButtonBase().Label(title).Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
			s.Padding(8, 10), s.Radius(iui.RadiusControl),
			s.Background(iui.Base200), s.Hover(s.Background(iui.CardBgHover)), cardMotion,
		))
		row.OnClick(func() { value.Set(!value.Peek()) })
		row.Children(func() {
			ui.Dynamic(func() { a.chatDetailCheckbox(value.Get()) })
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
				ui.Text(title).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent),
				))
				ui.Text(subtitle).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim), s.LineHeight(1.35),
				))
			})
		})
	}

	settingsTab := func() {
		r := realmSig.Get()
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(12))).Children(func() {
			// Preview + artwork.
			preview := ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
				s.Overflow(s.Clip),
			))
			preview.Children(func() {
				banner := ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(140), s.Background(iui.Base300)))
				banner.Children(func() {
					if bgURL := network.RealmBackgroundURL(a.session.Server, &r); bgURL != "" {
						img := netimage.Image(bgURL, netimage.Options{Placeholder: iui.Base300, Fit: ui.Cover, MaxSide: 1200})
						img.Style(s.Of(s.Width(s.Fill), s.Height(s.Fill)))
					}
				})
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(12),
					s.Padding(12, 16),
				)).Children(func() {
					av := ui.Box().Style(s.Of(s.Width(56), s.Height(56), s.NoShrink(true)))
					av.Children(func() {
						remoteAvatar(r.DisplayName(), network.RealmPictureURL(a.session.Server, &r), iui.AvatarOptions{Size: iui.AvatarLg, Blurhash: network.RealmPictureBlurHash(&r)})
					})
					ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(8))).Children(func() {
						ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(8))).Children(func() {
							iui.Button(locales.ChangeProfilePicture(), iui.ButtonOptions{
								Size: iui.SizeSmall, Disabled: uploading.Get() != "" || !canWrite,
								OnClick: func() { uploadArtwork("picture") },
							})
							iui.Button(locales.ChangeBackgroundImage(), iui.ButtonOptions{
								Size: iui.SizeSmall, Disabled: uploading.Get() != "" || !canWrite,
								OnClick: func() { uploadArtwork("background") },
							})
						})
						ui.Dynamic(func() {
							if msg := uploading.Get(); msg != "" {
								ui.Text(msg).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
								))
							}
						})
					})
				})
			})

			// Settings form.
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Gap(12), s.Padding(14, 16), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
			)).Children(func() {
				ui.Text(locales.RealmManageSettings()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
				))
				slugField := iui.TextField(slugVal, iui.FieldOptions{
					Label: locales.Slug(), Hint: locales.SlugHint(), Size: iui.FieldMedium,
				})
				slugField.Style(s.Of(s.Width(s.Fill)))
				nameField := iui.TextField(name, iui.FieldOptions{
					Label: locales.Name(), Size: iui.FieldMedium,
				})
				nameField.Style(s.Of(s.Width(s.Fill)))
				descField := iui.TextArea(desc, iui.FieldOptions{
					Label: locales.Description(), Size: iui.FieldMedium,
				})
				descField.Style(s.Of(s.Width(s.Fill)))
				toggleRow(locales.PublicRealm(), locales.PublicRealmDescription(), isPublic)
				toggleRow(locales.CommunityRealm(), locales.CommunityRealmDescription(), isCommunity)
				ui.Dynamic(func() {
					if msg := settingsErr.Get(); msg != "" {
						ui.Text(msg).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Error),
						))
					}
				})
				ui.Dynamic(func() {
					ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.End))).Children(func() {
						label := locales.SaveChanges()
						if savingSettings.Get() {
							label = locales.Processing()
						}
						iui.ButtonPrimary(label, iui.ButtonOptions{
							Size:     iui.SizeSmall,
							Disabled: savingSettings.Get() || !canWrite,
							OnClick:  saveSettings,
						})
					})
				})
			})

			// Danger zone: delete realm.
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Gap(10), s.Padding(14, 16), s.Radius(iui.RadiusCard),
				s.Background(iui.Error.Alpha(0.08)),
			)).Children(func() {
				ui.Text(locales.DeleteRealm()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(iui.Error),
				))
				ui.Text(locales.DeleteRealmHint()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim), s.LineHeight(1.45),
				))
				ui.Dynamic(func() {
					ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.Start))).Children(func() {
						iui.ButtonDanger(locales.DeleteRealm(), iui.ButtonOptions{
							Size:     iui.SizeSmall,
							Disabled: deleting.Get() || !canWrite,
							OnClick:  func() { deleteOpen.Set(true) },
						})
					})
				})
			})
		})
	}

	memberName := func(m network.RealmMemberDetail) string {
		if nick := strings.TrimSpace(m.Nick); nick != "" {
			return nick
		}
		if m.Account != nil {
			if name := strings.TrimSpace(m.Account.DisplayName()); name != "" {
				return name
			}
		}
		return m.DisplayName()
	}

	memberRow := func(m network.RealmMemberDetail, lbs []network.RealmLabel) {
		display := memberName(m)
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Padding(10, 12), s.Radius(iui.RadiusCard),
			s.Background(iui.CardBg), s.Gap(6),
		)).Children(func() {
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
			)).Children(func() {
				av := ui.Box().Style(s.Of(s.Width(36), s.Height(36), s.NoShrink(true)))
				av.Children(func() {
					remoteAvatar(display, network.AccountPictureURL(a.session.Server, m.Account), iui.AvatarOptions{Size: iui.AvatarSm, Blurhash: network.AccountPictureBlurHash(m.Account)})
				})
				ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(3))).Children(func() {
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Align(s.Center), s.Wrap(true), s.Gap(6),
					)).Children(func() {
						if m.Account != nil {
							accountNameForAccount(m.Account, display, s.Of(
								s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
								s.TextColor(iui.BaseContent), s.SingleLine(true),
							))
						} else {
							ui.Text(display).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
								s.TextColor(iui.BaseContent), s.SingleLine(true),
							))
						}
						// Role badge.
						roleInk := iui.Dim
						roleBg := iui.PillBg
						if m.Role >= 100 {
							roleInk = iui.Primary
							roleBg = iui.Primary.Alpha(0.14)
						} else if m.Role >= 50 {
							roleInk = iui.BaseContent
							roleBg = iui.Base300
						}
						ui.Box().Style(s.Of(
							s.Padding(2, 8), s.Radius(iui.RadiusCapsule), s.Background(roleBg), s.NoShrink(true),
						)).Children(func() {
							ui.Text(realmManageRoleLabel(m.Role)).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(roleInk),
							))
						})
						// Assigned label badge.
						if m.LabelID != nil {
							for _, lb := range lbs {
								if lb.ID != *m.LabelID {
									continue
								}
								ink, ok := realmManageHexColor(lb.Color)
								if !ok {
									ink = iui.BaseContent
								}
								ui.Box().Style(s.Of(
									s.Padding(2, 8), s.Radius(iui.RadiusCapsule), s.Background(iui.Base200), s.NoShrink(true),
								)).Children(func() {
									ui.Text(lb.Name).Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(ink),
									))
								})
								break
							}
						}
					})
					handle := ""
					if m.Account != nil {
						handle = m.Account.Name
					}
					if handle != "" {
						ui.Text("@" + handle).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
						))
					}
				})
				if m.Role < 100 {
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2), s.NoShrink(true),
					)).Children(func() {
						iui.IconButton(locales.ChangeRole(), iui.GlyphIcon(icons.MaterialEdit), iui.ButtonOptions{
							Size: iui.SizeSmall, Disabled: !canWrite,
							OnClick: func() {
								roleAccountID.Set(m.AccountID)
								roleName.Set(display)
								roleValue.Set(strconv.Itoa(m.Role))
								roleErr.Set("")
								roleOpen.Set(true)
							},
						})
						if len(lbs) > 0 {
							iui.IconButton(locales.AssignLabel(), iui.GlyphIcon(icons.MaterialSell), iui.ButtonOptions{
								Size: iui.SizeSmall, Disabled: !canWrite,
								OnClick: func() {
									assignAccountID.Set(m.AccountID)
									assignName.Set(display)
									assignOpen.Set(true)
								},
							})
						}
						iui.IconButton(locales.RemoveRealmMember(), iui.GlyphIcon(icons.MaterialDelete), iui.ButtonOptions{
							Size: iui.SizeSmall, Disabled: !canWrite,
							OnClick: func() {
								removeAccountID.Set(m.AccountID)
								removeOpen.Set(true)
							},
						})
					})
				}
			})
		})
	}

	membersTab := func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(12))).Children(func() {
			// Search + label filters.
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Gap(10), s.Padding(12, 14), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
			)).Children(func() {
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
				)).Children(func() {
					field := iui.TextField(searchInput, iui.FieldOptions{
						Label: locales.SearchMembers(), Size: iui.FieldSmall,
					})
					field.Style(s.Of(s.Grow(1)))
					iui.Button(locales.NavSearch(), iui.ButtonOptions{
						Size: iui.SizeSmall,
						OnClick: func() {
							membersQuery.Set(strings.TrimSpace(searchInput.Peek()))
							reloadMembers()
						},
					})
				})
				ui.Dynamic(func() {
					lbs := labels.Get()
					if len(lbs) == 0 {
						return
					}
					ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(8))).Children(func() {
						a.realmManageFilterChip(locales.All(), memberLabelFilter.Get() == "", func() {
							memberLabelFilter.Set("")
							reloadMembers()
						})
						for _, lb := range lbs {
							id := lb.ID
							active := memberLabelFilter.Get() == id
							a.realmManageFilterChip(lb.Name, active, func() {
								memberLabelFilter.Set(id)
								reloadMembers()
							})
						}
					})
				})
			})

			ui.Dynamic(func() {
				if membersLoading.Get() && len(members.Get()) == 0 {
					iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonRows, Rows: 4})
					return
				}
				if msg := membersErr.Get(); msg != "" {
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialWarning),
						Title: locales.FailedLoad(),
						Body:  msg,
						Action: func() {
							iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
								Size:    iui.SizeSmall,
								OnClick: reloadMembers,
							})
						},
					})
					return
				}
				list := members.Get()
				if len(list) == 0 {
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialGroup),
						Title: locales.NoMembers(),
					})
					return
				}
				lbs := labels.Get()
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
					for _, m := range list {
						memberRow(m, lbs)
					}
				})
			})
			autoLoadMore(
				func() bool {
					return membersTotal.Get() > len(members.Get()) &&
						!membersLoading.Get() && membersErr.Get() == ""
				},
				membersMoreLoading.Get,
				func() int { return len(members.Get()) },
				func() { fetchMembers(len(members.Peek())) },
			)
		})
	}

	labelsTab := func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(12))).Children(func() {
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Gap(10), s.Padding(12, 14), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
			)).Children(func() {
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
				)).Children(func() {
					ui.Text(locales.RealmLabelsTitle()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
					))
					ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6))).Children(func() {
						iui.IconButton(locales.ActionRefreshLabels(), iui.GlyphIcon(icons.MaterialRefresh), iui.ButtonOptions{
							Size:    iui.SizeSmall,
							OnClick: reloadLabels,
						})
						ui.Dynamic(func() {
							locked := boostLevel() < 1
							iui.ButtonPrimary(locales.CreateLabel(), iui.ButtonOptions{
								Size:     iui.SizeSmall,
								Disabled: locked || !canWrite,
								OnClick:  func() { openLabelEditor(nil) },
							})
						})
					})
				})
				ui.Dynamic(func() {
					level := boostLevel()
					if level < 1 {
						ui.Text(locales.BoostRequiredToUnlockLabels()).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.LineHeight(1.4),
						))
						return
					}
					if cap := labelCap(); cap > 0 {
						ui.Text(locales.LabelsUsage(len(labels.Get()), cap)).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.LineHeight(1.4),
						))
					}
				})
			})

			ui.Dynamic(func() {
				if labelsLoading.Get() && len(labels.Get()) == 0 {
					iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonRows, Rows: 3})
					return
				}
				if msg := labelsErr.Get(); msg != "" {
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialWarning),
						Title: locales.FailedLoad(),
						Body:  msg,
						Action: func() {
							iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
								Size:    iui.SizeSmall,
								OnClick: reloadLabels,
							})
						},
					})
					return
				}
				list := labels.Get()
				if len(list) == 0 {
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialSell),
						Title: locales.NoLabelsCreated(),
					})
					return
				}
				locked := boostLevel() < 1 || !canWrite
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
					for _, lb := range list {
						label := lb
						row := ui.Column().Style(s.Of(
							s.Width(s.Fill), s.Padding(10, 12), s.Radius(iui.RadiusCard),
							s.Background(iui.CardBg), s.Gap(4),
						))
						row.Children(func() {
							ui.Row().Style(s.Of(
								s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
							)).Children(func() {
								if col, ok := realmManageHexColor(label.Color); ok {
									ui.Box().Style(s.Of(
										s.Width(10), s.Height(10), s.Radius(5), s.Background(col), s.NoShrink(true),
									))
								}
								if strings.TrimSpace(label.Icon) != "" {
									ui.Text(strings.TrimSpace(label.Icon)).Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(14), s.NoShrink(true),
									))
								}
								ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
									nameInk := iui.BaseContent
									if col, ok := realmManageHexColor(label.Color); ok {
										nameInk = col
									}
									ui.Text(label.Name).Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
										s.TextColor(nameInk), s.SingleLine(true),
									))
									if d := strings.TrimSpace(label.Description); d != "" {
										ui.Text(d).Style(s.Of(
											s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.LineHeight(1.35),
										))
									}
								})
								iui.IconButton(locales.ActionEditLabel(), iui.GlyphIcon(icons.MaterialEdit), iui.ButtonOptions{
									Size: iui.SizeSmall, Disabled: locked,
									OnClick: func() { openLabelEditor(&label) },
								})
								iui.IconButton(locales.ActionDeleteLabel(), iui.GlyphIcon(icons.MaterialDelete), iui.ButtonOptions{
									Size: iui.SizeSmall, Disabled: locked,
									OnClick: func() {
										labelDeleteID.Set(label.ID)
										labelDeleteName.Set(label.Name)
										labelDeleteOpen.Set(true)
									},
								})
							})
						})
					}
				})
			})
		})
	}

	// ── page ────────────────────────────────────────────────────────────

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill),
	))
	page.Children(func() {
		a.subPageHeader(locales.RealmManage(), iui.GlyphIcon(icons.MaterialSettings), nil)
		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			sv := iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.Base100}, func() {
				ui.Dynamic(func() {
					maxW := float32(720)
					if wide != nil && wide() {
						maxW = 860
					}
					ui.Column().Style(s.Of(
						s.Width(s.Fill), s.MaxWidth(maxW), s.Padding(4, 0, 32, 24), s.Gap(14),
					)).Children(func() {
						ui.Dynamic(func() {
							if !hasSrc {
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialLock),
									Title: locales.FailedLoad(),
								})
								return
							}
							if loading.Get() {
								iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 3})
								return
							}
							if msg := loadErr.Get(); msg != "" {
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialWarning),
									Title: locales.FailedLoad(),
									Body:  msg,
									Action: func() {
										iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
											Size:    iui.SizeSmall,
											OnClick: reloadRealm,
										})
									},
								})
								return
							}

							// Realm header.
							ui.Dynamic(func() {
								r := realmSig.Get()
								level := r.BoostLevel
								if st := boost.Get(); st != nil {
									level = st.BoostLevel
								}
								ui.Row().Style(s.Of(
									s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(12),
								)).Children(func() {
									av := ui.Box().Style(s.Of(s.Width(44), s.Height(44), s.NoShrink(true)))
									av.Children(func() {
										remoteAvatar(r.DisplayName(), network.RealmPictureURL(a.session.Server, &r), iui.AvatarOptions{Size: iui.AvatarLg, Blurhash: network.RealmPictureBlurHash(&r)})
									})
									ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(3))).Children(func() {
										ui.Row().Style(s.Of(
											s.Direction(s.Horizontal), s.Align(s.Center), s.Wrap(true), s.Gap(6),
										)).Children(func() {
											ui.Text(r.DisplayName()).Style(s.Of(
												s.Font(iui.FontSans), s.FontSize(17), s.FontWeight(s.Bold),
												s.TextColor(iui.BaseContent), s.SingleLine(true),
											))
											if r.IsCommunity {
												ui.Box().Style(s.Of(
													s.Padding(2, 8), s.Radius(iui.RadiusCapsule), s.Background(iui.PillBg),
												)).Children(func() {
													ui.Text(locales.RealmBadgeCommunity()).Style(s.Of(
														s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim),
													))
												})
											}
											if level > 0 {
												ui.Box().Style(s.Of(
													s.Padding(2, 8), s.Radius(iui.RadiusCapsule), s.Background(iui.RailActiveBg),
												)).Children(func() {
													ui.Text(locales.RealmBoostLevel(level)).Style(s.Of(
														s.Font(iui.FontSans), s.FontSize(11.5), s.FontWeight(s.Semibold),
														s.TextColor(iui.RailActiveInk),
													))
												})
											}
										})
										if r.Slug != "" {
											ui.Text("#" + r.Slug).Style(s.Of(
												s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim),
											))
										}
									})
								})
							})

							iui.SegmentedTabs(activeTab, []iui.Tab{
								{Key: "settings", Label: locales.RealmManageSettings()},
								{Key: "members", Label: locales.RealmMembersTitle()},
								{Key: "labels", Label: locales.RealmLabelsTitle()},
							}, iui.TabBoxOptions{Label: locales.RealmManage()})

							ui.Dynamic(func() {
								switch activeTab.Get() {
								case "members":
									membersTab()
								case "labels":
									labelsTab()
								default:
									settingsTab()
								}
							})
						})
					})
				})
			})
			sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
		})
	})

	// ── dialogs ─────────────────────────────────────────────────────────

	// Change member role.
	ui.Dynamic(func() {
		iui.Dialog(roleOpen, iui.DialogOptions{
			Title: locales.MemberRoleEdit(roleName.Get()), CloseLabel: locales.Close(), MaxWidth: 420,
		}, func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(12, 16, 16, 16), s.Gap(12))).Children(func() {
				roleField := iui.TextField(roleValue, iui.FieldOptions{
					Label: locales.MemberRole(), Hint: locales.MemberRoleHint(), Size: iui.FieldMedium,
				})
				roleField.Style(s.Of(s.Width(s.Fill)))
				ui.Dynamic(func() {
					if msg := roleErr.Get(); msg != "" {
						ui.Text(msg).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Error),
						))
					}
				})
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Justify(s.End), s.Gap(8),
				)).Children(func() {
					iui.Button(locales.Cancel(), iui.ButtonOptions{
						Size: iui.SizeSmall, Disabled: roleSaving.Get(),
						OnClick: func() { roleOpen.Set(false) },
					})
					ui.Dynamic(func() {
						label := locales.SaveChanges()
						if roleSaving.Get() {
							label = locales.Processing()
						}
						iui.ButtonPrimary(label, iui.ButtonOptions{
							Size: iui.SizeSmall, Disabled: roleSaving.Get(), OnClick: submitRole,
						})
					})
				})
			})
		})
	})

	// Assign label to member: picking an option applies it immediately.
	ui.Dynamic(func() {
		iui.Dialog(assignOpen, iui.DialogOptions{
			Title: locales.AssignLabel(), CloseLabel: locales.Close(), MaxWidth: 420,
		}, func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(12, 16, 16, 16), s.Gap(10))).Children(func() {
				ui.Text(assignName.Get()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent),
				))
				ui.Dynamic(func() {
					member := network.RealmMemberDetail{}
					for _, m := range members.Peek() {
						if m.AccountID == assignAccountID.Get() {
							member = m
							break
						}
					}
					current := ""
					if member.LabelID != nil {
						current = *member.LabelID
					}
					choice := func(label, value string, selected bool) {
						btn := ui.ButtonBase().Label(label).Style(s.Of(
							s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween),
							s.Padding(8, 12), s.Radius(iui.RadiusControl),
							s.Hover(s.Background(iui.CardBgHover)), cardMotion,
						))
						btn.OnClick(func() { assignMemberLabel(value) })
						btn.Children(func() {
							ui.Text(label).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.BaseContent),
							))
							if selected {
								iui.GlyphIcon(icons.MaterialCheck).Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Primary)))
							}
						})
					}
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6))).Children(func() {
						choice(locales.NoLabel(), "", current == "")
						for _, lb := range labels.Get() {
							choice(lb.Name, lb.ID, current == lb.ID)
						}
					})
				})
			})
		})
	})

	// Label editor.
	ui.Dynamic(func() {
		editing := labelEditingID.Get() != ""
		title := locales.CreateLabel()
		if editing {
			title = locales.EditLabel()
		}
		iui.Dialog(labelOpen, iui.DialogOptions{Title: title, CloseLabel: locales.Close(), MaxWidth: 480}, func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(12, 16, 16, 16), s.Gap(12))).Children(func() {
				nameField := iui.TextField(labelName, iui.FieldOptions{Label: locales.Name(), Size: iui.FieldMedium})
				nameField.Style(s.Of(s.Width(s.Fill)))
				descField := iui.TextArea(labelDesc, iui.FieldOptions{Label: locales.Description(), Size: iui.FieldMedium})
				descField.Style(s.Of(s.Width(s.Fill)))
				colorField := iui.TextField(labelColor, iui.FieldOptions{
					Label: locales.Color(), Placeholder: "#FFB347", Size: iui.FieldMedium,
				})
				colorField.Style(s.Of(s.Width(s.Fill)))
				iconField := iui.TextField(labelIcon, iui.FieldOptions{
					Label: locales.Icon(), Placeholder: "emoji", Size: iui.FieldMedium,
				})
				iconField.Style(s.Of(s.Width(s.Fill)))
				ui.Dynamic(func() {
					if msg := labelErr.Get(); msg != "" {
						ui.Text(msg).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Error),
						))
					}
				})
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Justify(s.End), s.Gap(8),
				)).Children(func() {
					iui.Button(locales.Cancel(), iui.ButtonOptions{
						Size: iui.SizeSmall, Disabled: labelSaving.Get(),
						OnClick: func() { labelOpen.Set(false) },
					})
					ui.Dynamic(func() {
						label := locales.SaveChanges()
						if labelSaving.Get() {
							label = locales.Processing()
						}
						iui.ButtonPrimary(label, iui.ButtonOptions{
							Size: iui.SizeSmall, Disabled: labelSaving.Get(), OnClick: saveLabel,
						})
					})
				})
			})
		})
	})

	// Confirmations.
	ui.Dynamic(func() {
		iui.ConfirmAction(deleteOpen, iui.ConfirmOptions{
			Title:        locales.DeleteRealm(),
			Body:         locales.DeleteRealmHint(),
			Action:       locales.DeleteRealm(),
			Tone:         iui.ToneDanger,
			Busy:         deleting.Get(),
			WorkingLabel: locales.Processing(),
			CancelLabel:  locales.Cancel(),
			OnConfirm:    deleteRealm,
			OnCancel:     func() { deleteOpen.Set(false) },
		})
	})
	ui.Dynamic(func() {
		iui.ConfirmAction(removeOpen, iui.ConfirmOptions{
			Title:        locales.RemoveRealmMember(),
			Body:         locales.RemoveRealmMemberHint(),
			Action:       locales.RemoveRealmMember(),
			Tone:         iui.ToneDanger,
			WorkingLabel: locales.Processing(),
			CancelLabel:  locales.Cancel(),
			OnConfirm: func() {
				removeOpen.Set(false)
				removeMember()
			},
			OnCancel: func() { removeOpen.Set(false) },
		})
	})
	ui.Dynamic(func() {
		iui.ConfirmAction(labelDeleteOpen, iui.ConfirmOptions{
			Title:        locales.ActionDeleteLabel(),
			Body:         locales.DeleteLabelHint(labelDeleteName.Get()),
			Action:       locales.Delete(),
			Tone:         iui.ToneDanger,
			WorkingLabel: locales.Processing(),
			CancelLabel:  locales.Cancel(),
			OnConfirm: func() {
				labelDeleteOpen.Set(false)
				deleteLabel()
			},
			OnCancel: func() { labelDeleteOpen.Set(false) },
		})
	})
}
