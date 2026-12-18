package main

import (
	"errors"
	"strings"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/gravadigital/openparallax/api/internal/config"
	"github.com/gravadigital/openparallax/api/internal/domain/notification"
	"github.com/gravadigital/openparallax/api/internal/email"
	"github.com/gravadigital/openparallax/api/internal/handlers"
	"github.com/gravadigital/openparallax/api/internal/logger"
	"github.com/gravadigital/openparallax/api/internal/middleware/auth"
	"github.com/gravadigital/openparallax/api/internal/middleware/events"
	"github.com/gravadigital/openparallax/api/internal/middleware/ratelimit"
	"github.com/gravadigital/openparallax/api/internal/storage"
	"github.com/gravadigital/openparallax/api/internal/storage/migrations"
	"github.com/gravadigital/openparallax/api/internal/storage/postgres"
	"gorm.io/gorm"
)

// La fija el linker al compilar (-ldflags "-X main.version=..."), así que en un build
// hecho a mano queda en "dev". El CI le pasa la versión del release o dev-<sha>.
var version = "dev"

func main() {
	cfg := config.Load()

	logLevel := "info"
	if cfg.Server.GinMode == "debug" {
		logLevel = "debug"
	}
	logger.Initialize(logLevel)
	log := logger.Get()

	log.Info("starting openparallax api", "version", version)

	if err := cfg.Validate(); err != nil {
		log.Fatal("Invalid configuration", "error", err)
	}
	if err := auth.SetSecret(cfg.Auth.JWTSecret); err != nil {
		log.Fatal("Failed to configure authentication", "error", err)
	}

	gin.SetMode(cfg.Server.GinMode)

	db, err := postgres.Connect(cfg)
	if err != nil {
		log.Fatal("Failed to connect to database", "error", err)
	}

	// File storage comes before the migrations: a migration that removes records deletes their
	// files (029, DEC-10).
	fileStorage, err := storage.NewFileStorage(cfg)
	if err != nil {
		log.Fatal("Failed to initialize file storage", "error", err)
	}
	log.Info("File storage initialized", "provider", cfg.Storage.Provider)

	if err := prepareDatabase(db, fileStorage); err != nil {
		log.Fatal("Failed to migrate database", "error", err)
	}

	router := gin.Default()
	// The rate limits identify the client by the address that connects, or by the X-Forwarded-For
	// of a configured proxy: never by a header the client chooses (ACC-E24).
	if err := router.SetTrustedProxies(splitList(cfg.Server.TrustedProxies)); err != nil {
		log.Fatal("Invalid TRUSTED_PROXIES", "error", err)
	}

	corsConfig := cors.DefaultConfig()
	if cfg.CORS.AllowOrigins == "*" {
		corsConfig.AllowAllOrigins = true
	} else {
		corsConfig.AllowOrigins = strings.Split(cfg.CORS.AllowOrigins, ",")
	}
	corsConfig.AllowMethods = strings.Split(cfg.CORS.AllowMethods, ",")
	corsConfig.AllowHeaders = strings.Split(cfg.CORS.AllowHeaders, ",")
	router.Use(cors.New(corsConfig))

	router.Use(events.CreateEvent())

	eventRepo := postgres.NewPostgresEventRepository(db)
	userRepo := postgres.NewPostgresUserRepository(db)
	// Every request with a session compares it with the account's last credential change (GAR-20).
	auth.SetSessionStore(userRepo)
	attachmentRepo := postgres.NewPostgresAttachmentRepository(db)
	voteRepo := postgres.NewPostgresVoteRepository(db)
	// Who reaches a private event by themselves: registered or invited by email (EVE-E22, #156).
	invitationRepo := postgres.NewPostgresInvitationRepository(db)
	auth.SetEventAccessStore(invitationRepo)

	emailService := email.NewEmailService(cfg)
	log.Info("Email service initialized", "enabled", cfg.Email.Enabled)

	configRepo := postgres.NewPostgresVotingConfigurationRepository(db)
	resultsRepo := postgres.NewPostgresVotingResultsRepository(db)
	notificationRepo := postgres.NewPostgresNotificationRepository(db)
	notifier := notification.NewService(notificationRepo)
	distributedVoteHandler := handlers.NewDistributedVoteHandler(voteRepo, eventRepo, attachmentRepo, userRepo, configRepo, resultsRepo, cfg, notifier)

	votingSetupRepo := postgres.NewPostgresVotingSetupRepository(db)
	eventHandler := handlers.NewEventHandler(eventRepo, userRepo, attachmentRepo, voteRepo, votingSetupRepo, emailService, distributedVoteHandler, cfg, notifier)
	eventHandler.SetInvitations(invitationRepo)
	attachmentHandler := handlers.NewAttachmentHandler(attachmentRepo, eventRepo, userRepo, voteRepo, fileStorage, cfg)
	userHandler := handlers.NewUserHandler(userRepo, eventRepo, attachmentRepo, voteRepo, resultsRepo, emailService, cfg)
	googleAuthHandler := handlers.NewGoogleAuthHandler(userRepo, cfg)

	notificationHandler := handlers.NewNotificationHandler(notificationRepo)

	// One count for verifying the email and asking for another link (ACC-E24).
	verificationLimiter := ratelimit.New(cfg.EmailVerification.RateLimitPerMinute, time.Minute, time.Now)
	// One count per client for each access operation (ACC-E25, ACC-E26, ACC-E27).
	loginLimiter := ratelimit.New(cfg.AccessLimits.LoginPerMinute, time.Minute, time.Now)
	registrationLimiter := ratelimit.New(cfg.AccessLimits.RegistrationPerMinute, time.Minute, time.Now)
	recoveryLimiter := ratelimit.New(cfg.AccessLimits.PasswordRecoveryPerMinute, time.Minute, time.Now)

	voteDraftRepo := postgres.NewPostgresVoteDraftRepository(db)
	voteDraftHandler := handlers.NewVoteDraftHandler(voteDraftRepo, voteRepo)

	router.GET("/health", healthHandler(version, func() error {
		sqlDB, err := db.DB()
		if err != nil {
			return errors.New("database connection failed")
		}
		if err := sqlDB.Ping(); err != nil {
			return errors.New("database ping failed")
		}
		return nil
	}))

	api := router.Group("/api/v1")
	{
		// User management - Public endpoints (no auth required)
		users := api.Group("/users")
		{
			users.POST("", registrationLimiter.Middleware(), userHandler.CreateUser)                 // Register new user (returns JWT; ACC-E26)
			users.POST("/authenticate", loginLimiter.Middleware(), userHandler.AuthenticateUser)     // Login (returns JWT; ACC-E25)
			users.POST("/forgot-password", recoveryLimiter.Middleware(), userHandler.ForgotPassword) // Request password reset email (ACC-E27)
			users.POST("/reset-password", userHandler.ResetPassword)                                 // Set new password with token
			users.POST("/verify-email", verificationLimiter.Middleware(), userHandler.VerifyEmail)   // Verify the email with the link (ACC-13)
		}

		// Google OAuth - Public endpoints (no auth required)
		googleAuth := api.Group("/auth/google")
		{
			googleAuth.POST("/verify", googleAuthHandler.VerifyGoogleToken)
			googleAuth.POST("/register", googleAuthHandler.RegisterGoogleUser)
		}

		// Protected user endpoints (require authentication)
		usersProtected := api.Group("/users")
		usersProtected.Use(auth.JWTAuthMiddleware())
		{
			usersProtected.POST("/verification-email", verificationLimiter.Middleware(), userHandler.ResendEmailVerification) // Another verification link (ACC-14)
			usersProtected.POST("/name", userHandler.ChooseName)                                                              // Choose the name of an account recovered with Google (ACC-16)
			usersProtected.GET("/:user_id", userHandler.GetUser)
			usersProtected.GET("/:user_id/events", userHandler.GetUserEvents) // Get events where user participates
		}

		// In-app notifications - the authenticated user's own (DEC-T08)
		notifications := api.Group("/notifications")
		notifications.Use(auth.JWTAuthMiddleware())
		{
			notifications.GET("", notificationHandler.ListNotifications)
			notifications.GET("/unread-count", notificationHandler.GetUnreadCount)
			notifications.PATCH("/:notification_id/read", notificationHandler.MarkAsRead)
			notifications.POST("/read-all", notificationHandler.MarkAllAsRead)
		}

		// Event management - Public endpoints (no authentication required)
		eventsPublic := api.Group("/events")
		eventsPublic.Use(auth.OptionalJWTAuthMiddleware())
		{
			eventsPublic.GET("", eventHandler.GetAllEvents)                          // List all events
			eventsPublic.GET("/:event_id", eventHandler.GetEvent)                    // Get event details
			eventsPublic.GET("/:event_id/share", eventHandler.GetShareableEventInfo) // Get shareable metadata

			// Results are public: visitors can see the official ranking G′ of a
			// finished event without signing up (RES-05, DEC-29). Read-only —
			// never recalculates, and only answers in the results stage. The
			// optional session decides how much detail each viewer gets.
			eventsPublic.GET("/:event_id/distributed-results", distributedVoteHandler.GetStoredResults)
		}

		// Event management - Protected endpoints (require authentication)
		events := api.Group("/events")
		events.Use(auth.JWTAuthMiddleware())
		{
			// Create event - Any authenticated user can create events
			events.POST("", eventHandler.CreateEvent)

			// Register the account of the session for the event (INS-01, DEC-15)
			events.POST("/:event_id/register", eventHandler.RegisterParticipant)

			// Edit event data - Only event owner or admin
			events.PATCH("/:event_id",
				auth.RequireEventOwner(eventRepo),
				eventHandler.UpdateEvent)

			// Update event stage - Only event owner or admin
			events.PATCH("/:event_id/stage",
				auth.RequireEventOwner(eventRepo),
				eventHandler.UpdateEventStage)

			// Update estimated end date - Only event owner
			events.PATCH("/:event_id/estimated-end-date",
				auth.RequireEventOwner(eventRepo),
				eventHandler.UpdateEstimatedEndDate)

			// Cancel event - Only event owner or admin
			events.PATCH("/:event_id/cancel",
				auth.RequireEventOwner(eventRepo),
				eventHandler.CancelEvent)

			// Pause/resume event - Only event owner or admin
			events.PATCH("/:event_id/pause",
				auth.RequireEventOwner(eventRepo),
				eventHandler.PauseEvent)

			// Remind pending participants (file or ranking) - Only event owner or admin
			events.POST("/:event_id/reminders",
				auth.RequireEventOwner(eventRepo),
				eventHandler.SendReminder)

			// Invitations of a private event - Only event owner or admin (EVE-17, EVE-18, DEC-20)
			events.POST("/:event_id/invitation-code",
				auth.RequireEventOwner(eventRepo),
				eventHandler.RegenerateInvitationCode)
			events.GET("/:event_id/invitations",
				auth.RequireEventOwner(eventRepo),
				eventHandler.ListInvitations)
			events.POST("/:event_id/invitations",
				auth.RequireEventOwner(eventRepo),
				eventHandler.AddInvitations)
			events.DELETE("/:event_id/invitations/:invitation_id",
				auth.RequireEventOwner(eventRepo),
				eventHandler.RemoveInvitation)

			// Get event participants, with their emails - Only event owner or admin (INS-04, DEC-20)
			events.GET("/:event_id/participants",
				auth.RequireEventOwner(eventRepo),
				eventHandler.GetEventParticipants)

			// Upload a proposal - Only the participant themselves (INS-E18). On the participant's own
			// operations the identifiers' format comes first (EVE-E21); on these three the event
			// must then exist and be visible before the permission (EVE-E22); the draft never looks
			// the event up: a missing or hidden one has no assignment (VOT-E9).
			events.POST("/:event_id/participant/:participant_id/attachment",
				auth.RequireWellFormedIDs(),
				auth.RequireVisibleEvent(eventRepo),
				auth.RequireSelfParticipant(),
				attachmentHandler.UploadAttachment)

			// Get event attachments - Any authenticated user
			events.GET("/:event_id/attachments", attachmentHandler.GetEventAttachments)

			// Voting configuration - Only event owner/admin (VOT-12, VOT-E19)
			events.POST("/:event_id/voting-config",
				auth.RequireEventOwner(eventRepo),
				distributedVoteHandler.CreateVotingConfiguration)

			// Preview of the distribution (min/max/recommended m) - Only event owner/admin
			events.GET("/:event_id/voting-config/preview",
				auth.RequireEventOwner(eventRepo),
				distributedVoteHandler.PreviewVotingConfiguration)

			// Applied voting configuration (read-only) - Only event owner/admin
			events.GET("/:event_id/voting-config",
				auth.RequireEventOwner(eventRepo),
				distributedVoteHandler.GetVotingConfiguration)

			// Voting progress, its counts and who sent their ranking - Only event owner/admin
			// (VOT-10, DEC-29)
			events.GET("/:event_id/voting-statistics",
				auth.RequireEventOwner(eventRepo),
				distributedVoteHandler.GetVotingStatistics)

			// Generate assignments - Only event owner/admin (VOT-12, VOT-E19)
			events.POST("/:event_id/generate-assignments",
				auth.RequireEventOwner(eventRepo),
				distributedVoteHandler.GenerateAssignments)

			// Get participant assignment - Only the participant themselves (INS-E18)
			events.GET("/:event_id/participants/:participant_id/assignment",
				auth.RequireWellFormedIDs(),
				auth.RequireVisibleEvent(eventRepo),
				auth.RequireSelfParticipant(),
				distributedVoteHandler.GetParticipantAssignment)

			// Submit ranking votes - Only the participant themselves (INS-E18)
			events.POST("/:event_id/participants/:participant_id/ranking-votes",
				auth.RequireWellFormedIDs(),
				auth.RequireVisibleEvent(eventRepo),
				auth.RequireSelfParticipant(),
				distributedVoteHandler.SubmitRankingVotes)

			// Declare a conflict of interest with an assigned proposal - Only the participant
			// themselves (VOT-15, INS-E18)
			events.POST("/:event_id/participants/:participant_id/conflicts",
				auth.RequireWellFormedIDs(),
				auth.RequireVisibleEvent(eventRepo),
				auth.RequireSelfParticipant(),
				distributedVoteHandler.DeclareConflict)

			// Vote draft - save/restore partial ranking selections before submit; only the participant themselves (INS-E18)
			events.PUT("/:event_id/participants/:participant_id/vote-draft",
				auth.RequireWellFormedIDs(),
				auth.RequireSelfParticipant(),
				voteDraftHandler.SaveDraft)
			events.GET("/:event_id/participants/:participant_id/vote-draft",
				auth.RequireWellFormedIDs(),
				auth.RequireSelfParticipant(),
				voteDraftHandler.GetDraft)

			// Recalculate results - Only event owner/admin (RES-06), and only in
			// the results stage: recomputes the MBC ranking and overwrites the
			// stored copy (the public GET never writes)
			events.POST("/:event_id/distributed-results/recalculate",
				auth.RequireEventOwner(eventRepo),
				distributedVoteHandler.GetDistributedResults)
		}

		// Attachment download/delete - ownership checked in the handler
		attachments := api.Group("/attachments")
		attachments.Use(auth.JWTAuthMiddleware())
		{
			attachments.GET("/:attachment_id/download", attachmentHandler.DownloadAttachment)
			attachments.DELETE("/:attachment_id", attachmentHandler.DeleteAttachment)
		}
	}

	log.Info("Starting OpenParallax API server", "port", cfg.Server.Port)

	// Never the connection string: it carries the password (#646).
	log.Debug("Configuration",
		"database_host", cfg.DB.Host,
		"database_port", cfg.DB.Port,
		"database_name", cfg.DB.Name,
		"database_user", cfg.DB.User,
		"uploads_dir", cfg.Upload.Dir,
		"gin_mode", cfg.Server.GinMode,
	)

	if err := router.Run(":" + cfg.Server.Port); err != nil {
		log.Fatal("Failed to start server", "error", err)
	}
}

