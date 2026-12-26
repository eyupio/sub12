package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jnnngs/sub-12/backend/internal/model"
)

var ErrNotFound = errors.New("not found")
var ErrConflict = errors.New("already exists")

// ErrCardRejected and ErrCardDraft signal score-card verification state
// preconditions (an admin action attempted on a rejected or draft card).
var ErrCardRejected = errors.New("score card is rejected")
var ErrCardDraft = errors.New("score card is a draft")

type UserRepository struct {
	db *pgxpool.Pool
}

func NewUserRepository(db *pgxpool.Pool) *UserRepository {
	return &UserRepository{db: db}
}

func (r *UserRepository) Create(ctx context.Context, email, displayName, passwordHash string) (*model.User, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	var u model.User
	err = tx.QueryRow(ctx, `
		INSERT INTO users (email, display_name, password_hash)
		VALUES ($1, $2, $3)
		RETURNING id, email, password_hash, role, display_name, bio, location, club, avatar_url, profile_visibility, default_score_visibility, feed_opt_out, show_follower_counts, star_level, default_distance_unit, default_measurement_unit, date_format, time_format, timezone, totp_secret, totp_enabled, totp_enrolled_at, created_at, updated_at, coalesce(slug, '') AS slug
	`, email, displayName, passwordHash).Scan(
		&u.ID, &u.Email, &u.PasswordHash, &u.Role, &u.DisplayName,
		&u.Bio, &u.Location, &u.Club, &u.AvatarURL, &u.ProfileVisibility,
		&u.DefaultScoreVisibility, &u.FeedOptOut, &u.ShowFollowerCounts, &u.StarLevel, &u.DefaultDistanceUnit, &u.DefaultMeasurementUnit, &u.DateFormat, &u.TimeFormat, &u.Timezone, &u.TOTPSecret, &u.TOTPEnabled, &u.TOTPEnrolledAt, &u.CreatedAt, &u.UpdatedAt, &u.Slug,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, ErrConflict
		}
		return nil, fmt.Errorf("create user: %w", err)
	}

	if u.Slug, err = syncShareSlug(ctx, tx, SlugEntityUser, u.ID, u.DisplayName, u.Slug); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit create user: %w", err)
	}
	return &u, nil
}

func (r *UserRepository) GetByEmail(ctx context.Context, email string) (*model.User, error) {
	var u model.User
	err := r.db.QueryRow(ctx, `
		SELECT id, email, password_hash, role, display_name, bio, location, club, avatar_url, profile_visibility, default_score_visibility, feed_opt_out, show_follower_counts, star_level, default_distance_unit, default_measurement_unit, date_format, time_format, timezone, totp_secret, totp_enabled, totp_enrolled_at, created_at, updated_at, coalesce(slug, '') AS slug
		FROM users WHERE email = $1
	`, email).Scan(
		&u.ID, &u.Email, &u.PasswordHash, &u.Role, &u.DisplayName,
		&u.Bio, &u.Location, &u.Club, &u.AvatarURL, &u.ProfileVisibility,
		&u.DefaultScoreVisibility, &u.FeedOptOut, &u.ShowFollowerCounts, &u.StarLevel, &u.DefaultDistanceUnit, &u.DefaultMeasurementUnit, &u.DateFormat, &u.TimeFormat, &u.Timezone, &u.TOTPSecret, &u.TOTPEnabled, &u.TOTPEnrolledAt, &u.CreatedAt, &u.UpdatedAt, &u.Slug,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get user by email: %w", err)
	}
	return &u, nil
}

