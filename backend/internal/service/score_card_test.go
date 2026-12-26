package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jnnngs/sub-12/backend/internal/model"
	"github.com/jnnngs/sub-12/backend/internal/repository"
)

// mockScoreCardRepo is a minimal stub that lets us test service-level
// validation without hitting the database.
type mockScoreCardRepo struct {
	createCalled         bool
	createDraftCalled    bool
	graduateCalled       bool
	updateCalled         bool
	updateRotationCalled bool
	deleteCalled         bool
	lastTotal            int16
	lastXCount           int16
	lastUpdateInput      *model.UpdateScoreCardInput
	lastRotation         int16
	submitToLeagueCalled bool
	submitToEventCalled  bool
	// card is returned from GetByID; if nil, a placeholder is returned.
	card *model.ScoreCard
	// priorStats overrides the GetPriorScoreStats response when non-nil.
	priorStats *repository.PriorScoreStats
	// gearLabels overrides GetGearLabels when set; the activity ingest path
	// uses this to label posts with rifle/pellet names.
	rifleLabel  string
	pelletLabel string
}

func (m *mockScoreCardRepo) Create(_ context.Context, _ string, _ *model.CreateScoreCardInput, total, xCount int16, _ int) (*model.ScoreCard, error) {
	m.createCalled = true
	m.lastTotal = total
	m.lastXCount = xCount
	return &model.ScoreCard{ID: "test-id", TotalScore: total, XCount: xCount, Verification: "verified"}, nil
}
func (m *mockScoreCardRepo) CreateDraft(_ context.Context, _ string, _ *model.QuickCreateScoreCardInput) (*model.ScoreCard, error) {
	m.createDraftCalled = true
	return &model.ScoreCard{ID: "draft-id", IsDraft: true, Verification: "pending"}, nil
}
func (m *mockScoreCardRepo) Graduate(_ context.Context, _, _ string, _ *string, _ int) (*model.ScoreCard, error) {
	m.graduateCalled = true
	if m.card != nil {
		m.card.IsDraft = false
		return m.card, nil
	}
	return &model.ScoreCard{ID: "test-id", IsDraft: false, Verification: "verified"}, nil
}
func (m *mockScoreCardRepo) GetByID(_ context.Context, _, _ string) (*model.ScoreCard, error) {
	if m.card != nil {
		return m.card, nil
	}
	return &model.ScoreCard{ID: "test-id"}, nil
}
func (m *mockScoreCardRepo) GetPublicByID(_ context.Context, _ string) (*model.ScoreCard, error) {
	if m.card != nil {
		return m.card, nil
	}
	return &model.ScoreCard{ID: "test-id"}, nil
}
func (m *mockScoreCardRepo) ListByUser(_ context.Context, _ string, _, _ int, _ string, _ string) ([]*model.ScoreCardSummary, error) {
	return nil, nil
}
func (m *mockScoreCardRepo) GetDraftCount(_ context.Context, _ string) (int, error) { return 0, nil }
func (m *mockScoreCardRepo) UpdateImageURL(_ context.Context, _, _, _ string) error { return nil }
func (m *mockScoreCardRepo) UpdateImageRotation(_ context.Context, _, _ string, rotation int16) (*model.ScoreCard, error) {
	m.updateRotationCalled = true
	m.lastRotation = rotation
	return &model.ScoreCard{ID: "test-id", CardImageRotation: int(rotation)}, nil
}
func (m *mockScoreCardRepo) Update(_ context.Context, _, _ string, input *model.UpdateScoreCardInput, total, xCount int16) (*model.ScoreCard, error) {
	m.updateCalled = true
	m.lastUpdateInput = input
	m.lastTotal = total
	m.lastXCount = xCount
	return &model.ScoreCard{ID: "test-id", TotalScore: total, XCount: xCount, Verification: "pending"}, nil
}
func (m *mockScoreCardRepo) Delete(_ context.Context, _, _ string) error {
	m.deleteCalled = true
	return nil
}
func (m *mockScoreCardRepo) IsPersonalBest(_ context.Context, _, _ string, _ int16) (bool, error) {
	return false, nil
}
func (m *mockScoreCardRepo) GetPriorScoreStats(_ context.Context, _, _ string) (*repository.PriorScoreStats, error) {
	if m.priorStats != nil {
		return m.priorStats, nil
	}
	return &repository.PriorScoreStats{}, nil
}
func (m *mockScoreCardRepo) GetGearLabels(_ context.Context, _ string) (string, string, error) {
	return m.rifleLabel, m.pelletLabel, nil
}
func (m *mockScoreCardRepo) SubmitToLeague(_ context.Context, _, _, _ string) (*model.ScoreCard, error) {
	m.submitToLeagueCalled = true
	if m.card != nil {
		return m.card, nil
	}
	return &model.ScoreCard{ID: "test-id"}, nil
}
func (m *mockScoreCardRepo) SubmitToEvent(_ context.Context, _, _, participantID, _ string, _ *string) (*model.ScoreCard, error) {
	m.submitToEventCalled = true
	if m.card != nil {
		m.card.EventParticipantID = &participantID
		return m.card, nil
	}
	return &model.ScoreCard{ID: "test-id", EventParticipantID: &participantID}, nil
}
func (m *mockScoreCardRepo) SetVerification(_ context.Context, _, _ string) error { return nil }
func (m *mockScoreCardRepo) GetExistingCardForParticipant(_ context.Context, _ string) (*model.ScoreCard, error) {
	return nil, repository.ErrNotFound
}

// mockLeagueRepo implements LeagueConfigRepo for lock-policy tests.
type mockLeagueRepo struct {
	cfg             *model.LeagueConfig
	isMember        bool
	submissionCount int
	adminIDs        []string
	league          *model.League
	roundClosed     bool
	reopenRecorded  bool
}

func (m *mockLeagueRepo) RoundAcceptsCards(_ context.Context, _ string) (bool, error) {
	return !m.roundClosed, nil
}

