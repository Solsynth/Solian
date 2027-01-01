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

// NotificationPrefsSource supplies notification topic preferences and push
// subscriptions.
type NotificationPrefsSource interface {
	ListNotificationPreferences(ctx context.Context) ([]network.NotificationPreference, error)
	SetNotificationPreference(ctx context.Context, topic string, pref int) error
	DeleteNotificationPreference(ctx context.Context, topic string) error
	AddNotificationTopic(ctx context.Context, topic, description string) error
	ListPushSubscriptions(ctx context.Context) ([]network.PushSubscription, error)
	DeletePushSubscription(ctx context.Context, id string) error
}

type notificationPrefsState struct {
	open           *ui.Signal[bool]
	tab            *ui.Signal[string]
	loading        *ui.Signal[bool]
	errMsg         *ui.Signal[string]
	prefs          *ui.Signal[map[string]int]
	subs           *ui.Signal[[]network.PushSubscription]
	editOpen       *ui.Signal[bool]
	editTopic      *ui.Signal[string]
	editDesc       *ui.Signal[string]
	editCurrent    *ui.Signal[int]
	busy           *ui.Signal[bool]
	customOpen     *ui.Signal[bool]
	customTopic    *ui.Signal[string]
	customDesc     *ui.Signal[string]
	customErr      *ui.Signal[string]
	confirmSubOpen *ui.Signal[bool]
	confirmSubID   *ui.Signal[string]
	confirmName    *ui.Signal[string]
}

func newNotificationPrefsState() *notificationPrefsState {
	return &notificationPrefsState{
		open:           ui.NewSignal(false),
		tab:            ui.NewSignal("topics"),
		loading:        ui.NewSignal(false),
		errMsg:         ui.NewSignal(""),
		prefs:          ui.NewSignalFunc(map[string]int{}, nil),
		subs:           ui.NewSignalFunc[[]network.PushSubscription](nil, nil),
		editOpen:       ui.NewSignal(false),
		editTopic:      ui.NewSignal(""),
		editDesc:       ui.NewSignal(""),
		editCurrent:    ui.NewSignal(0),
		busy:           ui.NewSignal(false),
		customOpen:     ui.NewSignal(false),
		customTopic:    ui.NewSignal(""),
		customDesc:     ui.NewSignal(""),
		customErr:      ui.NewSignal(""),
		confirmSubOpen: ui.NewSignal(false),
		confirmSubID:   ui.NewSignal(""),
		confirmName:    ui.NewSignal(""),
	}
}

func notificationPrefLabel(pref int) string {
	switch pref {
	case 1:
		return locales.NotificationPreferenceSilent()
	case 2:
		return locales.NotificationPreferenceReject()
	}
	return locales.NotificationPreferenceNormal()
}

func notificationPrefDesc(pref int) string {
	switch pref {
	case 1:
		return locales.NotificationPreferenceSilentDesc()
	case 2:
		return locales.NotificationPreferenceRejectDesc()
	}
	return locales.NotificationPreferenceNormalDesc()
}

func notificationPrefInk(pref int) s.Color {
	switch pref {
	case 1:
		return iui.Warning
	case 2:
		return iui.Error
	}
	return iui.Success
}

func notificationPrefIcon(pref int) iui.Icon {
	switch pref {
	case 1:
		return iui.GlyphIcon(icons.MaterialNotificationsOff)
	case 2:
		return iui.GlyphIcon(icons.MaterialBlock)
	}
	return iui.GlyphIcon(icons.MaterialNotifications)
}

func (a *App) openNotificationPrefs(ns *notificationPrefsState, c *ui.Context, tab string) {
	if tab == "" {
		tab = "topics"
	}
	ns.tab.Set(tab)
	ns.open.Set(true)
	a.loadNotificationPrefs(ns, c)
}

func (a *App) loadNotificationPrefs(ns *notificationPrefsState, c *ui.Context) {
	src, ok := a.session.source.(NotificationPrefsSource)
	if !ok {
		ns.loading.Set(false)
		ns.errMsg.Set(locales.ChatSignInBody())
		return
	}
	ns.loading.Set(true)
	ns.errMsg.Set("")
	go func() {
		prefs, prefErr := src.ListNotificationPreferences(context.Background())
		subs, subErr := src.ListPushSubscriptions(context.Background())
		c.Post(func() {
			ns.loading.Set(false)
			if prefErr != nil {
				ns.errMsg.Set(prefErr.Error())
				return
			}
			m := map[string]int{}
			for _, p := range prefs {
				m[p.Topic] = p.Preference
			}
			ns.prefs.Set(m)
			if subErr == nil {
				ns.subs.Set(subs)
			}
		})
	}()
}

