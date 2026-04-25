package api

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"omazon-vault-services/cli/internal/auth"
	"os"
	"path/filepath"
)

// PingAPI sends a test request to the protected /api/ping endpoint
// using the locally stored session token.
func PingAPI() {
	filePath := filepath.Join("credentials", "session.json")
	// #nosec G304
	data, err := os.ReadFile(filePath)
	if err != nil {
		fmt.Println("ERROR: No active session found.")
		return
	}

	var creds auth.Credentials
	if err := json.Unmarshal(data, &creds); err != nil {
		fmt.Println("ERROR: Failed to read credentials.")
		return
	}

	// Create a request to the protected API endpoint.
	req, err := http.NewRequest("GET", "http://localhost:8080/api/ping", nil)
	if err != nil {
		log.Fatal(err)
	}

	// Attach the bearer token so the server can authenticate the user.
	req.Header.Add("Authorization", "Bearer "+creds.Token)

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		log.Fatalf("Error contacting the API: %v", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode == http.StatusOK {
		fmt.Println("SUCCESS! Access granted to the API.")
		fmt.Println("API response:", string(body))
	} else {
		fmt.Printf("ACCESS DENIED (Code %d): %s\n", resp.StatusCode, string(body))
	}
}

// SendChunkToAPI sends a file chunk payload to the server.
// It returns true if the request succeeds with status 200 or 201.
func SendChunkToAPI(payload map[string]interface{}, token string) bool {
	jsonData, _ := json.Marshal(payload)

	// Create the HTTP request containing the chunk data.
	req, _ := http.NewRequest("POST", "http://localhost:8080/api/files", bytes.NewBuffer(jsonData))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		fmt.Printf("Network Error")
		return false
	}
	defer resp.Body.Close()

	if auth.HandleSessionExpiration(resp.StatusCode) {
		return false
	}

	if resp.StatusCode != http.StatusOK {
		serverMessage, _ := io.ReadAll(resp.Body)

		fmt.Printf("The server refused the request (Status %d):\n", resp.StatusCode)
		fmt.Printf("Message: %s\n", string(serverMessage))
		return false
	}

	return true
}

// RegisterAtServer sends the user's cryptographic material to the server
// during the registration process.
func RegisterAtServer(token string, pub [32]byte, encPriv []byte, salt []byte) {
	fmt.Println(" Sending secure data to the server...")

	pubBase64 := base64.StdEncoding.EncodeToString(pub[:])
	encPrivBase64 := base64.StdEncoding.EncodeToString(encPriv)
	saltBase64 := base64.StdEncoding.EncodeToString(salt)

	payload := map[string]string{
		"public_key":            pubBase64,
		"encrypted_private_key": encPrivBase64,
		"salt":                  saltBase64,
	}

	jsonData, err := json.Marshal(payload)
	if err != nil {
		log.Fatal("Error preparing data:", err)
	}

	req, err := http.NewRequest("POST", "http://localhost:8080/api/register", bytes.NewBuffer(jsonData))
	if err != nil {
		log.Fatal("Error creating HTTP request:", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		log.Fatal("Error contacting the server:", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusCreated || resp.StatusCode == http.StatusOK {
		fmt.Println(" SUCCESS! Keys saved on the server. Your Vault is ready.")
	} else {
		fmt.Printf(" SERVER ERROR: The server responded with status code %d\n", resp.StatusCode)
	}
}

// SyncKeysFromServer fetches the user's cryptographic keys from the server
// and rebuilds the local session.json file.
func SyncKeysFromServer(token, role string) {
	req, err := http.NewRequest("GET", "http://localhost:8080/api/user/keys", nil)
	if err != nil {
		log.Println("Error creating request:", err)
		return
	}

	req.Header.Set("Authorization", "Bearer "+token)

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		fmt.Println(" Failed to sync keys from server.")
		return
	}
	defer resp.Body.Close()

	var keys struct {
		PublicKey           string `json:"public_key"`
		EncryptedPrivateKey string `json:"encrypted_private_key"`
		Salt                string `json:"salt"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&keys); err != nil {
		fmt.Println(" Error parsing keys from server.")
		return
	}

	creds := auth.Credentials{
		Token:            token,
		Role:             role,
		PublicKey:        keys.PublicKey,
		EncryptedPrivKey: keys.EncryptedPrivateKey,
		Salt:             keys.Salt,
	}

	credDir := "credentials"
	_ = os.MkdirAll(credDir, 0700)
	data, _ := json.MarshalIndent(creds, "", "  ")
	_ = os.WriteFile(filepath.Join(credDir, "session.json"), data, 0600)
}
