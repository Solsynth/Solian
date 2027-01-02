package ui

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"solian/internal/network"
)

// timelineEventRows turns the server's activity events into feed rows. Events
// the feed cannot draw are skipped; contiguous runs of the same user's service
// events merge into one row, as Solian's coalesceExploreTimelineEvents does.
func timelineEventRows(events []network.TimelineEvent) []feedRow {
	return timelineEventRowsCached(events, nil)
}

type cachedFeedRow struct {
	raw json.RawMessage
	row feedRow
}

// timelineEventRowCache memoizes decoded non-coalesced timeline rows by event
// ID so pagination, refreshes, and preference changes do not re-unmarshal JSON
// for rows already decoded.
type timelineEventRowCache struct {
	rows map[string]cachedFeedRow
}

func newTimelineEventRowCache() *timelineEventRowCache {
	return &timelineEventRowCache{rows: map[string]cachedFeedRow{}}
}

func timelineEventRowsCached(events []network.TimelineEvent, cache *timelineEventRowCache) []feedRow {
	rows := make([]feedRow, 0, len(events))
	activeService := map[string]int{}
	for _, ev := range events {
		if ev.Type != "service.event" {
			activeService = map[string]int{}
		}
		if cache != nil && ev.Type != "service.event" {
			if entry, ok := cache.rows[ev.ID]; ok && bytes.Equal(entry.raw, ev.Data) {
				if entry.row.key != "" {
					rows = append(rows, entry.row)
				}
				continue
			}
		}
		switch ev.Type {
		case "posts.new", "posts.new.replies":
			var post network.Post
			if json.Unmarshal(ev.Data, &post) == nil && post.ID != "" {
				row := feedRow{key: "event:" + ev.ID, kind: feedPost, post: post}
				if cache != nil {
					cache.rows[ev.ID] = cachedFeedRow{raw: ev.Data, row: row}
				}
				rows = append(rows, row)
			} else if cache != nil {
				cache.rows[ev.ID] = cachedFeedRow{raw: ev.Data}
			}
		case "discovery", "discovery.v2":
			if discovery, ok := decodeDiscovery(ev); ok {
				row := feedRow{key: "event:" + ev.ID, kind: feedDiscovery, discovery: discovery}
				if cache != nil {
					cache.rows[ev.ID] = cachedFeedRow{raw: ev.Data, row: row}
				}
				rows = append(rows, row)
			} else if cache != nil {
				cache.rows[ev.ID] = cachedFeedRow{raw: ev.Data}
			}
		case "presence.friend":
			if presence, ok := decodePresence(ev); ok {
				row := feedRow{key: "event:" + ev.ID, kind: feedPresence, presence: presence}
				if cache != nil {
					cache.rows[ev.ID] = cachedFeedRow{raw: ev.Data, row: row}
				}
				rows = append(rows, row)
			} else if cache != nil {
				cache.rows[ev.ID] = cachedFeedRow{raw: ev.Data}
			}
		case "status.friend":
			if status, ok := decodeStatus(ev); ok {
				row := feedRow{key: "event:" + ev.ID, kind: feedStatus, status: status}
				if cache != nil {
					cache.rows[ev.ID] = cachedFeedRow{raw: ev.Data, row: row}
				}
				rows = append(rows, row)
			} else if cache != nil {
				cache.rows[ev.ID] = cachedFeedRow{raw: ev.Data}
			}
		case "service.event":
			raw, ok := decodeServiceEvent(ev)
			if !ok {
				continue
			}
			group := raw.data.AccountID + ":" + serviceEventGroupKey(raw.eventType())
			if idx, exists := activeService[group]; exists {
				rows[idx].service.absorb(raw)
				continue
			}
			svc := &timelineServiceEvent{
				event:       ev,
				accountID:   raw.data.AccountID,
				eventType:   raw.eventType(),
				payload:     raw.data.Payload,
				seenIDs:     map[string]bool{},
				seenTargets: map[string]int{},
			}
			svc.absorb(raw)
			activeService[group] = len(rows)
			rows = append(rows, feedRow{key: "event:" + ev.ID, kind: feedService, service: svc})
		}
	}
	return rows
}

