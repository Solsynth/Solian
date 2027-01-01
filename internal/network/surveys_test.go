package network

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSurveysClientListAndDetail(t *testing.T) {
	var paths []string
	var queries []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.Method+" "+r.URL.Path)
		queries = append(queries, r.URL.RawQuery)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/sphere/surveys/me":
			w.Header().Set("X-Total", "2")
			_, _ = w.Write([]byte(`[
				{"id":"s1","title":"Campus life","status":1,"publisher_id":"p1","created_at":"2026-12-30T08:00:00Z","updated_at":"2026-12-30T08:00:00Z",
				 "questions":[{"id":"q1","type":0,"title":"Year","order":0,"is_required":true,"options":[{"id":"o1","label":"First","order":0},{"id":"o2","label":"Second","order":1}]}]},
				{"id":"s2","title":"Draft","status":0,"publisher_id":"p1","created_at":"2026-12-30T09:00:00Z","updated_at":"2026-12-30T09:00:00Z","questions":[]}
			]`))
		case r.Method == http.MethodGet && r.URL.Path == "/sphere/surveys/s1":
			_, _ = w.Write([]byte(`{
				"id":"s1","title":"Campus life","description":"Tell us","status":1,"publisher_id":"p1","is_anonymous":true,"hide_results":false,
				"total_answers":3,"has_answered":true,
				"user_answer":{"id":"a1","survey_id":"s1","account_id":"u1","answer":{"q1":"o2"},"created_at":"2026-12-30T10:00:00Z","updated_at":"2026-12-30T10:00:00Z"},
				"stats":{"q1":{"o1":1,"o2":2}},
				"questions":[{"id":"q1","type":0,"title":"Year","order":0,"is_required":true,"options":[{"id":"o1","label":"First","order":0},{"id":"o2","label":"Second","order":1}]}],
				"created_at":"2026-12-30T08:00:00Z","updated_at":"2026-12-30T08:00:00Z"
			}`))
		case r.Method == http.MethodGet && r.URL.Path == "/sphere/surveys/s1/feedback":
			w.Header().Set("X-Total", "1")
			_, _ = w.Write([]byte(`[{"id":"a2","survey_id":"s1","account_id":"u2","answer":{"q1":"o1"},"account":{"id":"u2","name":"bob","nick":"Bob"},"created_at":"2026-12-30T11:00:00Z","updated_at":"2026-12-30T11:00:00Z"}]`))
		case r.Method == http.MethodGet && r.URL.Path == "/sphere/publishers":
			_, _ = w.Write([]byte(`[{"id":"p1","name":"icat","nick":"iCat"}]`))
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	ctx := context.Background()

	page, err := c.ListMySurveys(ctx, "icat", 20, 10)
	if err != nil || len(page.Surveys) != 2 || page.Total != 2 {
		t.Fatalf("ListMySurveys = %+v, %v", page, err)
	}
	if len(page.Surveys[0].Questions) != 1 || page.Surveys[0].Questions[0].Options[1].Label != "Second" || !page.Surveys[0].Questions[0].IsChoice() {
		t.Fatalf("survey questions = %+v", page.Surveys[0].Questions)
	}
	if !page.Surveys[0].IsPublished() || !page.Surveys[1].IsDraft() || page.Surveys[0].IsArchived() {
		t.Fatalf("status helpers wrong: %+v", page.Surveys)
	}

	detail, err := c.GetSurveyDetail(ctx, "s1")
	if err != nil {
		t.Fatalf("GetSurveyDetail: %v", err)
	}
	if detail.Title != "Campus life" || !detail.IsAnonymous || detail.TotalAnswers != 3 || !detail.HasAnswered {
		t.Fatalf("detail = %+v", detail)
	}
	if detail.UserAnswer == nil || detail.UserAnswer.Answer["q1"] != "o2" {
		t.Fatalf("user answer = %+v", detail.UserAnswer)
	}
	if stats, ok := detail.Stats["q1"].(map[string]any); !ok || stats["o2"] != float64(2) {
		t.Fatalf("stats = %+v", detail.Stats)
	}
	if detail.Ended(time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("survey without ended_at reported ended")
	}
	past := time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC)
	detail.EndedAt = &past
	if !detail.Ended(time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("survey past its ended_at not reported ended")
	}

	feedback, err := c.ListSurveyFeedback(ctx, "s1", 0, 20)
	if err != nil || len(feedback.Answers) != 1 || feedback.Total != 1 {
		t.Fatalf("ListSurveyFeedback = %+v, %v", feedback, err)
	}
	if feedback.Answers[0].Account == nil || feedback.Answers[0].Account.DisplayName() != "Bob" {
		t.Fatalf("feedback account = %+v", feedback.Answers[0].Account)
	}

	pubs, err := c.ListManagedPublishers(ctx)
	if err != nil || len(pubs) != 1 || pubs[0].Name != "icat" {
		t.Fatalf("ListManagedPublishers = %+v, %v", pubs, err)
	}

	if got := queries[0]; got != "offset=20&pub=icat&take=10" {
		t.Fatalf("list query = %q", got)
	}
	if queries[1] != "" {
		t.Fatalf("detail query = %q, want none", queries[1])
	}
	if queries[2] != "offset=0&take=20" {
		t.Fatalf("feedback query = %q", queries[2])
	}
}

