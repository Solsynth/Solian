package ui

import (
	"fmt"
	"strconv"
	"strings"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
	"src.solsynth.dev/islandui/iuf/ui/netimage"
)

func serviceEventLabel(eventType string) string {
	switch eventType {
	case "profile.updated":
		return locales.TimelineEventProfileUpdated()
	case "name.changed":
		return locales.TimelineEventNameChanged()
	case "scrobble.created":
		return locales.TimelineEventScrobbleCreated()
	case "realm.created":
		return locales.TimelineEventRealmCreated()
	case "realm.joined":
		return locales.TimelineEventRealmJoined()
	case "work.reviewed":
		return locales.TimelineEventWorkReviewed()
	case "work.review_deleted":
		return locales.TimelineEventWorkReviewDeleted()
	case "work.status_updated":
		return locales.TimelineEventWorkStatusUpdated()
	case "work.favorite_added":
		return locales.TimelineEventWorkFavoriteAdded()
	case "work.favorite_removed":
		return locales.TimelineEventWorkFavoriteRemoved()
	default:
		return locales.TimelineEventGeneric()
	}
}

func serviceEventIcon(eventType, workStatus string) iui.Icon {
	switch eventType {
	case "profile.updated":
		return iui.GlyphIcon(icons.MaterialEdit)
	case "name.changed":
		return iui.GlyphIcon(icons.MaterialBadge)
	case "scrobble.created":
		return iui.GlyphIcon(icons.MaterialMusicNote)
	case "realm.created", "realm.joined":
		return iui.GlyphIcon(icons.MaterialGroupAdd)
	case "work.reviewed":
		return iui.FilledGlyphIcon(icons.MaterialStar)
	case "work.review_deleted":
		return iui.GlyphIcon(icons.MaterialRateReview)
	case "work.status_updated":
		if workStatus != "" {
			return workStatusIcon(workStatus)
		}
		return iui.FilledGlyphIcon(icons.MaterialBookmarkAdded)
	case "work.favorite_added":
		return iui.FilledGlyphIcon(icons.MaterialFavorite)
	case "work.favorite_removed":
		return iui.GlyphIcon(icons.MaterialHeartBroken)
	default:
		return iui.GlyphIcon(icons.MaterialBolt)
	}
}

func serviceEventAccentColor(eventType, workStatus string) s.Color {
	switch eventType {
	case "profile.updated", "name.changed":
		return iui.Secondary
	case "scrobble.created":
		return iui.Success
	case "realm.created", "realm.joined":
		return iui.Accent
	case "work.reviewed":
		return iui.Warning
	case "work.review_deleted":
		return iui.Faint
	case "work.status_updated":
		if workStatus != "" {
			return workStatusColor(workStatus)
		}
		return iui.Primary
	case "work.favorite_added":
		return iui.Error
	case "work.favorite_removed":
		return iui.Faint
	default:
		return iui.Primary
	}
}

func workStatusLabel(status string) string {
	switch status {
	case "plan_to_watch":
		return locales.WorkStatusPlanToWatch()
	case "watching":
		return locales.WorkStatusWatching()
	case "completed":
		return locales.WorkStatusCompleted()
	case "on_hold":
		return locales.WorkStatusOnHold()
	case "dropped":
		return locales.WorkStatusDropped()
	default:
		return ""
	}
}

func workStatusIcon(status string) iui.Icon {
	switch status {
	case "watching":
		return iui.FilledGlyphIcon(icons.MaterialPlayCircle)
	case "plan_to_watch":
		return iui.FilledGlyphIcon(icons.MaterialBookmarkAdded)
	case "completed":
		return iui.FilledGlyphIcon(icons.MaterialCheckCircle)
	case "on_hold":
		return iui.FilledGlyphIcon(icons.MaterialPauseCircle)
	case "dropped":
		return iui.GlyphIcon(icons.MaterialCancel)
	default:
		return iui.GlyphIcon(icons.MaterialQuestionMark)
	}
}

func workStatusColor(status string) s.Color {
	switch status {
	case "watching":
		return iui.Primary
	case "plan_to_watch":
		return iui.Secondary
	case "completed":
		return iui.Success
	case "on_hold":
		return iui.Warning
	case "dropped":
		return iui.Error
	default:
		return iui.Faint
	}
}

