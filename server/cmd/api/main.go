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

	// Start server and verify MinIO and postgres instances

	//get credentials
	cfg := config.LoadConfig()

	// Establish postgres connection
	err := database.InitDB(cfg.DBConnString)
	if err != nil {
		log.Println("Cannot connect to postgres:", err)
	} else {
		log.Println("[+] Connection established with postgres")
	}

	// Establish minio connection
	err = storage.InitMinIO(cfg.MinioEndpoint, cfg.MinioUser, cfg.MinioPassword, cfg.MinioUseSSL)
	if err != nil {
		log.Println("Cannot connect to MinIO:", err)
	} else {
		log.Println("[+] Connection established with MinIO")
	}

	// Initialize OIDC with Google
	if cfg.GoogleClientID == "" || cfg.GoogleClientSecret == "" {
		log.Fatal("ERRO: Credenciais do Google OIDC não encontradas no .env")
	}
	err = api.InitOIDC(cfg.GoogleClientID, cfg.GoogleClientSecret, cfg.GoogleRedirectURL)
	if err != nil {
		log.Fatalf("Falha ao inicializar OIDC: %v", err)
	}

	// Create a Gin router + middleware
	r := gin.Default()

	// Health Endpoint
	r.GET("/health", api.GetHealthData)

	// Authentication Endpoints
	r.GET("/auth/login", api.HandleLogin)
	r.GET("/auth/callback", api.HandleCallback)

	// Start server on 0.0.0.0:8080
	if err := r.Run(":8080"); err != nil {
		panic("Failed to start server: " + err.Error())
	}
}
