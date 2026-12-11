package handlers

import (
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/gravadigital/openparallax/api/internal/domain/attachment"
	"github.com/gravadigital/openparallax/api/internal/domain/event"
	"github.com/gravadigital/openparallax/api/internal/domain/notification"
	"github.com/gravadigital/openparallax/api/internal/domain/participant"
	"github.com/gravadigital/openparallax/api/internal/domain/vote"
	"github.com/gravadigital/openparallax/api/internal/storage/postgres"
	"gorm.io/gorm"
)

// Compile-time interface assertions: fail the build, not a test, if a mock
// drifts from the repository interfaces it stands in for.
var (
	_ postgres.EventRepository               = (*mockEventRepository)(nil)
	_ postgres.UserRepository                = (*mockUserRepository)(nil)
	_ postgres.AttachmentRepository          = (*mockAttachmentRepository)(nil)
	_ postgres.VoteRepository                = (*mockVoteRepository)(nil)
	_ postgres.VotingConfigurationRepository = (*mockVotingConfigurationRepository)(nil)
	_ postgres.VotingResultsRepository       = (*mockVotingResultsRepository)(nil)
	_ postgres.VoteDraftRepository           = (*mockVoteDraftRepository)(nil)
	_ postgres.NotificationRepository        = (*mockNotificationRepository)(nil)
)

// ---------------------------------------------------------------------------
// mockEventRepository
// ---------------------------------------------------------------------------

type mockEventRepository struct {
	events            map[string]*event.Event
	byParticipant     map[string][]*event.Event
	getByIDErr        error
	updateStageErr    error
	addParticipantErr error
	cancelErr         error
	pauseErr          error
	stageUpdates      int // calls to UpdateStageWithEstimatedDate
	updateErr         error
	updated           []*event.Event // events written by UpdateDetails
	participantCounts map[string]int // answers CountParticipantsByEventIDs
	countCalls        [][]string     // arguments of each CountParticipantsByEventIDs call
	countErr          error
	listCalls         int // calls to GetByAuthor or GetUserParticipatingEvents
	// added records the registrations saved by AddParticipantWithRole or RegisterParticipant, per event.
	added map[string][]string
	// registerErr is what RegisterParticipant answers instead of registering: the refusals it finds
	// under the event row's lock (GAR-12) or a failure.
	registerErr error
	// detailsErr is what UpdateDetails answers after the stage rule, instead of writing.
	detailsErr error
}

func newMockEventRepository() *mockEventRepository {
	return &mockEventRepository{
		events:        make(map[string]*event.Event),
		byParticipant: make(map[string][]*event.Event),
	}
}

func (m *mockEventRepository) addEvent(e *event.Event) {
	m.events[e.ID.String()] = e
}

func (m *mockEventRepository) Create(e *event.Event) error {
	m.events[e.ID.String()] = e
	return nil
}

func (m *mockEventRepository) GetByID(id string) (*event.Event, error) {
	if m.getByIDErr != nil {
		return nil, m.getByIDErr
	}
	e, ok := m.events[id]
	if !ok {
		return nil, fmt.Errorf("event not found: %s", id)
	}
	return e, nil
}

func (m *mockEventRepository) GetAll() ([]*event.Event, error) {
	var out []*event.Event
	for _, e := range m.events {
		out = append(out, e)
	}
	return out, nil
}

func (m *mockEventRepository) GetAllPaginated(params postgres.PaginationParams) (*postgres.PaginatedResult, error) {
	return &postgres.PaginatedResult{}, nil
}

func (m *mockEventRepository) GetByAuthor(authorID string) ([]*event.Event, error) {
	m.listCalls++
	var out []*event.Event
	for _, e := range m.events {
		if e.AuthorID.String() == authorID {
			out = append(out, e)
		}
	}
	return out, nil
}

func (m *mockEventRepository) GetByParticipant(participantID string) ([]*event.Event, error) {
	return m.byParticipant[participantID], nil
}

func (m *mockEventRepository) GetUserParticipatingEvents(userID string) ([]*event.Event, error) {
	m.listCalls++
	return m.byParticipant[userID], nil
}

func (m *mockEventRepository) CountParticipantsByEventIDs(eventIDs []string) (map[string]int, error) {
	m.countCalls = append(m.countCalls, eventIDs)
	if m.countErr != nil {
		return nil, m.countErr
	}
	out := make(map[string]int, len(eventIDs))
	for _, id := range eventIDs {
		if n, ok := m.participantCounts[id]; ok {
			out[id] = n
		}
	}
	return out, nil
}

// UpdateDetails applies changes to the stored event with the same stage rule as the repository.
func (m *mockEventRepository) UpdateDetails(eventID string, changes postgres.EventChanges) (*event.Event, error) {
	if m.updateErr != nil {
		return nil, m.updateErr
	}
	e, ok := m.events[eventID]
	if !ok {
		return nil, fmt.Errorf("event not found: %s", eventID)
	}
	if changes.EditsEventData() && e.Stage != event.StageCreation && e.Stage != event.StageParticipation {
		return nil, &postgres.EventDataNotEditableError{Stage: e.Stage}
	}
	if m.detailsErr != nil {
		return nil, m.detailsErr
	}
	if changes.Name != nil {
		e.Name = *changes.Name
	}
	if changes.Description != nil {
		e.Description = *changes.Description
	}
	if changes.Organizer != nil {
		e.Organizer = *changes.Organizer
	}
	if changes.MaxParticipants != nil {
		max := *changes.MaxParticipants
		e.MaxParticipants = &max
	}
	if changes.CoverColor != nil {
		e.CoverColor = *changes.CoverColor
	}
	m.updated = append(m.updated, e)
	return e, nil
}

