package api

import (
	"log"
	"net/http"
	"omazon-vault-services/server/internal/database"
	"omazon-vault-services/server/internal/storage"

	"github.com/gin-gonic/gin"
)

type SetupAdminRequest struct {
	Email          string `json:"email" binding:"required"`
	BootstrapToken string `json:"bootstrap_token" binding:"required"`
}

func SetupAdminHandler(c *gin.Context) {

	if BootstrapToken == "" {
		c.JSON(http.StatusForbidden, gin.H{"error": "O sistema já foi inicializado. Registo bloqueado."})
		return
	}

	var req SetupAdminRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid Data " + err.Error()})
		return
	}

	if req.BootstrapToken != BootstrapToken {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid Token"})
		return
	}
	ctx := c.Request.Context()

	err := database.CreateFirstAdmin(ctx, req.Email)

	if err != nil {
		log.Printf("DB Error: %v\n", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error saving the data"})
		return
	}

	BootstrapToken = ""
	log.Printf("Token destroyed")

	c.String(http.StatusCreated, "Admin created with success")
}

func ListAllUsers(c *gin.Context) {

	ctx := c.Request.Context()

	users, err := database.GetAllUsersMetadata(ctx)
	if err != nil {
		c.JSON(500, gin.H{"error": "Error listing users"})
		return
	}

	c.JSON(200, users)
}

func GetUserDetails(c *gin.Context) {
	targetEmail := c.Param("email")
	adminID := c.GetString("user_id")
	reason := c.Query("reason")

	if reason == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Justificação de auditoria é obrigatória."})
		return
	}

	ctx := c.Request.Context()

	err := database.LogAdminAction(ctx, adminID, targetEmail, "INSPECT_ACCOUNT", reason)
	if err != nil {
		log.Printf("Erro ao gravar auditoria: %v", err)
	}

	userDetails, err := database.GetUserMetadataByEmail(ctx, targetEmail)
	if err != nil {

		c.JSON(http.StatusInternalServerError, gin.H{"error": "DB Error: " + err.Error()})
		return
	}

	var totalSize int64 = 0

	for i, f := range userDetails.Files {

		size, err := storage.GetObjectSize(userDetails.ID, f.ID)

		if err == nil {
			totalSize += size
			userDetails.Files[i].Size = size
		} else {
			log.Printf("warning: Fail reading file size %s/%s: %v", userDetails.ID, f.ID, err)
			userDetails.Files[i].Size = 0
		}
	}

	userDetails.TotalSizeBytes = totalSize

	c.JSON(http.StatusOK, userDetails)
}
