package main

import (
	"log"
	"omazon-vault-services/server/internal/api"
	"omazon-vault-services/server/internal/config"
	"omazon-vault-services/server/internal/database"
	"omazon-vault-services/server/internal/storage"
)

func main() {

	// Start server and verify MinIO and postgres instances

	//get credentials
	cfg := config.LoadConfig()

	// Establish postgres connection
	err := database.InitDB(cfg.DBConnString)
	if err != nil {
		log.Println("Cannot connect to postgres:", err)
	} else {
		log.Println("[+] Connection established with postgres")
		err = database.CreateSchema()
		if err != nil {
			log.Fatalf("Fail creating BD schema: %v", err)
		} else {
			log.Println("[+] Database schema verified")
			// TEST!
			database.SaveUser("test@test.com", "Test User")
		}
	}

	// Establish minio connection
	err = storage.InitMinIO(cfg.MinioEndpoint, cfg.MinioUser, cfg.MinioPassword, cfg.MinioUseSSL)
	if err != nil {
		log.Println("Cannot connect to MinIO:", err)
	} else {
		log.Println("[+] Connection established with MinIO")
		storage.CreateBucket()
	}

	// Initialize OIDC with Google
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
