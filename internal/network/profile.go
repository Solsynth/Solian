package network

import (
	"context"
	"time"
)

// ProfileLink is one profile link row.
type ProfileLink struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// UpdateAccountBasicInfoRequest updates basic account fields.
type UpdateAccountBasicInfoRequest struct {
	Nick     string `json:"nick"`
	Language string `json:"language"`
	Region   string `json:"region"`
}

// UpdateProfileRequest updates the account profile fields. Empty asset IDs
// leave the current picture/background untouched.
type UpdateProfileRequest struct {
	Bio           string
	FirstName     string
	MiddleName    string
	LastName      string
	Gender        string
	Pronouns      string
	Location      string
	TimeZone      string
	Birthday      *time.Time
	UsernameColor *UsernameColor
	Links         []ProfileLink
	PictureID     string
	BackgroundID  string
}

// UpdateCurrentAccountBasicInfo patches the signed-in account's basic info.
func (c *Client) UpdateCurrentAccountBasicInfo(ctx context.Context, req UpdateAccountBasicInfoRequest) error {
	return c.patchJSON(ctx, "/stargate/accounts/me", map[string]any{
		"nick":     req.Nick,
		"language": req.Language,
		"region":   req.Region,
	}, nil)
}

// UpdateCurrentAccountProfile patches the signed-in account's profile.
func (c *Client) UpdateCurrentAccountProfile(ctx context.Context, req UpdateProfileRequest) error {
	body := map[string]any{
		"bio":         req.Bio,
		"first_name":  req.FirstName,
		"middle_name": req.MiddleName,
		"last_name":   req.LastName,
		"gender":      req.Gender,
		"pronouns":    req.Pronouns,
		"location":    req.Location,
		"time_zone":   req.TimeZone,
		"links":       req.Links,
	}
	if req.Birthday != nil {
		body["birthday"] = req.Birthday.UTC().Format(time.RFC3339)
	}
	if req.UsernameColor != nil {
		body["username_color"] = req.UsernameColor
	}
	if req.PictureID != "" {
		body["picture_id"] = req.PictureID
	}
	if req.BackgroundID != "" {
		body["background_id"] = req.BackgroundID
	}
	return c.patchJSON(ctx, "/stargate/accounts/me/profile", body, nil)
}
