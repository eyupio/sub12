package repository

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jnnngs/sub-12/backend/internal/model"
)

func TestSortStandingsCaseInsensitiveTieBreak(t *testing.T) {
	rows := []*model.EventStandingRow{
		{ParticipantID: "p1", DisplayName: "zoe", Points: 10, HitCount: 5},
		{ParticipantID: "p2", DisplayName: "Adam", Points: 10, HitCount: 5},
	}
	sortStandings(rows)
	require.Equal(t, "Adam", rows[0].DisplayName, "lowercase names must not sort after uppercase ones")
	require.Equal(t, "zoe", rows[1].DisplayName)
}

func TestAssignPositionsSharesTies(t *testing.T) {
	rows := []*model.EventStandingRow{
		{ParticipantID: "p1", DisplayName: "A", Points: 47, HitCount: 24},
		{ParticipantID: "p2", DisplayName: "B", Points: 42, HitCount: 22},
		{ParticipantID: "p3", DisplayName: "C", Points: 42, HitCount: 22},
		{ParticipantID: "p4", DisplayName: "D", Points: 40, HitCount: 21},
	}
	assignPositions(rows)
	require.Equal(t, 1, rows[0].Position)
	require.Equal(t, 2, rows[1].Position)
	require.Equal(t, 2, rows[2].Position, "equal points and hits share a position")
	require.Equal(t, 4, rows[3].Position, "next distinct result skips the tied slot")
}

func TestAssignPositionsHitCountBreaksTie(t *testing.T) {
	rows := []*model.EventStandingRow{
		{ParticipantID: "p1", DisplayName: "A", Points: 42, HitCount: 23},
		{ParticipantID: "p2", DisplayName: "B", Points: 42, HitCount: 22},
	}
	assignPositions(rows)
	require.Equal(t, 1, rows[0].Position)
	require.Equal(t, 2, rows[1].Position, "same points but different hit counts are not a tie")
}

// standingsFixture builds n rows with many ties so the name tie-break is hit.
func standingsFixture(n int) []*model.EventStandingRow {
	rows := make([]*model.EventStandingRow, n)
	for i := range rows {
		rows[i] = &model.EventStandingRow{
			ParticipantID: fmt.Sprintf("p%d", i),
			DisplayName:   fmt.Sprintf("Shooter %04d", (i*7919)%n),
			Points:        (i * 31) % 40,
			HitCount:      (i * 17) % 5,
		}
	}
	return rows
}

func TestSortStandingsOrdersByPointsHitsThenName(t *testing.T) {
	rows := standingsFixture(300)
	sortStandings(rows)
	for i := 1; i < len(rows); i++ {
		a, b := rows[i-1], rows[i]
		require.False(t, a.Points < b.Points ||
			(a.Points == b.Points && a.HitCount < b.HitCount) ||
			(a.Points == b.Points && a.HitCount == b.HitCount &&
				strings.ToLower(a.DisplayName) > strings.ToLower(b.DisplayName)), "rows %d and %d out of order", i-1, i)
	}
}

func BenchmarkSortStandings(b *testing.B) {
	src := standingsFixture(500)
	rows := make([]*model.EventStandingRow, len(src))
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		copy(rows, src)
		sortStandings(rows)
	}
}

