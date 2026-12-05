// Package writing grades a submitted writing answer with an AI provider and
// records the attempt. Grading happens before the attempt transaction: the
// attempt and its rating change still land in one transaction (see
// internal/attempt), and a failed grading never creates an attempt.
package writing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/arifinoid/eng-geek/apps/api/internal/attempt"
	"github.com/arifinoid/eng-geek/apps/api/internal/content"
	"github.com/arifinoid/eng-geek/apps/api/internal/feedback"
	"github.com/arifinoid/eng-geek/apps/api/internal/store"
)

// TooShortError reports an answer below the activity's minimum length.
type TooShortError struct {
	Required int
	Got      int
}

func (e *TooShortError) Error() string {
	return fmt.Sprintf("answer has %d words, minimum is %d", e.Got, e.Required)
}

var (
	// ErrNotWriting means the activity is not a writing activity.
	ErrNotWriting = errors.New("activity is not a writing activity")
	// ErrInvalidText means the submitted answer is empty.
	ErrInvalidText = errors.New("answer must not be empty")
	// ErrInvalidDuration means the submitted duration is negative.
	ErrInvalidDuration = errors.New("duration must not be negative")
)

// Store reads the profile, the activity and its unit.
type Store interface {
	GetProfile(ctx context.Context, id int64) (store.Profile, error)
	GetActivity(ctx context.Context, id int64) (store.Activity, error)
	GetUnit(ctx context.Context, id int64) (store.Unit, error)
}

// Scorer grades writing; it is satisfied by the feedback provider.
type Scorer interface {
	GradeWriting(ctx context.Context, req feedback.Request) (feedback.Result, error)
}

// Recorder stores the graded attempt; it is satisfied by the attempt service.
type Recorder interface {
	Record(ctx context.Context, req attempt.Request) (attempt.Result, error)
}

// Service grades and records writing submissions.
type Service struct {
	store    Store
	scorer   Scorer
	recorder Recorder
}

// NewService builds a writing service.
func NewService(store Store, scorer Scorer, recorder Recorder) *Service {
	return &Service{store: store, scorer: scorer, recorder: recorder}
}

// Request is one submitted answer.
type Request struct {
	ProfileID   int64
	ActivityID  int64
	Text        string
	DurationSec int32
}

// Result reports the graded attempt and the feedback stored with it.
type Result struct {
	Attempt  attempt.Result
	Feedback feedback.Result
}

// Submit validates the answer, grades it, then records the attempt. The graded
// score is the attempt score, so writing follows the same Elo path as quizzes.
func (s *Service) Submit(ctx context.Context, req Request) (Result, error) {
	text := strings.TrimSpace(req.Text)
	if text == "" {
		return Result{}, ErrInvalidText
	}
	if req.DurationSec < 0 {
		return Result{}, ErrInvalidDuration
	}

	// Check the profile before paying for a grading call.
	if _, err := s.store.GetProfile(ctx, req.ProfileID); errors.Is(err, pgx.ErrNoRows) {
		return Result{}, attempt.ErrProfileNotFound
	} else if err != nil {
		return Result{}, fmt.Errorf("get profile: %w", err)
	}

	activity, err := s.store.GetActivity(ctx, req.ActivityID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Result{}, attempt.ErrActivityNotFound
	}
	if err != nil {
		return Result{}, fmt.Errorf("get activity: %w", err)
	}
	if activity.Type != store.ActivityTypeWriting {
		return Result{}, ErrNotWriting
	}

	var body content.ActivityContent
	if len(activity.Content) > 0 {
		if err := json.Unmarshal(activity.Content, &body); err != nil {
			return Result{}, fmt.Errorf("parse activity content: %w", err)
		}
	}
	if body.MinWords != nil && len(strings.Fields(text)) < *body.MinWords {
		return Result{}, &TooShortError{Required: *body.MinWords, Got: len(strings.Fields(text))}
	}

	unit, err := s.store.GetUnit(ctx, activity.UnitID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Result{}, attempt.ErrActivityNotFound
	}
	if err != nil {
		return Result{}, fmt.Errorf("get unit: %w", err)
	}

	graded, err := s.scorer.GradeWriting(ctx, feedback.Request{
		Level:       unit.LevelCode,
		Task:        stringValue(body.Prompt),
		Rubric:      body.Rubric,
		ModelAnswer: stringValue(body.ModelAnswer),
		Text:        text,
		MinWords:    intValue(body.MinWords),
	})
	if err != nil {
		return Result{}, err
	}

	stored, err := graded.Marshal()
	if err != nil {
		return Result{}, fmt.Errorf("encode feedback: %w", err)
	}

	recorded, err := s.recorder.Record(ctx, attempt.Request{
		ProfileID:   req.ProfileID,
		ActivityID:  req.ActivityID,
		Score:       graded.Score,
		DurationSec: req.DurationSec,
		Feedback:    stored,
	})
	if err != nil {
		return Result{}, err
	}

	return Result{Attempt: recorded, Feedback: graded}, nil
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func intValue(value *int) int {
	if value == nil {
		return 0
	}
	return *value
}
