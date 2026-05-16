package file

import (
	"encoding/base64"
	"log"
	"net/http"
	"omazon-vault-services/server/internal/database"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func GetPublicKeyByEmail(c *gin.Context) {
	email := c.Param("email")

	pubKey, err := database.GetPublicKey(c.Request.Context(), email)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Utilizador não encontrado"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"public_key": pubKey})
}

func HandleInternalShare(c *gin.Context) {
	var req struct {
		FileID       string `json:"file_id"`
		TargetEmail  string `json:"target_email"`
		Permission   string `json:"permission"`
		EncryptedDEK string `json:"encrypted_dek"`
		FileKeyNonce string `json:"file_key_nonce"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid Data"})
		return
	}

	if req.Permission != "READ" && req.Permission != "WRITE" {
		req.Permission = "READ"
	}

	targetID, err := database.GetUserIDByEmail(c.Request.Context(), req.TargetEmail)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "User Not Found"})
		return
	}

	encKey, _ := base64.StdEncoding.DecodeString(req.EncryptedDEK)
	nonce, _ := base64.StdEncoding.DecodeString(req.FileKeyNonce)

	err = database.AddFilePermission(c.Request.Context(), req.FileID, targetID, req.Permission, encKey, nonce)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Fail saving file"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "File Shared with " + req.Permission + " permission"})
}

func HandlePublicShare(c *gin.Context) {
	var req struct {
		FileID             string `json:"file_id"`
		PublicEncryptedDEK string `json:"public_encrypted_dek"`
		PublicDekNonce     string `json:"public_dek_nonce"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid Data"})
		return
	}

	linkID := uuid.New().String()

	encKey, err := base64.StdEncoding.DecodeString(req.PublicEncryptedDEK)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Error reading encrypted key"})
		return
	}

	nonce, err := base64.StdEncoding.DecodeString(req.PublicDekNonce)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Error reading nonce"})
		return
	}

	err = database.AddPublicLink(c.Request.Context(), linkID, req.FileID, encKey, nonce)
	if err != nil {
		log.Printf("Error on DB when generating link: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Internal error generating the link"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"public_link_id": linkID,
		"message":        "Link generated successfully!",
	})
}

func GetPublicLinkMetadata(c *gin.Context) {
	linkID := c.Param("id")
	if linkID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Missing link ID"})
		return
	}

	meta, err := database.GetPublicLinkMetadataDB(c.Request.Context(), linkID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Public link not found or expired"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"file_key":           base64.StdEncoding.EncodeToString(meta.EncryptedFileKey),
		"file_key_nonce":     base64.StdEncoding.EncodeToString(meta.FileKeyNonce),
		"encrypted_metadata": base64.StdEncoding.EncodeToString(meta.EncryptedMetadata),
		"metadata_nonce":     base64.StdEncoding.EncodeToString(meta.MetadataNonce),
		"owner_email":        meta.OwnerEmail,
	})
}
