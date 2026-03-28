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
	ID            string `json:"id"`
	EncryptedName string `json:"encrypted_name"`
	EncryptedDEK  string `json:"encrypted_dek"`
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

	var files []FileInfo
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
	for _, f := range files {
		// Decrypt DEK
		dekEncBytes, _ := base64.StdEncoding.DecodeString(f.EncryptedDEK)
		dek, err := crypto.DecryptDEKWithPrivateKey(dekEncBytes, privKey)
		if err != nil {
			fmt.Printf(" ID: %s | [Key Decryption Error]\n", f.ID)
			continue
		}

		// Decrypt File Name
		nameEncBytes, _ := base64.StdEncoding.DecodeString(f.EncryptedName)
		realNameBytes, err := crypto.DecryptFileContent(nameEncBytes, dek)
		if err != nil {
			fmt.Printf(" ID: %s | [Name Decryption Error]\n", f.ID)
			continue
		}

		fmt.Printf(" ID: %s | Name: %s\n", f.ID, string(realNameBytes))
	}
	fmt.Println("--------------------------------------------------")
}
