package handlers

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"
	"omazon-vault-services/cli/pkg/auth"
	"os"
	"strings"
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

	limit := 50
	offset := 0
	pageNumber := 1

	seenFamilies := make(map[string]bool)
	reader := bufio.NewReader(os.Stdin)

	fmt.Println("--------------------------------------------------------------------------------")
	fmt.Printf("%-36s | %-4s | %-20s | %s\n", "FILE ID", "VER", "CREATED AT", "NAME")
	fmt.Println("--------------------------------------------------------------------------------")

	for {
		url := fmt.Sprintf("http://localhost:8080/api/files?limit=%d&offset=%d", limit, offset)
		req, _ := http.NewRequest("GET", url, nil)
		req.Header.Set("Authorization", "Bearer "+token)

		client := &http.Client{}
		resp, err := client.Do(req)

		if err != nil {
			fmt.Println(" Error contacting the API.")
			return
		}

		if auth.HandleSessionExpiration(resp.StatusCode) {
			resp.Body.Close()
			return
		}

		if resp.StatusCode != http.StatusOK {
			fmt.Println(" Error: Server error while fetching files.")
			resp.Body.Close()
			return
		}

		var pageFiles map[string]FileInfo
		err = json.NewDecoder(resp.Body).Decode(&pageFiles)
		resp.Body.Close()

		if err != nil || len(pageFiles) == 0 {
			if offset == 0 {
				fmt.Println(" Your Vault is empty.")
			}
			break
		}

		for id, f := range pageFiles {
			familyID := id
			if f.ParentID != nil && *f.ParentID != "" {
				familyID = *f.ParentID
			}

			if !seenFamilies[familyID] {
				seenFamilies[familyID] = true

				date := f.CreatedAt
				if date == "" {
					date = "Unknown"
				}

				fmt.Printf("%-36s | %-4d | %-20s | [ENCRYPTED]\n", f.ID, f.Version, date)
			}
		}

		if len(pageFiles) < limit {
			break
		}

		fmt.Printf("\n--- Page %d loaded. Press [Enter] to load more or type 'q' to quit ---\n", pageNumber)
		fmt.Print("> ")
		input, _ := reader.ReadString('\n')
		input = strings.TrimSpace(strings.ToLower(input))

		if input == "q" || input == "quit" {
			break
		}

		offset += limit
		pageNumber++
	}

	fmt.Println("--------------------------------------------------------------------------------")
	fmt.Printf(" Found %d unique files in total.\n", len(seenFamilies))
}
