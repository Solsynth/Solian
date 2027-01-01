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

// AccountActivitySource optionally supplies the account action log and
// punishments.
type AccountActivitySource interface {
	ListActionLogs(ctx context.Context, offset, take int, action string) ([]network.ActionLog, int, error)
	ListMyPunishments(ctx context.Context, offset, take int) ([]network.Punishment, int, error)
}

// actionLogStyle picks the icon and ink color for an action name, mirroring
// Solian's _getActionIcon / _getActionColor.
func actionLogStyle(action string) (iui.Icon, s.Color) {
	a := strings.ToLower(action)
	switch {
	case strings.Contains(a, "login"):
		return iui.GlyphIcon(icons.MaterialLogin), iui.Primary
	case strings.Contains(a, "logout"):
		return iui.GlyphIcon(icons.MaterialLogout), iui.Secondary
	case strings.Contains(a, "register"):
		return iui.GlyphIcon(icons.MaterialPersonAdd), iui.Info
	case strings.Contains(a, "password"):
		return iui.GlyphIcon(icons.MaterialPassword), iui.Secondary
	case strings.Contains(a, "email"):
		return iui.GlyphIcon(icons.MaterialMail), iui.Primary
	case strings.Contains(a, "sms"):
		return iui.GlyphIcon(icons.MaterialNotifications), iui.Primary
	case strings.Contains(a, "totp") || strings.Contains(a, "auth"):
		return iui.GlyphIcon(icons.MaterialLock), iui.Primary
	case strings.Contains(a, "delete"):
		return iui.GlyphIcon(icons.MaterialDelete), iui.Error
	case strings.Contains(a, "error") || strings.Contains(a, "fail"):
		return iui.GlyphIcon(icons.MaterialWarning), iui.Error
	case strings.Contains(a, "update") || strings.Contains(a, "edit"):
		return iui.GlyphIcon(icons.MaterialEdit), iui.Dim
	case strings.Contains(a, "create"):
		return iui.GlyphIcon(icons.MaterialAddCircle), iui.Info
	case strings.Contains(a, "device"):
		return iui.GlyphIcon(icons.MaterialKey), iui.Secondary
	case strings.Contains(a, "session"):
		return iui.GlyphIcon(icons.MaterialVisibility), iui.Secondary
	case strings.Contains(a, "oauth") || strings.Contains(a, "connect"):
		return iui.GlyphIcon(icons.MaterialLink), iui.Primary
	case strings.Contains(a, "revoke"):
		return iui.GlyphIcon(icons.MaterialClose), iui.Error
	case strings.Contains(a, "verify") || strings.Contains(a, "enable"):
		return iui.FilledGlyphIcon(icons.MaterialVerified), iui.Success
	case strings.Contains(a, "disable"):
		return iui.GlyphIcon(icons.MaterialLock), iui.Warning
	}
	return iui.GlyphIcon(icons.MaterialSchedule), iui.Dim
}

