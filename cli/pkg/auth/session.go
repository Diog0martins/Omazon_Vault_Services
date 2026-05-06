package auth

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"golang.org/x/term"
)

// Credentials represents the data stored locally for the user session
// and cryptographic material.
type Credentials struct {
	Token            string `json:"token"`
	IsNew            bool   `json:"is_new_user"`
	Role             string `json:"role"`
	PublicKey        string `json:"public_key"`
	EncryptedPrivKey string `json:"encrypted_private_key"`
	Salt             string `json:"salt"`
}

// SaveTokenLocally stores the session token in the local credentials file.
// If the file already exists, the existing fields are preserved and only
// the token is updated.
func SaveTokenLocally(token, role string) error {
	credDir := "credentials"
	if err := os.MkdirAll(credDir, 0700); err != nil {
		return err
	}

	filePath := filepath.Join(credDir, "session.json")

	var creds Credentials

	// Try to load existing credentials so other fields are not overwritten.
	// #nosec G304
	data, err := os.ReadFile(filePath)
	if err == nil {
		_ = json.Unmarshal(data, &creds)
	}

	creds.Token = token
	creds.Role = role

	updatedData, err := json.MarshalIndent(creds, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(filePath, updatedData, 0600)
}

// GetSessionToken reads the session token from the local credentials file.
// It returns an empty string if the file does not exist or cannot be parsed.
func GetSessionToken() string {
	filePath := filepath.Join("credentials", "session.json")
	// #nosec G304
	data, err := os.ReadFile(filePath)
	if err != nil {
		return ""
	}

	var creds Credentials
	if err := json.Unmarshal(data, &creds); err != nil {
		return ""
	}

	return creds.Token
}

// Logout removes the local session file, effectively logging the user out.
func Logout() {
	filePath := filepath.Join("credentials", "session.json")
	err := os.Remove(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			fmt.Println("No active session found.")
		} else {
			fmt.Printf("Error while logging out: %v\n", err)
		}
		return
	}

	fmt.Println("Logout completed successfully.")
}

// Status shows whether the user is currently online or offline based
// on the presence of the local session file.
func Status() {
	filePath := filepath.Join("credentials", "session.json")
	// #nosec G304
	data, err := os.ReadFile(filePath)
	if err != nil {
		fmt.Println("Status: Offline.")
		return
	}

	var creds Credentials
	if err := json.Unmarshal(data, &creds); err != nil {
		fmt.Println("The session file is corrupted.")
		return
	}

	fmt.Println("Status: Online.")

	if creds.Token == "" {
		fmt.Println("No access token found.")
		return
	}

	// Show only the beginning of the token to avoid printing the full value.
	tokenPreview := creds.Token
	if len(tokenPreview) > 15 {
		tokenPreview = tokenPreview[:15]
	}

	fmt.Printf("Access token detected (Start: %s...)\n", tokenPreview)
}

// LoadLocalCredentials loads all locally stored credentials from disk.
func LoadLocalCredentials() (Credentials, error) {
	var creds Credentials
	data, err := os.ReadFile(filepath.Join("credentials", "session.json"))
	if err != nil {
		return creds, err
	}

	if err := json.Unmarshal(data, &creds); err != nil {
		fmt.Println("Error reading JSON:", err)
	}
	return creds, err
}

// GetMyPublicKey loads and decodes the user's public key from the local
// credentials file. If it fails, it returns a zero-value [32]byte array.
func GetMyPublicKey() [32]byte {
	var pubKey [32]byte

	filePath := filepath.Join("credentials", "session.json")
	// #nosec G304
	data, err := os.ReadFile(filePath)
	if err != nil {
		fmt.Println("Error reading the JSON file.")
		return pubKey
	}

	var creds Credentials
	if err := json.Unmarshal(data, &creds); err != nil {
		fmt.Println("Error parsing session.json.")
		return pubKey
	}

	pubBytes, err := base64.StdEncoding.DecodeString(creds.PublicKey)
	if err != nil || len(pubBytes) != 32 {
		fmt.Println("Error: no valid public key found.")
		return pubKey
	}

	copy(pubKey[:], pubBytes)
	return pubKey
}

// ReadPasswordSecurely reads a password from standard input without
// echoing the typed characters to the terminal.
func ReadPasswordSecurely(prompt string) string {
	fmt.Print(prompt)

	bytePassword, err := term.ReadPassword(int(syscall.Stdin))
	fmt.Println()

	if err != nil {
		return ""
	}

	return string(bytePassword)
}

// HandleSessionExpiration checks if the server returned a 401 Unauthorized.
// If so, it clears the local session securely, alerts the user, and exits the application.
func HandleSessionExpiration(statusCode int) bool {
	if statusCode == 401 {
		fmt.Println("\n[!] Security Alert: Your session (JWT) has expired.")
		fmt.Println("    Please run the application again to re-authenticate: go run cli/main.go login")

		Logout()

		os.Exit(0)
		return true
	}
	return false
}

func SaveLocalCredentials(filename, email, pubKey, encPrivKey, salt string) error {
	credDir := "credentials"
	if err := os.MkdirAll(credDir, 0700); err != nil {
		return err
	}

	filePath := filepath.Join(credDir, filename)

	creds := Credentials{
		PublicKey:        pubKey,
		EncryptedPrivKey: encPrivKey,
		Salt:             salt,
	}

	updatedData, err := json.MarshalIndent(creds, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(filePath, updatedData, 0600)
}