func (r *UserRepository) GetByID(ctx context.Context, id string) (*model.User, error) {
	id, err := resolveEntityRef(ctx, r.db, SlugEntityUser, id)
	if err != nil {
		return nil, err
	}
	var u model.User
	err = r.db.QueryRow(ctx, `
		SELECT id, email, password_hash, role, display_name, bio, location, club, avatar_url, profile_visibility, default_score_visibility, feed_opt_out, show_follower_counts, star_level, default_distance_unit, default_measurement_unit, date_format, time_format, timezone, totp_secret, totp_enabled, totp_enrolled_at, created_at, updated_at, coalesce(slug, '') AS slug
		FROM users WHERE id = $1
	`, id).Scan(
		&u.ID, &u.Email, &u.PasswordHash, &u.Role, &u.DisplayName,
		&u.Bio, &u.Location, &u.Club, &u.AvatarURL, &u.ProfileVisibility,
		&u.DefaultScoreVisibility, &u.FeedOptOut, &u.ShowFollowerCounts, &u.StarLevel, &u.DefaultDistanceUnit, &u.DefaultMeasurementUnit, &u.DateFormat, &u.TimeFormat, &u.Timezone, &u.TOTPSecret, &u.TOTPEnabled, &u.TOTPEnrolledAt, &u.CreatedAt, &u.UpdatedAt, &u.Slug,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get user by id: %w", err)
	}
	return &u, nil
}

func (r *UserRepository) UpdateMe(ctx context.Context, id string, in *model.UpdateProfileInput) (*model.User, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	var u model.User
	err = tx.QueryRow(ctx, `
		UPDATE users
		SET
			display_name             = COALESCE($2, display_name),
			bio                      = COALESCE($3, bio),
			location                 = COALESCE($4, location),
			club                     = COALESCE($5, club),
			profile_visibility       = COALESCE($6, profile_visibility),
			default_score_visibility = COALESCE($7, default_score_visibility),
			feed_opt_out             = COALESCE($8, feed_opt_out),
			show_follower_counts     = COALESCE($9, show_follower_counts),
			default_distance_unit    = COALESCE($10, default_distance_unit),
			default_measurement_unit = COALESCE($11, default_measurement_unit),
			date_format              = COALESCE($12, date_format),
			time_format              = COALESCE($13, time_format),
			timezone                 = COALESCE($14, timezone),
			updated_at               = NOW()
		WHERE id = $1
		RETURNING id, email, password_hash, role, display_name, bio, location, club, avatar_url, profile_visibility, default_score_visibility, feed_opt_out, show_follower_counts, star_level, default_distance_unit, default_measurement_unit, date_format, time_format, timezone, totp_secret, totp_enabled, totp_enrolled_at, created_at, updated_at, coalesce(slug, '') AS slug
	`, id, in.DisplayName, in.Bio, in.Location, in.Club, in.ProfileVisibility, in.DefaultScoreVisibility, in.FeedOptOut, in.ShowFollowerCounts, in.DefaultDistanceUnit, in.DefaultMeasurementUnit, in.DateFormat, in.TimeFormat, in.Timezone).Scan(
		&u.ID, &u.Email, &u.PasswordHash, &u.Role, &u.DisplayName,
		&u.Bio, &u.Location, &u.Club, &u.AvatarURL, &u.ProfileVisibility,
		&u.DefaultScoreVisibility, &u.FeedOptOut, &u.ShowFollowerCounts, &u.StarLevel, &u.DefaultDistanceUnit, &u.DefaultMeasurementUnit, &u.DateFormat, &u.TimeFormat, &u.Timezone, &u.TOTPSecret, &u.TOTPEnabled, &u.TOTPEnrolledAt, &u.CreatedAt, &u.UpdatedAt, &u.Slug,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("update user: %w", err)
	}

	// Renaming re-derives the slug; the previous one stays in
	// share_slug_aliases so links already shared keep resolving.
	if u.Slug, err = syncShareSlug(ctx, tx, SlugEntityUser, u.ID, u.DisplayName, u.Slug); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit update user: %w", err)
	}
	return &u, nil
}

func (r *UserRepository) UpdateAvatarURL(ctx context.Context, id, avatarURL string) (*model.User, error) {
	var u model.User
	err := r.db.QueryRow(ctx, `
		UPDATE users
		SET avatar_url = $2, updated_at = NOW()
		WHERE id = $1
		RETURNING id, email, password_hash, role, display_name, bio, location, club, avatar_url, profile_visibility, default_score_visibility, feed_opt_out, show_follower_counts, star_level, default_distance_unit, default_measurement_unit, date_format, time_format, timezone, totp_secret, totp_enabled, totp_enrolled_at, created_at, updated_at, coalesce(slug, '') AS slug
	`, id, avatarURL).Scan(
		&u.ID, &u.Email, &u.PasswordHash, &u.Role, &u.DisplayName,
		&u.Bio, &u.Location, &u.Club, &u.AvatarURL, &u.ProfileVisibility,
		&u.DefaultScoreVisibility, &u.FeedOptOut, &u.ShowFollowerCounts, &u.StarLevel, &u.DefaultDistanceUnit, &u.DefaultMeasurementUnit, &u.DateFormat, &u.TimeFormat, &u.Timezone, &u.TOTPSecret, &u.TOTPEnabled, &u.TOTPEnrolledAt, &u.CreatedAt, &u.UpdatedAt, &u.Slug,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("update avatar url: %w", err)
	}
	return &u, nil
}

