package srs

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/arifinoid/eng-geek/apps/api/internal/store"
)

var (
	// ErrInvalidGrade is returned when a review grade is outside 0..3.
	ErrInvalidGrade = errors.New("grade must be between 0 and 3")
	// ErrCardNotFound is returned when the profile does not own the card.
	ErrCardNotFound = errors.New("card not found")
)

// DefaultDueLimit is how many due cards a caller gets without asking.
const DefaultDueLimit int32 = 20

// MaxDueLimit caps the due-card page size.
const MaxDueLimit int32 = 50

// Card is one vocab card with its scheduling state, as the API returns it.
type Card struct {
	VocabID      int64     `json:"vocab_id"`
	Term         string    `json:"term"`
	Meaning      string    `json:"meaning"`
	Example      *string   `json:"example"`
	DueAt        time.Time `json:"due_at"`
	IntervalDays int       `json:"interval_days"`
	Ease         float64   `json:"ease"`
	Reps         int       `json:"reps"`
	Lapses       int       `json:"lapses"`
}

// Service reads and writes SRS cards. A review only reschedules the card; it
// never changes a skill rating (see CLAUDE.md).
type Service struct {
	queries *store.Queries
}

// NewService builds a card service over the generated queries.
func NewService(queries *store.Queries) *Service {
	return &Service{queries: queries}
}

// Due returns the cards due for review, oldest first. limit <= 0 falls back to
// DefaultDueLimit and is capped at MaxDueLimit.
func (s *Service) Due(ctx context.Context, profileID int64, limit int32) ([]Card, error) {
	if limit <= 0 {
		limit = DefaultDueLimit
	}
	if limit > MaxDueLimit {
		limit = MaxDueLimit
	}
	rows, err := s.queries.DueCards(ctx, store.DueCardsParams{ProfileID: profileID, Lim: limit})
	if err != nil {
		return nil, fmt.Errorf("due cards: %w", err)
	}
	cards := make([]Card, 0, len(rows))
	for _, row := range rows {
		cards = append(cards, newCard(
			row.VocabID, row.Term, row.Meaning, row.Example, row.DueAt,
			row.IntervalDays, row.Ease, row.Reps, row.Lapses,
		))
	}
	return cards, nil
}

// DueCount returns how many cards are due without loading them.
func (s *Service) DueCount(ctx context.Context, profileID int64) (int, error) {
	count, err := s.queries.CountDueCards(ctx, profileID)
	if err != nil {
		return 0, fmt.Errorf("count due cards: %w", err)
	}
	return int(count), nil
}

// Review applies a grade to one of the profile's cards and reschedules it. now
// is passed in so scheduling stays deterministic in tests.
func (s *Service) Review(
	ctx context.Context,
	profileID, vocabID int64,
	grade int,
	now time.Time,
) (Card, error) {
	if grade < 0 || grade > 3 {
		return Card{}, ErrInvalidGrade
	}

	row, err := s.queries.GetCard(ctx, store.GetCardParams{ProfileID: profileID, VocabID: vocabID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Card{}, ErrCardNotFound
	}
	if err != nil {
		return Card{}, fmt.Errorf("get card: %w", err)
	}

	updated, dueAt := Review(State{
		IntervalDays: int(row.IntervalDays),
		Ease:         row.Ease,
		Reps:         int(row.Reps),
		Lapses:       int(row.Lapses),
	}, grade, now)

	if err := s.queries.ReviewCard(ctx, store.ReviewCardParams{
		ProfileID:    profileID,
		VocabID:      vocabID,
		DueAt:        pgtype.Timestamptz{Time: dueAt, Valid: true},
		IntervalDays: int32(updated.IntervalDays),
		Ease:         updated.Ease,
		Reps:         int32(updated.Reps),
		Lapses:       int32(updated.Lapses),
	}); err != nil {
		return Card{}, fmt.Errorf("review card: %w", err)
	}

	card := newCard(
		row.VocabID, row.Term, row.Meaning, row.Example, row.DueAt,
		row.IntervalDays, row.Ease, row.Reps, row.Lapses,
	)
	card.DueAt = dueAt
	card.IntervalDays = updated.IntervalDays
	card.Ease = updated.Ease
	card.Reps = updated.Reps
	card.Lapses = updated.Lapses
	return card, nil
}

func newCard(
	vocabID int64,
	term, meaning string,
	example pgtype.Text,
	dueAt pgtype.Timestamptz,
	intervalDays int32,
	ease float64,
	reps, lapses int32,
) Card {
	card := Card{
		VocabID:      vocabID,
		Term:         term,
		Meaning:      meaning,
		DueAt:        dueAt.Time,
		IntervalDays: int(intervalDays),
		Ease:         ease,
		Reps:         int(reps),
		Lapses:       int(lapses),
	}
	if example.Valid {
		value := example.String
		card.Example = &value
	}
	return card
}
