package service

import (
	"context"
	"strings"
	"testing"

	"github.com/jnnngs/sub-12/backend/internal/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOverLength(t *testing.T) {
	within := "abc"
	exact := strings.Repeat("a", 10)
	over := strings.Repeat("a", 11)
	// Runes, not bytes: a multi-byte string is measured by character count, so a
	// non-ASCII entry is not punished against an ASCII one.
	multibyte := strings.Repeat("é", 10)

	assert.False(t, overLength(nil, 10), "an absent field always passes")
	assert.False(t, overLength(&within, 10))
	assert.False(t, overLength(&exact, 10), "the cap itself is allowed")
	assert.True(t, overLength(&over, 10))
	assert.False(t, overLength(&multibyte, 10), "10 runes of 2 bytes each is 10, not 20")
}

// Every free-text field that reaches a TEXT column needs a service-layer cap:
// Postgres does not push back, and these rows are re-served on every read —
// a league's description on the unauthenticated directory, gear on the
// showcase. Validation refuses before any repository call, so zero-value
// services reach it with no database.
func TestServices_FreeTextLengthCaps(t *testing.T) {
	ctx := context.Background()
	long := strings.Repeat("a", 5001)
	name := strings.Repeat("n", maxEntityNameLen+1)

	t.Run("league name and description", func(t *testing.T) {
		svc := &LeagueService{}
		_, err := svc.Create(ctx, "user", &model.CreateLeagueInput{Name: name})
		require.Error(t, err)
		assert.ErrorIs(t, err, ErrInvalidLeague)

		_, err = svc.Create(ctx, "user", &model.CreateLeagueInput{Name: "ok", Description: &long})
		require.Error(t, err)
		assert.ErrorIs(t, err, ErrInvalidLeague)
	})

	// Club Create was the sibling write path missed by the cap sweep: Update
	// (ValidateClubUpdate) bounded every TEXT field, but Create went straight
	// to the repository with only the handler's 1 MiB body cap. A club's name
	// and description are re-served on the unauthenticated clubs directory.
	t.Run("club name and description", func(t *testing.T) {
		svc := &ClubService{}
		_, err := svc.Create(ctx, "user", &model.CreateClubInput{Name: name})
		require.Error(t, err)
		assert.ErrorIs(t, err, ErrInvalidClub)

		_, err = svc.Create(ctx, "user", &model.CreateClubInput{Name: "ok", Description: &long})
		require.Error(t, err)
		assert.ErrorIs(t, err, ErrInvalidClub)

		overName := name
		assert.ErrorIs(t, ValidateClubUpdate(&model.UpdateClubInput{Name: &overName}), ErrClubValidation)
	})

	t.Run("event name, description and location", func(t *testing.T) {
		require.ErrorIs(t, validateEventInput(&model.CreateEventInput{Name: name, Discipline: "ft"}), ErrInvalidEvent)
		require.ErrorIs(t, validateEventInput(&model.CreateEventInput{Name: "ok", Discipline: "ft", Description: &long}), ErrInvalidEvent)
		require.ErrorIs(t, validateEventInput(&model.CreateEventInput{Name: "ok", Discipline: "ft", Location: &long}), ErrInvalidEvent)
	})

	t.Run("score card notes and location", func(t *testing.T) {
		assert.ErrorIs(t, validateCardText(&long, nil), ErrInvalidCard)
		assert.ErrorIs(t, validateCardText(nil, &long), ErrInvalidCard)
		assert.NoError(t, validateCardText(nil, nil), "both absent is a valid card")
	})

	t.Run("rifle", func(t *testing.T) {
		assert.ErrorIs(t, validateRifleText(&long, nil, nil, nil), ErrInvalidGear)
		assert.ErrorIs(t, validateRifleText(nil, &long, nil, nil), ErrInvalidGear)
		assert.ErrorIs(t, validateRifleText(nil, nil, &long, nil), ErrInvalidGear)
		assert.ErrorIs(t, validateRifleText(nil, nil, nil, &long), ErrInvalidGear)
		assert.NoError(t, validateRifleText(nil, nil, nil, nil))
	})

	t.Run("pellet", func(t *testing.T) {
		assert.ErrorIs(t, validatePelletText(&long, nil, nil, nil), ErrInvalidGear)
		assert.ErrorIs(t, validatePelletText(nil, &long, nil, nil), ErrInvalidGear)
		assert.ErrorIs(t, validatePelletText(nil, nil, &long, nil), ErrInvalidGear)
		assert.ErrorIs(t, validatePelletText(nil, nil, nil, &long), ErrInvalidGear)
		assert.NoError(t, validatePelletText(nil, nil, nil, nil))
	})

	t.Run("location", func(t *testing.T) {
		assert.ErrorIs(t, validateLocationText(&long, nil, nil), ErrInvalidGear)
		assert.ErrorIs(t, validateLocationText(nil, &long, nil), ErrInvalidGear)
		assert.ErrorIs(t, validateLocationText(nil, nil, &long), ErrInvalidGear)
		assert.NoError(t, validateLocationText(nil, nil, nil))
	})

	// The Join and AddGuest paths persist team, weapon_class and weapon_label
	// on event_participants and re-serve them on the participant listing every
	// event viewer sees. Same shape as the entity fields above, and the same
	// commit that capped event Create/Update missed these.
	t.Run("event participant free-text (team, weapon_class, weapon_label)", func(t *testing.T) {
		assert.ErrorIs(t, validateEventParticipantText(&long, nil, nil), ErrInvalidEvent)
		assert.ErrorIs(t, validateEventParticipantText(nil, &long, nil), ErrInvalidEvent)
		assert.ErrorIs(t, validateEventParticipantText(nil, nil, &long), ErrInvalidEvent)
		assert.NoError(t, validateEventParticipantText(nil, nil, nil), "all absent is a valid entry")
	})

	// A pellet-test session's location, notes, bench_setup and scope_details
	// all reach unbounded TEXT columns and are re-served on the public session
	// showcase (GetForViewer). Create, QuickCreate and Update all persist them,
	// so all three paths validate through the shared helper.
	t.Run("pellet-test session free-text (location, notes, bench_setup, scope_details)", func(t *testing.T) {
		assert.ErrorIs(t, validatePelletTestSessionText(&long, nil, nil, nil), ErrInvalidPelletTest)
		assert.ErrorIs(t, validatePelletTestSessionText(nil, &long, nil, nil), ErrInvalidPelletTest)
		assert.ErrorIs(t, validatePelletTestSessionText(nil, nil, &long, nil), ErrInvalidPelletTest)
		assert.ErrorIs(t, validatePelletTestSessionText(nil, nil, nil, &long), ErrInvalidPelletTest)
		assert.NoError(t, validatePelletTestSessionText(nil, nil, nil, nil), "all absent is a valid session")
	})

	// Group notes and image captions land in TEXT columns and are re-served on
	// every read of the session via hydrateSession's listGroups / listImages.
	// The session-level sweep capped location/notes/bench_setup/scope_details
	// but missed these two per-child write paths — same shape as the event
	// Join/AddGuest miss in the journal.
	t.Run("pellet-test group notes", func(t *testing.T) {
		assert.ErrorIs(t, validatePelletTestGroupText(&long), ErrInvalidPelletTest)
		assert.NoError(t, validatePelletTestGroupText(nil), "an absent field always passes")
	})

	t.Run("pellet-test image caption", func(t *testing.T) {
		assert.ErrorIs(t, validatePelletTestImageCaption(&long), ErrInvalidPelletTest)
		assert.NoError(t, validatePelletTestImageCaption(nil), "an absent field always passes")
	})

	// A feature request's title and refined_description land in TEXT columns on
	// feature_requests and are re-served on every roadmap read to every viewer
	// in scope. The admin edit (CreateFromTicket, Update) was the uncapped
	// path — a scoped moderator could put a multi-MiB blob there and have it
	// amplified on every subsequent board render. Same shape as support-ticket
	// Title/Description, with which the caps are shared.
	t.Run("feature request title and refined_description", func(t *testing.T) {
		overTitle := strings.Repeat("a", maxSupportTitleLen+1)
		overBody := strings.Repeat("a", maxSupportBodyLen+1)
		assert.ErrorIs(t, validateFeatureRequestText(&overTitle, nil), ErrFeatureRequestTitleTooLong)
		assert.ErrorIs(t, validateFeatureRequestText(nil, &overBody), ErrFeatureRequestBodyTooLong)
		assert.NoError(t, validateFeatureRequestText(nil, nil), "an absent field always passes")
	})

	// post_attachments.image_url is TEXT with no length limit, and the row is
	// re-served on every subsequent read of the post AND copied into the
	// activity-feed meta as AttachmentImageURLs — the classic amplify-on-read
	// shape. Create was the only entry point that writes attachments, and it
	// took the client's list verbatim: handler decodeJSON caps the body at 1
	// MiB, which is one request vs an attacker building a few well-sized posts
	// per user. The validator also rejects unknown attachment types early so
	// the PostgreSQL enum cast's 500 becomes a 422 the client can act on.
	t.Run("post attachments (count, url length, type)", func(t *testing.T) {
		longURL := strings.Repeat("a", maxAttachmentURLLen+1)
		tooMany := make([]model.CreateAttachmentInput, maxPostAttachments+1)
		for i := range tooMany {
			tooMany[i] = model.CreateAttachmentInput{Type: "image"}
		}
		assert.ErrorIs(t, validatePostAttachments(tooMany), ErrPostTooManyAttachments)
		assert.ErrorIs(t, validatePostAttachments([]model.CreateAttachmentInput{{Type: "image", ImageURL: &longURL}}), ErrPostAttachmentURLTooLong)
		assert.ErrorIs(t, validatePostAttachments([]model.CreateAttachmentInput{{Type: "javascript"}}), ErrPostInvalidAttachment)
		assert.NoError(t, validatePostAttachments(nil), "no attachments is a valid post")
		assert.NoError(t, validatePostAttachments([]model.CreateAttachmentInput{{Type: "image"}}), "a well-formed attachment passes")
	})
}
