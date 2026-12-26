package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/rs/zerolog"

	"github.com/jnnngs/sub-12/backend/internal/model"
	"github.com/jnnngs/sub-12/backend/internal/repository"
)

var (
	ErrInvalidCard     = errors.New("invalid score card")
	ErrMaxSubmissions  = errors.New("maximum submissions per round reached")
	ErrEditsLocked     = errors.New("this score card is locked: it has been ruled on, or its event is over")
	ErrRoundClosed     = errors.New("this league has no round open for submissions right now")
	ErrNotLeagueMember = errors.New("league membership required")
)

// ScoreCardRepo is implemented by repository.ScoreCardRepository.
type ScoreCardRepo interface {
	Create(ctx context.Context, userID string, input *model.CreateScoreCardInput, totalScore, xCount int16, maxSubmissions int) (*model.ScoreCard, error)
	CreateDraft(ctx context.Context, userID string, input *model.QuickCreateScoreCardInput) (*model.ScoreCard, error)
	Graduate(ctx context.Context, id, userID string, leagueRoundID *string, maxSubmissions int) (*model.ScoreCard, error)
	GetByID(ctx context.Context, id, userID string) (*model.ScoreCard, error)
	GetPublicByID(ctx context.Context, id string) (*model.ScoreCard, error)
	ListByUser(ctx context.Context, userID string, limit, offset int, scope string, leagueID string) ([]*model.ScoreCardSummary, error)
	GetDraftCount(ctx context.Context, userID string) (int, error)
	UpdateImageURL(ctx context.Context, id, userID, imageURL string) error
	UpdateImageRotation(ctx context.Context, id, userID string, rotation int16) (*model.ScoreCard, error)
	Update(ctx context.Context, id, userID string, input *model.UpdateScoreCardInput, totalScore, xCount int16) (*model.ScoreCard, error)
	Delete(ctx context.Context, id, userID string) error
	IsPersonalBest(ctx context.Context, userID, cardID string, totalScore int16) (bool, error)
	GetPriorScoreStats(ctx context.Context, userID, excludeID string) (*repository.PriorScoreStats, error)
	GetGearLabels(ctx context.Context, cardID string) (string, string, error)
	SubmitToLeague(ctx context.Context, cardID, userID, roundID string) (*model.ScoreCard, error)
	SubmitToEvent(ctx context.Context, cardID, userID, participantID, discipline string, clubID *string) (*model.ScoreCard, error)
	SetVerification(ctx context.Context, id, verification string) error
	GetExistingCardForParticipant(ctx context.Context, eventParticipantID string) (*model.ScoreCard, error)
}

// LeagueConfigRepo provides league config lookups needed by ScoreCardService.
type LeagueConfigRepo interface {
	GetConfigByRoundID(ctx context.Context, roundID string) (*model.LeagueConfig, error)
	CountUserSubmissionsForRound(ctx context.Context, userID, roundID string) (int, error)
	GetLeagueIDByRoundID(ctx context.Context, roundID string) (string, error)
	GetByID(ctx context.Context, id string) (*model.League, error)
	IsMember(ctx context.Context, leagueID, userID string) (bool, error)
	ListAdminIDs(ctx context.Context, leagueID string) ([]string, error)
	RecordOwnerReopen(ctx context.Context, scoreCardID, userID string) error
	RoundAcceptsCards(ctx context.Context, roundID string) (bool, error)
}

// ClubMembershipRepo answers whether a user belongs to a club, so a card can
// only be re-homed to a club its owner is actually in.
type ClubMembershipRepo interface {
	IsMember(ctx context.Context, clubID, userID string) (bool, error)
}

// UserProfileReader returns the profile-visibility flag needed when deciding
// whether to expose a public item to anonymous viewers.
type UserProfileReader interface {
	GetByID(ctx context.Context, id string) (*model.User, error)
}

type ScoreCardService struct {
	cards       ScoreCardRepo
	leagueRepo  LeagueConfigRepo    // optional; nil skips league rule enforcement
	clubs       ClubMembershipRepo  // optional; nil skips club membership checks
	users       UserProfileReader   // optional; nil skips owner-privacy checks
	events      *EventService       // optional; nil disables event-bound submissions
	activity    *ActivityService    // optional; nil disables feed ingestion
	achievement *AchievementService // optional; nil disables achievement evaluation
	// notifications is optional; nil disables the "this card needs validating"
	// fan-out to the league moderators or event scorers who can rule on it.
	notifications *NotificationService
	// volunteers is optional; nil keeps a league card's validation request with
	// the moderators instead of also offering it to members who opted in.
	volunteers ReviewVolunteerRepo
	log        zerolog.Logger
}

func NewScoreCardService(cards ScoreCardRepo, leagueRepo LeagueConfigRepo, activity *ActivityService, achievement *AchievementService) *ScoreCardService {
	return &ScoreCardService{cards: cards, leagueRepo: leagueRepo, activity: activity, achievement: achievement}
}

// SetClubRepo wires the club membership lookup used when a card is re-homed
// to a club. Left unset, club changes are accepted without a membership check.
func (s *ScoreCardService) SetClubRepo(clubs ClubMembershipRepo) {
	s.clubs = clubs
}

// SetEventService wires the EventService dependency. Required for event-bound
// score-card submissions; left unset for environments that don't enable events.
func (s *ScoreCardService) SetEventService(events *EventService) {
	s.events = events
}

// SetUserReader wires a user lookup so GetForViewer can enforce the owner's
// profile_visibility when deciding whether to expose a public card.
func (s *ScoreCardService) SetUserReader(users UserProfileReader) {
	s.users = users
}

// SetNotifications wires notification fan-out. Optional — nil leaves a card
// landing in a league or event to be found by its moderators unprompted.
func (s *ScoreCardService) SetNotifications(n *NotificationService) {
	s.notifications = n
}

// SetReviewVolunteers wires the opt-in pool that widens a league card's
// validation request beyond the people who run the league.
func (s *ScoreCardService) SetReviewVolunteers(v ReviewVolunteerRepo) {
	s.volunteers = v
}

// SetLogger wires a logger used by background goroutines for panic recovery
// and best-effort failure reporting on activity/achievement ingestion.
func (s *ScoreCardService) SetLogger(log zerolog.Logger) {
	s.log = log
}

