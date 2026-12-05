package writing

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/arifinoid/eng-geek/apps/api/internal/attempt"
	"github.com/arifinoid/eng-geek/apps/api/internal/feedback"
	"github.com/arifinoid/eng-geek/apps/api/internal/store"
)

const longAnswer = "My name is Tom and I am from Canada. I work as a software " +
	"engineer in a small company. I like reading books and playing football " +
	"with my friends on the weekend."

func TestSubmitRecordsGradedAttempt(t *testing.T) {
	activity := store.Activity{
		ID:         7,
		UnitID:     3,
		Type:       store.ActivityTypeWriting,
		Skill:      store.SkillWriting,
		Difficulty: 860,
		Content:    []byte(`{"prompt":"Introduce yourself.","min_words":20,"rubric":["task","grammar"],"model_answer":"Hi, I am Tom."}`),
	}
	unit := store.Unit{ID: 3, LevelCode: "A1"}
	scorer := &fakeScorer{result: feedback.Result{Score: 0.8, Summary: "solid"}}
	recorder := &fakeRecorder{result: attempt.Result{
		Attempt: store.Attempt{ID: 99, ProfileID: 1, ActivityID: 7, DurationSec: 42},
		Score:   0.8,
	}}

	service := NewService(&fakeStore{activity: activity, unit: unit}, scorer, recorder)
	result, err := service.Submit(context.Background(), Request{
		ProfileID:   1,
		ActivityID:  7,
		Text:        longAnswer,
		DurationSec: 42,
	})
	if err != nil {
		t.Fatalf("Submit() error = %v", err)
	}

	if result.Attempt.Attempt.ID != 99 {
		t.Fatalf("attempt id = %d, want 99", result.Attempt.Attempt.ID)
	}
	if result.Feedback.Score != 0.8 {
		t.Fatalf("feedback score = %v, want 0.8", result.Feedback.Score)
	}
	if recorder.got.Score != 0.8 {
		t.Fatalf("recorded score = %v, want 0.8", recorder.got.Score)
	}
	if recorder.got.DurationSec != 42 {
		t.Fatalf("recorded duration = %d, want 42", recorder.got.DurationSec)
	}
	if !strings.Contains(string(recorder.got.Feedback), `"score":0.8`) {
		t.Fatalf("stored feedback = %s", recorder.got.Feedback)
	}
	if scorer.got.Level != "A1" {
		t.Fatalf("level = %q, want A1", scorer.got.Level)
	}
	if scorer.got.Task != "Introduce yourself." {
		t.Fatalf("task = %q", scorer.got.Task)
	}
	if scorer.got.MinWords != 20 {
		t.Fatalf("min words = %d, want 20", scorer.got.MinWords)
	}
	if len(scorer.got.Rubric) != 2 {
		t.Fatalf("rubric = %v, want the activity rubric", scorer.got.Rubric)
	}
}

func TestSubmitRejectsShortAnswer(t *testing.T) {
	activity := store.Activity{
		ID:      7,
		UnitID:  3,
		Type:    store.ActivityTypeWriting,
		Content: []byte(`{"prompt":"Introduce yourself.","min_words":20}`),
	}
	recorder := &fakeRecorder{}
	service := NewService(
		&fakeStore{activity: activity, unit: store.Unit{LevelCode: "A1"}},
		&fakeScorer{},
		recorder,
	)

	_, err := service.Submit(context.Background(), Request{ProfileID: 1, ActivityID: 7, Text: "I am Tom."})
	var tooShort *TooShortError
	if !errors.As(err, &tooShort) {
		t.Fatalf("Submit() error = %v, want TooShortError", err)
	}
	if tooShort.Required != 20 || tooShort.Got != 3 {
		t.Fatalf("TooShortError = %+v", tooShort)
	}
	if recorder.got.ActivityID != 0 {
		t.Fatal("a short answer must not record an attempt")
	}
}

func TestSubmitRejectsEmptyAnswer(t *testing.T) {
	service := NewService(&fakeStore{}, &fakeScorer{}, &fakeRecorder{})
	if _, err := service.Submit(context.Background(), Request{ProfileID: 1, ActivityID: 7, Text: "   "}); !errors.Is(err, ErrInvalidText) {
		t.Fatalf("Submit() error = %v, want ErrInvalidText", err)
	}
}

func TestSubmitRejectsUnknownProfileBeforeGrading(t *testing.T) {
	scorer := &fakeScorer{}
	service := NewService(
		&fakeStore{profileErr: pgx.ErrNoRows},
		scorer,
		&fakeRecorder{},
	)

	_, err := service.Submit(context.Background(), Request{ProfileID: 404, ActivityID: 7, Text: longAnswer})
	if !errors.Is(err, attempt.ErrProfileNotFound) {
		t.Fatalf("Submit() error = %v, want ErrProfileNotFound", err)
	}
	if scorer.got.Text != "" {
		t.Fatal("an unknown profile must not be graded")
	}
}

