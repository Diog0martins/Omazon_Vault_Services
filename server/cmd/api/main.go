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
	err = storage.InitMinIO(cfg.MinioEndpoint, cfg.MinioUser, cfg.MinioPassword, cfg.MinioUseSSL)
	if err != nil {
		log.Println("Cannot connect to MinIO:", err)
	} else {
		log.Println("[+] Connection established with MinIO")
	}

	// ---------------------------
	// Initialize OIDC (Google)
	// ---------------------------
	if cfg.GoogleClientID == "" || cfg.GoogleClientSecret == "" {
		log.Fatal("ERROR: Google OIDC credentials not found in .env")
	}

	err = api.InitOIDC(cfg.GoogleClientID, cfg.GoogleClientSecret, cfg.GoogleRedirectURL)
	if err != nil {
		log.Fatalf("Failed to initialize OIDC: %v", err)
	}

	// ---------------------------
	// Create Gin router
	// ---------------------------
	r := gin.Default()

	// Public endpoints
	r.GET("/health", api.GetHealthData)
	r.GET("/auth/login", api.HandleLogin)
	r.GET("/auth/callback", api.HandleCallback)

	// ---------------------------
	// Protected routes (require authentication)
	// ---------------------------
	protected := r.Group("/api")
	protected.Use(api.AuthMiddleware())

	protected.GET("/ping", func(c *gin.Context) {
		// Retrieve user email set by the middleware
		email, _ := c.Get("userEmail")

		c.JSON(200, gin.H{
			"message": "Welcome to the Omazon Vault Secure Storage!",
			"user":    email,
		})
	})

	// ---------------------------
	// Start HTTP server
	// ---------------------------
	if err := r.Run(":8080"); err != nil {
		panic("Failed to start server: " + err.Error())
	}
}
