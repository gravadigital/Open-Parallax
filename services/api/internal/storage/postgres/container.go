package postgres

import "gorm.io/gorm"

// TransactionContainer wraps repositories in a database transaction
type TransactionContainer struct {
	eventRepo               EventRepository
	userRepo                UserRepository
	attachmentRepo          AttachmentRepository
	voteRepo                VoteRepository
	votingConfigurationRepo VotingConfigurationRepository
	votingResultsRepo       VotingResultsRepository
}

// NewTransactionContainer creates a new transaction container
func NewTransactionContainer(tx *gorm.DB) *TransactionContainer {
	return &TransactionContainer{
		eventRepo:               NewPostgresEventRepository(tx),
		userRepo:                NewPostgresUserRepository(tx),
		attachmentRepo:          NewPostgresAttachmentRepository(tx),
		voteRepo:                NewPostgresVoteRepository(tx),
		votingConfigurationRepo: NewPostgresVotingConfigurationRepository(tx),
		votingResultsRepo:       NewPostgresVotingResultsRepository(tx),
	}
}

// Events returns the event repository within transaction
func (tc *TransactionContainer) Events() EventRepository {
	return tc.eventRepo
}

// Users returns the user repository within transaction
func (tc *TransactionContainer) Users() UserRepository {
	return tc.userRepo
}

// Attachments returns the attachment repository within transaction
func (tc *TransactionContainer) Attachments() AttachmentRepository {
	return tc.attachmentRepo
}

// Votes returns the vote repository within transaction
func (tc *TransactionContainer) Votes() VoteRepository {
	return tc.voteRepo
}

// VotingConfigurations returns the voting configuration repository within transaction
func (tc *TransactionContainer) VotingConfigurations() VotingConfigurationRepository {
	return tc.votingConfigurationRepo
}

// VotingResults returns the voting results repository within transaction
func (tc *TransactionContainer) VotingResults() VotingResultsRepository {
	return tc.votingResultsRepo
}
