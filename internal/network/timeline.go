package network

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// TimelineMode selects how the server ranks the timeline.
type TimelineMode string

const (
	// TimelinePersonalized ranks by the signed-in user's interests.
	TimelinePersonalized TimelineMode = "personalized"
	// TimelineTop ranks by score.
	TimelineTop TimelineMode = "top"
	// TimelineLatest orders newest first.
	TimelineLatest TimelineMode = "latest"
)

// TimelineQuery selects one page of the activity timeline. The server paginates
// with an opaque cursor rather than an offset.
type TimelineQuery struct {
	Cursor        string
	Take          int
	Mode          TimelineMode
	Filter        string
	ExcludeEvents []string
	// Aggressive is sent as the server's "aggressive" flag when set. Nil keeps
	// the server default (true).
	Aggressive *bool
}

// TimelineEvent is one entry of GET /sphere/timeline. Data is decoded by the
// consumer according to Type (posts.new, discovery.v2, presence.friend,
// status.friend, service.event, ...).
type TimelineEvent struct {
	ID                 string          `json:"id"`
	Type               string          `json:"type"`
	ResourceIdentifier string          `json:"resource_identifier"`
	Data               json.RawMessage `json:"data"`
	CreatedAt          time.Time       `json:"created_at"`
	UpdatedAt          time.Time       `json:"updated_at"`
	DeletedAt          *time.Time      `json:"deleted_at"`
}

// TimelinePage is one response of ListTimeline.
type TimelinePage struct {
	Items      []TimelineEvent `json:"items"`
	NextCursor string          `json:"next_cursor"`
	Mode       string          `json:"mode"`
}

// ListTimeline fetches one page of the activity timeline. Without a token the
// server answers with public posts, discovery blocks and service events; with
// one it also mixes friend presence and status updates.
func (c *Client) ListTimeline(ctx context.Context, q TimelineQuery) (TimelinePage, error) {
	take := q.Take
	if take <= 0 {
		take = 20
	}
	mode := q.Mode
	if mode == "" {
		mode = TimelinePersonalized
	}
	params := url.Values{}
	if cursor := strings.TrimSpace(q.Cursor); cursor != "" {
		params.Set("cursor", cursor)
	}
	params.Set("take", strconv.Itoa(take))
	params.Set("mode", string(mode))
	if filter := strings.TrimSpace(q.Filter); filter != "" {
		params.Set("filter", filter)
	}
	if events := cleanEventTypes(q.ExcludeEvents); len(events) > 0 {
		params.Set("exclude_events", strings.Join(events, ","))
	}
	if q.Aggressive != nil {
		params.Set("aggressive", strconv.FormatBool(*q.Aggressive))
	}
	var page TimelinePage
	if _, err := c.getJSON(ctx, "/sphere/timeline", params, &page); err != nil {
		return TimelinePage{}, err
	}
	return page, nil
}

func cleanEventTypes(values []string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		if token := strings.ToLower(strings.TrimSpace(value)); token != "" {
			out = append(out, token)
		}
	}
	return out
}