func (m *mockEventRepository) Delete(id string) error {
	delete(m.events, id)
	return nil
}

func (m *mockEventRepository) UpdateStage(eventID string, stage event.Stage) error {
	if m.updateStageErr != nil {
		return m.updateStageErr
	}
	if e, ok := m.events[eventID]; ok {
		e.Stage = stage
	}
	return nil
}

func (m *mockEventRepository) UpdateStageWithEstimatedDate(eventID string, stage event.Stage, estimatedDate *time.Time) error {
	m.stageUpdates++
	m.applyStage(eventID, stage, estimatedDate)
	return nil
}

func (m *mockEventRepository) applyStage(eventID string, stage event.Stage, estimatedDate *time.Time) {
	if e, ok := m.events[eventID]; ok {
		e.Stage = stage
		switch stage {
		case event.StageParticipation:
			e.ParticipationEstimatedEndDate = estimatedDate
		case event.StageVoting:
			e.VotingEstimatedEndDate = estimatedDate
		}
	}
}

func (m *mockEventRepository) UpdateEstimatedEndDate(eventID string, stage event.Stage, newDate time.Time) error {
	return nil
}

func (m *mockEventRepository) AddParticipant(eventID, userID string) error {
	return m.addParticipantErr
}

func (m *mockEventRepository) AddParticipantWithRole(eventID, userID string, role event.EventParticipantRole) error {
	if m.addParticipantErr != nil {
		return m.addParticipantErr
	}
	if m.added == nil {
		m.added = map[string][]string{}
	}
	m.added[eventID] = append(m.added[eventID], userID)
	return nil
}

// RegisterParticipant records the registration, or answers registerErr.
func (m *mockEventRepository) RegisterParticipant(eventID, userID string) error {
	if m.registerErr != nil {
		return m.registerErr
	}
	if m.added == nil {
		m.added = map[string][]string{}
	}
	m.added[eventID] = append(m.added[eventID], userID)
	return nil
}

// addedParticipants lists the users AddParticipantWithRole registered in eventID, in order.
func (m *mockEventRepository) addedParticipants(eventID string) []string {
	return m.added[eventID]
}

func (m *mockEventRepository) GetParticipantRole(eventID, userID string) (*event.EventParticipantRole, error) {
	return nil, fmt.Errorf("not implemented")
}

func (m *mockEventRepository) IsEventCreator(eventID, userID string) (bool, error) {
	e, ok := m.events[eventID]
	if !ok {
		return false, fmt.Errorf("event not found")
	}
	return e.AuthorID.String() == userID, nil
}

func (m *mockEventRepository) IsEventParticipant(eventID, userID string) (bool, error) {
	for _, e := range m.byParticipant[userID] {
		if e.ID.String() == eventID {
			return true, nil
		}
	}
	return false, nil
}

func (m *mockEventRepository) CancelEvent(eventID string) error {
	if m.cancelErr != nil {
		return m.cancelErr
	}
	if e, ok := m.events[eventID]; ok {
		e.IsCancelled = true
	}
	return nil
}

func (m *mockEventRepository) PauseEvent(eventID string, paused bool) error {
	if m.pauseErr != nil {
		return m.pauseErr
	}
	if e, ok := m.events[eventID]; ok {
		e.IsPaused = paused
	}
	return nil
}

// ---------------------------------------------------------------------------
// mockUserRepository
// ---------------------------------------------------------------------------

type mockUserRepository struct {
	users              map[string]*participant.User
	byEmail            map[string]*participant.User
	eventParticipants  map[string][]*participant.UserWithEventRole
	resetTokenIndex    map[string]*participant.User
	resetTokenLookups  int // calls to GetByResetTokenHash
	getParticipantsErr error
	getByIDErr         error
	usernameExistsFn   func(username string) (bool, error)
	createErr          error
	// linkGoogleIdentityFn replaces LinkGoogleIdentity, to simulate a concurrent link.
	linkGoogleIdentityFn func(u *participant.User, googleID string) (bool, error)
	// getByEmailFn replaces GetByEmail (getByEmail is the default), to hold or fail the lookup.
	getByEmailFn func(email string) (*participant.User, error)
	// saveResetTokenErr fails every SavePasswordResetToken.
	saveResetTokenErr error
	// resetRequestedAt is the moment of the last recovery request that saved a link, per account;
	// using the link does not clear it (GAR-24).
	resetRequestedAt map[uuid.UUID]time.Time
	// beforeClearResetToken runs at the start of ClearPasswordResetToken, to simulate what another
	// request does between looking the link up and consuming it.
	beforeClearResetToken func()
}

func newMockUserRepository() *mockUserRepository {
	return &mockUserRepository{
		users:             make(map[string]*participant.User),
		byEmail:           make(map[string]*participant.User),
		eventParticipants: make(map[string][]*participant.UserWithEventRole),
		resetTokenIndex:   make(map[string]*participant.User),
		resetRequestedAt:  make(map[uuid.UUID]time.Time),
	}
}

