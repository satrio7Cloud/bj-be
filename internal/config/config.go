package config

import (
	"log"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

type SQLServerConfig struct {
	Host     string
	Port     string
	User     string
	Password string
	Database string
}

type MinIOConfig struct {
	Endpoint   string
	AccessKey  string
	SecretKey  string
	BucketName string
	UseSSL     bool
}

type RedisConfig struct {
	Host     string
	Port     string
	Password string
}

type QrisConfig struct {
	StaticPayload string
}

type MidtransConfig struct {
	MerchantID string
	ClientKey  string
	ServerKey  string
	Env        string
}

type BiteshipConfig struct {
	APIKey            string
	BaseURL           string
	DefaultCouriers   string
	OriginPostalCode  string
	DefaultItemName   string
	DefaultItemWeight int
	DefaultItemValue  int
}

type OfficeConfig struct {
	Name             string
	Address          string
	PostalCode       string
	Phone            string
	ContactPerson    string
	OperationalHours string
}

type Config struct {
	AppHost          string
	AppPort          string
	NotificationCron string
	SQLServer        SQLServerConfig
	MinIO            MinIOConfig
	Redis            RedisConfig
	Qris             QrisConfig
	Midtrans         MidtransConfig
	Biteship         BiteshipConfig
	Office           OfficeConfig
}

func LoadConfig() *Config {
	// Mencoba memuat file .env dari beberapa kemungkinan lokasi (root atau dalam folder cmd)
	err := godotenv.Overload(".env")
	if err != nil {
		err = godotenv.Overload("../../.env")
	}
	if err != nil {
		log.Println("Peringatan: File .env tidak ditemukan, menggunakan nilai bawaan OS")
	}

	dbHost := os.Getenv("DB_HOST")
	if dbHost == "localhost" {
		dbHost = "127.0.0.1"
	}

	return &Config{
		AppHost:          os.Getenv("APP_HOST"),
		AppPort:          os.Getenv("APP_PORT"),
		NotificationCron: os.Getenv("CRON_SCHEDULE_NOTIFICATION"),
		SQLServer: SQLServerConfig{
			Host:     dbHost,
			Port:     os.Getenv("DB_PORT"),
			User:     os.Getenv("DB_USER"),
			Password: os.Getenv("DB_PASSWORD"),
			Database: os.Getenv("DB_NAME"),
		},
		MinIO: MinIOConfig{
			Endpoint:   os.Getenv("MINIO_ENDPOINT"),
			AccessKey:  os.Getenv("MINIO_ACCESS_KEY"),
			SecretKey:  os.Getenv("MINIO_SECRET_KEY"),
			BucketName: os.Getenv("MINIO_BUCKET_NAME"),
			UseSSL:     os.Getenv("MINIO_USE_SSL") == "true",
		},
		Redis: RedisConfig{
			Host:     os.Getenv("REDIS_HOST"),
			Port:     os.Getenv("REDIS_PORT"),
			Password: os.Getenv("REDIS_PASSWORD"),
		},
		Qris: QrisConfig{
			StaticPayload: os.Getenv("QRIS_STATIC_PAYLOAD"),
		},
		Midtrans: MidtransConfig{
			MerchantID: os.Getenv("MIDTRANS_MERCHANT_ID"),
			ClientKey:  os.Getenv("MIDTRANS_CLIENT_KEY"),
			ServerKey:  os.Getenv("MIDTRANS_SERVER_KEY"),
			Env:        os.Getenv("MIDTRANS_ENV"),
		},
		Biteship: BiteshipConfig{
			APIKey:            os.Getenv("BITESHIP_API_KEY"),
			BaseURL:           os.Getenv("BITESHIP_BASE_URL"),
			DefaultCouriers:   os.Getenv("BITESHIP_DEFAULT_COURIERS"),
			OriginPostalCode:  os.Getenv("BITESHIP_ORIGIN_POSTAL_CODE"),
			DefaultItemName:   getEnv("BITESHIP_DEFAULT_ITEM_NAME", "Dokumen Layanan Biro Jasa"),
			DefaultItemWeight: getEnvInt("BITESHIP_DEFAULT_ITEM_WEIGHT", 200),
			DefaultItemValue:  getEnvInt("BITESHIP_DEFAULT_ITEM_VALUE", 100000),
		},
		Office: OfficeConfig{
			Name:             os.Getenv("OFFICE_NAME"),
			Address:          os.Getenv("OFFICE_ADDRESS"),
			PostalCode:       os.Getenv("OFFICE_POSTAL_CODE"),
			Phone:            os.Getenv("OFFICE_PHONE"),
			ContactPerson:    os.Getenv("OFFICE_CONTACT_PERSON"),
			OperationalHours: os.Getenv("OFFICE_OPERATIONAL_HOURS"),
		},
	}
}

func getEnv(key, defaultVal string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return defaultVal
}

func getEnvInt(key string, defaultVal int) int {
	if val := os.Getenv(key); val != "" {
		if intVal, err := strconv.Atoi(val); err == nil {
			return intVal
		}
	}
	return defaultVal
}

func getEnvBool(key string, defaultVal bool) bool {
	val := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	if val == "" {
		return defaultVal
	}
	return val == "true" || val == "1" || val == "yes"
}

// AuthCookieName mengembalikan nama cookie HttpOnly untuk sesi admin.
func AuthCookieName() string {
	return getEnv("AUTH_COOKIE_NAME", "admin_token")
}

// AuthCookieSecure menentukan atribut Secure pada cookie sesi.
// Default: aktif saat APP_ENV=production.
func AuthCookieSecure() bool {
	if strings.TrimSpace(os.Getenv("COOKIE_SECURE")) == "" {
		return strings.EqualFold(strings.TrimSpace(os.Getenv("APP_ENV")), "production")
	}
	return getEnvBool("COOKIE_SECURE", false)
}

// JWTTTLHours mengembalikan masa berlaku JWT dalam jam (default 24 jam).
func JWTTTLHours() int {
	hours := getEnvInt("JWT_TTL_HOURS", 24)
	if hours <= 0 {
		return 24
	}
	return hours
}

// JWTSecret membaca secret JWT dari environment.
func JWTSecret() string {
	return os.Getenv("JWT_SECRET")
}

// AllowedOrigins mengembalikan daftar origin yang diizinkan untuk CORS/CSRF.
// Default: origin development Vite.
func AllowedOrigins() []string {
	raw := getEnv("CORS_ALLOWED_ORIGINS", "http://localhost:5174,http://127.0.0.1:5174")
	parts := strings.Split(raw, ",")
	origins := make([]string, 0, len(parts))
	for _, part := range parts {
		origin := strings.TrimRight(strings.TrimSpace(part), "/")
		if origin != "" {
			origins = append(origins, origin)
		}
	}
	return origins
}

// SwaggerEnabled menentukan apakah dokumentasi Swagger (/docs, /swagger.yaml) disajikan.
// Default: nonaktif saat APP_ENV=production, aktif di environment lain.
func SwaggerEnabled() bool {
	appEnv := strings.ToLower(strings.TrimSpace(os.Getenv("APP_ENV")))
	return getEnvBool("ENABLE_SWAGGER", appEnv != "production")
}
