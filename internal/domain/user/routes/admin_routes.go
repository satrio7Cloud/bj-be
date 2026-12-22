package routes

import (
	"bj/internal/domain/user/handler"
	"bj/middleware"

	"github.com/gofiber/fiber/v2"
)

func RegisterAdminRoutes(router fiber.Router, adminHandler *handler.AdminHandler) {
	// Grup endpoint untuk /admins
	adminGroup := router.Group("/admins")

	// POST /api/v1/admins/login (rate limit ketat diterapkan di middleware.RateLimiter)
	adminGroup.Post("/login", adminHandler.Login)

	// POST /api/v1/admins/logout — publik agar cookie sesi selalu bisa dihapus
	// meskipun token sudah kedaluwarsa/tidak valid.
	adminGroup.Post("/logout", adminHandler.Logout)

	// Semua route di bawah group "protected" wajib sesi admin yang valid
	// (cookie HttpOnly atau header Authorization: Bearer saat transisi).
	protected := adminGroup.Group("/", middleware.Protected())

	// GET /api/v1/admins/me
	protected.Get("/me", func(c *fiber.Ctx) error {
		adminID := c.Locals("admin_id")
		adminEmail := c.Locals("admin_email")
		adminRole := c.Locals("admin_role")

		return c.Status(fiber.StatusOK).JSON(fiber.Map{
			"status": "success",
			"data": fiber.Map{
				"id":    adminID,
				"email": adminEmail,
				"role":  adminRole,
			},
		})
	})

	// POST /api/v1/admins/register — hanya admin yang sudah login
	protected.Post("/register", adminHandler.Register)
}