func (m *mockLeagueRepo) GetConfigByRoundID(_ context.Context, _ string) (*model.LeagueConfig, error) {
	return m.cfg, nil
}
func (m *mockLeagueRepo) CountUserSubmissionsForRound(_ context.Context, _, _ string) (int, error) {
	return m.submissionCount, nil
}
func (m *mockLeagueRepo) GetLeagueIDByRoundID(_ context.Context, _ string) (string, error) {
	return "league-1", nil
}
func (m *mockLeagueRepo) GetByID(_ context.Context, _ string) (*model.League, error) {
	return m.league, nil
}
func (m *mockLeagueRepo) IsMember(_ context.Context, _, _ string) (bool, error) {
	return m.isMember, nil
}
func (m *mockLeagueRepo) ListAdminIDs(_ context.Context, _ string) ([]string, error) {
	return m.adminIDs, nil
}
func (m *mockLeagueRepo) RecordOwnerReopen(_ context.Context, _, _ string) error {
	m.reopenRecorded = true
	return nil
}

func newTestService(repo *mockScoreCardRepo) *ScoreCardService {
	return &ScoreCardService{cards: repo}
}

// --- Create tests ---

func TestCreate_ValidInput(t *testing.T) {
	repo := &mockScoreCardRepo{}
	svc := newTestService(repo)

	scores := make([]int16, 25)
	xs := make([]bool, 25)
	for i := range 25 {
		scores[i] = 8
	}
	scores[0] = 10
	xs[0] = true

	card, err := svc.Create(context.Background(), "user1", &model.CreateScoreCardInput{
		ShotAt:     "2025-01-01",
		ShotScores: scores,
		ShotXs:     xs,
	})

	require.NoError(t, err)
	assert.True(t, repo.createCalled)
	assert.Equal(t, int16(202), card.TotalScore) // 10 + 24*8
	assert.Equal(t, int16(1), card.XCount)
}

func TestCreate_WrongShotCount(t *testing.T) {
	svc := newTestService(&mockScoreCardRepo{})

	_, err := svc.Create(context.Background(), "user1", &model.CreateScoreCardInput{
		ShotAt:     "2025-01-01",
		ShotScores: make([]int16, 10), // wrong count
		ShotXs:     make([]bool, 10),
	})
	assert.ErrorIs(t, err, ErrInvalidCard)
}

func TestCreate_ScoreOutOfRange(t *testing.T) {
	svc := newTestService(&mockScoreCardRepo{})

	scores := make([]int16, 25)
	scores[5] = 11 // out of range

	_, err := svc.Create(context.Background(), "user1", &model.CreateScoreCardInput{
		ShotAt:     "2025-01-01",
		ShotScores: scores,
		ShotXs:     make([]bool, 25),
	})
	assert.ErrorIs(t, err, ErrInvalidCard)
	assert.Contains(t, err.Error(), "shot 6")
}

func TestCreate_MissingShotAt(t *testing.T) {
	svc := newTestService(&mockScoreCardRepo{})

	_, err := svc.Create(context.Background(), "user1", &model.CreateScoreCardInput{
		ShotScores: make([]int16, 25),
		ShotXs:     make([]bool, 25),
	})
	assert.ErrorIs(t, err, ErrInvalidCard)
}

// --- Update tests ---

func TestUpdate_ValidInput(t *testing.T) {
	repo := &mockScoreCardRepo{}
	svc := newTestService(repo)

	scores := make([]int16, 25)
	xs := make([]bool, 25)
	for i := range 25 {
		scores[i] = 10
		xs[i] = true
	}

	card, err := svc.Update(context.Background(), "card1", "user1", &model.UpdateScoreCardInput{
		ShotAt:     "2025-01-01",
		ShotScores: scores,
		ShotXs:     xs,
	})

	require.NoError(t, err)
	assert.True(t, repo.updateCalled)
	assert.Equal(t, int16(250), card.TotalScore)
	assert.Equal(t, int16(25), card.XCount)
}

// A shooter whose round is full can still keep the card by dropping its league
// link. The empty string is the "make this personal" signal; it has to reach
// the repository, which is the only thing that can clear the column.
func TestUpdate_DetachFromLeagueRound(t *testing.T) {
	roundID := "round-1"
	repo := &mockScoreCardRepo{card: &model.ScoreCard{ID: "card1", IsDraft: true, LeagueRoundID: &roundID}}
	svc := &ScoreCardService{cards: repo, leagueRepo: &mockLeagueRepo{cfg: &model.LeagueConfig{MaxSubmissionsPerRound: 1}}}

	detach := ""
	_, err := svc.Update(context.Background(), "card1", "user1", &model.UpdateScoreCardInput{
		ShotAt:        "2025-01-01",
		ShotScores:    make([]int16, 25),
		ShotXs:        make([]bool, 25),
		LeagueRoundID: &detach,
	})
	require.NoError(t, err)
	assert.True(t, repo.updateCalled)
	require.NotNil(t, repo.lastUpdateInput.LeagueRoundID)
	assert.Equal(t, "", *repo.lastUpdateInput.LeagueRoundID)
}

// The refine form echoes the card's own round back on every save. That must
// read as "leave it alone", not as a re-submission.
func TestUpdate_SameLeagueRoundIsNoChange(t *testing.T) {
	roundID := "round-1"
	repo := &mockScoreCardRepo{card: &model.ScoreCard{ID: "card1", IsDraft: true, LeagueRoundID: &roundID}}
	svc := &ScoreCardService{cards: repo, leagueRepo: &mockLeagueRepo{}}

	same := roundID
	_, err := svc.Update(context.Background(), "card1", "user1", &model.UpdateScoreCardInput{
		ShotAt:        "2025-01-01",
		ShotScores:    make([]int16, 25),
		ShotXs:        make([]bool, 25),
		LeagueRoundID: &same,
	})
	require.NoError(t, err)
	assert.Nil(t, repo.lastUpdateInput.LeagueRoundID)
}

// Moving a card between rounds would bypass the membership, cap and
// image-required checks that SubmitToLeague runs, so PATCH refuses it.
func TestUpdate_MoveToDifferentRoundRejected(t *testing.T) {
	roundID := "round-1"
	repo := &mockScoreCardRepo{card: &model.ScoreCard{ID: "card1", LeagueRoundID: &roundID}}
	svc := &ScoreCardService{cards: repo, leagueRepo: &mockLeagueRepo{}}

	other := "round-2"
	_, err := svc.Update(context.Background(), "card1", "user1", &model.UpdateScoreCardInput{
		ShotAt:        "2025-01-01",
		ShotScores:    make([]int16, 25),
		ShotXs:        make([]bool, 25),
		LeagueRoundID: &other,
	})
	assert.ErrorIs(t, err, ErrInvalidCard)
	assert.False(t, repo.updateCalled)
}

// --- club re-homing ---

