package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jnnngs/sub-12/backend/internal/model"
)

type PelletTestRepository struct {
	db *pgxpool.Pool
}

func NewPelletTestRepository(db *pgxpool.Pool) *PelletTestRepository {
	return &PelletTestRepository{db: db}
}

// ── Session CRUD ────────────────────────────────────────────────────────────────

func scanSession(row pgx.Row) (*model.PelletTestSession, error) {
	var s model.PelletTestSession
	var testDate time.Time
	err := row.Scan(
		&s.ID, &s.UserID, &s.RifleID, &s.PelletID,
		&testDate, &s.DistanceM, &s.DistanceUnit,
		&s.Location, &s.LocationLat, &s.LocationLng, &s.WindMPH, &s.TempCelsius, &s.HumidityPct,
		&s.Notes,
		&s.VelocityFPS, &s.VelocitySD, &s.ExtremeSpreadFPS,
		&s.BenchSetup, &s.ScopeDetails, &s.BarometricPressureMbar,
		&s.AverageGroupSizeMM, &s.BestGroupSizeMM,
		&s.GroupCount, &s.LocationID, &s.IsPublic, &s.IsDraft, &s.CreatedAt, &s.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	s.TestDate = testDate.Format("2006-01-02")
	return &s, nil
}

const sessionCols = `id, user_id, rifle_id, pellet_id, test_date, distance_m, distance_unit,
	location, location_lat, location_lng, wind_mph, temp_celsius, humidity_pct, notes,
	velocity_fps, velocity_sd, extreme_spread_fps,
	bench_setup, scope_details, barometric_pressure_mbar,
	average_group_size_mm, best_group_size_mm, group_count, location_id, is_public, is_draft, created_at, updated_at`

func (r *PelletTestRepository) Create(ctx context.Context, userID string, in *model.CreatePelletTestSessionInput, distanceM float64) (*model.PelletTestSession, error) {
	session, err := scanSession(r.db.QueryRow(ctx, `
		INSERT INTO pellet_test_sessions (user_id, rifle_id, pellet_id, test_date, distance_m, distance_unit,
			location, location_lat, location_lng, wind_mph, temp_celsius, humidity_pct, notes,
			velocity_fps, velocity_sd, extreme_spread_fps,
			bench_setup, scope_details, barometric_pressure_mbar, location_id)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20)
		RETURNING `+sessionCols+`
	`, userID, in.RifleID, in.PelletID, in.TestDate, distanceM, in.DistanceUnit,
		in.Location, in.LocationLat, in.LocationLng, in.WindMPH, in.TempCelsius, in.HumidityPct, in.Notes,
		in.VelocityFPS, in.VelocitySD, in.ExtremeSpreadFPS,
		in.BenchSetup, in.ScopeDetails, in.BarometricPressureMbar, in.LocationID))
	if err != nil {
		return nil, fmt.Errorf("create pellet test session: %w", err)
	}
	return session, nil
}

// OwnsGear reports whether the rifle and pellet belong to the user. A nil id is
// not checked.
func (r *PelletTestRepository) OwnsGear(ctx context.Context, userID string, rifleID, pelletID *string) (bool, error) {
	var owns bool
	err := r.db.QueryRow(ctx, `
		SELECT ($2::uuid IS NULL OR EXISTS (SELECT 1 FROM rifles WHERE id = $2 AND user_id = $1))
		   AND ($3::uuid IS NULL OR EXISTS (SELECT 1 FROM pellets WHERE id = $3 AND user_id = $1))
	`, userID, rifleID, pelletID).Scan(&owns)
	if err != nil {
		return false, fmt.Errorf("check gear ownership: %w", err)
	}
	return owns, nil
}

// CreateDraft persists a quick-capture session with minimal data. Distance
// defaults to 0 (user refines it later); test_date defaults to today. The
// row is_draft=true so it stays out of leaderboards and stats until
// graduated.
func (r *PelletTestRepository) CreateDraft(ctx context.Context, userID string, in *model.QuickCreatePelletTestInput, distanceM float64) (*model.PelletTestSession, error) {
	testDate := ""
	if in.TestDate != nil {
		testDate = *in.TestDate
	}
	unit := "meters"
	if in.DistanceUnit != nil && *in.DistanceUnit != "" {
		unit = *in.DistanceUnit
	}

	session, err := scanSession(r.db.QueryRow(ctx, `
		INSERT INTO pellet_test_sessions (user_id, rifle_id, pellet_id,
			test_date, distance_m, distance_unit,
			location, location_lat, location_lng, wind_mph, temp_celsius, humidity_pct, notes, location_id, is_draft)
		VALUES ($1,$2,$3,
			COALESCE(NULLIF($4,'')::date, CURRENT_DATE), $5, $6,
			$7, $8, $9, $10, $11, $12, $13, $14, TRUE)
		RETURNING `+sessionCols+`
	`, userID, in.RifleID, in.PelletID,
		testDate, distanceM, unit,
		in.Location, in.LocationLat, in.LocationLng, in.WindMPH, in.TempCelsius, in.HumidityPct, in.Notes, in.LocationID))
	if err != nil {
		return nil, fmt.Errorf("create pellet test draft: %w", err)
	}
	return session, nil
}

// Graduate flips is_draft=false so the session participates in leaderboards,
// stats, compare, timeline, confidence, and batch-report aggregates.
func (r *PelletTestRepository) Graduate(ctx context.Context, id, userID string) (*model.PelletTestSession, error) {
	session, err := scanSession(r.db.QueryRow(ctx, `
		UPDATE pellet_test_sessions
		SET is_draft = FALSE, updated_at = NOW()
		WHERE id = $1 AND user_id = $2
		RETURNING `+sessionCols+`
	`, id, userID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("graduate pellet test: %w", err)
	}
	return session, nil
}

// GetDraftCount returns how many quick-capture pellet-test drafts the user
// has yet to refine. Powers the Drafts nav badge.
func (r *PelletTestRepository) GetDraftCount(ctx context.Context, userID string) (int, error) {
	var count int
	err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM pellet_test_sessions WHERE user_id = $1 AND is_draft = TRUE`,
		userID,
	).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count pellet test drafts: %w", err)
	}
	return count, nil
}

func (r *PelletTestRepository) GetByID(ctx context.Context, id, userID string) (*model.PelletTestSession, error) {
	session, err := scanSession(r.db.QueryRow(ctx, `
		SELECT `+sessionCols+`
		FROM pellet_test_sessions WHERE id = $1 AND user_id = $2
	`, id, userID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get pellet test session: %w", err)
	}

	return r.hydrateSession(ctx, session)
}

// GetPublicByID retrieves a session by ID without an ownership filter. The
// caller is responsible for enforcing visibility (is_public) and owner privacy.
func (r *PelletTestRepository) GetPublicByID(ctx context.Context, id string) (*model.PelletTestSession, error) {
	session, err := scanSession(r.db.QueryRow(ctx, `
		SELECT `+sessionCols+`
		FROM pellet_test_sessions WHERE id = $1
	`, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get public pellet test session: %w", err)
	}

	return r.hydrateSession(ctx, session)
}

func (r *PelletTestRepository) hydrateSession(ctx context.Context, session *model.PelletTestSession) (*model.PelletTestSession, error) {
	// The gear is only shown when it is the session owner's: sessions stored
	// before ownership was checked may name somebody else's.
	rifle, err := NewRifleRepository(r.db).GetByID(ctx, session.RifleID, session.UserID)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return nil, fmt.Errorf("load rifle: %w", err)
	}
	session.Rifle = rifle

	pellet, err := NewPelletRepository(r.db).GetByID(ctx, session.PelletID, session.UserID)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return nil, fmt.Errorf("load pellet: %w", err)
	}
	session.Pellet = pellet

	// Load groups
	groups, err := r.listGroups(ctx, session.ID)
	if err != nil {
		return nil, fmt.Errorf("load groups: %w", err)
	}
	session.Groups = groups

	// Load images
	images, err := r.listImages(ctx, session.ID)
	if err != nil {
		return nil, fmt.Errorf("load images: %w", err)
	}
	session.Images = images

	return session, nil
}

// ListByUser returns paginated pellet-test summaries for a user, newest first.
// scope selects between "drafts" (only quick-capture drafts) and "" (only
// graduated sessions). Other list endpoints that need both can pass "all".
func (r *PelletTestRepository) ListByUser(ctx context.Context, userID string, limit, offset int, scope string) ([]*model.PelletTestSessionSummary, error) {
	filter := "AND s.is_draft = FALSE"
	switch scope {
	case "drafts":
		filter = "AND s.is_draft = TRUE"
	case "all":
		filter = ""
	}
	query := `
		SELECT s.id, s.test_date, s.distance_m, s.distance_unit, s.location, s.location_lat, s.location_lng,
			s.wind_mph, s.temp_celsius,
			s.average_group_size_mm, s.best_group_size_mm, s.group_count,
			ri.make, ri.model, p.brand, p.model,
			(SELECT '/api/v1/images/' || pti.image_id::text
			   FROM pellet_test_images pti
			   WHERE pti.session_id = s.id
			   ORDER BY pti.created_at
			   LIMIT 1) AS first_image_url,
			s.is_draft, s.created_at
		FROM pellet_test_sessions s
		JOIN rifles ri ON ri.id = s.rifle_id
		JOIN pellets p ON p.id = s.pellet_id
		WHERE s.user_id = $1 ` + filter + `
		ORDER BY s.test_date DESC, s.created_at DESC
		LIMIT $2 OFFSET $3
	`
	rows, err := r.db.Query(ctx, query, userID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("list pellet test sessions: %w", err)
	}
	defer rows.Close()

	var sessions []*model.PelletTestSessionSummary
	for rows.Next() {
		var s model.PelletTestSessionSummary
		var testDate time.Time
		var createdAt time.Time
		if err := rows.Scan(
			&s.ID, &testDate, &s.DistanceM, &s.DistanceUnit, &s.Location, &s.LocationLat, &s.LocationLng,
			&s.WindMPH, &s.TempCelsius,
			&s.AverageGroupSizeMM, &s.BestGroupSizeMM, &s.GroupCount,
			&s.RifleMake, &s.RifleModel, &s.PelletBrand, &s.PelletModel,
			&s.FirstImageURL, &s.IsDraft, &createdAt,
		); err != nil {
			return nil, fmt.Errorf("scan pellet test session: %w", err)
		}
		s.TestDate = testDate.Format("2006-01-02")
		s.CreatedAt = createdAt.Format(time.RFC3339)
		sessions = append(sessions, &s)
	}
	return sessions, rows.Err()
}

func (r *PelletTestRepository) Update(ctx context.Context, id, userID string, in *model.UpdatePelletTestSessionInput, distanceM *float64) (*model.PelletTestSession, error) {
	session, err := scanSession(r.db.QueryRow(ctx, `
		UPDATE pellet_test_sessions SET
			rifle_id      = COALESCE($3, rifle_id),
			pellet_id     = COALESCE($4, pellet_id),
			test_date     = COALESCE($5, test_date),
			distance_m    = COALESCE($6, distance_m),
			distance_unit = COALESCE($7, distance_unit),
			location      = COALESCE($8, location),
			location_lat  = COALESCE($9, location_lat),
			location_lng  = COALESCE($10, location_lng),
			wind_mph      = COALESCE($11, wind_mph),
			temp_celsius  = COALESCE($12, temp_celsius),
			humidity_pct  = COALESCE($13, humidity_pct),
			notes         = COALESCE($14, notes),
			velocity_fps            = COALESCE($15, velocity_fps),
			velocity_sd             = COALESCE($16, velocity_sd),
			extreme_spread_fps      = COALESCE($17, extreme_spread_fps),
			bench_setup             = COALESCE($18, bench_setup),
			scope_details           = COALESCE($19, scope_details),
			barometric_pressure_mbar = COALESCE($20, barometric_pressure_mbar),
			is_public     = COALESCE($21, is_public),
			location_id   = COALESCE($22, location_id),
			updated_at    = NOW()
		WHERE id = $1 AND user_id = $2
		RETURNING `+sessionCols+`
	`, id, userID, in.RifleID, in.PelletID, in.TestDate, distanceM, in.DistanceUnit,
		in.Location, in.LocationLat, in.LocationLng, in.WindMPH, in.TempCelsius, in.HumidityPct, in.Notes,
		in.VelocityFPS, in.VelocitySD, in.ExtremeSpreadFPS,
		in.BenchSetup, in.ScopeDetails, in.BarometricPressureMbar,
		in.IsPublic, in.LocationID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("update pellet test session: %w", err)
	}
	return session, nil
}

func (r *PelletTestRepository) Delete(ctx context.Context, id, userID string) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM pellet_test_sessions WHERE id = $1 AND user_id = $2`, id, userID)
	if err != nil {
		return fmt.Errorf("delete pellet test session: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// CountByUser returns how many graduated pellet test sessions the user has
// created. Drafts don't count toward achievements / stats.
func (r *PelletTestRepository) CountByUser(ctx context.Context, userID string) (int, error) {
	var count int
	err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM pellet_test_sessions WHERE user_id = $1 AND is_draft = FALSE`,
		userID,
	).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count pellet tests: %w", err)
	}
	return count, nil
}

// ── Groups ──────────────────────────────────────────────────────────────────────

func scanGroup(row pgx.Row) (*model.PelletTestGroup, error) {
	var g model.PelletTestGroup
	err := row.Scan(
		&g.ID, &g.SessionID, &g.GroupNumber, &g.ShotCount,
		&g.GroupSizeMM, &g.GroupSizeMOA, &g.Notes,
		&g.CreatedAt, &g.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &g, nil
}

const groupCols = `id, session_id, group_number, shot_count, group_size_mm, group_size_moa, notes, created_at, updated_at`

func (r *PelletTestRepository) listGroups(ctx context.Context, sessionID string) ([]*model.PelletTestGroup, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+groupCols+`
		FROM pellet_test_groups WHERE session_id = $1
		ORDER BY group_number
	`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var groups []*model.PelletTestGroup
	for rows.Next() {
		g, err := scanGroup(rows)
		if err != nil {
			return nil, err
		}
		groups = append(groups, g)
	}
	return groups, rows.Err()
}

func (r *PelletTestRepository) CreateGroup(ctx context.Context, sessionID, userID string, in *model.CreatePelletTestGroupInput) (*model.PelletTestGroup, error) {
	// Verify ownership
	var exists bool
	err := r.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pellet_test_sessions WHERE id = $1 AND user_id = $2)`, sessionID, userID).Scan(&exists)
	if err != nil {
		return nil, fmt.Errorf("verify session: %w", err)
	}
	if !exists {
		return nil, ErrNotFound
	}

	group, err := scanGroup(r.db.QueryRow(ctx, `
		INSERT INTO pellet_test_groups (session_id, group_number, shot_count, group_size_mm, group_size_moa, notes)
		VALUES ($1, COALESCE((SELECT MAX(group_number) FROM pellet_test_groups WHERE session_id = $1), 0) + 1, $2, $3, $4, $5)
		RETURNING `+groupCols+`
	`, sessionID, in.ShotCount, in.GroupSizeMM, in.GroupSizeMOA, in.Notes))
	if err != nil {
		return nil, fmt.Errorf("create pellet test group: %w", err)
	}

	if err := r.updateSessionAggregates(ctx, sessionID); err != nil {
		return nil, err
	}

	return group, nil
}

func (r *PelletTestRepository) UpdateGroup(ctx context.Context, groupID, sessionID, userID string, in *model.UpdatePelletTestGroupInput) (*model.PelletTestGroup, error) {
	// Verify ownership
	var exists bool
	err := r.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pellet_test_sessions WHERE id = $1 AND user_id = $2)`, sessionID, userID).Scan(&exists)
	if err != nil {
		return nil, fmt.Errorf("verify session: %w", err)
	}
	if !exists {
		return nil, ErrNotFound
	}

	// userID is deliberately not a parameter here: ownership is already settled
	// by the EXISTS check above, and a placeholder the statement never
	// references has no inferable type, which Postgres rejects outright.
	group, err := scanGroup(r.db.QueryRow(ctx, `
		UPDATE pellet_test_groups SET
			shot_count     = COALESCE($3, shot_count),
			group_size_mm  = COALESCE($4, group_size_mm),
			group_size_moa = COALESCE($5, group_size_moa),
			notes          = COALESCE($6, notes),
			updated_at     = NOW()
		WHERE id = $1 AND session_id = $2
		RETURNING `+groupCols+`
	`, groupID, sessionID, in.ShotCount, in.GroupSizeMM, in.GroupSizeMOA, in.Notes))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("update pellet test group: %w", err)
	}

	if err := r.updateSessionAggregates(ctx, sessionID); err != nil {
		return nil, err
	}

	return group, nil
}

func (r *PelletTestRepository) DeleteGroup(ctx context.Context, groupID, sessionID, userID string) error {
	// Verify ownership
	var exists bool
	err := r.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pellet_test_sessions WHERE id = $1 AND user_id = $2)`, sessionID, userID).Scan(&exists)
	if err != nil {
		return fmt.Errorf("verify session: %w", err)
	}
	if !exists {
		return ErrNotFound
	}

	tag, err := r.db.Exec(ctx, `DELETE FROM pellet_test_groups WHERE id = $1 AND session_id = $2`, groupID, sessionID)
	if err != nil {
		return fmt.Errorf("delete pellet test group: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}

	return r.updateSessionAggregates(ctx, sessionID)
}

func (r *PelletTestRepository) updateSessionAggregates(ctx context.Context, sessionID string) error {
	_, err := r.db.Exec(ctx, `
		UPDATE pellet_test_sessions SET
			average_group_size_mm = (SELECT AVG(group_size_mm) FROM pellet_test_groups WHERE session_id = $1),
			best_group_size_mm    = (SELECT MIN(group_size_mm) FROM pellet_test_groups WHERE session_id = $1),
			group_count           = (SELECT COUNT(*)::int FROM pellet_test_groups WHERE session_id = $1),
			updated_at = NOW()
		WHERE id = $1
	`, sessionID)
	if err != nil {
		return fmt.Errorf("update session aggregates: %w", err)
	}
	return nil
}

// SyncGroupFromMeasurements rewrites pellet_test_groups.group_size_mm /
// group_size_moa for the given group from its most recently updated linked
// measurement, then refreshes the session aggregates. Resolution order matches
// the frontend ScoredImageCard (measured → manual → auto). When no linked
// measurement has a usable size, the group's recorded size is left untouched
// so a manually entered size survives detection churn.
func (r *PelletTestRepository) SyncGroupFromMeasurements(ctx context.Context, groupID, sessionID string) error {
	if groupID == "" {
		return nil
	}
	var sizeMM, sizeMOA *float64
	err := r.db.QueryRow(ctx, `
		SELECT
			COALESCE(measured_size_mm, manual_group_size_mm, auto_group_size_mm),
			COALESCE(measured_size_moa, auto_group_size_moa)
		FROM pellet_test_measurements
		WHERE group_id = $1 AND session_id = $2
		  AND COALESCE(measured_size_mm, manual_group_size_mm, auto_group_size_mm) IS NOT NULL
		ORDER BY updated_at DESC
		LIMIT 1
	`, groupID, sessionID).Scan(&sizeMM, &sizeMOA)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return fmt.Errorf("lookup measurement for group sync: %w", err)
	}
	if sizeMM == nil {
		return nil
	}
	if _, err := r.db.Exec(ctx, `
		UPDATE pellet_test_groups SET
			group_size_mm  = $3,
			group_size_moa = COALESCE($4, group_size_moa),
			updated_at     = NOW()
		WHERE id = $1 AND session_id = $2
	`, groupID, sessionID, *sizeMM, sizeMOA); err != nil {
		return fmt.Errorf("sync group size from measurement: %w", err)
	}
	return r.updateSessionAggregates(ctx, sessionID)
}

// GetMeasurementByID returns a single measurement scoped to a session.
func (r *PelletTestRepository) GetMeasurementByID(ctx context.Context, measurementID, sessionID string) (*model.PelletTestMeasurement, error) {
	m, err := scanMeasurement(r.db.QueryRow(ctx, `
		SELECT `+measurementCols+`
		FROM pellet_test_measurements
		WHERE id = $1 AND session_id = $2
	`, measurementID, sessionID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get measurement: %w", err)
	}
	return m, nil
}

// ── Images ──────────────────────────────────────────────────────────────────────

func (r *PelletTestRepository) listImages(ctx context.Context, sessionID string) ([]*model.PelletTestImage, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, session_id, group_id, image_id, '/api/v1/images/' || image_id::text AS image_url, caption, created_at
		FROM pellet_test_images WHERE session_id = $1
		ORDER BY created_at
	`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var images []*model.PelletTestImage
	for rows.Next() {
		var img model.PelletTestImage
		if err := rows.Scan(&img.ID, &img.SessionID, &img.GroupID, &img.ImageID, &img.ImageURL, &img.Caption, &img.CreatedAt); err != nil {
			return nil, err
		}
		images = append(images, &img)
	}
	return images, rows.Err()
}

func (r *PelletTestRepository) CreateImage(ctx context.Context, sessionID, userID, imageID string, groupID *string, caption *string) (*model.PelletTestImage, error) {
	// Verify ownership
	var exists bool
	err := r.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pellet_test_sessions WHERE id = $1 AND user_id = $2)`, sessionID, userID).Scan(&exists)
	if err != nil {
		return nil, fmt.Errorf("verify session: %w", err)
	}
	if !exists {
		return nil, ErrNotFound
	}

	// A group is only a valid home for the photo if it belongs to this session;
	// the FK alone accepts any group in the database, including another user's.
	if groupID != nil {
		err = r.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pellet_test_groups WHERE id = $1 AND session_id = $2)`, *groupID, sessionID).Scan(&exists)
		if err != nil {
			return nil, fmt.Errorf("verify group: %w", err)
		}
		if !exists {
			return nil, ErrNotFound
		}
	}

	var img model.PelletTestImage
	err = r.db.QueryRow(ctx, `
		INSERT INTO pellet_test_images (session_id, group_id, image_id, caption)
		VALUES ($1, $2, $3, $4)
		RETURNING id, session_id, group_id, image_id, '/api/v1/images/' || image_id::text, caption, created_at
	`, sessionID, groupID, imageID, caption).Scan(
		&img.ID, &img.SessionID, &img.GroupID, &img.ImageID, &img.ImageURL, &img.Caption, &img.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("create pellet test image: %w", err)
	}
	return &img, nil
}

func (r *PelletTestRepository) DeleteImage(ctx context.Context, imageID, sessionID, userID string) error {
	// Verify ownership
	var exists bool
	err := r.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pellet_test_sessions WHERE id = $1 AND user_id = $2)`, sessionID, userID).Scan(&exists)
	if err != nil {
		return fmt.Errorf("verify session: %w", err)
	}
	if !exists {
		return ErrNotFound
	}

	tag, err := r.db.Exec(ctx, `DELETE FROM pellet_test_images WHERE id = $1 AND session_id = $2`, imageID, sessionID)
	if err != nil {
		return fmt.Errorf("delete pellet test image: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ── Leaderboard ─────────────────────────────────────────────────────────────────

func (r *PelletTestRepository) GetLeaderboard(ctx context.Context, userID, rifleID string) ([]*model.PelletLeaderboardEntry, error) {
	rows, err := r.db.Query(ctx, `
		WITH ranked AS (
			SELECT
				s.pellet_id,
				p.brand  AS pellet_brand,
				p.model  AS pellet_model,
				p.head_size_mm,
				p.weight_grains,
				MIN(s.best_group_size_mm)          AS best_group_mm,
				AVG(s.average_group_size_mm)        AS avg_group_mm,
				COUNT(DISTINCT s.id)::int           AS test_count,
				SUM(s.group_count)::int             AS total_groups,
				STDDEV_POP(s.average_group_size_mm) AS consistency_score,
				MAX(s.test_date)::text              AS last_tested
			FROM pellet_test_sessions s
			JOIN pellets p ON p.id = s.pellet_id
			WHERE s.user_id = $1
			  AND s.rifle_id = $2
			  AND s.group_count > 0
			  AND s.is_draft = FALSE
			GROUP BY s.pellet_id, p.brand, p.model, p.head_size_mm, p.weight_grains
		)
		SELECT pellet_id, pellet_brand, pellet_model, head_size_mm, weight_grains,
			best_group_mm, avg_group_mm, test_count, total_groups, consistency_score,
			last_tested,
			ROW_NUMBER() OVER (ORDER BY best_group_mm ASC, avg_group_mm ASC, test_count DESC)::int AS rank
		FROM ranked
		ORDER BY rank
	`, userID, rifleID)
	if err != nil {
		return nil, fmt.Errorf("get leaderboard: %w", err)
	}
	defer rows.Close()

	var entries []*model.PelletLeaderboardEntry
	for rows.Next() {
		var e model.PelletLeaderboardEntry
		if err := rows.Scan(
			&e.PelletID, &e.PelletBrand, &e.PelletModel, &e.HeadSizeMM, &e.WeightGrains,
			&e.BestGroupMM, &e.AvgGroupMM, &e.TestCount, &e.TotalGroups, &e.ConsistencyScore,
			&e.LastTested, &e.Rank,
		); err != nil {
			return nil, fmt.Errorf("scan leaderboard entry: %w", err)
		}
		entries = append(entries, &e)
	}
	return entries, rows.Err()
}

// ── Stats ───────────────────────────────────────────────────────────────────────

func (r *PelletTestRepository) GetStats(ctx context.Context, userID string) (*model.PelletTestStats, error) {
	var stats model.PelletTestStats
	err := r.db.QueryRow(ctx, `
		SELECT
			COUNT(DISTINCT s.id)::int,
			COALESCE(SUM(s.group_count), 0)::int,
			MIN(s.best_group_size_mm),
			AVG(s.average_group_size_mm),
			(SELECT id::text FROM pellet_test_sessions
			 WHERE user_id = $1 AND is_draft = FALSE AND best_group_size_mm IS NOT NULL
			 ORDER BY best_group_size_mm ASC
			 LIMIT 1)
		FROM pellet_test_sessions s
		WHERE s.user_id = $1 AND s.is_draft = FALSE
	`, userID).Scan(&stats.TotalTests, &stats.TotalGroups, &stats.BestGroupMM, &stats.AvgGroupMM, &stats.BestGroupTestID)
	if err != nil {
		return nil, fmt.Errorf("get pellet test stats: %w", err)
	}

	// Top-performing pellet (smallest best group).
	err = r.db.QueryRow(ctx, `
		SELECT p.brand || ' ' || p.model
		FROM pellet_test_sessions s
		JOIN pellets p ON p.id = s.pellet_id
		WHERE s.user_id = $1
		  AND s.group_count > 0
		  AND s.best_group_size_mm IS NOT NULL
		  AND s.is_draft = FALSE
		GROUP BY s.pellet_id, p.brand, p.model
		ORDER BY
			MIN(s.best_group_size_mm) ASC,
			AVG(s.average_group_size_mm) ASC,
			COUNT(*) DESC
		LIMIT 1
	`, userID).Scan(&stats.MostTestedPellet)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("get top pellet: %w", err)
	}

	return &stats, nil
}

// ── Measurements ────────────────────────────────────────────────────────────────

const measurementCols = `id, image_id, session_id, group_id,
	calibration_type, target_preset, reference_ring_name,
	reference_diameter_mm, reference_pixels, pixels_per_mm,
	ref_center_x, ref_center_y, ref_radius_pixels,
	bbox_x, bbox_y, bbox_width, bbox_height,
	manual_group_size_mm, manual_shot_count,
	measured_size_mm, measured_size_moa,
	detection_method, annotated_image_id, detected_hole_count,
	auto_group_size_mm, auto_group_size_moa, detection_confidence,
	aim_point_x, aim_point_y,
	point_a_x, point_a_y, point_b_x, point_b_y,
	rotation_degrees,
	line_start_x, line_start_y, line_end_x, line_end_y,
	marker_size, distance_m, distance_unit, measure_method, display_unit,
	created_at, updated_at`

func scanMeasurement(row pgx.Row) (*model.PelletTestMeasurement, error) {
	var m model.PelletTestMeasurement
	err := row.Scan(
		&m.ID, &m.ImageID, &m.SessionID, &m.GroupID,
		&m.CalibrationType, &m.TargetPreset, &m.ReferenceRingName,
		&m.ReferenceDiameterMM, &m.ReferencePixels, &m.PixelsPerMM,
		&m.RefCenterX, &m.RefCenterY, &m.RefRadiusPixels,
		&m.BboxX, &m.BboxY, &m.BboxWidth, &m.BboxHeight,
		&m.ManualGroupSizeMM, &m.ManualShotCount,
		&m.MeasuredSizeMM, &m.MeasuredSizeMOA,
		&m.DetectionMethod, &m.AnnotatedImageID, &m.DetectedHoleCount,
		&m.AutoGroupSizeMM, &m.AutoGroupSizeMOA, &m.DetectionConfidence,
		&m.AimPointX, &m.AimPointY,
		&m.PointAX, &m.PointAY, &m.PointBX, &m.PointBY,
		&m.RotationDegrees,
		&m.LineStartX, &m.LineStartY, &m.LineEndX, &m.LineEndY,
		&m.MarkerSize, &m.DistanceM, &m.DistanceUnit, &m.MeasureMethod, &m.DisplayUnit,
		&m.CreatedAt, &m.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func (r *PelletTestRepository) CreateMeasurement(ctx context.Context, sessionID, userID, imageID string, in *model.CreatePelletTestMeasurementInput) (*model.PelletTestMeasurement, error) {
	// Verify session ownership
	var exists bool
	err := r.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pellet_test_sessions WHERE id = $1 AND user_id = $2)`, sessionID, userID).Scan(&exists)
	if err != nil {
		return nil, fmt.Errorf("verify session: %w", err)
	}
	if !exists {
		return nil, ErrNotFound
	}

	// Verify image belongs to session
	err = r.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pellet_test_images WHERE id = $1 AND session_id = $2)`, imageID, sessionID).Scan(&exists)
	if err != nil {
		return nil, fmt.Errorf("verify image: %w", err)
	}
	if !exists {
		return nil, ErrNotFound
	}

	// group_id is a bare FK to pellet_test_groups and accepts any row in the
	// database. A measurement must only reference a group of its own session,
	// mirroring the check CreateImage applies.
	if in.GroupID != nil && *in.GroupID != "" {
		err = r.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pellet_test_groups WHERE id = $1 AND session_id = $2)`, *in.GroupID, sessionID).Scan(&exists)
		if err != nil {
			return nil, fmt.Errorf("verify group: %w", err)
		}
		if !exists {
			return nil, ErrNotFound
		}
	}

	measureMethod := in.MeasureMethod
	if measureMethod == "" {
		measureMethod = "impacts"
	}
	m, err := scanMeasurement(r.db.QueryRow(ctx, `
		INSERT INTO pellet_test_measurements (image_id, session_id, group_id,
			calibration_type, target_preset, reference_ring_name,
			reference_diameter_mm, reference_pixels, pixels_per_mm,
			ref_center_x, ref_center_y, ref_radius_pixels,
			bbox_x, bbox_y, bbox_width, bbox_height,
			manual_group_size_mm, manual_shot_count,
			measured_size_mm, measured_size_moa,
			aim_point_x, aim_point_y,
			point_a_x, point_a_y, point_b_x, point_b_y,
			rotation_degrees,
			line_start_x, line_start_y, line_end_x, line_end_y,
			marker_size, distance_m, distance_unit, measure_method, display_unit)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,
			$21,$22,$23,$24,$25,$26,$27,$28,$29,$30,$31,$32,$33,$34,$35,$36)
		RETURNING `+measurementCols+`
	`, imageID, sessionID, in.GroupID,
		in.CalibrationType, in.TargetPreset, in.ReferenceRingName,
		in.ReferenceDiameterMM, in.ReferencePixels, in.PixelsPerMM,
		in.RefCenterX, in.RefCenterY, in.RefRadiusPixels,
		in.BboxX, in.BboxY, in.BboxWidth, in.BboxHeight,
		in.ManualGroupSizeMM, in.ManualShotCount,
		in.MeasuredSizeMM, in.MeasuredSizeMOA,
		in.AimPointX, in.AimPointY,
		in.PointAX, in.PointAY, in.PointBX, in.PointBY,
		in.RotationDegrees,
		in.LineStartX, in.LineStartY, in.LineEndX, in.LineEndY,
		in.MarkerSize, in.DistanceM, in.DistanceUnit, measureMethod, in.DisplayUnit))
	if err != nil {
		return nil, fmt.Errorf("create measurement: %w", err)
	}
	return m, nil
}

func (r *PelletTestRepository) GetMeasurementsByImage(ctx context.Context, sessionID, imageID string) ([]*model.PelletTestMeasurement, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+measurementCols+`
		FROM pellet_test_measurements
		WHERE session_id = $1 AND image_id = $2
		ORDER BY created_at
	`, sessionID, imageID)
	if err != nil {
		return nil, fmt.Errorf("list measurements: %w", err)
	}
	defer rows.Close()

	var measurements []*model.PelletTestMeasurement
	for rows.Next() {
		m, err := scanMeasurement(rows)
		if err != nil {
			return nil, fmt.Errorf("scan measurement: %w", err)
		}
		measurements = append(measurements, m)
	}
	return measurements, rows.Err()
}

func (r *PelletTestRepository) UpdateMeasurement(ctx context.Context, measurementID, sessionID, userID string, in *model.UpdatePelletTestMeasurementInput) (*model.PelletTestMeasurement, error) {
	// Verify ownership
	var exists bool
	err := r.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pellet_test_sessions WHERE id = $1 AND user_id = $2)`, sessionID, userID).Scan(&exists)
	if err != nil {
		return nil, fmt.Errorf("verify session: %w", err)
	}
	if !exists {
		return nil, ErrNotFound
	}

	// A moved group_id must still belong to this session; the FK alone accepts
	// any group in the database.
	if in.GroupID != nil && *in.GroupID != "" {
		err = r.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pellet_test_groups WHERE id = $1 AND session_id = $2)`, *in.GroupID, sessionID).Scan(&exists)
		if err != nil {
			return nil, fmt.Errorf("verify group: %w", err)
		}
		if !exists {
			return nil, ErrNotFound
		}
	}

	m, err := scanMeasurement(r.db.QueryRow(ctx, `
		UPDATE pellet_test_measurements SET
			group_id              = COALESCE($3::uuid, group_id),
			bbox_x                = COALESCE($4, bbox_x),
			bbox_y                = COALESCE($5, bbox_y),
			bbox_width            = COALESCE($6, bbox_width),
			bbox_height           = COALESCE($7, bbox_height),
			measured_size_mm      = COALESCE($8, measured_size_mm),
			measured_size_moa     = COALESCE($9, measured_size_moa),
			calibration_type      = COALESCE($10, calibration_type),
			reference_diameter_mm = COALESCE($11, reference_diameter_mm),
			reference_pixels      = COALESCE($12, reference_pixels),
			pixels_per_mm         = COALESCE($13, pixels_per_mm),
			ref_center_x          = COALESCE($14, ref_center_x),
			ref_center_y          = COALESCE($15, ref_center_y),
			ref_radius_pixels     = COALESCE($16, ref_radius_pixels),
			manual_group_size_mm  = COALESCE($17, manual_group_size_mm),
			manual_shot_count     = COALESCE($18, manual_shot_count),
			aim_point_x           = COALESCE($19, aim_point_x),
			aim_point_y           = COALESCE($20, aim_point_y),
			point_a_x             = COALESCE($21, point_a_x),
			point_a_y             = COALESCE($22, point_a_y),
			point_b_x             = COALESCE($23, point_b_x),
			point_b_y             = COALESCE($24, point_b_y),
			rotation_degrees      = COALESCE($25, rotation_degrees),
			line_start_x          = COALESCE($26, line_start_x),
			line_start_y          = COALESCE($27, line_start_y),
			line_end_x            = COALESCE($28, line_end_x),
			line_end_y            = COALESCE($29, line_end_y),
			marker_size           = COALESCE($30, marker_size),
			distance_m            = COALESCE($31, distance_m),
			distance_unit         = COALESCE($32, distance_unit),
			measure_method        = COALESCE($33, measure_method),
			display_unit          = COALESCE($34, display_unit),
			updated_at            = NOW()
		WHERE id = $1 AND session_id = $2
		RETURNING `+measurementCols+`
	`, measurementID, sessionID,
		in.GroupID, in.BboxX, in.BboxY, in.BboxWidth, in.BboxHeight,
		in.MeasuredSizeMM, in.MeasuredSizeMOA,
		in.CalibrationType, in.ReferenceDiameterMM, in.ReferencePixels, in.PixelsPerMM,
		in.RefCenterX, in.RefCenterY, in.RefRadiusPixels,
		in.ManualGroupSizeMM, in.ManualShotCount,
		in.AimPointX, in.AimPointY,
		in.PointAX, in.PointAY, in.PointBX, in.PointBY,
		in.RotationDegrees,
		in.LineStartX, in.LineStartY, in.LineEndX, in.LineEndY,
		in.MarkerSize, in.DistanceM, in.DistanceUnit, in.MeasureMethod, in.DisplayUnit))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("update measurement: %w", err)
	}
	return m, nil
}

func (r *PelletTestRepository) DeleteMeasurement(ctx context.Context, measurementID, sessionID, userID string) error {
	// Verify ownership
	var exists bool
	err := r.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pellet_test_sessions WHERE id = $1 AND user_id = $2)`, sessionID, userID).Scan(&exists)
	if err != nil {
		return fmt.Errorf("verify session: %w", err)
	}
	if !exists {
		return ErrNotFound
	}

	tag, err := r.db.Exec(ctx, `DELETE FROM pellet_test_measurements WHERE id = $1 AND session_id = $2`, measurementID, sessionID)
	if err != nil {
		return fmt.Errorf("delete measurement: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ── Comparison ──────────────────────────────────────────────────────────────────

func (r *PelletTestRepository) GetComparisonSide(ctx context.Context, userID, rifleID, pelletID string) (*model.PelletComparisonSide, error) {
	var side model.PelletComparisonSide
	err := r.db.QueryRow(ctx, `
		SELECT
			s.pellet_id,
			p.brand,
			p.model,
			COUNT(DISTINCT s.id)::int AS test_count,
			COALESCE(SUM(s.group_count), 0)::int AS total_groups,
			MIN(s.best_group_size_mm),
			AVG(s.average_group_size_mm),
			AVG(s.velocity_fps),
			AVG(s.velocity_sd),
			STDDEV_POP(s.average_group_size_mm)
		FROM pellet_test_sessions s
		JOIN pellets p ON p.id = s.pellet_id
		WHERE s.user_id = $1 AND s.rifle_id = $2 AND s.pellet_id = $3 AND s.group_count > 0 AND s.is_draft = FALSE
		GROUP BY s.pellet_id, p.brand, p.model
	`, userID, rifleID, pelletID).Scan(
		&side.PelletID, &side.PelletBrand, &side.PelletModel,
		&side.TestCount, &side.TotalGroups,
		&side.BestGroupMM, &side.AvgGroupMM,
		&side.AvgVelocity, &side.AvgSD, &side.Consistency,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get comparison side: %w", err)
	}

	// Load all groups for this pellet+rifle combo
	rows, err := r.db.Query(ctx, `
		SELECT g.id, g.session_id, g.group_number, g.shot_count, g.group_size_mm, g.group_size_moa, g.notes, g.created_at, g.updated_at
		FROM pellet_test_groups g
		JOIN pellet_test_sessions s ON s.id = g.session_id
		WHERE s.user_id = $1 AND s.rifle_id = $2 AND s.pellet_id = $3 AND s.is_draft = FALSE
		ORDER BY s.test_date DESC, g.group_number
	`, userID, rifleID, pelletID)
	if err != nil {
		return nil, fmt.Errorf("get comparison groups: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		g, err := scanGroup(rows)
		if err != nil {
			return nil, fmt.Errorf("scan comparison group: %w", err)
		}
		side.Groups = append(side.Groups, g)
	}
	if side.Groups == nil {
		side.Groups = []*model.PelletTestGroup{}
	}
	return &side, rows.Err()
}

// ── Timeline ────────────────────────────────────────────────────────────────────

func (r *PelletTestRepository) GetGroupTimeline(ctx context.Context, userID, rifleID string) ([]*model.GroupTimelinePoint, error) {
	query := `
		SELECT
			s.test_date::text,
			s.rifle_id,
			ri.make,
			ri.model,
			s.pellet_id,
			p.brand,
			p.model,
			g.group_size_mm,
			g.group_size_moa,
			s.distance_m
		FROM pellet_test_groups g
		JOIN pellet_test_sessions s ON s.id = g.session_id
		JOIN rifles ri ON ri.id = s.rifle_id
		JOIN pellets p ON p.id = s.pellet_id
		WHERE s.user_id = $1 AND s.is_draft = FALSE`
	args := []any{userID}
	if rifleID != "" {
		query += ` AND s.rifle_id = $2`
		args = append(args, rifleID)
	}
	query += ` ORDER BY s.test_date, g.group_number`

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("get group timeline: %w", err)
	}
	defer rows.Close()

	var points []*model.GroupTimelinePoint
	for rows.Next() {
		var pt model.GroupTimelinePoint
		if err := rows.Scan(
			&pt.TestDate,
			&pt.RifleID, &pt.RifleMake, &pt.RifleModel,
			&pt.PelletID, &pt.PelletBrand, &pt.PelletModel,
			&pt.GroupSizeMM, &pt.GroupSizeMOA, &pt.DistanceM,
		); err != nil {
			return nil, fmt.Errorf("scan timeline point: %w", err)
		}
		points = append(points, &pt)
	}
	if points == nil {
		points = []*model.GroupTimelinePoint{}
	}
	return points, rows.Err()
}

// ── Detections (PT-3) ───────────────────────────────────────────────────────────

func (r *PelletTestRepository) CreateDetectionsBatch(ctx context.Context, measurementID, sessionID string, detections []model.CreateDetectionInput) ([]*model.PelletTestDetection, error) {
	var results []*model.PelletTestDetection
	for _, d := range detections {
		var det model.PelletTestDetection
		err := r.db.QueryRow(ctx, `
			INSERT INTO pellet_test_detections (measurement_id, session_id, center_x, center_y, radius_pixels, diameter_mm, confidence)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			RETURNING id, measurement_id, session_id, center_x, center_y, radius_pixels, diameter_mm, confidence, is_confirmed, is_rejected, created_at
		`, measurementID, sessionID, d.CenterX, d.CenterY, d.RadiusPixels, d.DiameterMM, d.Confidence).Scan(
			&det.ID, &det.MeasurementID, &det.SessionID,
			&det.CenterX, &det.CenterY, &det.RadiusPixels,
			&det.DiameterMM, &det.Confidence,
			&det.IsConfirmed, &det.IsRejected, &det.CreatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("create detection: %w", err)
		}
		results = append(results, &det)
	}
	return results, nil
}

func (r *PelletTestRepository) ListDetections(ctx context.Context, measurementID string) ([]*model.PelletTestDetection, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, measurement_id, session_id, center_x, center_y, radius_pixels, diameter_mm, confidence, is_confirmed, is_rejected, created_at
		FROM pellet_test_detections
		WHERE measurement_id = $1
		ORDER BY confidence DESC
	`, measurementID)
	if err != nil {
		return nil, fmt.Errorf("list detections: %w", err)
	}
	defer rows.Close()

	var detections []*model.PelletTestDetection
	for rows.Next() {
		var d model.PelletTestDetection
		if err := rows.Scan(
			&d.ID, &d.MeasurementID, &d.SessionID,
			&d.CenterX, &d.CenterY, &d.RadiusPixels,
			&d.DiameterMM, &d.Confidence,
			&d.IsConfirmed, &d.IsRejected, &d.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan detection: %w", err)
		}
		detections = append(detections, &d)
	}
	return detections, rows.Err()
}

func (r *PelletTestRepository) UpdateDetection(ctx context.Context, detectionID, sessionID, userID string, in *model.UpdateDetectionInput) (*model.PelletTestDetection, error) {
	// Verify ownership through session
	var exists bool
	err := r.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pellet_test_sessions WHERE id = $1 AND user_id = $2)`, sessionID, userID).Scan(&exists)
	if err != nil {
		return nil, fmt.Errorf("verify session: %w", err)
	}
	if !exists {
		return nil, ErrNotFound
	}

	var d model.PelletTestDetection
	err = r.db.QueryRow(ctx, `
		UPDATE pellet_test_detections SET
			center_x      = COALESCE($3, center_x),
			center_y      = COALESCE($4, center_y),
			radius_pixels = COALESCE($5, radius_pixels),
			is_confirmed  = COALESCE($6, is_confirmed),
			is_rejected   = COALESCE($7, is_rejected)
		WHERE id = $1 AND session_id = $2
		RETURNING id, measurement_id, session_id, center_x, center_y, radius_pixels, diameter_mm, confidence, is_confirmed, is_rejected, created_at
	`, detectionID, sessionID, in.CenterX, in.CenterY, in.RadiusPixels, in.IsConfirmed, in.IsRejected).Scan(
		&d.ID, &d.MeasurementID, &d.SessionID,
		&d.CenterX, &d.CenterY, &d.RadiusPixels,
		&d.DiameterMM, &d.Confidence,
		&d.IsConfirmed, &d.IsRejected, &d.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("update detection: %w", err)
	}
	return &d, nil
}

func (r *PelletTestRepository) DeleteDetection(ctx context.Context, detectionID, sessionID, userID string) error {
	var exists bool
	err := r.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pellet_test_sessions WHERE id = $1 AND user_id = $2)`, sessionID, userID).Scan(&exists)
	if err != nil {
		return fmt.Errorf("verify session: %w", err)
	}
	if !exists {
		return ErrNotFound
	}

	tag, err := r.db.Exec(ctx, `DELETE FROM pellet_test_detections WHERE id = $1 AND session_id = $2`, detectionID, sessionID)
	if err != nil {
		return fmt.Errorf("delete detection: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *PelletTestRepository) GetMeasurementsBySession(ctx context.Context, sessionID string) ([]*model.PelletTestMeasurement, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+measurementCols+`
		FROM pellet_test_measurements
		WHERE session_id = $1
		ORDER BY created_at
	`, sessionID)
	if err != nil {
		return nil, fmt.Errorf("list session measurements: %w", err)
	}
	defer rows.Close()

	var measurements []*model.PelletTestMeasurement
	for rows.Next() {
		m, err := scanMeasurement(rows)
		if err != nil {
			return nil, fmt.Errorf("scan measurement: %w", err)
		}
		measurements = append(measurements, m)
	}
	return measurements, rows.Err()
}

func (r *PelletTestRepository) ListDetectionsBySession(ctx context.Context, sessionID string) ([]*model.PelletTestDetection, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, measurement_id, session_id, center_x, center_y, radius_pixels, diameter_mm, confidence, is_confirmed, is_rejected, created_at
		FROM pellet_test_detections
		WHERE session_id = $1
		ORDER BY created_at
	`, sessionID)
	if err != nil {
		return nil, fmt.Errorf("list session detections: %w", err)
	}
	defer rows.Close()

	var detections []*model.PelletTestDetection
	for rows.Next() {
		var d model.PelletTestDetection
		if err := rows.Scan(
			&d.ID, &d.MeasurementID, &d.SessionID,
			&d.CenterX, &d.CenterY, &d.RadiusPixels,
			&d.DiameterMM, &d.Confidence,
			&d.IsConfirmed, &d.IsRejected, &d.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan detection: %w", err)
		}
		detections = append(detections, &d)
	}
	return detections, rows.Err()
}

