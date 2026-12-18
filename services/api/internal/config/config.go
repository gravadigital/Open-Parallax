package config

import (
	"errors"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"

	"github.com/gravadigital/openparallax/api/internal/domain/vote"
)

// Config holds all configuration for the application
type Config struct {
	DB struct {
		Host     string
		Port     string
		User     string
		Password string
		Name     string
		SSLMode  string
	}

	Server struct {
		Port        string
		GinMode     string
		FrontendURL string
		// TrustedProxies are the addresses (IPs or CIDRs, comma separated) of the reverse proxies
		// whose X-Forwarded-For identifies the client for the rate limits. Empty: none, the client
		// is the address that connects.
		TrustedProxies string
	}

	Upload struct {
		Dir         string
		MaxFileSize int64
	}

	// Invitations of private events (#156).
	Invitations struct {
		// MaxPerEvent is the maximum of invitees per event (MAX_EVENT_INVITATIONS, INV-18).
		MaxPerEvent int
	}

	Storage struct {
		Provider  string // "local" or "s3"
		LocalPath string
		// S3-compatible object storage (Garage). Endpoints carry the scheme.
		S3Endpoint        string
		S3Region          string
		S3Bucket          string
		S3AccessKeyID     string
		S3SecretAccessKey string
	}

	CORS struct {
		AllowOrigins string
		AllowMethods string
		AllowHeaders string
	}

	Email struct {
		Enabled      bool
		SMTPHost     string
		SMTPPort     string
		SMTPUser     string
		SMTPPassword string
		FromAddress  string
		FromName     string
		Secure       bool // true = SSL/TLS directo (puerto 465), false = STARTTLS (puerto 587)
		// TimeoutSeconds bounds connecting to the SMTP server and each exchange with it (the
		// handshake and authentication, then each message), so a server that never answers
		// fails the send instead of hanging it.
		TimeoutSeconds int
	}

	// EmailVerification holds the parameters of the email verification link (ACC-13, ACC-14, ACC-E24).
	EmailVerification struct {
		TTLHours              int // vencimiento del enlace de verificación
		ResendIntervalSeconds int // intervalo entre enlaces de verificación, per account
		RateLimitPerMinute    int // límite de intentos de verificación, per client
	}

	// AccessLimits are the attempts per client and minute on signing in, creating an account and
	// asking to recover the password (ACC-E25, ACC-E26, ACC-E27), counted as ACC-E24 counts.
	AccessLimits struct {
		LoginPerMinute            int // límite de intentos de inicio de sesión
		RegistrationPerMinute     int // límite de intentos de registro
		PasswordRecoveryPerMinute int // límite de intentos de recuperación
	}

	Google struct {
		ClientID string
		// Endpoints used to verify access tokens. They default to Google's and are
		// configurable only so the end-to-end tests can point them to a fake server.
		TokenInfoURL string
		UserInfoURL  string
	}

	Auth struct {
		JWTSecret string // no default: Validate rejects an empty one
	}

	// Quality holds the thresholds of each quality level (#779, DEC-63): the ones a voting takes
	// when it opens with that level. Without the variables they are those of DEC-62.
	Quality struct {
		Levels vote.QualityLevels
		// parseErr is the first variable that is not a number; Validate reports it (VOT-E27).
		parseErr error
	}
}

// qualityVariable is the environment variable of one threshold of one level.
func qualityVariable(level vote.QualityLevel, which string) string {
	return "QUALITY_" + strings.ToUpper(string(level)) + "_" + strings.ToUpper(which) + "_THRESHOLD"
}

// loadQualityLevels reads the thresholds of each level, rounded to hundredths: the precision the
// voting configuration stores them with (decimal(3,2)).
func (c *Config) loadQualityLevels() {
	levels := vote.DefaultQualityLevels()
	read := func(level vote.QualityLevel, which string, target *float64) {
		name := qualityVariable(level, which)
		value := os.Getenv(name)
		if value == "" {
			return
		}
		parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) {
			if c.Quality.parseErr == nil {
				c.Quality.parseErr = fmt.Errorf("%s must be a number from 0 to 1, got %q", name, value)
			}
			return
		}
		*target = math.Round(parsed*100) / 100
	}
	for _, level := range vote.QualityLevelOrder {
		var t *vote.QualityThresholds
		switch level {
		case vote.QualityFlexible:
			t = &levels.Flexible
		case vote.QualityBalanced:
			t = &levels.Balanced
		case vote.QualityStrict:
			t = &levels.Strict
		}
		read(level, "good", &t.Good)
		read(level, "bad", &t.Bad)
	}
	c.Quality.Levels = levels
}

