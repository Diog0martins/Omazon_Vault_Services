package file

import (
	"log"
	"net/http"
	"omazon-vault-services/server/internal/database"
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
	log.Println("Listing Files")

	userEmail, exists := c.Get("userEmail")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Access denied: unauthenticated user"})
		return
	}

	requester_id, err := database.GetUserIDByEmail(c.Request.Context(), userEmail.(string))
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User not found"})
		return
	}
	ownedFiles, err := database.GetAllUserFiles(c.Request.Context(), requester_id)
	if err != nil {
		log.Printf("Error fetching owned files: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Database error"})
		return
	}

	sharedFiles, err := database.GetAllSharedWithMe(c.Request.Context(), requester_id)
	if err != nil {
		log.Printf("Error fetching shared files: %v", err)

	}

	/*filesMetadata, err := database.GetAllUserFiles(c.Request.Context(), requester_id)
	if err != nil {
		log.Printf("Error in database: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed fetching from Postgres"})
		return
	}*/

	response := make(map[string]FileInfo)
	for _, dbFile := range ownedFiles {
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

	for _, dbFile := range sharedFiles {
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
