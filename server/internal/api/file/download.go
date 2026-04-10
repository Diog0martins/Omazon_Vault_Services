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
	File_Key       []byte      `json:"file_key"`
	Metadata_nonce []byte      `json:"metadata_nonce"`
	File_key_nonce []byte      `json:"file_key_nonce"`
	File_metadata  []byte      `json:"encrypted_metadata"`
	File_data      []file_data `json:"file_data"`
}

func DownloadFile(c *gin.Context) {
	file_id := c.Param("id")

	log.Println("Dowloading File ", file_id)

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

	postgresFile, err := database.GetFileByID(c, file_id, owner_id)
	if err != nil {
		log.Printf("Postgres error: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed fetching Postgres"})
		return
	}

	var fileData downloadFileResponse
	fileData.File_Key = postgresFile.EncryptedFileKey
	fileData.Metadata_nonce = postgresFile.Metadata_nonce
	fileData.File_key_nonce = postgresFile.File_key_nonce
	fileData.File_metadata = postgresFile.EncryptedMetadata

	dbChunks, err := database.GetFileChunks(c.Request.Context(), file_id)
	if err != nil {
		log.Printf("Postgres chunks error: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed fetching chunks metadata"})
		return
	}

	var chunksData []file_data
	for _, dbChunk := range dbChunks {
		fileContent, err := storage.GetObject(string(dbChunk.MinioKey))
		if err != nil {
			log.Printf("MinIO error fetching chunk: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed fetching MinIO chunk"})
			return
		}

		chunksData = append(chunksData, file_data{
			Nonce:                dbChunk.Nonce,
			Encrypted_chunk_data: fileContent,
		})
	}

	fileData.File_data = chunksData
	c.JSON(http.StatusOK, fileData)
}
