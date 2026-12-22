package middleware

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"

	"bj/internal/config"
	"bj/internal/constants"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
	"github.com/redis/go-redis/v9"
)

var authRedis *redis.Client

// SetAuthRedis mendaftarkan klien Redis untuk pengecekan token yang sudah
// di-revoke (logout). Tanpa Redis, revokasi tetap menghapus cookie tetapi
// token lama tidak dapat dicek silang sampai kedaluwarsa.
func SetAuthRedis(client *redis.Client) {
	authRedis = client
}

func tokenRevocationKey(token string) string {
	sum := sha256.Sum256([]byte(token))
	return "auth:revoked:" + hex.EncodeToString(sum[:])
}

// RevokeToken menambahkan token ke blacklist Redis hingga waktu kedaluwarsanya.
func RevokeToken(tokenString string) {
	tokenString = strings.TrimSpace(tokenString)
	if tokenString == "" || authRedis == nil {
		return
	}

	ttl := time.Duration(config.JWTTTLHours()) * time.Hour
	parser := jwt.NewParser()
	claims := jwt.MapClaims{}
	if _, _, err := parser.ParseUnverified(tokenString, claims); err == nil {
		if exp, err := claims.GetExpirationTime(); err == nil && exp != nil {
			remaining := time.Until(exp.Time)
			if remaining <= 0 {
				return
			}
			ttl = remaining
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	_ = authRedis.Set(ctx, tokenRevocationKey(tokenString), "1", ttl).Err()
}

func isTokenRevoked(tokenString string) bool {
	if authRedis == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	count, err := authRedis.Exists(ctx, tokenRevocationKey(tokenString)).Result()
	return err == nil && count > 0
}

// Protected memvalidasi JWT admin. Token dibaca dari cookie HttpOnly
// (AUTH_COOKIE_NAME) sebagai sumber utama; header Authorization: Bearer
// tetap didukung untuk kompatibilitas transisi.
func Protected() fiber.Handler {
	return func(c *fiber.Ctx) error {
		tokenString := strings.TrimSpace(c.Cookies(config.AuthCookieName()))
		authSource := "cookie"

		if tokenString == "" {
			authHeader := c.Get("Authorization")
			if authHeader == "" {
				return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
					"status":  constants.StatusError,
					"message": constants.MsgUnauthorized,
				})
			}

			parts := strings.Split(authHeader, " ")
			if len(parts) != 2 || parts[0] != "Bearer" || strings.TrimSpace(parts[1]) == "" {
				return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
					"status":  constants.StatusError,
					"message": "Format token tidak valid. Gunakan format: Bearer <token>",
				})
			}

			tokenString = parts[1]
			authSource = "bearer"
		}

		jwtSecret := config.JWTSecret()
		if jwtSecret == "" {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"status":  constants.StatusError,
				"message": constants.MsgInternalError,
			})
		}

		token, err := jwt.Parse(
			tokenString,
			func(token *jwt.Token) (interface{}, error) {
				if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
					return nil, fiber.ErrUnauthorized
				}
				return []byte(jwtSecret), nil
			},
			jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		)

		if err != nil || !token.Valid {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"status":  constants.StatusError,
				"message": constants.MsgUnauthorized,
			})
		}

		if isTokenRevoked(tokenString) {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"status":  constants.StatusError,
				"message": constants.MsgUnauthorized,
			})
		}

		if claims, ok := token.Claims.(jwt.MapClaims); ok {
			c.Locals("admin_id", claims["id"])
			c.Locals("admin_email", claims["email"])
			c.Locals("admin_role", claims["role"])
			c.Locals("auth_source", authSource)
		}

		return c.Next()
	}
}
