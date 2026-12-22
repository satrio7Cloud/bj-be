package middleware

import (
	"net/url"
	"strings"

	"bj/internal/constants"

	"github.com/gofiber/fiber/v2"
)

// CSRFProtect melindungi request mutasi yang membawa cookie sesi (ambient auth).
// Request dianggap sah jika Origin/Referer cocok dengan daftar origin yang
// diizinkan atau same-origin dengan Host request. Request tanpa cookie sesi
// (mis. endpoint publik / webhook) tidak terkena aturan ini.
func CSRFProtect(allowedOrigins []string, cookieName string) fiber.Handler {
	allowed := make(map[string]struct{}, len(allowedOrigins))
	for _, origin := range allowedOrigins {
		normalized := strings.ToLower(strings.TrimRight(strings.TrimSpace(origin), "/"))
		if normalized != "" {
			allowed[normalized] = struct{}{}
		}
	}

	return func(c *fiber.Ctx) error {
		switch c.Method() {
		case fiber.MethodGet, fiber.MethodHead, fiber.MethodOptions:
			return c.Next()
		}

		// Tidak ada cookie sesi -> tidak ada ambient credential yang perlu dilindungi.
		if strings.TrimSpace(c.Cookies(cookieName)) == "" {
			return c.Next()
		}

		origin := strings.TrimSpace(c.Get("Origin"))
		if origin == "" {
			if referer := strings.TrimSpace(c.Get("Referer")); referer != "" {
				if parsed, err := url.Parse(referer); err == nil && parsed.Scheme != "" && parsed.Host != "" {
					origin = parsed.Scheme + "://" + parsed.Host
				}
			}
		}

		if origin == "" {
			return csrfRejected(c)
		}

		normalizedOrigin := strings.ToLower(strings.TrimRight(origin, "/"))
		if _, ok := allowed[normalizedOrigin]; ok {
			return c.Next()
		}

		proto := strings.TrimSpace(c.Get("X-Forwarded-Proto"))
		if proto == "" {
			proto = c.Protocol()
		}
		host := strings.TrimSpace(c.Get("Host"))
		if host != "" && normalizedOrigin == strings.ToLower(proto+"://"+host) {
			return c.Next()
		}

		return csrfRejected(c)
	}
}

func csrfRejected(c *fiber.Ctx) error {
	return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
		"status":  constants.StatusError,
		"message": "Permintaan ditolak: origin tidak diizinkan",
	})
}
