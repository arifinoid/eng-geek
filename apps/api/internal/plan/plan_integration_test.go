//go:build integration

package plan

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/arifinoid/eng-geek/apps/api/internal/dashboard"
	"github.com/arifinoid/eng-geek/apps/api/internal/srs"
	"github.com/arifinoid/eng-geek/apps/api/internal/store"
)

// These tests run against a real Postgres with the seeder applied:
//
//	TEST_DATABASE_URL="$TEST_DATABASE_URL" go -C apps/api test -tags integration ./internal/plan/
func TestGetBuildsDailyPlan(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	queries := store.New(pool)
	service := NewService(dashboard.NewService(queries), srs.NewService(queries))

	profile := firstProfile(t, ctx, queries)
	response, err := service.Get(ctx, profile.ID, time.Now())
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}

	if response.Date == "" {
		t.Fatal("Date is empty")
	}
	if response.MinutesTarget != DefaultMinutesTarget {
		t.Fatalf("MinutesTarget = %d, want %d", response.MinutesTarget, DefaultMinutesTarget)
	}
	if response.Level == "" {
		t.Fatal("Level is empty")
	}
	if response.FocusSkill == "" {
		t.Fatal("FocusSkill is empty")
	}
	if len(response.Activities) > SuggestedActivities {
		t.Fatalf("Activities = %d, want at most %d", len(response.Activities), SuggestedActivities)
	}
	if response.DueCount < len(response.DueCards) {
		t.Fatalf("DueCount = %d, want at least %d embedded cards", response.DueCount, len(response.DueCards))
	}
}

func TestGetUnknownProfile(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	queries := store.New(pool)
	service := NewService(dashboard.NewService(queries), srs.NewService(queries))

	if _, err := service.Get(ctx, -1, time.Now()); !errors.Is(err, dashboard.ErrProfileNotFound) {
		t.Fatalf("Get() error = %v, want ErrProfileNotFound", err)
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
