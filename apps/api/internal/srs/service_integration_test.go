//go:build integration

package srs

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/arifinoid/eng-geek/apps/api/internal/store"
)

// These tests run against a real Postgres with the seeder applied:
//
//	TEST_DATABASE_URL="$TEST_DATABASE_URL" go -C apps/api test -tags integration ./internal/srs/
func TestReviewReschedulesCard(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	queries := store.New(pool)
	service := NewService(queries)

	profile := firstProfile(t, ctx, queries)
	card := firstCard(t, ctx, service, profile.ID)
	before, err := service.Due(ctx, profile.ID, DefaultDueLimit)
	if err != nil {
		t.Fatalf("Due() error = %v", err)
	}
	if len(before) == 0 {
		t.Fatal("expected at least one due card")
	}

	now := time.Now().UTC()
	updated, err := service.Review(ctx, profile.ID, card.VocabID, 2, now)
	if err != nil {
		t.Fatalf("Review() error = %v", err)
	}
	if updated.Reps != card.Reps+1 {
		t.Fatalf("Reps = %d, want %d", updated.Reps, card.Reps+1)
	}
	if card.Reps == 0 && updated.IntervalDays != 1 {
		t.Fatalf("IntervalDays = %d, want 1 on the first good review", updated.IntervalDays)
	}
	if want := now.AddDate(0, 0, updated.IntervalDays); !updated.DueAt.Equal(want) {
		t.Fatalf("DueAt = %v, want %v", updated.DueAt, want)
	}
}

func TestReviewForgotCardRepeatsSoon(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	queries := store.New(pool)
	service := NewService(queries)

	profile := firstProfile(t, ctx, queries)
	card := firstCard(t, ctx, service, profile.ID)
	now := time.Now().UTC()

	updated, err := service.Review(ctx, profile.ID, card.VocabID, 0, now)
	if err != nil {
		t.Fatalf("Review() error = %v", err)
	}
	if updated.Lapses != card.Lapses+1 {
		t.Fatalf("Lapses = %d, want %d", updated.Lapses, card.Lapses+1)
	}
	if !updated.DueAt.Equal(now.Add(10 * time.Minute)) {
		t.Fatalf("DueAt = %v, want now + 10m", updated.DueAt)
	}
}

func TestReviewValidation(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	queries := store.New(pool)
	service := NewService(queries)

	profile := firstProfile(t, ctx, queries)
	card := firstCard(t, ctx, service, profile.ID)

	if _, err := service.Review(ctx, profile.ID, card.VocabID, 4, time.Now()); !errors.Is(err, ErrInvalidGrade) {
		t.Fatalf("grade 4 error = %v, want ErrInvalidGrade", err)
	}
	if _, err := service.Review(ctx, profile.ID, -1, 2, time.Now()); !errors.Is(err, ErrCardNotFound) {
		t.Fatalf("unknown card error = %v, want ErrCardNotFound", err)
	}
}

func TestDueCount(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	queries := store.New(pool)
	service := NewService(queries)

	profile := firstProfile(t, ctx, queries)
	if _, err := service.DueCount(ctx, profile.ID); err != nil {
		t.Fatalf("DueCount() error = %v", err)
	}
}

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func firstProfile(t *testing.T, ctx context.Context, queries *store.Queries) store.Profile {
	t.Helper()

	profiles, err := queries.ListProfilesByHousehold(ctx, 1)
	if err != nil {
		t.Fatalf("list profiles: %v", err)
	}
	if len(profiles) == 0 {
		t.Skip("no profiles; run the seeder first")
	}
	return profiles[0]
}

func firstCard(t *testing.T, ctx context.Context, service *Service, profileID int64) Card {
	t.Helper()

	cards, err := service.Due(ctx, profileID, DefaultDueLimit)
	if err != nil {
		t.Fatalf("due cards: %v", err)
	}
	if len(cards) == 0 {
		t.Skip("no due cards; run the seeder first")
	}
	return cards[0]
}