func (a *App) notificationPrefsDialog(ns *notificationPrefsState, c *ui.Context) {
	iui.Dialog(ns.open, iui.DialogOptions{
		Title:      locales.NotificationPreferences(),
		CloseLabel: locales.Close(),
		MaxWidth:   540,
		Height:     640,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(12, 14, 16, 16), s.Gap(10))).Children(func() {
			iui.SegmentedTabs(ns.tab, []iui.Tab{
				{Key: "topics", Label: locales.NotificationPreferences()},
				{Key: "subscriptions", Label: locales.NotificationSubscriptions()},
			}, iui.TabBoxOptions{Label: locales.NotificationPreferences(), Flush: true})
			if msg := ns.errMsg.Get(); msg != "" {
				ui.Text(msg).Style(s.Of(s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Error)))
			}
			ui.Dynamic(func() {
				if ns.loading.Get() && len(ns.prefs.Get()) == 0 && len(ns.subs.Get()) == 0 {
					iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonRows, Rows: 4})
					return
				}
				if ns.tab.Get() == "subscriptions" {
					subs := ns.subs.Get()
					if len(subs) == 0 {
						iui.EmptyState(iui.EmptyStateOptions{
							Icon:  iui.GlyphIcon(icons.MaterialNotifications),
							Title: locales.NotificationSubscriptionsEmpty(),
						})
						return
					}
					for i := range subs {
						a.notificationSubRow(ns, c, subs[i])
					}
					return
				}
				// Topics: defaults plus any custom topics recorded in prefs.
				topics := network.DefaultNotificationTopics()
				known := map[string]bool{}
				for _, t := range topics {
					known[t.Topic] = true
				}
				for topic := range ns.prefs.Get() {
					if !known[topic] {
						topics = append(topics, network.NotificationTopic{Topic: topic, Description: topic, IsCustom: true})
					}
				}
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center))).Children(func() {
					ui.Text(locales.NotificationPreferencesDescription()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim), s.Grow(1),
					))
					iui.Button(locales.NotificationAddCustom(), iui.ButtonOptions{
						Size: iui.SizeXSmall,
						OnClick: func() {
							ns.customTopic.Set("")
							ns.customDesc.Set("")
							ns.customErr.Set("")
							ns.customOpen.Set(true)
						},
					})
				})
				for i := range topics {
					a.notificationTopicRow(ns, c, topics[i])
				}
			})
		})
	})

	// Topic preference dialog.
	iui.Dialog(ns.editOpen, iui.DialogOptions{
		Title:      ns.editDesc.Peek(),
		CloseLabel: locales.Close(),
		MaxWidth:   420,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(10, 10, 14, 14), s.Gap(4))).Children(func() {
			ui.Text(ns.editTopic.Get()).Style(s.Of(
				s.Font(iui.FontMono), s.FontSize(11.5), s.TextColor(iui.Faint), s.Padding(0, 8, 6, 8),
			))
			for _, pref := range []int{0, 1, 2} {
				pv := pref
				selected := ns.editCurrent.Get() == pv
				a.notificationOptionRow(
					notificationPrefIcon(pv), notificationPrefLabel(pv), notificationPrefDesc(pv),
					notificationPrefInk(pv), selected,
					func() { a.setNotificationPreference(ns, c, ns.editTopic.Peek(), pv, false) },
				)
			}
			ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(1), s.Background(iui.LineSoft), s.MarginY(4)))
			a.notificationOptionRow(iui.GlyphIcon(icons.MaterialRefresh), locales.NotificationResetToDefault(),
				locales.NotificationResetHint(), iui.Dim, false,
				func() { a.setNotificationPreference(ns, c, ns.editTopic.Peek(), 0, true) })
		})
	})

	// Add custom topic dialog.
	iui.Dialog(ns.customOpen, iui.DialogOptions{
		Title:      locales.NotificationAddCustom(),
		CloseLabel: locales.Close(),
		MaxWidth:   420,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(12, 14, 16, 16), s.Gap(12))).Children(func() {
			topicFe := iui.TextField(ns.customTopic, iui.FieldOptions{
				Label: locales.NotificationCustomTopic(), Placeholder: locales.NotificationCustomTopicHint(), Size: iui.FieldMedium,
			})
			topicFe.Style(s.Of(s.Width(s.Fill)))
			descFe := iui.TextField(ns.customDesc, iui.FieldOptions{
				Label: locales.NotificationCustomDescription(), Size: iui.FieldMedium,
			})
			descFe.Style(s.Of(s.Width(s.Fill)))
			if msg := ns.customErr.Get(); msg != "" {
				ui.Text(msg).Style(s.Of(s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Error)))
			}
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Justify(s.End), s.Gap(8))).Children(func() {
				iui.Button(locales.Cancel(), iui.ButtonOptions{Size: iui.SizeSmall, OnClick: func() { ns.customOpen.Set(false) }})
				iui.ButtonPrimary(locales.Add(), iui.ButtonOptions{
					Size:     iui.SizeSmall,
					Disabled: ns.busy.Get(),
					OnClick: func() {
						topic := strings.TrimSpace(ns.customTopic.Peek())
						desc := strings.TrimSpace(ns.customDesc.Peek())
						if topic == "" || desc == "" {
							ns.customErr.Set(locales.NotificationCustomTopicError())
							return
						}
						src, ok := a.session.source.(NotificationPrefsSource)
						if !ok {
							return
						}
						ns.busy.Set(true)
						go func() {
							err := src.AddNotificationTopic(context.Background(), topic, desc)
							c.Post(func() {
								ns.busy.Set(false)
								if err != nil {
									ns.customErr.Set(err.Error())
									return
								}
								ns.customOpen.Set(false)
								showSnackbar(c, locales.SettingsSaved())
								a.loadNotificationPrefs(ns, c)
							})
						}()
					},
				})
			})
		})
	})

	// Unsubscribe confirmation.
	iui.Dialog(ns.confirmSubOpen, iui.DialogOptions{
		Title:      locales.NotificationSubscriptionDelete(),
		CloseLabel: locales.Close(),
		MaxWidth:   400,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(12, 14, 16, 16), s.Gap(14))).Children(func() {
			ui.Text(locales.NotificationSubscriptionDeleteHint()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.BaseContent), s.LineHeight(1.45),
			))
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Justify(s.End), s.Gap(8))).Children(func() {
				iui.Button(locales.Cancel(), iui.ButtonOptions{Size: iui.SizeSmall, OnClick: func() { ns.confirmSubOpen.Set(false) }})
				iui.ButtonDanger(locales.NotificationSubscriptionDelete(), iui.ButtonOptions{
					Size: iui.SizeSmall,
					OnClick: func() {
						id := ns.confirmSubID.Get()
						ns.confirmSubOpen.Set(false)
						src, ok := a.session.source.(NotificationPrefsSource)
						if !ok || id == "" {
							return
						}
						go func() {
							err := src.DeletePushSubscription(context.Background(), id)
							c.Post(func() {
								if err != nil {
									showSnackbar(c, err.Error())
									return
								}
								showSnackbar(c, locales.SettingsSaved())
								a.loadNotificationPrefs(ns, c)
							})
						}()
					},
				})
			})
		})
	})
}

