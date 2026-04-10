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
	// IMPORTANT: Client sending JWT still not implemented or is having error
	//protected.Use(AuthMiddleware())

	// --- Authenticated Routes
	protected.GET("/ping", func(c *gin.Context) {
		email, _ := c.Get("userEmail")

		c.JSON(200, gin.H{
			"message": "Welcome to Omazon Safe Vault!",
			"user":    email,
		})
	})

	// File upload
	protected.POST("/files", file.UploadFile)

	// File listing
	protected.GET("/files", file.ListFiles)

	// File downloading
	protected.GET("/files/:id", file.DownloadFile)

	// File downloading
	protected.DELETE("/files/:id", file.DeleteFile)

	return r
}