type mockClubRepo struct {
	isMember bool
	called   bool
}

func (m *mockClubRepo) IsMember(_ context.Context, _, _ string) (bool, error) {
	m.called = true
	return m.isMember, nil
}

func updateWithClub(clubID string) *model.UpdateScoreCardInput {
	return &model.UpdateScoreCardInput{
		ShotAt:     "2025-01-01",
		ShotScores: make([]int16, 25),
		ShotXs:     make([]bool, 25),
		ClubID:     &clubID,
	}
}

// A card captured against a club must be movable to another club the shooter
// belongs to — the context picker offers every club they are in.
func TestUpdate_RehomeToAnotherClub(t *testing.T) {
	current := "club-1"
	repo := &mockScoreCardRepo{card: &model.ScoreCard{ID: "card1", ClubID: &current}}
	svc := &ScoreCardService{cards: repo, clubs: &mockClubRepo{isMember: true}}

	_, err := svc.Update(context.Background(), "card1", "user1", updateWithClub("club-2"))
	require.NoError(t, err)
	require.NotNil(t, repo.lastUpdateInput.ClubID)
	assert.Equal(t, "club-2", *repo.lastUpdateInput.ClubID)
}

// The empty string takes the card out of its club, the same "omit to keep,
// empty to clear" convention the league round uses.
func TestUpdate_DetachFromClub(t *testing.T) {
	current := "club-1"
	repo := &mockScoreCardRepo{card: &model.ScoreCard{ID: "card1", ClubID: &current}}
	clubs := &mockClubRepo{isMember: true}
	svc := &ScoreCardService{cards: repo, clubs: clubs}

	_, err := svc.Update(context.Background(), "card1", "user1", updateWithClub(""))
	require.NoError(t, err)
	require.NotNil(t, repo.lastUpdateInput.ClubID)
	assert.Equal(t, "", *repo.lastUpdateInput.ClubID)
	assert.False(t, clubs.called, "leaving a club needs no membership check")
}

// Echoing the card's own club back reads as "leave it alone".
func TestUpdate_SameClubIsNoChange(t *testing.T) {
	current := "club-1"
	repo := &mockScoreCardRepo{card: &model.ScoreCard{ID: "card1", ClubID: &current}}
	clubs := &mockClubRepo{isMember: true}
	svc := &ScoreCardService{cards: repo, clubs: clubs}

	_, err := svc.Update(context.Background(), "card1", "user1", updateWithClub(current))
	require.NoError(t, err)
	assert.Nil(t, repo.lastUpdateInput.ClubID)
	assert.False(t, clubs.called)
}

func TestUpdate_ClubRequiresMembership(t *testing.T) {
	repo := &mockScoreCardRepo{card: &model.ScoreCard{ID: "card1"}}
	svc := &ScoreCardService{cards: repo, clubs: &mockClubRepo{isMember: false}}

	_, err := svc.Update(context.Background(), "card1", "user1", updateWithClub("club-2"))
	assert.ErrorIs(t, err, ErrNotClubMember)
	assert.False(t, repo.updateCalled)
}

func TestUpdate_InvalidShotCount(t *testing.T) {
	svc := newTestService(&mockScoreCardRepo{})

	_, err := svc.Update(context.Background(), "card1", "user1", &model.UpdateScoreCardInput{
		ShotAt:     "2025-01-01",
		ShotScores: make([]int16, 20),
		ShotXs:     make([]bool, 20),
	})
	assert.ErrorIs(t, err, ErrInvalidCard)
}

func TestUpdate_NegativeScore(t *testing.T) {
	svc := newTestService(&mockScoreCardRepo{})

	scores := make([]int16, 25)
	scores[0] = -1

	_, err := svc.Update(context.Background(), "card1", "user1", &model.UpdateScoreCardInput{
		ShotAt:     "2025-01-01",
		ShotScores: scores,
		ShotXs:     make([]bool, 25),
	})
	assert.ErrorIs(t, err, ErrInvalidCard)
}

// --- Delete tests ---

func TestDelete_Personal(t *testing.T) {
	repo := &mockScoreCardRepo{
		card: &model.ScoreCard{ID: "card1", Verification: "verified"},
	}
	svc := newTestService(repo)

	err := svc.Delete(context.Background(), "card1", "user1")
	require.NoError(t, err)
	assert.True(t, repo.deleteCalled)
}

func TestDelete_LockedLeagueCard(t *testing.T) {
	roundID := "round-1"
	repo := &mockScoreCardRepo{
		card: &model.ScoreCard{
			ID:            "card1",
			Verification:  "verified",
			LeagueRoundID: &roundID,
		},
	}
	svc := &ScoreCardService{
		cards: repo,
		leagueRepo: &mockLeagueRepo{cfg: &model.LeagueConfig{
			LockEditsAfterVerification: true,
		}},
	}

	err := svc.Delete(context.Background(), "card1", "user1")
	assert.ErrorIs(t, err, ErrEditsLocked)
	assert.False(t, repo.deleteCalled)
}

func TestDelete_UnverifiedLeagueCardNotLocked(t *testing.T) {
	roundID := "round-1"
	repo := &mockScoreCardRepo{
		card: &model.ScoreCard{
			ID:            "card1",
			Verification:  "pending",
			LeagueRoundID: &roundID,
		},
	}
	svc := &ScoreCardService{
		cards: repo,
		leagueRepo: &mockLeagueRepo{cfg: &model.LeagueConfig{
			LockEditsAfterVerification: true,
		}},
	}

	err := svc.Delete(context.Background(), "card1", "user1")
	require.NoError(t, err)
	assert.True(t, repo.deleteCalled)
}

// --- Draft / quick-capture tests ---

// Quick-capture skips the 25-shot validation — that rule only applies at
// graduation, after the user has refined the shot grid.
func TestQuickCreate_SkipsShotValidation(t *testing.T) {
	repo := &mockScoreCardRepo{}
	svc := newTestService(repo)

	card, err := svc.QuickCreate(context.Background(), "user1", &model.QuickCreateScoreCardInput{})
	require.NoError(t, err)
	assert.True(t, repo.createDraftCalled)
	assert.True(t, card.IsDraft)
	assert.Equal(t, "pending", card.Verification)
}

