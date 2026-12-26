package repository

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jnnngs/sub-12/backend/internal/model"
)

// Who may see or join what, decided in SQL and so only checkable against a
// live PostgreSQL. Skipped unless DB_HOST is set.

// insertRow runs an INSERT … RETURNING id and removes the row afterwards.
func insertRow(t *testing.T, pool *pgxpool.Pool, table, sql string, args ...any) string {
	t.Helper()
	var id string
	require.NoError(t, pool.QueryRow(context.Background(), sql+" RETURNING id", args...).Scan(&id))
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), "DELETE FROM "+table+" WHERE id = $1", id) })
	return id
}

func newTestCard(t *testing.T, pool *pgxpool.Pool, userID, visibility string, score, x int) string {
	t.Helper()
	return insertRow(t, pool, "score_cards", `
		INSERT INTO score_cards (user_id, shot_at, shot_scores, shot_xs, total_score, x_count, visibility, verification)
		VALUES ($1, CURRENT_DATE, array_fill(0::smallint, ARRAY[25]), array_fill(false, ARRAY[25]), $3, $4, $2, 'verified')`,
		userID, visibility, score, x)
}

func TestFeed_HonoursTheTargetsCurrentVisibility(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	repo := NewActivityRepository(pool)

	author := newTestUser(t, pool, "author", testName(t, "author"))
	follower := newTestUser(t, pool, "follower", testName(t, "follower"))
	_, err := pool.Exec(ctx, `INSERT INTO user_follows (follower_id, following_id) VALUES ($1, $2)`, follower, author)
	require.NoError(t, err)

	club := insertRow(t, pool, "clubs", `INSERT INTO clubs (name, type, created_by) VALUES ($1, 'private', $2)`, testName(t, "club"), author)
	_, err = pool.Exec(ctx, `INSERT INTO club_members (club_id, user_id) VALUES ($1, $2)`, club, author)
	require.NoError(t, err)
	league := insertRow(t, pool, "leagues", `INSERT INTO leagues (name, type, created_by) VALUES ($1, 'private', $2)`, testName(t, "league"), author)
	_, err = pool.Exec(ctx, `INSERT INTO league_members (league_id, user_id) VALUES ($1, $2), ($1, $3)`, league, author, follower)
	require.NoError(t, err)

	card := newTestCard(t, pool, author, "public", 200, 1)
	post := insertRow(t, pool, "posts", `INSERT INTO posts (user_id, body, visibility) VALUES ($1, 'hello', 'public')`, author)
	event := insertRow(t, pool, "events", `
		INSERT INTO events (name, slug, owner_user_id, visibility, discipline) VALUES ('Quiet shoot', 'feedtest-quiet-shoot', $1, 'unlisted', 'benchrest')`, author)

	ingest := func(typ, target, targetType string, leagueID, clubID *string) {
		require.NoError(t, repo.Ingest(ctx, author, typ, &target, &targetType, []byte(`{}`), leagueID, clubID, "public"))
	}
	ingest(model.ActivityScorePosted, card, "score_card", &league, nil)
	ingest(model.ActivityPostCreated, post, "post", nil, nil)
	ingest(model.ActivityJoinedClub, club, "club", nil, &club)
	ingest(model.ActivityEventCreated, event, "event", nil, nil)

	sees := func(viewer, filter, target string) bool {
		t.Helper()
		items, err := repo.GetFeedFiltered(ctx, model.FeedRequest{ViewerID: viewer, Filter: filter, LeagueID: league, ClubID: club, Limit: 50})
		require.NoError(t, err)
		for _, it := range items {
			if it.TargetID != nil && *it.TargetID == target {
				return true
			}
		}
		return false
	}

	for _, filter := range []string{model.FeedPublic, model.FeedForYou} {
		assert.True(t, sees(follower, filter, card), "public card, %s", filter)
		assert.True(t, sees(follower, filter, post), "public post, %s", filter)
		assert.False(t, sees(follower, filter, club), "joining a private club names it, %s", filter)
		assert.False(t, sees(follower, filter, event), "an unlisted event is link-only, %s", filter)
		assert.True(t, sees(author, filter, club), "own activity stays visible, %s", filter)
	}
	assert.True(t, sees(author, model.FeedClub, club), "members still see who joined")

	// The feed row was written while both were public; what counts is now.
	_, err = pool.Exec(ctx, `UPDATE score_cards SET visibility = 'private' WHERE id = $1`, card)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE posts SET hidden_at = NOW() WHERE id = $1`, post)
	require.NoError(t, err)
	for _, filter := range []string{model.FeedPublic, model.FeedForYou, model.FeedLeague} {
		assert.False(t, sees(follower, filter, card), "card made private, %s", filter)
		assert.False(t, sees(follower, filter, post), "post hidden by a moderator, %s", filter)
	}
	assert.True(t, sees(author, model.FeedLeague, card), "the shooter still sees their own private card")
}

func TestFeed_LeavesOutMutedUsers(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	repo := NewActivityRepository(pool)
	author := newTestUser(t, pool, "author", testName(t, "author"))
	viewer := newTestUser(t, pool, "viewer", testName(t, "viewer"))
	card := newTestCard(t, pool, author, "public", 200, 1)
	tt := "score_card"
	require.NoError(t, repo.Ingest(ctx, author, model.ActivityScorePosted, &card, &tt, []byte(`{}`), nil, nil, "public"))

	count := func() (n int) {
		items, err := repo.GetFeedFiltered(ctx, model.FeedRequest{ViewerID: viewer, Filter: model.FeedPublic, Limit: 50})
		require.NoError(t, err)
		for _, it := range items {
			if it.UserID == author {
				n++
			}
		}
		return n
	}
	require.Equal(t, 1, count())
	require.NoError(t, NewMuteRepository(pool).Mute(ctx, viewer, author))
	assert.Zero(t, count())
}

func TestSoftDelete_RemovesTheNameFromLinksAndSearch(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	repo := NewUserRepository(pool)
	id := newTestUser(t, pool, "gone", testName(t, "gone"))
	slug, err := syncShareSlug(ctx, pool, SlugEntityUser, id, testName(t, "gone"), "")
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE users SET role = 'admin' WHERE id = $1`, id)
	require.NoError(t, err)
	role, err := repo.GetActiveRole(ctx, id)
	require.NoError(t, err)
	require.Equal(t, "admin", role)

	require.NoError(t, repo.SoftDelete(ctx, id))

	_, err = resolveShareSlug(ctx, pool, SlugEntityUser, slug)
	assert.ErrorIs(t, err, ErrNotFound, "the old link still spells out the person's name")
	_, err = repo.GetActiveRole(ctx, id)
	assert.ErrorIs(t, err, ErrNotFound)
	found, err := repo.Search(ctx, "Deleted user", "", 50)
	require.NoError(t, err)
	assert.Empty(t, found)
}

