package main

import (
	"log"
	"omazon-vault-services/server/internal/api"
	"omazon-vault-services/server/internal/database"
	"omazon-vault-services/server/internal/storage"

	"github.com/gin-gonic/gin"
)

func main() {

	// Start server and verify MinIO and postgres instances

	// Establish postgres connection
	postgres_cmd := "postgres://admin:SuperSecretPassword123@localhost:5432/storage_metadata"

	err := database.InitDB(postgres_cmd)
	if err != nil {
		log.Println("Cannot connect to postgres:", err)
	} else {
		log.Println("[+] Connection established with postgres")
	}

	// Establish minio connection
	endpoint := "localhost:9000"
	id := "admin"
	key := "SuperSecretPassword123"
	ssl := false

	err = storage.InitMinIO(endpoint, id, key, ssl)
	if err != nil {
		log.Println("Cannot connect to MinIO:", err)
	} else {
		log.Println("[+] Connection established with MinIO")
	}
	// TAKE OUT HARDCODED CREDS

	// Create a Gin router + middleware
	r := gin.Default()

	// Health Endpoint
	r.GET("/health", api.GetHealthData)

	// Start server on 0.0.0.0:8080
	r.Run()
}
