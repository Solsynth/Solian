package network

import (
	"context"
	"net/url"
	"strconv"
	"time"
)

// ProgressRewardDefinition is the reward attached to an achievement or quest
// definition (SnProgressRewardDefinition).
type ProgressRewardDefinition struct {
	Experience           int                  `json:"experience"`
	SourcePoints         float64              `json:"source_points"`
	SourcePointsCurrency string               `json:"source_points_currency"`
	Badge                *ProgressBadgeReward `json:"badge"`
}

// HasRewards reports whether the reward grants anything.
func (r *ProgressRewardDefinition) HasRewards() bool {
	if r == nil {
		return false
	}
	return r.Experience > 0 || r.SourcePoints > 0 || r.Badge != nil
}

// ProgressBadgeReward is a badge granted by a progression reward.
type ProgressBadgeReward struct {
	Type    string         `json:"type"`
	Label   string         `json:"label"`
	Caption string         `json:"caption"`
	Meta    map[string]any `json:"meta"`
}

// ProgressSeriesStage is one step of a series (SnSeriesStage).
type ProgressSeriesStage struct {
	Identifier  string     `json:"identifier"`
	Title       string     `json:"title"`
	SeriesOrder int        `json:"series_order"`
	TargetCount int        `json:"target_count"`
	IsCompleted bool       `json:"is_completed"`
	CompletedAt *time.Time `json:"completed_at"`
}

// QuestScheduleConfig is when a quest resets (SnQuestScheduleConfig).
type QuestScheduleConfig struct {
	Repeatability    string `json:"repeatability"`
	ActiveDaysOfWeek []int  `json:"active_days_of_week"`
}

// ProgressStateBase holds the fields achievement and quest states share.
type ProgressStateBase struct {
	Identifier           string                   `json:"identifier"`
	Title                string                   `json:"title"`
	Summary              string                   `json:"summary"`
	Icon                 string                   `json:"icon"`
	SortOrder            int                      `json:"sort_order"`
	Hidden               bool                     `json:"hidden"`
	IsEnabled            bool                     `json:"is_enabled"`
	IsProgressEnabled    bool                     `json:"is_progress_enabled"`
	IsCurrentlyAvailable bool                     `json:"is_currently_available"`
	AvailableFrom        *time.Time               `json:"available_from"`
	AvailableUntil       *time.Time               `json:"available_until"`
	TargetCount          int                      `json:"target_count"`
	ProgressCount        int                      `json:"progress_count"`
	CurrentStreak        int                      `json:"current_streak"`
	BestStreak           int                      `json:"best_streak"`
	SeriesIdentifier     string                   `json:"series_identifier"`
	SeriesTitle          string                   `json:"series_title"`
	SeriesOrder          int                      `json:"series_order"`
	SeriesTotalSteps     int                      `json:"series_total_steps"`
	SeriesCompletedSteps int                      `json:"series_completed_steps"`
	SeriesStages         []ProgressSeriesStage    `json:"series_stages"`
	IsCompleted          bool                     `json:"is_completed"`
	CompletedAt          *time.Time               `json:"completed_at"`
	Reward               ProgressRewardDefinition `json:"reward"`
}

// AchievementState is one achievement with the account's progress
// (SnAchievementState).
type AchievementState struct {
	ProgressStateBase
}

// QuestState is one quest with the account's progress (SnQuestState).
type QuestState struct {
	ProgressStateBase
	PeriodKey   string               `json:"period_key"`
	NextResetAt *time.Time           `json:"next_reset_at"`
	Schedule    *QuestScheduleConfig `json:"schedule"`
}

// AchievementStats is the account's achievement completion summary
// (SnAchievementStats).
type AchievementStats struct {
	TotalCount           int     `json:"total_count"`
	CompletedCount       int     `json:"completed_count"`
	HiddenTotalCount     int     `json:"hidden_total_count"`
	HiddenCompletedCount int     `json:"hidden_completed_count"`
	CompletionPercentage float64 `json:"completion_percentage"`
}

// ProgressRewardGrant is one granted achievement or quest reward
// (SnProgressRewardGrant).
type ProgressRewardGrant struct {
	ID                    string                    `json:"id"`
	AccountID             string                    `json:"account_id"`
	DefinitionType        string                    `json:"definition_type"`
	DefinitionIdentifier  string                    `json:"definition_identifier"`
	DefinitionTitle       string                    `json:"definition_title"`
	RewardToken           string                    `json:"reward_token"`
	SourceEventID         string                    `json:"source_event_id"`
	Reward                *ProgressRewardDefinition `json:"reward"`
	PeriodKey             string                    `json:"period_key"`
	BadgeGrantedAt        *time.Time                `json:"badge_granted_at"`
	ExperienceGrantedAt   *time.Time                `json:"experience_granted_at"`
	SourcePointsGrantedAt *time.Time                `json:"source_points_granted_at"`
	NotificationSentAt    *time.Time                `json:"notification_sent_at"`
	CreatedAt             time.Time                 `json:"created_at"`
	UpdatedAt             time.Time                 `json:"updated_at"`
}

