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

	// Create a Gin router + middleware
	r := gin.Default()

	// Health Endpoint
	r.GET("/health", api.GetHealthData)

	// Start server on 0.0.0.0:8080
	if err := r.Run(); err != nil {
		// Catch server not running error
		panic("Failed to start server: " + err.Error())
	}
}
