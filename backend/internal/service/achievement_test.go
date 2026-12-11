package service

import (
	"context"
	"testing"

	"github.com/jnnngs/sub-12/backend/internal/model"
	"github.com/stretchr/testify/require"
)

type achievementRepoStub struct {
	awarded    []string
	awardCalls int
	held       map[string]bool
}

func (s *achievementRepoStub) AwardMany(_ context.Context, _ string, achievementIDs []string) ([]string, error) {
	s.awardCalls++
	var fresh []string
	for _, id := range achievementIDs {
		if s.held[id] {
			continue
		}
		s.awarded = append(s.awarded, id)
		fresh = append(fresh, id)
	}
	return fresh, nil
}

func (s *achievementRepoStub) Award(_ context.Context, _ string, achievementID string) (bool, error) {
	s.awardCalls++
	if s.held[achievementID] {
		return false, nil
	}
	s.awarded = append(s.awarded, achievementID)
	return true, nil
}

func (s *achievementRepoStub) ListForUser(context.Context, string) ([]*model.UserAchievement, error) {
	return nil, nil
}

func (s *achievementRepoStub) GetDef(context.Context, string) (*model.AchievementDef, error) {
	return nil, nil
}

func (s *achievementRepoStub) ListDefs(context.Context) ([]*model.AchievementDef, error) {
	return nil, nil
}

type cardCountRepoStub struct {
	cardCount   int
	leagueCount int
}

func (s cardCountRepoStub) GetCardCount(context.Context, string) (int, error) {
	return s.cardCount, nil
}

func (s cardCountRepoStub) GetLeagueCardCount(context.Context, string) (int, error) {
	return s.leagueCount, nil
}

type followCountRepoStub struct {
	following int
	followers int
}

func (s followCountRepoStub) CountFollowing(context.Context, string) (int, error) {
	return s.following, nil
}

func (s followCountRepoStub) CountFollowers(context.Context, string) (int, error) {
	return s.followers, nil
}

type commentCountRepoStub struct {
	count int
}

func (s commentCountRepoStub) CountByUser(context.Context, string) (int, error) {
	return s.count, nil
}

type pelletTestCountRepoStub struct {
	count int
}

func (s pelletTestCountRepoStub) CountByUser(context.Context, string) (int, error) {
	return s.count, nil
}

type likeCountRepoStub struct {
	given    int
	received int
}

func (s likeCountRepoStub) CountGivenByUser(context.Context, string) (int, error) {
	return s.given, nil
}

func (s likeCountRepoStub) CountReceivedByOwner(context.Context, string) (int, error) {
	return s.received, nil
}

func TestAchievementServiceEvaluateForScoreCardAwardsExpandedMilestones(t *testing.T) {
	repo := &achievementRepoStub{}
	service := &AchievementService{
		achievements: repo,
		cards: cardCountRepoStub{
			cardCount:   100,
			leagueCount: 10,
		},
	}
	leagueRoundID := "round-1"

	service.EvaluateForScoreCard(context.Background(), "user-1", &model.ScoreCard{
		TotalScore:    205,
		XCount:        15,
		LeagueRoundID: &leagueRoundID,
	})

	require.Subset(t, repo.awarded, []string{
		"double_century",
		"x_machine",
		"range_regular",
		"century_club",
		"league_regular",
	})
}

type starLevelRepoStub struct{ calls int }

func (s *starLevelRepoStub) UpdateStarLevel(context.Context, string) error {
	s.calls++
	return nil
}

// A user with a long history re-qualifies for most milestones on every card;
// the evaluation must cost one award round trip, not one per rule, and must
// only refresh the star level when something new was granted.
func TestAchievementServiceEvaluateForScoreCardAwardsInOneRoundTrip(t *testing.T) {
	leagueRoundID := "round-1"
	card := &model.ScoreCard{TotalScore: 205, XCount: 15, LeagueRoundID: &leagueRoundID}

	repo := &achievementRepoStub{held: map[string]bool{}}
	stars := &starLevelRepoStub{}
	svc := &AchievementService{achievements: repo, cards: cardCountRepoStub{cardCount: 100, leagueCount: 10}, starLevel: stars}

	svc.EvaluateForScoreCard(context.Background(), "user-1", card)
	require.Equal(t, 1, repo.awardCalls)
	require.Equal(t, 1, stars.calls)
	require.Len(t, repo.awarded, 12)

	for _, id := range repo.awarded {
		repo.held[id] = true
	}
	repo.awarded, repo.awardCalls = nil, 0
	svc.EvaluateForScoreCard(context.Background(), "user-1", card)
	require.Equal(t, 1, repo.awardCalls)
	require.Empty(t, repo.awarded)
	require.Equal(t, 1, stars.calls, "nothing new was granted, so the star level is left alone")
}

func TestAchievementServiceEvaluateForCommunityMilestonesAwardsExpandedThresholds(t *testing.T) {
	t.Run("follow milestone", func(t *testing.T) {
		repo := &achievementRepoStub{}
		service := &AchievementService{achievements: repo, follows: followCountRepoStub{following: 3, followers: 25}}

		service.EvaluateForFollow(context.Background(), "follower-1", "user-1")

		require.Contains(t, repo.awarded, "well_known")
	})

	t.Run("comment milestone", func(t *testing.T) {
		repo := &achievementRepoStub{}
		service := &AchievementService{achievements: repo, comments: commentCountRepoStub{count: 25}}

		service.EvaluateForComment(context.Background(), "user-1")

		require.Contains(t, repo.awarded, "discussion_leader")
	})

	t.Run("pellet test milestone", func(t *testing.T) {
		repo := &achievementRepoStub{}
		service := &AchievementService{achievements: repo, pelletTests: pelletTestCountRepoStub{count: 10}}

		service.EvaluateForPelletTest(context.Background(), "user-1")

		require.Contains(t, repo.awarded, "pellet_master")
	})

	t.Run("likes given milestone", func(t *testing.T) {
		repo := &achievementRepoStub{}
		service := &AchievementService{achievements: repo, likes: likeCountRepoStub{given: 50}}

		service.EvaluateForLikeGiven(context.Background(), "user-1")

		require.Contains(t, repo.awarded, "tastemaker")
	})

	t.Run("likes received milestone", func(t *testing.T) {
		repo := &achievementRepoStub{}
		service := &AchievementService{achievements: repo, likes: likeCountRepoStub{received: 50}}

		service.EvaluateForLikeReceived(context.Background(), "user-1")

		require.Contains(t, repo.awarded, "in_the_spotlight")
	})
}
