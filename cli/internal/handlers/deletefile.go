package handlers

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"omazon-vault-services/cli/internal/auth"
	"omazon-vault-services/cli/internal/crypto"
)

func DeleteFile() {
	fmt.Println("\n--- DELETE FILE ---")

	fmt.Print("Enter the File ID to delete: ")
	var fileID string
	_, _ = fmt.Scanln(&fileID)

	if fileID == "" {
		fmt.Println(" Action cancelled.")
		return
	}

	password := auth.ReadPasswordSecurely("Enter your Vault Password to confirm deletion: ")

	creds, err := auth.LoadLocalCredentials()
	if err != nil {
		fmt.Println(" Error loading local session credentials.")
		return
	}

	saltBytes, _ := base64.StdEncoding.DecodeString(creds.Salt)
	masterKey := crypto.DeriveMasterKey(password, saltBytes)

	encPrivBytes, _ := base64.StdEncoding.DecodeString(creds.EncryptedPrivKey)
	_, err = crypto.DecryptPrivateKey(encPrivBytes, masterKey)
	if err != nil {
		fmt.Println(" Error: Incorrect Password! Deletion cancelled.")
		return
	}

	token := auth.GetSessionToken()
	if token == "" {
		fmt.Println(" Error: You need to login first.")
		return
	}

	url := fmt.Sprintf("http://localhost:8080/api/files/%s", fileID)
	req, _ := http.NewRequest("DELETE", url, nil)
	req.Header.Set("Authorization", "Bearer "+token)

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		fmt.Println(" Error contacting the server.")
		return
	}
	defer resp.Body.Close()

	if auth.HandleSessionExpiration(resp.StatusCode) {
		return
	}

	if resp.StatusCode == http.StatusOK {
		fmt.Println(" File successfully deleted from Omazon Vault!")
	} else {
		fmt.Printf(" Failed to delete. The file might not exist or you lack permission (Status Code: %d)\n", resp.StatusCode)
	}
}
