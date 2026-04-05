package file

import (
	"log"
	"net/http"
	"omazon-vault-services/server/internal/database"
	"omazon-vault-services/server/internal/storage"

	"github.com/gin-gonic/gin"
)

// Dowload Files Response fields [Request can be added for future complexity]
type downloadFileResponse struct {
	File_Key      []byte    `json:"file_key"`
	Nonce         []byte    `json:"nonce"`
	File_metadata []byte    `json:"file_metadata"`
	File_data     file_data `json:"file_data"`
}

func DownloadFile(c *gin.Context) {
	file_id := c.Param("id")

	log.Println("Dowloading File ", file_id)

	// This should be fetched from someplace(JWT -> Postgres)
	owner_id := "1"

	postgresFile, err := database.GetFileByID(c, file_id, owner_id)

	if err != nil {
		log.Printf("Postgres error: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed fetching Postgres"})
		return
	}

	var fileData downloadFileResponse

	fileData.File_Key = postgresFile.EncryptedFileKey
	fileData.Nonce = postgresFile.Nonce
	fileData.File_metadata = postgresFile.EncryptedMetadata

	filename := owner_id + "/" + file_id

	fileContent, err := storage.GetObject(filename)

	fileData.File_data.Chunck_data = fileContent

	if err != nil {
		log.Printf("MinIO error: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed fetching MinIO"})
		return
	}

	c.JSON(http.StatusOK, fileData)

}
