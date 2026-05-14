package api

import (
	"log"
	"omazon-vault-services/server/internal/api/file"

	"github.com/gin-gonic/gin"
)

var BootstrapToken string

func Router() *gin.Engine {
	r := gin.New()

	err := r.SetTrustedProxies(nil)
	if err != nil {
		log.Printf("Failed to set trusted proxies: %v", err)
	}

	r.Use(RedactedLoggerMiddleware())

	r.Use(gin.Recovery())

	// --- Public Routes
	r.GET("/health", getHealthData)
	r.GET("/auth/login", HandleLogin)
	r.GET("/auth/callback", HandleCallback)
	r.POST("/api/setup/admin", SetupAdminHandler)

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

	// Admin Routes
	adminRoutes := r.Group("/api/admin")
	adminRoutes.Use(AuthMiddleware(), AdminOnly())
	{
		adminRoutes.GET("/users", ListAllUsers)
		adminRoutes.DELETE("/users/:email", AdminDeleteUser)
		adminRoutes.GET("/users/:email", GetUserDetails)
		adminRoutes.DELETE("/users/:email/files/:file_id", AdminDeleteFile)
		adminRoutes.POST("/update-role", HandleUpdateRole)
	}

	// Auth / Session Management
	r.GET("/auth/role", HandleCheckRole)

	// Tenant Registration
	protected.POST("/register", HandleRegister)

	// Sync user keys
	protected.GET("/user/keys", HandleGetKeys)

	// File upload
	protected.POST("/files", file.UploadFile)

	// File listing
	protected.GET("/files", file.ListFiles)

	// Shared files listing (files others have shared with you)
	protected.GET("/files/shared", file.ListSharedFiles)

	// File versions listing
	protected.GET("/files/:id/versions", file.ListFileVersions)

	// File downloading
	protected.GET("/files/:id", RequireFilePermission("READ"), file.DownloadFile)

	// File downloading
	protected.DELETE("/files/:id", RequireFilePermission("OWNER"), file.DeleteFile)

	// Public Link File Metadata
	r.GET("/api/public-links/:id/metadata", file.GetPublicLinkMetadata)

	//Get public Key of a user
	protected.GET("/users/:email/public-key", file.GetPublicKeyByEmail)

	//Internal Link generating
	protected.POST("/share", file.HandleInternalShare)

	protected.POST("/public-links", file.HandlePublicShare)

	// Anonimous Links
	r.GET("/api/public-links/:id", file.DownloadPublicFile)

	return r
}