func TestSearch_PrivateProfileShowsOnlyTheName(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	name := testName(t, "hermit")
	id := newTestUser(t, pool, "hermit", name)
	_, err := pool.Exec(ctx, `UPDATE users SET profile_visibility = 'private', bio = 'b', location = 'l', club = 'c' WHERE id = $1`, id)
	require.NoError(t, err)

	found, err := NewUserRepository(pool).Search(ctx, name, "", 5)
	require.NoError(t, err)
	require.Len(t, found, 1)
	assert.Nil(t, found[0].Bio)
	assert.Nil(t, found[0].Location)
	assert.Nil(t, found[0].Club)
}

func TestFollowRequest_CanBeAskedAgainAfterUnfollowing(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	repo := NewSocialRepository(pool)
	from := newTestUser(t, pool, "from", testName(t, "from"))
	to := newTestUser(t, pool, "to", testName(t, "to"))

	req, err := repo.CreateFollowRequest(ctx, from, to)
	require.NoError(t, err)
	_, err = repo.DecideFollowRequest(ctx, req.ID, to, "accepted")
	require.NoError(t, err)

	_, err = repo.CreateFollowRequest(ctx, from, to)
	require.NoError(t, err)
	pending, err := repo.ListPendingRequests(ctx, to)
	require.NoError(t, err)
	assert.Len(t, pending, 1)
}

func TestClubJoinRequest(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	repo := NewClubRepository(pool)
	owner := newTestUser(t, pool, "owner", testName(t, "owner"))
	applicant := newTestUser(t, pool, "applicant", testName(t, "applicant"))
	club := insertRow(t, pool, "clubs", `INSERT INTO clubs (name, created_by) VALUES ($1, $2)`, testName(t, "club"), owner)
	other := insertRow(t, pool, "clubs", `INSERT INTO clubs (name, created_by) VALUES ($1, $2)`, testName(t, "other"), owner)

	req, err := repo.CreateJoinRequest(ctx, club, applicant)
	require.NoError(t, err)
	_, err = repo.CreateJoinRequest(ctx, club, applicant)
	assert.ErrorIs(t, err, ErrConflict, "still waiting for an answer")

	_, err = repo.DecideJoinRequest(ctx, other, req.ID, owner, "rejected")
	assert.ErrorIs(t, err, ErrNotFound, "another club's request")
	_, err = repo.DecideJoinRequest(ctx, club, req.ID, owner, "rejected")
	require.NoError(t, err)

	req, err = repo.CreateJoinRequest(ctx, club, applicant)
	require.NoError(t, err, "a rejected applicant may apply again")
	_, err = repo.DecideJoinRequest(ctx, club, req.ID, owner, "approved")
	require.NoError(t, err)
	member, err := repo.IsMember(ctx, club, applicant)
	require.NoError(t, err)
	assert.True(t, member)
}