func workDomainLabel(domain string) string {
	switch domain {
	case "music":
		return locales.PulsarDomainMusic()
	case "gaming":
		return locales.PulsarDomainGaming()
	case "video":
		return locales.PulsarDomainVideo()
	case "anime":
		return locales.PulsarDomainAnime()
	case "book":
		return locales.PulsarDomainBook()
	case "literature":
		return locales.PulsarDomainLiterature()
	case "":
		return ""
	default:
		return locales.PulsarDomainCustom()
	}
}

func workDomainIcon(domain string) iui.Icon {
	switch domain {
	case "music":
		return iui.GlyphIcon(icons.MaterialMusicNote)
	case "gaming":
		return iui.GlyphIcon(icons.MaterialSportsEsports)
	case "video":
		return iui.GlyphIcon(icons.MaterialMovie)
	case "anime":
		return iui.GlyphIcon(icons.MaterialLiveTv)
	case "book":
		return iui.GlyphIcon(icons.MaterialMenuBook)
	case "literature":
		return iui.GlyphIcon(icons.MaterialAutoStories)
	default:
		return iui.GlyphIcon(icons.MaterialPodcasts)
	}
}

// serviceDetail is the data needed to draw one embedded work or realm card.
// Cards are built inside the parent's Children closure so they attach to the
// right element.
type serviceDetail struct {
	kind      string
	eventType string
	payload   servicePayload
}

func serviceDetails(svc *timelineServiceEvent) []serviceDetail {
	details := make([]serviceDetail, 0, len(svc.bundled))
	for _, sub := range svc.bundled {
		subType := strings.TrimSpace(sub.EventType)
		if subType == "" {
			subType = svc.eventType
		}
		payload := sub.Payload
		switch subType {
		case "work.reviewed", "work.review_deleted", "work.status_updated",
			"work.favorite_added", "work.favorite_removed":
			if strings.TrimSpace(payload.WorkTitle) != "" {
				details = append(details, serviceDetail{kind: "work", eventType: subType, payload: payload})
			}
		case "realm.created", "realm.joined":
			if strings.TrimSpace(payload.Slug) != "" {
				details = append(details, serviceDetail{kind: "realm", eventType: subType, payload: payload})
			}
		}
	}
	return details
}

func (t *timeline) serviceEventCard(svc *timelineServiceEvent) {
	now := ui.Current().Now()
	accountSig := t.accountLookupSignal(svc.accountID)
	payload := svc.payload
	color := serviceEventAccentColor(svc.eventType, payload.Status)
	icon := serviceEventIcon(svc.eventType, payload.Status)
	label := serviceEventLabel(svc.eventType)
	details := serviceDetails(svc)
	extra := svc.totalCount() - 1
	card := timelineEventCard()
	card.Role(ui.RoleArticle).Label(label)
	card.Children(func() {
		header := func() {
			account := t.resolveAccount(svc.accountID, nil)
			if accountSig != nil {
				if fetched := accountSig.Get(); fetched != nil {
					account = fetched
				}
			}
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(10),
			)).Children(func() {
				t.avatarWithOverlay(account, 36, icon, color, icon)
				ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(4), s.MinWidth(0),
					)).Children(func() {
						if account != nil {
							t.accountNameEl(account)
						} else {
							ui.Text("…").Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(14), s.TextColor(iui.Faint),
							))
						}
						timelineDot()
						timelineTimeEl(now, svc.event.CreatedAt)
					})
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(6),
					)).Children(func() {
						ui.Text(label).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Dim), s.SingleLine(true),
						))
						if extra > 0 {
							badge := ui.Box().Style(s.Of(
								s.Padding(1, 6), s.Radius(iui.RadiusCapsule),
								s.Background(color.Alpha(0.14)),
							))
							badge.Children(func() {
								ui.Text("+" + strconv.Itoa(extra)).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(color),
								))
							})
						}
						if len(details) == 0 && svc.eventType == "work.status_updated" {
							if statusLabel := workStatusLabel(payload.Status); statusLabel != "" {
								t.workStatusPill(payload.Status, statusLabel)
							}
						}
					})
				})
			})
		}
		if accountSig != nil {
			ui.Dynamic(header)
		} else {
			header()
		}
		if len(details) == 1 {
			t.serviceDetailEl(details[0])
		} else if len(details) > 1 {
			iui.HScroll(iui.HScrollOptions{
				Gap:       10,
				PaddingX:  0,
				PaddingY:  2,
				Align:     s.Start,
				Extent:    28,
				Step:      302,
				Color:     iui.CardBg,
				PrevLabel: locales.ScrollFeaturedPrev(),
				NextLabel: locales.ScrollFeaturedNext(),
				Content: func() {
					for _, detail := range details {
						detail := detail
						ui.Box().Style(s.Of(s.Width(292), s.NoShrink(true))).Children(func() {
							t.serviceDetailEl(detail)
						})
					}
				},
			})
		}
	})
}

