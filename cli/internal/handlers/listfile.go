package handlers

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"omazon-vault-services/cli/internal/auth"
	"omazon-vault-services/cli/internal/crypto"
)

type FileInfo struct {
	ID                string `json:"id"`
	EncryptedMetadata string `json:"encrypted_metadata"`
	MetadataNonce     string `json:"metadata_nonce"`
	FileKey           string `json:"file_key"`
	FileKeyNonce      string `json:"file_key_nonce"`
}

func ListFiles() {
	fmt.Println("\n--- LISTING VAULT FILES ---")

	token := auth.GetSessionToken()
	if token == "" {
		fmt.Println(" Error: You need to login first.")
		return
	}

	// 1. Fetch file list from the API
	req, _ := http.NewRequest("GET", "http://localhost:8080/api/files", nil)
	req.Header.Set("Authorization", "Bearer "+token)

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		fmt.Println(" Error contacting the API or no files found.")
		return
	}
	defer resp.Body.Close()

	var files map[string]FileInfo
	if err := json.NewDecoder(resp.Body).Decode(&files); err != nil || len(files) == 0 {
		fmt.Println(" Your Vault is empty.")
		return
	}

	// 2. Ask for Vault Password securely (input hidden)
	password := auth.ReadPasswordSecurely("Enter your Vault Password: ")

	// 3. Load credentials and derive keys
	creds, err := auth.LoadLocalCredentials()
	if err != nil {
		fmt.Println(" Error loading local session credentials.")
		return
	}

	saltBytes, _ := base64.StdEncoding.DecodeString(creds.Salt)
	masterKey := crypto.DeriveMasterKey(password, saltBytes)

	encPrivBytes, _ := base64.StdEncoding.DecodeString(creds.EncryptedPrivKey)
	privKey, err := crypto.DecryptPrivateKey(encPrivBytes, masterKey)
	if err != nil {
		fmt.Println(" Error: Incorrect Password!")
		return
	}

	fmt.Println("\n YOUR FILES:")
	fmt.Println("--------------------------------------------------")

	// 4. Decrypt DEK and Name for each file
	for id, f := range files {
		f.ID = id
		// Decrypt DEK
		fileKeyBytes, _ := base64.StdEncoding.DecodeString(f.FileKey)
		fileKeyNonceBytes, _ := base64.StdEncoding.DecodeString(f.FileKeyNonce)

		dek, err := crypto.DecryptDEKWithPrivateKey(fileKeyBytes, fileKeyNonceBytes, privKey)
		if err != nil {
			fmt.Printf(" ID: %s | [Key Decryption Error]\n", f.ID)
			continue
		}

		// Decrypt File Name
		metaBytes, _ := base64.StdEncoding.DecodeString(f.EncryptedMetadata)
		metaNonceBytes, _ := base64.StdEncoding.DecodeString(f.MetadataNonce)

		decryptedMetaJSON, err := crypto.DecryptFileContent(metaBytes, metaNonceBytes, dek)
		if err != nil {
			fmt.Printf(" ID: %s | [Name Decryption Error]\n", f.ID)
			continue
		}

		var metadata FileMetadata
		if err := json.Unmarshal(decryptedMetaJSON, &metadata); err != nil {
			fmt.Println("Error reading JSON:", err)
		}

		fmt.Printf(" ID: %s | Name: %s\n", f.ID, metadata.FileName)
	}
	fmt.Println("--------------------------------------------------")
}
