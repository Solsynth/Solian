package app

import (
	"context"
	"math"
	"strconv"
	"strings"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// SurveySource optionally supplies survey listing, authoring, answering, and
// feedback for the signed-in account.
type SurveySource interface {
	ListMySurveys(ctx context.Context, publisher string, offset, take int) (network.SurveyPage, error)
	GetSurveyDetail(ctx context.Context, id string) (network.Survey, error)
	CreateSurvey(ctx context.Context, publisher string, draft network.SurveyDraft) (network.Survey, error)
	UpdateSurvey(ctx context.Context, id, publisher string, draft network.SurveyDraft) (network.Survey, error)
	DeleteSurvey(ctx context.Context, id string) error
	PublishSurvey(ctx context.Context, id string) (network.Survey, error)
	ArchiveSurvey(ctx context.Context, id string) (network.Survey, error)
	CloneSurvey(ctx context.Context, id string) (network.Survey, error)
	SubmitSurveyAnswer(ctx context.Context, id string, answer map[string]any) (network.SurveyAnswer, error)
	DeleteSurveyAnswer(ctx context.Context, id string) error
	ListSurveyFeedback(ctx context.Context, id string, offset, take int) (network.SurveyFeedbackPage, error)
	ListManagedPublishers(ctx context.Context) ([]network.Publisher, error)
}

// Compile-time proof that the production client satisfies the survey source.
var _ SurveySource = (*network.Client)(nil)

// openSurveys pushes the survey list for a publisher, or the account-wide list
// when publisher is empty.
func (a *App) openSurveys(publisher string) {
	a.pushRoute(surveysPath(publisher))
}

// openSurveyDetail pushes the survey answer and feedback page.
func (a *App) openSurveyDetail(id string) {
	id = strings.TrimSpace(id)
	if id == "" {
		return
	}
	a.pushRoute(surveyDetailPath(id))
}

// openSurveyEditor pushes the editor for an existing draft survey.
func (a *App) openSurveyEditor(id string) {
	a.pushRoute(surveyEditorPath(strings.TrimSpace(id)))
}

// openNewSurvey pushes the editor for a new survey under publisher. An empty
// publisher lets the editor pick one of the account's publishers.
func (a *App) openNewSurvey(publisher string) {
	a.pushRoute(surveyNewPath(publisher))
}

func surveyStatusLabel(status int) string {
	switch status {
	case network.SurveyStatusPublished:
		return locales.SurveyPublished()
	case network.SurveyStatusArchived:
		return locales.SurveyArchived()
	default:
		return locales.SurveyDraft()
	}
}

func surveyStatusIcon(status int) iui.Icon {
	switch status {
	case network.SurveyStatusPublished:
		return iui.FilledGlyphIcon(icons.MaterialCheckCircle)
	case network.SurveyStatusArchived:
		return iui.GlyphIcon(icons.MaterialInbox)
	default:
		return iui.GlyphIcon(icons.MaterialEdit)
	}
}

func surveyStatusTone(status int, ended bool) (ink, bg s.Color) {
	if status == network.SurveyStatusPublished && ended {
		return iui.Warning, iui.Warning.Alpha(0.16)
	}
	switch status {
	case network.SurveyStatusPublished:
		return iui.Primary, iui.Primary.Alpha(0.14)
	case network.SurveyStatusArchived:
		return iui.Dim, iui.Base300
	}
	return iui.Dim, iui.Base300
}

func surveyQuestionTypeLabel(kind int) string {
	switch kind {
	case network.SurveyQuestionMultipleChoice:
		return locales.SurveyQuestionTypeMultipleChoice()
	case network.SurveyQuestionYesNo:
		return locales.SurveyQuestionTypeYesNo()
	case network.SurveyQuestionRating:
		return locales.SurveyQuestionTypeRating()
	case network.SurveyQuestionFreeText:
		return locales.SurveyQuestionTypeFreeText()
	default:
		return locales.SurveyQuestionTypeSingleChoice()
	}
}

func surveyQuestionTypeIcon(kind int) iui.Icon {
	switch kind {
	case network.SurveyQuestionMultipleChoice:
		return iui.FilledGlyphIcon(icons.MaterialCheckCircle)
	case network.SurveyQuestionYesNo:
		return iui.GlyphIcon(icons.MaterialChecklist)
	case network.SurveyQuestionRating:
		return iui.FilledGlyphIcon(icons.MaterialStar)
	case network.SurveyQuestionFreeText:
		return iui.GlyphIcon(icons.MaterialDescription)
	default:
		return iui.FilledGlyphIcon(icons.MaterialRadioButtonChecked)
	}
}

func surveyTitleOr(s network.Survey) string {
	if title := strings.TrimSpace(s.Title); title != "" {
		return title
	}
	return locales.SurveyUntitledSurvey()
}

func surveyPageHasMore(items []network.Survey, total, offset, take int) bool {
	if take <= 0 {
		return false
	}
	if total > 0 {
		return offset+len(items) < total
	}
	return len(items) >= take
}

func surveyFeedbackHasMore(items []network.SurveyAnswer, total, offset, take int) bool {
	if take <= 0 {
		return false
	}
	if total > 0 {
		return offset+len(items) < total
	}
	return len(items) >= take
}

func surveyStatCount(stats map[string]any, key string) int {
	if stats == nil {
		return 0
	}
	switch v := stats[key].(type) {
	case float64:
		return int(math.Round(v))
	case int:
		return v
	case int64:
		return int(v)
	}
	return 0
}

func surveyStatFloat(stats map[string]any, key string) float64 {
	if stats == nil {
		return 0
	}
	switch v := stats[key].(type) {
	case float64:
		return v
	case int:
		return float64(v)
	case int64:
		return float64(v)
	}
	return 0
}

// surveyStatusPill draws a rounded status chip with icon and label.
func surveyStatusPill(icon iui.Icon, label string, bg, ink s.Color) ui.Element {
	pill := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4),
		s.Padding(3, 8), s.Radius(iui.RadiusCapsule), s.Background(bg), s.NoShrink(true),
	))
	pill.Children(func() {
		icon.Element(12).Style(s.Of(s.Width(12), s.Height(12), s.TextColor(ink)))
		ui.Text(label).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(ink),
		))
	})
	return pill
}