func (m *mockUserRepository) addUser(u *participant.User) {
	m.users[u.ID.String()] = u
	m.byEmail[u.Email] = u
}

func (m *mockUserRepository) setEventParticipants(eventID string, users []*participant.UserWithEventRole) {
	m.eventParticipants[eventID] = users
}

// Create mimics GORM's BeforeCreate hook (participant.User.BeforeCreate),
// which assigns a UUID when one hasn't been set. The real handler relies on
// that hook rather than generating the ID itself. Like the real repository, it
// refuses an email that has an account first (ACC-E15), then a Google identity
// that has one (ACC-E29); createErr replaces it with an internal failure.
func (m *mockUserRepository) Create(u *participant.User) error {
	if m.createErr != nil {
		return m.createErr
	}
	if _, ok := m.byEmail[u.Email]; ok {
		return postgres.ErrEmailAlreadyExists
	}
	if u.GoogleID != nil {
		for _, other := range m.users {
			if other.GoogleID != nil && *other.GoogleID == *u.GoogleID {
				return postgres.ErrGoogleIdentityAlreadyExists
			}
		}
	}
	if u.ID == uuid.Nil {
		u.ID = uuid.New()
	}
	m.addUser(u)
	return nil
}

func (m *mockUserRepository) GetByID(id string) (*participant.User, error) {
	if m.getByIDErr != nil {
		return nil, m.getByIDErr
	}
	u, ok := m.users[id]
	if !ok {
		return nil, fmt.Errorf("user not found: %s", id)
	}
	return u, nil
}

// GetByEmail returns the exact error string "user not found" (no email
// suffix) to match PostgresUserRepository.GetByEmail's real behavior code
// like google_auth_service.go's resolveUser depends on via err.Error()
// string comparison rather than errors.Is - a mismatched mock message here
// would silently hide that fragility instead of exercising it.
// It is postgres.ErrUserNotFound, as the real repository returns.
func (m *mockUserRepository) GetByEmail(email string) (*participant.User, error) {
	if m.getByEmailFn != nil {
		return m.getByEmailFn(email)
	}
	return m.getByEmail(email)
}

func (m *mockUserRepository) getByEmail(email string) (*participant.User, error) {
	u, ok := m.byEmail[email]
	if !ok {
		return nil, postgres.ErrUserNotFound
	}
	return u, nil
}

func (m *mockUserRepository) GetByGoogleID(googleID string) (*participant.User, error) {
	for _, u := range m.users {
		if u.GoogleID != nil && *u.GoogleID == googleID {
			return u, nil
		}
	}
	return nil, fmt.Errorf("user not found")
}

func (m *mockUserRepository) GetAll() ([]*participant.User, error) {
	var out []*participant.User
	for _, u := range m.users {
		out = append(out, u)
	}
	return out, nil
}

func (m *mockUserRepository) GetAllPaginated(params postgres.PaginationParams) (*postgres.PaginatedResult, error) {
	return &postgres.PaginatedResult{}, nil
}

// LinkGoogleIdentity mirrors the real conditional write: it links and removes the password only
// when the account has no Google identity yet (GAR-18).
func (m *mockUserRepository) LinkGoogleIdentity(userID uuid.UUID, googleID string, now time.Time) (bool, error) {
	u, ok := m.users[userID.String()]
	if !ok {
		return false, errors.New("user not found")
	}
	if m.linkGoogleIdentityFn != nil {
		return m.linkGoogleIdentityFn(u, googleID)
	}
	if u.GoogleID != nil {
		return false, postgres.ErrGoogleIdentityAlreadyLinked
	}
	removed := u.PasswordHash != nil && *u.PasswordHash != ""
	u.GoogleID = &googleID
	u.PasswordHash = nil
	if u.EmailVerifiedAt == nil {
		u.EmailVerifiedAt = &now
	}
	u.SessionsValidFrom = &now
	return removed, nil
}

func (m *mockUserRepository) Delete(id string) error {
	delete(m.users, id)
	return nil
}

func (m *mockUserRepository) GetEventParticipants(eventID string) ([]*participant.UserWithEventRole, error) {
	if m.getParticipantsErr != nil {
		return nil, m.getParticipantsErr
	}
	return m.eventParticipants[eventID], nil
}

func (m *mockUserRepository) GetEventParticipantsPaginated(eventID string, params postgres.PaginationParams) (*postgres.PaginatedResult, error) {
	return &postgres.PaginatedResult{}, nil
}

func (m *mockUserRepository) UsernameExists(username string) (bool, error) {
	if m.usernameExistsFn != nil {
		return m.usernameExistsFn(username)
	}
	return false, nil
}

// GetByResetTokenHash mirrors the real repository: the index is keyed by the hash of the token,
// never by the token (GAR-22).
func (m *mockUserRepository) GetByResetTokenHash(tokenHash string) (*participant.User, error) {
	m.resetTokenLookups++
	u, ok := m.resetTokenIndex[tokenHash]
	if !ok {
		return nil, fmt.Errorf("no user with reset token hash: %s", tokenHash)
	}
	return u, nil
}