// prepareDatabase is what the api does to the database when it starts, before serving: it applies
// the pending migrations and then repairs the events left in results without results (658-AC-01).
func prepareDatabase(db *gorm.DB, files migrations.FileRemover) error {
	if err := postgres.AutoMigrate(db, files); err != nil {
		return err
	}
	calculator := handlers.NewDistributedVoteHandler(
		postgres.NewPostgresVoteRepository(db), postgres.NewPostgresEventRepository(db),
		postgres.NewPostgresAttachmentRepository(db), postgres.NewPostgresUserRepository(db),
		postgres.NewPostgresVotingConfigurationRepository(db), postgres.NewPostgresVotingResultsRepository(db),
		nil, nil,
	)
	repairResultsStage(postgres.NewPostgresVotingSetupRepository(db), calculator.CalculateAndStoreResults)
	return nil
}

// repairResultsStage fixes, at startup, the events that entered results without stored results
// before publishing became a single transaction (658-AC-01, GAR-17): each one gets its results
// calculated, or goes back to voting when it has no completed ranking or the calculation fails.
// Nobody is notified. It finds nothing to do once they are repaired, and a failure is logged
// without stopping the api: the public page answers RESULTS_NOT_CALCULATED meanwhile (RES-E2).
func repairResultsStage(repo postgres.VotingSetupRepository, calculate postgres.ResultsCalculator) {
	log := logger.Get()
	repaired, err := repo.RepairResultsStage(calculate)
	for _, r := range repaired {
		if r.BackToVoting {
			log.Warn("event in results without results moved back to voting", "event_id", r.EventID, "reason", r.Reason)
		} else {
			log.Info("results calculated for an event in results without them", "event_id", r.EventID)
		}
	}
	if err != nil {
		log.Error("failed to repair the events in results without results", "error", err)
	}
}

// splitList splits a comma separated setting, dropping empty items.
func splitList(v string) []string {
	var out []string
	for _, item := range strings.Split(v, ",") {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	return out
}
