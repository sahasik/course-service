// course-service/config/config.go - Configuration Management
package config

import (
	"log"
	"os"
	"strconv"
	"time"
)

type Config struct {
	// Server Configuration
	Port    string
	GinMode string

	// Database Configuration
	Database DatabaseConfig

	// Auth Service Configuration
	AuthService AuthServiceConfig

	// Service Information
	ServiceName string
	Version     string
}

type DatabaseConfig struct {
	Host     string
	Port     string
	User     string
	Password string
	Name     string
	SSLMode  string
}

type AuthServiceConfig struct {
	URL     string
	Timeout time.Duration
}

// Load loads configuration from environment variables
func Load() *Config {
	return &Config{
		Port:    getEnv("PORT", "8082"),
		GinMode: getEnv("GIN_MODE", "debug"),
		Database: DatabaseConfig{
			Host:     getEnv("DB_HOST", "localhost"),
			Port:     getEnv("DB_PORT", "5432"),
			User:     getEnv("DB_USER", "postgres"),
			Password: getEnv("DB_PASSWORD", "postgres"),
			Name:     getEnv("DB_NAME", "nodiviti"),
			SSLMode:  getEnv("DB_SSLMODE", "disable"),
		},
		AuthService: AuthServiceConfig{
			URL:     getEnv("AUTH_SERVICE_URL", "http://localhost:8080"),
			Timeout: getEnvDuration("AUTH_SERVICE_TIMEOUT", "5s"),
		},
		ServiceName: getEnv("SERVICE_NAME", "course-service"),
		Version:     getEnv("SERVICE_VERSION", "1.0.0"),
	}
}

// getEnv gets environment variable with fallback
func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

// getEnvInt gets environment variable as int with fallback
func getEnvInt(key string, fallback int) int {
	if value := os.Getenv(key); value != "" {
		if intValue, err := strconv.Atoi(value); err == nil {
			return intValue
		}
		log.Printf("Warning: Invalid integer value for %s: %s, using fallback: %d", key, value, fallback)
	}
	return fallback
}

// getEnvDuration gets environment variable as duration with fallback
func getEnvDuration(key string, fallback string) time.Duration {
	value := getEnv(key, fallback)
	duration, err := time.ParseDuration(value)
	if err != nil {
		log.Printf("Warning: Invalid duration value for %s: %s, using fallback: %s", key, value, fallback)
		duration, _ = time.ParseDuration(fallback)
	}
	return duration
}
