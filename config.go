package main

import (
	"os"
)

type Config struct {
	Port        string
	BaseURL     string
	P12Path     string
	ProvPath    string
	P12Password string
	DataDir     string
}

func LoadConfig() *Config {
	return &Config{
		Port:        getEnv("PORT", "8080"),
		BaseURL:     getEnv("BASE_URL", "https://your-domain.com"),
		P12Path:     getEnv("P12_PATH", "/opt/ipa/certs/cert.p12"),
		ProvPath:    getEnv("PROV_PATH", "/opt/ipa/certs/profile.mobileprovision"),
		P12Password: os.Getenv("P12_PASSWORD"),
		DataDir:     getEnv("DATA_DIR", "/opt/ipa"),
	}
}

func getEnv(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		return value
	}
	return fallback
}
