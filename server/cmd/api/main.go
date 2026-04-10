package main

import (
	"context"
	"log"
	"omazon-vault-services/server/internal/api"
	"omazon-vault-services/server/internal/config"
	"omazon-vault-services/server/internal/database"
	"omazon-vault-services/server/internal/storage"
)

func main() {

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
			// TEST!
			// TEST USER CREATION
			err = database.SaveUser(
				context.Background(),
				"google-oauth2|test-subject-123", // oidc_subject
				"test@test.com",                  // email
				"dummy_public_key",               // public_key
				"dummy_encrypted_private_key",    // encrypted_private_key
				"dummy_salt",                     // salt
			)
			if err != nil {
				log.Printf("Warning: failed to create testing user: %v", err)
			} else {
				log.Println("[+] Testing user (test@test.com) created in DB")
			}
		}
	}

	// ---------------------------
	// Initialize MinIO
	// ---------------------------
	err = storage.InitMinIO(cfg.MinioEndpoint, cfg.MinioUser, cfg.MinioPassword, cfg.MinioUseSSL)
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
