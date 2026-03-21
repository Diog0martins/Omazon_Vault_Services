package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/sqweek/dialog"
)

type Credentials struct {
	Token            string `json:"token"`
	IsNew            bool   `json:"is_new_user"`
	PublicKey        string `json:"public_key"`
	EncryptedPrivKey string `json:"encrypted_private_key"`
	Salt             string `json:"salt"`
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Uso: go run cli/main.go <comando>")
		fmt.Println("Comandos disponíveis: login, ping")
		return
	}

	comando := os.Args[1]

	switch comando {
	case "login":
		login()
	case "ping":
		pingAPI()
	case "status":
		status()
	case "logout":
		logout()
	default:
		fmt.Printf(" Comando desconhecido: '%s'\n", comando)
		fmt.Println(" Comandos disponíveis: login, logout, status, ping")
	}
}

func pingAPI() {
	filePath := filepath.Join("credentials", "session.json")
	data, err := os.ReadFile(filePath)
	if err != nil {
		fmt.Println("ERRO: Não tem sessão iniciada.")
		return
	}

	var creds Credentials
	if err := json.Unmarshal(data, &creds); err != nil {
		fmt.Println("ERRO: Erro ao ler as credenciais.")
		return
	}

	req, err := http.NewRequest("GET", "http://localhost:8080/api/ping", nil)
	if err != nil {
		log.Fatal(err)
	}

	req.Header.Add("Authorization", "Bearer "+creds.Token)

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		log.Fatalf("Erro ao contactar a API: %v", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode == 200 {
		fmt.Println(" SUCESSO! Acesso concedido à API!")
		fmt.Println("Resposta da API:", string(body))
	} else {
		fmt.Printf(" ACESSO NEGADO (Código %d): %s\n", resp.StatusCode, string(body))
	}
}

func login() {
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
	openBrowser(urlAPI)

	result := <-authChan
	srv.Shutdown(context.Background())

	if result.Token != "" {
		fmt.Println("\n Login concluído com sucesso!")

		if result.IsNew {
			handleFirstTimeRegistration(result.Token)
		} else {
			fmt.Println(" Bem-vindo de volta! O teu Vault está pronto a usar.")
		}

		if err := saveTokenLocally(result.Token); err != nil {
			fmt.Printf(" AVISO: Não foi possível guardar o token: %v\n", err)
		} else {
			fmt.Println(" Sessão guardada localmente em: credentials/session.json")
		}
		showInteractiveMenu()
	} else {
		fmt.Println("\n Falha no login. Nenhum token recebido.")
	}
}

func status() {
	filePath := filepath.Join("credentials", "session.json")

	data, err := os.ReadFile(filePath)
	if err != nil {
		fmt.Println(" Estado: Desligado (Offline).")
		return
	}

	var creds Credentials
	if err := json.Unmarshal(data, &creds); err != nil {
		fmt.Println(" O ficheiro de sessão está corrompido.")
		return
	}

	fmt.Println(" Estado: Ligado (Online).")
	fmt.Printf(" Chave de acesso detetada (Início: %s...)\n", creds.Token[:15])
}

func logout() {
	filePath := filepath.Join("credentials", "session.json")
	err := os.Remove(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			fmt.Println(" Nenhuma sessão ativa encontrada.")
		} else {
			fmt.Printf(" Erro ao fazer logout: %v\n", err)
		}
		return
	}

	fmt.Println(" Logout efetuado com sucesso!")
}

func saveTokenLocally(token string) error {
	credDir := "credentials"
	if err := os.MkdirAll(credDir, 0700); err != nil {
		return err
	}
	creds := Credentials{Token: token}
	data, err := json.MarshalIndent(creds, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(credDir, "session.json"), data, 0600)
}

func openBrowser(url string) {
	var err error
	switch runtime.GOOS {
	case "windows":
		err = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	case "darwin":
		err = exec.Command("open", url).Start()
	case "linux":
		err = exec.Command("xdg-open", url).Start()
	}
	if err != nil {
		fmt.Printf("Abre este link no browser: %s\n", url)
	}
}