// notifyValidationRequested tells whoever can rule on a card that one is
// waiting: the league's moderators and owner, or the event's owner and
// delegated scorers. A card that is still a draft, or that arrived already
// verified because its league or event runs without peer verification, asks
// nobody for anything and is skipped.
//
// actorID is who put the card there — usually the shooter, but a scorer
// submitting on a participant's behalf at an event — so they never notify
// themselves.
func (s *ScoreCardService) notifyValidationRequested(ctx context.Context, card *model.ScoreCard, actorID string) {
	if s.notifications == nil {
		return
	}
	plan := s.validationRequestPlan(ctx, card, actorID)
	if plan == nil {
		return
	}
	tid, tt := card.ID, "score_card"
	for _, rid := range plan.Recipients {
		s.notifications.Fanout(ctx, NotifEvent{
			RecipientID: rid,
			ActorID:     actorID,
			Type:        model.NotificationTypeScoreValidationRequested,
			TargetID:    &tid,
			TargetType:  &tt,
			LeagueID:    plan.LeagueID,
			ClubID:      plan.ClubID,
			Metadata:    plan.Metadata,
		})
	}
}

// validationRequestPlan is who to tell and what to say. Split out from the
// fan-out so the recipient rules — moderators but not the shooter, owner
// included, scorers for an event — are testable without a database.
type validationRequestPlan struct {
	Recipients []string
	LeagueID   *string
	ClubID     *string
	Metadata   map[string]any
}

func (s *ScoreCardService) validationRequestPlan(ctx context.Context, card *model.ScoreCard, actorID string) *validationRequestPlan {
	if card == nil || card.IsDraft || card.Verification != "pending" {
		return nil
	}
	// The shooter and whoever filed the card already know it is there.
	skip := map[string]struct{}{actorID: {}, card.UserID: {}}

	if card.LeagueRoundID != nil && *card.LeagueRoundID != "" && s.leagueRepo != nil {
		leagueID, err := s.leagueRepo.GetLeagueIDByRoundID(ctx, *card.LeagueRoundID)
		if err != nil {
			return nil
		}
		meta := map[string]any{"scope": "league", "total_score": card.TotalScore}
		ids, err := s.leagueRepo.ListAdminIDs(ctx, leagueID)
		if err != nil {
			ids = nil
		}
		// The owner holds every capability implicitly and is not necessarily
		// carried in league_members.is_admin.
		var clubID *string
		if league, err := s.leagueRepo.GetByID(ctx, leagueID); err == nil && league != nil {
			ids = append(ids, league.CreatedBy)
			meta["league_name"] = league.Name
			clubID = league.ClubID
		}
		// Members who volunteered to check league cards, and — for a league run
		// under a club — club members who volunteered for their clubs' leagues,
		// who need not be in the league themselves.
		if s.volunteers != nil {
			if v, err := s.volunteers.ListLeagueReviewVolunteers(ctx, leagueID, reviewVolunteerLimit); err == nil {
				ids = append(ids, v...)
			}
			if clubID != nil && *clubID != "" {
				if v, err := s.volunteers.ListClubLeagueReviewVolunteers(ctx, *clubID, reviewVolunteerLimit); err == nil {
					ids = append(ids, v...)
				}
			}
		}
		return &validationRequestPlan{
			Recipients: dedupeExcluding(ids, skip),
			LeagueID:   &leagueID,
			ClubID:     clubID,
			Metadata:   meta,
		}
	}

	if card.EventParticipantID != nil && *card.EventParticipantID != "" && s.events != nil {
		ev, _, err := s.events.LookupParticipantWithEvent(ctx, *card.EventParticipantID)
		if err != nil || ev == nil {
			return nil
		}
		ids, err := s.events.ListVerifierIDs(ctx, ev.ID)
		if err != nil {
			return nil
		}
		return &validationRequestPlan{
			Recipients: dedupeExcluding(ids, skip),
			ClubID:     ev.ClubID,
			Metadata: map[string]any{
				"scope":       "event",
				"event_name":  ev.Name,
				"event_slug":  ev.Slug,
				"total_score": card.TotalScore,
			},
		}
	}
	return nil
}

// dedupeExcluding preserves order, drops blanks and duplicates, and skips the
// ids in skip.
func dedupeExcluding(ids []string, skip map[string]struct{}) []string {
	out := make([]string, 0, len(ids))
	seen := map[string]struct{}{}
	for _, id := range ids {
		if id == "" {
			continue
		}
		if _, excluded := skip[id]; excluded {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

// safeGo runs fn in a goroutine, recovering panics so a failure in async
// activity/achievement ingestion cannot crash the API process.
func (s *ScoreCardService) safeGo(name string, fn func()) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				s.log.Error().Interface("panic", r).Str("task", name).Msg("score_card: background task panicked")
			}
		}()
		fn()
	}()
}

// resolveEventContext validates an event-bound submission. When the input
// references an event_participant_id, we look up the participant and the
// owning event, validate the event's format and live state, and gate on
// submitter permissions. Caller is responsible for overwriting discipline /
// club_id from the returned event so clients can't smuggle inconsistent
// values. Returns (nil, nil) when no event link is present.
func (s *ScoreCardService) resolveEventContext(
	ctx context.Context,
	userID string,
	leagueRoundID, eventParticipantID *string,
) (*model.Event, error) {
	if eventParticipantID == nil || *eventParticipantID == "" {
		return nil, nil
	}
	if leagueRoundID != nil && *leagueRoundID != "" {
		return nil, fmt.Errorf("%w: cannot link a card to both a league round and an event", ErrInvalidCard)
	}
	if s.events == nil {
		return nil, fmt.Errorf("%w: event submissions are not enabled", ErrInvalidCard)
	}
	ev, p, err := s.events.LookupParticipantWithEvent(ctx, *eventParticipantID)
	if err != nil {
		return nil, err
	}
	if ev.Format != model.EventFormatCardSubmission {
		return nil, fmt.Errorf("%w: event does not accept card submissions", ErrInvalidCard)
	}
	if ev.State != model.EventStateLive {
		return nil, fmt.Errorf("%w: event is not live", ErrInvalidCard)
	}
	if err := s.events.EnsureCanSubmitCardForParticipant(ctx, ev, p, userID); err != nil {
		return nil, err
	}
	return ev, nil
}

