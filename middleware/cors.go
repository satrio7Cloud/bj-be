package middleware

import (
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
)

// CorsConfig mengizinkan origin tertentu dengan kredensial (cookie) aktif.
// Wildcard "*" tidak kompatibel dengan AllowCredentials, jadi origin wajib
// diatur lewat env CORS_ALLOWED_ORIGINS.
func CorsConfig(allowedOrigins []string) fiber.Handler {
	origins := make([]string, 0, len(allowedOrigins))
	for _, origin := range allowedOrigins {
		trimmed := strings.TrimRight(strings.TrimSpace(origin), "/")
		if trimmed != "" && trimmed != "*" {
			origins = append(origins, trimmed)
		}
	}

	return cors.New(cors.Config{
		AllowOrigins:     strings.Join(origins, ","),
		AllowMethods:     "GET,POST,HEAD,PUT,DELETE,PATCH,OPTIONS",
		AllowHeaders:     "Origin, Content-Type, Accept, Authorization, Idempotency-Key, X-CSRF-Token",
		AllowCredentials: true,
	})
}
