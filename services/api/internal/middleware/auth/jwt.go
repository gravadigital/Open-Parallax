package auth

import (
	"errors"
	"fmt"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/gravadigital/openparallax/api/internal/domain/participant"
	"github.com/gravadigital/openparallax/api/internal/logger"
)

// jwtSecret signs and verifies tokens. It has no default: main sets it from JWT_SECRET via
// SetSecret before serving, and the service refuses to start without one.
var jwtSecret []byte

var errNoSecret = errors.New("jwt secret is not configured")

// SetSecret sets the key used to sign and verify tokens. An empty secret is rejected.
func SetSecret(secret string) error {
	if secret == "" {
		return errNoSecret
	}
	jwtSecret = []byte(secret)
	return nil
}

// Claims represents the JWT claims
type Claims struct {
	UserID string           `json:"user_id"`
	Email  string           `json:"email"`
	Role   participant.Role `json:"role"`
	// IssuedAtMs is the moment of issue in Unix milliseconds: iat has whole seconds, too coarse to
	// tell a session issued right after a credential change from one issued before (GAR-20).
	// Sessions issued before #639 lack it and are compared by iat.
	IssuedAtMs int64 `json:"iat_ms,omitempty"`
	jwt.RegisteredClaims
}

// SessionStore reads the moment from which an account's sessions are valid (INV-15). found is
// false when no account has the id.
type SessionStore interface {
	SessionsValidFrom(userID uuid.UUID) (validFrom *time.Time, found bool, err error)
}

// sessionStore is set by main (SetSessionStore) before serving. Without one no session is
// compared, as in unit tests of handlers that never go through the database.
var sessionStore SessionStore

// SetSessionStore sets where the middlewares read the validity of the sessions (GAR-20).
func SetSessionStore(s SessionStore) {
	sessionStore = s
}

// sessionCheck is the result of comparing a session with its account.
type sessionCheck int

const (
	sessionValid sessionCheck = iota
	sessionRevoked
	sessionCheckFailed
)

// checkSessionValidity compares when the session was issued with the account's sessions_valid_from,
// read from the database on this request (GAR-20, INV-15). A session of an account that does not
// exist is left to the handler (EVE-E8).
func checkSessionValidity(claims *Claims) sessionCheck {
	if sessionStore == nil {
		return sessionValid
	}
	userID, err := uuid.Parse(claims.UserID)
	if err != nil {
		return sessionValid // the handlers reject an unreadable identity on their own (EVE-E8)
	}
	validFrom, found, err := sessionStore.SessionsValidFrom(userID)
	if err != nil {
		return sessionCheckFailed
	}
	if !found || validFrom == nil {
		return sessionValid
	}
	if claims.IssuedAtMs > 0 {
		if claims.IssuedAtMs < validFrom.UnixMilli() {
			return sessionRevoked
		}
		return sessionValid
	}
	// A session from before #639: issued in the same second as the change counts as earlier.
	if claims.IssuedAt == nil || !claims.IssuedAt.Time.After(validFrom.Truncate(time.Second)) {
		return sessionRevoked
	}
	return sessionValid
}

