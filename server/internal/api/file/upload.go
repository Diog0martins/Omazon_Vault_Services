package file

import (
	"bytes"
	"io"
	"log"
	"net/http"
	"omazon-vault-services/server/internal/database"
	"omazon-vault-services/server/internal/storage"
	"strconv"

	"github.com/gin-gonic/gin"
)

// Upload Request fields
type uploadFileRequest struct {
	//File_owner    string `json:"file_owner"`
	File_metadata  []byte      `json:"encrypted_metadata"`
	File_key       []byte      `json:"file_key"`
	Metadata_nonce []byte      `json:"metadata_nonce"`
	File_key_nonce []byte      `json:"file_key_nonce"`
	File_data      []file_data `json:"file_data"`
}

type uploadFileResponse struct {
	File_id string `json:"file_id"`
}

func UploadFile(c *gin.Context) {
	log.Println("Uploading new File")

	var req uploadFileRequest

	bodyBytes, err := io.ReadAll(c.Request.Body)
	if err != nil {
		log.Printf("Error reading request body: %v", err)
		c.JSON(http.StatusBadRequest, gin.H{"error": "Not possible to read the request"})
		return
	}

	c.Request.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))

	if err := c.ShouldBindJSON(&req); err != nil {
		log.Printf("Error processing JSON: %v", err)
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid JSON payload"})
		return
	}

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
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User not found in database"})
		return
	}

	file_id, err := database.AddFile(c, owner_id, req.File_metadata, req.File_key, req.Metadata_nonce, req.File_key_nonce)
	if err != nil {
		log.Printf("Error uploading file: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error Uploading File to Postgres"})
		return
	}

	// 3. Processar e gravar cada chunk individualmente no MinIO e na tabela file_chunks
	for i, chunk := range req.File_data {
		chunkFileName := owner_id + "/" + file_id + "/chunk_" + strconv.Itoa(i)

		fileStream := bytes.NewReader(chunk.Encrypted_chunk_data)
		fileSize := int64(len(chunk.Encrypted_chunk_data))

		// Guarda no MinIO
		err = storage.StoreObject(fileStream, chunkFileName, fileSize)
		if err != nil {
			log.Printf("Error storing chunk in MinIO: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed persisting chunk in MinIO"})
			return
		}

		// Guarda metadados do Chunk no Postgres
		err = database.AddFileChunk(c.Request.Context(), file_id, i, []byte(chunkFileName), chunk.Nonce)
		if err != nil {
			log.Printf("Error storing chunk in Postgres: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed persisting chunk metadata"})
			return
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "sucess",
		"file_id": file_id,
	})
}
