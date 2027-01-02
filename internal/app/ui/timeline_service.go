package ui

import (
	"encoding/json"
	"strings"
	"time"

	"solian/internal/network"
)

// serviceEventData is the wire shape of a service.event payload.
type serviceEventData struct {
	Source        string            `json:"source"`
	EventType     string            `json:"event_type"`
	AccountID     string            `json:"account_id"`
	Payload       servicePayload    `json:"payload"`
	BundledCount  int               `json:"bundled_count"`
	BundledEvents []serviceSubEvent `json:"bundled_events"`
}

// servicePayload is the union of the fleet service event payloads the feed
// renders (Pulsar work/review events and realm events).
type servicePayload struct {
	Status          string      `json:"status"`
	CatalogID       string      `json:"catalog_id"`
	Rating          flexibleInt `json:"rating"`
	Body            string      `json:"body"`
	Slug            string      `json:"slug"`
	RealmID         string      `json:"realm_id"`
	Name            string      `json:"name"`
	WorkTitle       string      `json:"work_title"`
	WorkSubtitle    string      `json:"work_subtitle"`
	WorkDomain      string      `json:"work_domain"`
	WorkArtworkURL  string      `json:"work_artwork_url"`
	WorkProvider    string      `json:"work_provider"`
	WorkProviderKey string      `json:"work_provider_key"`
}

type serviceSubEvent struct {
	ID         string         `json:"id"`
	Source     string         `json:"source"`
	EventType  string         `json:"event_type"`
	OccurredAt time.Time      `json:"occurred_at"`
	Payload    servicePayload `json:"payload"`
}

type rawServiceEvent struct {
	event network.TimelineEvent
	data  serviceEventData
}

func (r rawServiceEvent) eventType() string {
	if eventType := strings.TrimSpace(r.data.EventType); eventType != "" {
		return eventType
	}
	for _, sub := range r.data.BundledEvents {
		if eventType := strings.TrimSpace(sub.EventType); eventType != "" {
			return eventType
		}
	}
	return ""
}

func decodeServiceEvent(ev network.TimelineEvent) (rawServiceEvent, bool) {
	var data serviceEventData
	if json.Unmarshal(ev.Data, &data) != nil {
		return rawServiceEvent{}, false
	}
	if strings.TrimSpace(data.EventType) == "" && len(data.BundledEvents) == 0 {
		return rawServiceEvent{}, false
	}
	return rawServiceEvent{event: ev, data: data}, true
}

const maxBundledServiceEvents = 20

type timelineServiceEvent struct {
	event       network.TimelineEvent
	accountID   string
	eventType   string
	payload     servicePayload
	bundled     []serviceSubEvent
	overflow    int
	seenIDs     map[string]bool
	seenTargets map[string]int
}

func (s *timelineServiceEvent) absorb(raw rawServiceEvent) {
	data := raw.data
	subs := data.BundledEvents
	if len(subs) == 0 {
		subs = []serviceSubEvent{{
			ID:         raw.event.ID,
			Source:     data.Source,
			EventType:  data.EventType,
			OccurredAt: raw.event.CreatedAt,
			Payload:    data.Payload,
		}}
	}
	declared := data.BundledCount
	if declared <= 0 {
		declared = len(subs)
	}
	if declared > len(subs) {
		s.overflow += declared - len(subs)
	}
	for _, sub := range subs {
		subType := strings.TrimSpace(sub.EventType)
		if subType == "" {
			subType = s.eventType
		}
		if sub.ID != "" {
			if s.seenIDs[sub.ID] {
				continue
			}
			s.seenIDs[sub.ID] = true
		}
		target := serviceEventTargetKey(subType, sub.Payload)
		if target != "" {
			if idx, dup := s.seenTargets[target]; dup {
				if idx >= 0 && idx < len(s.bundled) &&
					s.bundled[idx].EventType == "work.status_updated" &&
					subType == "work.reviewed" {
					s.bundled[idx] = sub
					if idx == 0 {
						s.eventType = subType
						s.payload = sub.Payload
					}
				}
				continue
			}
		}
		if len(s.bundled) < maxBundledServiceEvents {
			idx := len(s.bundled)
			s.bundled = append(s.bundled, sub)
			if target != "" {
				s.seenTargets[target] = idx
			}
			if idx == 0 {
				s.eventType = subType
				s.payload = sub.Payload
			}
		} else {
			if target != "" {
				s.seenTargets[target] = -1
			}
			s.overflow++
		}
	}
}

func (s *timelineServiceEvent) totalCount() int {
	return len(s.bundled) + s.overflow
}

func serviceEventGroupKey(eventType string) string {
	switch eventType {
	case "work.reviewed", "work.review_deleted", "work.status_updated",
		"work.favorite_added", "work.favorite_removed":
		return "work"
	case "realm.created", "realm.joined":
		return "realm"
	default:
		return eventType
	}
}

func serviceEventTargetKey(eventType string, payload servicePayload) string {
	switch eventType {
	case "work.reviewed", "work.review_deleted", "work.status_updated",
		"work.favorite_added", "work.favorite_removed":
		return strings.TrimSpace(payload.CatalogID)
	case "realm.created", "realm.joined":
		return strings.TrimSpace(payload.Slug)
	default:
		return ""
	}
}