func (r *PelletTestRepository) ReplaceDetectionsForMeasurement(ctx context.Context, measurementID, sessionID string, detections []model.CreateDetectionInput) ([]*model.PelletTestDetection, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `DELETE FROM pellet_test_detections WHERE measurement_id = $1 AND session_id = $2`, measurementID, sessionID); err != nil {
		return nil, fmt.Errorf("delete detections: %w", err)
	}

	results := make([]*model.PelletTestDetection, 0, len(detections))
	for _, d := range detections {
		var det model.PelletTestDetection
		err := tx.QueryRow(ctx, `
			INSERT INTO pellet_test_detections (measurement_id, session_id, center_x, center_y, radius_pixels, diameter_mm, confidence)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			RETURNING id, measurement_id, session_id, center_x, center_y, radius_pixels, diameter_mm, confidence, is_confirmed, is_rejected, created_at
		`, measurementID, sessionID, d.CenterX, d.CenterY, d.RadiusPixels, d.DiameterMM, d.Confidence).Scan(
			&det.ID, &det.MeasurementID, &det.SessionID,
			&det.CenterX, &det.CenterY, &det.RadiusPixels,
			&det.DiameterMM, &det.Confidence,
			&det.IsConfirmed, &det.IsRejected, &det.CreatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("insert detection: %w", err)
		}
		results = append(results, &det)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit tx: %w", err)
	}
	return results, nil
}