// flexibleInt accepts a JSON number or numeric string and ignores other
// values, as event payloads cross services with both spellings.
type flexibleInt int

func (f *flexibleInt) UnmarshalJSON(data []byte) error {
	raw := strings.TrimSpace(string(data))
	if raw == "" || raw == "null" {
		*f = 0
		return nil
	}
	if raw[0] == '"' {
		var value string
		if err := json.Unmarshal(data, &value); err == nil {
			if n, err := strconv.Atoi(strings.TrimSpace(value)); err == nil {
				*f = flexibleInt(n)
			}
		}
		return nil
	}
	var n int
	if err := json.Unmarshal(data, &n); err != nil {
		return err
	}
	*f = flexibleInt(n)
	return nil
}

// decodeDiscovery decodes both the legacy discovery event and the personal
// discovery.v2 suggestion event.
func decodeDiscovery(ev network.TimelineEvent) (*timelineDiscovery, bool) {
	var raw struct {
		Kind  string            `json:"kind"`
		Title string            `json:"title"`
		Items []json.RawMessage `json:"items"`
	}
	if json.Unmarshal(ev.Data, &raw) != nil || len(raw.Items) == 0 {
		return nil, false
	}
	eventKind := ""
	if ev.Type == "discovery.v2" {
		eventKind = strings.ToLower(strings.TrimSpace(raw.Kind))
		if eventKind == "" {
			if idx := strings.LastIndex(ev.ResourceIdentifier, ":"); idx >= 0 {
				eventKind = strings.TrimSpace(ev.ResourceIdentifier[idx+1:])
			}
		}
	}
	out := &timelineDiscovery{kind: eventKind, title: raw.Title}
	for _, itemRaw := range raw.Items {
		item, ok := decodeDiscoveryItem(itemRaw, ev.Type, out.kind)
		if !ok {
			continue
		}
		if out.kind == "" {
			out.kind = item.kind
		}
		out.items = append(out.items, item)
	}
	if len(out.items) == 0 {
		return nil, false
	}
	if out.kind == "" {
		out.kind = out.items[0].kind
	}
	return out, true
}

type timelineDiscovery struct {
	kind  string
	title string
	items []timelineDiscoveryItem
}

type timelineDiscoveryItem struct {
	kind      string
	label     string
	reasons   []string
	rank      string
	realm     *network.Realm
	publisher *network.Publisher
	account   *network.Account
	post      *network.Post
}

func decodeDiscoveryItem(raw json.RawMessage, eventType, eventKind string) (timelineDiscoveryItem, bool) {
	var wrapper struct {
		Type    string          `json:"type"`
		Kind    json.RawMessage `json:"kind"`
		Label   string          `json:"label"`
		Reasons []string        `json:"reasons"`
		Rank    string          `json:"rank"`
		Data    json.RawMessage `json:"data"`
	}
	if json.Unmarshal(raw, &wrapper) != nil {
		return timelineDiscoveryItem{}, false
	}
	kind := eventKind
	if eventType != "discovery.v2" {
		kind = strings.ToLower(strings.TrimSpace(wrapper.Type))
	}
	if kind == "" {
		kind = discoveryKindFromRaw(wrapper.Kind)
	}
	snapshot := wrapper.Data
	if len(snapshot) == 0 || string(snapshot) == "null" {
		if eventType == "discovery.v2" {
			snapshot = raw
		} else {
			return timelineDiscoveryItem{}, false
		}
	}
	item := timelineDiscoveryItem{
		kind:    kind,
		label:   strings.TrimSpace(wrapper.Label),
		reasons: wrapper.Reasons,
		rank:    wrapper.Rank,
	}
	switch kind {
	case "realm":
		var realm network.Realm
		if json.Unmarshal(snapshot, &realm) != nil || (realm.Slug == "" && realm.ID == "") {
			return timelineDiscoveryItem{}, false
		}
		item.realm = &realm
	case "publisher":
		var pub network.Publisher
		if json.Unmarshal(snapshot, &pub) != nil || (pub.ID == "" && pub.Name == "") {
			return timelineDiscoveryItem{}, false
		}
		item.publisher = &pub
	case "account":
		var acct network.Account
		if json.Unmarshal(snapshot, &acct) != nil || (acct.ID == "" && acct.Name == "" && acct.Nick == "") {
			return timelineDiscoveryItem{}, false
		}
		item.account = &acct
	case "post":
		var post network.Post
		if json.Unmarshal(snapshot, &post) != nil || post.ID == "" {
			return timelineDiscoveryItem{}, false
		}
		if item.label == "" {
			item.label = strings.TrimSpace(post.Title)
		}
		item.post = &post
	default:
		return timelineDiscoveryItem{}, false
	}
	return item, true
}

