package config

import (
	"log"
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	DBConnString       string
	MinioEndpoint      string
	MinioUser          string
	MinioPassword      string
	MinioUseSSL        bool
	MinioBucket        string
	GoogleClientID     string
	GoogleClientSecret string
	GoogleRedirectURL  string
}

func LoadConfig() *Config {

	// Try to load the .env file if existing
	err := godotenv.Load(".env")
	if err != nil {
		log.Println(".env file not found[Searching for Env. Variables in system]")
	}

	// Get postgres components
	dbHost := getEnv("DB_HOST", "localhost")
	dbPort := getEnv("DB_PORT", "5432")
	dbUser := getEnv("DB_USER", "admin")
	dbPass := getEnv("DB_PASSWORD", "secret")
	dbName := getEnv("DB_NAME", "storage_metadata")

	postgres_cmd := "postgres://" + dbUser + ":" + dbPass + "@" + dbHost + ":" + dbPort + "/" + dbName + "?sslmode=disable"

	// Convert a string that should be bool
	sslStr := getEnv("MINIO_USE_SSL", "false")
	useSSL := false
	if sslStr == "true" {
		useSSL = true
	}

	// Return all the information fetched from .env
	return &Config{
		DBConnString:       postgres_cmd,
		MinioEndpoint:      getEnv("MINIO_ENDPOINT", "localhost:9000"),
		MinioUser:          getEnv("MINIO_USER", "admin"),
		MinioPassword:      getEnv("MINIO_PASSWORD", "secret"),
		MinioUseSSL:        useSSL,
		MinioBucket:        getEnv("MINIO_BUCKET", "default-bucket"),
		GoogleClientID:     getEnv("GOOGLE_CLIENT_ID", ""),
		GoogleClientSecret: getEnv("GOOGLE_CLIENT_SECRET", ""),
		GoogleRedirectURL:  getEnv("GOOGLE_REDIRECT_URL", "http://localhost:8080/auth/callback"),
	}
}

func getEnv(key, fallback string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return fallback
}