func TestClubStandings_UseOneWholeFinishedCard(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	repo := NewClubRepository(pool)
	u := newTestUser(t, pool, "u", testName(t, "u"))
	club := insertRow(t, pool, "clubs", `INSERT INTO clubs (name, created_by) VALUES ($1, $2)`, testName(t, "club"), u)
	_, err := pool.Exec(ctx, `INSERT INTO club_members (club_id, user_id) VALUES ($1, $2)`, club, u)
	require.NoError(t, err)
	newTestCard(t, pool, u, "public", 240, 2)
	newTestCard(t, pool, u, "public", 200, 9)
	draft := newTestCard(t, pool, u, "public", 250, 25)
	_, err = pool.Exec(ctx, `UPDATE score_cards SET is_draft = TRUE WHERE id = $1`, draft)
	require.NoError(t, err)

	rows, err := repo.GetStandings(ctx, club)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.EqualValues(t, 240, *rows[0].BestScore)
	assert.EqualValues(t, 2, *rows[0].BestX, "the X count belongs to the best card")
	assert.Equal(t, 2, rows[0].CardCount)
}

func TestGroupPosts_ListShowsOnlyWhatTheViewerMayOpen(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	repo := NewPostRepository(pool)
	author := newTestUser(t, pool, "author", testName(t, "author"))
	reader := newTestUser(t, pool, "reader", testName(t, "reader"))
	club := insertRow(t, pool, "clubs", `INSERT INTO clubs (name, created_by) VALUES ($1, $2)`, testName(t, "club"), author)
	insertRow(t, pool, "posts", `INSERT INTO posts (user_id, club_id, body, visibility) VALUES ($1, $2, 'open', 'public')`, author, club)
	insertRow(t, pool, "posts", `INSERT INTO posts (user_id, club_id, body, visibility) VALUES ($1, $2, 'members', 'members')`, author, club)

	bodies := func(viewer string, isMember bool) (out []string) {
		posts, err := repo.ListByClub(ctx, club, viewer, isMember, 10, 0)
		require.NoError(t, err)
		for _, p := range posts {
			out = append(out, p.Body)
		}
		return out
	}
	assert.Equal(t, []string{"open"}, bodies("", false), "signed out")
	assert.Equal(t, []string{"open"}, bodies(reader, false), "not a member")
	assert.Len(t, bodies(reader, true), 2, "member")
	assert.Len(t, bodies(author, false), 2, "own posts")
}

func TestRoundAcceptsCards(t *testing.T) {
	repo, _, leagueID, _ := newTestSeasonLeague(t)
	ctx := context.Background()
	season, err := repo.CreateSeason(ctx, leagueID, &model.CreateSeasonInput{Name: "S", StartsOn: "2026-05-01"})
	require.NoError(t, err)
	accepts := func(opens, closes *string) bool {
		round, err := repo.CreateRound(ctx, season.ID, &model.CreateRoundInput{Name: "R", OpensAt: opens, ClosesAt: closes})
		require.NoError(t, err)
		ok, err := repo.RoundAcceptsCards(ctx, round.ID)
		require.NoError(t, err)
		return ok
	}
	past, future := strPtr("2020-01-01T00:00:00Z"), strPtr("2120-01-01T00:00:00Z")
	assert.True(t, accepts(nil, nil))
	assert.True(t, accepts(past, future))
	assert.False(t, accepts(past, past), "closed")
	assert.False(t, accepts(future, nil), "not open yet")

	archived := false
	_, err = repo.UpdateSeason(ctx, season.ID, &model.UpdateSeasonInput{IsActive: &archived})
	require.NoError(t, err)
	assert.False(t, accepts(past, future), "season archived")
}

func TestPelletTest_ShowsTheOwnersGear(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	repo := NewPelletTestRepository(pool)
	owner := newTestUser(t, pool, "owner", testName(t, "owner"))
	other := newTestUser(t, pool, "other", testName(t, "other"))
	rifle, err := NewRifleRepository(pool).Create(ctx, owner, &model.CreateRifleInput{Make: "HW", Model: "100"})
	require.NoError(t, err)
	pellet, err := NewPelletRepository(pool).Create(ctx, owner, &model.CreatePelletInput{Brand: "JSB", Model: "Exact"})
	require.NoError(t, err)

	session, err := repo.Create(ctx, owner, &model.CreatePelletTestSessionInput{
		RifleID: rifle.ID, PelletID: pellet.ID, TestDate: "2026-01-01", DistanceUnit: "meters"}, 25)
	require.NoError(t, err)
	got, err := repo.GetByID(ctx, session.ID, owner)
	require.NoError(t, err)
	require.NotNil(t, got.Rifle)
	require.NotNil(t, got.Pellet)
	assert.Equal(t, "HW", got.Rifle.Make)
	assert.Equal(t, "JSB", got.Pellet.Brand)

	owns := func(user string, rifleID, pelletID *string) bool {
		ok, err := repo.OwnsGear(ctx, user, rifleID, pelletID)
		require.NoError(t, err)
		return ok
	}
	assert.True(t, owns(owner, &rifle.ID, &pellet.ID))
	assert.True(t, owns(other, nil, nil), "an update that leaves the gear alone")
	assert.False(t, owns(other, &rifle.ID, nil))
	assert.False(t, owns(other, nil, &pellet.ID))
}