func discoveryKindFromRaw(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		switch strings.ToLower(strings.TrimSpace(text)) {
		case "publisher", "realm", "account", "post", "article":
			return strings.ToLower(strings.TrimSpace(text))
		}
		return ""
	}
	var n int
	if json.Unmarshal(raw, &n) == nil {
		switch n {
		case 0:
			return "publisher"
		case 1:
			return "realm"
		case 2:
			return "account"
		case 3:
			return "post"
		}
	}
	return ""
}

// timelinePresence is one decoded presence.friend event.
type timelinePresence struct {
	event          network.TimelineEvent
	activity       timelinePresenceActivity
	account        *network.Account
	activeOverride *bool
}

type timelinePresenceActivity struct {
	ID             string           `json:"id"`
	Type           json.RawMessage  `json:"type"`
	Provider       string           `json:"provider"`
	ManualID       string           `json:"manual_id"`
	Title          string           `json:"title"`
	Subtitle       string           `json:"subtitle"`
	Caption        string           `json:"caption"`
	LargeImage     string           `json:"large_image"`
	SmallImage     string           `json:"small_image"`
	TitleURL       string           `json:"title_url"`
	SubtitleURL    string           `json:"subtitle_url"`
	Meta           map[string]any   `json:"meta"`
	LeaseExpiresAt *time.Time       `json:"lease_expires_at"`
	AccountID      string           `json:"account_id"`
	Account        *network.Account `json:"account"`
	CreatedAt      time.Time        `json:"created_at"`
	UpdatedAt      time.Time        `json:"updated_at"`
	DeletedAt      *time.Time       `json:"deleted_at"`
}

func (a timelinePresenceActivity) kind() string {
	raw := strings.TrimSpace(string(a.Type))
	if raw == "" || raw == "null" {
		return "unknown"
	}
	if raw[0] == '"' {
		var text string
		if json.Unmarshal([]byte(raw), &text) == nil {
			switch text {
			case "Gaming":
				return "gaming"
			case "Music":
				return "music"
			case "Workout":
				return "workout"
			}
			return strings.ToLower(strings.TrimSpace(text))
		}
	}
	var n int
	if json.Unmarshal([]byte(raw), &n) == nil {
		switch n {
		case 1:
			return "gaming"
		case 2:
			return "music"
		case 3:
			return "workout"
		}
	}
	return "unknown"
}

func (p *timelinePresence) active(now time.Time) bool {
	if p.activeOverride != nil {
		return *p.activeOverride
	}
	if p.activity.DeletedAt != nil || p.activity.LeaseExpiresAt == nil {
		return false
	}
	return p.activity.LeaseExpiresAt.After(now)
}

func decodePresence(ev network.TimelineEvent) (*timelinePresence, bool) {
	var raw struct {
		Activity timelinePresenceActivity `json:"activity"`
		IsActive *bool                    `json:"is_active"`
	}
	if json.Unmarshal(ev.Data, &raw) != nil || raw.Activity.ID == "" {
		return nil, false
	}
	return &timelinePresence{
		event:          ev,
		activity:       raw.Activity,
		account:        raw.Activity.Account,
		activeOverride: raw.IsActive,
	}, true
}

// timelineStatus is one decoded status.friend event.
type timelineStatus struct {
	event   network.TimelineEvent
	status  network.AccountStatus
	account *network.Account
}

func decodeStatus(ev network.TimelineEvent) (*timelineStatus, bool) {
	var raw struct {
		Status network.AccountStatus `json:"status"`
	}
	if json.Unmarshal(ev.Data, &raw) != nil || raw.Status.ID == "" {
		return nil, false
	}
	return &timelineStatus{event: ev, status: raw.Status, account: raw.Status.Account}, true
}
