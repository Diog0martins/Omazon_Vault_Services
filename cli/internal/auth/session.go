package auth

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

type Credentials struct {
	Token            string `json:"token"`
	IsNew            bool   `json:"is_new_user"`
	PublicKey        string `json:"public_key"`
	EncryptedPrivKey string `json:"encrypted_private_key"`
	Salt             string `json:"salt"`
}

func SaveTokenLocally(token string) error {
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

func GetSessionToken() string {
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

func Logout() {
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

func Status() {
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

func LoadLocalCredentials() (Credentials, error) {
	var creds Credentials
	data, err := os.ReadFile(filepath.Join("credentials", "session.json"))
	if err != nil {
		return creds, err
	}
	err = json.Unmarshal(data, &creds)
	return creds, err
}

func GetMyPublicKey() [32]byte {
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
