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

func PingAPI() {
	filePath := filepath.Join("credentials", "session.json")
	data, err := os.ReadFile(filePath)
	if err != nil {
		fmt.Println("ERRO: Não tem sessão iniciada.")
		return
	}

	var creds auth.Credentials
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

func SendChunkToAPI(payload map[string]interface{}, token string) bool {
	jsonData, _ := json.Marshal(payload)

	req, _ := http.NewRequest("POST", "http://localhost:8080/api/file", bytes.NewBuffer(jsonData))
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

func RegisterAtServer(token string, pub [32]byte, encPriv []byte, salt []byte) {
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