// SavePasswordResetToken mirrors the real repository: the link replaces the account's previous one
// unless the account already saved the link of a later request, used or not (GAR-24); the previous
// token stops finding the account.
func (m *mockUserRepository) SavePasswordResetToken(userID uuid.UUID, tokenHash string, requestedAt, expiresAt time.Time) (bool, error) {
	if m.saveResetTokenErr != nil {
		return false, m.saveResetTokenErr
	}
	u, ok := m.users[userID.String()]
	if !ok {
		return false, nil
	}
	if last, ok := m.resetRequestedAt[userID]; ok && !last.Before(requestedAt) {
		return false, nil
	}
	m.resetRequestedAt[userID] = requestedAt
	for hash, indexed := range m.resetTokenIndex {
		if indexed == u {
			delete(m.resetTokenIndex, hash)
		}
	}
	u.PasswordResetTokenHash = &tokenHash
	u.PasswordResetExpiresAt = &expiresAt
	m.resetTokenIndex[tokenHash] = u
	return true, nil
}

// ClearPasswordResetToken mirrors the real repository: despite the name, it
// also persists whatever PasswordHash is currently set on the user (that's
// how a password reset is actually saved - see
// PostgresUserRepository.ClearPasswordResetToken). It consumes the link only if
// the account still has the one with tokenHash (ACC-E7, GAR-24).
func (m *mockUserRepository) ClearPasswordResetToken(u *participant.User, tokenHash string, now time.Time) error {
	if m.beforeClearResetToken != nil {
		m.beforeClearResetToken()
	}
	if indexed, ok := m.resetTokenIndex[tokenHash]; !ok || indexed.ID != u.ID {
		return postgres.ErrResetTokenInvalid
	}
	// The link is consumed whatever the struct says now: the handler clears it before saving.
	for hash, indexed := range m.resetTokenIndex {
		if indexed == u {
			delete(m.resetTokenIndex, hash)
		}
	}
	if u.EmailVerifiedAt == nil {
		u.EmailVerifiedAt = &now
	}
	u.SessionsValidFrom = &now
	m.addUser(u)
	return nil
}

// CreateWithEmailVerification mirrors the real transaction: the account stays only if send
// succeeds (GAR-21).
func (m *mockUserRepository) CreateWithEmailVerification(u *participant.User, v *postgres.EmailVerification, send func() error) error {
	if _, ok := m.byEmail[u.Email]; ok {
		return postgres.ErrEmailAlreadyExists
	}
	if v != nil {
		if err := send(); err != nil {
			return fmt.Errorf("%w: %v", postgres.ErrEmailSend, err)
		}
		u.EmailVerificationTokenHash, u.EmailVerificationExpiresAt, u.EmailVerificationSentAt = &v.TokenHash, &v.ExpiresAt, &v.SentAt
	}
	return m.Create(u)
}

func (m *mockUserRepository) VerifyEmail(tokenHash string, now time.Time) (uuid.UUID, error) {
	for _, u := range m.users {
		if u.EmailVerificationTokenHash != nil && *u.EmailVerificationTokenHash == tokenHash {
			if !u.EmailVerificationExpiresAt.After(now) {
				return uuid.Nil, postgres.ErrVerificationTokenExpired
			}
			if u.EmailVerifiedAt == nil {
				u.EmailVerifiedAt = &now
			}
			u.EmailVerificationTokenHash, u.EmailVerificationExpiresAt = nil, nil
			return u.ID, nil
		}
	}
	return uuid.Nil, postgres.ErrVerificationTokenInvalid
}

func (m *mockUserRepository) RenewEmailVerification(userID uuid.UUID, v postgres.EmailVerification, interval time.Duration, send func() error) error {
	u, ok := m.users[userID.String()]
	if !ok {
		return postgres.ErrUserNotFound
	}
	if u.IsEmailVerified() {
		return postgres.ErrEmailAlreadyVerified
	}
	if u.EmailVerificationSentAt != nil {
		if next := u.EmailVerificationSentAt.Add(interval); v.SentAt.Before(next) {
			return &postgres.VerificationTooSoonError{RetryAfter: next.Sub(v.SentAt)}
		}
	}
	if err := send(); err != nil {
		return fmt.Errorf("%w: %v", postgres.ErrEmailSend, err)
	}
	u.EmailVerificationTokenHash, u.EmailVerificationExpiresAt, u.EmailVerificationSentAt = &v.TokenHash, &v.ExpiresAt, &v.SentAt
	return nil
}

func (m *mockUserRepository) SessionsValidFrom(userID uuid.UUID) (*time.Time, bool, error) {
	u, ok := m.users[userID.String()]
	if !ok {
		return nil, false, nil
	}
	return u.SessionsValidFrom, true, nil
}

// ---------------------------------------------------------------------------
// mockAttachmentRepository
// ---------------------------------------------------------------------------

type mockAttachmentRepository struct {
	batchCalls    []batchCall // calls to GetByParticipantAndEventIDs
	batchErr      error
	batchErrAfter int // batchErr applies only after this many successful batch lookups
	attachments   map[string]*attachment.Attachment
	byEvent       map[string][]*attachment.Attachment
	getByEventErr error
	getByIDErr    error
	createErr     error
	// lookupSeesNothing hides saved proposals from GetByParticipantAndEventIDs, as when two uploads
	// race past the Go check; Create still enforces one per participant and event, like the database.
	lookupSeesNothing bool
}

func newMockAttachmentRepository() *mockAttachmentRepository {
	return &mockAttachmentRepository{
		attachments: make(map[string]*attachment.Attachment),
		byEvent:     make(map[string][]*attachment.Attachment),
	}
}