func TestSurveysClientMutations(t *testing.T) {
	var got map[string]map[string]any
	var paths []string
	var queries []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Method + " " + r.URL.Path
		paths = append(paths, key)
		queries = append(queries, r.URL.RawQuery)
		w.Header().Set("Content-Type", "application/json")
		decode := func() map[string]any {
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if got == nil {
				got = map[string]map[string]any{}
			}
			got[key] = body
			return body
		}
		switch key {
		case "POST /sphere/surveys":
			decode()
			_, _ = w.Write([]byte(`{"id":"s-new","title":"Fresh","status":0,"publisher_id":"p1","questions":[]}`))
		case "PATCH /sphere/surveys/s1":
			decode()
			_, _ = w.Write([]byte(`{"id":"s1","title":"Renamed","status":0,"publisher_id":"p1","questions":[]}`))
		case "DELETE /sphere/surveys/s1":
			w.WriteHeader(http.StatusNoContent)
		case "POST /sphere/surveys/s1/publish":
			_, _ = w.Write([]byte(`{"id":"s1","title":"Campus","status":1,"publisher_id":"p1","questions":[]}`))
		case "POST /sphere/surveys/s1/archive":
			_, _ = w.Write([]byte(`{"id":"s1","title":"Campus","status":2,"publisher_id":"p1","questions":[]}`))
		case "POST /sphere/surveys/s1/clone":
			_, _ = w.Write([]byte(`{"id":"s1-copy","title":"Campus","status":0,"publisher_id":"p1","questions":[]}`))
		case "POST /sphere/surveys/s1/answer":
			decode()
			_, _ = w.Write([]byte(`{"id":"a1","survey_id":"s1","account_id":"u1","answer":{"q1":"o2"},"created_at":"2026-12-30T10:00:00Z","updated_at":"2026-12-30T10:00:00Z"}`))
		case "DELETE /sphere/surveys/s1/answer":
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected request %s", key)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	ctx := context.Background()

	ended := time.Date(2027, 1, 10, 12, 0, 0, 0, time.UTC)
	maxSel := 2
	minRated := 1.0
	maxRated := 5.0
	draft := SurveyDraft{
		Title:             "Fresh",
		Description:       "Quick poll",
		EndedAt:           &ended,
		IsAnonymous:       true,
		NotifySubscribers: true,
		HideResults:       true,
		Questions: []SurveyQuestionInput{
			{Type: SurveyQuestionMultipleChoice, Title: "Pick", Order: 0, IsRequired: true, MaxSelections: &maxSel,
				Options: []SurveyOptionInput{{Label: "A", Order: 0}, {Label: "B", Order: 1}, {Label: "C", Order: 2}}},
			{Type: SurveyQuestionRating, Title: "Score", Order: 1, MinValue: &minRated, MaxValue: &maxRated},
		},
	}
	created, err := c.CreateSurvey(ctx, "icat", draft)
	if err != nil || created.ID != "s-new" {
		t.Fatalf("CreateSurvey = %+v, %v", created, err)
	}
	if queries[0] != "pub=icat" {
		t.Fatalf("create query = %q", queries[0])
	}
	body := got["POST /sphere/surveys"]
	if body["title"] != "Fresh" || body["is_anonymous"] != true || body["notify_subscribers"] != true || body["hide_results"] != true {
		t.Fatalf("create body = %+v", body)
	}
	if body["ended_at"] != "2027-01-10T12:00:00Z" {
		t.Fatalf("create ended_at = %v", body["ended_at"])
	}
	if _, has := body["clear_ended_at"]; has {
		t.Fatalf("create body should not clear ended_at: %+v", body)
	}
	questions, _ := body["questions"].([]any)
	if len(questions) != 2 {
		t.Fatalf("create questions = %+v", body["questions"])
	}
	q0 := questions[0].(map[string]any)
	if q0["type"] != float64(SurveyQuestionMultipleChoice) || q0["max_selections"] != float64(2) || len(q0["options"].([]any)) != 3 {
		t.Fatalf("multiple choice question = %+v", q0)
	}
	q1 := questions[1].(map[string]any)
	if q1["min_value"] != float64(1) || q1["max_value"] != float64(5) {
		t.Fatalf("rating question = %+v", q1)
	}

	updated, err := c.UpdateSurvey(ctx, "s1", "icat", SurveyDraft{
		Title: "Renamed",
		Questions: []SurveyQuestionInput{
			{ID: "q1", Type: SurveyQuestionSingleChoice, Title: "Year", Order: 0, Options: []SurveyOptionInput{{ID: "o1", Label: "First", Order: 0}, {ID: "o2", Label: "Second", Order: 1}}},
		},
	})
	if err != nil || updated.Title != "Renamed" {
		t.Fatalf("UpdateSurvey = %+v, %v", updated, err)
	}
	if queries[1] != "pub=icat" {
		t.Fatalf("update query = %q", queries[1])
	}
	upd := got["PATCH /sphere/surveys/s1"]
	if upd["clear_ended_at"] != true {
		t.Fatalf("update body missing clear_ended_at: %+v", upd)
	}
	if _, has := upd["ended_at"]; has {
		t.Fatalf("update body should not send ended_at: %+v", upd)
	}
	uq := upd["questions"].([]any)[0].(map[string]any)
	if uq["id"] != "q1" {
		t.Fatalf("update question id = %v", uq["id"])
	}
	if _, has := uq["attachments"]; has {
		t.Fatalf("update question should omit attachments to keep them: %+v", uq)
	}

	if err := c.DeleteSurvey(ctx, "s1"); err != nil {
		t.Fatalf("DeleteSurvey: %v", err)
	}
	published, err := c.PublishSurvey(ctx, "s1")
	if err != nil || !published.IsPublished() {
		t.Fatalf("PublishSurvey = %+v, %v", published, err)
	}
	archived, err := c.ArchiveSurvey(ctx, "s1")
	if err != nil || !archived.IsArchived() {
		t.Fatalf("ArchiveSurvey = %+v, %v", archived, err)
	}
	cloned, err := c.CloneSurvey(ctx, "s1")
	if err != nil || cloned.ID != "s1-copy" {
		t.Fatalf("CloneSurvey = %+v, %v", cloned, err)
	}

	answer, err := c.SubmitSurveyAnswer(ctx, "s1", map[string]any{"q1": "o2"})
	if err != nil || answer.ID != "a1" {
		t.Fatalf("SubmitSurveyAnswer = %+v, %v", answer, err)
	}
	ansBody := got["POST /sphere/surveys/s1/answer"]
	inner, _ := ansBody["answer"].(map[string]any)
	if inner["q1"] != "o2" {
		t.Fatalf("answer body = %+v", ansBody)
	}
	if err := c.DeleteSurveyAnswer(ctx, "s1"); err != nil {
		t.Fatalf("DeleteSurveyAnswer: %v", err)
	}

	want := []string{
		"POST /sphere/surveys",
		"PATCH /sphere/surveys/s1",
		"DELETE /sphere/surveys/s1",
		"POST /sphere/surveys/s1/publish",
		"POST /sphere/surveys/s1/archive",
		"POST /sphere/surveys/s1/clone",
		"POST /sphere/surveys/s1/answer",
		"DELETE /sphere/surveys/s1/answer",
	}
	if strings.Join(paths, ",") != strings.Join(want, ",") {
		t.Fatalf("paths = %q, want %q", paths, want)
	}
}

func TestSurveyDraftFromSurveyPreservesIDs(t *testing.T) {
	maxSel := 3
	survey := Survey{
		ID:                "s1",
		Title:             "T",
		Description:       "D",
		IsAnonymous:       true,
		NotifySubscribers: true,
		HideResults:       true,
		Questions: []SurveyQuestion{
			{ID: "q1", Type: SurveyQuestionMultipleChoice, Title: "Pick", Order: 0, IsRequired: true, MaxSelections: &maxSel,
				Options: []SurveyOption{{ID: "o1", Label: "A", Order: 0}, {ID: "o2", Label: "B", Order: 1}}},
			{ID: "q2", Type: SurveyQuestionFreeText, Title: "Say", Order: 1, MaxLength: new(int(120))},
		},
	}
	draft := SurveyDraftFromSurvey(survey)
	if draft.Title != "T" || !draft.IsAnonymous || !draft.NotifySubscribers || !draft.HideResults {
		t.Fatalf("draft flags = %+v", draft)
	}
	if len(draft.Questions) != 2 || draft.Questions[0].ID != "q1" || len(draft.Questions[0].Options) != 2 || draft.Questions[0].Options[1].ID != "o2" {
		t.Fatalf("draft questions = %+v", draft.Questions)
	}
	if draft.Questions[0].MaxSelections == nil || *draft.Questions[0].MaxSelections != 3 {
		t.Fatalf("max selections lost: %+v", draft.Questions[0])
	}
	if draft.Questions[1].MaxLength == nil || *draft.Questions[1].MaxLength != 120 || len(draft.Questions[1].Options) != 0 {
		t.Fatalf("free text question = %+v", draft.Questions[1])
	}
}