// surveysPage renders the publisher survey management list: drafts, published
// surveys, and archived surveys, with create, publish, archive, clone, edit,
// and delete actions.
func (a *App) surveysPage(publisher string, wide func() bool) {
	c := ui.Current()
	publisher = strings.TrimSpace(publisher)
	src, hasSource := a.session.source.(SurveySource)
	authed := strings.TrimSpace(a.session.token) != "" || (hasSource && a.session.source != nil && isStubSource(a.session.source))
	canFetch := hasSource && authed

	surveys := ui.NewSignalFunc[[]network.Survey](nil, nil)
	loading := ui.NewSignal(canFetch)
	loadingMore := ui.NewSignal(false)
	more := ui.NewSignal(false)
	errMsg := ui.NewSignal("")
	offset := ui.NewSignal(0)
	busy := ui.NewSignal(false)
	deleteOpen := ui.NewSignal(false)
	deleteTarget := ui.NewSignalFunc[*network.Survey](nil, nil)

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	var load func(off int, appendMode bool)
	load = func(off int, appendMode bool) {
		if !canFetch {
			loading.Set(false)
			return
		}
		if appendMode {
			if loadingMore.Peek() || !more.Peek() {
				return
			}
			loadingMore.Set(true)
		} else {
			loading.Set(true)
			errMsg.Set("")
		}
		go func() {
			page, err := src.ListMySurveys(ctx, publisher, off, pageSize)
			c.Post(func() {
				loading.Set(false)
				loadingMore.Set(false)
				if err != nil {
					if appendMode {
						showSnackbar(c, err.Error())
					} else {
						errMsg.Set(err.Error())
					}
					return
				}
				errMsg.Set("")
				if appendMode {
					next := append(append([]network.Survey(nil), surveys.Peek()...), page.Surveys...)
					surveys.Set(next)
					offset.Set(off + len(page.Surveys))
					more.Set(surveyPageHasMore(page.Surveys, page.Total, off, pageSize))
					return
				}
				surveys.Set(page.Surveys)
				offset.Set(len(page.Surveys))
				more.Set(surveyPageHasMore(page.Surveys, page.Total, 0, pageSize))
			})
		}()
	}
	if canFetch {
		load(0, false)
	}

	runAction := func(action func() error, done string) {
		if busy.Peek() {
			return
		}
		busy.Set(true)
		go func() {
			err := action()
			c.Post(func() {
				busy.Set(false)
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				showSnackbar(c, done)
				load(0, false)
			})
		}()
	}

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(locales.Surveys(), iui.GlyphIcon(icons.MaterialQuiz), func() {
			if !canFetch {
				return
			}
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6))).Children(func() {
				headerIcon(locales.Refresh(), iui.GlyphIcon(icons.MaterialRefresh), func() { load(0, false) })
				iui.ButtonPrimary(locales.SurveyCreate(), iui.ButtonOptions{
					Size:    iui.SizeSmall,
					OnClick: func() { a.openNewSurvey(publisher) },
				})
			})
		})
		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			feedColumn(func() {
				if !canFetch {
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialQuiz),
						Title: locales.SignIn(),
						Body:  locales.SurveysSignInBody(),
					})
					return
				}
				iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.Base100}, func() {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(4, 0, 28, 28), s.Gap(12))).Children(func() {
						ui.Dynamic(func() {
							switch {
							case loading.Get():
								iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 4})
							case errMsg.Get() != "":
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialWarning),
									Title: locales.FailedLoad(),
									Body:  errMsg.Get(),
									Action: func() {
										iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
											Size:    iui.SizeSmall,
											OnClick: func() { load(0, false) },
										})
									},
								})
							case len(surveys.Get()) == 0:
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialQuiz),
									Title: locales.SurveysEmpty(),
									Body:  locales.SurveysEmptyHint(),
									Action: func() {
										iui.ButtonPrimary(locales.SurveyCreate(), iui.ButtonOptions{
											Size:    iui.SizeSmall,
											OnClick: func() { a.openNewSurvey(publisher) },
										})
									},
								})
							default:
								now := c.Now()
								for _, sv := range surveys.Get() {
									item := sv
									ended := item.Ended(now)
									ink, bg := surveyStatusTone(item.Status, ended)
									card := ui.Column().Style(s.Of(
										s.Width(s.Fill), s.Gap(8), s.Padding(14, 16),
										s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
										s.Hover(s.Background(iui.CardBgHover)), cardMotion,
									))
									card.Children(func() {
										ui.Row().Style(s.Of(
											s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(8),
										)).Children(func() {
											body := ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(6))).Label(surveyTitleOr(item))
											body.OnClick(func() {
												if item.IsDraft() {
													a.openSurveyEditor(item.ID)
												} else {
													a.openSurveyDetail(item.ID)
												}
											})
											body.Children(func() {
												ui.Text(surveyTitleOr(item)).Style(s.Of(
													s.Font(iui.FontSans), s.FontSize(15), s.FontWeight(s.Semibold),
													s.TextColor(iui.BaseContent), s.SingleLine(true),
												))
												if desc := strings.TrimSpace(item.Description); desc != "" {
													ui.Text(desc).Style(s.Of(
														s.Font(iui.FontSans), s.FontSize(12.5), s.LineHeight(1.4),
														s.TextColor(iui.Dim), s.MaxLines(2),
													))
												}
												ui.Row().Style(s.Of(
													s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center),
													s.GapX(6), s.GapY(6),
												)).Children(func() {
													surveyStatusPill(surveyStatusIcon(item.Status), surveyStatusLabel(item.Status), bg, ink)
													if item.EndedAt != nil {
														date := absoluteTime(c.Locale(), *item.EndedAt)
														label := locales.SurveyEnded()
														if !ended {
															label = locales.SurveyEnds()
														}
														surveyStatusPill(iui.GlyphIcon(icons.MaterialSchedule), label+" "+date, iui.Base300, iui.Dim)
													}
													surveyStatusPill(iui.GlyphIcon(icons.MaterialQuiz), strconv.Itoa(len(item.Questions))+" "+locales.SurveyQuestionsUnit(), iui.Base300, iui.Dim)
													if item.IsAnonymous {
														surveyStatusPill(iui.GlyphIcon(icons.MaterialLock), locales.SurveyAnonymous(), iui.Base300, iui.Dim)
													}
												})
											})

											moreBtn := ui.ButtonBase().Label(locales.MoreActions()).Tooltip(locales.MoreActions()).Style(s.Of(
												s.Width(34), s.Height(34), s.NoShrink(true), s.Radius(17),
												s.Align(s.Center), s.Justify(s.Center),
												s.Background(s.Transparent), s.Hover(s.Background(iui.PillBg)),
												iui.ButtonMotion,
											))
											surveyID := item.ID
											isDraft := item.IsDraft()
											isPublished := item.IsPublished()
											moreBtn.Menu(func(m *ui.Menu) {
												if isDraft {
													m.Item(locales.Edit()).OnClick(func() { a.openSurveyEditor(surveyID) })
													m.Item(locales.SurveyPublish()).OnClick(func() {
														runAction(func() error {
															_, err := src.PublishSurvey(ctx, surveyID)
															return err
														}, locales.SurveyPublishedSnackbar())
													})
												} else {
													m.Item(locales.SurveyView()).OnClick(func() { a.openSurveyDetail(surveyID) })
												}
												if isPublished {
													m.Item(locales.SurveyArchive()).OnClick(func() {
														runAction(func() error {
															_, err := src.ArchiveSurvey(ctx, surveyID)
															return err
														}, locales.SurveyArchivedSnackbar())
													})
												}
												m.Item(locales.SurveyClone()).OnClick(func() {
													runAction(func() error {
														_, err := src.CloneSurvey(ctx, surveyID)
														return err
													}, locales.SurveyClonedSnackbar())
												})
												m.Item(locales.Delete()).Danger().OnClick(func() {
													cp := item
													deleteTarget.Set(&cp)
													deleteOpen.Set(true)
												})
											})
											moreBtn.Children(func() {
												iui.GlyphIcon(icons.MaterialMoreVert).Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.Dim)))
											})
										})
									})
								}
								if more.Get() {
									ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Justify(s.Center), s.Padding(6, 0))).Children(func() {
										iui.Button(locales.LoadMore(), iui.ButtonOptions{
											Size:     iui.SizeSmall,
											Disabled: loadingMore.Get(),
											OnClick:  func() { load(offset.Peek(), true) },
										})
									})
								}
							}
						})
					})
				})
			})
		})
	})

	ui.Dynamic(func() {
		iui.ConfirmAction(deleteOpen, iui.ConfirmOptions{
			Title:       locales.SurveyDeleteTitle(),
			Body:        locales.SurveyDeleteContent(),
			Action:      locales.SurveyDelete(),
			CancelLabel: locales.Cancel(),
			Tone:        iui.ToneDanger,
			Busy:        busy.Get(),
			OnConfirm: func() {
				target := deleteTarget.Peek()
				if target == nil || busy.Peek() {
					deleteOpen.Set(false)
					return
				}
				surveyID := target.ID
				busy.Set(true)
				go func() {
					err := src.DeleteSurvey(ctx, surveyID)
					c.Post(func() {
						busy.Set(false)
						deleteOpen.Set(false)
						if err != nil {
							showSnackbar(c, err.Error())
							return
						}
						showSnackbar(c, locales.SurveyDeletedSuccess())
						load(0, false)
					})
				}()
			},
			OnCancel: func() { deleteOpen.Set(false) },
		})
	})
}

