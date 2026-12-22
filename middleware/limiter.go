package middleware

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/redis/go-redis/v9"
)

const (
	apiRateLimitMax   int64 = 300 // per menit per IP
	loginRateLimitMax int64 = 10  // per menit per IP
	rateLimitWindow         = time.Minute
)

type rateRule struct {
	prefix string
	max    int64
}

type localWindowCounter struct {
	bucket int64
	count  int64
}

type localRateLimiter struct {
	mu      sync.Mutex
	entries map[string]*localWindowCounter
}

func newLocalRateLimiter() *localRateLimiter {
	return &localRateLimiter{entries: make(map[string]*localWindowCounter)}
}

func (l *localRateLimiter) allow(key string, max int64, bucket int64) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	// Bersihkan entri bucket lama sesekali agar map tidak tumbuh tanpa batas.
	if len(l.entries) > 10000 {
		for k, v := range l.entries {
			if v.bucket != bucket {
				delete(l.entries, k)
			}
		}
	}

	entry, ok := l.entries[key]
	if !ok || entry.bucket != bucket {
		l.entries[key] = &localWindowCounter{bucket: bucket, count: 1}
		return true
	}
	entry.count++
	return entry.count <= max
}

// RateLimiter membatasi request per IP per menit. Menggunakan Redis agar
// sinkron antar-instance; jika Redis tidak tersedia, fallback ke memori lokal.
// Endpoint login admin mendapat batas lebih ketat.
func RateLimiter(redisClient *redis.Client) fiber.Handler {
	local := newLocalRateLimiter()

	return func(c *fiber.Ctx) error {
		if shouldSkipRateLimit(c) {
			return c.Next()
		}

		rule := rateRule{prefix: "api", max: apiRateLimitMax}
		path := strings.ToLower(strings.TrimRight(c.Path(), "/"))
		if strings.HasSuffix(path, "/admins/login") {
			rule = rateRule{prefix: "login", max: loginRateLimitMax}
		}

		now := time.Now()
		windowSec := int64(rateLimitWindow.Seconds())
		bucket := now.Unix() / windowSec
		retryAfter := time.Duration((bucket+1)*windowSec-now.Unix()) * time.Second

		allowed := allowWithRedis(redisClient, local, rule, c.IP(), bucket)
		if !allowed {
			c.Set("Retry-After", strconv.Itoa(int(retryAfter.Seconds())))
			return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{
				"status":  "error",
				"message": "Terlalu banyak permintaan. Silakan coba beberapa saat lagi.",
			})
		}

		return c.Next()
	}
}

func allowWithRedis(redisClient *redis.Client, local *localRateLimiter, rule rateRule, ip string, bucket int64) bool {
	key := fmt.Sprintf("ratelimit:%s:%s:%d", rule.prefix, ip, bucket)

	if redisClient != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		defer cancel()

		count, err := redisClient.Incr(ctx, key).Result()
		if err == nil {
			if count == 1 {
				redisClient.Expire(ctx, key, rateLimitWindow+time.Second)
			}
			return count <= rule.max
		}
	}

	return local.allow(rule.prefix+":"+ip, rule.max, bucket)
}

func shouldSkipRateLimit(c *fiber.Ctx) bool {
	if c.Method() == fiber.MethodOptions {
		return true
	}
	path := c.Path()
	return path == "/health" ||
		strings.HasPrefix(path, "/docs") ||
		path == "/swagger.yaml" ||
		strings.HasPrefix(path, "/uploads") ||
		path == "/api/v1/invoices/midtrans-callback" ||
		path == "/api/v1/payment/webhook"
}
