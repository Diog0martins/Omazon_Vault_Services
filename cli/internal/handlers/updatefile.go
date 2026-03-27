package handlers

import (
	"encoding/base64"
	"fmt"
	"io"
	"omazon-vault-services/cli/internal/api"
	"omazon-vault-services/cli/internal/auth"
	"omazon-vault-services/cli/internal/crypto"
	"os"
	"path/filepath"

	"github.com/sqweek/dialog"
)

func UploadFile() {
	fmt.Println("UPLOAD File")

	filePath, err := dialog.File().Title("Omazon Vault: Choose a file").Load()
	if err != nil {
		fmt.Println(" No file selected.")
		return
	}

	file, err := os.Open(filePath)
	if err != nil {
		fmt.Printf(" Error opening the file: %v\n", err)
		return
	}
	defer file.Close()

	dek, _ := crypto.GenerateDEK()
	myPubKey := auth.GetMyPublicKey()
	protectedDEK, _ := crypto.EncryptDEKWithPublicKey(dek, myPubKey)
	dekBase64 := base64.StdEncoding.EncodeToString(protectedDEK)

	fileName := filepath.Base(filePath)
	encryptedName, _ := crypto.EncryptFileContent([]byte(fileName), dek)
	nameBase64 := base64.StdEncoding.EncodeToString(encryptedName)

	const chunkSize = 1024 * 1024
	buffer := make([]byte, chunkSize)
	chunkIndex := 0

	token := auth.GetSessionToken()
	if token == "" {
		fmt.Println(" First you need to login!")
		return
	}

	fmt.Printf("[*] Uploading %s in chunks...\n", fileName)

	for {
		bytesRead, err := file.Read(buffer)
		isLast := (err == io.EOF)

		var contentToEncrypt []byte
		var paddingUsed int = 0

		if isLast {

			finalBlock := make([]byte, chunkSize)
			copy(finalBlock, buffer[:bytesRead])

			paddingUsed = chunkSize - bytesRead
			finalBlock[chunkSize-1] = byte(paddingUsed)

			contentToEncrypt = finalBlock
		} else {
			contentToEncrypt = buffer[:bytesRead]
		}

		encryptedChunk, _ := crypto.EncryptFileContent(contentToEncrypt, dek)

		payload := map[string]interface{}{
			"encrypted_name": nameBase64,
			"chunk_data":     base64.StdEncoding.EncodeToString(encryptedChunk),
			"encrypted_dek":  dekBase64,
			"chunk_index":    chunkIndex,
			"is_last":        isLast,
		}

		success := api.SendChunkToAPI(payload, token)
		if !success {
			fmt.Println("\n Upload failed during chunk transmission.")
			return
		}

		if isLast {
			break
		}
		chunkIndex++
		fmt.Printf("\r Sent chunk %d...", chunkIndex)
	}

	fmt.Println("\n File uploaded with success !")
}
