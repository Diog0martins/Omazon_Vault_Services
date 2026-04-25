package handlers

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"omazon-vault-services/cli/internal/auth"
	"omazon-vault-services/cli/internal/crypto"
)

func ShareInternal() {
	fmt.Println("\nSharing File with a User")

	fmt.Print("File ID: ")
	var fileID string
	fmt.Scanln(&fileID)

	fmt.Print("User email: ")
	var targetemail string
	fmt.Scanln(&targetemail)

	fmt.Print("Permission (READ/WRITE): ")
	var permission string
	fmt.Scanln(&permission)

	if permission != "READ" && permission != "WRITE" {
		permission = "READ"
	}

	token := auth.GetSessionToken()
	if token == "" {
		fmt.Println("Do a login first.")
		return
	}

	client := &http.Client{}

	pubKeyUrl := fmt.Sprintf("http://localhost:8080/api/users/%s/public-key", targetemail)
	reqPK, _ := http.NewRequest("GET", pubKeyUrl, nil)
	reqPK.Header.Set("Authorization", "Bearer "+token)

	respPK, err := client.Do(reqPK)
	if err != nil {
		fmt.Println("Network Error")
		return
	}
	defer respPK.Body.Close()

	if auth.HandleSessionExpiration(respPK.StatusCode) {
		return
	}

	if respPK.StatusCode != http.StatusOK {
		serverMessage, _ := io.ReadAll(respPK.Body)
		fmt.Printf("The server refused the request (Status %d):\n", respPK.StatusCode)
		fmt.Printf("Message: %s\n", string(serverMessage))
		return
	}

	var pkResp struct {
		PublicKey string `json:"public_key"`
	}
	json.NewDecoder(respPK.Body).Decode(&pkResp)

	targetPubKeyBytes, _ := base64.StdEncoding.DecodeString(pkResp.PublicKey)
	var targetPubKey [32]byte
	copy(targetPubKey[:], targetPubKeyBytes)

	dlUrl := fmt.Sprintf("http://localhost:8080/api/files/%s", fileID)
	reqDL, _ := http.NewRequest("GET", dlUrl, nil)
	reqDL.Header.Set("Authorization", "Bearer "+token)

	respDL, err := client.Do(reqDL)
	if err != nil {
		fmt.Println("Network Error")
		return
	}
	defer respDL.Body.Close()

	if respDL.StatusCode != http.StatusOK {
		serverMessage, _ := io.ReadAll(respDL.Body)
		fmt.Printf("The server refused the request (Status %d):\n", respDL.StatusCode)
		fmt.Printf("Message: %s\n", string(serverMessage))
		return
	}

	var dlResp DownloadResponse
	json.NewDecoder(respDL.Body).Decode(&dlResp)

	password := auth.ReadPasswordSecurely("Enter your Vault Password: ")

	creds, _ := auth.LoadLocalCredentials()
	saltBytes, _ := base64.StdEncoding.DecodeString(creds.Salt)
	masterKey := crypto.DeriveMasterKey(password, saltBytes)
	encPrivBytes, _ := base64.StdEncoding.DecodeString(creds.EncryptedPrivKey)
	privKey, err := crypto.DecryptPrivateKey(encPrivBytes, masterKey)
	if err != nil {
		fmt.Println("Wrong password")
		return
	}

	dekEncBytes, _ := base64.StdEncoding.DecodeString(dlResp.FileKey)
	dekOldNonce, _ := base64.StdEncoding.DecodeString(dlResp.FileKeyNonce)

	dek, err := crypto.DecryptDEKWithPrivateKey(dekEncBytes, dekOldNonce, privKey)
	if err != nil {
		fmt.Println("Error decrypting the file")
		return
	}

	newEncryptedDEK, dekNonce, _ := crypto.EncryptDEKWithPublicKey(dek, targetPubKey)

	payload := map[string]string{
		"file_id":        fileID,
		"target_email":   targetemail,
		"permission":     permission,
		"encrypted_dek":  base64.StdEncoding.EncodeToString(newEncryptedDEK),
		"file_key_nonce": base64.StdEncoding.EncodeToString(dekNonce),
	}
	jsonData, _ := json.Marshal(payload)

	reqShare, _ := http.NewRequest("POST", "http://localhost:8080/api/share", bytes.NewBuffer(jsonData))
	reqShare.Header.Set("Content-Type", "application/json")
	reqShare.Header.Set("Authorization", "Bearer "+token)

	respShare, err := client.Do(reqShare)
	if err != nil {
		fmt.Println("Error registering at server")
		return
	}
	defer respShare.Body.Close()

	if respShare.StatusCode != http.StatusOK && respShare.StatusCode != http.StatusCreated {
		serverMessage, _ := io.ReadAll(respShare.Body)
		fmt.Printf("The server refused the request (Status %d):\n", respShare.StatusCode)
		fmt.Printf("Message: %s\n", string(serverMessage))
		return
	}

	fmt.Println("The file has been shared.")
}
