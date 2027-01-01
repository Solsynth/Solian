package app

import (
	"strings"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// creatorSelectorDialog lists the managed publishers and lets the header pill
// switch or clear the selection, closing any nested creator route.
func (a *App) creatorSelectorDialog(open *ui.Signal[bool], pubs *ui.Signal[[]network.Publisher], selected string, onPick func(string)) {
	iui.Dialog(open, iui.DialogOptions{
		Title:      locales.SelectPublisher(),
		CloseLabel: locales.Close(),
		MaxWidth:   420,
		MaxHeight:  480,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(16), s.Gap(6))).Children(func() {
			clear := ui.ButtonBase().Label(locales.ClearSelection()).Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.MinHeight(52),
				s.Padding(8, 10), s.Gap(10), s.Align(s.Center),
				s.Radius(iui.RadiusControl), s.Background(iui.CardBg),
				s.Hover(s.Background(iui.CardBgHover)), s.Pressed(s.Background(iui.Base300)),
				cardMotion,
			))
			clear.OnClick(func() { onPick("") })
			clear.Children(func() {
				iui.GlyphIcon(icons.MaterialClose).Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.BaseContent)))
				ui.Text(locales.ClearSelection()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14), s.TextColor(iui.BaseContent), s.Grow(1),
				))
			})
			ui.Dynamic(func() {
				list := pubs.Get()
				for i := range list {
					pub := list[i]
					row := ui.ButtonBase().Label(pub.DisplayName()).Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill), s.MinHeight(56),
						s.Padding(8, 10), s.Gap(10), s.Align(s.Center),
						s.Radius(iui.RadiusControl), s.Background(iui.CardBg),
						s.Hover(s.Background(iui.CardBgHover)), s.Pressed(s.Background(iui.Base300)),
						cardMotion,
					))
					row.OnClick(func() { onPick(pub.Name) })
					row.Children(func() {
						a.avatar(&pub, 32)
						ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
							ui.Text(pub.DisplayName()).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
								s.TextColor(iui.BaseContent), s.SingleLine(true),
							))
							if name := strings.TrimSpace(pub.Name); name != "" {
								ui.Text("@" + strings.TrimPrefix(name, "@")).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
								))
							}
						})
						if strings.EqualFold(selected, pub.Name) {
							iui.GlyphIcon(icons.MaterialCheck).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Primary)))
						}
					})
				}
			})
		})
	})
}

// creatorInvitesDialog lists pending collaborator invitations with approve
// and decline actions.
func (a *App) creatorInvitesDialog(open *ui.Signal[bool], invites *ui.Signal[[]network.PublisherInvite], onAccept, onDecline func(name string)) {
	iui.Dialog(open, iui.DialogOptions{
		Title:      locales.Invites(),
		CloseLabel: locales.Close(),
		MaxWidth:   460,
		MaxHeight:  520,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(16), s.Gap(6))).Children(func() {
			ui.Dynamic(func() {
				list := invites.Get()
				if len(list) == 0 {
					box := ui.Box().Style(s.Of(s.Width(s.Fill), s.Padding(20, 20), s.Align(s.Center)))
					box.Children(func() {
						ui.Text(locales.InvitesEmpty()).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(13.5), s.LineHeight(1.4),
							s.TextColor(iui.Dim), s.TextAlign(s.Center),
						))
					})
					return
				}
				for i := range list {
					inv := list[i]
					if inv.Publisher == nil {
						continue
					}
					pub := inv.Publisher
					row := ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill), s.MinHeight(60),
						s.Padding(8, 10), s.Gap(10), s.Align(s.Center),
						s.Radius(iui.RadiusControl), s.Background(iui.CardBg),
					))
					row.Children(func() {
						a.avatar(pub, 36)
						ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
							ui.Text(pub.DisplayName()).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
								s.TextColor(iui.BaseContent), s.SingleLine(true),
							))
							ui.Text(creatorPermissionLabel(inv.Role)).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
							))
						})
						approve := ui.ButtonBase().Label(locales.Approve()).Style(s.Of(
							s.Width(34), s.Height(34), s.Radius(17), s.Align(s.Center), s.Justify(s.Center),
							s.Background(iui.Success.Alpha(0.12)),
							s.Hover(s.Background(iui.Success.Alpha(0.22))),
							iui.ButtonMotion,
						))
						approve.OnClick(func() { onAccept(pub.Name) })
						approve.Children(func() {
							iui.GlyphIcon(icons.MaterialCheck).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Success)))
						})
						decline := ui.ButtonBase().Label(locales.Decline()).Style(s.Of(
							s.Width(34), s.Height(34), s.Radius(17), s.Align(s.Center), s.Justify(s.Center),
							s.Background(iui.Error.Alpha(0.10)),
							s.Hover(s.Background(iui.Error.Alpha(0.20))),
							iui.ButtonMotion,
						))
						decline.OnClick(func() { onDecline(pub.Name) })
						decline.Children(func() {
							iui.GlyphIcon(icons.MaterialClose).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Error)))
						})
					})
				}
			})
		})
	})
}

