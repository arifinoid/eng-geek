package plan

import (
	"testing"

	"github.com/arifinoid/eng-geek/apps/api/internal/dashboard"
)

func TestWeakestSkillPicksLowestRating(t *testing.T) {
	dash := dashboard.Response{Skills: []dashboard.SkillRating{
		{Skill: "listening", Rating: 900},
		{Skill: "reading", Rating: 750},
		{Skill: "writing", Rating: 1100},
		{Skill: "speaking", Rating: 800},
	}}

	if got := weakestSkill(dash); got != "reading" {
		t.Fatalf("weakestSkill() = %q, want reading", got)
	}
}

func TestWeakestSkillKeepsOrderOnTies(t *testing.T) {
	dash := dashboard.Response{Skills: []dashboard.SkillRating{
		{Skill: "listening", Rating: 800},
		{Skill: "reading", Rating: 800},
		{Skill: "writing", Rating: 800},
		{Skill: "speaking", Rating: 800},
	}}

	if got := weakestSkill(dash); got != "listening" {
		t.Fatalf("weakestSkill() = %q, want listening", got)
	}
}