// Rejecting a card is an organiser saying it does not count. Left in the
// standings it still wins the event, and the results post and podium
// achievement are built from the same rows. A pending card is not ruled out.
func TestStandingsFromCardsLeavesOutRejectedCards(t *testing.T) {
	pool := testPool(t)
	repo := NewEventRepository(pool)
	cards := NewScoreCardRepository(pool)
	ctx := context.Background()

	// Users first: cleanups run in reverse, and a user cannot be deleted while
	// an event entry still points at them.
	owner := newTestUser(t, pool, "owner", testName(t, "owner"))
	alice := newTestUser(t, pool, "alice", testName(t, "alice"))
	bob := newTestUser(t, pool, "bob", testName(t, "bob"))
	format := model.EventFormatCardSubmission
	ev, err := repo.Create(ctx, owner, &model.CreateEventInput{
		Name:       testName(t, "event"),
		Discipline: "benchrest",
		Format:     &format,
	})
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM score_cards WHERE event_participant_id IN
			(SELECT id FROM event_participants WHERE event_id = $1)`, ev.ID)
		_, _ = pool.Exec(ctx, `DELETE FROM events WHERE id = $1`, ev.ID)
	})

	enter := func(userID string, total int16) (participantID, cardID string) {
		p, err := repo.AddRegisteredParticipant(ctx, ev.ID, userID, userID, &model.JoinEventInput{})
		require.NoError(t, err)
		scores, xs := fullGrid()
		card, err := cards.Create(ctx, userID, &model.CreateScoreCardInput{
			ShotAt: "2026-08-01", ShotScores: scores, ShotXs: xs, EventParticipantID: &p.ID,
		}, total, 3, 0)
		require.NoError(t, err)
		return p.ID, card.ID
	}
	rejectedEntry, rejectedCard := enter(alice, 250)
	pendingEntry, _ := enter(bob, 200)
	require.NoError(t, cards.SetVerification(ctx, rejectedCard, "rejected"))

	rows, err := repo.StandingsFromCards(ctx, ev.ID)
	require.NoError(t, err)
	require.Len(t, rows, 2)

	assert.Equal(t, pendingEntry, rows[0].ParticipantID)
	assert.Equal(t, 1, rows[0].Position)
	assert.Equal(t, 200, rows[0].Points)

	assert.Equal(t, rejectedEntry, rows[1].ParticipantID)
	assert.Equal(t, 2, rows[1].Position)
	assert.Zero(t, rows[1].Points)
	assert.Zero(t, rows[1].HitCount)
	assert.Zero(t, rows[1].ShotsRecorded)
}

// seedShotEvent is a per-shot event with entrants who have each fired shots.
func seedShotEvent(t testing.TB, pool *pgxpool.Pool, owner string, entrants, shots int) string {
	t.Helper()
	ctx := context.Background()
	ev, err := NewEventRepository(pool).Create(ctx, owner, &model.CreateEventInput{
		Name: "Standings " + owner, Discipline: "benchrest",
	})
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM events WHERE id = $1`, ev.ID) })
	_, err = pool.Exec(ctx, `
		WITH entered AS (
			INSERT INTO event_participants (event_id, guest_name, created_by)
			SELECT $1, 'Guest ' || g, $2 FROM generate_series(1, $3::int) g RETURNING id
		)
		INSERT INTO event_scores (participant_id, lane, shot_number, result, recorded_by, client_id)
		SELECT id, 1, n, (ARRAY['X', 'HIT', 'MISS'])[1 + n % 3], $2, id || '-' || n
		FROM entered, generate_series(1, $4::int) n`, ev.ID, owner, entrants, shots)
	require.NoError(t, err)
	return ev.ID
}

func TestStandingsCountsEveryShotWhateverItScored(t *testing.T) {
	pool := testPool(t)
	repo := NewEventRepository(pool)
	ctx := context.Background()
	owner := newTestUser(t, pool, "owner", testName(t, "owner"))
	eventID := seedShotEvent(t, pool, owner, 1, 7) // HIT MISS X HIT MISS X HIT
	_, err := pool.Exec(ctx, `INSERT INTO event_participants (event_id, guest_name, created_by) VALUES ($1, 'No shots yet', $2)`, eventID, owner)
	require.NoError(t, err)

	rows, err := repo.Standings(ctx, eventID, model.EventScoringRules{Points: map[string]int{"X": 2, "HIT": 1}})
	require.NoError(t, err)
	require.Len(t, rows, 2)
	assert.Equal(t, 7, rows[0].Points)
	assert.Equal(t, 5, rows[0].HitCount)
	assert.Equal(t, 7, rows[0].ShotsRecorded, "a miss scores nothing and is still a shot")
	assert.Zero(t, rows[1].ShotsRecorded)
}