// surveyAnswerFields holds the editable answer signals of one question on the
// survey detail page.
type surveyAnswerFields struct {
	single *ui.Signal[string]
	multi  *ui.Signal[[]string]
	yesNo  *ui.Signal[string]
	rating *ui.Signal[int]
	text   *ui.Signal[string]
}

func surveyMultiStrings(raw any) []string {
	switch v := raw.(type) {
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if str, ok := item.(string); ok && str != "" {
				out = append(out, str)
			}
		}
		return out
	case []string:
		return append([]string(nil), v...)
	}
	return nil
}

func surveyAnswerFieldsFor(sv network.Survey) map[string]*surveyAnswerFields {
	out := make(map[string]*surveyAnswerFields, len(sv.Questions))
	var stored map[string]any
	if sv.UserAnswer != nil {
		stored = sv.UserAnswer.Answer
	}
	for _, q := range sv.Questions {
		f := &surveyAnswerFields{
			single: ui.NewSignal(""),
			multi:  ui.NewSignalFunc([]string{}, nil),
			yesNo:  ui.NewSignal(""),
			rating: ui.NewSignal(0),
			text:   ui.NewSignal(""),
		}
		raw := stored[q.ID]
		switch q.Type {
		case network.SurveyQuestionSingleChoice:
			if str, ok := raw.(string); ok {
				f.single.Set(str)
			}
		case network.SurveyQuestionMultipleChoice:
			f.multi.Set(surveyMultiStrings(raw))
		case network.SurveyQuestionYesNo:
			if b, ok := raw.(bool); ok {
				if b {
					f.yesNo.Set("true")
				} else {
					f.yesNo.Set("false")
				}
			}
		case network.SurveyQuestionRating:
			switch n := raw.(type) {
			case float64:
				f.rating.Set(int(math.Round(n)))
			case int:
				f.rating.Set(n)
			}
		case network.SurveyQuestionFreeText:
			if str, ok := raw.(string); ok {
				f.text.Set(str)
			}
		}
		out[q.ID] = f
	}
	return out
}

func surveyContains(values []string, target string) bool {
	for _, v := range values {
		if v == target {
			return true
		}
	}
	return false
}

func surveyToggleMulti(values []string, id string, maxSelections int) []string {
	if surveyContains(values, id) {
		out := make([]string, 0, len(values))
		for _, v := range values {
			if v != id {
				out = append(out, v)
			}
		}
		return out
	}
	if maxSelections > 0 && len(values) >= maxSelections {
		return values
	}
	return append(append([]string(nil), values...), id)
}

func surveySortedQuestions(questions []network.SurveyQuestion) []network.SurveyQuestion {
	sorted := append([]network.SurveyQuestion(nil), questions...)
	for i := 1; i < len(sorted); i++ {
		for j := i; j > 0 && sorted[j].Order < sorted[j-1].Order; j-- {
			sorted[j], sorted[j-1] = sorted[j-1], sorted[j]
		}
	}
	return sorted
}

// surveyAnswerDisplay renders one raw answer value for a question as a readable
// line, matching Solian's _formatUserAnswer.
func surveyAnswerDisplay(q network.SurveyQuestion, raw any) string {
	if raw == nil {
		return ""
	}
	switch q.Type {
	case network.SurveyQuestionSingleChoice:
		str, ok := raw.(string)
		if !ok {
			return ""
		}
		for _, opt := range q.Options {
			if opt.ID == str {
				return opt.Label
			}
		}
		return ""
	case network.SurveyQuestionMultipleChoice:
		ids := surveyMultiStrings(raw)
		labels := make([]string, 0, len(ids))
		for _, opt := range q.Options {
			if surveyContains(ids, opt.ID) {
				labels = append(labels, opt.Label)
			}
		}
		return strings.Join(labels, ", ")
	case network.SurveyQuestionYesNo:
		b, ok := raw.(bool)
		if !ok {
			return ""
		}
		if b {
			return locales.SurveyYes()
		}
		return locales.SurveyNo()
	case network.SurveyQuestionRating:
		var value float64
		switch n := raw.(type) {
		case float64:
			value = n
		case int:
			value = float64(n)
		default:
			return ""
		}
		max := 5.0
		if q.MaxValue != nil {
			max = *q.MaxValue
		}
		return strconv.Itoa(int(math.Round(value))) + " / " + strconv.Itoa(int(math.Round(max)))
	case network.SurveyQuestionFreeText:
		str, ok := raw.(string)
		if !ok {
			return ""
		}
		return strings.TrimSpace(str)
	}
	return ""
}

