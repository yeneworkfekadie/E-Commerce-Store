package config

import (
	"os"
	"strconv"
)

type Config struct {
	Port                string
	MongoURI            string
	MongoDB             string
	SessionSecret       string
	StripeSecretKey     string
	StripePublishable   string
	StripeWebhookSecret string
	UploadDir           string
	SMTPHost            string
	SMTPPort            string
	SMTPUser            string
	SMTPPass            string
	MailFrom            string
	AppURL              string
	CartReminderHours   int
	RedisURL            string
}

func Load() Config {
	return Config{
		Port:                getenv("PORT", "8080"),
		MongoURI:            getenv("MONGO_URI", "mongodb://localhost:27017"),
		MongoDB:             getenv("MONGO_DB", "ecommerce"),
		SessionSecret:       getenv("SESSION_SECRET", "dev-secret-change-me"),
		StripeSecretKey:     os.Getenv("STRIPE_SECRET_KEY"),
		StripePublishable:   os.Getenv("STRIPE_PUBLISHABLE_KEY"),
		StripeWebhookSecret: os.Getenv("STRIPE_WEBHOOK_SECRET"),
		UploadDir:           getenv("UPLOAD_DIR", "uploads"),
		SMTPHost:            os.Getenv("SMTP_HOST"),
		SMTPPort:            getenv("SMTP_PORT", "587"),
		SMTPUser:            os.Getenv("SMTP_USER"),
		SMTPPass:            os.Getenv("SMTP_PASS"),
		MailFrom:            getenv("MAIL_FROM", "shop@example.com"),
		AppURL:              getenv("APP_URL", "http://localhost:3000"),
		CartReminderHours:   getenvInt("CART_REMINDER_HOURS", 24),
		RedisURL:            os.Getenv("REDIS_URL"),
	}
}

func getenvInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func (c Config) StripeEnabled() bool {
	return c.StripeSecretKey != ""
}

func ParseCents(s string) int64 {
	f, _ := strconv.ParseFloat(s, 64)
	return int64(f * 100)
}
