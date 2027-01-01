package network

import "context"

// ActivationTestRequirement is one onboarding test required to activate an
// account, from the activation progress payload.
type ActivationTestRequirement struct {
	Key              string `json:"key"`
	Title            string `json:"title"`
	Available        bool   `json:"available"`
	Passed           bool   `json:"passed"`
	MaxAttempts      *int   `json:"max_attempts"`
	UsedAttemptCount int    `json:"used_attempt_count"`
}

// AccountActivationProgress is the signed-in account's activation state from
// GET /stargate/accounts/me/activation/progress.
type AccountActivationProgress struct {
	IsActivated               bool                        `json:"is_activated"`
	TestsEnabled              bool                        `json:"tests_enabled"`
	TestsBypassed             bool                        `json:"tests_bypassed"`
	RequireVerifiedContact    bool                        `json:"require_verified_contact"`
	HasVerifiedContact        bool                        `json:"has_verified_contact"`
	RequiredRequirementCount  int                         `json:"required_requirement_count"`
	CompletedRequirementCount int                         `json:"completed_requirement_count"`
	Tests                     []ActivationTestRequirement `json:"tests"`
}

// GetActivationProgress fetches the signed-in account's activation
// requirements and completion state.
func (c *Client) GetActivationProgress(ctx context.Context) (AccountActivationProgress, error) {
	var out AccountActivationProgress
	if _, err := c.getJSON(ctx, "/stargate/accounts/me/activation/progress", nil, &out); err != nil {
		return AccountActivationProgress{}, err
	}
	return out, nil
}

// RecheckActivation asks Passport to re-evaluate the signed-in account's
// activation requirements after the user completes a step.
func (c *Client) RecheckActivation(ctx context.Context) error {
	return c.postJSON(ctx, "/stargate/tests/activation/recheck", nil, nil)
}

// ConsumeRegistrationInvite redeems a registration invitation code for the
// signed-in unactivated account. Callers reload the activation progress
// afterwards.
func (c *Client) ConsumeRegistrationInvite(ctx context.Context, spell string) error {
	return c.postJSON(ctx, "/stargate/affiliations/registration-invites/consume", map[string]string{
		"spell": spell,
	}, nil)
}
