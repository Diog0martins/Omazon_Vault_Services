package ui

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
<<<<<<< HEAD
=======
	"net/url"
>>>>>>> 0bbdb05192330cec274e09ebe5851c8df4d013e9
	"omazon-vault-services/cli/pkg/api"
	"omazon-vault-services/cli/pkg/auth"
	"omazon-vault-services/cli/pkg/crypto"
	"omazon-vault-services/cli/pkg/handlers"
<<<<<<< HEAD
	"os"
	"path/filepath"
=======
>>>>>>> 0bbdb05192330cec274e09ebe5851c8df4d013e9
	"strings"
	"time"
)

func getRoleFromSession() string {
	creds, err := auth.LoadLocalCredentials()
	if err != nil {
		return "user"
	}

	client := &http.Client{Timeout: 2 * time.Second}
	req, err := http.NewRequest("GET", "http://localhost:8080/api/auth/role", nil)
	if err != nil {
		return creds.Role
	}
	req.Header.Set("Authorization", "Bearer "+creds.Token)

	resp, err := client.Do(req)
	if err == nil && resp.StatusCode == http.StatusOK {
		var res struct {
			Role string `json:"role"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&res); err == nil {
			if res.Role != "" && res.Role != creds.Role {
				creds.Role = res.Role
				_ = auth.SaveSession(creds)
			}
			return res.Role
		}
		resp.Body.Close()
	}

	return creds.Role
}

func ShowInteractiveMenu() {

	for {

		role := getRoleFromSession()
		isAdmin := strings.ToLower(role) == "admin"

		fmt.Println("\n--- OMAZON VAULT ---")
		fmt.Println(" 1. Upload a File")
		fmt.Println(" 2. Download a File")
		fmt.Println(" 3. Share Files with User")
		fmt.Println(" 4. Share Anonymous link")
		fmt.Println(" 5. List Files")
		fmt.Println(" 6. Delete File")
		fmt.Println(" 7. Session Status")
		fmt.Println(" 8. View File History")

		if isAdmin {
			fmt.Println(" 9. Admin Panel")
			fmt.Println(" 10. Logout")
		} else {
			fmt.Println(" 9. Logout")
		}

		var choice string
		fmt.Print("> ")
		_, _ = fmt.Scanln(&choice)
		choice = strings.TrimSpace(choice)

		switch choice {
		case "1":
			handlers.UploadFile()

		case "2":
			handlers.DownloadFile("")

		case "3":
			handlers.ShareInternal()

		case "4":
			handlers.CreatePublicLink()

		case "5":
			handlers.ListFiles()

		case "6":
			handlers.DeleteFile()

		case "7":
			fmt.Println()
			auth.Status()

		case "8":
			handlers.ListFileHistory()

		case "9":
			if isAdmin {
				ShowAdminMenu()
			} else {
				fmt.Println("\n Thanks for using Omazon Vault.")
				auth.Logout()
				return
			}

		case "10":
			if isAdmin {
				fmt.Println("\n Thanks for using Omazon Vault.")
				auth.Logout()
				return
			}

		default:
			fmt.Println("\n Invalid Option!")
		}
	}
}

func ShowAdminMenu() {
	for {
		fmt.Println("\n--- ADMIN PANEL ---")
		fmt.Println(" 1. List All Users")
		fmt.Println(" 2. Inspect User Vault")
		fmt.Println(" 3. Delete User File")
		fmt.Println(" 4. Delete User")
		fmt.Println(" 5. Promote/Depromote User")
		fmt.Println(" 0. Back to Main Menu")

		var choice string
		fmt.Print("> ")
		_, _ = fmt.Scanln(&choice)
		choice = strings.TrimSpace(choice)

		switch choice {
		case "1":
			handlers.RunListUsers()

		case "2":
			fmt.Print("\n Target User Email: ")
			var email string
			fmt.Scanln(&email)
			handlers.RunInspectUser(strings.TrimSpace(email))

		case "3":
			fmt.Print("\n Owner Email: ")
			var email string
			fmt.Scanln(&email)

			fmt.Print(" File ID: ")
			var fileID string
			fmt.Scanln(&fileID)

			handlers.RunAdminDeleteFile(strings.TrimSpace(email), strings.TrimSpace(fileID))

		case "4":
			fmt.Print("\n User Email to Eradicate: ")
			var email string
			fmt.Scanln(&email)
			handlers.RunAdminDeleteUser(strings.TrimSpace(email))

		case "5":
			handlers.PromoteUserUI()

		case "0":
			return

		default:
			fmt.Println("\n Invalid Option!")
		}
	}
}

func HandleFirstTimeRegistration(token, role string) {
	fmt.Println("First time at Omazon Vault")

	// Use secure password reading instead of Scanln
	password := auth.ReadPasswordSecurely("Enter your Vault Password: ")

	// Random salt generation
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		log.Fatal("Error generating salt:", err)
	}

	// Key derivation with Argon2ID
	mKey := crypto.DeriveMasterKey(password, salt)

	// Key generation
	priv, pub, err := crypto.GenerateX25519Keys()
	if err != nil {
		log.Fatal("Error generating X25519 keys:", err)
	}

	// Private key encryption
	encPriv, err := crypto.EncryptPrivateKey(priv, mKey)
	if err != nil {
		log.Fatal("Error protecting private key:", err)
	}

	// Keys sent to Server
	api.RegisterAtServer(token, pub, encPriv, salt)

	creds := auth.Credentials{
		Token:            token,
		Role:             role,
		PublicKey:        base64.StdEncoding.EncodeToString(pub[:]),
		EncryptedPrivKey: base64.StdEncoding.EncodeToString(encPriv),
		Salt:             base64.StdEncoding.EncodeToString(salt),
	}

	_ = auth.SaveSession(creds)
}

func Login() {
	fmt.Println(" Starting secure login process for Omazon Vault...")

	stateBytes := make([]byte, 16)
	_, _ = rand.Read(stateBytes)
	cliState := base64.URLEncoding.EncodeToString(stateBytes)

	type AuthResult struct {
		Token string
		IsNew bool
		Role  string
	}
	authChan := make(chan AuthResult)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatalf("Failed to bind to a dynamic port: %v", err)
	}
	dynamicPort := listener.Addr().(*net.TCPAddr).Port

	srv := &http.Server{
		ReadHeaderTimeout: 3 * time.Second,
	}

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			fmt.Fprintf(w, "Invalid request method. Expected POST.")
			authChan <- AuthResult{}
			return
		}

		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		if err := r.ParseForm(); err != nil {
			fmt.Fprintf(w, "Error parsing form data.")
			authChan <- AuthResult{}
			return
		}

		receivedState := r.FormValue("state")
		if receivedState != cliState {
			fmt.Fprintf(w, "SECURITY ALERT: State mismatch. Possible CSRF attack blocked.")
			authChan <- AuthResult{}
			return
		}

		token := r.FormValue("token")
		isNewStr := r.FormValue("is_new")
		role := r.FormValue("role")
		if role == "" {
			role = "user"
		}

		if token != "" {
			fmt.Fprintf(w, "Login successful! You can close this tab and return to your terminal.")
			authChan <- AuthResult{Token: token, IsNew: (isNewStr == "true"), Role: role}
		} else {
			fmt.Fprintf(w, "Error: Token not received.")
			authChan <- AuthResult{}
		}
	})

	go func() {
		if err := srv.Serve(listener); err != http.ErrServerClosed {
			log.Fatalf("CLI server error: %v", err)
		}
	}()

	urlAPI := fmt.Sprintf("http://localhost:8080/auth/login?cli_port=%d&cli_state=%s",
		dynamicPort, url.QueryEscape(cliState))

	OpenBrowser(urlAPI)

	result := <-authChan
	_ = srv.Shutdown(context.Background())

	if result.Token != "" {
		fmt.Println("\n Login completed successfully!")

		if result.IsNew {
			HandleFirstTimeRegistration(result.Token, result.Role)
		} else {
			fmt.Println(" Welcome back to Omazon Vault!")
			api.SyncKeysFromServer(result.Token, result.Role)
		}
		fmt.Println(" Session securely saved to OS Keyring!")
	} else {
		fmt.Println("\n Login failed or was aborted due to security policies.")
	}
}