// surveyDetailPage renders one survey: the answer form with submit and
// withdraw controls, and the publisher's feedback and results view.
func (a *App) surveyDetailPage(id string, wide func() bool) {
	c := ui.Current()
	src, hasSource := a.session.source.(SurveySource)
	authed := strings.TrimSpace(a.session.token) != "" || (hasSource && a.session.source != nil && isStubSource(a.session.source))
	canFetch := hasSource && authed

	survey := ui.NewSignalFunc[*network.Survey](nil, nil)
	loading := ui.NewSignal(canFetch)
	errMsg := ui.NewSignal("")
	tab := ui.NewSignal("answer")
	submitting := ui.NewSignal(false)
	withdrawing := ui.NewSignal(false)

	feedback := ui.NewSignalFunc[[]network.SurveyAnswer](nil, nil)
	feedbackLoading := ui.NewSignal(false)
	feedbackMore := ui.NewSignal(false)
	feedbackLoadingMore := ui.NewSignal(false)
	feedbackLoaded := ui.NewSignal(false)
	feedbackErr := ui.NewSignal("")
	feedbackOffset := ui.NewSignal(0)

	fields := map[string]*surveyAnswerFields{}

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	var loadSurvey func()
	loadSurvey = func() {
		if !canFetch {
			loading.Set(false)
			return
		}
		loading.Set(true)
		errMsg.Set("")
		go func() {
			sv, err := src.GetSurveyDetail(ctx, id)
			c.Post(func() {
				loading.Set(false)
				if err != nil {
					errMsg.Set(err.Error())
					return
				}
				fields = surveyAnswerFieldsFor(sv)
				survey.Set(&sv)
			})
		}()
	}
	if canFetch {
		loadSurvey()
	}

	var loadFeedback func(off int, appendMode bool)
	loadFeedback = func(off int, appendMode bool) {
		if !canFetch {
			feedbackLoading.Set(false)
			return
		}
		if appendMode {
			if feedbackLoadingMore.Peek() || !feedbackMore.Peek() {
				return
			}
			feedbackLoadingMore.Set(true)
		} else {
			feedbackLoading.Set(true)
			feedbackErr.Set("")
		}
		go func() {
			page, err := src.ListSurveyFeedback(ctx, id, off, pageSize)
			c.Post(func() {
				feedbackLoading.Set(false)
				feedbackLoadingMore.Set(false)
				feedbackLoaded.Set(true)
				if err != nil {
					if !appendMode {
						feedbackErr.Set(err.Error())
						feedback.Set(nil)
					}
					return
				}
				feedbackErr.Set("")
				if appendMode {
					feedback.Set(append(append([]network.SurveyAnswer(nil), feedback.Peek()...), page.Answers...))
					feedbackOffset.Set(off + len(page.Answers))
					feedbackMore.Set(surveyFeedbackHasMore(page.Answers, page.Total, off, pageSize))
					return
				}
				feedback.Set(page.Answers)
				feedbackOffset.Set(len(page.Answers))
				feedbackMore.Set(surveyFeedbackHasMore(page.Answers, page.Total, 0, pageSize))
			})
		}()
	}

	ui.Watch(tab.Get, func(next, prev string) {
		if next == "feedback" && !feedbackLoaded.Peek() && feedbackErr.Peek() == "" && !feedbackLoading.Peek() {
			loadFeedback(0, false)
		}
	})

	submit := func() {
		if submitting.Peek() {
			return
		}
		sv := survey.Peek()
		if sv == nil {
			return
		}
		answer := map[string]any{}
		for _, q := range surveySortedQuestions(sv.Questions) {
			f := fields[q.ID]
			if f == nil {
				continue
			}
			answered := false
			switch q.Type {
			case network.SurveyQuestionSingleChoice:
				if v := f.single.Peek(); v != "" {
					answer[q.ID] = v
					answered = true
				}
			case network.SurveyQuestionMultipleChoice:
				if v := f.multi.Peek(); len(v) > 0 {
					answer[q.ID] = v
					answered = true
				}
			case network.SurveyQuestionYesNo:
				switch f.yesNo.Peek() {
				case "true":
					answer[q.ID] = true
					answered = true
				case "false":
					answer[q.ID] = false
					answered = true
				}
			case network.SurveyQuestionRating:
				if v := f.rating.Peek(); v > 0 {
					answer[q.ID] = v
					answered = true
				}
			case network.SurveyQuestionFreeText:
				if v := strings.TrimSpace(f.text.Peek()); v != "" {
					answer[q.ID] = v
					answered = true
				}
			}
			if q.IsRequired && !answered {
				showSnackbar(c, locales.SurveyRequired()+": "+q.Title)
				return
			}
		}
		submitting.Set(true)
		surveyID := sv.ID
		go func() {
			_, err := src.SubmitSurveyAnswer(ctx, surveyID, answer)
			c.Post(func() {
				submitting.Set(false)
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				showSnackbar(c, locales.SurveyAnswerSubmitted())
				loadSurvey()
				if feedbackLoaded.Peek() {
					loadFeedback(0, false)
				}
			})
		}()
	}

	withdraw := func() {
		if withdrawing.Peek() {
			return
		}
		sv := survey.Peek()
		if sv == nil {
			return
		}
		withdrawing.Set(true)
		surveyID := sv.ID
		go func() {
			err := src.DeleteSurveyAnswer(ctx, surveyID)
			c.Post(func() {
				withdrawing.Set(false)
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				showSnackbar(c, locales.SurveyAnswerWithdrawn())
				loadSurvey()
			})
		}()
	}

	headerTitle := func() string {
		if sv := survey.Peek(); sv != nil {
			return surveyTitleOr(*sv)
		}
		return locales.SurveyDetail()
	}

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(headerTitle(), iui.GlyphIcon(icons.MaterialQuiz), func() {
			if survey.Peek() == nil {
				return
			}
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6))).Children(func() {
				headerIcon(locales.Refresh(), iui.GlyphIcon(icons.MaterialRefresh), func() {
					loadSurvey()
					if feedbackLoaded.Peek() {
						loadFeedback(0, false)
					}
				})
				ui.Dynamic(func() {
					sv := survey.Get()
					if sv == nil || !sv.IsDraft() {
						return
					}
					headerIcon(locales.Edit(), iui.GlyphIcon(icons.MaterialEdit), func() { a.openSurveyEditor(sv.ID) })
				})
			})
		})
		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			feedColumn(func() {
				if !canFetch {
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialQuiz),
						Title: locales.SignIn(),
						Body:  locales.SurveysSignInBody(),
					})
					return
				}
				iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.Base100}, func() {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(4, 0, 28, 28), s.Gap(14))).Children(func() {
						ui.Dynamic(func() {
							switch {
							case loading.Get() && survey.Get() == nil:
								iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 4})
							case errMsg.Get() != "" && survey.Get() == nil:
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialWarning),
									Title: locales.FailedLoad(),
									Body:  errMsg.Get(),
									Action: func() {
										iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
											Size:    iui.SizeSmall,
											OnClick: loadSurvey,
										})
									},
								})
							case survey.Get() != nil:
								sv := *survey.Get()
								now := c.Now()
								ended := sv.Ended(now)
								ink, bg := surveyStatusTone(sv.Status, ended)
								hero := ui.Column().Style(s.Of(
									s.Width(s.Fill), s.Gap(8), s.Padding(16, 18),
									s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
								))
								hero.Children(func() {
									ui.Row().Style(s.Of(
										s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center),
										s.GapX(8), s.GapY(6),
									)).Children(func() {
										surveyStatusPill(surveyStatusIcon(sv.Status), surveyStatusLabel(sv.Status), bg, ink)
										if sv.EndedAt != nil {
											date := absoluteTime(c.Locale(), *sv.EndedAt)
											label := locales.SurveyEnded()
											if !ended {
												label = locales.SurveyEnds()
											}
											surveyStatusPill(iui.GlyphIcon(icons.MaterialSchedule), label+" "+date, iui.Base300, iui.Dim)
										}
										if sv.IsAnonymous {
											surveyStatusPill(iui.GlyphIcon(icons.MaterialLock), locales.SurveyAnonymous(), iui.Base300, iui.Dim)
										}
										if sv.NotifySubscribers {
											surveyStatusPill(iui.GlyphIcon(icons.MaterialNotifications), locales.SurveyNotifySubscribers(), iui.Base300, iui.Dim)
										}
										surveyStatusPill(iui.GlyphIcon(icons.MaterialQuiz), strconv.Itoa(sv.TotalAnswers)+" "+locales.SurveyAnswersUnit(), iui.Base300, iui.Dim)
									})
									ui.Text(surveyTitleOr(sv)).Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(19), s.FontWeight(s.Bold),
										s.TextColor(iui.BaseContent),
									))
									if desc := strings.TrimSpace(sv.Description); desc != "" {
										ui.Text(desc).Style(s.Of(
											s.Font(iui.FontSans), s.FontSize(13.5), s.LineHeight(1.45),
											s.TextColor(iui.Dim),
										))
									}
									if sv.Publisher != nil {
										if name := sv.Publisher.DisplayName(); name != "" {
											ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6))).Children(func() {
												iui.GlyphIcon(icons.MaterialPerson).Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(iui.Dim)))
												ui.Text(name).Style(s.Of(
													s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim),
												))
											})
										}
									}
								})

								iui.SegmentedTabs(tab, []iui.Tab{
									{Key: "answer", Label: locales.SurveyTabAnswer()},
									{Key: "feedback", Label: locales.SurveyTabFeedback()},
								}, iui.TabBoxOptions{Label: locales.SurveyDetail()})

								ui.Show(func() bool { return tab.Get() == "answer" }, func() {
									a.surveyAnswerForm(sv, fields, ended, submitting, withdrawing, submit, withdraw)
								})
								ui.Show(func() bool { return tab.Get() == "feedback" }, func() {
									a.surveyFeedbackSection(sv, feedback, feedbackLoading, feedbackErr, feedbackMore, feedbackLoadingMore, func() {
										loadFeedback(feedbackOffset.Peek(), true)
									}, func() {
										loadFeedback(0, false)
									})
								})
							default:
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialQuiz),
									Title: locales.SurveyNotFound(),
								})
							}
						})
					})
				})
			})
		})
	})
}

