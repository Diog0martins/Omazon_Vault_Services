package main

import (
	"log"
	"omazon-vault-services/server/internal/api"
	"omazon-vault-services/server/internal/config"
	"omazon-vault-services/server/internal/database"
	"omazon-vault-services/server/internal/storage"

	"github.com/gin-gonic/gin"
)

func main() {
	// ---------------------------
	// Initialize Security Logging
	// ---------------------------
	api.InitGlobalLogger()

	// Redirect Gin's default logger to our redacting logger
	gin.DefaultWriter = log.Writer()
	gin.DefaultErrorWriter = log.Writer()

	// Load configuration (environment variables, .env, etc.)
	cfg := config.LoadConfig()

	// ---------------------------
	// Initialize PostgreSQL
	// ---------------------------
	err := database.InitDB(cfg.DBConnString)
	if err != nil {
		log.Println("Cannot connect to PostgreSQL:", err)
	} else {
		log.Println("[+] Connection established with PostgreSQL")

		// Ensure database schema exists (tables, etc.)
		err = database.CreateSchema()
		if err != nil {
			log.Fatalf("Failed to create database schema: %v", err)
		} else {
			log.Println("[+] Database schema verified")
		}
	}

	// ---------------------------
	// Initialize MinIO
	// ---------------------------
	err = storage.InitMinIO(cfg.MinioEndpoint, cfg.MinioUser, cfg.MinioPassword, cfg.MinioUseSSL, cfg.MinioBucket)
	if err != nil {
		log.Println("Cannot connect to MinIO:", err)
	} else {
		log.Println("[+] Connection established with MinIO")
		storage.CreateBucket()
	}

	// ---------------------------
	// Initialize OIDC (Google)
	// ---------------------------
	if cfg.GoogleClientID == "" || cfg.GoogleClientSecret == "" {
		log.Fatal("ERROR: Google OIDC credentials not found in .env")
	}

	err = api.InitOIDC(cfg.GoogleClientID, cfg.GoogleClientSecret, cfg.GoogleRedirectURL)
	if err != nil {
		log.Fatalf("Fail initializing OIDC: %v", err)
	}

	// Create a Gin router + middleware
	r := api.Router()

	// Start server on 0.0.0.0:8080
	if err := r.Run(":8080"); err != nil {
		panic("Failed to start server: " + err.Error())
	}
}