func (m *mockAttachmentRepository) addAttachment(a *attachment.Attachment) {
	m.attachments[a.ID.String()] = a
	m.byEvent[a.EventID.String()] = append(m.byEvent[a.EventID.String()], a)
}

func (m *mockAttachmentRepository) Create(a *attachment.Attachment) error {
	if m.createErr != nil {
		return m.createErr
	}
	for _, other := range m.attachments {
		if other.EventID == a.EventID && other.ParticipantID == a.ParticipantID {
			m.lookupSeesNothing = false // the race is over: the other upload is committed
			return fmt.Errorf("create attachment: %w", postgres.ErrDuplicateAttachment)
		}
	}
	m.addAttachment(a)
	return nil
}

func (m *mockAttachmentRepository) GetByID(id string) (*attachment.Attachment, error) {
	if m.getByIDErr != nil {
		return nil, m.getByIDErr
	}
	a, ok := m.attachments[id]
	if !ok {
		return nil, fmt.Errorf("attachment not found: %s", id)
	}
	return a, nil
}

func (m *mockAttachmentRepository) GetByEventID(eventID string) ([]*attachment.Attachment, error) {
	if m.getByEventErr != nil {
		return nil, m.getByEventErr
	}
	return m.byEvent[eventID], nil
}

func (m *mockAttachmentRepository) GetByEventIDPaginated(eventID string, params postgres.PaginationParams) (*postgres.PaginatedResult, error) {
	return &postgres.PaginatedResult{}, nil
}

// batchCall records the arguments of a batch lookup.
type batchCall struct {
	participantID string
	eventIDs      []string
}

func (m *mockAttachmentRepository) GetByParticipantAndEventIDs(participantID string, eventIDs []string) ([]*attachment.Attachment, error) {
	m.batchCalls = append(m.batchCalls, batchCall{participantID, eventIDs})
	if m.batchErr != nil && len(m.batchCalls) > m.batchErrAfter {
		return nil, m.batchErr
	}
	if m.lookupSeesNothing {
		return nil, nil
	}
	wanted := make(map[string]bool, len(eventIDs))
	for _, id := range eventIDs {
		wanted[id] = true
	}
	var out []*attachment.Attachment
	for _, a := range m.attachments {
		if a.ParticipantID.String() == participantID && wanted[a.EventID.String()] {
			out = append(out, a)
		}
	}
	return out, nil
}

func (m *mockAttachmentRepository) Update(a *attachment.Attachment) error {
	m.addAttachment(a)
	return nil
}

func (m *mockAttachmentRepository) UpdatePartial(id string, updates map[string]interface{}) error {
	return nil
}

func (m *mockAttachmentRepository) Delete(id string) error {
	delete(m.attachments, id)
	return nil
}

func (m *mockAttachmentRepository) UpdateVoteCount(id string, count int) error {
	if a, ok := m.attachments[id]; ok {
		a.VoteCount = count
	}
	return nil
}

// ---------------------------------------------------------------------------
// mockVoteRepository
// ---------------------------------------------------------------------------

type mockVoteRepository struct {
	votes                  []*vote.Vote
	assignments            map[string]*vote.Assignment // keyed by ID string
	getByEventIDErr        error
	getAssignmentsErr      error
	createAssignmentErr    error
	updateAssignmentErr    error
	getAssignmentByPartErr error
	replaceVotesErr        error
	replaceCalls           []replaceVotesCall
	batchCalls             []batchCall // calls to GetAssignmentsByParticipantAndEventIDs
	batchErr               error
}

type replaceVotesCall struct {
	assignmentID string
	votes        []*vote.Vote
}

func newMockVoteRepository() *mockVoteRepository {
	return &mockVoteRepository{
		assignments: make(map[string]*vote.Assignment),
	}
}

func (m *mockVoteRepository) Create(v *vote.Vote) error {
	m.votes = append(m.votes, v)
	return nil
}

func (m *mockVoteRepository) GetByID(id string) (*vote.Vote, error) {
	for _, v := range m.votes {
		if v.ID.String() == id {
			return v, nil
		}
	}
	return nil, fmt.Errorf("vote not found")
}

func (m *mockVoteRepository) GetByEventID(eventID string) ([]*vote.Vote, error) {
	if m.getByEventIDErr != nil {
		return nil, m.getByEventIDErr
	}
	var out []*vote.Vote
	for _, v := range m.votes {
		if v.EventID.String() == eventID {
			out = append(out, v)
		}
	}
	return out, nil
}

func (m *mockVoteRepository) GetByEventIDPaginated(eventID string, params postgres.PaginationParams) (*postgres.PaginatedResult, error) {
	return &postgres.PaginatedResult{}, nil
}

func (m *mockVoteRepository) GetByVoterID(voterID string) ([]*vote.Vote, error) {
	var out []*vote.Vote
	for _, v := range m.votes {
		if v.VoterID.String() == voterID {
			out = append(out, v)
		}
	}
	return out, nil
}

func (m *mockVoteRepository) GetByVoterIDPaginated(voterID string, params postgres.PaginationParams) (*postgres.PaginatedResult, error) {
	return &postgres.PaginatedResult{}, nil
}

func (m *mockVoteRepository) GetByAttachmentID(attachmentID string) ([]*vote.Vote, error) {
	var out []*vote.Vote
	for _, v := range m.votes {
		if v.AttachmentID.String() == attachmentID {
			out = append(out, v)
		}
	}
	return out, nil
}

