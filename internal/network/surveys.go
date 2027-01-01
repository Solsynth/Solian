package network

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Survey status values matching SurveyStatus on the server.
const (
	SurveyStatusDraft     = 0
	SurveyStatusPublished = 1
	SurveyStatusArchived  = 2
)

// Survey question type values matching SurveyQuestionType on the server.
const (
	SurveyQuestionSingleChoice   = 0
	SurveyQuestionMultipleChoice = 1
	SurveyQuestionYesNo          = 2
	SurveyQuestionRating         = 3
	SurveyQuestionFreeText       = 4
)

// SurveyOption is one selectable option of a choice question.
type SurveyOption struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Description string `json:"description"`
	Order       int    `json:"order"`
}

// SurveyQuestion is one question of a survey.
type SurveyQuestion struct {
	ID            string         `json:"id"`
	Type          int            `json:"type"`
	Options       []SurveyOption `json:"options"`
	Title         string         `json:"title"`
	Description   string         `json:"description"`
	Order         int            `json:"order"`
	IsRequired    bool           `json:"is_required"`
	MaxSelections *int           `json:"max_selections"`
	MaxLength     *int           `json:"max_length"`
	MinValue      *float64       `json:"min_value"`
	MaxValue      *float64       `json:"max_value"`
	Attachments   []Attachment   `json:"attachments"`
}

// IsChoice reports whether the question is answered by picking from Options.
func (q SurveyQuestion) IsChoice() bool {
	return q.Type == SurveyQuestionSingleChoice || q.Type == SurveyQuestionMultipleChoice
}

// SurveyAnswer is one account's answer set for a survey. The answer map is
// keyed by question ID; values are option IDs, option ID lists, booleans,
// numbers, or strings depending on the question type. Account is populated on
// feedback rows of non-anonymous surveys.
type SurveyAnswer struct {
	ID        string         `json:"id"`
	Answer    map[string]any `json:"answer"`
	AccountID string         `json:"account_id"`
	SurveyID  string         `json:"survey_id"`
	CreatedAt *time.Time     `json:"created_at"`
	UpdatedAt *time.Time     `json:"updated_at"`
	DeletedAt *time.Time     `json:"deleted_at"`
	Account   *Account       `json:"account"`
}

// Survey is the wire shape of a survey. Detail responses embed the viewer's
// answer, the result tallies, and the total answer count; list responses only
// carry the survey fields.
type Survey struct {
	ID                string           `json:"id"`
	Title             string           `json:"title"`
	Description       string           `json:"description"`
	EndedAt           *time.Time       `json:"ended_at"`
	IsAnonymous       bool             `json:"is_anonymous"`
	Status            int              `json:"status"`
	PublishedAt       *time.Time       `json:"published_at"`
	NotifySubscribers bool             `json:"notify_subscribers"`
	HideResults       bool             `json:"hide_results"`
	Attachments       []Attachment     `json:"attachments"`
	PublisherID       string           `json:"publisher_id"`
	Publisher         *Publisher       `json:"publisher"`
	Questions         []SurveyQuestion `json:"questions"`
	CreatedAt         *time.Time       `json:"created_at"`
	UpdatedAt         *time.Time       `json:"updated_at"`
	DeletedAt         *time.Time       `json:"deleted_at"`

	UserAnswer   *SurveyAnswer  `json:"user_answer"`
	Stats        map[string]any `json:"stats"`
	TotalAnswers int            `json:"total_answers"`
	HasAnswered  bool           `json:"has_answered"`
}

// IsDraft reports whether the survey is still editable.
func (s Survey) IsDraft() bool { return s.Status == SurveyStatusDraft }

// IsPublished reports whether the survey has been published.
func (s Survey) IsPublished() bool { return s.Status == SurveyStatusPublished }

// IsArchived reports whether the survey has been archived.
func (s Survey) IsArchived() bool { return s.Status == SurveyStatusArchived }

// Ended reports whether the survey's deadline has passed at now.
func (s Survey) Ended(now time.Time) bool {
	return s.EndedAt != nil && s.EndedAt.Before(now)
}

// SurveyPage is one response of ListMySurveys.
type SurveyPage struct {
	Surveys []Survey
	Total   int
}

// SurveyFeedbackPage is one response of ListSurveyFeedback.
type SurveyFeedbackPage struct {
	Answers []SurveyAnswer
	Total   int
}

