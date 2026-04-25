package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"omazon-vault-services/cli/internal/auth"
)

type FileInfo struct {
	ID                string  `json:"id"`
	ParentID          *string `json:"parent_id"`
	Version           int     `json:"version"`
	EncryptedMetadata string  `json:"encrypted_metadata"`
	MetadataNonce     string  `json:"metadata_nonce"`
	FileKey           string  `json:"file_key"`
	FileKeyNonce      string  `json:"file_key_nonce"`
	CreatedAt         string  `json:"created_at"`
}

func ListFiles() {
	fmt.Println("\n--- LISTING VAULT FILES ---")

	token := auth.GetSessionToken()
	if token == "" {
		fmt.Println(" Error: You need to login first.")
		return
	}

	req, _ := http.NewRequest("GET", "http://localhost:8080/api/files", nil)
	req.Header.Set("Authorization", "Bearer "+token)

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		fmt.Println(" Error contacting the API.")
		return
	}
	defer resp.Body.Close()

	if auth.HandleSessionExpiration(resp.StatusCode) {
		return
	}

	if resp.StatusCode != http.StatusOK {
		fmt.Println(" Error: No files found or server error.")
		return
	}

	var allFiles map[string]FileInfo
	if err := json.NewDecoder(resp.Body).Decode(&allFiles); err != nil || len(allFiles) == 0 {
		fmt.Println(" Your Vault is empty.")
		return
	}

	heads := make(map[string]FileInfo)
	for id, f := range allFiles {
		familyID := id
		if f.ParentID != nil && *f.ParentID != "" {
			familyID = *f.ParentID
		}

		existing, found := heads[familyID]
		if !found || f.Version > existing.Version {
			heads[familyID] = f
		}
	}

	fmt.Println("\n YOUR FILES (Encrypted Metadata):")
	fmt.Println("---------------------------------------------------------------------------------")

	for id, f := range heads {
		date := f.CreatedAt
		if date == "" {
			date = "Unknown Date"
		}

		fmt.Printf(" ID: %s | Version: %d | Date: %s \n", id, f.Version, date)
	}

	fmt.Println("---------------------------------------------------------------------------------")
}