// validateQualityLevels rejects thresholds that break VOT-04, naming their variables (VOT-E27).
func (c *Config) validateQualityLevels() error {
	if c.Quality.parseErr != nil {
		return c.Quality.parseErr
	}
	err := c.Quality.Levels.Validate()
	var invalid *vote.InvalidQualityLevelsError
	if errors.As(err, &invalid) {
		names := make([]string, len(invalid.Thresholds))
		for i, t := range invalid.Thresholds {
			names[i] = qualityVariable(t.Level, t.Which)
		}
		return fmt.Errorf("%s: %s (each threshold from 0 to 1, the good one above the bad one by at least 0.1, and neither lower from flexible to balanced to strict)",
			strings.Join(names, ", "), invalid.Reason)
	}
	return err
}

// Load loads configuration from environment variables
func Load() *Config {
	_ = godotenv.Load()

	config := &Config{}

	config.DB.Host = getEnv("DB_HOST", "localhost")
	config.DB.Port = getEnv("DB_PORT", "5432")
	config.DB.User = getEnv("DB_USER", "openparallax")
	config.DB.Password = getEnv("DB_PASSWORD", "openparallax_password")
	config.DB.Name = getEnv("DB_NAME", "openparallax_db")
	config.DB.SSLMode = getEnv("DB_SSLMODE", "disable")

	config.Server.Port = getEnv("PORT", "8080")
	config.Server.GinMode = getEnv("GIN_MODE", "debug")
	config.Server.FrontendURL = getEnv("FRONTEND_URL", "http://localhost:3000")
	config.Server.TrustedProxies = getEnv("TRUSTED_PROXIES", "")

	config.Upload.Dir = getEnv("UPLOADS_DIR", "./uploads")
	config.Upload.MaxFileSize = getEnvAsInt64("MAX_FILE_SIZE", 10485760)
	config.Invitations.MaxPerEvent = int(getEnvAsInt64("MAX_EVENT_INVITATIONS", 200))

	// Storage configuration
	config.Storage.Provider = getEnv("STORAGE_PROVIDER", "local") // "local" or "s3"
	config.Storage.LocalPath = getEnv("STORAGE_LOCAL_PATH", "./uploads")
	config.Storage.S3Endpoint = getEnv("S3_ENDPOINT", "http://localhost:3900")
	// Must match the server's s3_region; Garage's default is "garage".
	config.Storage.S3Region = getEnv("S3_REGION", "garage")
	config.Storage.S3Bucket = getEnv("S3_BUCKET", "openparallax")
	config.Storage.S3AccessKeyID = getEnv("S3_ACCESS_KEY_ID", "")
	config.Storage.S3SecretAccessKey = getEnv("S3_SECRET_ACCESS_KEY", "")

	config.CORS.AllowOrigins = getEnv("CORS_ALLOW_ORIGINS", "*")
	config.CORS.AllowMethods = getEnv("CORS_ALLOW_METHODS", "GET,POST,PUT,PATCH,DELETE,HEAD,OPTIONS")
	config.CORS.AllowHeaders = getEnv("CORS_ALLOW_HEADERS", "Origin,Content-Length,Content-Type,Authorization,X-Invitation-Code")

	config.Email.Enabled = getEnvAsBool("EMAIL_ENABLED", false)
	config.Email.SMTPHost = getEnv("SMTP_HOST", "")
	config.Email.SMTPPort = getEnv("SMTP_PORT", "587")
	config.Email.SMTPUser = getEnv("SMTP_USER", "")
	config.Email.SMTPPassword = getEnv("SMTP_PASSWORD", "")
	config.Email.FromAddress = getEnv("EMAIL_FROM", "")
	config.Email.FromName = getEnv("EMAIL_FROM_NAME", "OpenParallax")
	config.Email.Secure = getEnvAsBool("SMTP_SECURE", false)
	config.Email.TimeoutSeconds = int(getEnvAsInt64("SMTP_TIMEOUT_SECONDS", 10))
	config.EmailVerification.TTLHours = int(getEnvAsInt64("EMAIL_VERIFICATION_TTL_HOURS", 24))
	config.EmailVerification.ResendIntervalSeconds = int(getEnvAsInt64("EMAIL_VERIFICATION_RESEND_INTERVAL_SECONDS", 60))
	config.EmailVerification.RateLimitPerMinute = int(getEnvAsInt64("EMAIL_VERIFICATION_RATE_LIMIT_PER_MINUTE", 20))
	config.AccessLimits.LoginPerMinute = int(getEnvAsInt64("LOGIN_RATE_LIMIT_PER_MINUTE", 10))
	config.AccessLimits.RegistrationPerMinute = int(getEnvAsInt64("REGISTRATION_RATE_LIMIT_PER_MINUTE", 5))
	config.AccessLimits.PasswordRecoveryPerMinute = int(getEnvAsInt64("PASSWORD_RECOVERY_RATE_LIMIT_PER_MINUTE", 3))
	config.Google.ClientID = getEnv("GOOGLE_CLIENT_ID", "")
	config.Google.TokenInfoURL = getEnv("GOOGLE_TOKENINFO_URL", "https://oauth2.googleapis.com/tokeninfo")
	config.Google.UserInfoURL = getEnv("GOOGLE_USERINFO_URL", "https://www.googleapis.com/oauth2/v3/userinfo")
	config.Auth.JWTSecret = getEnv("JWT_SECRET", "")
	config.loadQualityLevels()

	return config
}

