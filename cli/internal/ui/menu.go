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
)

func ShowInteractiveMenu() {
	for {
		fmt.Println(" 1. Upload a File")
		fmt.Println(" 2. Download a File")
		fmt.Println(" 3. Share Files with User")
		fmt.Println(" 4. Share Anonimous link")
		fmt.Println(" 5. Session Status")
		fmt.Println(" 6. Logout")

		var choice string
		fmt.Scanln(&choice)

		switch choice {
		case "1":
			handlers.UploadFile()

		case "2":
			handlers.DownloadFile()

		case "3":
			handlers.CreateShareLinkForUser()
		case "4":

		case "5":
			fmt.Println()
			auth.Status()

		case "6":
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

	fmt.Print("Enter your Vault Password: ")
	var password string
	fmt.Scanln(&password)

	// Random salt generation
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		log.Fatal("Erro ao gerar salt:", err)
	}

	// Key derivation with Argon2ID
	mKey := crypto.DeriveMasterKey(password, salt)

	// Key generation
	priv, pub, err := crypto.GenerateX25519Keys()
	if err != nil {
		log.Fatal("Erro ao gerar chaves X25519:", err)
	}

	// Private key encryption
	encPriv, err := crypto.EncryptPrivateKey(priv, mKey)
	if err != nil {
		log.Fatal("Erro ao proteger a chave privada:", err)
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
	os.MkdirAll(credDir, 0700)
	data, _ := json.MarshalIndent(creds, "", "  ")
	os.WriteFile(filepath.Join(credDir, "session.json"), data, 0600)
}

func Login() {
	fmt.Println(" A iniciar o processo de login no Omazon Vault...")

	type AuthResult struct {
		Token string
		IsNew bool
	}
	authChan := make(chan AuthResult)
	srv := &http.Server{Addr: ":9999"}

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		token := r.URL.Query().Get("token")
		isNewStr := r.URL.Query().Get("is_new")

		if token != "" {
			fmt.Fprintf(w, "Login efetuado com sucesso! Podes fechar este separador e voltar ao teu terminal.")
			authChan <- AuthResult{Token: token, IsNew: (isNewStr == "true")}
		} else {
			fmt.Fprintf(w, "Erro: Token não recebido.")
			authChan <- AuthResult{Token: "", IsNew: false}
		}
	})

	go func() {
		if err := srv.ListenAndServe(); err != http.ErrServerClosed {
			log.Fatalf("Erro no servidor CLI: %v", err)
		}
	}()

	urlAPI := "http://localhost:8080/auth/login"
	OpenBrowser(urlAPI)

	result := <-authChan
	srv.Shutdown(context.Background())

	if result.Token != "" {
		fmt.Println("\n Login concluído com sucesso!")

		if result.IsNew {
			HandleFirstTimeRegistration(result.Token)
		} else {
			fmt.Println(" Bem-vindo de volta! O teu Vault está pronto a usar.")
		}

		if err := auth.SaveTokenLocally(result.Token); err != nil {
			fmt.Printf(" AVISO: Não foi possível guardar o token: %v\n", err)
		} else {
			fmt.Println(" Sessão guardada localmente em: credentials/session.json")
		}
	} else {
		fmt.Println("\n Falha no login. Nenhum token recebido.")
	}
}