func (m *mockVoteRepository) Update(v *vote.Vote) error {
	for i, existing := range m.votes {
		if existing.ID == v.ID {
			m.votes[i] = v
			return nil
		}
	}
	return fmt.Errorf("vote not found")
}

func (m *mockVoteRepository) Delete(id string) error {
	for i, v := range m.votes {
		if v.ID.String() == id {
			m.votes = append(m.votes[:i], m.votes[i+1:]...)
			return nil
		}
	}
	return nil
}

func (m *mockVoteRepository) HasVoted(eventID, voterID string) (bool, error) {
	for _, v := range m.votes {
		if v.EventID.String() == eventID && v.VoterID.String() == voterID {
			return true, nil
		}
	}
	return false, nil
}

func (m *mockVoteRepository) CreateAssignment(a *vote.Assignment) error {
	if m.createAssignmentErr != nil {
		return m.createAssignmentErr
	}
	m.assignments[a.ID.String()] = a
	return nil
}

func (m *mockVoteRepository) GetAssignmentsByEventID(eventID string) ([]*vote.Assignment, error) {
	if m.getAssignmentsErr != nil {
		return nil, m.getAssignmentsErr
	}
	var out []*vote.Assignment
	for _, a := range m.assignments {
		if a.EventID.String() == eventID {
			out = append(out, a)
		}
	}
	return out, nil
}

func (m *mockVoteRepository) GetAssignmentsByEventIDPaginated(eventID string, params postgres.PaginationParams) (*postgres.PaginatedResult, error) {
	return &postgres.PaginatedResult{}, nil
}

func (m *mockVoteRepository) GetAssignmentByParticipant(eventID, participantID string) (*vote.Assignment, error) {
	if m.getAssignmentByPartErr != nil {
		return nil, m.getAssignmentByPartErr
	}
	for _, a := range m.assignments {
		if a.EventID.String() == eventID && a.ParticipantID.String() == participantID {
			return a, nil
		}
	}
	return nil, postgres.ErrAssignmentNotFound
}

func (m *mockVoteRepository) GetAssignmentsByParticipantAndEventIDs(participantID string, eventIDs []string) ([]*vote.Assignment, error) {
	m.batchCalls = append(m.batchCalls, batchCall{participantID, eventIDs})
	if m.batchErr != nil {
		return nil, m.batchErr
	}
	wanted := make(map[string]bool, len(eventIDs))
	for _, id := range eventIDs {
		wanted[id] = true
	}
	var out []*vote.Assignment
	for _, a := range m.assignments {
		if a.ParticipantID.String() == participantID && wanted[a.EventID.String()] {
			out = append(out, a)
		}
	}
	return out, nil
}

// ReplaceAssignmentVotes mimics the repository plus the update_assignment_completion trigger.
func (m *mockVoteRepository) ReplaceAssignmentVotes(assignmentID string, votes []*vote.Vote) (bool, error) {
	if m.replaceVotesErr != nil {
		return false, m.replaceVotesErr
	}
	m.replaceCalls = append(m.replaceCalls, replaceVotesCall{assignmentID: assignmentID, votes: votes})

	kept := m.votes[:0:0]
	replaced := false
	for _, v := range m.votes {
		if v.AssignmentID.String() == assignmentID {
			replaced = true
			continue
		}
		kept = append(kept, v)
	}
	m.votes = append(kept, votes...)

	if a, ok := m.assignments[assignmentID]; ok {
		n := 0
		for _, v := range m.votes {
			if v.AssignmentID.String() == assignmentID {
				n++
			}
		}
		if n >= len(a.AttachmentIDs) {
			if !a.IsCompleted {
				now := time.Now()
				a.IsCompleted = true
				a.CompletedAt = &now
			}
		} else {
			a.IsCompleted = false
			a.CompletedAt = nil
		}
	}
	return replaced, nil
}

func (m *mockVoteRepository) UpdateAssignment(a *vote.Assignment) error {
	if m.updateAssignmentErr != nil {
		return m.updateAssignmentErr
	}
	m.assignments[a.ID.String()] = a
	return nil
}

func (m *mockVoteRepository) DeleteAssignment(id string) error {
	delete(m.assignments, id)
	return nil
}

// ---------------------------------------------------------------------------
// mockVotingConfigurationRepository
// ---------------------------------------------------------------------------

type mockVotingConfigurationRepository struct {
	byEvent   map[string]*vote.VotingConfiguration
	getErr    error
	createErr error
	updateErr error
	deleteErr error
}

func newMockVotingConfigurationRepository() *mockVotingConfigurationRepository {
	return &mockVotingConfigurationRepository{byEvent: make(map[string]*vote.VotingConfiguration)}
}

func (m *mockVotingConfigurationRepository) Create(config *vote.VotingConfiguration) error {
	if m.createErr != nil {
		return m.createErr
	}
	m.byEvent[config.EventID.String()] = config
	return nil
}

func (m *mockVotingConfigurationRepository) GetByID(id string) (*vote.VotingConfiguration, error) {
	for _, c := range m.byEvent {
		if c.ID.String() == id {
			return c, nil
		}
	}
	return nil, fmt.Errorf("config not found")
}