func (a *App) notificationTopicRow(ns *notificationPrefsState, c *ui.Context, topic network.NotificationTopic) {
	pref := ns.prefs.Peek()[topic.Topic]
	ink := notificationPrefInk(pref)
	row := ui.ButtonBase().Label(topic.Description).Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(12),
		s.Padding(8, 10), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		s.Hover(s.Background(iui.CardBgHover)), cardMotion,
	))
	row.OnClick(func() {
		ns.editTopic.Set(topic.Topic)
		ns.editDesc.Set(topic.Description)
		ns.editCurrent.Set(pref)
		ns.editOpen.Set(true)
	})
	row.Children(func() {
		box := ui.Box().Style(s.Of(
			s.Width(34), s.Height(34), s.NoShrink(true), s.Radius(17), s.Background(ink.Alpha(0.14)),
			s.Align(s.Center), s.Justify(s.Center),
		))
		box.Children(func() {
			notificationPrefIcon(pref).Element(17).Style(s.Of(s.Width(17), s.Height(17), s.TextColor(ink)))
		})
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			ui.Text(topic.Description).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
				s.TextColor(iui.BaseContent), s.SingleLine(true),
			))
			ui.Text(topic.Topic).Style(s.Of(
				s.Font(iui.FontMono), s.FontSize(11), s.TextColor(iui.Faint), s.SingleLine(true),
			))
			ui.Text(notificationPrefLabel(pref)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(ink),
			))
		})
		iui.GlyphIcon(icons.MaterialChevronRight).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Faint)))
	})
}