// surveyAnswerForm renders the questions with their input controls plus the
// submit and withdraw actions.
func (a *App) surveyAnswerForm(sv network.Survey, fields map[string]*surveyAnswerFields, ended bool, submitting, withdrawing *ui.Signal[bool], submit, withdraw func()) {
	if !sv.IsPublished() {
		iui.Note(iui.ToneWarning, locales.SurveyNotAccepting())
	} else if ended {
		iui.Note(iui.ToneWarning, locales.SurveyHasEnded())
	}
	if sv.IsAnonymous {
		iui.Note(iui.ToneInfo, locales.SurveyAnonymousHint())
	}
	answered := sv.HasAnswered || (sv.UserAnswer != nil && len(sv.UserAnswer.Answer) > 0)
	if answered {
		iui.Note(iui.ToneInfo, locales.SurveyAnsweredHint())
	}
	canAnswer := sv.IsPublished() && !ended
	for _, question := range surveySortedQuestions(sv.Questions) {
		q := question
		f := fields[q.ID]
		if f == nil {
			continue
		}
		card := ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Gap(8), s.Padding(14, 16),
			s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		))
		card.Children(func() {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(6))).Children(func() {
				ui.Text(q.Title).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
					s.TextColor(iui.BaseContent), s.Grow(1),
				))
				if q.IsRequired {
					ui.Text("*").Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(iui.Error),
					))
				}
			})
			ui.Text(surveyQuestionTypeLabel(q.Type)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim),
			))
			if desc := strings.TrimSpace(q.Description); desc != "" {
				ui.Text(desc).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.LineHeight(1.4), s.TextColor(iui.Dim),
				))
			}
			switch q.Type {
			case network.SurveyQuestionSingleChoice:
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(6))).Children(func() {
					for _, opt := range q.Options {
						o := opt
						calendarChoiceChip(o.Label, iui.FilledGlyphIcon(icons.MaterialRadioButtonChecked),
							func() bool { return f.single.Get() == o.ID },
							func() {
								if canAnswer {
									f.single.Set(o.ID)
								}
							})
					}
				})
			case network.SurveyQuestionMultipleChoice:
				maxSel := 0
				if q.MaxSelections != nil {
					maxSel = *q.MaxSelections
				}
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(6))).Children(func() {
					for _, opt := range q.Options {
						o := opt
						calendarChoiceChip(o.Label, iui.FilledGlyphIcon(icons.MaterialCheckCircle),
							func() bool { return surveyContains(f.multi.Get(), o.ID) },
							func() {
								if canAnswer {
									f.multi.Set(surveyToggleMulti(f.multi.Peek(), o.ID, maxSel))
								}
							})
					}
				})
			case network.SurveyQuestionYesNo:
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(6))).Children(func() {
					calendarChoiceChip(locales.SurveyYes(), iui.FilledGlyphIcon(icons.MaterialCheckCircle),
						func() bool { return f.yesNo.Get() == "true" },
						func() {
							if canAnswer {
								f.yesNo.Set("true")
							}
						})
					calendarChoiceChip(locales.SurveyNo(), iui.GlyphIcon(icons.MaterialCancel),
						func() bool { return f.yesNo.Get() == "false" },
						func() {
							if canAnswer {
								f.yesNo.Set("false")
							}
						})
				})
			case network.SurveyQuestionRating:
				maxRating := 5
				if q.MaxValue != nil && int(math.Round(*q.MaxValue)) > 0 {
					maxRating = int(math.Round(*q.MaxValue))
				}
				minRating := 1
				if q.MinValue != nil && int(math.Round(*q.MinValue)) > 0 {
					minRating = int(math.Round(*q.MinValue))
				}
				if maxRating > minRating+10 {
					maxRating = minRating + 10
				}
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(6))).Children(func() {
					for v := minRating; v <= maxRating; v++ {
						score := v
						calendarChoiceChip(strconv.Itoa(score), iui.FilledGlyphIcon(icons.MaterialStar),
							func() bool { return f.rating.Get() == score },
							func() {
								if canAnswer {
									f.rating.Set(score)
								}
							})
					}
				})
			case network.SurveyQuestionFreeText:
				iui.TextArea(f.text, iui.FieldOptions{
					Placeholder: locales.SurveyWriteAnswer(),
					Disabled:    !canAnswer,
				})
			}
		})
	}
	if canAnswer {
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.Gap(8))).Children(func() {
			label := locales.SurveySubmitAnswer()
			if answered {
				label = locales.SurveyResubmitAnswer()
			}
			iui.ButtonPrimary(label, iui.ButtonOptions{
				Size:     iui.SizeSmall,
				Disabled: submitting.Get(),
				OnClick:  submit,
			})
			if answered {
				iui.Button(locales.SurveyWithdrawAnswer(), iui.ButtonOptions{
					Kind:     iui.KindQuiet,
					Size:     iui.SizeSmall,
					Disabled: withdrawing.Get(),
					OnClick:  withdraw,
				})
			}
		})
	}
}

// surveyFeedbackSection renders the aggregated result tallies and the list of
// submitted answers for the publisher's feedback tab.
func (a *App) surveyFeedbackSection(sv network.Survey, feedback *ui.Signal[[]network.SurveyAnswer], loading *ui.Signal[bool], errMsg *ui.Signal[string], more, loadingMore *ui.Signal[bool], loadMore, retry func()) {
	c := ui.Current()
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(14))).Children(func() {
		// Aggregated results.
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Gap(8), s.Padding(14, 16),
			s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		)).Children(func() {
			ui.Text(locales.SurveyResults()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(iui.Dim),
			))
			if len(sv.Stats) == 0 {
				msg := locales.SurveyNoResultsYet()
				if sv.HideResults {
					msg = locales.SurveyResultsHidden()
				}
				ui.Text(msg).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim),
				))
				return
			}
			for _, question := range surveySortedQuestions(sv.Questions) {
				q := question
				rawStats, ok := sv.Stats[q.ID]
				if !ok {
					continue
				}
				stats, _ := rawStats.(map[string]any)
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(4))).Children(func() {
					ui.Text(q.Title).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent),
					))
					switch q.Type {
					case network.SurveyQuestionSingleChoice, network.SurveyQuestionMultipleChoice:
						for _, opt := range q.Options {
							a.surveyResultRow(opt.Label, surveyStatCount(stats, opt.ID), sv.TotalAnswers)
						}
					case network.SurveyQuestionYesNo:
						a.surveyResultRow(locales.SurveyYes(), surveyStatCount(stats, "true"), sv.TotalAnswers)
						a.surveyResultRow(locales.SurveyNo(), surveyStatCount(stats, "false"), sv.TotalAnswers)
					case network.SurveyQuestionRating:
						avg := strconv.FormatFloat(surveyStatFloat(stats, "rating"), 'f', 1, 64)
						ui.Text(locales.SurveyAverageRating() + " " + avg).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim),
						))
					}
				})
			}
		})

		// Participants.
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(10))).Children(func() {
			ui.Text(locales.SurveyFeedback()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(iui.Dim),
			))
			ui.Dynamic(func() {
				switch {
				case loading.Get():
					iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 2})
				case errMsg.Get() != "":
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialWarning),
						Title: locales.SurveyFeedbackUnavailable(),
						Body:  errMsg.Get(),
						Action: func() {
							iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
								Size:    iui.SizeSmall,
								OnClick: retry,
							})
						},
					})
				case len(feedback.Get()) == 0:
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialQuiz),
						Title: locales.SurveyFeedbackEmpty(),
					})
				default:
					for _, ans := range feedback.Get() {
						answer := ans
						card := ui.Column().Style(s.Of(
							s.Width(s.Fill), s.Gap(6), s.Padding(12, 14),
							s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
						))
						card.Children(func() {
							name := locales.SurveyAnonymousRespondent()
							if answer.Account != nil {
								if n := answer.Account.DisplayName(); n != "" {
									name = n
								}
							}
							ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8))).Children(func() {
								ui.Text(name).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
									s.TextColor(iui.BaseContent), s.Grow(1), s.SingleLine(true),
								))
								if answer.CreatedAt != nil {
									ui.Text(relativeTime(c.Locale(), c.Now(), *answer.CreatedAt)).Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim),
									))
								}
							})
							for _, question := range surveySortedQuestions(sv.Questions) {
								q := question
								text := surveyAnswerDisplay(q, answer.Answer[q.ID])
								if text == "" {
									continue
								}
								ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Gap(8))).Children(func() {
									ui.Text(q.Title).Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.NoShrink(true),
									))
									ui.Text(text).Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.BaseContent), s.Grow(1),
									))
								})
							}
						})
					}
					if more.Get() {
						ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Justify(s.Center), s.Padding(6, 0))).Children(func() {
							iui.Button(locales.LoadMore(), iui.ButtonOptions{
								Size:     iui.SizeSmall,
								Disabled: loadingMore.Get(),
								OnClick:  loadMore,
							})
						})
					}
				}
			})
		})
	})
}

