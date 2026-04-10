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
	FileKey           []byte `json:"file_key"`
	Metadata_nonce    []byte `json:"metadata_nonce"`
	File_key_nonce    []byte `json:"file_key_nonce"`
	EncryptedMetadata []byte `json:"encrypted_metadata"`
	CreatedAt         string `json:"created_at"`
}

func ListFiles(c *gin.Context) {
	log.Println("Listing Files")

	userEmail, exists := c.Get("userEmail")

	//SHOULD BE UNCOMMENTED
	/* 	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Not Authenticated"})
		return
	} */

	//ONLY BECAUSE THERE IS NO REGISTER FOR NOW
	if !exists {
		userEmail = "test@test.com"
	}

	owner_id, err := database.GetUserIDByEmail(c.Request.Context(), userEmail.(string))
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User not found"})
		return
	}

	filesMetadata, err := database.GetAllUserFiles(c.Request.Context(), owner_id)
	if err != nil {
		log.Printf("Error in database: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed fetching from Postgres"})
		return
	}

	response := make(listFileResponse)

	for _, dbFile := range filesMetadata {
		response[dbFile.ID] = FileInfo{
			FileKey:           dbFile.EncryptedFileKey,
			Metadata_nonce:    dbFile.Metadata_nonce,
			File_key_nonce:    dbFile.File_key_nonce,
			EncryptedMetadata: dbFile.EncryptedMetadata,
			CreatedAt:         dbFile.CreatedAt.Format(time.RFC3339),
		}
	}

	c.JSON(http.StatusOK, response)
}
