package file

import (
	"log"
	"net/http"
	"omazon-vault-services/server/internal/database"
	"omazon-vault-services/server/internal/storage"

	"github.com/gin-gonic/gin"
)

func DeleteFile(c *gin.Context) {
	fileID := c.Param("id")

	userEmail, exists := c.Get("userEmail")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Access denied: unauthenticated user"})
		return
	}

	ownerID, err := database.GetUserIDByEmail(c.Request.Context(), userEmail.(string))
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User not found"})
		return
	}

	_, err = database.GetFileByID(c.Request.Context(), fileID, ownerID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "File not found or unauthorized"})
		return
	}

	affectedIDs, err := database.GetAffectedFilesForDelete(c.Request.Context(), fileID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to verify versions"})
		return
	}

	for _, targetID := range affectedIDs {
		chunks, err := database.GetFileChunks(c.Request.Context(), targetID)
		if err == nil {
			for _, chunk := range chunks {
				err := storage.DeleteObject(string(chunk.MinioKey))
				if err != nil {
					log.Printf("Warning: Failed to delete chunk %s from MinIO: %v", chunk.MinioKey, err)
				}
			}
		}
	}

	err = database.DeleteFile(c.Request.Context(), fileID, ownerID)
	if err != nil {
		log.Printf("Error deleting file metadata: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to delete file records"})
		return
	}

	log.Printf("File %s successfully deleted by %s", fileID, userEmail)
	c.JSON(http.StatusOK, gin.H{"message": "File deleted successfully"})
}