// surveyResultRow draws one result line: label, count, and share of answers.
func (a *App) surveyResultRow(label string, count, total int) {
	share := ""
	if total > 0 {
		share = strconv.Itoa(int(math.Round(float64(count)*100/float64(total)))) + "%"
	}
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
	)).Children(func() {
		ui.Text(label).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.BaseContent), s.Grow(1),
		))
		ui.Text(strconv.Itoa(count)).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent),
		))
		if share != "" {
			ui.Text(share).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim),
			))
		}
	})
}

// surveyOptionEditor is one option row's editable state.
type surveyOptionEditor struct {
	id    string
	label *ui.Signal[string]
}

func newSurveyOptionEditor(id, label string) *surveyOptionEditor {
	return &surveyOptionEditor{id: id, label: ui.NewSignal(label)}
}

// surveyQuestionEditor is one question card's editable state.
type surveyQuestionEditor struct {
	id            string
	kind          *ui.Signal[int]
	title         *ui.Signal[string]
	description   *ui.Signal[string]
	required      *ui.Signal[bool]
	maxSelections *ui.Signal[string]
	maxLength     *ui.Signal[string]
	minValue      *ui.Signal[string]
	maxValue      *ui.Signal[string]
	options       []*surveyOptionEditor
}

func surveyIntText(p *int) string {
	if p == nil {
		return ""
	}
	return strconv.Itoa(*p)
}

func surveyFloatText(p *float64) string {
	if p == nil {
		return ""
	}
	return strconv.FormatFloat(*p, 'f', -1, 64)
}

func newSurveyQuestionEditor(kind int, q network.SurveyQuestionInput) *surveyQuestionEditor {
	ed := &surveyQuestionEditor{
		id:            q.ID,
		kind:          ui.NewSignal(kind),
		title:         ui.NewSignal(q.Title),
		description:   ui.NewSignal(q.Description),
		required:      ui.NewSignal(q.IsRequired),
		maxSelections: ui.NewSignal(surveyIntText(q.MaxSelections)),
		maxLength:     ui.NewSignal(surveyIntText(q.MaxLength)),
		minValue:      ui.NewSignal(surveyFloatText(q.MinValue)),
		maxValue:      ui.NewSignal(surveyFloatText(q.MaxValue)),
	}
	for _, opt := range q.Options {
		ed.options = append(ed.options, newSurveyOptionEditor(opt.ID, opt.Label))
	}
	if (kind == network.SurveyQuestionSingleChoice || kind == network.SurveyQuestionMultipleChoice) && len(ed.options) == 0 {
		ed.options = append(ed.options, newSurveyOptionEditor("", ""), newSurveyOptionEditor("", ""))
	}
	return ed
}

// toInput freezes the editor into a create or update request payload.
func (ed *surveyQuestionEditor) toInput(order int) network.SurveyQuestionInput {
	kind := ed.kind.Peek()
	in := network.SurveyQuestionInput{
		ID:          ed.id,
		Type:        kind,
		Title:       strings.TrimSpace(ed.title.Peek()),
		Description: strings.TrimSpace(ed.description.Peek()),
		Order:       order,
		IsRequired:  ed.required.Peek(),
	}
	switch kind {
	case network.SurveyQuestionMultipleChoice:
		if v, err := strconv.Atoi(strings.TrimSpace(ed.maxSelections.Peek())); err == nil && v > 0 {
			in.MaxSelections = new(v)
		}
	case network.SurveyQuestionFreeText:
		if v, err := strconv.Atoi(strings.TrimSpace(ed.maxLength.Peek())); err == nil && v > 0 {
			in.MaxLength = new(v)
		}
	case network.SurveyQuestionRating:
		if v, err := strconv.ParseFloat(strings.TrimSpace(ed.minValue.Peek()), 64); err == nil {
			in.MinValue = new(v)
		}
		if v, err := strconv.ParseFloat(strings.TrimSpace(ed.maxValue.Peek()), 64); err == nil {
			in.MaxValue = new(v)
		}
	}
	if kind == network.SurveyQuestionSingleChoice || kind == network.SurveyQuestionMultipleChoice {
		for i, opt := range ed.options {
			label := strings.TrimSpace(opt.label.Peek())
			if label == "" {
				continue
			}
			in.Options = append(in.Options, network.SurveyOptionInput{ID: opt.id, Label: label, Order: i})
		}
	}
	return in
}

