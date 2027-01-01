package app

import (
	"context"
	"strings"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// RelationshipSource optionally supplies the social graph: relationships,
// friend requests, account search, and every relationship mutation.
type RelationshipSource interface {
	ListRelationships(ctx context.Context, offset, take int) ([]network.Relationship, int, error)
	ListRelationshipRequests(ctx context.Context) ([]network.Relationship, error)
	SearchAccounts(ctx context.Context, query string, offset, take int) (network.AccountSearchPage, error)
	UpdateRelationship(ctx context.Context, accountID string, status int) error
	DeleteRelationship(ctx context.Context, accountID string) error
	SendFriendRequest(ctx context.Context, accountID string) error
	AcceptFriendRequest(ctx context.Context, accountID string) error
	DeclineFriendRequest(ctx context.Context, accountID string) error
	CancelFriendRequest(ctx context.Context, accountID string) error
	BlockAccount(ctx context.Context, accountID, expiresIn string, degradeTo *int) error
	UnblockAccount(ctx context.Context, accountID string) error
	MuteAccount(ctx context.Context, accountID, expiresIn string) error
	UnmuteAccount(ctx context.Context, accountID string) error
	AddCloseFriend(ctx context.Context, accountID string) error
	RemoveCloseFriend(ctx context.Context, accountID string) error
	UpdateRelationshipAlias(ctx context.Context, accountID string, alias *string) error
}

// relationshipStatusLabel names a relationship status the way Solian's tile
// badges do.
func relationshipStatusLabel(status int) string {
	switch {
	case status >= network.RelationshipCloseFriend:
		return locales.RelationshipStatusCloseFriend()
	case status >= network.RelationshipFriends:
		return locales.RelationshipStatusFriend()
	case status == network.RelationshipMuted:
		return locales.RelationshipStatusMuted()
	case status <= network.RelationshipBlocked:
		return locales.RelationshipStatusBlocked()
	}
	return ""
}

// relationshipOther returns the other party of a relationship for myID and
// which account ID to address mutations to.
func relationshipOther(rel network.Relationship, myID string) (*network.Account, string) {
	if myID != "" && rel.AccountID == myID {
		return rel.Related, rel.RelatedID
	}
	if rel.RelatedID == myID && rel.Account != nil {
		return rel.Account, rel.AccountID
	}
	if rel.Related != nil {
		return rel.Related, rel.RelatedID
	}
	if rel.Account != nil {
		return rel.Account, rel.AccountID
	}
	return nil, rel.RelatedID
}

func relationshipIsPending(rel network.Relationship, myID string) bool {
	return rel.Status == network.RelationshipPending && myID != "" && rel.RelatedID == myID
}

func relationshipIsWaiting(rel network.Relationship, myID string) bool {
	return rel.Status == network.RelationshipPending && myID != "" && rel.AccountID == myID
}

// relationshipsPage renders Solian's RelationshipScreen: add friend, friend
// requests, and the relationship list with its status actions.
func (a *App) relationshipsPage(wide func() bool) {
	c := ui.Current()
	src, hasSource := a.session.source.(RelationshipSource)
	authed := strings.TrimSpace(a.session.token) != "" || (hasSource && a.session.source != nil && isStubSource(a.session.source))
	canFetch := hasSource && authed

	loading := ui.NewSignal(canFetch)
	errMsg := ui.NewSignal("")
	list := ui.NewSignalFunc[[]network.Relationship](nil, nil)
	offset := ui.NewSignal(0)
	hasMore := ui.NewSignal(false)
	loadingMore := ui.NewSignal(false)
	requests := ui.NewSignalFunc[[]network.Relationship](nil, nil)
	requestsOpen := ui.NewSignal(false)
	addOpen := ui.NewSignal(false)
	searchQuery := ui.NewSignal("")
	searchResults := ui.NewSignalFunc[[]network.Account](nil, nil)
	searching := ui.NewSignal(false)
	searchErr := ui.NewSignal("")
	searchEmpty := ui.NewSignal(false)

	// Delete confirmation.
	deleteOpen := ui.NewSignal(false)
	deleteTarget := ui.NewSignalFunc[*network.Relationship](nil, nil)

	// Block/mute expiry picker.
	expiryOpen := ui.NewSignal(false)
	expiryKind := ui.NewSignal("block")
	expiryRel := ui.NewSignalFunc[*network.Relationship](nil, nil)

	// Alias editor.
	aliasOpen := ui.NewSignal(false)
	aliasRel := ui.NewSignalFunc[*network.Relationship](nil, nil)
	aliasValue := ui.NewSignal("")

	busy := ui.NewSignal(false)

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	myID := func() string {
		if me := a.session.me.Peek(); me != nil {
			return me.ID
		}
		return ""
	}

	loadList := func(off int, appendMode bool) {
		if !canFetch {
			return
		}
		if appendMode {
			if loadingMore.Peek() || !hasMore.Peek() {
				return
			}
			loadingMore.Set(true)
		}
		go func() {
			items, total, err := src.ListRelationships(ctx, off, 20)
			c.Post(func() {
				loading.Set(false)
				loadingMore.Set(false)
				if err != nil {
					if !appendMode {
						errMsg.Set(err.Error())
					}
					return
				}
				errMsg.Set("")
				if appendMode {
					next := append(append([]network.Relationship(nil), list.Peek()...), items...)
					list.Set(next)
				} else {
					list.Set(items)
				}
				offset.Set(off + len(items))
				more := len(items) == 20
				if total > 0 {
					more = off+len(items) < total
				}
				hasMore.Set(more)
			})
		}()
	}
	loadRequests := func() {
		if !canFetch {
			return
		}
		go func() {
			items, err := src.ListRelationshipRequests(ctx)
			if err != nil {
				return
			}
			c.Post(func() { requests.Set(items) })
		}()
	}
	refresh := func() {
		loadList(0, false)
		loadRequests()
	}

	if canFetch {
		loadList(0, false)
		loadRequests()
		if a.session.me.Peek() == nil {
			if cs, ok := a.session.source.(CurrentAccountSource); ok {
				go func() {
					if me, err := cs.GetCurrentAccount(ctx); err == nil && me.Name != "" {
						c.Post(func() {
							cp := me
							a.session.me.Set(&cp)
						})
					}
				}()
			}
		}
	}

	// Account search in the add-friend dialog.
	ui.Watch(searchQuery.Get, func(q, prev string) {
		if q == prev {
			return
		}
		q = strings.TrimSpace(q)
		searchEmpty.Set(false)
		if q == "" || !canFetch {
			searchResults.Set(nil)
			searching.Set(false)
			searchErr.Set("")
			return
		}
		searching.Set(true)
		go func(query string) {
			page, err := src.SearchAccounts(ctx, query, 0, 20)
			c.Post(func() {
				if strings.TrimSpace(searchQuery.Peek()) != query {
					return
				}
				searching.Set(false)
				if err != nil {
					searchErr.Set(err.Error())
					searchResults.Set(nil)
					return
				}
				searchErr.Set("")
				searchResults.Set(page.Accounts)
				searchEmpty.Set(len(page.Accounts) == 0)
			})
		}(q)
	})

	runMutation := func(fn func() error, onSuccess func()) {
		if !canFetch || busy.Peek() {
			return
		}
		busy.Set(true)
		go func() {
			err := fn()
			c.Post(func() {
				busy.Set(false)
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				if onSuccess != nil {
					onSuccess()
				}
				refresh()
			})
		}()
	}

	acceptRequest := func(rel network.Relationship) {
		other, targetID := relationshipOther(rel, myID())
		name := "@" + targetID
		if other != nil {
			name = "@" + other.Name
		}
		runMutation(func() error { return src.AcceptFriendRequest(ctx, targetID) }, func() {
			showSnackbar(c, locales.FriendRequestAccepted(name))
		})
	}
	declineRequest := func(rel network.Relationship) {
		other, targetID := relationshipOther(rel, myID())
		name := "@" + targetID
		if other != nil {
			name = "@" + other.Name
		}
		runMutation(func() error { return src.DeclineFriendRequest(ctx, targetID) }, func() {
			showSnackbar(c, locales.FriendRequestDeclined(name))
		})
	}
	cancelRequest := func(rel network.Relationship) {
		_, targetID := relationshipOther(rel, myID())
		runMutation(func() error { return src.CancelFriendRequest(ctx, targetID) }, nil)
	}
	toggleCloseFriend := func(rel network.Relationship) {
		_, targetID := relationshipOther(rel, myID())
		closeFriend := rel.Status >= network.RelationshipCloseFriend
		runMutation(func() error {
			if closeFriend {
				return src.RemoveCloseFriend(ctx, targetID)
			}
			return src.AddCloseFriend(ctx, targetID)
		}, func() {
			if closeFriend {
				showSnackbar(c, locales.CloseFriendRemoved())
			} else {
				showSnackbar(c, locales.CloseFriendAdded())
			}
		})
	}
	unblock := func(rel network.Relationship) {
		_, targetID := relationshipOther(rel, myID())
		runMutation(func() error { return src.UpdateRelationship(ctx, targetID, network.RelationshipFriends) }, nil)
	}
	unmute := func(rel network.Relationship) {
		_, targetID := relationshipOther(rel, myID())
		runMutation(func() error { return src.UnmuteAccount(ctx, targetID) }, func() {
			showSnackbar(c, locales.UserUnmuted())
		})
	}
	doBlock := func(rel network.Relationship, expiresIn string) {
		_, targetID := relationshipOther(rel, myID())
		var degrade *int
		if expiresIn != "" {
			v := network.RelationshipMuted
			degrade = &v
		}
		runMutation(func() error { return src.BlockAccount(ctx, targetID, expiresIn, degrade) }, func() {
			showSnackbar(c, locales.UserBlocked())
		})
	}
	doMute := func(rel network.Relationship, expiresIn string) {
		_, targetID := relationshipOther(rel, myID())
		runMutation(func() error { return src.MuteAccount(ctx, targetID, expiresIn) }, func() {
			showSnackbar(c, locales.UserMuted())
		})
	}
	doDelete := func(rel network.Relationship) {
		_, targetID := relationshipOther(rel, myID())
		runMutation(func() error { return src.DeleteRelationship(ctx, targetID) }, func() {
			showSnackbar(c, locales.RelationshipDeleted())
		})
	}
	saveAlias := func(rel network.Relationship, value string) {
		_, targetID := relationshipOther(rel, myID())
		trimmed := strings.TrimSpace(value)
		var alias *string
		if trimmed != "" {
			alias = &trimmed
		}
		runMutation(func() error { return src.UpdateRelationshipAlias(ctx, targetID, alias) }, func() {
			if alias != nil {
				showSnackbar(c, locales.AliasUpdated())
			} else {
				showSnackbar(c, locales.AliasCleared())
			}
		})
	}
	sendFriendRequest := func(acc network.Account) {
		target := acc.DisplayName()
		runMutation(func() error { return src.SendFriendRequest(ctx, acc.ID) }, func() {
			showSnackbar(c, locales.FriendRequestSent("@"+acc.Name))
			addOpen.Set(false)
		})
		_ = target
	}

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(locales.RelationshipsTitle(), iui.GlyphIcon(icons.MaterialGroup), nil)

		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			feedColumn(func() {
				if !canFetch {
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialGroup),
						Title: locales.SignIn(),
						Body:  locales.RelationshipsSignInBody(),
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
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(4, 0, 28, 0), s.Gap(0))).Children(func() {
						// Add friend row.
						a.relationshipActionRow(iui.GlyphIcon(icons.MaterialPersonAdd), locales.AddFriend(), locales.AddFriendHint(), func() {
							searchQuery.Set("")
							searchResults.Set(nil)
							searchEmpty.Set(false)
							addOpen.Set(true)
						})
						// Friend requests row when pending.
						ui.Dynamic(func() {
							n := len(requests.Get())
							if n == 0 {
								return
							}
							a.relationshipActionRow(iui.GlyphIcon(icons.MaterialSend), locales.FriendRequests(), locales.FriendRequestsHint(n), func() {
								requestsOpen.Set(true)
							})
						})
						ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(1), s.Background(iui.LineSoft), s.Margin(4, 0)))

						ui.Dynamic(func() {
							if loading.Get() {
								iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 4})
								return
							}
							if msg := errMsg.Get(); msg != "" {
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialWarning),
									Title: locales.FailedLoad(),
									Body:  msg,
									Action: func() {
										iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
											Size:    iui.SizeSmall,
											OnClick: func() { loadList(0, false) },
										})
									},
								})
								return
							}
							items := list.Get()
							if len(items) == 0 {
								ui.Box().Style(s.Of(s.Width(s.Fill), s.PaddingTop(24))).Children(func() {
									iui.EmptyState(iui.EmptyStateOptions{
										Icon:  iui.GlyphIcon(icons.MaterialGroup),
										Title: locales.NoRelationships(),
									})
								})
								return
							}
							ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(2))).Children(func() {
								for i := range items {
									rel := items[i]
									a.relationshipRow(rel, myID(), &relationshipRowActions{
										onAccept:      func() { acceptRequest(rel) },
										onDecline:     func() { declineRequest(rel) },
										onCancel:      func() { cancelRequest(rel) },
										onToggleClose: func() { toggleCloseFriend(rel) },
										onBlock: func() {
											expiryKind.Set("block")
											expiryRel.Set(&rel)
											expiryOpen.Set(true)
										},
										onUnblock: func() { unblock(rel) },
										onMute: func() {
											expiryKind.Set("mute")
											expiryRel.Set(&rel)
											expiryOpen.Set(true)
										},
										onUnmute: func() { unmute(rel) },
										onAlias: func() {
											aliasRel.Set(&rel)
											aliasValue.Set("")
											if rel.Alias != nil {
												aliasValue.Set(*rel.Alias)
											}
											aliasOpen.Set(true)
										},
										onDelete: func() {
											deleteTarget.Set(&rel)
											deleteOpen.Set(true)
										},
									})
								}
							})
							if hasMore.Get() {
								ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.PaddingTop(12))).Children(func() {
									btn := iui.Button(locales.LoadMore(), iui.ButtonOptions{
										Size:     iui.SizeSmall,
										Disabled: loadingMore.Get(),
									})
									btn.OnClick(func() { loadList(offset.Peek(), true) })
								})
							}
						})
					})
				})
				sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
			})
		})
	})

	// Add friend dialog: search accounts, tap to send a request.
	iui.Dialog(addOpen, iui.DialogOptions{
		Title:      locales.AddFriend(),
		CloseLabel: locales.Close(),
		MaxWidth:   480,
		Height:     520,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(12, 16, 16, 16), s.Gap(10))).Children(func() {
			se := iui.SearchField(searchQuery, iui.SearchOptions{
				Placeholder: locales.SearchAccountsPlaceholder(),
				Label:       locales.SearchAccounts(),
				ClearLabel:  locales.ClearSearch(),
			})
			se.Style(s.Of(s.Width(s.Fill)))
			ui.Dynamic(func() {
				switch {
				case searching.Get():
					iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 3})
				case searchErr.Get() != "":
					ui.Text(searchErr.Get()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Error),
					))
				case searchEmpty.Get():
					ui.Text(locales.NoAccountsFound()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Faint), s.PaddingTop(12),
					))
				default:
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(2))).Children(func() {
						for i := range searchResults.Get() {
							acc := searchResults.Get()[i]
							btn := ui.ButtonBase().Label(acc.DisplayName()).Style(s.Of(
								s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
								s.Gap(12), s.Padding(10, 12), s.Radius(iui.RadiusControl),
								s.Background(s.Transparent),
								s.Hover(s.Background(iui.CardBgHover)),
								cardMotion,
							))
							btn.OnClick(func() { sendFriendRequest(acc) })
							btn.Children(func() {
								av := ui.Box().Style(s.Of(s.Width(36), s.Height(36), s.NoShrink(true)))
								av.Children(func() {
									remoteAvatar(acc.Name, network.AccountPictureURL(a.session.server, &acc), iui.AvatarOptions{Size: iui.AvatarSm})
								})
								ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(1))).Children(func() {
									ui.Text(acc.DisplayName()).Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
										s.TextColor(iui.BaseContent), s.SingleLine(true),
									))
									ui.Text("@" + acc.Name).Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
									))
								})
								iui.GlyphIcon(icons.MaterialPersonAdd).Element(18).Style(s.Of(
									s.Width(18), s.Height(18), s.TextColor(iui.Primary), s.NoShrink(true),
								))
							})
						}
					})
				}
			})
		})
	})

	// Friend requests dialog.
	iui.Dialog(requestsOpen, iui.DialogOptions{
		Title:      locales.FriendRequests(),
		CloseLabel: locales.Close(),
		MaxWidth:   480,
		Height:     520,
	}, func() {
		ui.Dynamic(func() {
			items := requests.Get()
			if len(items) == 0 {
				ui.Box().Style(s.Of(s.Width(s.Fill), s.Padding(24))).Children(func() {
					ui.Text(locales.FriendRequestsEmpty()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.Dim), s.Align(s.Center),
					))
				})
				return
			}
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(8, 8, 16, 8), s.Gap(2))).Children(func() {
				for i := range items {
					rel := items[i]
					a.relationshipRow(rel, myID(), &relationshipRowActions{
						onAccept:  func() { acceptRequest(rel) },
						onDecline: func() { declineRequest(rel) },
						onCancel:  func() { cancelRequest(rel) },
					})
				}
			})
		})
	})

	// Block / mute duration picker.
	ui.Dynamic(func() {
		title := locales.BlockUser()
		if expiryKind.Get() == "mute" {
			title = locales.MuteUser()
		}
		iui.Dialog(expiryOpen, iui.DialogOptions{
			Title:      title,
			CloseLabel: locales.Close(),
			MaxWidth:   400,
		}, func() {
			ui.Dynamic(func() {
				rel := expiryRel.Get()
				if rel == nil {
					return
				}
				kind := expiryKind.Get()
				isMute := kind == "mute"
				muted := rel.Status == network.RelationshipMuted
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(6, 8, 12, 8), s.Gap(2))).Children(func() {
					if isMute && muted {
						a.expiryOption(iui.GlyphIcon(icons.MaterialNotifications), locales.UnmuteUser(), "", func() {
							expiryOpen.Set(false)
							unmute(*rel)
						})
					}
					durations := []struct {
						label string
						value string
					}{
						{locales.Duration30Minutes(), "30m"},
						{locales.Duration1Hour(), "1h"},
						{locales.Duration24Hours(), "24h"},
						{locales.Duration7Days(), "7d"},
						{locales.Duration30Days(), "30d"},
						{locales.Permanent(), ""},
					}
					for _, d := range durations {
						opt := d
						a.expiryOption(iui.GlyphIcon(icons.MaterialSchedule), opt.label, "", func() {
							expiryOpen.Set(false)
							if isMute {
								doMute(*rel, opt.value)
							} else {
								doBlock(*rel, opt.value)
							}
						})
					}
				})
			})
		})
	})

	// Alias editor.
	iui.Dialog(aliasOpen, iui.DialogOptions{
		Title:      locales.SetAlias(),
		CloseLabel: locales.Close(),
		MaxWidth:   420,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(14, 18, 18, 18), s.Gap(12))).Children(func() {
			iui.TextField(aliasValue, iui.FieldOptions{
				Label:       locales.Alias(),
				Placeholder: locales.AliasHint(),
			})
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Justify(s.End), s.Gap(8),
			)).Children(func() {
				if rel := aliasRel.Get(); rel != nil && rel.Alias != nil && strings.TrimSpace(*rel.Alias) != "" {
					iui.Button(locales.ClearAlias(), iui.ButtonOptions{
						Size: iui.SizeSmall,
						OnClick: func() {
							aliasOpen.Set(false)
							saveAlias(*rel, "")
						},
					})
				}
				iui.ButtonPrimary(locales.Save(), iui.ButtonOptions{
					Size: iui.SizeSmall,
					OnClick: func() {
						rel := aliasRel.Get()
						aliasOpen.Set(false)
						if rel != nil {
							saveAlias(*rel, aliasValue.Peek())
						}
					},
				})
			})
		})
	})

	// Delete confirmation.
	ui.Dynamic(func() {
		rel := deleteTarget.Get()
		body := ""
		if rel != nil {
			if other, _ := relationshipOther(*rel, myID()); other != nil {
				body = locales.ForgotRelationshipConfirm("@" + other.Name)
			} else {
				body = locales.ForgotRelationshipConfirm("")
			}
		}
		iui.ConfirmAction(deleteOpen, iui.ConfirmOptions{
			Title:       locales.ForgotRelationship(),
			Body:        body,
			Action:      locales.ForgotRelationship(),
			CancelLabel: locales.Cancel(),
			Tone:        iui.ToneDanger,
			OnConfirm: func() {
				deleteOpen.Set(false)
				if target := deleteTarget.Peek(); target != nil {
					doDelete(*target)
				}
			},
			OnCancel: func() { deleteOpen.Set(false) },
		})
	})
}