// Graduate refuses to clear the draft flag when the shot grid hasn't been
// filled in — the user must PATCH the 25-shot payload first.
func TestGraduate_RequiresFullShotGrid(t *testing.T) {
	// Simulate a draft with empty shot arrays.
	repo := &mockScoreCardRepo{card: &model.ScoreCard{
		ID:           "draft-id",
		IsDraft:      true,
		ShotScores:   []int16{},
		ShotXs:       []bool{},
		Verification: "pending",
	}}
	svc := newTestService(repo)
	_, err := svc.Graduate(context.Background(), "draft-id", "user1")
	assert.ErrorIs(t, err, ErrInvalidCard)
	assert.False(t, repo.graduateCalled)
}

// Graduate flips the flag once the shot grid is full; verification stays
// pending for league submissions (round is set) and flips to verified for
// personal cards.
func TestGraduate_ClearsDraftOnCompleteCard(t *testing.T) {
	shots := make([]int16, 25)
	xs := make([]bool, 25)
	repo := &mockScoreCardRepo{card: &model.ScoreCard{
		ID:         "draft-id",
		IsDraft:    true,
		ShotScores: shots,
		ShotXs:     xs,
	}}
	svc := newTestService(repo)
	out, err := svc.Graduate(context.Background(), "draft-id", "user1")
	require.NoError(t, err)
	assert.True(t, repo.graduateCalled)
	assert.False(t, out.IsDraft)
}

// --- Rotate tests ---

func TestRotate_ValidAngles(t *testing.T) {
	for _, angle := range []int16{0, 90, 180, 270} {
		repo := &mockScoreCardRepo{}
		svc := newTestService(repo)

		card, err := svc.Rotate(context.Background(), "card1", "user1", angle)
		require.NoError(t, err)
		assert.True(t, repo.updateRotationCalled)
		assert.Equal(t, angle, repo.lastRotation)
		assert.Equal(t, int(angle), card.CardImageRotation)
	}
}

func TestRotate_InvalidAngle(t *testing.T) {
	for _, angle := range []int16{45, 360, -90, 91} {
		repo := &mockScoreCardRepo{}
		svc := newTestService(repo)

		_, err := svc.Rotate(context.Background(), "card1", "user1", angle)
		assert.ErrorIs(t, err, ErrInvalidCard)
		assert.False(t, repo.updateRotationCalled, "repo should not be called for angle %d", angle)
	}
}

// Rotation is a cosmetic display setting that should bypass the
// lock-edits-after-verification policy applied to score-changing edits.
func TestRotate_IgnoresLockPolicy(t *testing.T) {
	roundID := "round-1"
	repo := &mockScoreCardRepo{
		card: &model.ScoreCard{
			ID:            "card1",
			Verification:  "verified",
			LeagueRoundID: &roundID,
		},
	}
	svc := &ScoreCardService{
		cards: repo,
		leagueRepo: &mockLeagueRepo{cfg: &model.LeagueConfig{
			LockEditsAfterVerification: true,
		}},
	}

	_, err := svc.Rotate(context.Background(), "card1", "user1", 90)
	require.NoError(t, err)
	assert.True(t, repo.updateRotationCalled)
	assert.Equal(t, int16(90), repo.lastRotation)
}

func TestUpdate_LockedLeagueCard(t *testing.T) {
	roundID := "round-1"
	repo := &mockScoreCardRepo{
		card: &model.ScoreCard{
			ID:            "card1",
			Verification:  "verified",
			LeagueRoundID: &roundID,
		},
	}
	svc := &ScoreCardService{
		cards: repo,
		leagueRepo: &mockLeagueRepo{cfg: &model.LeagueConfig{
			LockEditsAfterVerification: true,
		}},
	}

	scores := make([]int16, 25)
	xs := make([]bool, 25)
	_, err := svc.Update(context.Background(), "card1", "user1", &model.UpdateScoreCardInput{
		ShotAt:     "2025-01-01",
		ShotScores: scores,
		ShotXs:     xs,
	})
	assert.ErrorIs(t, err, ErrEditsLocked)
	assert.False(t, repo.updateCalled)
}

// --- League membership tests ---

func TestCreate_LeagueSubmission_RequiresMembership(t *testing.T) {
	repo := &mockScoreCardRepo{}
	roundID := "round-1"
	svc := &ScoreCardService{
		cards:      repo,
		leagueRepo: &mockLeagueRepo{isMember: false},
	}

	scores := make([]int16, 25)
	xs := make([]bool, 25)

	_, err := svc.Create(context.Background(), "user1", &model.CreateScoreCardInput{
		ShotAt:        "2025-01-01",
		ShotScores:    scores,
		ShotXs:        xs,
		LeagueRoundID: &roundID,
	})
	assert.ErrorIs(t, err, ErrNotLeagueMember)
	assert.False(t, repo.createCalled)
}

// --- GetForViewerWithAuthor: PB / running_avg derivation ---

func TestGetForViewerWithAuthor_NoPriorScores_NoPBNoRunningAvg(t *testing.T) {
	repo := &mockScoreCardRepo{
		card: &model.ScoreCard{
			ID: "card-1", UserID: "owner", TotalScore: 200, Visibility: "public",
		},
		priorStats: &repository.PriorScoreStats{Count: 0},
	}
	svc := &ScoreCardService{cards: repo}

	out, err := svc.GetForViewerWithAuthor(context.Background(), "card-1", "owner")
	require.NoError(t, err)
	assert.False(t, out.IsPB)
	assert.Nil(t, out.PBDelta)
	assert.Nil(t, out.RunningAvg)
}

func TestGetForViewerWithAuthor_NewBest_FlagsPBAndDelta(t *testing.T) {
	repo := &mockScoreCardRepo{
		card: &model.ScoreCard{
			ID: "card-1", UserID: "owner", TotalScore: 233, Visibility: "public",
		},
		priorStats: &repository.PriorScoreStats{Count: 5, PreviousMax: 229, Mean: 220.6},
	}
	svc := &ScoreCardService{cards: repo}

	out, err := svc.GetForViewerWithAuthor(context.Background(), "card-1", "owner")
	require.NoError(t, err)
	assert.True(t, out.IsPB)
	require.NotNil(t, out.PBDelta)
	assert.Equal(t, int16(4), *out.PBDelta)
	require.NotNil(t, out.RunningAvg)
	assert.InDelta(t, 220.6, *out.RunningAvg, 0.01)
}

