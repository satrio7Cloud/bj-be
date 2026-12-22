package middleware

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	auditEntity "bj/internal/domain/auditlog/entity"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	auditWriteTimeout = 2 * time.Second
	auditMaxPathLen   = 500
	auditMaxUALen     = 500
)

// auditSkipPrefixes adalah path statis/dokumentasi yang tidak pernah dicatat.
var auditSkipPrefixes = []string{"/docs", "/uploads"}

// auditSkipPaths adalah path kesehatan/artefak yang tidak pernah dicatat.
var auditSkipPaths = map[string]struct{}{
	"/health":       {},
	"/swagger.yaml": {},
}

// AuditLogger mencatat aktivitas selektif ke tabel audit_logs:
//   - Semua request mutasi: POST, PUT, PATCH, DELETE
//   - Request read-only (GET/HEAD/OPTIONS) hanya jika berakhir error (>=400)
//   - Path dokumentasi, static upload, dan health selalu diabaikan
//
// Penulisan DB dijalankan pada background goroutine dengan timeout 2 detik,
// sehingga tidak menambah latency respons dan aman terhadap pool koneksi.
func AuditLogger(db *gorm.DB) fiber.Handler {
	return func(c *fiber.Ctx) error {
		if db == nil {
			return c.Next()
		}

		start := time.Now()
		handlerErr := c.Next()

		method := c.Method()
		path := c.Path()
		status := c.Response().StatusCode()

		if shouldSkipAudit(method, path, status) {
			return handlerErr
		}

		entry := buildAuditEntry(c, method, path, status, time.Since(start))
		go persistAuditLog(db, entry)

		return handlerErr
	}
}

// shouldSkipAudit menentukan apakah request dikecualikan dari audit trail.
func shouldSkipAudit(method, path string, status int) bool {
	for _, prefix := range auditSkipPrefixes {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	if _, ok := auditSkipPaths[path]; ok {
		return true
	}

	// Request read-only hanya dicatat bila menghasilkan error.
	switch method {
	case fiber.MethodGet, fiber.MethodHead, fiber.MethodOptions:
		return status < fiber.StatusBadRequest
	}

	return false
}

// buildAuditEntry menyalin data request ke struct mandiri (aman dipakai setelah Ctx dilepas).
// Hanya path yang disimpan (tanpa query string) untuk menghindari kebocoran data sensitif.
func buildAuditEntry(c *fiber.Ctx, method, path string, status int, latency time.Duration) *auditEntity.AuditLog {
	return &auditEntity.AuditLog{
		ID:         uuid.New().String(),
		ActorID:    extractActorID(c),
		Method:     method,
		Endpoint:   truncateUTF8(path, auditMaxPathLen),
		StatusCode: status,
		LatencyMs:  latency.Milliseconds(),
		ClientIP:   truncateUTF8(c.IP(), 64),
		UserAgent:  truncateUTF8(c.Get(fiber.HeaderUserAgent), auditMaxUALen),
		CreatedAt:  time.Now(),
	}
}

// extractActorID mengambil admin_id dari context (di-set oleh middleware.Protected).
// Nilai diabaikan bila bukan UUID valid, agar insert ke kolom uniqueidentifier tidak gagal.
func extractActorID(c *fiber.Ctx) *string {
	v, ok := c.Locals("admin_id").(string)
	if !ok || v == "" {
		return nil
	}
	if _, err := uuid.Parse(v); err != nil {
		return nil
	}
	actor := v
	return &actor
}

// persistAuditLog menulis log di background; kegagalan tidak boleh mengganggu user.
func persistAuditLog(db *gorm.DB, entry *auditEntity.AuditLog) {
	defer func() {
		_ = recover() // pastikan panic di goroutine tidak menjatuhkan proses
	}()

	ctx, cancel := context.WithTimeout(context.Background(), auditWriteTimeout)
	defer cancel()

	_ = db.WithContext(ctx).Create(entry).Error
}

// truncateUTF8 memotong string pada batas rune terdekat agar tidak menghasilkan byte rusak.
func truncateUTF8(s string, max int) string {
	if len(s) <= max {
		return s
	}
	cut := max
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}
