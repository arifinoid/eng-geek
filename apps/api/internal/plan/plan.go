// Package plan assembles the daily study plan: the profile's streak and study
// time, the vocab cards due for review, and the activities worth doing next.
package plan

import (
	"context"
	"time"

	"github.com/arifinoid/eng-geek/apps/api/internal/dashboard"
	"github.com/arifinoid/eng-geek/apps/api/internal/srs"
)

// DefaultMinutesTarget is the daily study budget in minutes.
const DefaultMinutesTarget = 30

// SuggestedActivities is how many activities the plan lists.
const SuggestedActivities = 3

// dueCardsLimit is how many due cards the plan embeds; DueCount reports the
// real total, which can be larger.
const dueCardsLimit int32 = 20

// Service composes the dashboard and the SRS queue into one daily plan.
type Service struct {
	dashboard *dashboard.Service
	srs       *srs.Service
}

// NewService builds a plan service.
func NewService(dashboard *dashboard.Service, srs *srs.Service) *Service {
	return &Service{dashboard: dashboard, srs: srs}
}

// Response is the daily plan payload.
type Response struct {
	Date          string                   `json:"date"`
	MinutesTarget int                      `json:"minutes_target"`
	StreakDays    int                      `json:"streak_days"`
	WeekMinutes   int32                    `json:"week_minutes"`
	Level         string                   `json:"level"`
	FocusSkill    string                   `json:"focus_skill"`
	DueCount      int                      `json:"due_count"`
	DueCards      []srs.Card               `json:"due_cards"`
	Activities    []dashboard.NextActivity `json:"activities"`
}

// Get builds the plan for a profile on the given day. now is used for the date
// and the review schedule; the dashboard's streak uses its own clock.
func (s *Service) Get(ctx context.Context, profileID int64, now time.Time) (Response, error) {
	dash, err := s.dashboard.Get(ctx, profileID, dashboard.DefaultWeeks)
	if err != nil {
		return Response{}, err
	}

	cards, err := s.srs.Due(ctx, profileID, dueCardsLimit)
	if err != nil {
		return Response{}, err
	}
	dueCount, err := s.srs.DueCount(ctx, profileID)
	if err != nil {
		return Response{}, err
	}

	activities := dash.NextActivities
	if len(activities) > SuggestedActivities {
		activities = activities[:SuggestedActivities]
	}

	return Response{
		Date:          now.In(location(dash.Profile.Timezone)).Format("2006-01-02"),
		MinutesTarget: DefaultMinutesTarget,
		StreakDays:    dash.StreakDays,
		WeekMinutes:   dash.WeekMinutes,
		Level:         dash.Level,
		FocusSkill:    weakestSkill(dash),
		DueCount:      dueCount,
		DueCards:      cards,
		Activities:    activities,
	}, nil
}

// weakestSkill picks the skill with the lowest rating so the plan starts from
// the biggest gap. Ties keep the dashboard's skill order.
func weakestSkill(dash dashboard.Response) string {
	best := dash.Skills[0]
	for _, skill := range dash.Skills[1:] {
		if skill.Rating < best.Rating {
			best = skill
		}
	}
	return best.Skill
}

func location(name string) *time.Location {
	if name == "" {
		return time.UTC
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return time.UTC
	}
	return loc
}