// surveyEditorPage creates a survey when id is empty, or edits a draft survey
// otherwise. Questions, options, and their type-specific settings are edited
// in place and saved with POST /sphere/surveys or PATCH /sphere/surveys/{id}.
func (a *App) surveyEditorPage(id, publisher string, wide func() bool) {
	c := ui.Current()
	id = strings.TrimSpace(id)
	publisher = creatorName(publisher)
	src, hasSource := a.session.source.(SurveySource)
	authed := strings.TrimSpace(a.session.token) != "" || (hasSource && a.session.source != nil && isStubSource(a.session.source))
	canFetch := hasSource && authed

	publisherSig := ui.NewSignal(publisher)
	managed := ui.NewSignalFunc[[]network.Publisher](nil, nil)
	title := ui.NewSignal("")
	description := ui.NewSignal("")
	anonymous := ui.NewSignal(false)
	notifySubs := ui.NewSignal(false)
	hideResults := ui.NewSignal(false)
	hasEnded := ui.NewSignal(false)
	ended := ui.NewSignalFunc(time.Time{}, nil)
	loading := ui.NewSignal(id != "" && canFetch)
	loadErr := ui.NewSignal("")
	saving := ui.NewSignal(false)
	editable := ui.NewSignal(id == "")
	questions := []*surveyQuestionEditor{}
	rev := ui.NewSignal(0)

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	var loadInitial func()
	loadInitial = func() {
		if !canFetch {
			loading.Set(false)
			return
		}
		if id == "" {
			if strings.TrimSpace(publisherSig.Peek()) != "" {
				return
			}
			go func() {
				pubs, err := src.ListManagedPublishers(ctx)
				c.Post(func() {
					if err != nil {
						return
					}
					managed.Set(pubs)
					if len(pubs) == 1 && strings.TrimSpace(publisherSig.Peek()) == "" {
						publisherSig.Set(pubs[0].Name)
					}
				})
			}()
			return
		}
		loading.Set(true)
		loadErr.Set("")
		go func() {
			sv, err := src.GetSurveyDetail(ctx, id)
			c.Post(func() {
				loading.Set(false)
				if err != nil {
					loadErr.Set(err.Error())
					return
				}
				draft := network.SurveyDraftFromSurvey(sv)
				title.Set(draft.Title)
				description.Set(draft.Description)
				anonymous.Set(draft.IsAnonymous)
				notifySubs.Set(draft.NotifySubscribers)
				hideResults.Set(draft.HideResults)
				if draft.EndedAt != nil {
					ended.Set(*draft.EndedAt)
					hasEnded.Set(true)
				}
				questions = make([]*surveyQuestionEditor, 0, len(draft.Questions))
				for _, q := range draft.Questions {
					questions = append(questions, newSurveyQuestionEditor(q.Type, q))
				}
				if sv.Publisher != nil && strings.TrimSpace(sv.Publisher.Name) != "" {
					publisherSig.Set(sv.Publisher.Name)
				}
				editable.Set(sv.IsDraft())
				rev.Set(rev.Peek() + 1)
			})
		}()
	}
	loadInitial()

	bump := func() { rev.Set(rev.Peek() + 1) }
	addQuestion := func(kind int) {
		if !editable.Peek() {
			return
		}
		questions = append(questions, newSurveyQuestionEditor(kind, network.SurveyQuestionInput{}))
		bump()
	}
	removeQuestion := func(index int) {
		if index < 0 || index >= len(questions) {
			return
		}
		questions = append(questions[:index], questions[index+1:]...)
		bump()
	}
	moveQuestion := func(index, delta int) {
		target := index + delta
		if index < 0 || index >= len(questions) || target < 0 || target >= len(questions) {
			return
		}
		questions[index], questions[target] = questions[target], questions[index]
		bump()
	}
	addOption := func(q *surveyQuestionEditor) {
		q.options = append(q.options, newSurveyOptionEditor("", ""))
		bump()
	}
	removeOption := func(q *surveyQuestionEditor, index int) {
		if index < 0 || index >= len(q.options) {
			return
		}
		q.options = append(q.options[:index], q.options[index+1:]...)
		bump()
	}
	setKind := func(q *surveyQuestionEditor, kind int) {
		if q.kind.Peek() == kind {
			return
		}
		q.kind.Set(kind)
		if (kind == network.SurveyQuestionSingleChoice || kind == network.SurveyQuestionMultipleChoice) && len(q.options) == 0 {
			q.options = append(q.options, newSurveyOptionEditor("", ""), newSurveyOptionEditor("", ""))
		}
		bump()
	}

	save := func() {
		if saving.Peek() || !canFetch {
			return
		}
		if !editable.Peek() {
			showSnackbar(c, locales.SurveyNotEditable())
			return
		}
		if strings.TrimSpace(title.Peek()) == "" {
			showSnackbar(c, locales.SurveyTitleRequired())
			return
		}
		if len(questions) == 0 {
			showSnackbar(c, locales.SurveyQuestionsRequired())
			return
		}
		pubName := strings.TrimSpace(publisherSig.Peek())
		if id == "" && pubName == "" {
			showSnackbar(c, locales.SurveyPublisherRequired())
			return
		}
		inputs := make([]network.SurveyQuestionInput, 0, len(questions))
		for i, q := range questions {
			in := q.toInput(i)
			if strings.TrimSpace(in.Title) == "" {
				showSnackbar(c, locales.SurveyQuestionTitleRequired())
				return
			}
			if in.Type == network.SurveyQuestionSingleChoice || in.Type == network.SurveyQuestionMultipleChoice {
				if len(in.Options) < 2 {
					showSnackbar(c, locales.SurveyOptionsRequired())
					return
				}
			}
			inputs = append(inputs, in)
		}
		draft := network.SurveyDraft{
			Title:             strings.TrimSpace(title.Peek()),
			Description:       strings.TrimSpace(description.Peek()),
			IsAnonymous:       anonymous.Peek(),
			NotifySubscribers: notifySubs.Peek(),
			HideResults:       hideResults.Peek(),
			Questions:         inputs,
		}
		if hasEnded.Peek() {
			if t := ended.Peek(); !t.IsZero() {
				draft.EndedAt = &t
			}
		}
		saving.Set(true)
		editingID := id
		go func() {
			var err error
			if editingID != "" {
				_, err = src.UpdateSurvey(ctx, editingID, pubName, draft)
			} else {
				_, err = src.CreateSurvey(ctx, pubName, draft)
			}
			c.Post(func() {
				saving.Set(false)
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				if editingID != "" {
					showSnackbar(c, locales.SurveyUpdated())
				} else {
					showSnackbar(c, locales.SurveyCreated())
				}
				a.popRoute()
			})
		}()
	}

	editorTitle := locales.SurveyCreate()
	if id != "" {
		editorTitle = locales.SurveyEdit()
	}

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(editorTitle, iui.GlyphIcon(icons.MaterialEdit), func() {
			if !canFetch {
				return
			}
			ui.Dynamic(func() {
				iui.ButtonPrimary(locales.Save(), iui.ButtonOptions{
					Size:     iui.SizeSmall,
					Disabled: saving.Get() || loading.Get() || !editable.Get(),
					OnClick:  save,
				})
			})
		})
		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			feedColumn(func() {
				if !canFetch {
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialEdit),
						Title: locales.SignIn(),
						Body:  locales.SurveysSignInBody(),
					})
					return
				}
				iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.Base100}, func() {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(4, 0, 28, 28), s.Gap(14))).Children(func() {
						ui.Dynamic(func() {
							switch {
							case loading.Get():
								iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 4})
							case loadErr.Get() != "":
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialWarning),
									Title: locales.FailedLoad(),
									Body:  loadErr.Get(),
									Action: func() {
										iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
											Size:    iui.SizeSmall,
											OnClick: loadInitial,
										})
									},
								})
							default:
								if !editable.Get() {
									iui.Note(iui.ToneWarning, locales.SurveyNotEditable())
								}
								ui.Column().Style(s.Of(
									s.Width(s.Fill), s.Gap(12), s.Padding(14, 16),
									s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
								)).Children(func() {
									iui.TextField(title, iui.FieldOptions{
										Label:       locales.SurveyTitleField(),
										Placeholder: locales.SurveyTitlePlaceholder(),
									})
									iui.TextArea(description, iui.FieldOptions{
										Label:       locales.SurveyDescriptionField(),
										Placeholder: locales.SurveyDescriptionPlaceholder(),
									})
									if id == "" {
										ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
											ui.Text(locales.SurveyPublisherField()).Style(s.Of(
												s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(iui.Dim),
											))
											ui.Dynamic(func() {
												pubs := managed.Get()
												if len(pubs) == 0 {
													iui.TextField(publisherSig, iui.FieldOptions{
														Label:       locales.SurveyPublisherField(),
														Placeholder: locales.SurveyPublisherPlaceholder(),
													})
													return
												}
												cur := strings.TrimSpace(publisherSig.Get())
												ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(6))).Children(func() {
													for _, pub := range pubs {
														p := pub
														calendarChoiceChip(p.DisplayName(), iui.GlyphIcon(icons.MaterialPerson),
															func() bool { return cur == p.Name },
															func() { publisherSig.Set(p.Name) })
													}
												})
											})
										})
									}
									a.surveyOptionRow(locales.SurveyAnonymousAnswers(), locales.SurveyAnonymousHint(), anonymous)
									a.surveyOptionRow(locales.SurveyNotifySubscribers(), locales.SurveyNotifySubscribersHint(), notifySubs)
									a.surveyOptionRow(locales.SurveyHideResults(), locales.SurveyHideResultsHint(), hideResults)
									a.surveyOptionRow(locales.SurveySetEndDate(), locales.SurveyEndDateOptional(), hasEnded)
									ui.Dynamic(func() {
										if !hasEnded.Get() {
											return
										}
										ui.Field(locales.SurveyEndDate(), func() {
											ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))).Children(func() {
												ui.DateInput(ended).Style(s.Of(s.BorderWidth(0)))
												ui.TimeInput(ended).Label(locales.SurveyEndDate()).Style(s.Of(s.BorderWidth(0)))
											})
										})
									})
								})

								ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
									ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8))).Children(func() {
										ui.Text(locales.SurveyQuestions()).Style(s.Of(
											s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(iui.Dim), s.Grow(1),
										))
									})
									ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(6))).Children(func() {
										for _, kind := range []int{
											network.SurveyQuestionSingleChoice,
											network.SurveyQuestionMultipleChoice,
											network.SurveyQuestionYesNo,
											network.SurveyQuestionRating,
											network.SurveyQuestionFreeText,
										} {
											k := kind
											iui.Button("+ "+surveyQuestionTypeLabel(k), iui.ButtonOptions{
												Kind:     iui.KindQuiet,
												Size:     iui.SizeXSmall,
												Disabled: !editable.Get(),
												OnClick:  func() { addQuestion(k) },
											})
										}
									})
									ui.Dynamic(func() {
										rev.Get()
										if len(questions) == 0 {
											iui.EmptyState(iui.EmptyStateOptions{
												Icon:  iui.GlyphIcon(icons.MaterialQuiz),
												Title: locales.SurveyNoQuestionsYet(),
												Body:  locales.SurveyNoQuestionsHint(),
											})
											return
										}
										for i, q := range questions {
											index := i
											question := q
											a.surveyQuestionEditorCard(question, index, len(questions),
												func(kind int) { setKind(question, kind) },
												func(delta int) { moveQuestion(index, delta) },
												func() { removeQuestion(index) },
												func() { addOption(question) },
												func(optionIndex int) { removeOption(question, optionIndex) },
											)
										}
									})
									ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Justify(s.End), s.Padding(6, 0))).Children(func() {
										iui.ButtonPrimary(locales.Save(), iui.ButtonOptions{
											Size:     iui.SizeSmall,
											Disabled: saving.Get() || !editable.Get(),
											OnClick:  save,
										})
									})
								})
							}
						})
					})
				})
			})
		})
	})
}