func (r *UserRepository) DeleteAvatarURL(ctx context.Context, id string) (*model.User, error) {
	var u model.User
	err := r.db.QueryRow(ctx, `
		UPDATE users
		SET avatar_url = NULL, updated_at = NOW()
		WHERE id = $1
		RETURNING id, email, password_hash, role, display_name, bio, location, club, avatar_url, profile_visibility, default_score_visibility, feed_opt_out, show_follower_counts, star_level, default_distance_unit, default_measurement_unit, date_format, time_format, timezone, totp_secret, totp_enabled, totp_enrolled_at, created_at, updated_at, coalesce(slug, '') AS slug
	`, id).Scan(
		&u.ID, &u.Email, &u.PasswordHash, &u.Role, &u.DisplayName,
		&u.Bio, &u.Location, &u.Club, &u.AvatarURL, &u.ProfileVisibility,
		&u.DefaultScoreVisibility, &u.FeedOptOut, &u.ShowFollowerCounts, &u.StarLevel, &u.DefaultDistanceUnit, &u.DefaultMeasurementUnit, &u.DateFormat, &u.TimeFormat, &u.Timezone, &u.TOTPSecret, &u.TOTPEnabled, &u.TOTPEnrolledAt, &u.CreatedAt, &u.UpdatedAt, &u.Slug,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("delete avatar url: %w", err)
	}
	return &u, nil
}