func (r *PelletTestRepository) UpdateMeasurementDetectionMeta(ctx context.Context, measurementID string, method string, holeCount int, autoGroupMM, autoGroupMOA, confidence *float64) error {
	_, err := r.db.Exec(ctx, `
		UPDATE pellet_test_measurements SET
			detection_method     = $2,
			detected_hole_count  = $3,
			auto_group_size_mm   = $4,
			auto_group_size_moa  = $5,
			detection_confidence = $6,
			updated_at           = NOW()
		WHERE id = $1
	`, measurementID, method, holeCount, autoGroupMM, autoGroupMOA, confidence)
	if err != nil {
		return fmt.Errorf("update measurement detection meta: %w", err)
	}
	return nil
}

func (r *PelletTestRepository) SetAnnotatedImage(ctx context.Context, measurementID, imageID string) error {
	_, err := r.db.Exec(ctx, `
		UPDATE pellet_test_measurements SET annotated_image_id = $2, updated_at = NOW() WHERE id = $1
	`, measurementID, imageID)
	if err != nil {
		return fmt.Errorf("set annotated image: %w", err)
	}
	return nil
}

// ── Public Leaderboard ──────────────────────────────────────────────────────────

func (r *PelletTestRepository) GetPublicLeaderboard(ctx context.Context, limit, offset int, excludeSimulated bool) ([]*model.PublicLeaderboardEntry, error) {
	simFilter := ""
	if excludeSimulated {
		simFilter = " AND NOT EXISTS (SELECT 1 FROM users u WHERE u.id = s.user_id AND u.is_simulated)"
	}
	rows, err := r.db.Query(ctx, `
		WITH ranked AS (
			SELECT
				p.brand  AS pellet_brand,
				p.model  AS pellet_model,
				p.head_size_mm,
				p.weight_grains,
				MIN(s.best_group_size_mm)   AS best_group_mm,
				AVG(s.average_group_size_mm) AS avg_group_mm,
				COUNT(DISTINCT s.user_id)::int AS user_count,
				COUNT(DISTINCT s.id)::int    AS test_count,
				SUM(s.group_count)::int      AS total_groups
			FROM pellet_test_sessions s
			JOIN pellets p ON p.id = s.pellet_id
			WHERE s.is_public = true AND s.group_count > 0 AND s.is_draft = FALSE`+simFilter+`
			GROUP BY p.brand, p.model, p.head_size_mm, p.weight_grains
		)
		SELECT pellet_brand, pellet_model, head_size_mm, weight_grains,
			best_group_mm, avg_group_mm, user_count, test_count, total_groups,
			ROW_NUMBER() OVER (ORDER BY best_group_mm ASC, avg_group_mm ASC, test_count DESC)::int AS rank
		FROM ranked
		ORDER BY rank
		LIMIT $1 OFFSET $2
	`, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("get public leaderboard: %w", err)
	}
	defer rows.Close()

	var entries []*model.PublicLeaderboardEntry
	for rows.Next() {
		var e model.PublicLeaderboardEntry
		if err := rows.Scan(
			&e.PelletBrand, &e.PelletModel, &e.HeadSizeMM, &e.WeightGrains,
			&e.BestGroupMM, &e.AvgGroupMM, &e.UserCount, &e.TestCount, &e.TotalGroups,
			&e.Rank,
		); err != nil {
			return nil, fmt.Errorf("scan public leaderboard: %w", err)
		}
		entries = append(entries, &e)
	}
	return entries, rows.Err()
}