func (m *mockVotingConfigurationRepository) GetByEventID(eventID string) (*vote.VotingConfiguration, error) {
	if m.getErr != nil {
		return nil, m.getErr
	}
	c, ok := m.byEvent[eventID]
	if !ok {
		return nil, fmt.Errorf("config for event %s: %w", eventID, postgres.ErrVotingConfigurationNotFound)
	}
	return c, nil
}

func (m *mockVotingConfigurationRepository) Update(config *vote.VotingConfiguration) error {
	if m.updateErr != nil {
		return m.updateErr
	}
	m.byEvent[config.EventID.String()] = config
	return nil
}

func (m *mockVotingConfigurationRepository) Delete(eventID string) error {
	if m.deleteErr != nil {
		return m.deleteErr
	}
	delete(m.byEvent, eventID)
	return nil
}

func (m *mockVotingConfigurationRepository) ValidateConfiguration(config *vote.VotingConfiguration) error {
	return config.Validate()
}

// ---------------------------------------------------------------------------
// mockVotingResultsRepository
// ---------------------------------------------------------------------------

type mockVotingResultsRepository struct {
	byEvent    map[string]*vote.VotingResults
	getErr     error
	createErr  error
	updateErr  error
	batchCalls [][]string // arguments of each GetByEventIDs call
	batchErr   error
}

func newMockVotingResultsRepository() *mockVotingResultsRepository {
	return &mockVotingResultsRepository{byEvent: make(map[string]*vote.VotingResults)}
}

func (m *mockVotingResultsRepository) Create(results *vote.VotingResults) error {
	if m.createErr != nil {
		return m.createErr
	}
	m.byEvent[results.EventID.String()] = results
	return nil
}

func (m *mockVotingResultsRepository) GetByID(id string) (*vote.VotingResults, error) {
	for _, r := range m.byEvent {
		if r.ID.String() == id {
			return r, nil
		}
	}
	return nil, fmt.Errorf("results not found")
}

func (m *mockVotingResultsRepository) GetByEventID(eventID string) (*vote.VotingResults, error) {
	if m.getErr != nil {
		return nil, m.getErr
	}
	r, ok := m.byEvent[eventID]
	if !ok {
		return nil, fmt.Errorf("results not found for event: %s", eventID)
	}
	return r, nil
}

func (m *mockVotingResultsRepository) GetByEventIDs(eventIDs []string) ([]*vote.VotingResults, error) {
	m.batchCalls = append(m.batchCalls, eventIDs)
	if m.batchErr != nil {
		return nil, m.batchErr
	}
	var out []*vote.VotingResults
	for _, id := range eventIDs {
		if r, ok := m.byEvent[id]; ok {
			out = append(out, r)
		}
	}
	return out, nil
}

func (m *mockVotingResultsRepository) Update(results *vote.VotingResults) error {
	if m.updateErr != nil {
		return m.updateErr
	}
	m.byEvent[results.EventID.String()] = results
	return nil
}

func (m *mockVotingResultsRepository) Delete(eventID string) error {
	delete(m.byEvent, eventID)
	return nil
}

func (m *mockVotingResultsRepository) GetRankingByEvent(eventID string) ([]vote.AttachmentResult, error) {
	r, ok := m.byEvent[eventID]
	if !ok {
		return nil, fmt.Errorf("not found")
	}
	return r.GlobalRanking, nil
}

// ---------------------------------------------------------------------------
// mockVoteDraftRepository
// ---------------------------------------------------------------------------

type mockVoteDraftRepository struct {
	// keyed by assignmentID.String()+"|"+participantID.String()
	drafts    map[string]*vote.VoteDraft
	upsertErr error
	// getErr, when set, is returned by GetByAssignmentAndParticipant instead
	// of the usual gorm.ErrRecordNotFound - lets tests exercise the generic
	// 500 path distinctly from the "no draft yet" 404 path.
	getErr error
}

func newMockVoteDraftRepository() *mockVoteDraftRepository {
	return &mockVoteDraftRepository{drafts: make(map[string]*vote.VoteDraft)}
}

func draftKey(assignmentID, participantID uuid.UUID) string {
	return assignmentID.String() + "|" + participantID.String()
}

func (m *mockVoteDraftRepository) Upsert(draft *vote.VoteDraft) error {
	if m.upsertErr != nil {
		return m.upsertErr
	}
	if draft.ID == uuid.Nil {
		draft.ID = uuid.New()
	}
	draft.UpdatedAt = time.Now()
	m.drafts[draftKey(draft.AssignmentID, draft.ParticipantID)] = draft
	return nil
}

func (m *mockVoteDraftRepository) GetByAssignmentAndParticipant(assignmentID, participantID uuid.UUID) (*vote.VoteDraft, error) {
	if m.getErr != nil {
		return nil, m.getErr
	}
	d, ok := m.drafts[draftKey(assignmentID, participantID)]
	if !ok {
		return nil, gorm.ErrRecordNotFound
	}
	return d, nil
}

// ---------------------------------------------------------------------------
// mockNotificationRepository
// ---------------------------------------------------------------------------

