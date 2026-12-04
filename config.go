package main

import (
	"os"
	"strconv"
	"sync"
	"time"
)

type Config struct {
	Port          string
	BaseURL       string
	P12Path       string
	ProvPath      string
	P12Password   string
	DataDir       string
	AuthToken     string
	MaxUploadSize int64
	JobTimeout    time.Duration
	Retention     time.Duration
	QueueSize     int
	Workers       int
	MaxJobs       int
	CertMu        sync.RWMutex
}

func LoadConfig() *Config {
	return &Config{
		Port:          getEnv("PORT", "8080"),
		BaseURL:       getEnv("BASE_URL", "https://your-domain.com"),
		P12Path:       getEnv("P12_PATH", "/opt/ipa/certs/cert.p12"),
		ProvPath:      getEnv("PROV_PATH", "/opt/ipa/certs/profile.mobileprovision"),
		P12Password:   os.Getenv("P12_PASSWORD"),
		DataDir:       getEnv("DATA_DIR", "/opt/ipa"),
		AuthToken:     os.Getenv("AUTH_TOKEN"),
		MaxUploadSize: getEnvInt64("MAX_UPLOAD_SIZE", 500<<20),
		JobTimeout:    getEnvDuration("JOB_TIMEOUT", 20*time.Minute),
		Retention:     getEnvDuration("RETENTION", 24*time.Hour),
		QueueSize:     int(getEnvInt64("QUEUE_SIZE", 100)),
		Workers:       int(getEnvInt64("WORKERS", 2)),
		MaxJobs:       int(getEnvInt64("MAX_JOBS", 1000)),
	}
}

func getEnv(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok && value != "" {
		return value
	}
	return fallback
}

func getEnvInt64(key string, fallback int64) int64 {
	value, err := strconv.ParseInt(os.Getenv(key), 10, 64)
	if err != nil || value <= 0 {
		return fallback
	}
	return value
}

func getEnvDuration(key string, fallback time.Duration) time.Duration {
	value, err := time.ParseDuration(os.Getenv(key))
	if err != nil || value <= 0 {
		return fallback
	}
	return value
}
