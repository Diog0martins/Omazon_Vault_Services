package auth

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"syscall"

	"github.com/zalando/go-keyring"
	"golang.org/x/term"
)

const (
	keyringService = "omazon-vault"
	keyringUser    = "session"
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

func loadFromKeyring() (Credentials, error) {
	var creds Credentials
	data, err := keyring.Get(keyringService, keyringUser)
	if err != nil {
		return creds, err
	}
	err = json.Unmarshal([]byte(data), &creds)
	return creds, err
}

func saveToKeyring(creds Credentials) error {
	data, err := json.Marshal(creds)
	if err != nil {
		return err
	}
	return keyring.Set(keyringService, keyringUser, string(data))
}

func SaveSession(creds Credentials) error {
	return saveToKeyring(creds)
}

func GetSessionToken() string {
	creds, err := loadFromKeyring()
	if err != nil {
		return ""
	}
	return creds.Token
}

func SaveSessionToken(newToken string) error {
	// 1. Load the current credentials
	creds, err := loadFromKeyring()
	if err != nil {
		return fmt.Errorf("could not load session to update token: %w", err)
	}

	// 2. Update only the token field
	creds.Token = newToken

	// 3. Save the modified credentials back to the keyring
	err = saveToKeyring(creds)
	if err != nil {
		return fmt.Errorf("failed to save updated token: %w", err)
	}

	return nil
}

func Logout() {
	err := keyring.Delete(keyringService, keyringUser)
	if err != nil {
		fmt.Println("No active session found.")
		return
	}
	fmt.Println("Logout completed successfully.")
}

func Status() {
	creds, err := loadFromKeyring()
	if err != nil {
		fmt.Println("Status: Offline.")
		return
	}
	fmt.Println("Status: Online.")
	if creds.Token == "" {
		fmt.Println("No access token found.")
		return
	}
	tokenPreview := creds.Token
	if len(tokenPreview) > 15 {
		tokenPreview = tokenPreview[:15]
	}
	fmt.Printf("Access token detected (Start: %s...)\n", tokenPreview)
}

func LoadLocalCredentials() (Credentials, error) {
	return loadFromKeyring()
}

func GetMyPublicKey() [32]byte {
	var pubKey [32]byte
	creds, err := loadFromKeyring()
	if err != nil {
		fmt.Println("Error reading from Keyring.")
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