// SurveyOptionInput is one option in a survey create or update request.
type SurveyOptionInput struct {
	ID          string `json:"id,omitempty"`
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
	Order       int    `json:"order"`
}

// SurveyQuestionInput is one question in a survey create or update request.
// Empty IDs ask the server to mint them.
type SurveyQuestionInput struct {
	ID            string              `json:"id,omitempty"`
	Type          int                 `json:"type"`
	Options       []SurveyOptionInput `json:"options,omitempty"`
	Title         string              `json:"title"`
	Description   string              `json:"description,omitempty"`
	Order         int                 `json:"order"`
	IsRequired    bool                `json:"is_required"`
	MaxSelections *int                `json:"max_selections,omitempty"`
	MaxLength     *int                `json:"max_length,omitempty"`
	MinValue      *float64            `json:"min_value,omitempty"`
	MaxValue      *float64            `json:"max_value,omitempty"`
	Attachments   []string            `json:"attachments,omitempty"`
}

// SurveyDraft is the editable content of a survey for create and update.
type SurveyDraft struct {
	Title             string
	Description       string
	EndedAt           *time.Time
	IsAnonymous       bool
	NotifySubscribers bool
	HideResults       bool
	Questions         []SurveyQuestionInput
	Attachments       []string
}

func surveyDraftPayload(d SurveyDraft, update bool) map[string]any {
	payload := map[string]any{
		"title":              d.Title,
		"description":        d.Description,
		"is_anonymous":       d.IsAnonymous,
		"notify_subscribers": d.NotifySubscribers,
		"hide_results":       d.HideResults,
		"questions":          d.Questions,
	}
	if d.Questions == nil {
		payload["questions"] = []SurveyQuestionInput{}
	}
	if d.EndedAt != nil {
		payload["ended_at"] = d.EndedAt.UTC().Format(time.RFC3339)
	} else if update {
		payload["clear_ended_at"] = true
	}
	if len(d.Attachments) > 0 {
		payload["attachments"] = d.Attachments
	}
	return payload
}

func surveyQuestionInputs(questions []SurveyQuestion) []SurveyQuestionInput {
	out := make([]SurveyQuestionInput, 0, len(questions))
	for _, q := range questions {
		input := SurveyQuestionInput{
			ID:            q.ID,
			Type:          q.Type,
			Title:         q.Title,
			Description:   q.Description,
			Order:         q.Order,
			IsRequired:    q.IsRequired,
			MaxSelections: q.MaxSelections,
			MaxLength:     q.MaxLength,
			MinValue:      q.MinValue,
			MaxValue:      q.MaxValue,
		}
		if q.IsChoice() {
			for _, opt := range q.Options {
				input.Options = append(input.Options, SurveyOptionInput{
					ID:          opt.ID,
					Label:       opt.Label,
					Description: opt.Description,
					Order:       opt.Order,
				})
			}
		}
		out = append(out, input)
	}
	return out
}

// SurveyDraftFromSurvey converts a loaded survey into an editable draft,
// preserving question and option IDs so an update edits them in place.
func SurveyDraftFromSurvey(s Survey) SurveyDraft {
	draft := SurveyDraft{
		Title:             s.Title,
		Description:       s.Description,
		EndedAt:           s.EndedAt,
		IsAnonymous:       s.IsAnonymous,
		NotifySubscribers: s.NotifySubscribers,
		HideResults:       s.HideResults,
		Questions:         surveyQuestionInputs(s.Questions),
	}
	return draft
}

// ListMySurveys lists surveys belonging to the publishers the signed-in
// account can manage, optionally narrowed to one publisher.
func (c *Client) ListMySurveys(ctx context.Context, publisher string, offset, take int) (SurveyPage, error) {
	if take <= 0 {
		take = 20
	}
	params := url.Values{}
	params.Set("offset", strconv.Itoa(max(offset, 0)))
	params.Set("take", strconv.Itoa(take))
	if name := strings.TrimSpace(publisher); name != "" {
		params.Set("pub", name)
	}
	var list []Survey
	total, err := c.getJSON(ctx, "/sphere/surveys/me", params, &list)
	if err != nil {
		return SurveyPage{}, err
	}
	return SurveyPage{Surveys: list, Total: total}, nil
}

// GetSurveyDetail fetches a survey with the viewer's answer and result tallies.
func (c *Client) GetSurveyDetail(ctx context.Context, id string) (Survey, error) {
	var survey Survey
	if _, err := c.getJSON(ctx, "/sphere/surveys/"+url.PathEscape(id), nil, &survey); err != nil {
		return Survey{}, err
	}
	return survey, nil
}