// BadgeManifestSeries is a badge series entry in the public manifest.
type BadgeManifestSeries struct {
	Identifier string `json:"identifier"`
	Title      string `json:"title"`
	Order      int    `json:"order"`
}

// BadgeManifestEntry is one entry of GET /.well-known/badges
// (BadgeManifestEntry).
type BadgeManifestEntry struct {
	Identifier            string               `json:"identifier"`
	AchievementIdentifier string               `json:"achievement_identifier"`
	Label                 string               `json:"label"`
	Caption               string               `json:"caption"`
	Icon                  string               `json:"icon"`
	Color                 string               `json:"color"`
	IconURL               string               `json:"icon_url"`
	LocalizationKey       string               `json:"localization_key"`
	Category              string               `json:"category"`
	Series                *BadgeManifestSeries `json:"series"`
	Hidden                bool                 `json:"hidden"`
}

// ExperienceRecord is one XP delta record (SnExperienceRecord).
type ExperienceRecord struct {
	ID              string     `json:"id"`
	Delta           int        `json:"delta"`
	ReasonType      string     `json:"reason_type"`
	Reason          string     `json:"reason"`
	BonusMultiplier float64    `json:"bonus_multiplier"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
	DeletedAt       *time.Time `json:"deleted_at"`
}

// SocialCreditRecord is one social-credit delta record (SnSocialCreditRecord).
type SocialCreditRecord struct {
	ID         string     `json:"id"`
	Delta      float64    `json:"delta"`
	ReasonType string     `json:"reason_type"`
	Reason     string     `json:"reason"`
	ExpiredAt  *time.Time `json:"expired_at"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
	DeletedAt  *time.Time `json:"deleted_at"`
}

// ListAchievements fetches the signed-in account's achievement states,
// optionally filtered by query.
func (c *Client) ListAchievements(ctx context.Context, query string) ([]AchievementState, error) {
	params := url.Values{}
	if q := query; q != "" {
		params.Set("query", q)
	}
	var items []AchievementState
	if _, err := c.getJSON(ctx, "/stargate/accounts/me/progression/achievements", params, &items); err != nil {
		return nil, err
	}
	return items, nil
}

// GetAchievementStats fetches the signed-in account's achievement summary.
func (c *Client) GetAchievementStats(ctx context.Context) (AchievementStats, error) {
	var stats AchievementStats
	if _, err := c.getJSON(ctx, "/stargate/accounts/me/progression/achievements/stats", nil, &stats); err != nil {
		return AchievementStats{}, err
	}
	return stats, nil
}

// ListQuests fetches the signed-in account's quest states.
func (c *Client) ListQuests(ctx context.Context) ([]QuestState, error) {
	var items []QuestState
	if _, err := c.getJSON(ctx, "/stargate/accounts/me/progression/quests", nil, &items); err != nil {
		return nil, err
	}
	return items, nil
}

// ListProgressRewardGrants fetches the signed-in account's reward grants.
func (c *Client) ListProgressRewardGrants(ctx context.Context, offset, take int) ([]ProgressRewardGrant, int, error) {
	if take <= 0 {
		take = 30
	}
	params := url.Values{}
	params.Set("offset", strconv.Itoa(max(offset, 0)))
	params.Set("take", strconv.Itoa(take))
	var items []ProgressRewardGrant
	total, err := c.getJSON(ctx, "/stargate/accounts/me/progression/grants", params, &items)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// ActivateBadge makes one of the signed-in account's badges active.
func (c *Client) ActivateBadge(ctx context.Context, badgeID string) error {
	return c.postJSON(ctx, "/stargate/accounts/me/badges/"+url.PathEscape(badgeID)+"/active", nil, nil)
}

// GetBadgesManifest fetches the public badge manifest (labels, colors, icons).
func (c *Client) GetBadgesManifest(ctx context.Context) ([]BadgeManifestEntry, error) {
	var raw struct {
		Badges []BadgeManifestEntry `json:"badges"`
	}
	if _, err := c.getJSON(ctx, "/.well-known/badges", nil, &raw); err != nil {
		return nil, err
	}
	return raw.Badges, nil
}

// ListExperienceRecords fetches the signed-in account's XP history.
func (c *Client) ListExperienceRecords(ctx context.Context, offset, take int) ([]ExperienceRecord, int, error) {
	if take <= 0 {
		take = 20
	}
	params := url.Values{}
	params.Set("offset", strconv.Itoa(max(offset, 0)))
	params.Set("take", strconv.Itoa(take))
	var items []ExperienceRecord
	total, err := c.getJSON(ctx, "/stargate/accounts/me/leveling", params, &items)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// ListSocialCreditHistory fetches the signed-in account's social-credit
// history.
func (c *Client) ListSocialCreditHistory(ctx context.Context, offset, take int) ([]SocialCreditRecord, int, error) {
	if take <= 0 {
		take = 20
	}
	params := url.Values{}
	params.Set("offset", strconv.Itoa(max(offset, 0)))
	params.Set("take", strconv.Itoa(take))
	var items []SocialCreditRecord
	total, err := c.getJSON(ctx, "/stargate/accounts/me/credits/history", params, &items)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}