// applyEventDefaults overwrites the discipline / club_id fields pointed to by
// discipline and clubID with the event's values, so a client cannot store
// mismatched values for an event-bound card. Shared by Create (whose input's
// fields differ in name-only from QuickCreate's) via pointer-to-field.
func applyEventDefaults(discipline, clubID **string, ev *model.Event) {
	if ev.Discipline != "" {
		d := ev.Discipline
		*discipline = &d
	}
	if ev.ClubID != nil {
		c := *ev.ClubID
		*clubID = &c
	}
}

// validateCardText caps the two free-text fields a card carries. A card's notes
// travel with it into every feed item, league standing row and share view, so
// an unbounded value is re-served far more often than it is written.
// validateCardVisibility mirrors the check UserService.UpdateMe applies to
// default_score_visibility. The column is plain TEXT with no CHECK constraint
// and the repository writes the value through a COALESCE, so an unrecognised
// string is stored verbatim — and every reader compares against the three
// known values, so the card silently becomes invisible to everyone but its
// owner, who can always read their own. Create and QuickCreate normalise an
// unknown value to "public" at the repository; Update had no equivalent.
func validateCardVisibility(visibility *string) error {
	if visibility == nil {
		return nil
	}
	switch *visibility {
	case "public", "followers", "private":
		return nil
	}
	return fmt.Errorf("%w: visibility must be 'public', 'followers' or 'private'", ErrInvalidCard)
}

func validateCardText(notes, location *string) error {
	if overLength(notes, maxFreeNotesLen) {
		return fmt.Errorf("%w: notes must be %d characters or fewer", ErrInvalidCard, maxFreeNotesLen)
	}
	if overLength(location, maxShortDetailLen) {
		return fmt.Errorf("%w: location must be %d characters or fewer", ErrInvalidCard, maxShortDetailLen)
	}
	return nil
}

// tallyShots checks each shot against the scoring rules and adds up the card.
// Create and Update share it so an edited card is held to the same rules as a
// new one. The caller has already checked that both slices hold every shot.
func tallyShots(scores []int16, xs []bool) (totalScore, xCount int16, err error) {
	for i, score := range scores {
		if score < 0 || score > 10 {
			return 0, 0, fmt.Errorf("%w: shot %d score %d out of range 0-10", ErrInvalidCard, i+1, score)
		}
		if xs[i] && score != 10 {
			return 0, 0, fmt.Errorf("%w: shot %d is marked X but scored %d; only a 10 can be an X", ErrInvalidCard, i+1, score)
		}
		totalScore += score
		if xs[i] {
			xCount++
		}
	}
	return totalScore, xCount, nil
}

// Create validates the input and persists a new score card.
func (s *ScoreCardService) Create(ctx context.Context, userID string, input *model.CreateScoreCardInput) (*model.ScoreCard, error) {
	if len(input.ShotScores) != 25 {
		return nil, fmt.Errorf("%w: shot_scores must have exactly 25 entries", ErrInvalidCard)
	}
	if len(input.ShotXs) != 25 {
		return nil, fmt.Errorf("%w: shot_xs must have exactly 25 entries", ErrInvalidCard)
	}
	if input.ShotAt == "" {
		return nil, fmt.Errorf("%w: shot_at is required", ErrInvalidCard)
	}
	if err := validateCardText(input.Notes, input.Location); err != nil {
		return nil, err
	}
	if err := validateCardVisibility(input.Visibility); err != nil {
		return nil, err
	}

	totalScore, xCount, err := tallyShots(input.ShotScores, input.ShotXs)
	if err != nil {
		return nil, err
	}

	if err := s.requireClubMember(ctx, input.ClubID, userID); err != nil {
		return nil, err
	}
	ev, err := s.resolveEventContext(ctx, userID, input.LeagueRoundID, input.EventParticipantID)
	if err != nil {
		return nil, err
	}
	if ev != nil {
		if ev.RequireImageUpload {
			// Direct create has no image yet; require_image_upload is enforced
			// at graduate-time so the user can upload after the initial create.
			// Block here only for the full-create path.
			return nil, fmt.Errorf("%w: event requires the card image to be uploaded; use the quick-capture flow", ErrInvalidCard)
		}
		applyEventDefaults(&input.Discipline, &input.ClubID, ev)
		// Reject duplicate submissions for the same participant.
		if existing, err := s.cards.GetExistingCardForParticipant(ctx, *input.EventParticipantID); err == nil && existing != nil && !existing.IsDraft {
			return nil, fmt.Errorf("%w: this participant already has a submitted card", ErrInvalidCard)
		}
	}

	// Enforce max_submissions_per_round when submitting to a league round
	var maxSubmissions int
	if input.LeagueRoundID != nil && *input.LeagueRoundID != "" && s.leagueRepo != nil {
		lid, err := s.requireRoundMember(ctx, *input.LeagueRoundID, userID)
		if err != nil {
			return nil, err
		}
		if err := s.requireRoundOpen(ctx, *input.LeagueRoundID); err != nil {
			return nil, err
		}

		cfg, err := s.leagueRepo.GetConfigByRoundID(ctx, *input.LeagueRoundID)
		if err != nil && !errors.Is(err, repository.ErrNotFound) {
			return nil, fmt.Errorf("check league config: %w", err)
		}
		maxSubmissions, err = s.checkMaxSubmissionsPerRound(ctx, userID, *input.LeagueRoundID, cfg, false)
		if err != nil {
			return nil, err
		}

		// Auto-populate club_id from the league if not explicitly provided
		if input.ClubID == nil || *input.ClubID == "" {
			if league, err := s.leagueRepo.GetByID(ctx, lid); err == nil && league != nil && league.ClubID != nil {
				input.ClubID = league.ClubID
			}
		}
	}

	card, err := s.cards.Create(ctx, userID, input, totalScore, xCount, maxSubmissions)
	if err != nil {
		if errors.Is(err, repository.ErrSubmissionLimitExceeded) {
			return nil, fmt.Errorf("%w: limit is %d per round", ErrMaxSubmissions, maxSubmissions)
		}
		return nil, err
	}
	card = s.applyLeagueAutoVerify(ctx, card)

	isPB, err := s.cards.IsPersonalBest(ctx, userID, card.ID, card.TotalScore)
	if err != nil {
		isPB = false
	}

	if s.activity != nil {
		targetID := card.ID
		targetType := "score_card"
		meta := model.ScorePostedMeta{TotalScore: card.TotalScore, XCount: card.XCount, IsPB: isPB}
		if card.CardImageURL != nil {
			meta.CardImageURL = *card.CardImageURL
		}
		if rn, pn, err := s.cards.GetGearLabels(ctx, card.ID); err == nil {
			meta.RifleName = rn
			meta.PelletName = pn
		}

		// Resolve league_id from round if this is a league submission
		var leagueID *string
		if card.LeagueRoundID != nil && *card.LeagueRoundID != "" && s.leagueRepo != nil {
			if lid, err := s.leagueRepo.GetLeagueIDByRoundID(ctx, *card.LeagueRoundID); err == nil {
				leagueID = &lid
			}
		}

		activityType := model.ActivityScorePosted
		if isPB {
			activityType = model.ActivityPersonalBest
		}
		s.safeGo("activity.Ingest(create)", func() {
			s.activity.Ingest(context.Background(), userID, activityType, &targetID, &targetType, meta, leagueID, card.ClubID, card.Visibility)
		})
	}

	if s.achievement != nil {
		s.safeGo("achievement.EvaluateForScoreCard(create)", func() {
			s.achievement.EvaluateForScoreCard(context.Background(), userID, card)
		})
		s.safeGo("achievement.EvaluateForPersonalBest(create)", func() {
			s.achievement.EvaluateForPersonalBest(context.Background(), userID, isPB)
		})
	}

	s.notifyValidationRequested(ctx, card, userID)

	return card, nil
}

