package config

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/gravadigital/openparallax/api/internal/domain/vote"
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
	cfg.Email.TimeoutSeconds = 10
	cfg.EmailVerification.TTLHours = 24
	cfg.EmailVerification.ResendIntervalSeconds = 60
	cfg.EmailVerification.RateLimitPerMinute = 20
	cfg.AccessLimits.LoginPerMinute = 10
	cfg.AccessLimits.RegistrationPerMinute = 5
	cfg.AccessLimits.PasswordRecoveryPerMinute = 3
	cfg.Invitations.MaxPerEvent = 200
	cfg.Quality.Levels = vote.DefaultQualityLevels()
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

func TestSMTPTimeout(t *testing.T) {
	t.Run("[GAR-21] the SMTP time limit defaults to 10 seconds and is read from the environment", func(t *testing.T) {
		t.Setenv("SMTP_TIMEOUT_SECONDS", "")
		assert.Equal(t, 10, Load().Email.TimeoutSeconds)
		t.Setenv("SMTP_TIMEOUT_SECONDS", "3")
		assert.Equal(t, 3, Load().Email.TimeoutSeconds)
	})

	t.Run("the api does not start with a value that is not greater than 0", func(t *testing.T) {
		cfg := validConfig()
		cfg.Email.TimeoutSeconds = 0
		err := cfg.Validate()
		if assert.Error(t, err) {
			assert.Contains(t, err.Error(), "SMTP_TIMEOUT_SECONDS")
		}
	})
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

func TestAccessLimits(t *testing.T) {
	t.Run("[ACC-E25][ACC-E26][ACC-E27] the attempt limits default to 10 logins, 5 registrations and 3 recoveries per minute", func(t *testing.T) {
		t.Setenv("LOGIN_RATE_LIMIT_PER_MINUTE", "")
		t.Setenv("REGISTRATION_RATE_LIMIT_PER_MINUTE", "")
		t.Setenv("PASSWORD_RECOVERY_RATE_LIMIT_PER_MINUTE", "")
		cfg := Load()
		assert.Equal(t, 10, cfg.AccessLimits.LoginPerMinute)
		assert.Equal(t, 5, cfg.AccessLimits.RegistrationPerMinute)
		assert.Equal(t, 3, cfg.AccessLimits.PasswordRecoveryPerMinute)
	})

	t.Run("[ACC-E25][ACC-E26][ACC-E27] they are read from the environment", func(t *testing.T) {
		t.Setenv("LOGIN_RATE_LIMIT_PER_MINUTE", "100")
		t.Setenv("REGISTRATION_RATE_LIMIT_PER_MINUTE", "50")
		t.Setenv("PASSWORD_RECOVERY_RATE_LIMIT_PER_MINUTE", "30")
		cfg := Load()
		assert.Equal(t, 100, cfg.AccessLimits.LoginPerMinute)
		assert.Equal(t, 50, cfg.AccessLimits.RegistrationPerMinute)
		assert.Equal(t, 30, cfg.AccessLimits.PasswordRecoveryPerMinute)
	})

	t.Run("the api does not start with a limit that is not greater than 0", func(t *testing.T) {
		for name, breakIt := range map[string]func(*Config){
			"LOGIN_RATE_LIMIT_PER_MINUTE":             func(c *Config) { c.AccessLimits.LoginPerMinute = 0 },
			"REGISTRATION_RATE_LIMIT_PER_MINUTE":      func(c *Config) { c.AccessLimits.RegistrationPerMinute = -1 },
			"PASSWORD_RECOVERY_RATE_LIMIT_PER_MINUTE": func(c *Config) { c.AccessLimits.PasswordRecoveryPerMinute = 0 },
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

func TestMaxEventInvitations(t *testing.T) {
	t.Run("[INV-18] the maximum of invitees per event defaults to 200 and is read from the environment", func(t *testing.T) {
		t.Setenv("MAX_EVENT_INVITATIONS", "")
		assert.Equal(t, 200, Load().Invitations.MaxPerEvent)
		t.Setenv("MAX_EVENT_INVITATIONS", "5")
		assert.Equal(t, 5, Load().Invitations.MaxPerEvent)
	})

	t.Run("the api does not start with a maximum that is not greater than 0", func(t *testing.T) {
		cfg := validConfig()
		cfg.Invitations.MaxPerEvent = 0
		err := cfg.Validate()
		if assert.Error(t, err) {
			assert.Contains(t, err.Error(), "MAX_EVENT_INVITATIONS")
		}
	})

	t.Run("[EVE-16] the browser may send the invitation code header to the api by default", func(t *testing.T) {
		t.Setenv("CORS_ALLOW_HEADERS", "")
		assert.Contains(t, Load().CORS.AllowHeaders, "X-Invitation-Code")
	})
}

func TestQualityLevels(t *testing.T) {
	vars := []string{
		"QUALITY_FLEXIBLE_GOOD_THRESHOLD", "QUALITY_FLEXIBLE_BAD_THRESHOLD",
		"QUALITY_BALANCED_GOOD_THRESHOLD", "QUALITY_BALANCED_BAD_THRESHOLD",
		"QUALITY_STRICT_GOOD_THRESHOLD", "QUALITY_STRICT_BAD_THRESHOLD",
	}
	clear := func(t *testing.T) {
		for _, v := range vars {
			t.Setenv(v, "")
		}
		t.Setenv("JWT_SECRET", "s3cret")
	}

	t.Run("[VOT-02] without the variables, each level has the thresholds of DEC-62", func(t *testing.T) {
		clear(t)
		cfg := Load()
		assert.Equal(t, vote.DefaultQualityLevels(), cfg.Quality.Levels)
		assert.NoError(t, cfg.Validate())
	})

	t.Run("[VOT-02] each threshold is read from its variable, in hundredths", func(t *testing.T) {
		clear(t)
		t.Setenv("QUALITY_STRICT_GOOD_THRESHOLD", "0.9")
		t.Setenv("QUALITY_STRICT_BAD_THRESHOLD", "0.504")
		t.Setenv("QUALITY_FLEXIBLE_BAD_THRESHOLD", "0.3")
		cfg := Load()
		assert.Equal(t, vote.QualityThresholds{Good: 0.9, Bad: 0.5}, cfg.Quality.Levels.Strict)
		assert.Equal(t, vote.QualityThresholds{Good: 0.6, Bad: 0.3}, cfg.Quality.Levels.Flexible)
		assert.NoError(t, cfg.Validate())
	})

	for _, tc := range []struct {
		name string
		env  map[string]string
		want []string
	}{
		{"a threshold above 1", map[string]string{"QUALITY_STRICT_GOOD_THRESHOLD": "1.2"}, []string{"QUALITY_STRICT_GOOD_THRESHOLD"}},
		{"a threshold below 0", map[string]string{"QUALITY_FLEXIBLE_BAD_THRESHOLD": "-0.1"}, []string{"QUALITY_FLEXIBLE_BAD_THRESHOLD"}},
		{"good not above bad by 0.1", map[string]string{"QUALITY_BALANCED_BAD_THRESHOLD": "0.65"},
			[]string{"QUALITY_BALANCED_GOOD_THRESHOLD", "QUALITY_BALANCED_BAD_THRESHOLD"}},
		{"a level below the previous one", map[string]string{"QUALITY_STRICT_GOOD_THRESHOLD": "0.65"},
			[]string{"QUALITY_BALANCED_GOOD_THRESHOLD", "QUALITY_STRICT_GOOD_THRESHOLD"}},
		{"a value that is not a number", map[string]string{"QUALITY_BALANCED_GOOD_THRESHOLD": "alta"}, []string{"QUALITY_BALANCED_GOOD_THRESHOLD"}},
	} {
		t.Run("[VOT-E27] the api does not start with "+tc.name+" and names the variable", func(t *testing.T) {
			clear(t)
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			err := Load().Validate()
			if assert.Error(t, err) {
				for _, name := range tc.want {
					assert.Contains(t, err.Error(), name)
				}
			}
		})
	}
}
