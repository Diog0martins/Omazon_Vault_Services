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
		c.JSON(http.StatusForbidden, gin.H{"error": "The system has already been initialized."})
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

	_, errFind := database.GetUserIDByEmail(ctx, req.Email)
	if errFind != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "User not found."})
		return
	}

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

func AdminDeleteFile(c *gin.Context) {
	targetEmail := c.Param("email")
	fileID := c.Param("file_id")
	reason := c.Query("reason")
	adminID := c.GetString("user_id")

	if reason == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Justification is mandatory."})
		return
	}

	ctx := c.Request.Context()

	targetUser, err := database.GetUserIDByEmail(ctx, targetEmail)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "User Not Found."})
		return
	}

	_, err = database.GetFileByID(c.Request.Context(), fileID, targetUser)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "File not found or unauthorized"})
		return
	}

	affectedIDs, err := database.GetAffectedFilesForDelete(ctx, fileID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to calculate deletion scope"})
		return
	}

	for _, targetID := range affectedIDs {
		chunks, err := database.GetFileChunks(ctx, targetID)
		if err == nil {
			for _, chunk := range chunks {
				err := storage.DeleteObject(string(chunk.MinioKey))
				if err != nil {
					log.Printf("Warning: Failed to delete chunk %s from MinIO: %v", chunk.MinioKey, err)
				}
			}
		}
	}

	err = database.DeleteFile(c.Request.Context(), fileID, targetUser)
	if err != nil {
		log.Printf("Error deleting file metadata: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to delete file records"})
		return
	}

	actionDesc := "DELETE_FILE_" + fileID
	database.LogAdminAction(ctx, adminID, targetEmail, actionDesc, reason)

	c.JSON(http.StatusOK, gin.H{"message": "File Deleted successfully ."})
}

func AdminDeleteUser(c *gin.Context) {
	targetEmail := c.Param("email")
	reason := c.Query("reason")
	adminID := c.GetString("user_id")
	adminEmail, _ := c.Get("userEmail")

	if reason == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Justification is mandatory."})
		return
	}

	if targetEmail == adminEmail.(string) {
		c.JSON(http.StatusForbidden, gin.H{"error": "You cannot delete your own admin account."})
		return
	}

	ctx := c.Request.Context()

	targetUserID, err := database.GetUserIDByEmail(ctx, targetEmail)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "User Not Found."})
		return
	}

	err = storage.DeleteUserFolder(targetUserID)
	if err != nil {
		log.Printf("Aviso: Fail deleting MinIo of user %s: %v", targetEmail, err)
	}

	err = database.DeleteUserCompletely(ctx, targetUserID)
	if err != nil {
		log.Printf("DB error deleting user: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to delete user from database."})
		return
	}

	actionDesc := "DELETE_USER_" + targetEmail
	database.LogAdminAction(ctx, adminID, targetEmail, actionDesc, reason)

	c.JSON(http.StatusOK, gin.H{"message": "User and all their files deleted successfully."})
}

func HandleUpdateRole(c *gin.Context) {
	var req struct {
		TargetEmail string `json:"email" binding:"required"`
		NewRole     string `json:"role" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid payload"})
		return
	}

	adminEmail, _ := c.Get("userEmail")
	if adminEmail == req.TargetEmail && req.NewRole != "admin" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "You cannot demote yourself!"})
		return
	}

	err := database.UpdateUserRole(c.Request.Context(), req.TargetEmail, req.NewRole)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update role"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "User " + req.TargetEmail + " is now " + req.NewRole})
}