// GetByID returns a score card owned by the given user.
func (s *ScoreCardService) GetByID(ctx context.Context, id, userID string) (*model.ScoreCard, error) {
	card, err := s.cards.GetByID(ctx, id, userID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, repository.ErrNotFound
		}
		return nil, err
	}
	return card, nil
}

// GetPublicByID returns a score card by ID without an ownership check.
func (s *ScoreCardService) GetPublicByID(ctx context.Context, id string) (*model.ScoreCard, error) {
	card, err := s.cards.GetPublicByID(ctx, id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, repository.ErrNotFound
		}
		return nil, err
	}
	return card, nil
}

// GetForViewer returns a score card when either the viewer owns it or the
// card is public and the owner's profile is not private. Anonymous callers
// pass viewerID="". Returns repository.ErrNotFound when the viewer isn't
// allowed to see the card.
func (s *ScoreCardService) GetForViewer(ctx context.Context, id, viewerID string) (*model.ScoreCard, error) {
	card, err := s.cards.GetPublicByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if viewerID != "" && viewerID == card.UserID {
		return card, nil
	}
	// Drafts are private to the owner; they never graduate into a shared view
	// until the user clears the flag via the refine flow.
	if card.IsDraft {
		return nil, repository.ErrNotFound
	}
	if card.Visibility != "public" {
		return nil, repository.ErrNotFound
	}
	if s.users != nil {
		owner, err := s.users.GetByID(ctx, card.UserID)
		if err != nil {
			return nil, err
		}
		if owner.ProfileVisibility == "private" {
			return nil, repository.ErrNotFound
		}
	}
	return card, nil
}

// GetForViewerWithAuthor returns a score card alongside a compact author
// block and the owner's earned achievements. Privacy rules mirror
// GetForViewer: anonymous viewers see only public cards owned by public
// profiles. The author / achievements fields degrade to nil on any lookup
// error so a transient profile fetch never hides an otherwise-visible card.
func (s *ScoreCardService) GetForViewerWithAuthor(ctx context.Context, id, viewerID string) (*model.ScoreCardWithAuthor, error) {
	card, err := s.GetForViewer(ctx, id, viewerID)
	if err != nil {
		return nil, err
	}
	out := &model.ScoreCardWithAuthor{ScoreCard: card}
	if !card.IsDraft {
		if stats, err := s.cards.GetPriorScoreStats(ctx, card.UserID, card.ID); err == nil && stats != nil && stats.Count > 0 {
			avg := stats.Mean
			out.RunningAvg = &avg
			if card.TotalScore > stats.PreviousMax {
				delta := card.TotalScore - stats.PreviousMax
				out.IsPB = true
				out.PBDelta = &delta
			}
		}
	}
	if s.users != nil {
		if owner, err := s.users.GetByID(ctx, card.UserID); err == nil && owner != nil {
			out.Author = &model.ScoreCardAuthor{
				ID:          owner.ID,
				DisplayName: owner.DisplayName,
				AvatarURL:   owner.AvatarURL,
				Location:    owner.Location,
				Bio:         owner.Bio,
				StarLevel:   owner.StarLevel,
			}
		}
	}
	if s.achievement != nil {
		if items, err := s.achievement.ListForUser(ctx, card.UserID, viewerID); err == nil {
			out.Achievements = make([]*model.ScoreCardAchievement, 0, len(items))
			for _, a := range items {
				out.Achievements = append(out.Achievements, &model.ScoreCardAchievement{
					ID:       a.ID,
					Name:     a.Name,
					Icon:     a.Icon,
					EarnedAt: a.EarnedAt,
				})
			}
		}
	}
	return out, nil
}

// ListByUser returns paginated summaries for the requesting user.
// scope filters results: "personal", "league", "club", "drafts", or "" (all non-draft).
// leagueID optionally filters to cards belonging to a specific league.
func (s *ScoreCardService) ListByUser(ctx context.Context, userID string, limit, offset int, scope string, leagueID string) ([]*model.ScoreCardSummary, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	if scope != "" && scope != "personal" && scope != "league" && scope != "club" && scope != "drafts" {
		scope = ""
	}
	return s.cards.ListByUser(ctx, userID, limit, offset, scope, leagueID)
}

// GetDraftCount returns how many quick-capture drafts the user has yet to refine.
func (s *ScoreCardService) GetDraftCount(ctx context.Context, userID string) (int, error) {
	return s.cards.GetDraftCount(ctx, userID)
}

