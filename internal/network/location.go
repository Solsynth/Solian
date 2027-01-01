package network

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// LocationSearchResult is one geocoded place returned by SearchLocations
// (matching Solian's LocationSearchResult from Nominatim).
type LocationSearchResult struct {
	Name        string
	Address     string
	DisplayName string
	Latitude    float64
	Longitude   float64
}

// WKT returns the Well-Known Text POINT representation expected by Solar Network
// location embeds: "POINT (lon lat)".
func (r LocationSearchResult) WKT() string {
	return FormatWKTPoint(r.Latitude, r.Longitude)
}

// FormatWKTPoint formats latitude and longitude as a WKT POINT (lon lat).
func FormatWKTPoint(lat, lon float64) string {
	return fmt.Sprintf("POINT (%g %g)", lon, lat)
}

type nominatimPlace struct {
	Lat         string            `json:"lat"`
	Lon         string            `json:"lon"`
	DisplayName string            `json:"display_name"`
	Name        string            `json:"name"`
	NameDetails map[string]string `json:"namedetails"`
	Address     map[string]any    `json:"address"`
}

// SearchLocations queries OpenStreetMap Nominatim for places matching query,
// matching Solian's LocationSearchService.search.
func (c *Client) SearchLocations(ctx context.Context, query string, limit int) ([]LocationSearchResult, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, nil
	}
	if limit <= 0 {
		limit = 5
	}
	u, err := url.Parse("https://nominatim.openstreetmap.org/search")
	if err != nil {
		return nil, err
	}
	q := u.Query()
	q.Set("format", "jsonv2")
	q.Set("addressdetails", "1")
	q.Set("namedetails", "1")
	q.Set("limit", strconv.Itoa(limit))
	q.Set("q", query)
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "SolianNext/1.0")
	req.Header.Set("Accept-Language", "en-US,en;q=0.5,zh-CN;q=0.3")

	hc := c.HTTP
	if hc == nil {
		hc = http.DefaultClient
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("location search failed: %s", resp.Status)
	}
	var raw []nominatimPlace
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, err
	}
	out := make([]LocationSearchResult, 0, len(raw))
	for _, p := range raw {
		lat, err1 := strconv.ParseFloat(strings.TrimSpace(p.Lat), 64)
		lon, err2 := strconv.ParseFloat(strings.TrimSpace(p.Lon), 64)
		if err1 != nil || err2 != nil {
			continue
		}
		name := strings.TrimSpace(p.Name)
		if name == "" && p.NameDetails != nil {
			if n := strings.TrimSpace(p.NameDetails["name"]); n != "" {
				name = n
			} else if n := strings.TrimSpace(p.NameDetails["Name"]); n != "" {
				name = n
			}
		}
		if name == "" && p.DisplayName != "" {
			name = strings.TrimSpace(strings.Split(p.DisplayName, ",")[0])
		}
		var parts []string
		for _, k := range []string{"city", "town", "village", "state", "country"} {
			if v, ok := p.Address[k]; ok && v != nil {
				if s := strings.TrimSpace(fmt.Sprint(v)); s != "" {
					parts = append(parts, s)
				}
			}
		}
		out = append(out, LocationSearchResult{
			Name:        name,
			Address:     strings.Join(parts, ", "),
			DisplayName: strings.TrimSpace(p.DisplayName),
			Latitude:    lat,
			Longitude:   lon,
		})
	}
	return out, nil
}
