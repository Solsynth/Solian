package app

import (
	"context"
	"sync"
	"testing"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/ui"
)

type surveyStubSource struct {
	*fakeSource
	mu          sync.Mutex
	surveys     []network.Survey
	detail      network.Survey
	feedback    []network.SurveyAnswer
	publishers  []network.Publisher
	submitted   map[string]any
	submitCalls int
	deletedID   string
	listPub     string
	feedbackErr string
}

func (s *surveyStubSource) ListMySurveys(ctx context.Context, publisher string, offset, take int) (network.SurveyPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.listPub = publisher
	items := append([]network.Survey(nil), s.surveys...)
	if offset >= len(items) {
		return network.SurveyPage{Surveys: nil, Total: len(items)}, nil
	}
	end := offset + take
	if take <= 0 || end > len(items) {
		end = len(items)
	}
	return network.SurveyPage{Surveys: items[offset:end], Total: len(items)}, nil
}

func (s *surveyStubSource) GetSurveyDetail(ctx context.Context, id string) (network.Survey, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.detail, nil
}

func (s *surveyStubSource) CreateSurvey(ctx context.Context, publisher string, draft network.SurveyDraft) (network.Survey, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.listPub = publisher
	return network.Survey{ID: "s-new", Title: draft.Title, Questions: dtoQuestions(draft.Questions)}, nil
}

func (s *surveyStubSource) UpdateSurvey(ctx context.Context, id, publisher string, draft network.SurveyDraft) (network.Survey, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return network.Survey{ID: id, Title: draft.Title, Questions: dtoQuestions(draft.Questions)}, nil
}

func (s *surveyStubSource) DeleteSurvey(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deletedID = id
	next := make([]network.Survey, 0, len(s.surveys))
	for _, item := range s.surveys {
		if item.ID != id {
			next = append(next, item)
		}
	}
	s.surveys = next
	return nil
}

func (s *surveyStubSource) PublishSurvey(ctx context.Context, id string) (network.Survey, error) {
	return network.Survey{ID: id, Status: network.SurveyStatusPublished}, nil
}

func (s *surveyStubSource) ArchiveSurvey(ctx context.Context, id string) (network.Survey, error) {
	return network.Survey{ID: id, Status: network.SurveyStatusArchived}, nil
}

func (s *surveyStubSource) CloneSurvey(ctx context.Context, id string) (network.Survey, error) {
	return network.Survey{ID: id + "-copy", Status: network.SurveyStatusDraft}, nil
}

func (s *surveyStubSource) SubmitSurveyAnswer(ctx context.Context, id string, answer map[string]any) (network.SurveyAnswer, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.submitted = answer
	s.submitCalls++
	now := testNow
	s.detail.HasAnswered = true
	s.detail.UserAnswer = &network.SurveyAnswer{ID: "a1", SurveyID: id, Answer: answer, CreatedAt: &now, UpdatedAt: &now}
	return *s.detail.UserAnswer, nil
}

func (s *surveyStubSource) DeleteSurveyAnswer(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.detail.HasAnswered = false
	s.detail.UserAnswer = nil
	return nil
}

func (s *surveyStubSource) ListSurveyFeedback(ctx context.Context, id string, offset, take int) (network.SurveyFeedbackPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.feedbackErr != "" {
		return network.SurveyFeedbackPage{}, &surveyStubError{msg: s.feedbackErr}
	}
	return network.SurveyFeedbackPage{Answers: append([]network.SurveyAnswer(nil), s.feedback...), Total: len(s.feedback)}, nil
}

func (s *surveyStubSource) ListManagedPublishers(ctx context.Context) ([]network.Publisher, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]network.Publisher(nil), s.publishers...), nil
}

type surveyStubError struct{ msg string }

func (e *surveyStubError) Error() string { return e.msg }

func dtoQuestions(inputs []network.SurveyQuestionInput) []network.SurveyQuestion {
	out := make([]network.SurveyQuestion, 0, len(inputs))
	for _, in := range inputs {
		out = append(out, network.SurveyQuestion{ID: in.ID, Type: in.Type, Title: in.Title, Order: in.Order})
	}
	return out
}

func surveyChoiceQuestion() network.SurveyQuestion {
	return network.SurveyQuestion{
		ID: "q1", Type: network.SurveyQuestionSingleChoice, Title: "Which year?", Order: 0, IsRequired: true,
		Options: []network.SurveyOption{{ID: "o1", Label: "First year", Order: 0}, {ID: "o2", Label: "Second year", Order: 1}},
	}
}