func (r *UserRepository) UpdatePasswordHash(ctx context.Context, id, passwordHash string) error {
	ct, err := r.db.Exec(ctx, `
		UPDATE users
		SET password_hash = $2, updated_at = NOW()
		WHERE id = $1
	`, id, passwordHash)
	if err != nil {
		return fmt.Errorf("update password hash: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *UserRepository) UpdateEmail(ctx context.Context, id, email string) (*model.User, error) {
	var u model.User
	err := r.db.QueryRow(ctx, `
		UPDATE users
		SET email = $2, updated_at = NOW()
		WHERE id = $1
		RETURNING id, email, password_hash, role, display_name, bio, location, club, avatar_url, profile_visibility, default_score_visibility, feed_opt_out, show_follower_counts, star_level, default_distance_unit, default_measurement_unit, date_format, time_format, timezone, totp_secret, totp_enabled, totp_enrolled_at, created_at, updated_at, coalesce(slug, '') AS slug
	`, id, email).Scan(
		&u.ID, &u.Email, &u.PasswordHash, &u.Role, &u.DisplayName,
		&u.Bio, &u.Location, &u.Club, &u.AvatarURL, &u.ProfileVisibility,
		&u.DefaultScoreVisibility, &u.FeedOptOut, &u.ShowFollowerCounts, &u.StarLevel, &u.DefaultDistanceUnit, &u.DefaultMeasurementUnit, &u.DateFormat, &u.TimeFormat, &u.Timezone, &u.TOTPSecret, &u.TOTPEnabled, &u.TOTPEnrolledAt, &u.CreatedAt, &u.UpdatedAt, &u.Slug,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, ErrConflict
		}
		return nil, fmt.Errorf("update email: %w", err)
	}
	return &u, nil
}

// Search finds users whose display_name prefix-matches query. Private profiles
// are excluded from prefix matches but still findable by exact display_name,
// without the details their profile page withholds.
// Users blocked in either direction relative to viewerID are excluded.
func (r *UserRepository) Search(ctx context.Context, query, viewerID string, limit int) ([]*model.PublicProfile, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := r.db.Query(ctx, `
		SELECT id, display_name, coalesce(slug, '') AS slug,
		       CASE WHEN profile_visibility <> 'private' THEN bio END,
		       CASE WHEN profile_visibility <> 'private' THEN location END,
		       CASE WHEN profile_visibility <> 'private' THEN club END,
		       avatar_url, profile_visibility, show_follower_counts, star_level, created_at
		FROM users
		WHERE deleted_at IS NULL
		  AND LOWER(display_name) LIKE LOWER($1) || '%'
		  AND (profile_visibility <> 'private' OR LOWER(display_name) = LOWER($1))
		  AND ($2 = ''
		       OR id NOT IN (
		           SELECT blocker_id FROM user_blocks WHERE blocked_id = $2::uuid
		           UNION
		           SELECT blocked_id FROM user_blocks WHERE blocker_id = $2::uuid
		       ))
		ORDER BY display_name ASC
		LIMIT $3
	`, query, viewerID, limit)
	if err != nil {
		return nil, fmt.Errorf("search users: %w", err)
	}
	defer rows.Close()

	var results []*model.PublicProfile
	for rows.Next() {
		var p model.PublicProfile
		if err := rows.Scan(&p.ID, &p.DisplayName, &p.Slug, &p.Bio, &p.Location, &p.Club,
			&p.AvatarURL, &p.ProfileVisibility, &p.ShowFollowerCounts, &p.StarLevel, &p.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan user: %w", err)
		}
		results = append(results, &p)
	}
	return results, rows.Err()
}

// UpdateStarLevel recalculates and stores the star_level for a user based on their
// earned achievement count. Called after any achievement is awarded.
func (r *UserRepository) UpdateStarLevel(ctx context.Context, userID string) error {
	_, err := r.db.Exec(ctx, `
		UPDATE users
		SET star_level = LEAST(5, (
			SELECT COUNT(*)::int / 3
			FROM user_achievements
			WHERE user_id = $1
		))
		WHERE id = $1
	`, userID)
	if err != nil {
		return fmt.Errorf("update star level: %w", err)
	}
	return nil
}

// ListAll returns a paginated list of active (non-soft-deleted) users for
// admin use, plus the total count. Soft-deleted rows are retained in the
// database for referential integrity but must not appear in admin listings,
// where they would surface scrubbed tombstone emails alongside live users.
// When hideSimulated is true, simulated (bot) accounts are excluded.
func (r *UserRepository) ListAll(ctx context.Context, limit, offset int, hideSimulated bool) ([]*model.AdminUser, int, error) {
	where := "deleted_at IS NULL"
	if hideSimulated {
		where += " AND NOT is_simulated"
	}
	var total int
	if err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE `+where).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count users: %w", err)
	}

	rows, err := r.db.Query(ctx, `
		SELECT id, email, role, display_name, bio, location, club, avatar_url, is_simulated, created_at, updated_at
		FROM users
		WHERE `+where+`
		ORDER BY created_at DESC
		LIMIT $1 OFFSET $2
	`, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("list all users: %w", err)
	}
	defer rows.Close()

	var users []*model.AdminUser
	for rows.Next() {
		var u model.AdminUser
		if err := rows.Scan(&u.ID, &u.Email, &u.Role, &u.DisplayName,
			&u.Bio, &u.Location, &u.Club, &u.AvatarURL, &u.IsSimulated,
			&u.CreatedAt, &u.UpdatedAt); err != nil {
			return nil, 0, fmt.Errorf("scan admin user: %w", err)
		}
		users = append(users, &u)
	}
	return users, total, rows.Err()
}

// GetAdminByID returns the full user record (including email) for admin use.
// ListAllUserIDs returns every live account, for platform-wide fan-out.
// Simulated personas are excluded: they are scenery, and notifying them would
// inflate an announcement's reported reach with accounts nobody reads.
func (r *UserRepository) ListAllUserIDs(ctx context.Context) ([]string, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id FROM users
		WHERE deleted_at IS NULL AND NOT is_simulated
	`)
	if err != nil {
		return nil, fmt.Errorf("list all user ids: %w", err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan user id: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// AdminExists reports whether the deployment has at least one live
// administrator. It is the second gate on the setup wizard: even if the
// site_settings stamp were somehow cleared, a deployment that already has an
// administrator is one somebody is running, and the wizard stays shut.
func (r *UserRepository) AdminExists(ctx context.Context) (bool, error) {
	var exists bool
	if err := r.db.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM users WHERE role = 'admin' AND deleted_at IS NULL)
	`).Scan(&exists); err != nil {
		return false, fmt.Errorf("check admin exists: %w", err)
	}
	return exists, nil
}

func (r *UserRepository) GetAdminByID(ctx context.Context, id string) (*model.AdminUser, error) {
	var u model.AdminUser
	err := r.db.QueryRow(ctx, `
		SELECT id, email, role, display_name, bio, location, club, avatar_url, is_simulated, created_at, updated_at
		FROM users WHERE id = $1 AND deleted_at IS NULL
	`, id).Scan(&u.ID, &u.Email, &u.Role, &u.DisplayName,
		&u.Bio, &u.Location, &u.Club, &u.AvatarURL, &u.IsSimulated,
		&u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get admin user by id: %w", err)
	}
	return &u, nil
}

// UpdateRole sets a user's role and returns the updated record.
func (r *UserRepository) UpdateRole(ctx context.Context, id, role string) (*model.AdminUser, error) {
	var u model.AdminUser
	err := r.db.QueryRow(ctx, `
		UPDATE users SET role = $2, updated_at = NOW()
		WHERE id = $1 AND deleted_at IS NULL
		RETURNING id, email, role, display_name, bio, location, club, avatar_url, is_simulated, created_at, updated_at
	`, id, role).Scan(&u.ID, &u.Email, &u.Role, &u.DisplayName,
		&u.Bio, &u.Location, &u.Club, &u.AvatarURL, &u.IsSimulated,
		&u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("update user role: %w", err)
	}
	return &u, nil
}

// Delete removes a user by ID.
func (r *UserRepository) Delete(ctx context.Context, id string) error {
	ct, err := r.db.Exec(ctx, `DELETE FROM users WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete user: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// SoftDelete marks the user as deleted for GDPR-compliant account removal.
// The row is retained (to preserve referential integrity for score cards,
// comments, etc.) but the login path rejects the user and public reads
// treat the profile as absent. Display name is scrubbed to a tombstone, and the
// share slugs go with it because they spell out the name.
func (r *UserRepository) SoftDelete(ctx context.Context, id string) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	ct, err := tx.Exec(ctx, `
		UPDATE users
		SET deleted_at            = NOW(),
		    deletion_requested_at = COALESCE(deletion_requested_at, NOW()),
		    email                 = 'deleted-' || id || '@removed.invalid',
		    password_hash         = NULL,
		    display_name          = 'Deleted user',
		    slug                  = NULL,
		    role                  = 'user',
		    bio                   = NULL,
		    location              = NULL,
		    club                  = NULL,
		    avatar_url            = NULL,
		    profile_visibility    = 'private',
		    feed_opt_out          = TRUE,
		    updated_at            = NOW()
		WHERE id = $1 AND deleted_at IS NULL
	`, id)
	if err != nil {
		return fmt.Errorf("soft delete user: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	if _, err := tx.Exec(ctx,
		`DELETE FROM share_slug_aliases WHERE entity_type = $1 AND entity_id = $2`, SlugEntityUser, id,
	); err != nil {
		return fmt.Errorf("remove deleted user's slugs: %w", err)
	}
	return tx.Commit(ctx)
}

// GetActiveRole returns the user's role as it stands now, or ErrNotFound once
// the account is deleted.
func (r *UserRepository) GetActiveRole(ctx context.Context, id string) (string, error) {
	var role string
	err := r.db.QueryRow(ctx, `SELECT role FROM users WHERE id = $1 AND deleted_at IS NULL`, id).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("get active role: %w", err)
	}
	return role, nil
}

// CreateExportRequest records that a user requested a copy of their data.
func (r *UserRepository) CreateExportRequest(ctx context.Context, userID string) (string, error) {
	var id string
	err := r.db.QueryRow(ctx, `
		INSERT INTO data_export_requests (user_id, status, completed_at)
		VALUES ($1, 'completed', NOW())
		RETURNING id
	`, userID).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("create export request: %w", err)
	}
	return id, nil
}

// isUniqueViolation checks for PostgreSQL unique constraint error (code 23505).
func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