func (t *timeline) serviceDetailEl(detail serviceDetail) {
	switch detail.kind {
	case "work":
		t.workEventCard(detail.eventType, detail.payload)
	case "realm":
		t.realmEventCard(detail.payload)
	}
}

func (t *timeline) workEventCard(eventType string, payload servicePayload) {
	catalogID := strings.TrimSpace(payload.CatalogID)
	var card ui.Element
	if catalogID != "" {
		btn := ui.ButtonBase().Label(payload.WorkTitle).Style(s.Of(
			s.Direction(s.Vertical), s.Align(s.Stretch),
			s.Width(s.Fill), s.Padding(12), s.Gap(8),
			s.Radius(iui.RadiusInput), s.Background(iui.Base100),
			s.Hover(s.Background(iui.CardBgHover)), cardMotion,
		))
		btn.OnClick(func() { t.owner.openPulsarWork(catalogID) })
		card = btn
	} else {
		card = ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Padding(12), s.Gap(8),
			s.Radius(iui.RadiusInput), s.Background(iui.Base100),
		))
	}
	card.Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(10),
		)).Children(func() {
			cover := ui.Box().Style(s.Of(
				s.Width(46), s.Height(64), s.NoShrink(true), s.Radius(iui.RadiusMark),
				s.Background(iui.Base300), s.Overflow(s.Clip), s.Align(s.Center), s.Justify(s.Center),
			))
			if url := strings.TrimSpace(payload.WorkArtworkURL); url != "" {
				cover.Children(func() {
					img := netimage.Image(url, netimage.Options{
						Placeholder: iui.Base300, Fit: ui.Cover, MaxSide: 160,
					})
					img.Style(s.Of(s.Width(s.Fill), s.Height(s.Fill)))
				})
			} else {
				cover.Children(func() {
					workDomainIcon(payload.WorkDomain).Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.Dim)))
				})
			}
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(3))).Children(func() {
				ui.Text(payload.WorkTitle).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
					s.TextColor(iui.BaseContent), s.MaxLines(2),
				))
				var parts []string
				if domain := workDomainLabel(payload.WorkDomain); domain != "" {
					parts = append(parts, domain)
				}
				if sub := strings.TrimSpace(payload.WorkSubtitle); sub != "" {
					parts = append(parts, sub)
				}
				if len(parts) > 0 {
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.MinWidth(0),
					)).Children(func() {
						workDomainIcon(payload.WorkDomain).Element(13).Style(s.Of(s.Width(13), s.Height(13), s.TextColor(iui.Dim)))
						ui.Text(strings.Join(parts, " · ")).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
						))
					})
				}
				if eventType == "work.reviewed" && int(payload.Rating) > 0 {
					t.ratingPill(int(payload.Rating))
				} else if eventType == "work.status_updated" {
					if statusLabel := workStatusLabel(payload.Status); statusLabel != "" {
						t.workStatusPill(payload.Status, statusLabel)
					}
				}
			})
			if catalogID != "" {
				iui.GlyphIcon(icons.MaterialChevronRight).Element(18).Style(s.Of(
					s.Width(18), s.Height(18), s.TextColor(iui.Faint), s.NoShrink(true),
				))
			}
		})
		if body := strings.TrimSpace(payload.Body); body != "" && eventType == "work.reviewed" {
			ui.Text(body).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12.5), s.LineHeight(1.45),
				s.TextColor(iui.Dim), s.MaxLines(3),
			))
		}
	})
}

func (t *timeline) ratingPill(rating int) {
	pill := ui.Box().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fit), s.Align(s.Center), s.Gap(3),
		s.Padding(2, 8), s.Radius(iui.RadiusCapsule),
		s.Background(iui.Warning.Alpha(0.14)),
	))
	pill.Children(func() {
		iui.FilledGlyphIcon(icons.MaterialStar).Element(13).Style(s.Of(s.Width(13), s.Height(13), s.TextColor(iui.Warning)))
		ui.Text(fmt.Sprintf("%d/10", rating)).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(iui.Warning),
		))
	})
}