func TestSurveysPageListsAndDeletes(t *testing.T) {
	src := &surveyStubSource{
		fakeSource: &fakeSource{},
		surveys: []network.Survey{
			{ID: "s1", Title: "Campus life", Description: "Tell us about campus", Status: network.SurveyStatusPublished,
				Questions: []network.SurveyQuestion{surveyChoiceQuestion()}},
			{ID: "s2", Title: "Draft poll", Status: network.SurveyStatusDraft},
		},
	}
	app := NewApp(src, network.DefaultServer)
	tt := ui.NewTesterWith(func() {
		app.surveysPage("icat", func() bool { return false })
	}, 900, 900, ui.TesterOptions{Now: testNow})
	defer tt.Close()

	pumpUntil(t, tt, "survey list", func() bool {
		return tt.HasText(locales.Surveys()) && tt.HasText("Campus life") && tt.HasText("Draft poll")
	})
	if !tt.HasText(locales.SurveyPublished()) || !tt.HasText(locales.SurveyDraft()) {
		t.Fatalf("status labels missing; texts = %q", tt.Texts())
	}
	src.mu.Lock()
	pub := src.listPub
	src.mu.Unlock()
	if pub != "icat" {
		t.Fatalf("ListMySurveys publisher = %q, want icat", pub)
	}

	// Opening a published survey routes to its detail page.
	if err := tt.Click("Campus life"); err != nil {
		t.Fatalf("open survey detail: %v", err)
	}
	if path := app.nav.router.Path(); path != surveyDetailPath("s1") {
		t.Fatalf("route after opening survey = %q, want %q", path, surveyDetailPath("s1"))
	}

	// Deleting through the card menu and confirm action removes it.
	if err := tt.Click(locales.MoreActions()); err != nil {
		t.Fatalf("open first card menu: %v", err)
	}
	if err := tt.ChooseMenuItem(locales.Delete()); err != nil {
		t.Fatalf("choose delete: %v", err)
	}
	pumpUntil(t, tt, "delete confirm dialog", func() bool {
		return tt.HasText(locales.SurveyDeleteTitle())
	})
	if err := tt.Click(locales.SurveyDelete()); err != nil {
		t.Fatalf("confirm delete: %v", err)
	}
	pumpUntil(t, tt, "survey removed", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return src.deletedID == "s1" && !tt.HasText("Campus life")
	})
	if !tt.HasText("Draft poll") {
		t.Fatalf("remaining survey disappeared; texts = %q", tt.Texts())
	}
}

func TestSurveyDetailSubmitsAnswerAndShowsFeedback(t *testing.T) {
	detail := network.Survey{
		ID: "s1", Title: "Campus life", Description: "Tell us", Status: network.SurveyStatusPublished,
		Questions:    []network.SurveyQuestion{surveyChoiceQuestion()},
		TotalAnswers: 1,
		Stats: map[string]any{
			"q1": map[string]any{"o1": float64(1), "o2": float64(0)},
		},
	}
	src := &surveyStubSource{
		fakeSource: &fakeSource{},
		detail:     detail,
		feedback: []network.SurveyAnswer{{
			ID: "a9", SurveyID: "s1", AccountID: "u2", Answer: map[string]any{"q1": "o1"},
			Account:   &network.Account{ID: "u2", Name: "bob", Nick: "Bob"},
			CreatedAt: &testNow,
		}},
	}
	app := NewApp(src, network.DefaultServer)
	tt := ui.NewTesterWith(func() {
		app.surveyDetailPage("s1", func() bool { return false })
	}, 900, 900, ui.TesterOptions{Now: testNow})
	defer tt.Close()

	pumpUntil(t, tt, "survey detail", func() bool {
		return tt.HasText("Campus life") && tt.HasText("Which year?") && tt.HasText("Second year")
	})

	if err := tt.Click("Second year"); err != nil {
		t.Fatalf("pick option: %v", err)
	}
	if err := tt.Click(locales.SurveySubmitAnswer()); err != nil {
		t.Fatalf("submit answer: %v", err)
	}
	pumpUntil(t, tt, "answer submitted", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return src.submitCalls == 1 && src.submitted != nil
	})
	src.mu.Lock()
	answer := src.submitted
	src.mu.Unlock()
	if got, _ := answer["q1"].(string); got != "o2" {
		t.Fatalf("submitted q1 = %v, want o2", answer["q1"])
	}
	pumpUntil(t, tt, "answered state reloaded", func() bool {
		return tt.HasText(locales.SurveyAnsweredHint())
	})

	// Feedback tab loads participant answers and result tallies.
	if err := tt.Click(locales.SurveyTabFeedback()); err != nil {
		t.Fatalf("open feedback tab: %v", err)
	}
	pumpUntil(t, tt, "feedback tab content", func() bool {
		return tt.HasText("Bob") && tt.HasText("First year") && tt.HasText(locales.SurveyResults())
	})
}