// GenerateToken generates a JWT token for a user
func GenerateToken(userID uuid.UUID, email string, role participant.Role) (string, error) {
	if len(jwtSecret) == 0 {
		return "", errNoSecret
	}

	// Token expires in 24 hours
	now := time.Now()
	expirationTime := now.Add(24 * time.Hour)

	claims := &Claims{
		UserID:     userID.String(),
		Email:      email,
		Role:       role,
		IssuedAtMs: now.UnixMilli(),
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(expirationTime),
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			Issuer:    "openparallax-api",
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString(jwtSecret)
	if err != nil {
		return "", fmt.Errorf("failed to sign token: %w", err)
	}

	return tokenString, nil
}

// ValidateToken validates a JWT token and returns the claims
func ValidateToken(tokenString string) (*Claims, error) {
	claims := &Claims{}

	token, err := jwt.ParseWithClaims(tokenString, claims, func(token *jwt.Token) (interface{}, error) {
		// Verify signing method
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		if len(jwtSecret) == 0 {
			return nil, errNoSecret
		}
		return jwtSecret, nil
	})

	if err != nil {
		return nil, fmt.Errorf("failed to parse token: %w", err)
	}

	if !token.Valid {
		return nil, errors.New("invalid token")
	}

	return claims, nil
}

// JWTAuthMiddleware is a Gin middleware that validates JWT tokens
func JWTAuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Get token from Authorization header
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			c.JSON(401, gin.H{
				"error":   "UNAUTHORIZED",
				"message": "Missing Authorization header",
			})
			c.Abort()
			return
		}

		// Expected format: "Bearer <token>"
		tokenString, ok := bearerToken(authHeader)
		if !ok {
			c.JSON(401, gin.H{
				"error":   "UNAUTHORIZED",
				"message": "Invalid Authorization header format. Expected: Bearer <token>",
			})
			c.Abort()
			return
		}

		// Validate token
		claims, err := ValidateToken(tokenString)
		if err != nil {
			// The parser's reason stays in the log: the response never describes it (NFR-04).
			logger.WithContext("component", "auth").Warn("session token rejected", "error", err)
			c.JSON(401, gin.H{
				"error":   "UNAUTHORIZED",
				"message": "Invalid token",
			})
			c.Abort()
			return
		}

		switch checkSessionValidity(claims) {
		case sessionRevoked:
			c.JSON(401, gin.H{
				"error":   "UNAUTHORIZED",
				"message": "Invalid token: the session was issued before the last credential change of the account",
			})
			c.Abort()
			return
		case sessionCheckFailed:
			c.JSON(500, gin.H{
				"error": "Failed to check the session",
				"code":  "DB_ERROR",
			})
			c.Abort()
			return
		}

		// Store claims in context for handlers to use
		c.Set("user_id", claims.UserID)
		c.Set("user_email", claims.Email)
		c.Set("user_role", claims.Role)

		c.Next()
	}
}

// bearerToken extracts the token from an "Authorization: Bearer <token>" header.
func bearerToken(header string) (string, bool) {
	if len(header) > 7 && header[:7] == "Bearer " {
		return header[7:], true
	}
	return "", false
}

// OptionalJWTAuthMiddleware identifies the caller when a valid Bearer token is
// present and otherwise continues as anonymous. It never rejects the request:
// endpoints behind it decide what an anonymous caller may see.
func OptionalJWTAuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if tokenString, ok := bearerToken(c.GetHeader("Authorization")); ok {
			if claims, err := ValidateToken(tokenString); err == nil && checkSessionValidity(claims) == sessionValid {
				c.Set("user_id", claims.UserID)
				c.Set("user_email", claims.Email)
				c.Set("user_role", claims.Role)
			}
		}
		c.Next()
	}
}

// GetUserIDFromContext extracts the user ID from the Gin context
func GetUserIDFromContext(c *gin.Context) (uuid.UUID, error) {
	userIDStr, exists := c.Get("user_id")
	if !exists {
		return uuid.Nil, errors.New("user_id not found in context")
	}

	userID, err := uuid.Parse(userIDStr.(string))
	if err != nil {
		return uuid.Nil, fmt.Errorf("invalid user_id format: %w", err)
	}

	return userID, nil
}

// GetUserRoleFromContext extracts the user role from the Gin context
func GetUserRoleFromContext(c *gin.Context) (participant.Role, error) {
	role, exists := c.Get("user_role")
	if !exists {
		return "", errors.New("user_role not found in context")
	}

	return role.(participant.Role), nil
}

// GetUserEmailFromContext extracts the user email from the Gin context
func GetUserEmailFromContext(c *gin.Context) (string, error) {
	email, exists := c.Get("user_email")
	if !exists {
		return "", errors.New("user_email not found in context")
	}

	return email.(string), nil
}