func TestGetForViewerWithAuthor_NotABest_NoPBButRunningAvg(t *testing.T) {
	repo := &mockScoreCardRepo{
		card: &model.ScoreCard{
			ID: "card-1", UserID: "owner", TotalScore: 215, Visibility: "public",
		},
		priorStats: &repository.PriorScoreStats{Count: 5, PreviousMax: 229, Mean: 220.6},
	}
	svc := &ScoreCardService{cards: repo}

	out, err := svc.GetForViewerWithAuthor(context.Background(), "card-1", "owner")
	require.NoError(t, err)
	assert.False(t, out.IsPB)
	assert.Nil(t, out.PBDelta)
	require.NotNil(t, out.RunningAvg)
	assert.InDelta(t, 220.6, *out.RunningAvg, 0.01)
}

func TestGetForViewerWithAuthor_TieIsNotPB(t *testing.T) {
	repo := &mockScoreCardRepo{
		card: &model.ScoreCard{
			ID: "card-1", UserID: "owner", TotalScore: 229, Visibility: "public",
		},
		priorStats: &repository.PriorScoreStats{Count: 1, PreviousMax: 229, Mean: 229},
	}
	svc := &ScoreCardService{cards: repo}

	out, err := svc.GetForViewerWithAuthor(context.Background(), "card-1", "owner")
	require.NoError(t, err)
	assert.False(t, out.IsPB)
	assert.Nil(t, out.PBDelta)
	require.NotNil(t, out.RunningAvg)
}

func TestCreate_LeagueSubmission_MemberSucceeds(t *testing.T) {
	repo := &mockScoreCardRepo{}
	roundID := "round-1"
	svc := &ScoreCardService{
		cards:      repo,
		leagueRepo: &mockLeagueRepo{isMember: true},
	}

	scores := make([]int16, 25)
	xs := make([]bool, 25)

	_, err := svc.Create(context.Background(), "user1", &model.CreateScoreCardInput{
		ShotAt:        "2025-01-01",
		ShotScores:    scores,
		ShotXs:        xs,
		LeagueRoundID: &roundID,
	})
	require.NoError(t, err)
	assert.True(t, repo.createCalled)
}

// --- SubmitToLeague tests ---
// SubmitToLeague is the one path that attaches a card to a round — from a
// draft, from a personal card, or from another round — so it re-enforces the
// same business rules as Create (membership, max submissions, image required).
// These tests pin each rule independently so a refactor that removes any one
// guard will surface immediately.

// A draft can be pointed at a round: that is how the refine flow moves a
// quick-capture card into a league without graduating it first. The cap and
// image rules are graduation's job, so a full round must not refuse it.
func TestSubmitToLeague_DraftCardAccepted(t *testing.T) {
	repo := &mockScoreCardRepo{card: &model.ScoreCard{ID: "draft-1", IsDraft: true}}
	svc := &ScoreCardService{
		cards: repo,
		leagueRepo: &mockLeagueRepo{
			isMember:        true,
			submissionCount: 2,
			cfg:             &model.LeagueConfig{MaxSubmissionsPerRound: 2, RequireImageUpload: true},
		},
	}

	_, err := svc.SubmitToLeague(context.Background(), "draft-1", "user1", "round-1")
	require.NoError(t, err)
	assert.True(t, repo.submitToLeagueCalled)
}

// Moving a card from one round to another is the same call — the shooter who
// picked the wrong league must be able to correct it.
func TestSubmitToLeague_MovesBetweenRounds(t *testing.T) {
	existing := "round-1"
	repo := &mockScoreCardRepo{card: &model.ScoreCard{ID: "card-1", IsDraft: false, LeagueRoundID: &existing}}
	svc := &ScoreCardService{cards: repo, leagueRepo: &mockLeagueRepo{isMember: true}}

	_, err := svc.SubmitToLeague(context.Background(), "card-1", "user1", "round-2")
	require.NoError(t, err)
	assert.True(t, repo.submitToLeagueCalled)
}

// Re-submitting to the round the card already sits in is a no-op rather than
// an error, so a form that echoes the current round back is harmless.
func TestSubmitToLeague_SameRoundIsNoOp(t *testing.T) {
	existing := "round-1"
	repo := &mockScoreCardRepo{card: &model.ScoreCard{ID: "card-1", IsDraft: false, LeagueRoundID: &existing}}
	svc := &ScoreCardService{cards: repo, leagueRepo: &mockLeagueRepo{isMember: true}}

	card, err := svc.SubmitToLeague(context.Background(), "card-1", "user1", "round-1")
	require.NoError(t, err)
	assert.Equal(t, "card-1", card.ID)
	assert.False(t, repo.submitToLeagueCalled)
}

// A league that locks decided cards keeps them: a verified card cannot be
// quietly moved to another league.
func TestSubmitToLeague_LockedCardCannotMove(t *testing.T) {
	existing := "round-1"
	repo := &mockScoreCardRepo{card: &model.ScoreCard{
		ID: "card-1", IsDraft: false, LeagueRoundID: &existing, Verification: "verified",
	}}
	svc := &ScoreCardService{
		cards: repo,
		leagueRepo: &mockLeagueRepo{
			isMember: true,
			cfg:      &model.LeagueConfig{LockEditsAfterVerification: true},
		},
	}

	_, err := svc.SubmitToLeague(context.Background(), "card-1", "user1", "round-2")
	assert.ErrorIs(t, err, ErrEditsLocked)
	assert.False(t, repo.submitToLeagueCalled)
}

func TestSubmitToLeague_EventCardRejected(t *testing.T) {
	participant := "participant-1"
	repo := &mockScoreCardRepo{card: &model.ScoreCard{
		ID: "card-1", IsDraft: false, EventParticipantID: &participant,
	}}
	svc := &ScoreCardService{cards: repo, leagueRepo: &mockLeagueRepo{isMember: true}}

	_, err := svc.SubmitToLeague(context.Background(), "card-1", "user1", "round-1")
	assert.ErrorIs(t, err, ErrInvalidCard)
	assert.False(t, repo.submitToLeagueCalled)
}

func TestSubmitToLeague_RequiresMembership(t *testing.T) {
	repo := &mockScoreCardRepo{card: &model.ScoreCard{ID: "card-1", IsDraft: false}}
	svc := &ScoreCardService{cards: repo, leagueRepo: &mockLeagueRepo{isMember: false}}

	_, err := svc.SubmitToLeague(context.Background(), "card-1", "user1", "round-1")
	assert.ErrorIs(t, err, ErrNotLeagueMember)
	assert.False(t, repo.submitToLeagueCalled)
}