// relationshipActionRow is one top-level action row (Add friend / Friend
// requests), matching Solian's ListTile rows.
func (a *App) relationshipActionRow(icon iui.Icon, title, subtitle string, onClick func()) {
	btn := ui.ButtonBase().Label(title).Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(14),
		s.Padding(12, 16), s.Radius(iui.RadiusControl), s.Background(s.Transparent),
		s.Hover(s.Background(iui.CardBgHover)),
		s.Pressed(s.Background(iui.PillBg)),
		cardMotion,
	))
	btn.OnClick(onClick)
	btn.Children(func() {
		icon.Element(22).Style(s.Of(s.Width(22), s.Height(22), s.TextColor(iui.BaseContent), s.NoShrink(true)))
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			ui.Text(title).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(14.5), s.FontWeight(s.Medium), s.TextColor(iui.BaseContent),
			))
			if subtitle != "" {
				ui.Text(subtitle).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim),
				))
			}
		})
	})
}

func (a *App) expiryOption(icon iui.Icon, label, subtitle string, onClick func()) {
	btn := ui.ButtonBase().Label(label).Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(14),
		s.Padding(12, 14), s.Radius(iui.RadiusControl), s.Background(s.Transparent),
		s.Hover(s.Background(iui.CardBgHover)),
	))
	btn.OnClick(onClick)
	btn.Children(func() {
		icon.Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.BaseContent), s.NoShrink(true)))
		ui.Text(label).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(14), s.TextColor(iui.BaseContent), s.Grow(1),
		))
	})
}

