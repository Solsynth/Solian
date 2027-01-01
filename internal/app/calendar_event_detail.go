package app

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/i18n"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
	"src.solsynth.dev/islandui/iuf/ui/netimage"
)

func (a *App) calendarEventDetailPage(name, eventID string, wide func() bool) {
	c := ui.Current()
	name = routeCalendarName(name)
	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	evSig := ui.NewSignalFunc[*network.UserCalendarEvent](nil, nil)
	loading := ui.NewSignal(true)
	errSig := ui.NewSignal("")
	subIDs := ui.NewSignalFunc([]string{}, nil)
	reload := ui.NewSignal(0)
	confirmDelete := ui.NewSignal(false)
	ed := newCalendarEditor(a, c)
	ed.onSaved = func() { reload.Set(reload.Peek() + 1) }
	ed.onDeleted = func() { a.popRoute() }

	ui.Effect(func() {
		_ = reload.Get()
		src, ok := a.session.source.(CalendarEventSource)
		if !ok {
			loading.Set(false)
			errSig.Set(locales.CalendarEventUnavailable())
			return
		}
		loading.Set(true)
		errSig.Set("")
		go func() {
			ev, err := src.GetUserCalendarEvent(ctx, name, eventID)
			c.Post(func() {
				loading.Set(false)
				if err != nil {
					errSig.Set(err.Error())
					return
				}
				cp := ev
				evSig.Set(&cp)
			})
		}()
	})
	ui.Effect(func() {
		src, ok := a.session.source.(CalendarSubscriptionSource)
		if !ok {
			return
		}
		go func() {
			if ids, err := src.ListCalendarSubscriptions(ctx); err == nil {
				c.Post(func() { subIDs.Set(ids) })
			}
		}()
	})

	isOwner := func(ev *network.UserCalendarEvent) bool {
		if ev == nil {
			return false
		}
		if name == "me" {
			return true
		}
		if me := a.session.me.Peek(); me != nil && ev.AccountID != "" && strings.EqualFold(me.ID, ev.AccountID) {
			return true
		}
		return false
	}

	performDelete := func(ev *network.UserCalendarEvent) {
		if ev == nil {
			return
		}
		mut, ok := a.session.source.(CalendarMutationSource)
		if !ok {
			confirmDelete.Set(false)
			return
		}
		go func() {
			if err := mut.DeleteCalendarEvent(ctx, ev.ID); err != nil {
				c.Post(func() { showSnackbar(c, err.Error()) })
				return
			}
			c.Post(func() {
				confirmDelete.Set(false)
				a.popRoute()
			})
		}()
	}

	iui.ConfirmAction(confirmDelete, iui.ConfirmOptions{
		Title:       locales.CalendarEventDelete(),
		Body:        locales.CalendarEventDeleteConfirm(),
		Action:      locales.Delete(),
		CancelLabel: locales.Cancel(),
		Tone:        iui.ToneDanger,
		OnConfirm:   func() { performDelete(evSig.Peek()) },
		OnCancel:    func() { confirmDelete.Set(false) },
	})

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(locales.CalendarEvent(), iui.Icon{}, func() {
			ui.Dynamic(func() {
				ev := evSig.Get()
				if ev == nil {
					return
				}
				locale := c.Locale()
				if ev.Visibility == network.EventVisibilityPublic && !isOwner(ev) && ev.AccountID != "" {
					if _, ok := a.session.source.(CalendarSubscriptionSource); ok {
						subscribed := slices.Contains(subIDs.Get(), ev.AccountID)
						label := locales.CalendarEventSubscribe()
						icon := iui.GlyphIcon(icons.MaterialNotifications)
						if subscribed {
							label = locales.CalendarEventUnsubscribe()
							icon = iui.FilledGlyphIcon(icons.MaterialCheckCircle)
						}
						calendarHeaderIcon(label, icon, func() {
							src, ok := a.session.source.(CalendarSubscriptionSource)
							if !ok {
								return
							}
							accountID := ev.AccountID
							go func() {
								var err error
								if subscribed {
									err = src.UnsubscribeFromCalendar(ctx, accountID)
								} else {
									err = src.SubscribeToCalendar(ctx, accountID)
								}
								c.Post(func() {
									if err != nil {
										showSnackbar(c, err.Error())
										return
									}
									cur := append([]string(nil), subIDs.Peek()...)
									if subscribed {
										cur = slices.DeleteFunc(cur, func(id string) bool { return id == accountID })
									} else if !slices.Contains(cur, accountID) {
										cur = append(cur, accountID)
									}
									subIDs.Set(cur)
								})
							}()
						})
					}
				}
				if isOwner(ev) {
					evCopy := *ev
					calendarHeaderIcon(locales.Edit(), iui.GlyphIcon(icons.MaterialEdit), func() {
						ed.openEditor(&evCopy, evCopy.StartTime.Local())
					})
					calendarHeaderIcon(locales.Delete(), iui.GlyphIcon(icons.MaterialDelete), func() {
						confirmDelete.Set(true)
					})
				}
				_ = locale
			})
		})
		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			sv := iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.Base100}, func() {
				ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.Center))).Children(func() {
					ui.Column().Style(s.Of(
						s.Width(s.Fill), s.MaxWidth(720), s.Padding(8, 16, 32, 16), s.Gap(16),
					)).Children(func() {
						ui.Dynamic(func() {
							if loading.Get() && evSig.Get() == nil {
								iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 4})
								return
							}
							if errText := errSig.Get(); errText != "" {
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialWarning),
									Title: locales.CalendarEventUnavailable(),
									Body:  errText,
								})
								return
							}
							ev := evSig.Get()
							if ev == nil {
								return
							}
							a.calendarEventDetailContent(ev)
						})
					})
				})
			})
			sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
		})
	})
	ed.modal()
}

