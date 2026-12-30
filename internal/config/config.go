package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Port            string
	DatabaseURL     string
	GinMode         string
	MetricsInterval time.Duration

	// Notifikasi opsional: kosong berarti kanal tersebut nonaktif, server tetap boot.
	TelegramBotToken string
	TelegramChatID   string
	SMTPHost         string
	SMTPPort         string
	SMTPUsername     string
	SMTPPassword     string
	SMTPFrom         string
	SMTPTo           []string
}

func Load() (Config, error) {
	cfg := Config{
		Port:        fromEnv("PORT", "8090"),
		DatabaseURL: fromEnv("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/go_template?sslmode=disable"),
		GinMode:     fromEnv("GIN_MODE", "debug"),

		TelegramBotToken: fromEnv("TELEGRAM_BOT_TOKEN", ""),
		TelegramChatID:   fromEnv("TELEGRAM_CHAT_ID", ""),
		SMTPHost:         fromEnv("SMTP_HOST", ""),
		SMTPPort:         fromEnv("SMTP_PORT", "587"),
		SMTPUsername:     fromEnv("SMTP_USERNAME", ""),
		SMTPPassword:     fromEnv("SMTP_PASSWORD", ""),
		SMTPFrom:         fromEnv("SMTP_FROM", ""),
		SMTPTo:           splitList(fromEnv("SMTP_TO", "")),
	}

	if cfg.Port == "" || cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("PORT and DATABASE_URL must not be empty")
	}
	switch cfg.GinMode {
	case "debug", "release", "test":
	default:
		return Config{}, fmt.Errorf("invalid GIN_MODE %q", cfg.GinMode)
	}
	if _, err := strconv.Atoi(cfg.SMTPPort); err != nil {
		return Config{}, fmt.Errorf("invalid SMTP_PORT %q", cfg.SMTPPort)
	}
	interval, err := time.ParseDuration(fromEnv("METRICS_INTERVAL", "5s"))
	if err != nil || interval < time.Second {
		return Config{}, fmt.Errorf("invalid METRICS_INTERVAL %q", fromEnv("METRICS_INTERVAL", "5s"))
	}
	cfg.MetricsInterval = interval
	return cfg, nil
}

func fromEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func splitList(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