// QuickCreate persists a quick-capture draft with minimal data. The normal
// league enforcement (max submissions, image required) is intentionally
// skipped — those rules apply when the user graduates the draft. Membership is
// not one of them: a draft only names groups its owner is in. Activity
// feed ingestion is also skipped; drafts are private-to-owner until refined.
func (s *ScoreCardService) QuickCreate(ctx context.Context, userID string, input *model.QuickCreateScoreCardInput) (*model.ScoreCard, error) {
	if err := validateCardText(input.Notes, input.Location); err != nil {
		return nil, err
	}
	if err := s.requireClubMember(ctx, input.ClubID, userID); err != nil {
		return nil, err
	}
	ev, err := s.resolveEventContext(ctx, userID, input.LeagueRoundID, input.EventParticipantID)
	if err != nil {
		return nil, err
	}
	if ev != nil {
		applyEventDefaults(&input.Discipline, &input.ClubID, ev)
		// Reject if a finalised card already exists for this participant. Drafts
		// are allowed alongside, so a participant can restart capture mid-shoot.
		if existing, err := s.cards.GetExistingCardForParticipant(ctx, *input.EventParticipantID); err == nil && existing != nil && !existing.IsDraft {
			return nil, fmt.Errorf("%w: this participant already has a submitted card", ErrInvalidCard)
		}
	}
	if input.LeagueRoundID != nil && *input.LeagueRoundID != "" && s.leagueRepo != nil {
		lid, err := s.requireRoundMember(ctx, *input.LeagueRoundID, userID)
		if err != nil {
			return nil, err
		}
		// Auto-populate club_id from the league so refinement lands in the same
		// club context later.
		if input.ClubID == nil || *input.ClubID == "" {
			if league, err := s.leagueRepo.GetByID(ctx, lid); err == nil && league.ClubID != nil {
				input.ClubID = league.ClubID
			}
		}
	}
	return s.cards.CreateDraft(ctx, userID, input)
}

// Graduate flips a draft's is_draft flag to false, re-evaluates verification
// based on league round linkage, and emits the activity + achievement events
// that were suppressed at draft creation. The caller must first PATCH the
// full shot grid via Update; Graduate assumes the card is already complete.
func (s *ScoreCardService) Graduate(ctx context.Context, id, userID string) (*model.ScoreCard, error) {
	card, err := s.cards.GetByID(ctx, id, userID)
	if err != nil {
		return nil, err
	}
	if !card.IsDraft {
		return card, nil
	}
	if len(card.ShotScores) != 25 || len(card.ShotXs) != 25 {
		return nil, fmt.Errorf("%w: refine the card with 25 shots before graduating", ErrInvalidCard)
	}

	// Enforce league rules at graduation (not at quick-capture).
	var maxSubmissions int
	if card.LeagueRoundID != nil && *card.LeagueRoundID != "" && s.leagueRepo != nil {
		if _, err := s.requireRoundMember(ctx, *card.LeagueRoundID, userID); err != nil {
			return nil, err
		}
		if err := s.requireRoundOpen(ctx, *card.LeagueRoundID); err != nil {
			return nil, err
		}
		cfg, cfgErr := s.leagueRepo.GetConfigByRoundID(ctx, *card.LeagueRoundID)
		if cfgErr != nil && !errors.Is(cfgErr, repository.ErrNotFound) {
			return nil, fmt.Errorf("check league config: %w", cfgErr)
		}
		// Exclude this card itself; only peer submissions count toward the cap.
		maxSubmissions, err = s.checkMaxSubmissionsPerRound(ctx, userID, *card.LeagueRoundID, cfg, true)
		if err != nil {
			return nil, err
		}
	}

	// Enforce event rules at graduation when the card is event-bound.
	var eventForCard *model.Event
	if card.EventParticipantID != nil && *card.EventParticipantID != "" && s.events != nil {
		ev, _, err := s.events.LookupParticipantWithEvent(ctx, *card.EventParticipantID)
		if err != nil {
			return nil, err
		}
		if ev.State != model.EventStateLive {
			return nil, fmt.Errorf("%w: event is not live", ErrInvalidCard)
		}
		if ev.RequireImageUpload && (card.CardImageURL == nil || *card.CardImageURL == "") {
			return nil, fmt.Errorf("%w: event requires a card image upload before graduation", ErrInvalidCard)
		}
		eventForCard = ev
	}

	updated, err := s.cards.Graduate(ctx, id, userID, card.LeagueRoundID, maxSubmissions)
	if err != nil {
		if errors.Is(err, repository.ErrSubmissionLimitExceeded) {
			return nil, fmt.Errorf("%w: limit is %d per round", ErrMaxSubmissions, maxSubmissions)
		}
		return nil, err
	}

	// For event-bound cards, override the default 'pending' verification to
	// 'verified' when the event does not require peer verification.
	if eventForCard != nil && !eventForCard.RequireScoreVerification {
		if err := s.cards.SetVerification(ctx, updated.ID, "verified"); err == nil {
			updated.Verification = "verified"
		}
	}
	// Same for league-bound cards whose league runs without verification.
	updated = s.applyLeagueAutoVerify(ctx, updated)

	isPB, pbErr := s.cards.IsPersonalBest(ctx, userID, updated.ID, updated.TotalScore)
	if pbErr != nil {
		isPB = false
	}

	if s.activity != nil {
		targetID := updated.ID
		targetType := "score_card"
		meta := model.ScorePostedMeta{TotalScore: updated.TotalScore, XCount: updated.XCount, IsPB: isPB}
		if updated.CardImageURL != nil {
			meta.CardImageURL = *updated.CardImageURL
		}
		if rn, pn, err := s.cards.GetGearLabels(ctx, updated.ID); err == nil {
			meta.RifleName = rn
			meta.PelletName = pn
		}
		var leagueID *string
		if updated.LeagueRoundID != nil && *updated.LeagueRoundID != "" && s.leagueRepo != nil {
			if lid, err := s.leagueRepo.GetLeagueIDByRoundID(ctx, *updated.LeagueRoundID); err == nil {
				leagueID = &lid
			}
		}
		if eventForCard != nil {
			meta.EventName = eventForCard.Name
			meta.EventSlug = eventForCard.Slug
		}
		activityType := model.ActivityScorePosted
		if isPB {
			activityType = model.ActivityPersonalBest
		}
		s.safeGo("activity.Ingest(update)", func() {
			s.activity.Ingest(context.Background(), userID, activityType, &targetID, &targetType, meta, leagueID, updated.ClubID, updated.Visibility)
		})
	}

	if s.achievement != nil {
		s.safeGo("achievement.EvaluateForScoreCard(update)", func() {
			s.achievement.EvaluateForScoreCard(context.Background(), userID, updated)
		})
		s.safeGo("achievement.EvaluateForPersonalBest(update)", func() {
			s.achievement.EvaluateForPersonalBest(context.Background(), userID, isPB)
		})
	}

	s.notifyValidationRequested(ctx, updated, userID)

	return updated, nil
}

