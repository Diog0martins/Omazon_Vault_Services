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
	"strings"

	"github.com/sqweek/dialog"
)

type Credentials struct {
	Token            string `json:"token"`
	IsNew            bool   `json:"is_new_user"`
	PublicKey        string `json:"public_key"`
	EncryptedPrivKey string `json:"encrypted_private_key"`
	Salt             string `json:"salt"`
}

type DownloadResponse struct {
	EncryptedDEK string   `json:"encrypted_dek"`
	Chunks       []string `json:"chunks"`
}

func main() {
	if len(os.Args) > 1 && strings.HasPrefix(os.Args[1], "omazon://") {
		clickedLink := os.Args[1]

		downloadFromLink(clickedLink)
		fmt.Println("\nPressiona ENTER para sair...")
		fmt.Scanln()
		return
	}

	if len(os.Args) < 2 {
		fmt.Println("Uso: go run cli/main.go <comando>")
		fmt.Println("Comandos disponíveis: login, ping")
		return
	}
	comando := os.Args[1]

	switch comando {
	case "login":
		login()
		showInteractiveMenu()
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
		fmt.Println(" 3. Share Files with User")
		fmt.Println(" 4. Share Anonimous link")
		fmt.Println(" 5. Session Status")
		fmt.Println(" 6. Logout")

		var choice string
		fmt.Scanln(&choice)

		switch choice {
		case "1":
			uploadFile()

		case "2":
			downloadFile()

		case "3":
			createShareLinkForUser()
		case "4":

		case "5":
			fmt.Println()
			status()

		case "6":
			fmt.Println("\n Thanks for using Omazon Vault.")
			logout()
			return
		default:
			fmt.Println("\n Invalid Option!")
		}
	}
}

func uploadFile() {
	fmt.Println("UPLOAD File")

	filePath, err := dialog.File().Title("Omazon Vault: Choose a file").Load()
	if err != nil {
		fmt.Println(" No file selected.")
		return
	}

	file, err := os.Open(filePath)
	if err != nil {
		fmt.Printf(" Error opening the file: %v\n", err)
		return
	}
	defer file.Close()

	dek, _ := GenerateDEK()
	myPubKey := getMyPublicKey()
	protectedDEK, _ := EncryptDEKWithPublicKey(dek, myPubKey)
	dekBase64 := base64.StdEncoding.EncodeToString(protectedDEK)

	fileName := filepath.Base(filePath)
	encryptedName, _ := EncryptFileContent([]byte(fileName), dek)
	nameBase64 := base64.StdEncoding.EncodeToString(encryptedName)

	const chunkSize = 1024 * 1024
	buffer := make([]byte, chunkSize)
	chunkIndex := 0

	token := getSessionToken()
	if token == "" {
		fmt.Println(" First you need to login!")
		return
	}

	fmt.Printf("[*] Uploading %s in chunks...\n", fileName)

	for {
		bytesRead, err := file.Read(buffer)
		isLast := (err == io.EOF)

		var contentToEncrypt []byte
		var paddingUsed int = 0

		if isLast {

			finalBlock := make([]byte, chunkSize)
			copy(finalBlock, buffer[:bytesRead])

			paddingUsed = chunkSize - bytesRead
			finalBlock[chunkSize-1] = byte(paddingUsed)

			contentToEncrypt = finalBlock
		} else {
			contentToEncrypt = buffer[:bytesRead]
		}

		encryptedChunk, _ := EncryptFileContent(contentToEncrypt, dek)

		payload := map[string]interface{}{
			"encrypted_name": nameBase64,
			"chunk_data":     base64.StdEncoding.EncodeToString(encryptedChunk),
			"encrypted_dek":  dekBase64,
			"chunk_index":    chunkIndex,
			"is_last":        isLast,
		}

		success := sendChunkToAPI(payload, token)
		if !success {
			fmt.Println("\n Upload failed during chunk transmission.")
			return
		}

		if isLast {
			break
		}
		chunkIndex++
		fmt.Printf("\r[*] Sent chunk %d...", chunkIndex)
	}

	fmt.Println("\n File uploaded with success (Size obfuscated)!")
}

