package api

import (
	"omazon-vault-services/server/internal/api/file"

	"github.com/gin-gonic/gin"
)

func Router() *gin.Engine {
	r := gin.Default()

	// --- Public Routes
	r.GET("/health", getHealthData)
	r.GET("/auth/login", HandleLogin)
	r.GET("/auth/callback", HandleCallback)

	protected := r.Group("/api")

	protected.Use(AuthMiddleware())

	// --- Authenticated Routes
	protected.GET("/ping", func(c *gin.Context) {
		email, _ := c.Get("userEmail")

		c.JSON(200, gin.H{
			"message": "Welcome to Omazon Safe Vault!",
			"user":    email,
		})
	})

	// Tenant Registration
	protected.POST("/register", HandleRegister)

	// File upload
	protected.POST("/files", file.UploadFile)

	// File listing
	protected.GET("/files", file.ListFiles)

	// File downloading
	protected.GET("/files/:id", file.DownloadFile)

	// File downloading
	protected.DELETE("/files/:id", file.DeleteFile)

	//Get public Key of a user
	protected.GET("/users/:email/public-key", file.GetPublicKeyByEmail)

	//Internal Link generating
	protected.POST("/share", file.HandleInternalShare)

	protected.POST("/public-links", file.HandlePublicShare)

	// Anonimous Links
	r.GET("/api/public-links/:id", file.DownloadPublicFile)

	return r
}