// Update modifies a score card's shots and metadata, resets verification, and
// clears any existing peer confirmations.
func (s *ScoreCardService) Update(ctx context.Context, id, userID string, input *model.UpdateScoreCardInput) (*model.ScoreCard, error) {
	if len(input.ShotScores) != 25 {
		return nil, fmt.Errorf("%w: shot_scores must have exactly 25 entries", ErrInvalidCard)
	}
	if len(input.ShotXs) != 25 {
		return nil, fmt.Errorf("%w: shot_xs must have exactly 25 entries", ErrInvalidCard)
	}
	if input.ShotAt == "" {
		return nil, fmt.Errorf("%w: shot_at is required", ErrInvalidCard)
	}
	if err := validateCardText(input.Notes, input.Location); err != nil {
		return nil, err
	}
	if err := validateCardVisibility(input.Visibility); err != nil {
		return nil, err
	}

	totalScore, xCount, err := tallyShots(input.ShotScores, input.ShotXs)
	if err != nil {
		return nil, err
	}

	card, err := s.cards.GetByID(ctx, id, userID)
	if err != nil {
		return nil, err
	}
	if err := s.ensureNotLockedCard(ctx, card); err != nil {
		return nil, err
	}
	if err := s.resolveLeagueDetach(card, input); err != nil {
		return nil, err
	}
	if err := s.resolveClubChange(ctx, userID, card, input); err != nil {
		return nil, err
	}
	if err := resolveEventDetach(card, input); err != nil {
		return nil, err
	}
	// Editing a rejected league or event card is the shooter's recourse, but it must
	// leave a trace: the silent rejected → pending flip the update performs is
	// recorded as an owner reopen in the audit trail. A card on its way out of
	// the league or event is not reopened — it stops being its card entirely.
	inLeague := card.LeagueRoundID != nil && *card.LeagueRoundID != "" && input.LeagueRoundID == nil
	inEvent := card.EventParticipantID != nil && *card.EventParticipantID != "" && input.EventParticipantID == nil
	reopened := card.Verification == "rejected" && s.leagueRepo != nil && (inLeague || inEvent)

	updated, err := s.cards.Update(ctx, id, userID, input, totalScore, xCount)
	if err != nil {
		return nil, err
	}
	if reopened {
		if reopenErr := s.leagueRepo.RecordOwnerReopen(ctx, id, userID); reopenErr != nil {
			s.log.Warn().Err(reopenErr).Str("score_card_id", id).Msg("score_card: record owner reopen failed")
		}
	}
	return s.applyLeagueAutoVerify(ctx, updated), nil
}

// Rotate updates only the card_image_rotation field. Rotation is a cosmetic
// display setting, so this path deliberately skips ensureNotLocked and does
// not reset verification or clear peer confirmations.
func (s *ScoreCardService) Rotate(ctx context.Context, id, userID string, rotation int16) (*model.ScoreCard, error) {
	switch rotation {
	case 0, 90, 180, 270:
	default:
		return nil, fmt.Errorf("%w: rotation must be 0, 90, 180, or 270", ErrInvalidCard)
	}
	return s.cards.UpdateImageRotation(ctx, id, userID, rotation)
}

// Delete removes a score card, enforcing the league's lock-edits-after-verification
// policy when the card is a verified or rejected league submission.
func (s *ScoreCardService) Delete(ctx context.Context, id, userID string) error {
	card, err := s.cards.GetByID(ctx, id, userID)
	if err != nil {
		return err
	}
	if err := s.ensureNotLockedCard(ctx, card); err != nil {
		return err
	}
	return s.cards.Delete(ctx, id, userID)
}

// resolveLeagueDetach validates input.LeagueRoundID against the card's current
// round and normalises it for the repository. An empty string detaches the card
// so it is kept as a personal one — the escape hatch for a shooter whose round
// is full or closed, who would otherwise be stuck with an unsubmittable card.
// A non-empty value is only accepted when it names the round the card already
// sits in (the refine form echoes it back); attaching a card to a league is
// SubmitToLeague's job, which runs the membership and cap checks. Anything else
// is rejected rather than silently ignored. Omitting the field, or repeating
// the current round, clears it so the repository leaves the link alone.
func (s *ScoreCardService) resolveLeagueDetach(card *model.ScoreCard, input *model.UpdateScoreCardInput) error {
	if input.LeagueRoundID == nil {
		return nil
	}
	current := ""
	if card.LeagueRoundID != nil {
		current = *card.LeagueRoundID
	}
	if *input.LeagueRoundID == current {
		input.LeagueRoundID = nil
		return nil
	}
	if *input.LeagueRoundID != "" {
		return fmt.Errorf("%w: use submit-to-league to move a card to a different round", ErrInvalidCard)
	}
	return nil
}

// resolveEventDetach validates input.EventParticipantID against the card's
// current event link and normalises it for the repository. An empty string
// withdraws the card from its event, keeping it as a personal card — the
// escape hatch mirroring the league detach, so a card submitted to the wrong
// event can be pulled back and submitted elsewhere. A non-empty value is only
// accepted when it names the participant the card is already bound to;
// attaching is SubmitToEvent's job, which runs the event-state and duplicate
// checks. Omitting the field, or repeating the current link, clears it so the
// repository leaves the link alone.
func resolveEventDetach(card *model.ScoreCard, input *model.UpdateScoreCardInput) error {
	if input.EventParticipantID == nil {
		return nil
	}
	current := ""
	if card.EventParticipantID != nil {
		current = *card.EventParticipantID
	}
	if *input.EventParticipantID == current {
		input.EventParticipantID = nil
		return nil
	}
	if *input.EventParticipantID != "" {
		return fmt.Errorf("%w: use submit-to-event to move a card to an event", ErrInvalidCard)
	}
	return nil
}

