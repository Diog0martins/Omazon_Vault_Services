package ui

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"omazon-vault-services/cli/internal/api"
	"omazon-vault-services/cli/internal/auth"
	"omazon-vault-services/cli/internal/crypto"
	"omazon-vault-services/cli/internal/handlers"
	"os"
	"path/filepath"
	"time"
)

func ShowInteractiveMenu() {
	for {
		fmt.Println("\n--- OMAZON VAULT ---")
		fmt.Println(" 1. Upload a File")
		fmt.Println(" 2. Download a File")
		fmt.Println(" 3. Share Files with User")
		fmt.Println(" 4. Share Anonymous link")
		fmt.Println(" 5. List Files")
		fmt.Println(" 6. Delete File")
		fmt.Println(" 7. Session Status")
		fmt.Println(" 8. Logout")

		var choice string
		fmt.Print("> ")
		_, _ = fmt.Scanln(&choice)

		switch choice {
		case "1":
			handlers.UploadFile()

		case "2":
			handlers.DownloadFile()

		case "3":
			handlers.CreateShareLinkForUser()

		case "4":
			fmt.Println(" In development...")

		case "5":
			handlers.ListFiles()

		case "6":
			handlers.DeleteFile()

		case "7":
			fmt.Println()
			auth.Status()

		case "8":
			fmt.Println("\n Thanks for using Omazon Vault.")
			auth.Logout()
			return

		default:
			fmt.Println("\n Invalid Option!")
		}
	}
}

func HandleFirstTimeRegistration(token string) {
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
		PublicKey:        base64.StdEncoding.EncodeToString(pub[:]),
		EncryptedPrivKey: base64.StdEncoding.EncodeToString(encPriv),
		Salt:             base64.StdEncoding.EncodeToString(salt),
	}

	credDir := "credentials"
	_ = os.MkdirAll(credDir, 0700)
	data, _ := json.MarshalIndent(creds, "", "  ")
	_ = os.WriteFile(filepath.Join(credDir, "session.json"), data, 0600)
}

func Login() {
	fmt.Println(" Starting login process for Omazon Vault...")

	type AuthResult struct {
		Token string
		IsNew bool
	}
	authChan := make(chan AuthResult)
	srv := &http.Server{
		Addr:              ":9999",
		ReadHeaderTimeout: 3 * time.Second,
	}

	/* 	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		token := r.URL.Query().Get("token")
		isNewStr := r.URL.Query().Get("is_new")

		if token != "" {
			fmt.Fprintf(w, "Login successful! You can close this tab and return to your terminal.")
			authChan <- AuthResult{Token: token, IsNew: (isNewStr == "true")}
		} else {
			fmt.Fprintf(w, "Error: Token not received.")
			authChan <- AuthResult{Token: "", IsNew: false}
		}
	}) */

	// Start the HTTP server in a separate goroutine to handle the callback from the browser.
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		// Only accept POST requests
		if r.Method != http.MethodPost {
			fmt.Fprintf(w, "Invalid request method. Expected POST.")
			authChan <- AuthResult{Token: "", IsNew: false}
			return
		}

		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

		// Parse the form data
		if err := r.ParseForm(); err != nil {
			fmt.Fprintf(w, "Error parsing form data.")
			authChan <- AuthResult{Token: "", IsNew: false}
			return
		}

		token := r.FormValue("token")
		isNewStr := r.FormValue("is_new")

		if token != "" {
			fmt.Fprintf(w, "Login successful! You can close this tab and return to your terminal.")
			authChan <- AuthResult{Token: token, IsNew: (isNewStr == "true")}
		} else {
			fmt.Fprintf(w, "Error: Token not received.")
			authChan <- AuthResult{Token: "", IsNew: false}
		}
	})

	go func() {
		if err := srv.ListenAndServe(); err != http.ErrServerClosed {
			log.Fatalf("CLI server error: %v", err)
		}
	}()

	urlAPI := "http://localhost:8080/auth/login"
	OpenBrowser(urlAPI)

	result := <-authChan
	_ = srv.Shutdown(context.Background())

	if result.Token != "" {
		fmt.Println("\n Login completed successfully!")

		if result.IsNew {
			HandleFirstTimeRegistration(result.Token)
		} else {
			fmt.Println(" Welcome back! Your Vault is ready to use.")
		}

		if err := auth.SaveTokenLocally(result.Token); err != nil {
			fmt.Printf(" WARNING: Could not save the token: %v\n", err)
		} else {
			fmt.Println(" Session saved locally at: credentials/session.json")
		}
	} else {
		fmt.Println("\n Login failed. No token received.")
	}
}