func TestSubmitToLeague_MaxSubmissionsEnforced(t *testing.T) {
	repo := &mockScoreCardRepo{card: &model.ScoreCard{ID: "card-1", IsDraft: false}}
	svc := &ScoreCardService{
		cards: repo,
		leagueRepo: &mockLeagueRepo{
			isMember:        true,
			submissionCount: 2,
			cfg:             &model.LeagueConfig{MaxSubmissionsPerRound: 2},
		},
	}

	_, err := svc.SubmitToLeague(context.Background(), "card-1", "user1", "round-1")
	assert.ErrorIs(t, err, ErrMaxSubmissions)
	assert.False(t, repo.submitToLeagueCalled)
}

func TestSubmitToLeague_ImageRequiredNoImageRejected(t *testing.T) {
	repo := &mockScoreCardRepo{card: &model.ScoreCard{ID: "card-1", IsDraft: false}}
	svc := &ScoreCardService{
		cards:      repo,
		leagueRepo: &mockLeagueRepo{isMember: true, cfg: &model.LeagueConfig{RequireImageUpload: true}},
	}

	_, err := svc.SubmitToLeague(context.Background(), "card-1", "user1", "round-1")
	assert.ErrorIs(t, err, ErrInvalidCard)
	assert.False(t, repo.submitToLeagueCalled)
}

func TestSubmitToLeague_MemberWithImageSucceeds(t *testing.T) {
	url := "https://example.com/card.jpg"
	repo := &mockScoreCardRepo{card: &model.ScoreCard{ID: "card-1", IsDraft: false, CardImageURL: &url}}
	svc := &ScoreCardService{
		cards: repo,
		leagueRepo: &mockLeagueRepo{
			isMember: true,
			cfg:      &model.LeagueConfig{MaxSubmissionsPerRound: 3, RequireImageUpload: true},
		},
	}

	_, err := svc.SubmitToLeague(context.Background(), "card-1", "user1", "round-1")
	require.NoError(t, err)
	assert.True(t, repo.submitToLeagueCalled)
}

// --- SubmitToEvent rule tests ---
// SubmitToEvent's orchestration needs a live EventService, but its business
// rules live in validateEventSubmission (pure) and resolveEventDetach, split
// out exactly so they are testable without an event repository.

func liveCardEvent() *model.Event {
	return &model.Event{
		ID:     "event-1",
		Format: model.EventFormatCardSubmission,
		State:  model.EventStateLive,
	}
}

// A personal card with an image goes in; so does a draft, whose image rule is
// graduation's job even when the event demands one.
func TestValidateEventSubmission_Accepts(t *testing.T) {
	url := "/api/v1/images/img-1"
	assert.NoError(t, validateEventSubmission(&model.ScoreCard{ID: "c1", CardImageURL: &url}, liveCardEvent()))

	strict := liveCardEvent()
	strict.RequireImageUpload = true
	assert.NoError(t, validateEventSubmission(&model.ScoreCard{ID: "c2", IsDraft: true}, strict))
}

// A league card belongs to its league — it must be detached before an event
// can claim it, mirroring SubmitToLeague's refusal of event cards.
func TestValidateEventSubmission_LeagueCardRejected(t *testing.T) {
	round := "round-1"
	err := validateEventSubmission(&model.ScoreCard{ID: "c1", LeagueRoundID: &round}, liveCardEvent())
	assert.ErrorIs(t, err, ErrInvalidCard)
}

// A card already in another event must be withdrawn first, never silently moved.
func TestValidateEventSubmission_OtherEventRejected(t *testing.T) {
	p := "participant-9"
	err := validateEventSubmission(&model.ScoreCard{ID: "c1", EventParticipantID: &p}, liveCardEvent())
	assert.ErrorIs(t, err, ErrInvalidCard)
}

// Only a live card-submission event accepts cards.
func TestValidateEventSubmission_WrongFormatOrState(t *testing.T) {
	grid := liveCardEvent()
	grid.Format = model.EventFormatShotGrid
	assert.ErrorIs(t, validateEventSubmission(&model.ScoreCard{ID: "c1"}, grid), ErrInvalidCard)

	closed := liveCardEvent()
	closed.State = model.EventStateComplete
	assert.ErrorIs(t, validateEventSubmission(&model.ScoreCard{ID: "c1"}, closed), ErrInvalidCard)
}

// require_image_upload applies to graduated cards at submit time, exactly as
// on the league path.
func TestValidateEventSubmission_ImageRequired(t *testing.T) {
	strict := liveCardEvent()
	strict.RequireImageUpload = true
	assert.ErrorIs(t, validateEventSubmission(&model.ScoreCard{ID: "c1"}, strict), ErrInvalidCard)
}

// --- resolveEventDetach tests ---
// PATCH event_participant_id follows the omit-to-keep / empty-to-clear
// convention the league round established; attaching stays with submit-to-event.

// An empty string withdraws the card; the repository sees it unchanged.
func TestResolveEventDetach_EmptyStringWithdraws(t *testing.T) {
	p := "participant-1"
	card := &model.ScoreCard{ID: "c1", EventParticipantID: &p}
	empty := ""
	input := &model.UpdateScoreCardInput{EventParticipantID: &empty}
	require.NoError(t, resolveEventDetach(card, input))
	require.NotNil(t, input.EventParticipantID)
	assert.Equal(t, "", *input.EventParticipantID)
}

// Echoing the current participant back is a keep, normalised to nil so the
// repository leaves the link alone.
func TestResolveEventDetach_SameParticipantIsKeep(t *testing.T) {
	p := "participant-1"
	card := &model.ScoreCard{ID: "c1", EventParticipantID: &p}
	same := "participant-1"
	input := &model.UpdateScoreCardInput{EventParticipantID: &same}
	require.NoError(t, resolveEventDetach(card, input))
	assert.Nil(t, input.EventParticipantID)
}

// Naming a different participant is not how a card joins an event.
func TestResolveEventDetach_DifferentParticipantRejected(t *testing.T) {
	card := &model.ScoreCard{ID: "c1"}
	other := "participant-2"
	input := &model.UpdateScoreCardInput{EventParticipantID: &other}
	assert.ErrorIs(t, resolveEventDetach(card, input), ErrInvalidCard)
}

// mockUserReader implements UserProfileReader for GetForViewer privacy tests.
type mockUserReader struct{ profileVisibility string }

