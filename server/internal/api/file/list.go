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
	Nonce             []byte `json:"nonce"`
	EncryptedMetadata []byte `json:"encrypted_metadata"`
	CreatedAt         string `json:"created_at"`
}

func ListFiles(c *gin.Context) {
	log.Println("Listing Files")

	// This should be fetched from someplace(JWT -> Postgres)
	owner_id := "1"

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
			Nonce:             dbFile.Nonce,
			EncryptedMetadata: dbFile.EncryptedMetadata,
			CreatedAt:         dbFile.CreatedAt.Format(time.RFC3339),
		}
	}

	c.JSON(http.StatusOK, response)
}