// surveyOptionRow renders a labeled toggle row: title and hint on the left,
// switch on the right.
func (a *App) surveyOptionRow(label, hint string, on *ui.Signal[bool]) {
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
		s.Justify(s.SpaceBetween), s.Gap(12),
	)).Children(func() {
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			ui.Text(label).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
				s.TextColor(iui.BaseContent),
			))
			if hint != "" {
				ui.Text(hint).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
				))
			}
		})
		ui.Switch(on, "")
	})
}

// surveyQuestionEditorCard renders one question card with its type picker,
// option rows, and per-type settings.
func (a *App) surveyQuestionEditorCard(q *surveyQuestionEditor, index, total int, onKind func(int), onMove func(int), onRemove func(), onAddOption func(), onRemoveOption func(int)) {
	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Gap(10), s.Padding(12, 14),
		s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
	))
	card.Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(6),
		)).Children(func() {
			ui.Text(strconv.Itoa(index+1) + ". " + surveyQuestionTypeLabel(q.kind.Get())).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
				s.TextColor(iui.Dim), s.Grow(1), s.SingleLine(true),
			))
			iui.ButtonQuiet(locales.SurveyMoveUp(), iui.ButtonOptions{
				Size:     iui.SizeXSmall,
				Disabled: index == 0,
				OnClick:  func() { onMove(-1) },
			})
			iui.ButtonQuiet(locales.SurveyMoveDown(), iui.ButtonOptions{
				Size:     iui.SizeXSmall,
				Disabled: index >= total-1,
				OnClick:  func() { onMove(1) },
			})
			iui.ButtonQuiet(locales.Delete(), iui.ButtonOptions{
				Kind:    iui.KindDanger,
				Size:    iui.SizeXSmall,
				OnClick: onRemove,
			})
		})
		iui.TextField(q.title, iui.FieldOptions{Label: locales.SurveyQuestionTitleField()})
		iui.TextField(q.description, iui.FieldOptions{Label: locales.SurveyQuestionDescriptionOptional()})
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
			s.Justify(s.SpaceBetween), s.Gap(12),
		)).Children(func() {
			ui.Text(locales.SurveyQuestionRequired()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
				s.TextColor(iui.BaseContent), s.Grow(1),
			))
			ui.Switch(q.required, "")
		})
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(6))).Children(func() {
			for _, kind := range []int{
				network.SurveyQuestionSingleChoice,
				network.SurveyQuestionMultipleChoice,
				network.SurveyQuestionYesNo,
				network.SurveyQuestionRating,
				network.SurveyQuestionFreeText,
			} {
				k := kind
				calendarChoiceChip(surveyQuestionTypeLabel(k), surveyQuestionTypeIcon(k),
					func() bool { return q.kind.Get() == k },
					func() { onKind(k) })
			}
		})
		ui.Dynamic(func() {
			switch q.kind.Get() {
			case network.SurveyQuestionSingleChoice, network.SurveyQuestionMultipleChoice:
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6))).Children(func() {
					for oi, opt := range q.options {
						i := oi
						o := opt
						ui.Row().Style(s.Of(
							s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(6),
						)).Children(func() {
							ui.Box().Style(s.Of(s.Grow(1), s.MinWidth(0))).Children(func() {
								iui.TextField(o.label, iui.FieldOptions{
									Label: locales.SurveyOptionLabel() + " " + strconv.Itoa(i+1),
									Size:  iui.FieldSmall,
								})
							})
							iui.ButtonQuiet(locales.Delete(), iui.ButtonOptions{
								Kind:    iui.KindDanger,
								Size:    iui.SizeXSmall,
								OnClick: func() { onRemoveOption(i) },
							})
						})
					}
					if q.kind.Get() == network.SurveyQuestionMultipleChoice {
						iui.TextField(q.maxSelections, iui.FieldOptions{
							Label: locales.SurveyMaxSelectionsOptional(),
							Size:  iui.FieldSmall,
						})
					}
					iui.ButtonQuiet(locales.SurveyAddOption(), iui.ButtonOptions{
						Size:    iui.SizeXSmall,
						OnClick: onAddOption,
					})
				})
			case network.SurveyQuestionRating:
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Gap(8))).Children(func() {
					ui.Box().Style(s.Of(s.Grow(1), s.MinWidth(0))).Children(func() {
						iui.TextField(q.minValue, iui.FieldOptions{Label: locales.SurveyMinValue(), Size: iui.FieldSmall})
					})
					ui.Box().Style(s.Of(s.Grow(1), s.MinWidth(0))).Children(func() {
						iui.TextField(q.maxValue, iui.FieldOptions{Label: locales.SurveyMaxValue(), Size: iui.FieldSmall})
					})
				})
			case network.SurveyQuestionFreeText:
				iui.TextField(q.maxLength, iui.FieldOptions{
					Label: locales.SurveyMaxLengthOptional(),
					Size:  iui.FieldSmall,
				})
			}
		})
	})
}
