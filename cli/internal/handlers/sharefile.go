package handlers

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"omazon-vault-services/cli/internal/auth"
	"omazon-vault-services/cli/internal/crypto"
	"os"
	"strings"

	"github.com/sqweek/dialog"
)

func CreateShareLinkForUser() {
	fmt.Println("\n Generating Share Link")

	fmt.Print("File ID ")
	var fileID string
	fmt.Scanln(&fileID)

	fmt.Print(" User email:")
	var targetemail string
	fmt.Scanln(&targetemail)

	token := auth.GetSessionToken()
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

	creds, _ := auth.LoadLocalCredentials()
	saltBytes, _ := base64.StdEncoding.DecodeString(creds.Salt)
	masterKey := crypto.DeriveMasterKey(password, saltBytes)
	encPrivBytes, _ := base64.StdEncoding.DecodeString(creds.EncryptedPrivKey)
	privKey, err := crypto.DecryptPrivateKey(encPrivBytes, masterKey)
	if err != nil {
		fmt.Println("Wrong password")
		return
	}

	dekEncBytes, _ := base64.StdEncoding.DecodeString(dlResp.EncryptedDEK)
	dek, err := crypto.DecryptDEKWithPrivateKey(dekEncBytes, privKey)
	if err != nil {
		fmt.Println("Error decrypting the file")
		return
	}

	newEncryptedDEK, dekNonce, _ := crypto.EncryptDEKWithPublicKey(dek, targetPubKey)

	payload := map[string]string{
		"file_id":        fileID,
		"target_email":   targetemail,
		"encrypted_dek":  base64.StdEncoding.EncodeToString(newEncryptedDEK),
		"file_key_nonce": base64.StdEncoding.EncodeToString(dekNonce), // Adiciona só esta linha!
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

	fmt.Printf("\n %s\n", shareLink)
}

func DownloadFromLink(shareLink string) {

	if !strings.HasPrefix(shareLink, "omazon://download/") {
		fmt.Println("Invalid Link")
		return
	}
	fileID := strings.TrimPrefix(shareLink, "omazon://download/")

	token := auth.GetSessionToken()
	if token == "" {
		token = auth.GetSessionToken()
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

	creds, _ := auth.LoadLocalCredentials()
	saltBytes, _ := base64.StdEncoding.DecodeString(creds.Salt)
	masterKey := crypto.DeriveMasterKey(password, saltBytes)
	encPrivBytes, _ := base64.StdEncoding.DecodeString(creds.EncryptedPrivKey)
	privKey, err := crypto.DecryptPrivateKey(encPrivBytes, masterKey)
	if err != nil {
		fmt.Println("Wrong Password")
		return
	}

	dekEncBytes, _ := base64.StdEncoding.DecodeString(dlResp.EncryptedDEK)
	dek, err := crypto.DecryptDEKWithPrivateKey(dekEncBytes, privKey)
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
		decryptedChunk, _ := crypto.DecryptFileContent(chunkEncBytes, dek)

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
