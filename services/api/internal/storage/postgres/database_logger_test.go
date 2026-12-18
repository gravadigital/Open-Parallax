package postgres

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormLogger "gorm.io/gorm/logger"

	"github.com/gravadigital/openparallax/api/internal/domain/participant"
)

// dryRunDB opens GORM without a database: the statements are built and traced, never executed.
func dryRunDB(t *testing.T, logger gormLogger.Interface) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(postgres.Open("postgres://nobody:nothing@localhost:1/none?sslmode=disable"), &gorm.Config{
		Logger:                 logger,
		DryRun:                 true,
		DisableAutomaticPing:   true,
		SkipDefaultTransaction: true,
	})
	require.NoError(t, err)
	return db
}

// The SQL GORM logs never carries the values of a statement: no password hash, no recovery token,
// no email (#646).
func TestGormLogger_NeverLogsStatementValues(t *testing.T) {
	const hash = "$2a$10$secret-password-hash"
	const email = "ana@example.com"

	t.Run("[646-AC-01] in debug mode the statements are logged with placeholders, not values", func(t *testing.T) {
		var logs bytes.Buffer
		db := dryRunDB(t, newGormLogger("debug", &logs))
		user := &participant.User{Name: "Ana", Email: email, PasswordHash: ptr(hash)}

		db.Create(user)
		db.Where("email = ?", email).First(&participant.User{})

		assert.Contains(t, logs.String(), "INSERT INTO \"users\"")
		assert.Contains(t, logs.String(), "SELECT")
		assert.NotContains(t, logs.String(), hash)
		assert.NotContains(t, logs.String(), email)
	})

	t.Run("[646-AC-01] outside debug mode nothing is logged", func(t *testing.T) {
		var logs bytes.Buffer
		db := dryRunDB(t, newGormLogger("release", &logs))
		db.Create(&participant.User{Name: "Ana", Email: email, PasswordHash: ptr(hash)})
		assert.Empty(t, logs.String())
	})
}

func ptr(s string) *string { return &s }
