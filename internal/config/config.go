package config

import (
	"os"
	"strconv"
	"strings"
)

type Config struct {
	DBUrl               string
	Port                string
	AccessSecret        string
	RefreshSecret       string
	IsProd              string
	ResendApiKey        string
	BrevoApiKey         string
	MekokoClientBaseURL string
	AppName             string
	AllowedOrigins      []string
	EmailSender         string
	CloudinaryCloudName string
	CloudinaryApiKey    string
	CloudinaryApiSecret string
	PaystackSecretKey   string
	PaystackBaseURL     string
	// ClientIPHeader names the header the hosting proxy sets to the real
	// client IP, for example CF-Connecting-IP behind Cloudflare. Empty means
	// gin's default (X-Forwarded-For), which clients can forge.
	ClientIPHeader string
}

func Load() Config {
	return Config{
		DBUrl:               getEnv("DB_URL", ""),
		Port:                getEnv("PORT", "8080"),
		AccessSecret:        getEnv("ACCESS_SECRET", ""),
		RefreshSecret:       getEnv("REFRESH_SECRET", ""),
		IsProd:              getEnv("IS_PROD", "false"),
		ResendApiKey:        getEnv("RESEND_API_KEY", ""),
		BrevoApiKey:         getEnv("BREVO_API_KEY", ""),
		MekokoClientBaseURL: getEnv("MEKOKO_CLIENT_BASE_URL", ""),
		AppName:             getEnv("APP_NAME", "Mekoko"),
		AllowedOrigins:      splitOrigins(getEnv("ALLOWED_ORIGIN", "http://localhost:3000")),
		EmailSender:         getEnv("EMAIL_SENDER", ""),
		CloudinaryCloudName: getEnv("CLOUDINARY_CLOUD_NAME", ""),
		CloudinaryApiKey:    getEnv("CLOUDINARY_API_KEY", ""),
		CloudinaryApiSecret: getEnv("CLOUDINARY_API_SECRET", ""),
		PaystackSecretKey:   getEnv("PAYSTACK_SECRET_KEY", ""),
		PaystackBaseURL:     getEnv("PAYSTACK_BASE_URL", "https://api.paystack.co"),
		ClientIPHeader:      getEnv("CLIENT_IP_HEADER", ""),
	}
}

func getEnv(key, fallback string) string {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}

	return value
}

func getEnvInt(key string, fallback int) int {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}

	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}

	return parsed
}

// splitOrigins reads ALLOWED_ORIGIN as a comma-separated list, e.g.
// "https://mekoko.ng,https://www.mekoko.ng,http://localhost:3000".
// Spaces and trailing slashes are trimmed: a browser's Origin header never
// ends in "/", so "https://mekoko.ng/" would never match.
func splitOrigins(raw string) []string {
	var origins []string
	for _, o := range strings.Split(raw, ",") {
		o = strings.TrimRight(strings.TrimSpace(o), "/")
		if o != "" {
			origins = append(origins, o)
		}
	}
	return origins
}
