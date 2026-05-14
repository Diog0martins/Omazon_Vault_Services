package file

import (
	"log"
	"net/http"
	"omazon-vault-services/server/internal/database"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
)

// List Files Response fields [Request can be added for future complexity]
type listFileResponse map[string]FileInfo

type FileInfo struct {
	ID                string  `json:"id"`
	ParentID          *string `json:"parent_id"`
	Version           int     `json:"version"`
	EncryptedMetadata []byte  `json:"encrypted_metadata"`
	Metadata_nonce    []byte  `json:"metadata_nonce"`
	FileKey           []byte  `json:"file_key"`
	File_key_nonce    []byte  `json:"file_key_nonce"`
	CreatedAt         string  `json:"created_at"`
}

func ListFiles(c *gin.Context) {
	log.Println("Listing Files...")

	userEmail, exists := c.Get("userEmail")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Access denied"})
		return
	}

	ownerID, err := database.GetUserIDByEmail(c.Request.Context(), userEmail.(string))
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User not found"})
		return
	}

	limitStr := c.DefaultQuery("limit", "50")
	offsetStr := c.DefaultQuery("offset", "0")

	limit, err := strconv.Atoi(limitStr)
	if err != nil || limit <= 0 || limit > 500 {
		limit = 50
	}

	offset, err := strconv.Atoi(offsetStr)
	if err != nil || offset < 0 {
		offset = 0
	}

	dbFiles, err := database.GetAllUserFiles(c.Request.Context(), ownerID, limit, offset)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed fetching files"})
		return
	}

	response := make(map[string]FileInfo)
	for _, dbFile := range dbFiles {
		response[dbFile.ID] = FileInfo{
			ID:                dbFile.ID,
			ParentID:          dbFile.ParentID,
			Version:           dbFile.Version,
			FileKey:           dbFile.EncryptedFileKey,
			Metadata_nonce:    dbFile.Metadata_nonce,
			File_key_nonce:    dbFile.File_key_nonce,
			EncryptedMetadata: dbFile.EncryptedMetadata,
			CreatedAt:         dbFile.CreatedAt.Format(time.RFC3339),
		}
	}

	c.JSON(http.StatusOK, response)
}

func ListFileVersions(c *gin.Context) {
	fileID := c.Param("id")
	userEmail, exists := c.Get("userEmail")

	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Access denied"})
		return
	}

	ownerID, err := database.GetUserIDByEmail(c.Request.Context(), userEmail.(string))
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User not found"})
		return
	}

	dbVersions, err := database.GetFileVersions(c.Request.Context(), fileID, ownerID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed fetching file history"})
		return
	}

	if len(dbVersions) == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "No history found or access denied"})
		return
	}

	response := make(map[string]any)
	for _, dbFile := range dbVersions {
		response[dbFile.ID] = map[string]any{
			"version":            dbFile.Version,
			"encrypted_metadata": dbFile.EncryptedMetadata,
			"metadata_nonce":     dbFile.Metadata_nonce,
			"file_key":           dbFile.EncryptedFileKey,
			"file_key_nonce":     dbFile.File_key_nonce,
			"created_at":         dbFile.CreatedAt.Format(time.RFC3339),
		}
	}

	c.JSON(http.StatusOK, response)
}

func ListSharedFiles(c *gin.Context) {
	log.Println("Listing shared files...")

	userEmail, exists := c.Get("userEmail")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Access denied"})
		return
	}

	requesterID, err := database.GetUserIDByEmail(c.Request.Context(), userEmail.(string))
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User not found"})
		return
	}

	dbFiles, err := database.GetSharedFilesForUser(c.Request.Context(), requesterID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed fetching shared files"})
		return
	}

	response := make(map[string]interface{})
	for _, dbFile := range dbFiles {
		response[dbFile.ID] = gin.H{
			"id":                 dbFile.ID,
			"version":            dbFile.Version,
			"encrypted_metadata": dbFile.EncryptedMetadata,
			"metadata_nonce":     dbFile.Metadata_nonce,
			"file_key":           dbFile.SharedEncryptedFileKey,
			"file_key_nonce":     dbFile.SharedFileKeyNonce,
			"created_at":         dbFile.CreatedAt.Format(time.RFC3339),
			"owner_email":        dbFile.OwnerEmail,
		}
	}

	c.JSON(http.StatusOK, response)
}