// resolveClubChange validates input.ClubID against the card's current club and
// normalises it for the repository. An empty string takes the card out of its
// club; a club the user belongs to re-homes it; repeating the current club (or
// omitting the field) leaves the link alone. A club the user is not a member of
// is refused rather than silently accepted.
func (s *ScoreCardService) resolveClubChange(ctx context.Context, userID string, card *model.ScoreCard, input *model.UpdateScoreCardInput) error {
	if input.ClubID == nil {
		return nil
	}
	current := ""
	if card.ClubID != nil {
		current = *card.ClubID
	}
	if *input.ClubID == current {
		input.ClubID = nil
		return nil
	}
	return s.requireClubMember(ctx, input.ClubID, userID)
}

// requireRoundMember resolves the round's league and refuses users who are not
// in it. Every path that ties a card to a round goes through here.
func (s *ScoreCardService) requireRoundMember(ctx context.Context, roundID, userID string) (leagueID string, err error) {
	leagueID, err = s.leagueRepo.GetLeagueIDByRoundID(ctx, roundID)
	if err != nil {
		return "", fmt.Errorf("resolve league for round: %w", err)
	}
	isMember, err := s.leagueRepo.IsMember(ctx, leagueID, userID)
	if err != nil {
		return "", fmt.Errorf("check league membership: %w", err)
	}
	if !isMember {
		return "", ErrNotLeagueMember
	}
	return leagueID, nil
}

// requireRoundOpen refuses a finished card whose round is outside its window or
// in an archived season. Drafts skip it until they graduate.
func (s *ScoreCardService) requireRoundOpen(ctx context.Context, roundID string) error {
	open, err := s.leagueRepo.RoundAcceptsCards(ctx, roundID)
	if err != nil {
		return err
	}
	if !open {
		return ErrRoundClosed
	}
	return nil
}

// requireClubMember refuses a club the user is not in; no club is always fine.
func (s *ScoreCardService) requireClubMember(ctx context.Context, clubID *string, userID string) error {
	if clubID == nil || *clubID == "" || s.clubs == nil {
		return nil
	}
	isMember, err := s.clubs.IsMember(ctx, *clubID, userID)
	if err != nil {
		return fmt.Errorf("check club membership: %w", err)
	}
	if !isMember {
		return ErrNotClubMember
	}
	return nil
}

// checkMaxSubmissionsPerRound enforces cfg.MaxSubmissionsPerRound (when set)
// against the user's current submission count, returning the resolved limit
// (0 if unconfigured) for the repository to also enforce atomically.
// excludeSelf accounts for a card that already counts itself in the tally
// (graduation), unlike a brand-new create or submit.
func (s *ScoreCardService) checkMaxSubmissionsPerRound(ctx context.Context, userID, roundID string, cfg *model.LeagueConfig, excludeSelf bool) (int, error) {
	if cfg == nil || cfg.MaxSubmissionsPerRound <= 0 {
		return 0, nil
	}
	// Fast-fail on the common (non-racing) case; the repository enforces the
	// cap atomically as well, so a concurrent request racing this check still
	// can't slip past the limit.
	count, err := s.leagueRepo.CountUserSubmissionsForRound(ctx, userID, roundID)
	if err != nil {
		return 0, fmt.Errorf("count submissions: %w", err)
	}
	if excludeSelf {
		count--
	}
	if count >= int(cfg.MaxSubmissionsPerRound) {
		return 0, fmt.Errorf("%w: limit is %d per round", ErrMaxSubmissions, cfg.MaxSubmissionsPerRound)
	}
	return int(cfg.MaxSubmissionsPerRound), nil
}

// ensureNotLockedCard returns ErrEditsLocked when the card is verified or
// rejected and its league or event has lock_edits_after_verification enabled,
// and for any finished card of an event that is over: its results are final.
// Rejected cards are covered so a shooter cannot quietly delete (or rewrite)
// a card an admin has ruled on while the league locks decided cards. It
// silently allows the action for personal cards, pending cards, or when the
// league / event config is unavailable.
func (s *ScoreCardService) ensureNotLockedCard(ctx context.Context, card *model.ScoreCard) error {
	decided := card.Verification == "verified" || card.Verification == "rejected"
	if card.EventParticipantID != nil && *card.EventParticipantID != "" && s.events != nil {
		ev, _, err := s.events.LookupParticipantWithEvent(ctx, *card.EventParticipantID)
		if errors.Is(err, ErrEventNotFound) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("check event lock: %w", err)
		}
		if eventLocksCard(ev, card.IsDraft, decided) {
			return ErrEditsLocked
		}
		return nil
	}
	if !decided {
		return nil
	}
	if card.LeagueRoundID == nil || *card.LeagueRoundID == "" {
		return nil
	}
	if s.leagueRepo == nil {
		return nil
	}
	cfg, err := s.leagueRepo.GetConfigByRoundID(ctx, *card.LeagueRoundID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil
		}
		return fmt.Errorf("check lock policy: %w", err)
	}
	if cfg != nil && cfg.LockEditsAfterVerification {
		return ErrEditsLocked
	}
	return nil
}

func eventLocksCard(ev *model.Event, isDraft, decided bool) bool {
	over := ev.State == model.EventStateComplete || ev.State == model.EventStateArchived
	return (over && !isDraft) || (decided && ev.LockEditsAfterVerification)
}

// applyLeagueAutoVerify flips a pending league card straight to 'verified'
// when its league does not require score verification — the exact counterpart
// of the event override above. Without it, nothing could ever verify the card
// and it would sit outside the standings forever. Best-effort: on any lookup
// failure the card is returned unchanged.
func (s *ScoreCardService) applyLeagueAutoVerify(ctx context.Context, card *model.ScoreCard) *model.ScoreCard {
	if card == nil || card.IsDraft || card.Verification != "pending" {
		return card
	}
	if card.LeagueRoundID == nil || *card.LeagueRoundID == "" || s.leagueRepo == nil {
		return card
	}
	cfg, err := s.leagueRepo.GetConfigByRoundID(ctx, *card.LeagueRoundID)
	if err != nil || cfg == nil || cfg.RequireScoreVerification {
		return card
	}
	if err := s.cards.SetVerification(ctx, card.ID, "verified"); err == nil {
		card.Verification = "verified"
	}
	return card
}

// UpdateImageURL updates the card_image_url for a score card owned by the given user.
func (s *ScoreCardService) UpdateImageURL(ctx context.Context, id, userID, imageURL string) error {
	// Verify ownership first
	_, err := s.cards.GetByID(ctx, id, userID)
	if err != nil {
		return err
	}
	return s.cards.UpdateImageURL(ctx, id, userID, imageURL)
}