func (a *App) calendarEventDetailContent(ev *network.UserCalendarEvent) {
	c := ui.Current()
	locale := c.Locale()
	hasBg := ev.Background != nil && eventBackgroundURL(a.session.server, ev.Background) != ""
	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		s.Overflow(s.Clip),
	))
	card.Children(func() {
		if hasBg {
			url := eventBackgroundURL(a.session.server, ev.Background)
			src := netimage.Load(url, netimage.Options{MaxSide: 1200})
			ui.Box().Style(s.Of(
				s.Width(s.Fill), s.Height(180), s.Background(iui.PrimarySoft), s.Overflow(s.Clip),
			)).Children(func() {
				ui.Dynamic(func() {
					if v := src.Get(); v != nil {
						if bm, ok := v.(*ui.Bitmap); ok && bm != nil {
							ui.Image(bm).Fit(ui.Cover).Style(s.Of(s.Width(s.Fill), s.Height(180)))
						}
					}
				})
			})
		}
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(20, 20), s.Gap(14))).Children(func() {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(14))).Children(func() {
				if ev.Icon != nil && network.FileURL(a.session.server, ev.Icon.ID, ev.Icon.URL) != "" {
					ui.Box().Style(s.Of(
						s.Width(64), s.Height(64), s.Radius(16), s.NoShrink(true), s.Overflow(s.Clip),
						s.Background(iui.PrimarySoft),
					)).Children(func() {
						calendarFileImage(a.session.server, ev.Icon, 64)
					})
				} else {
					ui.Box().Style(s.Of(
						s.Width(64), s.Height(64), s.Radius(32), s.NoShrink(true),
						s.Background(iui.PrimarySoft), s.Align(s.Center), s.Justify(s.Center),
					)).Children(func() {
						iui.GlyphIcon(icons.MaterialCalendarMonth).Element(32).Style(s.Of(s.Width(32), s.Height(32), s.TextColor(iui.Primary)))
					})
				}
				ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(4))).Children(func() {
					ui.Text(ev.Title).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(20), s.FontWeight(s.Bold),
						s.LineHeight(1.25), s.TextColor(iui.BaseContent),
					))
					if desc := strings.TrimSpace(ev.Description); desc != "" {
						ui.Text(desc).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(13.5), s.LineHeight(1.5), s.TextColor(iui.Dim),
						))
					}
				})
			})

			// Date and time card.
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Padding(14, 16), s.Gap(8), s.Radius(16),
				s.Background(iui.Base200),
			)).Children(func() {
				start := ev.StartTime.Local()
				end := ev.EndTime.Local()
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(12))).Children(func() {
					ui.Box().Style(s.Of(
						s.Width(52), s.Height(52), s.Radius(14), s.NoShrink(true),
						s.Background(iui.PrimarySoft), s.Align(s.Center), s.Justify(s.Center),
					)).Children(func() {
						ui.Column().Style(s.Of(s.Align(s.Center), s.Gap(1))).Children(func() {
							ui.Text(calendarFormatShortMonth(locale, start)).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(10), s.FontWeight(s.Bold),
								s.TextColor(iui.Primary), s.SingleLine(true),
							))
							ui.Text(strconv.Itoa(start.Day())).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(19), s.FontWeight(s.Bold),
								s.TextColor(iui.Primary), s.LineHeight(1),
							))
						})
					})
					ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
						ui.Text(calendarFormatFullDate(locale, start)).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
							s.TextColor(iui.BaseContent),
						))
						timeText := calendarEventTimeRange(*ev)
						if sameCalendarDate(start, end) {
							timeText = start.Format("15:04") + " – " + end.Format("15:04")
							if ev.IsAllDay {
								timeText = locales.EventAllDay()
							}
						}
						ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5))).Children(func() {
							iui.GlyphIcon(icons.MaterialSchedule).Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(iui.Dim)))
							ui.Text(timeText).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim),
							))
						})
					})
				})
				if !sameCalendarDate(start, end) && !ev.IsAllDay {
					ui.Text(calendarFormatFullDate(locale, end) + " " + end.Format("15:04")).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Faint),
					))
				}
			})

			// Properties.
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
				if loc := strings.TrimSpace(ev.Location); loc != "" {
					calendarDetailProperty(iui.GlyphIcon(icons.MaterialLocationOn), locales.EventLocation(), loc)
				}
				calendarDetailProperty(calendarVisibilityIcon(ev.Visibility), locales.EventVisibility(),
					calendarVisibilityLabel(ev.Visibility))
				if rec := calendarRecurrenceLabel(ev.Recurrence); rec != "" {
					calendarDetailProperty(iui.GlyphIcon(icons.MaterialRepeat), locales.EventRecurrence(), rec)
				}
				if ev.Account != nil {
					calendarDetailProperty(iui.GlyphIcon(icons.MaterialPerson), locales.EventUserEvents(), ev.Account.DisplayName())
				}
				if len(ev.Tags) > 0 {
					ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(6))).Children(func() {
						for _, tag := range ev.Tags {
							iui.Chip(tag)
						}
					})
				}
			})
		})
	})
}

func calendarDetailProperty(icon iui.Icon, label, value string) {
	ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10))).Children(func() {
		icon.Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Primary), s.NoShrink(true)))
		ui.Text(label).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Faint), s.Width(88), s.NoShrink(true),
		))
		ui.Text(value).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.BaseContent), s.Grow(1), s.MinWidth(0),
		))
	})
}

func calendarFormatShortMonth(locale string, t time.Time) string {
	return strings.ToUpper(i18n.FormatDate(locale, t, i18n.DateOptions{Skeleton: "MMM"}))
}
