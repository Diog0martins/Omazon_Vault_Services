package handlers

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"omazon-vault-services/cli/internal/auth"
	"omazon-vault-services/cli/internal/crypto"
	"os"

	"github.com/sqweek/dialog"
)

type ChunkDownload struct {
	EncryptedChunkData string `json:"encrypted_chunk_data"`
	Nonce              string `json:"nonce"`
}

type DownloadResponse struct {
	FileKey           string          `json:"file_key"`
	FileKeyNonce      string          `json:"file_key_nonce"`
	EncryptedMetadata string          `json:"encrypted_metadata"`
	MetadataNonce     string          `json:"metadata_nonce"`
	Chunks            []ChunkDownload `json:"file_data"`
}

func DownloadFile(providedID string) {
	var fileID string

	if providedID != "" {
		fileID = providedID
		fmt.Printf("\n Downloading File %s...\n", fileID)
	} else {
		fmt.Println("\n--- DOWNLOAD File ---")
		fmt.Print("File ID: ")
		_, _ = fmt.Scanln(&fileID)
	}

	token := auth.GetSessionToken()
	url := fmt.Sprintf("http://localhost:8080/api/files/%s", fileID)

	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("Authorization", "Bearer "+token)

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		fmt.Println(" Error contacting API ")
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		serverMessage, _ := io.ReadAll(resp.Body)

		fmt.Printf("The server refused the request (Status %d):\n", resp.StatusCode)
		fmt.Printf("Message: %s\n", string(serverMessage))
		return
	}

	var responseData DownloadResponse
	if err := json.NewDecoder(resp.Body).Decode(&responseData); err != nil {
		fmt.Printf(" Error reading Server data: %v\n", err)
		return
	}

	fmt.Print("\n Vault Password: ")
	var password string
	_, _ = fmt.Scanln(&password)

	creds, _ := auth.LoadLocalCredentials()
	saltBytes, _ := base64.StdEncoding.DecodeString(creds.Salt)
	masterKey := crypto.DeriveMasterKey(password, saltBytes)
	encPrivBytes, _ := base64.StdEncoding.DecodeString(creds.EncryptedPrivKey)
	privKey, err := crypto.DecryptPrivateKey(encPrivBytes, masterKey)
	if err != nil {
		fmt.Println(" Incorrect Password!")
		return
	}

	fileKeyBytes, _ := base64.StdEncoding.DecodeString(responseData.FileKey)
	fileKeyNonceBytes, _ := base64.StdEncoding.DecodeString(responseData.FileKeyNonce)

	dek, err := crypto.DecryptDEKWithPrivateKey(fileKeyBytes, fileKeyNonceBytes, privKey)
	if err != nil {
		fmt.Println(" Error decrypting the File Key (DEK).")
		return
	}

	metaBytes, _ := base64.StdEncoding.DecodeString(responseData.EncryptedMetadata)
	metaNonceBytes, _ := base64.StdEncoding.DecodeString(responseData.MetadataNonce)
	decryptedMetaJSON, err := crypto.DecryptFileContent(metaBytes, metaNonceBytes, dek)

	var metadata FileMetadata
	if err == nil {
		if err := json.Unmarshal(decryptedMetaJSON, &metadata); err != nil {
			fmt.Println("Error reading JSON:", err)
		}

		fmt.Printf("\n File: %s (Size: %d bytes)\n", metadata.FileName, metadata.FileSize)
	} else {
		fmt.Println("\n Warning: Metadata could not be deciphered (original name unknown).")
	}

	savePath, err := dialog.File().Title("Save File as...").Save()
	if err != nil {
		fmt.Println("Download Cancelled.")
		return
	}

	// #nosec G304
	outFile, err := os.Create(savePath)
	if err != nil {
		fmt.Printf(" Error creating file: %v\n", err)
		return
	}
	defer outFile.Close()

	fmt.Println(" Decrypting and saving file")
	for i, chunkData := range responseData.Chunks {
		isLast := (i == len(responseData.Chunks)-1)

		chunkEncBytes, _ := base64.StdEncoding.DecodeString(chunkData.EncryptedChunkData)
		chunkNonceBytes, _ := base64.StdEncoding.DecodeString(chunkData.Nonce)

		decryptedChunk, err := crypto.DecryptFileContent(chunkEncBytes, chunkNonceBytes, dek)
		if err != nil {
			fmt.Printf(" Chunk Error %d \n", i)
			return
		}

		if isLast {

			paddingSize := int(binary.BigEndian.Uint32(decryptedChunk[len(decryptedChunk)-4:]))
			realDataSize := len(decryptedChunk) - paddingSize

			if realDataSize < 0 || realDataSize > len(decryptedChunk) {
				realDataSize = 0
			}
			decryptedChunk = decryptedChunk[:realDataSize]
		}

		_, _ = outFile.Write(decryptedChunk)
		fmt.Printf("\rChunk %d ", i+1)
	}

	fmt.Println("\nFile transferred and decrypted with success!")
}