// SubmitToLeague links an already-graduated score card to a league round.
// Validates the same rules as Create when a league_round_id is provided:
// membership, round open/closed, max submissions, and image required.
// The card must not already be linked to a round.
func (s *ScoreCardService) SubmitToLeague(ctx context.Context, cardID, userID, roundID string) (*model.ScoreCard, error) {
	card, err := s.cards.GetByID(ctx, cardID, userID)
	if err != nil {
		return nil, err
	}
	// An event card belongs to its event; a league round is not somewhere it
	// can be moved to.
	if card.EventParticipantID != nil && *card.EventParticipantID != "" {
		return nil, fmt.Errorf("%w: an event card cannot be submitted to a league", ErrInvalidCard)
	}
	current := ""
	if card.LeagueRoundID != nil {
		current = *card.LeagueRoundID
	}
	if current == roundID {
		return card, nil
	}
	// Moving a card out of a round it has already been ruled on is an edit
	// like any other, so the league's lock policy applies.
	if current != "" {
		if err := s.ensureNotLockedCard(ctx, card); err != nil {
			return nil, err
		}
	}

	if s.leagueRepo != nil {
		if _, err := s.requireRoundMember(ctx, roundID, userID); err != nil {
			return nil, err
		}
		if !card.IsDraft {
			if err := s.requireRoundOpen(ctx, roundID); err != nil {
				return nil, err
			}
		}

		cfg, cfgErr := s.leagueRepo.GetConfigByRoundID(ctx, roundID)
		if cfgErr != nil && !errors.Is(cfgErr, repository.ErrNotFound) {
			return nil, fmt.Errorf("check league config: %w", cfgErr)
		}
		// A draft is checked at graduation, not here: the cap counts only
		// graduated cards, and refusing to park a draft in a full (or closed)
		// round is exactly the dead end the refine flow exists to avoid.
		if cfg != nil && !card.IsDraft {
			if _, err := s.checkMaxSubmissionsPerRound(ctx, userID, roundID, cfg, false); err != nil {
				return nil, err
			}
			if cfg.RequireImageUpload && (card.CardImageURL == nil || *card.CardImageURL == "") {
				return nil, fmt.Errorf("%w: this league requires an image upload", ErrInvalidCard)
			}
		}
	}

	submitted, err := s.cards.SubmitToLeague(ctx, cardID, userID, roundID)
	if err != nil {
		return nil, err
	}
	submitted = s.applyLeagueAutoVerify(ctx, submitted)
	s.notifyValidationRequested(ctx, submitted, userID)
	return submitted, nil
}

// validateEventSubmission holds SubmitToEvent's pure rules, split from the
// orchestration so they are testable without an event repository: only a
// personal card moves into an event, the event must be a live card-submission
// one, and a graduated card must carry an image when the event demands one.
// A draft is checked at graduation, exactly as on the league path.
func validateEventSubmission(card *model.ScoreCard, ev *model.Event) error {
	if card.LeagueRoundID != nil && *card.LeagueRoundID != "" {
		return fmt.Errorf("%w: a league card cannot be submitted to an event — remove it from its league first", ErrInvalidCard)
	}
	if card.EventParticipantID != nil && *card.EventParticipantID != "" {
		return fmt.Errorf("%w: this card is already submitted to another event — withdraw it first", ErrInvalidCard)
	}
	if ev.Format != model.EventFormatCardSubmission {
		return fmt.Errorf("%w: event does not accept card submissions", ErrInvalidCard)
	}
	if ev.State != model.EventStateLive {
		return fmt.Errorf("%w: event is not live", ErrInvalidCard)
	}
	if !card.IsDraft && ev.RequireImageUpload && (card.CardImageURL == nil || *card.CardImageURL == "") {
		return fmt.Errorf("%w: this event requires an image upload", ErrInvalidCard)
	}
	return nil
}

// SubmitToEvent links an existing score card to the caller's own entry in a
// live card-submission event — the "submit again or for the first time" path
// from the gallery, mirroring SubmitToLeague. The caller must already be
// entered in the event; a duplicate submission for the participant is refused
// (one finalised card per entry); verification restarts under the event's
// rules, auto-verifying when the event runs without peer verification.
func (s *ScoreCardService) SubmitToEvent(ctx context.Context, cardID, userID, eventSlug string) (*model.ScoreCard, error) {
	card, err := s.cards.GetByID(ctx, cardID, userID)
	if err != nil {
		return nil, err
	}
	if s.events == nil {
		return nil, fmt.Errorf("%w: event submissions are not enabled", ErrInvalidCard)
	}
	ev, err := s.events.LoadEventBySlug(ctx, eventSlug)
	if err != nil {
		return nil, err
	}
	p, err := s.events.LookupSelfParticipant(ctx, ev.ID, userID)
	if err != nil {
		return nil, err
	}
	// Submitting to the entry the card already sits in is a no-op, not an
	// error — the same convention as submit-to-league.
	if card.EventParticipantID != nil && *card.EventParticipantID == p.ID {
		return card, nil
	}
	if err := validateEventSubmission(card, ev); err != nil {
		return nil, err
	}
	if existing, exErr := s.cards.GetExistingCardForParticipant(ctx, p.ID); exErr == nil && existing != nil && !existing.IsDraft {
		return nil, fmt.Errorf("%w: you already have a submitted card in this event", ErrInvalidCard)
	}

	discipline := ev.Discipline
	submitted, err := s.cards.SubmitToEvent(ctx, cardID, userID, p.ID, discipline, ev.ClubID)
	if err != nil {
		if errors.Is(err, repository.ErrConflict) {
			return nil, fmt.Errorf("%w: you already have a submitted card in this event", ErrInvalidCard)
		}
		return nil, err
	}
	// The exact counterpart of applyLeagueAutoVerify: an event that runs
	// without peer verification must not leave the card pending forever.
	if !submitted.IsDraft && submitted.Verification == "pending" && !ev.RequireScoreVerification {
		if err := s.cards.SetVerification(ctx, submitted.ID, "verified"); err == nil {
			submitted.Verification = "verified"
		}
	}
	s.notifyValidationRequested(ctx, submitted, userID)
	return submitted, nil
}
