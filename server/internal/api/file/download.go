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
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Access denied: unauthenticated user"})
		return
	}

	requester_id, err := database.GetUserIDByEmail(c.Request.Context(), userEmail.(string))
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User not found"})
		return
	}

	var encryptedKey []byte
	var keyNonce []byte
	var postgresFile database.FilePostgres

	postgresFile, err = database.GetFileByID(c.Request.Context(), file_id, requester_id)

	if err == nil {
		encryptedKey = postgresFile.EncryptedFileKey
		keyNonce = postgresFile.File_key_nonce
	} else {
		sharedPerm, err := database.GetSharedPermission(c, file_id, requester_id)
		if err != nil {
			log.Printf("Access denied for user %s on file %s", userEmail, file_id)
			c.JSON(http.StatusForbidden, gin.H{"error": "No permission to access this file"})
			return
		}

		encryptedKey = sharedPerm.EncryptedFileKey
		keyNonce = sharedPerm.FileKeyNonce

		postgresFile, _ = database.GetFileByIDOnly(c, file_id)
	}

	var fileData downloadFileResponse
	fileData.File_Key = encryptedKey
	fileData.Metadata_nonce = postgresFile.Metadata_nonce
	fileData.File_key_nonce = keyNonce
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

func DownloadPublicFile(c *gin.Context) {
	public_link_id := c.Param("id")

	log.Println("Download File from Public Link...", public_link_id)

	shareLink, err := database.GetShareLinkByID(c.Request.Context(), public_link_id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Invalid Link"})
		return
	}

	postgresFile, err := database.GetFileByIDOnly(c.Request.Context(), shareLink.FileID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "File Not Found"})
		return
	}

	var fileData downloadFileResponse
	fileData.File_Key = shareLink.EncryptedFileKey
	fileData.File_key_nonce = shareLink.FileKeyNonce
	fileData.Metadata_nonce = postgresFile.Metadata_nonce
	fileData.File_metadata = postgresFile.EncryptedMetadata

	dbChunks, err := database.GetFileChunks(c.Request.Context(), shareLink.FileID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Fail Getting chunks"})
		return
	}

	var chunksData []file_data
	for _, dbChunk := range dbChunks {
		fileContent, err := storage.GetObject(string(dbChunk.MinioKey))
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Error on Storage Server"})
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