func (t *timeline) workStatusPill(status, label string) {
	color := workStatusColor(status)
	pill := ui.Box().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fit), s.Align(s.Center), s.Gap(4),
		s.Padding(2, 8), s.Radius(iui.RadiusCapsule),
		s.Background(color.Alpha(0.14)),
	))
	pill.Children(func() {
		workStatusIcon(status).Element(13).Style(s.Of(s.Width(13), s.Height(13), s.TextColor(color)))
		ui.Text(label).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(color),
		))
	})
}

func realmFromServicePayload(payload servicePayload, fetched *network.Realm) network.Realm {
	realm := network.Realm{
		ID:   strings.TrimSpace(payload.RealmID),
		Slug: strings.TrimSpace(payload.Slug),
		Name: strings.TrimSpace(payload.Name),
	}
	if fetched != nil {
		if id := strings.TrimSpace(fetched.ID); id != "" {
			realm.ID = id
		}
		if slug := strings.TrimSpace(fetched.Slug); slug != "" {
			realm.Slug = slug
		}
		if name := strings.TrimSpace(fetched.Name); name != "" {
			realm.Name = name
		}
		realm.Description = fetched.Description
		realm.IsCommunity = fetched.IsCommunity
		realm.IsPublic = fetched.IsPublic
		realm.Picture = fetched.Picture
		realm.Background = fetched.Background
		if accountID := strings.TrimSpace(fetched.AccountID); accountID != "" {
			realm.AccountID = accountID
		}
		realm.BoostPoints = fetched.BoostPoints
		realm.BoostLevel = fetched.BoostLevel
	}
	if realm.Name == "" {
		realm.Name = realm.Slug
	}
	return realm
}

func (t *timeline) realmEventCard(payload servicePayload) {
	slug := strings.TrimSpace(payload.Slug)
	realmSig := t.realmLookupSignal(slug)
	render := func() {
		var fetched *network.Realm
		if realmSig != nil {
			fetched = realmSig.Get()
		}
		realm := realmFromServicePayload(payload, fetched)
		name := realm.DisplayName()
		if name == "" {
			name = "…"
		}
		handle := strings.TrimSpace(realm.Slug)
		card := ui.ButtonBase().Label(name).Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Start),
			s.Gap(10), s.Padding(12), s.Radius(iui.RadiusInput),
			s.Background(iui.Base100), s.Hover(s.Background(iui.CardBgHover)),
			cardMotion,
		))
		card.OnClick(func() { t.owner.openRealm(realm) })
		card.Children(func() {
			avatar := ui.Box().Style(s.Of(
				s.Width(40), s.Height(40), s.NoShrink(true), s.Radius(20), s.Overflow(s.Clip),
				s.Background(iui.Primary.Alpha(0.12)), s.Align(s.Center), s.Justify(s.Center),
			))
			if picURL := network.RealmPictureURL(t.owner.session.Server, &realm); picURL != "" {
				avatar.Children(func() {
					remoteAvatar(name, picURL, iui.AvatarOptions{Size: iui.AvatarMd, Blurhash: network.RealmPictureBlurHash(&realm)})
				})
			} else {
				avatar.Children(func() {
					iui.GlyphIcon(icons.MaterialGroup).Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.Primary)))
				})
			}
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.MinWidth(0),
				)).Children(func() {
					ui.Text(name).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
						s.TextColor(iui.BaseContent), s.SingleLine(true), s.Shrink(1),
					))
					if handle != "" {
						ui.Text("@" + handle).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Faint),
							s.SingleLine(true), s.NoShrink(true),
						))
					}
				})
				if desc := strings.TrimSpace(realm.Description); desc != "" {
					ui.Text(desc).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12.5), s.LineHeight(1.4),
						s.TextColor(iui.Dim), s.MaxLines(2),
					))
				}
			})
			iui.GlyphIcon(icons.MaterialChevronRight).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.NoShrink(true), s.TextColor(iui.Faint)))
		})
	}
	if realmSig != nil {
		ui.Dynamic(render)
	} else {
		render()
	}
}