// ── Batch Report ────────────────────────────────────────────────────────────────

func (r *PelletTestRepository) GetBatchReport(ctx context.Context, userID string, pelletID *string) ([]*model.BatchReportEntry, error) {
	query := `
		SELECT
			COALESCE(p.batch_code, 'N/A') AS batch_code,
			p.brand, p.model,
			COUNT(DISTINCT s.id)::int AS test_count,
			COALESCE(SUM(s.group_count), 0)::int AS total_groups,
			MIN(s.best_group_size_mm),
			AVG(s.average_group_size_mm),
			STDDEV_POP(s.average_group_size_mm),
			MAX(s.test_date)::text
		FROM pellet_test_sessions s
		JOIN pellets p ON p.id = s.pellet_id
		WHERE s.user_id = $1 AND s.group_count > 0 AND s.is_draft = FALSE
	`
	args := []any{userID}
	if pelletID != nil {
		query += ` AND s.pellet_id = $2`
		args = append(args, *pelletID)
	}
	query += `
		GROUP BY p.batch_code, p.brand, p.model
		ORDER BY batch_code, MIN(s.best_group_size_mm) ASC
	`

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("get batch report: %w", err)
	}
	defer rows.Close()

	var entries []*model.BatchReportEntry
	for rows.Next() {
		var e model.BatchReportEntry
		if err := rows.Scan(
			&e.BatchCode, &e.PelletBrand, &e.PelletModel,
			&e.TestCount, &e.TotalGroups,
			&e.BestGroupMM, &e.AvgGroupMM, &e.Consistency,
			&e.LastTested,
		); err != nil {
			return nil, fmt.Errorf("scan batch report: %w", err)
		}
		entries = append(entries, &e)
	}
	return entries, rows.Err()
}

