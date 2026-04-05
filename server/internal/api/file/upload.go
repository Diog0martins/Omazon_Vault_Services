package file

import (
	"bytes"
	"log"
	"net/http"
	"omazon-vault-services/server/internal/database"
	"omazon-vault-services/server/internal/storage"

	"github.com/gin-gonic/gin"
)

// Upload Request fields
type uploadFileRequest struct {
	//File_owner    string `json:"file_owner"`
	File_metadata []byte    `json:"file_metadata"`
	File_key      []byte    `json:"file_key"`
	Nonce         []byte    `json:"nonce"`
	File_data     file_data `json:"file_data"`
}

type uploadFileResponse struct {
	File_id string `json:"file_id"`
}

func UploadFile(c *gin.Context) {
	log.Println("Uploading new File")

	var req uploadFileRequest

	if err := c.ShouldBindJSON(&req); err != nil {
		log.Printf("Erro ao processar JSON: %v", err)
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid JSON payload"})
		return
	}

	// This should be fetched from someplace(JWT -> Postgres)
	owner_id := "1"

	fileMetadata := req.File_metadata
	fileKey := req.File_key
	Nonce := req.Nonce

	file_id, err := database.AddFile(c, owner_id, fileMetadata, fileKey, Nonce)

	if err != nil {
		log.Printf("Error uploading file: %v", err)
		c.JSON(http.StatusBadRequest, gin.H{"error": "Error Uploading File to Postgres"})
		return
	}

	// Prepara data for MinIO
	fileBytes := req.File_data.Chunck_data
	fileStream := bytes.NewReader(fileBytes)
	fileSize := int64(len(fileBytes))

	filename := owner_id + "/" + file_id

	// 3. Guardar no MinIO
	err = storage.StoreObject(fileStream, filename, fileSize)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed persisting in MinIO"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "sucess",
		"file_id": file_id,
	})
}