// creatorMembersDialog lists the selected publisher's collaborators and roles.
func (a *App) creatorMembersDialog(open *ui.Signal[bool], members *ui.Signal[[]network.PublisherMember], loading *ui.Signal[bool], errMsg *ui.Signal[string], onRetry func()) {
	iui.Dialog(open, iui.DialogOptions{
		Title:      locales.PublisherMembers(),
		CloseLabel: locales.Close(),
		MaxWidth:   460,
		MaxHeight:  520,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(16), s.Gap(6))).Children(func() {
			ui.Dynamic(func() {
				switch {
				case loading.Get():
					iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 3})
				case errMsg.Get() != "":
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialWarning),
						Title: locales.FailedLoad(),
						Body:  errMsg.Get(),
						Action: func() {
							iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{Size: iui.SizeSmall, OnClick: onRetry})
						},
					})
				case len(members.Get()) == 0:
					ui.Text(locales.DataEmpty()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.Dim), s.TextAlign(s.Center),
					))
				default:
					for _, m := range members.Get() {
						member := m
						row := ui.Row().Style(s.Of(
							s.Direction(s.Horizontal), s.Width(s.Fill), s.MinHeight(56),
							s.Padding(8, 10), s.Gap(10), s.Align(s.Center),
							s.Radius(iui.RadiusControl), s.Background(iui.CardBg),
						))
						row.Children(func() {
							if member.Account != nil {
								name := member.Account.DisplayName()
								avatarURL := network.AccountPictureURL(a.session.server, member.Account)
								wrap := ui.Box().Style(s.Of(s.Width(32), s.Height(32), s.NoShrink(true)))
								wrap.Children(func() {
									remoteAvatar(name, avatarURL, iui.AvatarOptions{Size: iui.AvatarSm})
								})
							} else {
								iui.GlyphIcon(icons.MaterialGroup).Element(22).Style(s.Of(s.Width(22), s.Height(22), s.TextColor(iui.Dim)))
							}
							ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
								title := member.AccountID
								if member.Account != nil {
									title = member.Account.DisplayName()
								}
								ui.Text(title).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
									s.TextColor(iui.BaseContent), s.SingleLine(true),
								))
								if member.Account != nil && strings.TrimSpace(member.Account.Name) != "" {
									ui.Text("@" + strings.TrimPrefix(strings.TrimSpace(member.Account.Name), "@")).Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
									))
								}
							})
							iui.Chip(creatorPermissionLabel(member.Role))
						})
					}
				}
			})
		})
	})
}

// creatorSubscribersDialog lists the selected publisher's subscribers with a
// remove action.
func (a *App) creatorSubscribersDialog(open *ui.Signal[bool], subscribers *ui.Signal[[]network.PublisherSubscriber], loading *ui.Signal[bool], errMsg *ui.Signal[string], busy *ui.Signal[string], onRetry func(), onRemove func(accountID string)) {
	iui.Dialog(open, iui.DialogOptions{
		Title:      locales.PublisherSubscribers(),
		CloseLabel: locales.Close(),
		MaxWidth:   460,
		MaxHeight:  520,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(16), s.Gap(6))).Children(func() {
			ui.Dynamic(func() {
				switch {
				case loading.Get():
					iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 3})
				case errMsg.Get() != "":
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialWarning),
						Title: locales.FailedLoad(),
						Body:  errMsg.Get(),
						Action: func() {
							iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{Size: iui.SizeSmall, OnClick: onRetry})
						},
					})
				case len(subscribers.Get()) == 0:
					ui.Text(locales.DataEmpty()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.Dim), s.TextAlign(s.Center),
					))
				default:
					for _, sub := range subscribers.Get() {
						row := sub
						accountID := ""
						if row.Subscription.AccountID != nil {
							accountID = strings.TrimSpace(*row.Subscription.AccountID)
						}
						cell := ui.Row().Style(s.Of(
							s.Direction(s.Horizontal), s.Width(s.Fill), s.MinHeight(56),
							s.Padding(8, 10), s.Gap(10), s.Align(s.Center),
							s.Radius(iui.RadiusControl), s.Background(iui.CardBg),
						))
						cell.Children(func() {
							title := accountID
							handle := ""
							if row.Account != nil {
								title = row.Account.DisplayName()
								handle = "@" + strings.TrimPrefix(strings.TrimSpace(row.Account.Name), "@")
								name := title
								avatarURL := network.AccountPictureURL(a.session.server, row.Account)
								wrap := ui.Box().Style(s.Of(s.Width(32), s.Height(32), s.NoShrink(true)))
								wrap.Children(func() {
									remoteAvatar(name, avatarURL, iui.AvatarOptions{Size: iui.AvatarSm})
								})
							} else if row.Subscription.FollowerPublisher != nil {
								pub := row.Subscription.FollowerPublisher
								title = pub.DisplayName()
								handle = ""
								if n := strings.TrimSpace(pub.Name); n != "" {
									handle = "@" + strings.TrimPrefix(n, "@")
								}
								a.avatar(pub, 32)
							}
							ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
								ui.Text(title).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
									s.TextColor(iui.BaseContent), s.SingleLine(true),
								))
								if handle != "" {
									ui.Text(handle).Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
									))
								}
							})
							if accountID != "" {
								remove := ui.ButtonBase().Label(locales.PublisherRemoveSubscriber()).Style(s.Of(
									s.Width(34), s.Height(34), s.Radius(17), s.Align(s.Center), s.Justify(s.Center),
									s.Background(iui.Error.Alpha(0.10)),
									s.Hover(s.Background(iui.Error.Alpha(0.20))),
									iui.ButtonMotion,
								))
								if busy.Peek() == accountID {
									remove.Disabled(true)
								}
								remove.OnClick(func() { onRemove(accountID) })
								remove.Children(func() {
									iui.GlyphIcon(icons.MaterialDelete).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Error)))
								})
							}
						})
					}
				}
			})
		})
	})
}