// ── Combo Analytics ─────────────────────────────────────────────────────────────

func (r *PelletTestRepository) GetComboAnalytics(ctx context.Context, userID string, rifleID *string) ([]*model.ComboPerformanceSummary, error) {
	query := `
		SELECT
			pts.rifle_id,
			r.make || ' ' || r.model                                        AS rifle_name,
			pts.pellet_id,
			p.brand || ' ' || p.model                                       AS pellet_name,
			MIN(pts.best_group_size_mm)                                     AS best_group_mm,
			ROUND(AVG(pts.average_group_size_mm)::numeric, 2)               AS avg_group_mm,
			COUNT(DISTINCT pts.id)::int                                     AS test_count,
			ROUND(COALESCE(STDDEV_POP(pts.average_group_size_mm), 0)::numeric, 2) AS consistency,
			MAX(pts.test_date)::text                                        AS last_tested
		FROM pellet_test_sessions pts
		JOIN rifles r  ON r.id  = pts.rifle_id
		JOIN pellets p ON p.id  = pts.pellet_id
		WHERE pts.user_id = $1 AND pts.is_draft = FALSE
	`
	args := []any{userID}
	if rifleID != nil {
		query += ` AND pts.rifle_id = $2`
		args = append(args, *rifleID)
	}
	query += `
		GROUP BY pts.rifle_id, r.make, r.model, pts.pellet_id, p.brand, p.model
		ORDER BY best_group_mm ASC NULLS LAST
	`

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("get combo analytics: %w", err)
	}
	defer rows.Close()

	var combos []*model.ComboPerformanceSummary
	for rows.Next() {
		var c model.ComboPerformanceSummary
		if err := rows.Scan(
			&c.RifleID, &c.RifleName, &c.PelletID, &c.PelletName,
			&c.BestGroupMM, &c.AvgGroupMM, &c.TestCount, &c.Consistency, &c.LastTested,
		); err != nil {
			return nil, fmt.Errorf("scan combo: %w", err)
		}
		combos = append(combos, &c)
	}
	return combos, rows.Err()
}

// ── Confidence Badge ────────────────────────────────────────────────────────────

func (r *PelletTestRepository) GetConfidenceData(ctx context.Context, userID, rifleID, pelletID string) (int, *float64, error) {
	var testCount int
	var consistency *float64
	err := r.db.QueryRow(ctx, `
		SELECT
			COUNT(DISTINCT s.id)::int,
			STDDEV_POP(s.average_group_size_mm)
		FROM pellet_test_sessions s
		WHERE s.user_id = $1 AND s.rifle_id = $2 AND s.pellet_id = $3 AND s.group_count > 0 AND s.is_draft = FALSE
	`, userID, rifleID, pelletID).Scan(&testCount, &consistency)
	if err != nil {
		return 0, nil, fmt.Errorf("get confidence data: %w", err)
	}
	return testCount, consistency, nil
}
