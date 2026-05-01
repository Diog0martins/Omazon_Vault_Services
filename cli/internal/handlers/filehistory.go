package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"omazon-vault-services/cli/internal/auth"
	"sort"
	"strings"
	"time"
)

type FileHistoryInfo struct {
	Version           int    `json:"version"`
	EncryptedMetadata string `json:"encrypted_metadata"`
	MetadataNonce     string `json:"metadata_nonce"`
	FileKey           string `json:"file_key"`
	FileKeyNonce      string `json:"file_key_nonce"`
	CreatedAt         string `json:"created_at"`
}

func ListFileHistory() {
	fmt.Println("\n--- VIEW FILE HISTORY ---")

	token := auth.GetSessionToken()
	if token == "" {
		fmt.Println(" Error: You need to login first.")
		return
	}

	var fileID string
	fmt.Print("Enter the File ID: ")
	_, _ = fmt.Scanln(&fileID)
	fileID = strings.TrimSpace(fileID)

	if fileID == "" {
		fmt.Println(" Error: File ID cannot be empty.")
		return
	}

	// 1. Fetch file history from API
	url := fmt.Sprintf("http://localhost:8080/api/files/%s/versions", fileID)
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("Authorization", "Bearer "+token)

	client := &http.Client{Timeout: 10 * time.Second}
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
		fmt.Printf(" Error: Could not fetch history (Status %d). Check if the ID is correct and you have access.\n", resp.StatusCode)
		return
	}

	var history map[string]FileHistoryInfo
	if err := json.NewDecoder(resp.Body).Decode(&history); err != nil || len(history) == 0 {
		fmt.Println(" No history found for this file.")
		return
	}

	// 2. Sort the history to present a chronological timeline
	type HistoryEntry struct {
		ID   string
		Data FileHistoryInfo
	}

	var sortedHistory []HistoryEntry
	for id, info := range history {
		sortedHistory = append(sortedHistory, HistoryEntry{ID: id, Data: info})
	}

	sort.Slice(sortedHistory, func(i, j int) bool {
		return sortedHistory[i].Data.Version > sortedHistory[j].Data.Version
	})

	// 3. Print the timeline
	fmt.Println("\n FILE TIMELINE:")
	fmt.Println("---------------------------------------------------------------------------------")
	fmt.Printf("%-36s | %-7s | %-25s \n", "FILE ID", "VERSION", "TIMESTAMP")
	fmt.Println("---------------------------------------------------------------------------------")

	for _, entry := range sortedHistory {
		parsedDate, err := time.Parse(time.RFC3339, entry.Data.CreatedAt)
		displayDate := entry.Data.CreatedAt
		if err == nil {
			displayDate = parsedDate.Format("2006-01-02 15:04:05")
		}

		versionStr := fmt.Sprintf("v%d", entry.Data.Version)
		if entry.Data.Version == sortedHistory[0].Data.Version {
			versionStr += " (HEAD)"
		}

		fmt.Printf("%-36s | %-7s | %-25s \n", entry.ID, versionStr, displayDate)
	}

	fmt.Println("---------------------------------------------------------------------------------")
	fmt.Printf(" %d total versions stored.\n", len(sortedHistory))
}
