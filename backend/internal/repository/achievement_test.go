package repository

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

// AwardMany replaces a loop of Award calls on the score-card path, so it has to
// keep that loop's answers: only new ids come back, held ones are skipped, and
// an unknown id is dropped rather than failing the batch on the foreign key.
func TestAchievementAwardManyReturnsOnlyNewAwards(t *testing.T) {
	pool := clubTestPool(t)
	repo := NewAchievementRepository(pool)
	ctx := context.Background()
	userID := newClubTestUser(t, pool, "achievement-award-many@example.test")

	got, err := repo.AwardMany(ctx, userID, []string{"first_card", "century", "no_such_achievement"})
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"first_card", "century"}, got)

	got, err = repo.AwardMany(ctx, userID, []string{"first_card", "century", "dedicated"})
	require.NoError(t, err)
	require.Equal(t, []string{"dedicated"}, got)

	got, err = repo.AwardMany(ctx, userID, nil)
	require.NoError(t, err)
	require.Empty(t, got)
}
