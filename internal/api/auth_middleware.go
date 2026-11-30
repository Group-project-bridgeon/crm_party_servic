package api

import (
	"errors"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/group-project/crm_party_service/internal/security"
)

const (
	// IdentityKey is the context key for verified JWT claims.
	IdentityKey = "party.verifiedClaims"
	// UserIDKey is the context key for authenticated user's UUID.
	UserIDKey = "party.userID"
)

// JWTAuth validates RS256 Bearer tokens and rejects unauthorized requests.
func JWTAuth(verifier *security.Verifier) fiber.Handler {
	return func(c *fiber.Ctx) error {
		authHeader := c.Get("Authorization")
		if authHeader == "" {
			c.Set("WWW-Authenticate", "Bearer")
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"error": "authorization header is required",
			})
		}

		parts := strings.Fields(authHeader)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			c.Set("WWW-Authenticate", "Bearer")
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"error": "authorization header must be in Bearer {token} format",
			})
		}

		tokenString := strings.TrimSpace(parts[1])
		if tokenString == "" {
			c.Set("WWW-Authenticate", "Bearer")
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"error": "token is missing",
			})
		}

		if verifier == nil {
			c.Set("WWW-Authenticate", "Bearer")
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"error": "jwt verifier is not configured",
			})
		}

		claims, err := verifier.Verify(tokenString)
		if err != nil {
			c.Set("WWW-Authenticate", "Bearer")
			if errors.Is(err, security.ErrExpiredToken) {
				return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
					"error": "token has expired",
				})
			}
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"error": "invalid or malformed token",
			})
		}

		c.Locals(IdentityKey, claims)
		c.Locals(UserIDKey, claims.UserID)
		return c.Next()
	}
}

// RequirePermission enforces exact permission string match against verified JWT claims.
func RequirePermission(required string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		claims, ok := c.Locals(IdentityKey).(*security.Claims)
		if !ok || claims == nil {
			c.Set("WWW-Authenticate", "Bearer")
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"error": "unauthorized",
			})
		}

		if required == "" || required != strings.TrimSpace(required) || strings.Contains(required, "*") {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
				"error": "permission denied",
			})
		}

		for _, granted := range claims.Permissions {
			if granted == required {
				return c.Next()
			}
		}

		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
			"error": "permission denied",
		})
	}
}

// GetUserID extracts the verified UUID of the authenticated caller.
func GetUserID(c *fiber.Ctx) (uuid.UUID, bool) {
	val, ok := c.Locals(UserIDKey).(uuid.UUID)
	return val, ok
}

// GetClaims extracts the verified claims from the context.
func GetClaims(c *fiber.Ctx) (*security.Claims, bool) {
	claims, ok := c.Locals(IdentityKey).(*security.Claims)
	return claims, ok
}
