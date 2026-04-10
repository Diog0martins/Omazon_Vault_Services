package handlers

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"omazon-vault-services/cli/internal/api"
	"omazon-vault-services/cli/internal/auth"
	"omazon-vault-services/cli/internal/crypto"
	"os"
	"time"

	"github.com/sqweek/dialog"
)

type FileMetadata struct {
	FileID      string   `json:"file_id"`
	FileName    string   `json:"file_name"`
	Owner       string   `json:"owner"`
	SharedWith  []string `json:"shared_with"`
	Version     int      `json:"version"`
	Permissions string   `json:"permissions"`
	Timestamp   int64    `json:"timestamp"`
	FileSize    int64    `json:"file_size"`
}

func UploadFile() {
	fmt.Println("\nUPLOAD File")

	filePath, err := dialog.File().Title("Omazon Vault: Choose a file").Load()
	if err != nil {
		fmt.Println(" No file selected.")
		return
	}

	// #nosec G304
	file, err := os.Open(filePath)
	if err != nil {
		fmt.Printf("Error opening the file: %v\n", err)
		return
	}
	defer file.Close()

	token := auth.GetSessionToken()
	if token == "" {
		fmt.Println("First you need to login!")
		return
	}

	dek, _ := crypto.GenerateDEK()
	myPubKey := auth.GetMyPublicKey()
	protectedDEK, keyNonce, _ := crypto.EncryptDEKWithPublicKey(dek, myPubKey)

	fileInfo, err := file.Stat()
	if err != nil {
		fmt.Println(" Error reading file info.")
		return
	}

	metadata := FileMetadata{
		FileID:      "",
		FileName:    fileInfo.Name(),
		Owner:       "me",
		SharedWith:  []string{},
		Version:     1,
		Permissions: "owner",
		Timestamp:   time.Now().Unix(),
		FileSize:    fileInfo.Size(),
	}

	metadataBytes, _ := json.Marshal(metadata)
	encryptedMetadata, metaNonce, _ := crypto.EncryptFileContent(metadataBytes, dek)

	dekBase64 := base64.StdEncoding.EncodeToString(protectedDEK)
	keyNonceBase64 := base64.StdEncoding.EncodeToString(keyNonce)
	metaBase64 := base64.StdEncoding.EncodeToString(encryptedMetadata)
	metaNonceBase64 := base64.StdEncoding.EncodeToString(metaNonce)

	const chunkSize = 1024 * 1024
	buffer := make([]byte, chunkSize)
	chunkIndex := 0

	fmt.Printf(" Uploading '%s' in chunks...\n", fileInfo.Name())

	var allChunks []map[string]interface{}

	for {
		bytesRead, err := file.Read(buffer)
		isLast := (err == io.EOF)

		var contentToEncrypt []byte
		var paddingUsed int = 0

		if isLast {
			finalBlock := make([]byte, chunkSize)
			copy(finalBlock, buffer[:bytesRead])
			paddingUsed = chunkSize - bytesRead

			// #nosec G115
			binary.BigEndian.PutUint32(finalBlock[chunkSize-4:], uint32(paddingUsed))

			contentToEncrypt = finalBlock
		} else {
			contentToEncrypt = buffer[:bytesRead]
		}
		encryptedChunk, chunkNonce, _ := crypto.EncryptFileContent(contentToEncrypt, dek)

		chunkMetaJSON := fmt.Sprintf(`{"index": %d, "is_last": %t}`, chunkIndex, isLast)
		chunkMetaBase64 := base64.StdEncoding.EncodeToString([]byte(chunkMetaJSON))

		chunkObject := map[string]interface{}{
			"chunk_metadata":       chunkMetaBase64,
			"encrypted_chunk_data": base64.StdEncoding.EncodeToString(encryptedChunk),
			"nonce":                base64.StdEncoding.EncodeToString(chunkNonce),
		}
		allChunks = append(allChunks, chunkObject)

		if isLast {
			break
		}
		chunkIndex++
		fmt.Printf("\r chunk %d...", chunkIndex)
	}

	fmt.Println("\nSending file")

	payload := map[string]interface{}{
		"encrypted_metadata": metaBase64,
		"metadata_nonce":     metaNonceBase64,
		"file_key":           dekBase64,
		"file_key_nonce":     keyNonceBase64,
		"file_data":          allChunks,
	}

	success := api.SendChunkToAPI(payload, token)
	if !success {
		fmt.Println("Error uploading the file")
		return
	}

	fmt.Println("File transferred successfuly!")
}