func (m *mockUserReader) GetByID(_ context.Context, _ string) (*model.User, error) {
	return &model.User{ProfileVisibility: m.profileVisibility}, nil
}

// GetForViewer is the authorization gate comments and shares route through to
// stop strangers reading non-public cards (see the audit fix that closed the
// followers-visibility leak). These pin down every branch of that gate.
func TestGetForViewer_NonOwnerAccess(t *testing.T) {
	tests := []struct {
		name       string
		card       *model.ScoreCard
		viewerID   string
		users      UserProfileReader
		wantDenied bool
	}{
		{"owner sees own private draft", &model.ScoreCard{UserID: "owner", IsDraft: true, Visibility: "private"}, "owner", nil, false},
		{"stranger denied on private card", &model.ScoreCard{UserID: "owner", Visibility: "private"}, "stranger", nil, true},
		{"stranger denied on followers-only card", &model.ScoreCard{UserID: "owner", Visibility: "followers"}, "stranger", nil, true},
		{"stranger denied on public draft", &model.ScoreCard{UserID: "owner", IsDraft: true, Visibility: "public"}, "stranger", nil, true},
		{"anonymous denied on private card", &model.ScoreCard{UserID: "owner", Visibility: "private"}, "", nil, true},
		{"stranger allowed on public card, public profile", &model.ScoreCard{UserID: "owner", Visibility: "public"}, "stranger", &mockUserReader{profileVisibility: "public"}, false},
		{"stranger denied on public card, private profile", &model.ScoreCard{UserID: "owner", Visibility: "public"}, "stranger", &mockUserReader{profileVisibility: "private"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &ScoreCardService{cards: &mockScoreCardRepo{card: tt.card}, users: tt.users}
			_, err := svc.GetForViewer(context.Background(), "card-1", tt.viewerID)
			if tt.wantDenied {
				assert.ErrorIs(t, err, repository.ErrNotFound)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestValidationRequestPlan_League(t *testing.T) {
	roundID := "round-1"
	leagues := &mockLeagueRepo{
		adminIDs: []string{"mod-1", "shooter", "mod-1"},
		league:   &model.League{ID: "league-1", Name: "Sunday Bench", CreatedBy: "owner-1"},
	}
	svc := &ScoreCardService{cards: &mockScoreCardRepo{}, leagueRepo: leagues}

	card := &model.ScoreCard{
		ID:            "card-1",
		UserID:        "shooter",
		LeagueRoundID: &roundID,
		Verification:  "pending",
		TotalScore:    241,
	}
	plan := svc.validationRequestPlan(context.Background(), card, "shooter")

	assert.NotNil(t, plan)
	// The shooter is dropped, the duplicate collapses, the owner is added.
	assert.Equal(t, []string{"mod-1", "owner-1"}, plan.Recipients)
	assert.Equal(t, "league-1", *plan.LeagueID)
	assert.Equal(t, "league", plan.Metadata["scope"])
	assert.Equal(t, "Sunday Bench", plan.Metadata["league_name"])
}

func TestValidationRequestPlan_SkippedCards(t *testing.T) {
	roundID := "round-1"
	svc := &ScoreCardService{cards: &mockScoreCardRepo{}, leagueRepo: &mockLeagueRepo{adminIDs: []string{"mod-1"}}}

	tests := []struct {
		name string
		card *model.ScoreCard
	}{
		{"draft", &model.ScoreCard{ID: "c", UserID: "u", LeagueRoundID: &roundID, IsDraft: true, Verification: "pending"}},
		{"already verified", &model.ScoreCard{ID: "c", UserID: "u", LeagueRoundID: &roundID, Verification: "verified"}},
		{"personal card", &model.ScoreCard{ID: "c", UserID: "u", Verification: "pending"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Nil(t, svc.validationRequestPlan(context.Background(), tt.card, "u"))
		})
	}
}

// mockReviewVolunteers stands in for the opt-in pools that widen a validation
// request beyond the people who run the league.
type mockReviewVolunteers struct {
	public     []string
	league     []string
	clubLeague []string
	lastLeague string
	lastClubID string
}

func (m *mockReviewVolunteers) ListPublicReviewVolunteers(_ context.Context, _ int) ([]string, error) {
	return m.public, nil
}
func (m *mockReviewVolunteers) ListLeagueReviewVolunteers(_ context.Context, leagueID string, _ int) ([]string, error) {
	m.lastLeague = leagueID
	return m.league, nil
}
func (m *mockReviewVolunteers) ListClubLeagueReviewVolunteers(_ context.Context, clubID string, _ int) ([]string, error) {
	m.lastClubID = clubID
	return m.clubLeague, nil
}

func TestValidationRequestPlan_IncludesLeagueAndClubVolunteers(t *testing.T) {
	roundID := "round-1"
	clubID := "club-1"
	leagues := &mockLeagueRepo{
		adminIDs: []string{"mod-1"},
		league:   &model.League{ID: "league-1", Name: "Sunday Bench", CreatedBy: "owner-1", ClubID: &clubID},
	}
	volunteers := &mockReviewVolunteers{
		league:     []string{"vol-league", "mod-1"},
		clubLeague: []string{"vol-club", "vol-league"},
	}
	svc := &ScoreCardService{cards: &mockScoreCardRepo{}, leagueRepo: leagues, volunteers: volunteers}

	plan := svc.validationRequestPlan(context.Background(), &model.ScoreCard{
		ID: "card-1", UserID: "shooter", LeagueRoundID: &roundID, Verification: "pending",
	}, "shooter")

	require.NotNil(t, plan)
	// Moderators and owner first, then volunteers; duplicates collapse and the
	// shooter is never in the list.
	assert.Equal(t, []string{"mod-1", "owner-1", "vol-league", "vol-club"}, plan.Recipients)
	assert.Equal(t, "league-1", volunteers.lastLeague)
	assert.Equal(t, "club-1", volunteers.lastClubID)
	require.NotNil(t, plan.ClubID)
	assert.Equal(t, "club-1", *plan.ClubID)
}

func TestValidationRequestPlan_ClublessLeagueSkipsClubVolunteers(t *testing.T) {
	roundID := "round-1"
	leagues := &mockLeagueRepo{
		adminIDs: []string{"mod-1"},
		league:   &model.League{ID: "league-1", Name: "Sunday Bench", CreatedBy: "owner-1"},
	}
	volunteers := &mockReviewVolunteers{clubLeague: []string{"vol-club"}}
	svc := &ScoreCardService{cards: &mockScoreCardRepo{}, leagueRepo: leagues, volunteers: volunteers}

	plan := svc.validationRequestPlan(context.Background(), &model.ScoreCard{
		ID: "card-1", UserID: "shooter", LeagueRoundID: &roundID, Verification: "pending",
	}, "shooter")

	require.NotNil(t, plan)
	assert.Equal(t, []string{"mod-1", "owner-1"}, plan.Recipients)
	assert.Empty(t, volunteers.lastClubID, "a league with no club must not query club volunteers")
	assert.Nil(t, plan.ClubID)
}

// x_count breaks ties in every standing, so an X on a shot that did not score
// a 10 would out-rank an honest card with the same total.
func TestCreateAndUpdate_XOnNonTenIsRejected(t *testing.T) {
	scores := make([]int16, 25)
	xs := make([]bool, 25)
	for i := range 25 {
		scores[i] = 9
	}
	xs[3] = true

	repo := &mockScoreCardRepo{}
	svc := newTestService(repo)

	_, err := svc.Create(context.Background(), "user1", &model.CreateScoreCardInput{
		ShotAt: "2025-01-01", ShotScores: scores, ShotXs: xs,
	})
	assert.ErrorIs(t, err, ErrInvalidCard)
	assert.Contains(t, err.Error(), "shot 4")
	assert.False(t, repo.createCalled)

	_, err = svc.Update(context.Background(), "card1", "user1", &model.UpdateScoreCardInput{
		ShotAt: "2025-01-01", ShotScores: scores, ShotXs: xs,
	})
	assert.ErrorIs(t, err, ErrInvalidCard)
	assert.False(t, repo.updateCalled)
}

// --- league and event rules every path must apply ---

func finishedInput(roundID *string) *model.CreateScoreCardInput {
	return &model.CreateScoreCardInput{
		ShotAt: "2026-01-01", ShotScores: make([]int16, 25), ShotXs: make([]bool, 25), LeagueRoundID: roundID,
	}
}

func TestLeagueSubmission_RefusesNonMembersAndClosedRounds(t *testing.T) {
	roundID := "round-1"
	ctx := context.Background()
	draft := func() *mockScoreCardRepo {
		return &mockScoreCardRepo{card: &model.ScoreCard{
			ID: "card1", IsDraft: true, LeagueRoundID: &roundID, ShotScores: make([]int16, 25), ShotXs: make([]bool, 25),
		}}
	}
	finished := func() *mockScoreCardRepo {
		return &mockScoreCardRepo{card: &model.ScoreCard{ID: "card1", ShotScores: make([]int16, 25), ShotXs: make([]bool, 25)}}
	}

	for _, tc := range []struct {
		name   string
		league *mockLeagueRepo
		want   error
	}{
		{"not a member", &mockLeagueRepo{}, ErrNotLeagueMember},
		{"round closed", &mockLeagueRepo{isMember: true, roundClosed: true}, ErrRoundClosed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &mockScoreCardRepo{}
			_, err := (&ScoreCardService{cards: repo, leagueRepo: tc.league}).Create(ctx, "u", finishedInput(&roundID))
			assert.ErrorIs(t, err, tc.want)
			assert.False(t, repo.createCalled)

			repo = draft()
			_, err = (&ScoreCardService{cards: repo, leagueRepo: tc.league}).Graduate(ctx, "card1", "u")
			assert.ErrorIs(t, err, tc.want)
			assert.False(t, repo.graduateCalled, "the card stays a draft")

			repo = finished()
			_, err = (&ScoreCardService{cards: repo, leagueRepo: tc.league}).SubmitToLeague(ctx, "card1", "u", roundID)
			assert.ErrorIs(t, err, tc.want)
			assert.False(t, repo.submitToLeagueCalled)
		})
	}
}

func TestQuickCreate_DraftRules(t *testing.T) {
	roundID, clubID := "round-1", "club-1"
	ctx := context.Background()

	repo := &mockScoreCardRepo{}
	svc := &ScoreCardService{cards: repo, leagueRepo: &mockLeagueRepo{}}
	_, err := svc.QuickCreate(ctx, "u", &model.QuickCreateScoreCardInput{LeagueRoundID: &roundID})
	assert.ErrorIs(t, err, ErrNotLeagueMember)

	svc = &ScoreCardService{cards: repo, clubs: &mockClubRepo{}}
	_, err = svc.QuickCreate(ctx, "u", &model.QuickCreateScoreCardInput{ClubID: &clubID})
	assert.ErrorIs(t, err, ErrNotClubMember)
	assert.False(t, repo.createDraftCalled)

	// A capture is never lost to a closed round; it just can't graduate there.
	svc = &ScoreCardService{cards: repo, leagueRepo: &mockLeagueRepo{isMember: true, roundClosed: true, league: &model.League{}}}
	_, err = svc.QuickCreate(ctx, "u", &model.QuickCreateScoreCardInput{LeagueRoundID: &roundID})
	require.NoError(t, err)
	assert.True(t, repo.createDraftCalled)
}

func TestEventLocksCard(t *testing.T) {
	live := &model.Event{State: model.EventStateLive, LockEditsAfterVerification: true}
	unlocked := &model.Event{State: model.EventStateLive}
	complete := &model.Event{State: model.EventStateComplete}

	assert.False(t, eventLocksCard(live, false, false), "pending card, event still running")
	assert.True(t, eventLocksCard(live, false, true), "ruled on")
	assert.False(t, eventLocksCard(unlocked, false, true), "the event allows edits after a ruling")
	assert.True(t, eventLocksCard(complete, false, false), "results are final, even for a card nobody verified")
	assert.False(t, eventLocksCard(complete, true, false), "a draft never counted")
}

func TestUpdate_EditingARejectedEventCardIsAudited(t *testing.T) {
	participant := "participant-1"
	repo := &mockScoreCardRepo{card: &model.ScoreCard{ID: "card1", Verification: "rejected", EventParticipantID: &participant}}
	league := &mockLeagueRepo{}
	svc := &ScoreCardService{cards: repo, leagueRepo: league}
	_, err := svc.Update(context.Background(), "card1", "u", &model.UpdateScoreCardInput{
		ShotAt: "2026-01-01", ShotScores: make([]int16, 25), ShotXs: make([]bool, 25),
	})
	require.NoError(t, err)
	assert.True(t, league.reopenRecorded)
}