// Validate checks the settings the API cannot run without. It is separate from Load because
// other binaries (cmd/migrate) load the same config but do not need them.
func (c *Config) Validate() error {
	if c.Auth.JWTSecret == "" {
		return errors.New("JWT_SECRET is required: set it to a long random value (the Makefile and docker-compose.yml set one for local development)")
	}
	if c.Email.TimeoutSeconds <= 0 {
		return errors.New("SMTP_TIMEOUT_SECONDS must be a whole number of seconds greater than 0")
	}
	if c.EmailVerification.TTLHours <= 0 {
		return errors.New("EMAIL_VERIFICATION_TTL_HOURS must be a whole number of hours greater than 0")
	}
	if c.EmailVerification.ResendIntervalSeconds <= 0 {
		return errors.New("EMAIL_VERIFICATION_RESEND_INTERVAL_SECONDS must be a whole number of seconds greater than 0")
	}
	if c.EmailVerification.RateLimitPerMinute <= 0 {
		return errors.New("EMAIL_VERIFICATION_RATE_LIMIT_PER_MINUTE must be a whole number greater than 0")
	}
	if c.AccessLimits.LoginPerMinute <= 0 {
		return errors.New("LOGIN_RATE_LIMIT_PER_MINUTE must be a whole number greater than 0")
	}
	if c.AccessLimits.RegistrationPerMinute <= 0 {
		return errors.New("REGISTRATION_RATE_LIMIT_PER_MINUTE must be a whole number greater than 0")
	}
	if c.AccessLimits.PasswordRecoveryPerMinute <= 0 {
		return errors.New("PASSWORD_RECOVERY_RATE_LIMIT_PER_MINUTE must be a whole number greater than 0")
	}
	if c.Invitations.MaxPerEvent <= 0 {
		return errors.New("MAX_EVENT_INVITATIONS must be a whole number greater than 0")
	}
	return c.validateQualityLevels()
}

// GetDatabaseURL returns the database connection URL
func (c *Config) GetDatabaseURL() string {
	return "postgres://" + c.DB.User + ":" + c.DB.Password + "@" + c.DB.Host + ":" + c.DB.Port + "/" + c.DB.Name + "?sslmode=" + c.DB.SSLMode
}

// getEnv gets an environment variable or returns a default value
func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// getEnvAsInt64 gets an environment variable as int64 or returns a default value
func getEnvAsInt64(key string, defaultValue int64) int64 {
	if value := os.Getenv(key); value != "" {
		if intValue, err := strconv.ParseInt(value, 10, 64); err == nil {
			return intValue
		}
	}
	return defaultValue
}

// getEnvAsBool gets an environment variable as bool or returns a default value
func getEnvAsBool(key string, defaultValue bool) bool {
	if value := os.Getenv(key); value != "" {
		if boolValue, err := strconv.ParseBool(value); err == nil {
			return boolValue
		}
	}
	return defaultValue
}