func sendChunkToAPI(payload map[string]interface{}, token string) bool {
	jsonData, _ := json.Marshal(payload)

	req, _ := http.NewRequest("POST", "http://localhost:8080/api/upload", bytes.NewBuffer(jsonData))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil || (resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated) {
		return false
	}
	defer resp.Body.Close()
	return true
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

func downloadFile() {
	fmt.Println("\n DOWNLOAD File ")

	fmt.Print("File ID: ")
	var fileID string
	fmt.Scanln(&fileID)

	token := getSessionToken()
	url := fmt.Sprintf("http://localhost:8080/api/download/%s", fileID)

	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("Authorization", "Bearer "+token)

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		fmt.Println(" Error contacting API")
		return
	}
	defer resp.Body.Close()

	var responseData struct {
		EncryptedDEK string   `json:"encrypted_dek"`
		Chunks       []string `json:"chunks"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&responseData); err != nil {
		fmt.Printf(" Error reading Server data: %v\n", err)
		return
	}

	fmt.Print("\nVault Password: ")
	var password string
	fmt.Scanln(&password)

	creds, _ := loadLocalCredentials()
	saltBytes, _ := base64.StdEncoding.DecodeString(creds.Salt)
	masterKey := DeriveMasterKey(password, saltBytes)
	encPrivBytes, _ := base64.StdEncoding.DecodeString(creds.EncryptedPrivKey)
	privKey, err := DecryptPrivateKey(encPrivBytes, masterKey)
	if err != nil {
		fmt.Println(" Incorrect Password!")
		return
	}

	savePath, err := dialog.File().Title("Guardar ficheiro").Save()
	if err != nil {
		fmt.Println(" Download Cancelled.")
		return
	}

	outFile, err := os.Create(savePath)
	if err != nil {
		fmt.Printf(" Error creating file: %v\n", err)
		return
	}
	defer outFile.Close()

	dekEncBytes, _ := base64.StdEncoding.DecodeString(responseData.EncryptedDEK)
	dek, err := DecryptDEKWithPrivateKey(dekEncBytes, privKey)
	if err != nil {
		fmt.Println("Error to decipher.")
		return
	}

	for i, chunkBase64 := range responseData.Chunks {
		isLast := (i == len(responseData.Chunks)-1)

		chunkEncBytes, _ := base64.StdEncoding.DecodeString(chunkBase64)

		decryptedChunk, err := DecryptFileContent(chunkEncBytes, dek)
		if err != nil {
			fmt.Printf(" Chunk Error %d\n", i)
			return
		}

		if isLast {
			paddingSize := int(decryptedChunk[len(decryptedChunk)-1])
			realDataSize := len(decryptedChunk) - paddingSize

			if realDataSize < 0 {
				realDataSize = 0
			}

			decryptedChunk = decryptedChunk[:realDataSize]
		}

		outFile.Write(decryptedChunk)
	}

	fmt.Println("File transferred!")
}

func loadLocalCredentials() (Credentials, error) {
	var creds Credentials
	data, err := os.ReadFile(filepath.Join("credentials", "session.json"))
	if err != nil {
		return creds, err
	}
	err = json.Unmarshal(data, &creds)
	return creds, err
}

func createShareLinkForUser() {
	fmt.Println("\n Generating Share Link")

	fmt.Print("File ID ")
	var fileID string
	fmt.Scanln(&fileID)

	fmt.Print(" User email:")
	var targetemail string
	fmt.Scanln(&targetemail)

	token := getSessionToken()
	if token == "" {
		fmt.Println("Do a login first.")
		return
	}

	client := &http.Client{}

	// 1. Obter a Chave Pública do Destinatário
	pubKeyUrl := fmt.Sprintf("http://localhost:8080/api/users/%s/public-key", targetemail)
	reqPK, _ := http.NewRequest("GET", pubKeyUrl, nil)
	reqPK.Header.Set("Authorization", "Bearer "+token)

	respPK, err := client.Do(reqPK)
	if err != nil || respPK.StatusCode != http.StatusOK {
		fmt.Println("User not found")
		return
	}
	defer respPK.Body.Close()

	var pkResp struct {
		PublicKey string `json:"public_key"`
	}
	json.NewDecoder(respPK.Body).Decode(&pkResp)

	targetPubKeyBytes, _ := base64.StdEncoding.DecodeString(pkResp.PublicKey)
	var targetPubKey [32]byte
	copy(targetPubKey[:], targetPubKeyBytes)

	dlUrl := fmt.Sprintf("http://localhost:8080/api/download/%s", fileID)
	reqDL, _ := http.NewRequest("GET", dlUrl, nil)
	reqDL.Header.Set("Authorization", "Bearer "+token)

	respDL, err := client.Do(reqDL)
	if err != nil || respDL.StatusCode != http.StatusOK {
		fmt.Println("File not found")
		return
	}
	defer respDL.Body.Close()

	var dlResp DownloadResponse
	json.NewDecoder(respDL.Body).Decode(&dlResp)

	fmt.Print(" Vault Password; ")
	var password string
	fmt.Scanln(&password)

	creds, _ := loadLocalCredentials()
	saltBytes, _ := base64.StdEncoding.DecodeString(creds.Salt)
	masterKey := DeriveMasterKey(password, saltBytes)
	encPrivBytes, _ := base64.StdEncoding.DecodeString(creds.EncryptedPrivKey)
	privKey, err := DecryptPrivateKey(encPrivBytes, masterKey)
	if err != nil {
		fmt.Println("Wrong password")
		return
	}

	dekEncBytes, _ := base64.StdEncoding.DecodeString(dlResp.EncryptedDEK)
	dek, err := DecryptDEKWithPrivateKey(dekEncBytes, privKey)
	if err != nil {
		fmt.Println("Error decrypting the file")
		return
	}

	newEncryptedDEK, _ := EncryptDEKWithPublicKey(dek, targetPubKey)

	payload := map[string]string{
		"file_id":       fileID,
		"target_email":  targetemail,
		"encrypted_dek": base64.StdEncoding.EncodeToString(newEncryptedDEK),
	}
	jsonData, _ := json.Marshal(payload)

	reqShare, _ := http.NewRequest("POST", "http://localhost:8080/api/share", bytes.NewBuffer(jsonData))
	reqShare.Header.Set("Content-Type", "application/json")
	reqShare.Header.Set("Authorization", "Bearer "+token)

	respShare, err := client.Do(reqShare)
	if err != nil || (respShare.StatusCode != http.StatusOK && respShare.StatusCode != http.StatusCreated) {
		fmt.Println("Error registing at server")
		return
	}
	defer respShare.Body.Close()

	shareLink := fmt.Sprintf("omazon://download/%s", fileID)

	fmt.Printf("\n👉 %s 👈\n\n", shareLink)
}

func downloadFromLink(shareLink string) {

	if !strings.HasPrefix(shareLink, "omazon://download/") {
		fmt.Println("Invalid Link")
		return
	}
	fileID := strings.TrimPrefix(shareLink, "omazon://download/")

	token := getSessionToken()
	if token == "" {

		login()

		token = getSessionToken()
		if token == "" {
			fmt.Println("Failed Login! Download Canceled")
			return
		}
	}

	url := fmt.Sprintf("http://localhost:8080/api/download/%s", fileID)
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("Authorization", "Bearer "+token)

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		fmt.Println("File Not found")
		return
	}
	defer resp.Body.Close()

	var dlResp DownloadResponse
	if err := json.NewDecoder(resp.Body).Decode(&dlResp); err != nil {
		fmt.Println("Error")
		return
	}

	fmt.Print("\nVault Password: ")
	var password string
	fmt.Scanln(&password)

	creds, _ := loadLocalCredentials()
	saltBytes, _ := base64.StdEncoding.DecodeString(creds.Salt)
	masterKey := DeriveMasterKey(password, saltBytes)
	encPrivBytes, _ := base64.StdEncoding.DecodeString(creds.EncryptedPrivKey)
	privKey, err := DecryptPrivateKey(encPrivBytes, masterKey)
	if err != nil {
		fmt.Println("Wrong Password")
		return
	}

	dekEncBytes, _ := base64.StdEncoding.DecodeString(dlResp.EncryptedDEK)
	dek, err := DecryptDEKWithPrivateKey(dekEncBytes, privKey)
	if err != nil {
		fmt.Println("Error decrypting the file ")
		return
	}

	savePath, err := dialog.File().Title("Guardar ficheiro partilhado").Save()
	if err != nil {
		return
	}

	outFile, _ := os.Create(savePath)
	defer outFile.Close()

	for i, chunkBase64 := range dlResp.Chunks {
		chunkEncBytes, _ := base64.StdEncoding.DecodeString(chunkBase64)
		decryptedChunk, _ := DecryptFileContent(chunkEncBytes, dek)

		if i == len(dlResp.Chunks)-1 {
			paddingSize := int(decryptedChunk[len(decryptedChunk)-1])
			realDataSize := len(decryptedChunk) - paddingSize
			if realDataSize > 0 {
				decryptedChunk = decryptedChunk[:realDataSize]
			}
		}
		outFile.Write(decryptedChunk)
	}
}