type relationshipRowActions struct {
	onAccept      func()
	onDecline     func()
	onCancel      func()
	onToggleClose func()
	onBlock       func()
	onUnblock     func()
	onMute        func()
	onUnmute      func()
	onAlias       func()
	onDelete      func()
}

// relationshipRow renders one relationship tile with its status badges and
// trailing actions.
func (a *App) relationshipRow(rel network.Relationship, myID string, act *relationshipRowActions) {
	acc, _ := relationshipOther(rel, myID)
	name := ""
	accName := ""
	if acc != nil {
		name = acc.DisplayName()
		accName = acc.Name
	}
	if name == "" {
		name = rel.RelatedID
	}
	isPending := relationshipIsPending(rel, myID)
	isWaiting := relationshipIsWaiting(rel, myID)

	row := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(12),
		s.Padding(10, 12), s.Radius(iui.RadiusControl), s.Background(s.Transparent),
	))
	row.Children(func() {
		av := ui.Box().Style(s.Of(s.Width(44), s.Height(44), s.NoShrink(true)))
		av.Children(func() {
			url := ""
			if acc != nil {
				url = network.AccountPictureURL(a.session.server, acc)
			}
			remoteAvatar(name, url, iui.AvatarOptions{Size: iui.AvatarMd})
		})
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(3))).Children(func() {
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.GapX(6), s.GapY(4),
			)).Children(func() {
				ui.Text(name).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14.5), s.FontWeight(s.Semibold),
					s.TextColor(iui.BaseContent), s.SingleLine(true),
				))
				if label := relationshipStatusLabel(rel.Status); label != "" && rel.Status != network.RelationshipPending {
					a.relationshipStatusBadge(label, rel.Status)
				}
				if isPending {
					a.relationshipStatusBadge(locales.PendingRequest(), network.RelationshipPending)
				} else if isWaiting {
					a.relationshipStatusBadge(locales.WaitingRequest(), -1)
				}
				if rel.ExpiredAt != nil {
					a.relationshipStatusBadge(locales.RequestExpiredIn(absoluteTime(c0Locale(), *rel.ExpiredAt)), 99)
				}
			})
			subtitle := "@" + accName
			if accName == "" {
				subtitle = ""
			}
			if rel.Alias != nil && strings.TrimSpace(*rel.Alias) != "" {
				subtitle = *rel.Alias + " (@" + accName + ")"
			}
			if subtitle != "" {
				ui.Text(subtitle).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim), s.SingleLine(true),
				))
			}
		})

		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2), s.NoShrink(true))).Children(func() {
			switch {
			case isPending:
				if act.onAccept != nil {
					headerIcon(locales.AcceptRequest(), iui.GlyphIcon(icons.MaterialCheck), act.onAccept)
				}
				if act.onDecline != nil {
					headerIcon(locales.DeclineRequest(), iui.GlyphIcon(icons.MaterialClose), act.onDecline)
				}
			case isWaiting:
				if act.onCancel != nil {
					headerIcon(locales.CancelRequest(), iui.GlyphIcon(icons.MaterialClose), act.onCancel)
				}
			default:
				if act != nil && (act.onToggleClose != nil || act.onBlock != nil || act.onUnblock != nil || act.onMute != nil || act.onAlias != nil || act.onDelete != nil) {
					more := ui.ButtonBase().Label(locales.More()).Style(s.Of(
						s.Width(36), s.Height(36), s.Radius(18), s.Align(s.Center), s.Justify(s.Center),
						s.Background(s.Transparent), s.Hover(s.Background(iui.PillBg)),
						iui.ButtonMotion,
					))
					more.Menu(func(m *ui.Menu) {
						if rel.Status >= network.RelationshipFriends && act.onToggleClose != nil {
							label := locales.AddCloseFriend()
							if rel.Status >= network.RelationshipCloseFriend {
								label = locales.RemoveCloseFriend()
							}
							m.Item(label).OnClick(act.onToggleClose)
						}
						if rel.Status > network.RelationshipBlocked && act.onBlock != nil {
							m.Item(locales.BlockUser()).OnClick(act.onBlock)
						} else if rel.Status <= network.RelationshipBlocked && act.onUnblock != nil {
							m.Item(locales.UnblockUser()).OnClick(act.onUnblock)
						}
						if rel.Status == network.RelationshipMuted {
							if act.onUnmute != nil {
								m.Item(locales.UnmuteUser()).OnClick(act.onUnmute)
							}
						}
						if act.onMute != nil {
							label := locales.MuteUser()
							if rel.Status == network.RelationshipMuted {
								label = locales.UpdateMuteDuration()
							}
							m.Item(label).OnClick(act.onMute)
						}
						if act.onAlias != nil {
							m.Item(locales.SetAlias()).OnClick(act.onAlias)
						}
						if act.onDelete != nil {
							m.Separator()
							m.Item(locales.ForgotRelationship()).OnClick(act.onDelete)
						}
					})
					more.Children(func() {
						iui.GlyphIcon(icons.MaterialMoreVert).Element(20).Style(s.Of(
							s.Width(20), s.Height(20), s.TextColor(iui.Dim),
						))
					})
				}
			}
		})
	})
}

func (a *App) relationshipStatusBadge(label string, status int) {
	ink := iui.Primary
	bg := iui.Primary.Alpha(0.14)
	switch {
	case status >= network.RelationshipCloseFriend:
		ink = iui.Accent
		bg = iui.Accent.Alpha(0.16)
	case status == network.RelationshipMuted:
		ink = iui.Dim
		bg = iui.Base300
	case status <= network.RelationshipBlocked:
		ink = iui.Error
		bg = iui.Error.Alpha(0.14)
	case status == -1:
		ink = iui.Secondary
		bg = iui.Secondary.Alpha(0.14)
	case status == 99:
		ink = iui.Warning
		bg = iui.Warning.Alpha(0.14)
	case status == network.RelationshipPending:
		ink = iui.Primary
		bg = iui.Primary.Alpha(0.14)
	}
	ui.Text(label).Style(s.Of(
		s.Font(iui.FontSans), s.FontSize(10.5), s.FontWeight(s.Bold),
		s.TextColor(ink), s.Padding(2, 6), s.Radius(5), s.Background(bg),
		s.NoShrink(true),
	))
}