// actionLogsPage renders Solian's ActionLogsScreen: the account activity log
// with an action search filter.
func (a *App) actionLogsPage(wide func() bool) {
	c := ui.Current()
	src, hasSource := a.session.source.(AccountActivitySource)
	authed := strings.TrimSpace(a.session.token) != "" || (hasSource && a.session.source != nil && isStubSource(a.session.source))
	canFetch := hasSource && authed

	query := ui.NewSignal("")
	items := ui.NewSignalFunc[[]network.ActionLog](nil, nil)
	loading := ui.NewSignal(canFetch)
	loadingMore := ui.NewSignal(false)
	hasMore := ui.NewSignal(false)
	errMsg := ui.NewSignal("")
	offset := ui.NewSignal(0)

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	gen := 0
	load := func(off int, appendMode bool) {
		if !canFetch {
			return
		}
		if appendMode {
			if loadingMore.Peek() || !hasMore.Peek() {
				return
			}
			loadingMore.Set(true)
		}
		gen++
		cur := gen
		if !appendMode {
			loading.Set(true)
			errMsg.Set("")
		}
		action := strings.TrimSpace(query.Peek())
		go func() {
			list, total, err := src.ListActionLogs(ctx, off, 20, action)
			c.Post(func() {
				if cur != gen {
					return
				}
				loading.Set(false)
				loadingMore.Set(false)
				if err != nil {
					if !appendMode {
						errMsg.Set(err.Error())
					}
					return
				}
				if appendMode {
					next := append(append([]network.ActionLog(nil), items.Peek()...), list...)
					items.Set(next)
				} else {
					items.Set(list)
				}
				offset.Set(off + len(list))
				if total > 0 {
					hasMore.Set(off+len(list) < total)
				} else {
					hasMore.Set(len(list) == 20)
				}
			})
		}()
	}

	if canFetch {
		load(0, false)
	}
	ui.Watch(query.Get, func(q, prev string) {
		if q != prev {
			load(0, false)
		}
	})

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(locales.ActionLogs(), iui.GlyphIcon(icons.MaterialSchedule), func() {
			headerIcon(locales.Refresh(), iui.GlyphIcon(icons.MaterialRefresh), func() { load(0, false) })
		})

		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			feedColumn(func() {
				if !canFetch {
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialSchedule),
						Title: locales.SignIn(),
						Body:  locales.ActionLogsSignInBody(),
						Action: func() {
							iui.ButtonPrimary(locales.SettingsTitle(), iui.ButtonOptions{
								Size:    iui.SizeSmall,
								OnClick: a.openSettings,
							})
						},
					})
					return
				}
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(10), s.PaddingBottom(8), s.NoShrink(true))).Children(func() {
					se := iui.SearchField(query, iui.SearchOptions{
						Placeholder: locales.SearchByAction(),
						Label:       locales.SearchByAction(),
						ClearLabel:  locales.ClearSearch(),
					})
					se.Style(s.Of(s.Width(s.Fill)))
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
											OnClick: func() { load(0, false) },
										})
									},
								})
							case len(items.Get()) == 0:
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialSchedule),
									Title: locales.NoActionLogs(),
								})
							default:
								now := c.Now()
								for _, log := range items.Get() {
									a.actionLogCard(c, now, log)
								}
								if hasMore.Get() {
									ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.PaddingTop(6))).Children(func() {
										iui.Button(locales.LoadMore(), iui.ButtonOptions{
											Size:     iui.SizeSmall,
											Disabled: loadingMore.Get(),
											OnClick:  func() { load(offset.Peek(), true) },
										})
									})
								}
							}
						})
					})
				})
				sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
			})
		})
	})
}

func (a *App) actionLogCard(c *ui.Context, now time.Time, log network.ActionLog) {
	icon, ink := actionLogStyle(log.Action)
	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		s.Padding(14, 16), s.Gap(10),
	))
	card.Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(14),
		)).Children(func() {
			ui.Box().Style(s.Of(
				s.Width(48), s.Height(48), s.NoShrink(true), s.Radius(12),
				s.Background(ink.Alpha(0.14)), s.Align(s.Center), s.Justify(s.Center),
			)).Children(func() {
				icon.Element(24).Style(s.Of(s.Width(24), s.Height(24), s.TextColor(ink)))
			})
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(4))).Children(func() {
				action := strings.TrimSpace(log.Action)
				if action == "" {
					action = locales.UnknownAction()
				}
				ui.Text(action).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14.5), s.FontWeight(s.Semibold),
					s.TextColor(iui.BaseContent),
				))
				if log.Location != nil {
					parts := make([]string, 0, 2)
					if strings.TrimSpace(log.Location.City) != "" {
						parts = append(parts, log.Location.City)
					}
					if strings.TrimSpace(log.Location.Country) != "" {
						parts = append(parts, log.Location.Country)
					}
					if len(parts) > 0 {
						a.actionLogMeta(iui.GlyphIcon(icons.MaterialLocationOn), strings.Join(parts, ", "))
					}
				}
				a.actionLogMeta(iui.GlyphIcon(icons.MaterialSchedule), absoluteTime(c.Locale(), log.CreatedAt))
				if ip := strings.TrimSpace(derefString(log.IPAddress)); ip != "" {
					a.actionLogMeta(iui.GlyphIcon(icons.MaterialTravelExplore), ip)
				}
			})
		})
	})
}

