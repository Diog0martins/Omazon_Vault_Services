package handlers

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"omazon-vault-services/cli/internal/auth"
	"omazon-vault-services/cli/internal/crypto"
	"os"

	"github.com/sqweek/dialog"
)

type DownloadResponse struct {
	EncryptedDEK string   `json:"encrypted_dek"`
	Chunks       []string `json:"chunks"`
}

func DownloadFile() {
	fmt.Println("\n DOWNLOAD File ")

	fmt.Print("File ID: ")
	var fileID string
	fmt.Scanln(&fileID)

	token := auth.GetSessionToken()
	url := fmt.Sprintf("http://localhost:8080/api/files/%s", fileID)

	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("Authorization", "Bearer "+token)

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		fmt.Println(" Error contacting API")
		return
	}
	defer resp.Body.Close()

	var responseData struct {
		EncryptedDEK string   `json:"encrypted_dek"`
		Chunks       []string `json:"chunks"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&responseData); err != nil {
		fmt.Printf(" Error reading Server data: %v\n", err)
		return
	}

	fmt.Print("\nVault Password: ")
	var password string
	fmt.Scanln(&password)

	creds, _ := auth.LoadLocalCredentials()
	saltBytes, _ := base64.StdEncoding.DecodeString(creds.Salt)
	masterKey := crypto.DeriveMasterKey(password, saltBytes)
	encPrivBytes, _ := base64.StdEncoding.DecodeString(creds.EncryptedPrivKey)
	privKey, err := crypto.DecryptPrivateKey(encPrivBytes, masterKey)
	if err != nil {
		fmt.Println(" Incorrect Password!")
		return
	}

	savePath, err := dialog.File().Title("Guardar ficheiro").Save()
	if err != nil {
		fmt.Println(" Download Cancelled.")
		return
	}

	outFile, err := os.Create(savePath)
	if err != nil {
		fmt.Printf(" Error creating file: %v\n", err)
		return
	}
	defer outFile.Close()

	dekEncBytes, _ := base64.StdEncoding.DecodeString(responseData.EncryptedDEK)
	dek, err := crypto.DecryptDEKWithPrivateKey(dekEncBytes, privKey)
	if err != nil {
		fmt.Println("Error to decipher.")
		return
	}

	for i, chunkBase64 := range responseData.Chunks {
		isLast := (i == len(responseData.Chunks)-1)

		chunkEncBytes, _ := base64.StdEncoding.DecodeString(chunkBase64)

		decryptedChunk, err := crypto.DecryptFileContent(chunkEncBytes, dek)
		if err != nil {
			fmt.Printf(" Chunk Error %d\n", i)
			return
		}

		if isLast {
			paddingSize := int(decryptedChunk[len(decryptedChunk)-1])
			realDataSize := len(decryptedChunk) - paddingSize

			if realDataSize < 0 {
				realDataSize = 0
			}

			decryptedChunk = decryptedChunk[:realDataSize]
		}

		outFile.Write(decryptedChunk)
	}

	fmt.Println("File transferred!")
}