// CreateSurvey creates a survey under publisher.
func (c *Client) CreateSurvey(ctx context.Context, publisher string, draft SurveyDraft) (Survey, error) {
	path := "/sphere/surveys"
	if name := strings.TrimSpace(publisher); name != "" {
		path += "?pub=" + url.QueryEscape(name)
	}
	var survey Survey
	if err := c.postJSON(ctx, path, surveyDraftPayload(draft, false), &survey); err != nil {
		return Survey{}, err
	}
	return survey, nil
}

// UpdateSurvey replaces the editable content of a draft survey.
func (c *Client) UpdateSurvey(ctx context.Context, id, publisher string, draft SurveyDraft) (Survey, error) {
	path := "/sphere/surveys/" + url.PathEscape(id)
	if name := strings.TrimSpace(publisher); name != "" {
		path += "?pub=" + url.QueryEscape(name)
	}
	var survey Survey
	if err := c.patchJSON(ctx, path, surveyDraftPayload(draft, true), &survey); err != nil {
		return Survey{}, err
	}
	return survey, nil
}

// DeleteSurvey removes a survey and its answers.
func (c *Client) DeleteSurvey(ctx context.Context, id string) error {
	return c.deleteJSON(ctx, "/sphere/surveys/"+url.PathEscape(id), nil, nil)
}

// PublishSurvey publishes a draft survey so accounts can answer it.
func (c *Client) PublishSurvey(ctx context.Context, id string) (Survey, error) {
	var survey Survey
	if err := c.postJSON(ctx, "/sphere/surveys/"+url.PathEscape(id)+"/publish", nil, &survey); err != nil {
		return Survey{}, err
	}
	return survey, nil
}

// ArchiveSurvey archives a survey.
func (c *Client) ArchiveSurvey(ctx context.Context, id string) (Survey, error) {
	var survey Survey
	if err := c.postJSON(ctx, "/sphere/surveys/"+url.PathEscape(id)+"/archive", nil, &survey); err != nil {
		return Survey{}, err
	}
	return survey, nil
}

// CloneSurvey duplicates a survey into a fresh draft.
func (c *Client) CloneSurvey(ctx context.Context, id string) (Survey, error) {
	var survey Survey
	if err := c.postJSON(ctx, "/sphere/surveys/"+url.PathEscape(id)+"/clone", nil, &survey); err != nil {
		return Survey{}, err
	}
	return survey, nil
}

// SubmitSurveyAnswer submits (or replaces) the signed-in account's answer set.
func (c *Client) SubmitSurveyAnswer(ctx context.Context, id string, answer map[string]any) (SurveyAnswer, error) {
	if answer == nil {
		answer = map[string]any{}
	}
	var out SurveyAnswer
	if err := c.postJSON(ctx, "/sphere/surveys/"+url.PathEscape(id)+"/answer", map[string]any{"answer": answer}, &out); err != nil {
		return SurveyAnswer{}, err
	}
	return out, nil
}

// DeleteSurveyAnswer withdraws the signed-in account's answer.
func (c *Client) DeleteSurveyAnswer(ctx context.Context, id string) error {
	return c.deleteJSON(ctx, "/sphere/surveys/"+url.PathEscape(id)+"/answer", nil, nil)
}

// ListSurveyFeedback lists answers submitted to a survey, newest first. Only
// accounts with a viewer role on the survey's publisher may read it.
func (c *Client) ListSurveyFeedback(ctx context.Context, id string, offset, take int) (SurveyFeedbackPage, error) {
	if take <= 0 {
		take = 20
	}
	params := url.Values{}
	params.Set("offset", strconv.Itoa(max(offset, 0)))
	params.Set("take", strconv.Itoa(take))
	var list []SurveyAnswer
	total, err := c.getJSON(ctx, "/sphere/surveys/"+url.PathEscape(id)+"/feedback", params, &list)
	if err != nil {
		return SurveyFeedbackPage{}, err
	}
	return SurveyFeedbackPage{Answers: list, Total: total}, nil
}

// ListManagedPublishers lists the publishers the signed-in account belongs to,
// default posting publisher first.
func (c *Client) ListManagedPublishers(ctx context.Context) ([]Publisher, error) {
	var list []Publisher
	if _, err := c.getJSON(ctx, "/sphere/publishers", nil, &list); err != nil {
		return nil, err
	}
	return list, nil
}