func (a *App) actionLogMeta(icon iui.Icon, text string) {
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
	)).Children(func() {
		icon.Element(13).Style(s.Of(s.Width(13), s.Height(13), s.TextColor(iui.Dim), s.NoShrink(true)))
		ui.Text(text).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
		))
	})
}

func derefString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// punishmentStyle names a punishment type's icon, ink and localized title.
func punishmentStyle(t int) (iui.Icon, s.Color, string) {
	switch t {
	case network.PunishmentTypeBlockLogin:
		return iui.GlyphIcon(icons.MaterialLock), iui.Error, locales.PunishmentTypeBlockLogin()
	case network.PunishmentTypeDisableAccount:
		return iui.GlyphIcon(icons.MaterialAccountCircle), iui.Accent, locales.PunishmentTypeDisableAccount()
	case network.PunishmentTypeStrike:
		return iui.GlyphIcon(icons.MaterialWarning), iui.Warning, locales.PunishmentTypeStrike()
	case network.PunishmentTypePermissionModification:
		return iui.GlyphIcon(icons.MaterialBlock), iui.Info, locales.PunishmentTypePermissionModification()
	default:
		return iui.GlyphIcon(icons.MaterialWarning), iui.Warning, locales.Punishment()
	}
}

// punishmentsPage renders Solian's PunishmentsScreen list.
func (a *App) punishmentsPage(wide func() bool) {
	c := ui.Current()
	src, hasSource := a.session.source.(AccountActivitySource)
	authed := strings.TrimSpace(a.session.token) != "" || (hasSource && a.session.source != nil && isStubSource(a.session.source))
	canFetch := hasSource && authed

	items := ui.NewSignalFunc[[]network.Punishment](nil, nil)
	loading := ui.NewSignal(canFetch)
	errMsg := ui.NewSignal("")
	pd := a.mountPunishmentDialogs(c)

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	load := func() {
		if !canFetch {
			return
		}
		loading.Set(true)
		go func() {
			list, _, err := src.ListMyPunishments(ctx, 0, 50)
			c.Post(func() {
				loading.Set(false)
				if err != nil {
					errMsg.Set(err.Error())
					return
				}
				errMsg.Set("")
				items.Set(list)
			})
		}()
	}
	pd.setOnChanged(load)
	if canFetch {
		// Posted, not called: load writes loading, and the view may only read
		// signals while it is made.
		c.Post(load)
	}

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(locales.Punishments(), iui.GlyphIcon(icons.MaterialBlock), func() {
			if a.punishmentAdminAllowed() {
				headerIcon(punishmentText("createPunishment"), iui.GlyphIcon(icons.MaterialAdd), func() {
					a.openPunishmentCreate(pd, c, "")
				})
			}
			headerIcon(locales.Refresh(), iui.GlyphIcon(icons.MaterialRefresh), load)
		})
		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			feedColumn(func() {
				if !canFetch {
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialBlock),
						Title: locales.SignIn(),
						Body:  locales.PunishmentsSignInBody(),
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
											OnClick: load,
										})
									},
								})
							case len(items.Get()) == 0:
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialBlock),
									Title: locales.NoPunishmentsFound(),
								})
							default:
								now := c.Now()
								for _, p := range items.Get() {
									a.punishmentCard(c, now, p)
								}
							}
						})
					})
				})
				sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
			})
		})
	})
	a.punishmentDialogViews(pd, c)
}