// creatorFediverseDialog shows a publisher's ActivityPub actor state with the
// locked / discoverable switches.
func (a *App) creatorFediverseDialog(open *ui.Signal[bool], status *ui.Signal[*network.FediverseStatus], loading *ui.Signal[bool], errMsg *ui.Signal[string], saving *ui.Signal[bool], locked *ui.Signal[bool], discoverable *ui.Signal[bool], onRetry func(), onSave func(locked, discoverable bool)) {
	iui.Dialog(open, iui.DialogOptions{
		Title:      locales.PublisherFediverse(),
		CloseLabel: locales.Close(),
		MaxWidth:   460,
		MaxHeight:  560,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(16), s.Gap(10))).Children(func() {
			ui.Dynamic(func() {
				switch {
				case loading.Get():
					iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 2})
				case errMsg.Get() != "":
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialWarning),
						Title: locales.FailedLoad(),
						Body:  errMsg.Get(),
						Action: func() {
							iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{Size: iui.SizeSmall, OnClick: onRetry})
						},
					})
				case status.Get() == nil || !status.Get().Enabled:
					ui.Text(locales.PublisherFediverseDisabled()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.Dim), s.TextAlign(s.Center),
					))
				default:
					st := status.Get()
					card := ui.Column().Style(s.Of(
						s.Width(s.Fill), s.Padding(12, 14), s.Gap(4),
						s.Radius(iui.RadiusControl), s.Background(iui.CardBg),
					))
					card.Children(func() {
						ui.Text(locales.PublisherFediverseFollowerCount()).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
						))
						followers := locales.PublisherFediverseNoFollowers()
						if st.FollowerCount > 0 {
							followers = creatorCount(st.FollowerCount)
						}
						ui.Text(followers).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(18), s.FontWeight(s.Bold),
							s.TextColor(iui.BaseContent),
						))
						if st.Actor != nil && st.Actor.Actor != nil {
							ui.Text(locales.PublisherFediverseActorType() + " · " + creatorActorTypeLabel(st.Actor.Actor.ActorType)).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
							))
						}
					})
					a.creatorSwitchRow(locales.PublisherFediverseLocked(), locales.PublisherFediverseLockedHint(), locked, func() {
						onSave(locked.Peek(), discoverable.Peek())
					})
					a.creatorSwitchRow(locales.PublisherFediverseDiscoverable(), locales.PublisherFediverseDiscoverableHint(), discoverable, func() {
						onSave(locked.Peek(), discoverable.Peek())
					})
					if saving.Get() {
						ui.Text(locales.Processing()).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
						))
					}
				}
			})
		})
	})
}

// creatorSwitchRow renders a labeled switch row inside a creator dialog.
func (a *App) creatorSwitchRow(title, hint string, sig *ui.Signal[bool], onChange func()) {
	row := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(12, 14), s.Gap(10),
		s.Align(s.Start), s.Justify(s.SpaceBetween),
		s.Radius(iui.RadiusControl), s.Background(iui.CardBg),
	))
	row.Children(func() {
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			ui.Text(title).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
				s.TextColor(iui.BaseContent),
			))
			ui.Text(hint).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.LineHeight(1.4), s.TextColor(iui.Dim),
			))
		})
		sw := ui.Switch(sig, "")
		sw.Label(title)
		sw.OnChange(onChange)
	})
}

func creatorPermissionLabel(role int) string {
	switch {
	case role >= network.PublisherRoleOwner:
		return locales.PermissionOwner()
	case role >= network.PublisherRoleEditor:
		return locales.PermissionModerator()
	default:
		return locales.PermissionMember()
	}
}

func creatorActorTypeLabel(actorType string) string {
	switch actorType {
	case "Service":
		return locales.PublisherFediverseActorTypeService()
	case "Group":
		return locales.PublisherFediverseActorTypeGroup()
	case "Organization":
		return locales.PublisherFediverseActorTypeOrganization()
	case "Application":
		return locales.PublisherFediverseActorTypeApplication()
	default:
		return locales.PublisherFediverseActorTypePerson()
	}
}