type mockNotificationRepository struct {
	// created holds every notification received by CreateBatch.
	created []*notification.Notification
	// registeredUpserts holds (recipientID, eventID) of UpsertParticipantRegistered calls.
	registeredUpserts [][2]string
	batchCalls        int

	items       []*notification.Item
	unreadCount int64
	markResult  *notification.Notification
	markAll     int64

	// arguments received
	listRecipient string
	listBefore    *time.Time
	listLimit     int
	listCalls     int
	countRecipent string
	markID        string
	markRecipient string
	markCalls     int
	markAllCalls  int

	// calls records the order of repository calls.
	calls []string

	createErr, upsertErr, listErr, countErr, markErr, markAllErr, deleteErr error
}

func newMockNotificationRepository() *mockNotificationRepository {
	return &mockNotificationRepository{}
}

func (m *mockNotificationRepository) CreateBatch(n []*notification.Notification) error {
	m.batchCalls++
	if m.createErr != nil {
		return m.createErr
	}
	m.created = append(m.created, n...)
	return nil
}

func (m *mockNotificationRepository) UpsertParticipantRegistered(recipientID, eventID string) error {
	if m.upsertErr != nil {
		return m.upsertErr
	}
	m.registeredUpserts = append(m.registeredUpserts, [2]string{recipientID, eventID})
	return nil
}

func (m *mockNotificationRepository) ListByRecipient(recipientID string, before *time.Time, limit int) ([]*notification.Item, error) {
	m.calls = append(m.calls, "list")
	m.listCalls++
	m.listRecipient, m.listBefore, m.listLimit = recipientID, before, limit
	if m.listErr != nil {
		return nil, m.listErr
	}
	return m.items, nil
}

func (m *mockNotificationRepository) CountUnread(recipientID string) (int64, error) {
	m.countRecipent = recipientID
	if m.countErr != nil {
		return 0, m.countErr
	}
	return m.unreadCount, nil
}

func (m *mockNotificationRepository) MarkRead(id, recipientID string) (*notification.Notification, error) {
	m.markCalls++
	m.markID, m.markRecipient = id, recipientID
	if m.markErr != nil {
		return nil, m.markErr
	}
	return m.markResult, nil
}

func (m *mockNotificationRepository) MarkAllRead(recipientID string) (int64, error) {
	m.markAllCalls++
	m.markRecipient = recipientID
	if m.markAllErr != nil {
		return 0, m.markAllErr
	}
	return m.markAll, nil
}

func (m *mockNotificationRepository) DeleteExpired(recipientID string) (int64, error) {
	m.calls = append(m.calls, "delete")
	if m.deleteErr != nil {
		return 0, m.deleteErr
	}
	return 0, nil
}

// byRecipient returns the data of the created notifications of a type, keyed by recipient.
func (m *mockNotificationRepository) byRecipient(t notification.Type) map[uuid.UUID]notification.Data {
	out := map[uuid.UUID]notification.Data{}
	for _, n := range m.created {
		if n.Type == t {
			out[n.RecipientID] = n.Data
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// VotingSetupRepository
// ---------------------------------------------------------------------------

// mockVotingSetupRepository records the arguments of OpenVoting. When eventRepo
// is set it also moves the event to voting, as the real transaction would.
type mockVotingSetupRepository struct {
	eventRepo      *mockEventRepository
	OpenVotingFunc func(eventID string, estimatedDate *time.Time, config *vote.VotingConfiguration, assignments []*vote.Assignment) error
	// repos are the repositories PublishResults hands to the calculation.
	repos              postgres.ResultsRepositories
	PublishResultsFunc func(eventID string, calculate postgres.ResultsCalculator) (*vote.VotingResults, error)
	publishCalls       int

	calls         int
	eventID       string
	estimatedDate *time.Time
	config        *vote.VotingConfiguration
	assignments   []*vote.Assignment
}

func (m *mockVotingSetupRepository) OpenVoting(eventID string, estimatedDate *time.Time, config *vote.VotingConfiguration, assignments []*vote.Assignment) error {
	m.calls++
	m.eventID, m.estimatedDate, m.config, m.assignments = eventID, estimatedDate, config, assignments
	if m.OpenVotingFunc != nil {
		return m.OpenVotingFunc(eventID, estimatedDate, config, assignments)
	}
	if m.eventRepo != nil {
		m.eventRepo.applyStage(eventID, event.StageVoting, estimatedDate)
	}
	// GORM fills the timestamps on the same pointer the handler then serializes.
	now := time.Now()
	if config.CreatedAt.IsZero() {
		config.CreatedAt = now
	}
	config.UpdatedAt = now
	return nil
}

// PublishResults emulates the publication transaction over the mock repositories: the event must
// be in voting, it moves to results, calculate runs on repos and, when it fails, the event goes back
// to voting. PublishResultsFunc replaces all of it.
func (m *mockVotingSetupRepository) PublishResults(eventID string, calculate postgres.ResultsCalculator) (*vote.VotingResults, error) {
	m.publishCalls++
	if m.PublishResultsFunc != nil {
		return m.PublishResultsFunc(eventID, calculate)
	}
	e, ok := m.eventRepo.events[eventID]
	if !ok {
		return nil, gorm.ErrRecordNotFound
	}
	if e.Stage != event.StageVoting {
		return nil, postgres.ErrNotInVoting
	}
	e.Stage = event.StageResult
	results, err := calculate(m.repos, eventID)
	if err != nil {
		e.Stage = event.StageVoting
		return nil, err
	}
	return results, nil
}

func (m *mockVotingSetupRepository) RepairResultsStage(postgres.ResultsCalculator) ([]postgres.RepairedEvent, error) {
	return nil, nil
}
