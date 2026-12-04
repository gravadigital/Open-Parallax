package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLoad_ReadsJWTSecretWithoutDefault(t *testing.T) {
	t.Setenv("JWT_SECRET", "")
	assert.Empty(t, Load().Auth.JWTSecret, "JWT_SECRET must have no default")

	t.Setenv("JWT_SECRET", "s3cret")
	assert.Equal(t, "s3cret", Load().Auth.JWTSecret)
}

// validConfig has every setting Validate checks; each test breaks one.
func validConfig() *Config {
	cfg := &Config{}
	cfg.Auth.JWTSecret = "s3cret"
	cfg.EmailVerification.TTLHours = 24
	cfg.EmailVerification.ResendIntervalSeconds = 60
	cfg.EmailVerification.RateLimitPerMinute = 20
	return cfg
}

func TestValidate_RequiresJWTSecret(t *testing.T) {
	cfg := validConfig()
	cfg.Auth.JWTSecret = ""
	err := cfg.Validate()
	if assert.Error(t, err) {
		assert.Contains(t, err.Error(), "JWT_SECRET")
	}

	cfg.Auth.JWTSecret = "s3cret"
	assert.NoError(t, cfg.Validate())
}

func TestEmailVerificationParameters(t *testing.T) {
	t.Run("[ACC-13][ACC-14][ACC-E24] the verification parameters default to 24 hours, 60 seconds and 20 per minute", func(t *testing.T) {
		t.Setenv("EMAIL_VERIFICATION_TTL_HOURS", "")
		t.Setenv("EMAIL_VERIFICATION_RESEND_INTERVAL_SECONDS", "")
		t.Setenv("EMAIL_VERIFICATION_RATE_LIMIT_PER_MINUTE", "")
		cfg := Load()
		assert.Equal(t, 24, cfg.EmailVerification.TTLHours)
		assert.Equal(t, 60, cfg.EmailVerification.ResendIntervalSeconds)
		assert.Equal(t, 20, cfg.EmailVerification.RateLimitPerMinute)
	})

	t.Run("they are read from the environment", func(t *testing.T) {
		t.Setenv("EMAIL_VERIFICATION_TTL_HOURS", "48")
		t.Setenv("EMAIL_VERIFICATION_RESEND_INTERVAL_SECONDS", "120")
		t.Setenv("EMAIL_VERIFICATION_RATE_LIMIT_PER_MINUTE", "5")
		cfg := Load()
		assert.Equal(t, 48, cfg.EmailVerification.TTLHours)
		assert.Equal(t, 120, cfg.EmailVerification.ResendIntervalSeconds)
		assert.Equal(t, 5, cfg.EmailVerification.RateLimitPerMinute)
	})

	t.Run("the api does not start with a value that is not greater than 0", func(t *testing.T) {
		for name, breakIt := range map[string]func(*Config){
			"EMAIL_VERIFICATION_TTL_HOURS":               func(c *Config) { c.EmailVerification.TTLHours = 0 },
			"EMAIL_VERIFICATION_RESEND_INTERVAL_SECONDS": func(c *Config) { c.EmailVerification.ResendIntervalSeconds = -1 },
			"EMAIL_VERIFICATION_RATE_LIMIT_PER_MINUTE":   func(c *Config) { c.EmailVerification.RateLimitPerMinute = 0 },
		} {
			cfg := validConfig()
			breakIt(cfg)
			err := cfg.Validate()
			if assert.Error(t, err, name) {
				assert.Contains(t, err.Error(), name)
			}
		}
	})
}