func (a *App) notificationSubRow(ns *notificationPrefsState, c *ui.Context, sub network.PushSubscription) {
	name := locales.PushProviderFCM()
	switch sub.Provider {
	case 0:
		name = locales.PushProviderApple()
	case 2:
		name = locales.PushProviderSOP()
	case 3:
		name = locales.PushProviderUnifiedPush()
	case 4:
		name = locales.PushProviderAppK()
	}
	ink := iui.Dim
	status := locales.NotificationSubscriptionInactive()
	if sub.IsActivated {
		ink = iui.Success
		status = locales.NotificationSubscriptionActive()
	}
	row := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Gap(5), s.Padding(10, 12), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
	))
	row.Children(func() {
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8))).Children(func() {
			ui.Text(name).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
				s.TextColor(iui.BaseContent), s.Grow(1),
			))
			ui.Text(status).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(ink),
				s.Padding(2, 7), s.Radius(iui.RadiusCapsule), s.Background(ink.Alpha(0.14)),
			))
		})
		if sub.DeviceName != nil && strings.TrimSpace(*sub.DeviceName) != "" {
			ui.Text(*sub.DeviceName).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.BaseContent),
			))
		}
		ui.Text(sub.DeviceID).Style(s.Of(
			s.Font(iui.FontMono), s.FontSize(11), s.TextColor(iui.Faint), s.SingleLine(true),
		))
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8))).Children(func() {
			ui.Text(absoluteTime(c.Locale(), sub.CreatedAt)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(11), s.TextColor(iui.Faint), s.Grow(1),
			))
			iui.ButtonDanger(locales.NotificationSubscriptionDelete(), iui.ButtonOptions{
				Size: iui.SizeXSmall,
				OnClick: func() {
					ns.confirmSubID.Set(sub.ID)
					ns.confirmName.Set(name)
					ns.confirmSubOpen.Set(true)
				},
			})
		})
	})
}

func (a *App) notificationOptionRow(icon iui.Icon, title, subtitle string, ink s.Color, selected bool, onClick func()) {
	btn := ui.ButtonBase().Label(title).Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
		s.Padding(8, 10), s.Radius(iui.RadiusControl), s.Background(s.Transparent),
		s.Hover(s.Background(iui.CardBgHover)), cardMotion,
	))
	if selected {
		btn.Style(s.Of(s.Background(iui.Primary.Alpha(0.10))))
	}
	btn.OnClick(onClick)
	btn.Children(func() {
		icon.Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(ink), s.NoShrink(true)))
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			ui.Text(title).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent),
			))
			ui.Text(subtitle).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim),
			))
		})
		if selected {
			iui.GlyphIcon(icons.MaterialCheck).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Primary)))
		}
	})
}

func (a *App) setNotificationPreference(ns *notificationPrefsState, c *ui.Context, topic string, pref int, reset bool) {
	src, ok := a.session.source.(NotificationPrefsSource)
	if !ok || ns.busy.Peek() {
		return
	}
	ns.busy.Set(true)
	go func() {
		var err error
		if reset {
			err = src.DeleteNotificationPreference(context.Background(), topic)
		} else {
			err = src.SetNotificationPreference(context.Background(), topic, pref)
		}
		c.Post(func() {
			ns.busy.Set(false)
			if err != nil {
				showSnackbar(c, err.Error())
				return
			}
			ns.editOpen.Set(false)
			showSnackbar(c, locales.SettingsSaved())
			a.loadNotificationPrefs(ns, c)
		})
	}()
}