func (a *App) punishmentCard(c *ui.Context, now time.Time, p network.Punishment) {
	icon, ink, title := punishmentStyle(p.Type)
	shortID := p.ID
	if len(shortID) > 8 {
		shortID = shortID[:8]
	}
	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		s.Padding(14, 16), s.Gap(10),
	))
	card.Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(12),
		)).Children(func() {
			ui.Box().Style(s.Of(
				s.Width(40), s.Height(40), s.NoShrink(true), s.Radius(20),
				s.Background(ink.Alpha(0.15)), s.Align(s.Center), s.Justify(s.Center),
			)).Children(func() {
				icon.Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(ink)))
			})
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
				ui.Text(title).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14.5), s.FontWeight(s.Bold),
					s.TextColor(iui.BaseContent),
				))
				idBtn := ui.ButtonBase().Label("#" + shortID).Style(s.Of(
					s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4),
					s.Background(s.Transparent), s.Padding(0), s.Width(s.Fit),
				))
				idBtn.OnClick(func() {
					ui.Current().WriteClipboard(p.ID)
					showSnackbar(ui.Current(), locales.CopiedToClipboard())
				})
				idBtn.Children(func() {
					ui.Text("#" + shortID).Style(s.Of(
						s.Font(iui.FontMono), s.FontSize(10.5), s.TextColor(iui.Dim),
					))
					iui.GlyphIcon(icons.MaterialContentCopy).Element(11).Style(s.Of(s.Width(11), s.Height(11), s.TextColor(iui.Dim)))
				})
				ui.Text(absoluteTime(c.Locale(), p.CreatedAt)).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
				))
			})
		})
		if reason := strings.TrimSpace(p.Reason); reason != "" {
			ui.Text(reason).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13), s.LineHeight(1.4),
				s.TextColor(iui.BaseContent),
			))
		}
		if p.ExpiredAt != nil {
			remaining := p.ExpiredAt.Sub(now)
			expired := remaining <= 0
			ink2 := iui.Dim
			text := ""
			if expired {
				ink2 = iui.Error
				text = locales.PunishmentExpired()
			} else {
				days := int(remaining.Hours()) / 24
				hours := int(remaining.Hours()) % 24
				switch {
				case days > 0:
					text = locales.DaysRemaining(days)
				case hours > 0:
					text = locales.HoursRemaining(hours)
				default:
					text = locales.LessThanHourRemaining()
				}
			}
			a.actionLogMeta(iui.GlyphIcon(icons.MaterialSchedule), text)
			if !expired {
				ui.Text(locales.PunishmentExpiresAtTime(absoluteTime(c.Locale(), *p.ExpiredAt))).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11), s.TextColor(iui.Dim), s.Padding(0, 16),
				))
			}
			_ = ink2
		}
		if len(p.BlockedPermissions) > 0 {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(4))).Children(func() {
				ui.Text(locales.PunishmentBlockedPermissions()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold),
					s.TextColor(iui.Dim),
				))
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Wrap(true), s.GapX(6), s.GapY(4),
				)).Children(func() {
					for _, perm := range p.BlockedPermissions {
						ui.Text(perm).Style(s.Of(
							s.Font(iui.FontMono), s.FontSize(11), s.TextColor(iui.Error),
							s.Padding(2, 6), s.Radius(6), s.Background(iui.Error.Alpha(0.12)),
						))
					}
				})
			})
		}
		if p.Creator != nil {
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
				s.PaddingTop(4),
			)).Children(func() {
				av := ui.Box().Style(s.Of(s.Width(24), s.Height(24), s.NoShrink(true)))
				av.Children(func() {
					remoteAvatar(p.Creator.DisplayName(), network.AccountPictureURL(a.session.server, p.Creator), iui.AvatarOptions{Size: iui.AvatarXs})
				})
				ui.Text(locales.PunishmentFrom(p.Creator.DisplayName())).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Primary),
				))
			})
		}
	})
}