func handleFirstTimeRegistration(token string) {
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
	mKey := DeriveMasterKey(password, salt)

	// Key generation
	priv, pub, err := GenerateX25519Keys()
	if err != nil {
		log.Fatal("Erro ao gerar chaves X25519:", err)
	}

	// Private key encryption
	encPriv, err := EncryptPrivateKey(priv, mKey)
	if err != nil {
		log.Fatal("Erro ao proteger a chave privada:", err)
	}

	// Keys sent to Server
	registerAtServer(token, pub, encPriv, salt)

	creds := Credentials{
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

func registerAtServer(token string, pub [32]byte, encPriv []byte, salt []byte) {
	fmt.Println("[*] A enviar dados seguros para o servidor...")

	// Convert bytes to text
	pubBase64 := base64.StdEncoding.EncodeToString(pub[:])
	encPrivBase64 := base64.StdEncoding.EncodeToString(encPriv)
	saltBase64 := base64.StdEncoding.EncodeToString(salt)

	// Create JSON structure
	payload := map[string]string{
		"public_key":            pubBase64,
		"encrypted_private_key": encPrivBase64,
		"salt":                  saltBase64,
	}

	// Convert to real JSON
	jsonData, err := json.Marshal(payload)
	if err != nil {
		log.Fatal("Erro ao preparar os dados para envio:", err)
	}

	fmt.Println("\n[TESTE] JSON que vai ser enviado para a API:")
	fmt.Println(string(jsonData))
	fmt.Println("\n[TESTE] Parando por aqui porque a API ainda não existe.")
	// Prepare http request
	req, err := http.NewRequest("POST", "http://localhost:8080/api/register", bytes.NewBuffer(jsonData))
	if err != nil {
		log.Fatal("Erro ao criar pedido HTTP:", err)
	}

	// Add header
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)

	//Send the request
	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		log.Fatal("Erro ao contactar o servidor:", err)
	}
	defer resp.Body.Close()

	// verify if server accept
	if resp.StatusCode == http.StatusCreated || resp.StatusCode == http.StatusOK {
		fmt.Println("[+] SUCESSO! Chaves guardadas no servidor. O teu Vault está pronto a usar.")
	} else {
		fmt.Printf("[-] ERRO DO SERVIDOR: O servidor respondeu com o código %d\n", resp.StatusCode)
	}
}

func showInteractiveMenu() {
	for {
		fmt.Println(" 1. Upload a File")
		fmt.Println(" 2. Download a File")
		fmt.Println(" 3. Share Files")
		fmt.Println(" 4. Session Status")
		fmt.Println(" 5. Logout")

		var choice string
		fmt.Scanln(&choice)

		switch choice {
		case "1":
			uploadFile()

		case "2":
			fmt.Println("\n[Em breve]")

		case "3":
			fmt.Println("\n[Em breve]")

		case "4":
			fmt.Println()
			status()

		case "5":
			fmt.Println("\n Thanks for using Omazon Vault.")
			logout()
			return
		default:
			fmt.Println("\n Invalid Option!")
		}
	}
}

func uploadFile() {
	fmt.Println("Upload a File")

	filePath, err := dialog.File().Title("Omazon Vault: Chosse a file").Load()
	if err != nil {
		fmt.Println(" No file selected.")
		return
	}

	fmt.Printf("Selected File: %s\n", filePath)

	fileContent, err := os.ReadFile(filePath)
	if err != nil {
		fmt.Printf("Error reading the file: %v\n", err)
		return
	}

	dek, err := GenerateDEK()
	if err != nil {
		fmt.Printf("Error generating  DEK: %v\n", err)
		return
	}

	encryptedContent, err := EncryptFileContent(fileContent, dek)
	if err != nil {
		fmt.Printf("Error encrypting the file: %v\n", err)
		return
	}

	myPubKey := getMyPublicKey()
	protectedDEK, err := EncryptDEKWithPublicKey(dek, myPubKey)
	if err != nil {
		fmt.Printf(" Error proteting the DEK: %v\n", err)
		return
	}

	fileBase64 := base64.StdEncoding.EncodeToString(encryptedContent)
	dekBase64 := base64.StdEncoding.EncodeToString(protectedDEK)

	payload := map[string]string{

		"file_data":     fileBase64,
		"encrypted_dek": dekBase64,
	}

	jsonData, err := json.Marshal(payload)
	if err != nil {
		fmt.Printf(" Error on JSON: %v\n", err)
		return
	}

	token := getSessionToken()
	if token == "" {
		fmt.Println("First you need to do a login!")
		return
	}

	req, err := http.NewRequest("POST", "http://localhost:8080/api/upload", bytes.NewBuffer(jsonData))
	if err != nil {
		fmt.Printf("Error on the request: %v\n", err)
		return
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		fmt.Printf(" API is offline: (%v)\n", err)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusCreated {
		fmt.Println("File uploaded with success")
	} else {
		body, _ := io.ReadAll(resp.Body)
		fmt.Printf(" Server Error (Código %d): %s\n", resp.StatusCode, string(body))
	}
}

func getMyPublicKey() [32]byte {
	var pubKey [32]byte

	filePath := filepath.Join("credentials", "session.json")
	data, err := os.ReadFile(filePath)
	if err != nil {
		fmt.Println("Error reading JSON.")
		return pubKey
	}

	var creds Credentials
	if err := json.Unmarshal(data, &creds); err != nil {
		fmt.Println("Error session.json")
		return pubKey
	}

	pubBytes, err := base64.StdEncoding.DecodeString(creds.PublicKey)
	if err != nil || len(pubBytes) != 32 {
		fmt.Println("Error: you don't have a private key")
		return pubKey
	}

	copy(pubKey[:], pubBytes)
	return pubKey
}

func getSessionToken() string {
	filePath := filepath.Join("credentials", "session.json")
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
