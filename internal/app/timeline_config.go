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

// timelineEventToggle maps one Explore timeline-events switch to the canonical
// event type identifiers sent to GET /sphere/timeline?exclude_events=...
type timelineEventToggle struct {
	label     string
	eventType []string
}

func timelineEventToggles() []timelineEventToggle {
	return []timelineEventToggle{
		{label: locales.ExploreEventWorkReviews(), eventType: []string{"work.reviewed", "work.review_deleted"}},
		{label: locales.ExploreEventWorkStatus(), eventType: []string{"work.status_updated"}},
		{label: locales.ExploreEventWorkFavorites(), eventType: []string{"work.favorite_added", "work.favorite_removed"}},
		{label: locales.ExploreEventRealmActivity(), eventType: []string{"realm.created", "realm.joined"}},
		{label: locales.ExploreEventFriendPresence(), eventType: []string{"presence.friend"}},
		{label: locales.ExploreEventFriendStatus(), eventType: []string{"status.friend"}},
		{label: locales.ExploreEventDiscovery(), eventType: []string{"discovery", "discovery.v2"}},
	}
}

func excludedEventSet(raw string) map[string]bool {
	out := map[string]bool{}
	for _, part := range strings.Split(raw, ",") {
		if eventType := strings.ToLower(strings.TrimSpace(part)); eventType != "" {
			out[eventType] = true
		}
	}
	return out
}

func joinExcludedEvents(set map[string]bool) string {
	keys := make([]string, 0, len(set))
	for key := range set {
		keys = append(keys, key)
	}
	return normalizeEventTypes(strings.Join(keys, ","))
}

// filterExcludedTimelineEvents drops events whose type the user excluded from
// the Explore timeline, mirroring Solian's isTimelineEventExcluded.
func filterExcludedTimelineEvents(events []network.TimelineEvent, raw string) []network.TimelineEvent {
	if raw == "" || len(events) == 0 {
		return events
	}
	excluded := excludedEventSet(raw)
	if len(excluded) == 0 {
		return events
	}
	out := make([]network.TimelineEvent, 0, len(events))
	for _, ev := range events {
		if excluded[ev.Type] {
			continue
		}
		if ev.Type == "discovery.v2" && excluded["discovery"] {
			continue
		}
		if ev.Type == "service.event" {
			if decoded, ok := decodeServiceEvent(ev); ok && excluded[decoded.eventType()] {
				continue
			}
		}
		out = append(out, ev)
	}
	return out
}

// configDialog mounts the Explore quick-configuration sheet: ranking mode,
// aggressive mode and which timeline activity events appear alongside posts.
func (t *timeline) configDialog() {
	a := t.owner
	iui.Dialog(t.configOpen, iui.DialogOptions{
		Title:      locales.ExplorePreferred(),
		CloseLabel: locales.Close(),
		MaxWidth:   560,
		MaxHeight:  680,
	}, func() {
		sv := iui.ScrollView(iui.ScrollOptions{Extent: 24, Color: iui.Base100}, func() {
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Padding(14, 18, 24, 18), s.Gap(14),
			)).Children(func() {
				modeSel := a.settingsChoiceSignal(
					func(p Preferences) string { return p.ExploreMode },
					func(p *Preferences, v string) { p.ExploreMode = v },
				)
				modeCard := ui.Column().Style(s.Of(
					s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
				))
				modeCard.Children(func() {
					settingsChoiceCard(iui.GlyphIcon(icons.MaterialExplore), locales.ExplorePreferred(), "", modeSel, []iui.Tab{
						{Key: string(network.TimelinePersonalized), Label: locales.ExploreModePersonalized()},
						{Key: string(network.TimelineTop), Label: locales.ExploreModeTop()},
						{Key: string(network.TimelineLatest), Label: locales.ExploreModeLatest()},
					})
				})

				aggressiveCard := ui.Column().Style(s.Of(
					s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
				))
				aggressiveCard.Children(func() {
					a.settingsToggleRow(
						iui.GlyphIcon(icons.MaterialBolt),
						locales.ExploreAggressiveMode(),
						locales.ExploreAggressiveModeDescription(),
						func(p Preferences) bool { return p.ExploreAggressive },
						func(p *Preferences, v bool) { p.ExploreAggressive = v },
					)
				})

				eventsCard := ui.Column().Style(s.Of(
					s.Width(s.Fill), s.Padding(14, 16), s.Gap(10),
					s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
				))
				eventsCard.Children(func() {
					ui.Text(locales.ExploreTimelineEvents()).Style(settingsRowTitleStyle)
					ui.Text(locales.ExploreTimelineEventsDescription()).Style(settingsHintStyle)
					ui.Dynamic(func() {
						excluded := excludedEventSet(a.prefs.Get().ExploreExcludedEvents)
						ui.Row().Style(s.Of(
							s.Direction(s.Horizontal), s.Width(s.Fill), s.Wrap(true),
							s.Align(s.Center), s.GapX(8), s.GapY(8),
						)).Children(func() {
							for _, option := range timelineEventToggles() {
								opt := option
								active := false
								for _, eventType := range opt.eventType {
									if !excluded[eventType] {
										active = true
										break
									}
								}
								securityFilterChipNamed(opt.label, opt.label, active, func() {
									a.updatePrefs(func(p *Preferences) {
										next := excludedEventSet(p.ExploreExcludedEvents)
										if active {
											for _, eventType := range opt.eventType {
												next[eventType] = true
											}
										} else {
											for _, eventType := range opt.eventType {
												delete(next, eventType)
											}
										}
										p.ExploreExcludedEvents = joinExcludedEvents(next)
									})
								})
							}
						})
					})
				})
			})
		})
		sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
	})
}
