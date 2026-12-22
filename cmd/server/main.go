package main

import (
	"log"
	"os"

	"bj/internal/config"
	"bj/internal/di"
	auditEntity "bj/internal/domain/auditlog/entity"
	orderLogEntity "bj/internal/domain/orderlog/entity"
	appRoutes "bj/internal/routes"
	"bj/middleware"

	openapimiddleware "github.com/go-openapi/runtime/middleware"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/adaptor"
	"github.com/gofiber/fiber/v2/middleware/compress"
)

// @title Biro Jasa API
// @version 1.0
// @description REST API untuk sistem Biro Jasa
// @host localhost:3000
// @BasePath /
func main() {

	cfg := config.LoadConfig()

	container, err := di.NewContainer(cfg)
	if err != nil {
		log.Fatalf("Error membangun container: %v", err)
	}

	if err := container.DB.AutoMigrate(&auditEntity.AuditLog{}); err != nil {
		log.Printf("[AUDIT] Gagal menjalankan AutoMigrate audit_logs: %v\n", err)
	}
	if err := container.DB.AutoMigrate(&orderLogEntity.OrderLog{}); err != nil {
		log.Printf("[ORDER LOG] Gagal menjalankan AutoMigrate OrderLogs: %v\n", err)
	}

	// Inisialisasi Fiber dengan Custom ErrorHandler
	app := fiber.New(fiber.Config{
		AppName: "BJ-BE",
		// Nginx di depan backend menimpa X-Forwarded-For dengan IP klien asli.
		ProxyHeader: fiber.HeaderXForwardedFor,
		ErrorHandler: func(c *fiber.Ctx, err error) error {
			code := fiber.StatusInternalServerError
			if e, ok := err.(*fiber.Error); ok {
				code = e.Code
			}

			log.Printf("[INTERNAL ERROR] %v\n", err)

			// Jangan bocorkan detail error internal ke klien.
			errMsg := "Terjadi kesalahan pada server."
			if code < fiber.StatusInternalServerError {
				errMsg = err.Error()
			}

			return c.Status(code).JSON(fiber.Map{
				"status":  "error",
				"message": errMsg,
			})
		},
	})

	app.Use(compress.New(compress.Config{
		Level: compress.LevelBestSpeed,
	}))

	middleware.SetAuthRedis(container.Redis)
	app.Use(middleware.CorsConfig(config.AllowedOrigins()))
	app.Use(middleware.CSRFProtect(config.AllowedOrigins(), config.AuthCookieName()))
	app.Use(middleware.RateLimiter(container.Redis))
	app.Use(middleware.RequestLogger())
	app.Use(middleware.AuditLogger(container.DB))

	app.Get("/health", func(c *fiber.Ctx) error {
		return c.SendString("Server is Running Success")
	})

	appRoutes.RegisterRoutes(app, container)

	if config.SwaggerEnabled() {
		app.Get("/swagger.yaml", func(c *fiber.Ctx) error {
			c.Set("Cache-Control", "no-store, no-cache, must-revalidate, proxy-revalidate")
			c.Set("Pragma", "no-cache")
			c.Set("Expires", "0")

			filePath := "./docs/swagger.yaml"
			if _, err := os.Stat(filePath); os.IsNotExist(err) {
				filePath = "../../docs/swagger.yaml"
			}
			return c.SendFile(filePath)
		})

		app.Use("/docs", adaptor.HTTPHandler(openapimiddleware.SwaggerUI(openapimiddleware.SwaggerUIOpts{
			BasePath: "/",
			Path:     "docs",
			SpecURL:  "/swagger.yaml",
			Title:    "Biro Jasa API Docs",
		}, nil)))
	}

	port := ":" + cfg.AppPort
	log.Printf("Server di jalankan di port %s...\n", cfg.AppPort)
	if err := app.Listen(port); err != nil {
		log.Fatalf("Error saat menjalankan Server: %v", err)
	}
}