// accountSettingsPage renders the account settings overview with the
// sections implemented so far.
func (a *App) accountSettingsPage(wide func() bool) {
	c := ui.Current()
	ns := newNameChangeState()
	a.registerPayDialog(ns.pay)
	a.nameChangeCardDialog(ns, c)
	sp := newSudoPrompt()
	a.sudoPromptDialog(sp)
	nps := newNotificationPrefsState()
	a.notificationPrefsDialog(nps, c)
	ps := newPublishingState()
	a.publishingDialog(ps, c)
	dangerOpen := ui.NewSignal(false)
	authed := strings.TrimSpace(a.session.token) != "" || (a.session.source != nil && isStubSource(a.session.source))
	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(locales.AccountSettings(), iui.GlyphIcon(icons.MaterialManageAccounts), nil)
		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			col := ui.Column().Style(s.Of(
				s.Width(s.Fill), s.MaxWidth(640), s.Height(s.Fill), s.MinHeight(0),
				s.PaddingX(12),
			))
			col.Children(func() {
				sv := iui.ScrollView(iui.ScrollOptions{Extent: 24, Color: iui.Base100}, func() {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(16), s.Padding(4, 0, 32, 0))).Children(func() {
						if !authed {
							iui.EmptyState(iui.EmptyStateOptions{
								Icon:  iui.GlyphIcon(icons.MaterialManageAccounts),
								Title: locales.SignIn(),
								Body:  locales.AccountSettingsDescription(),
								Action: func() {
									iui.ButtonPrimary(locales.SettingsTitle(), iui.ButtonOptions{
										Size:    iui.SizeSmall,
										OnClick: a.openSettings,
									})
								},
							})
							return
						}
						ui.Dynamic(func() {
							iui.GroupedList([]iui.GroupedListItem{
								{
									Icon:     iui.GlyphIcon(icons.MaterialEdit),
									Title:    locales.UpdateYourProfile(),
									Subtitle: locales.UpdateYourProfileDescription(),
									OnClick:  a.openAccountUpdateProfile,
								},
								{
									Icon:     iui.GlyphIcon(icons.MaterialDashboardCustomize),
									Title:    locales.EditBoard(),
									Subtitle: locales.EditBoardDescription(),
									OnClick:  a.openAccountBoardEdit,
								},
								{
									Icon:     iui.GlyphIcon(icons.MaterialBadge),
									Title:    locales.ChangeName(),
									Subtitle: locales.ChangeNameDescription(),
									OnClick:  func() { a.openNameChangeDialog(ns, c) },
								},
							}, iui.GroupedListOptions{Title: locales.AccountProfileTitle()})
						})
						iui.GroupedList([]iui.GroupedListItem{
							{
								Icon:     iui.GlyphIcon(icons.MaterialEdit),
								Title:    locales.DefaultPublisher(),
								Subtitle: locales.DefaultPublisherDescription(),
								OnClick:  func() { a.openPublishingDialog(ps, c) },
							},
						}, iui.GroupedListOptions{Title: locales.AccountPublishingTitle()})
						iui.GroupedList([]iui.GroupedListItem{
							{
								Icon:     iui.GlyphIcon(icons.MaterialSecurity),
								Title:    locales.SecurityMode(),
								Subtitle: locales.SecurityModeDescription(),
								OnClick:  a.openSecurityPreferences,
							},
							{
								Icon:     iui.GlyphIcon(icons.MaterialKey),
								Title:    locales.AccountAuthFactor(),
								Subtitle: locales.AccountAuthFactorDescription(),
								OnClick:  a.openAuthFactors,
							},
							{
								Icon:     iui.GlyphIcon(icons.MaterialContactMail),
								Title:    locales.AccountContactMethod(),
								Subtitle: locales.AccountContactMethodDescription(),
								OnClick:  a.openContacts,
							},
							{
								Icon:     iui.GlyphIcon(icons.MaterialAccountCircle),
								Title:    locales.AuthDevicesTab(),
								Subtitle: locales.AuthDevicesDescription(),
								OnClick:  a.openAuthDevices,
							},
							{
								Icon:     iui.GlyphIcon(icons.MaterialExtension),
								Title:    locales.AuthSessionsTab(),
								Subtitle: locales.AuthSessionsDescription(),
								OnClick:  a.openAuthSessions,
							},
							{
								Icon:     iui.GlyphIcon(icons.MaterialTravelExplore),
								Title:    locales.AuthorizedApps(),
								Subtitle: locales.AuthorizedAppsDescription(),
								OnClick:  a.openAuthorizedApps,
							},
							{
								Icon:     iui.GlyphIcon(icons.MaterialLink),
								Title:    locales.AccountConnections(),
								Subtitle: locales.AccountConnectionsDescription(),
								OnClick:  a.openConnections,
							},
							{
								Icon:     iui.GlyphIcon(icons.MaterialPassword),
								Title:    locales.ApiKeys(),
								Subtitle: locales.ApiKeysDescription(),
								OnClick:  a.openAPIKeys,
							},
							{
								Icon:     iui.GlyphIcon(icons.MaterialCloudSync),
								Title:    locales.StorageSettings(),
								Subtitle: locales.StorageSettingsDescription(),
								OnClick:  a.openWebDAV,
							},
						}, iui.GroupedListOptions{Title: locales.AccountSecurityTitle()})
						iui.GroupedList([]iui.GroupedListItem{
							{
								Icon:     iui.GlyphIcon(icons.MaterialSchedule),
								Title:    locales.ActionLogs(),
								Subtitle: locales.ActionLogsDescription(),
								OnClick:  a.openActionLogs,
							},
							{
								Icon:     iui.GlyphIcon(icons.MaterialBlock),
								Title:    locales.Punishments(),
								Subtitle: locales.PunishmentsDescription(),
								OnClick:  a.openPunishments,
							},
							{
								Icon:     iui.GlyphIcon(icons.MaterialAutoFixHigh),
								Title:    locales.Affiliations(),
								Subtitle: locales.AffiliationsDescription(),
								OnClick:  a.openAffiliations,
							},
						}, iui.GroupedListOptions{Title: locales.AccountActivityTitle()})
						iui.GroupedList([]iui.GroupedListItem{
							{
								Icon:     iui.GlyphIcon(icons.MaterialNotifications),
								Title:    locales.NotificationPreferences(),
								Subtitle: locales.NotificationPreferencesDescription(),
								OnClick:  func() { a.openNotificationPrefs(nps, c, "topics") },
							},
							{
								Icon:     iui.GlyphIcon(icons.MaterialNotifications),
								Title:    locales.NotificationSubscriptions(),
								Subtitle: locales.NotificationSubscriptionsDescription(),
								OnClick:  func() { a.openNotificationPrefs(nps, c, "subscriptions") },
							},
						}, iui.GroupedListOptions{Title: locales.AccountNotificationPreferencesTitle()})
						iui.GroupedList([]iui.GroupedListItem{
							{
								Icon:     iui.GlyphIcon(icons.MaterialDeleteForever),
								Title:    locales.AccountDeletion(),
								Subtitle: locales.AccountDeletionHint(),
								Danger:   true,
								OnClick:  func() { dangerOpen.Set(true) },
							},
						}, iui.GroupedListOptions{Title: locales.AccountDangerZoneTitle()})
					})
				})
				sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
			})
		})
	})

	// Account deletion confirmation.
	iui.Dialog(dangerOpen, iui.DialogOptions{
		Title:      locales.AccountDeletion(),
		CloseLabel: locales.Close(),
		MaxWidth:   420,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(12, 14, 16, 16), s.Gap(14))).Children(func() {
			ui.Text(locales.AccountDeletionHint()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.BaseContent), s.LineHeight(1.45),
			))
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Justify(s.End), s.Gap(8),
			)).Children(func() {
				iui.Button(locales.Cancel(), iui.ButtonOptions{
					Size:    iui.SizeSmall,
					OnClick: func() { dangerOpen.Set(false) },
				})
				iui.ButtonDanger(locales.AccountDeletion(), iui.ButtonOptions{
					Size: iui.SizeSmall,
					OnClick: func() {
						dangerOpen.Set(false)
						src, ok := a.session.source.(interface {
							RequestDeleteCurrentAccount(ctx context.Context) error
						})
						if !ok {
							showSnackbar(c, locales.ChatSignInBody())
							return
						}
						a.runWithSudo(c, sp,
							func(ctx context.Context) error {
								return src.RequestDeleteCurrentAccount(ctx)
							},
							func() {
								showSnackbar(c, locales.AccountDeletionSent())
							},
							func(err error) {
								showSnackbar(c, err.Error())
							},
						)
					},
				})
			})
		})
	})
	_ = c
}