func TestSubmitRejectsNonWritingActivity(t *testing.T) {
	activity := store.Activity{ID: 7, UnitID: 3, Type: store.ActivityTypeQuiz}
	scorer := &fakeScorer{}
	service := NewService(&fakeStore{activity: activity}, scorer, &fakeRecorder{})

	if _, err := service.Submit(context.Background(), Request{ProfileID: 1, ActivityID: 7, Text: longAnswer}); !errors.Is(err, ErrNotWriting) {
		t.Fatalf("Submit() error = %v, want ErrNotWriting", err)
	}
	if scorer.got.Text != "" {
		t.Fatal("a non-writing activity must not be graded")
	}
}

func TestSubmitStopsWhenGradingFails(t *testing.T) {
	activity := store.Activity{ID: 7, UnitID: 3, Type: store.ActivityTypeWriting}
	recorder := &fakeRecorder{}
	service := NewService(
		&fakeStore{activity: activity, unit: store.Unit{LevelCode: "A1"}},
		&fakeScorer{err: errors.New("boom")},
		recorder,
	)

	if _, err := service.Submit(context.Background(), Request{ProfileID: 1, ActivityID: 7, Text: longAnswer}); err == nil {
		t.Fatal("Submit() returned no error for a failing grader")
	}
	if recorder.got.ActivityID != 0 {
		t.Fatal("a failed grading must not record an attempt")
	}
}

func TestSubmitWithoutMinimumLength(t *testing.T) {
	activity := store.Activity{ID: 7, UnitID: 3, Type: store.ActivityTypeWriting}
	recorder := &fakeRecorder{result: attempt.Result{}}
	service := NewService(
		&fakeStore{activity: activity, unit: store.Unit{LevelCode: "A1"}},
		&fakeScorer{result: feedback.Result{Score: 0.5}},
		recorder,
	)

	if _, err := service.Submit(context.Background(), Request{ProfileID: 1, ActivityID: 7, Text: "Short but fine."}); err != nil {
		t.Fatalf("Submit() error = %v", err)
	}
	if recorder.got.Score != 0.5 {
		t.Fatalf("recorded score = %v, want 0.5", recorder.got.Score)
	}
}

func TestSubmitStoresFeedbackJSON(t *testing.T) {
	activity := store.Activity{ID: 7, UnitID: 3, Type: store.ActivityTypeWriting}
	recorder := &fakeRecorder{result: attempt.Result{}}
	service := NewService(
		&fakeStore{activity: activity, unit: store.Unit{LevelCode: "A1"}},
		&fakeScorer{result: feedback.Result{
			Score:    0.7,
			Summary:  "ok",
			Criteria: []feedback.Criterion{{Name: "task", Score: 0.8, Comment: "answers it"}},
		}},
		recorder,
	)

	if _, err := service.Submit(context.Background(), Request{ProfileID: 1, ActivityID: 7, Text: longAnswer}); err != nil {
		t.Fatalf("Submit() error = %v", err)
	}

	var stored feedback.Result
	if err := json.Unmarshal(recorder.got.Feedback, &stored); err != nil {
		t.Fatalf("stored feedback is not JSON: %v", err)
	}
	if stored.Score != 0.7 || len(stored.Criteria) != 1 {
		t.Fatalf("stored feedback = %+v", stored)
	}
}

type fakeStore struct {
	profile     store.Profile
	activity    store.Activity
	unit        store.Unit
	profileErr  error
	activityErr error
	unitErr     error
}

func (f *fakeStore) GetProfile(context.Context, int64) (store.Profile, error) {
	return f.profile, f.profileErr
}

func (f *fakeStore) GetActivity(context.Context, int64) (store.Activity, error) {
	return f.activity, f.activityErr
}

func (f *fakeStore) GetUnit(context.Context, int64) (store.Unit, error) {
	return f.unit, f.unitErr
}

type fakeScorer struct {
	result feedback.Result
	err    error
	got    feedback.Request
}

func (f *fakeScorer) GradeWriting(_ context.Context, req feedback.Request) (feedback.Result, error) {
	f.got = req
	return f.result, f.err
}

type fakeRecorder struct {
	result attempt.Result
	err    error
	got    attempt.Request
}

func (f *fakeRecorder) Record(_ context.Context, req attempt.Request) (attempt.Result, error) {
	f.got = req
	return f.result, f.err
}
