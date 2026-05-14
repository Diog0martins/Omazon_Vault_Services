package handlers

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"omazon-vault-services/cli/pkg/auth"
	"omazon-vault-services/cli/pkg/crypto"
	"os"
	"strings"

	"github.com/sqweek/dialog"
	"golang.org/x/crypto/chacha20poly1305"
)

func CreatePublicLink() {
	fmt.Println("\n Generating Anonymous Link")

	fmt.Print("File ID: ")
	var fileID string
	fmt.Scanln(&fileID)

	token := auth.GetSessionToken()
	if token == "" {
		fmt.Println(" Need to login first")
		return
	}

	client := &http.Client{}
	dlUrl := fmt.Sprintf("http://localhost:8080/api/files/%s", fileID)
	reqDL, _ := http.NewRequest("GET", dlUrl, nil)
	reqDL.Header.Set("Authorization", "Bearer "+token)

	respDL, err := client.Do(reqDL)
	if err != nil {
		return
	}
	defer respDL.Body.Close()

	if auth.HandleSessionExpiration(respDL.StatusCode) {
		return
	}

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
		fmt.Println(" Error decrypting the file key")
		return
	}

	publicToken := make([]byte, 32)
	rand.Read(publicToken)

	aead, _ := chacha20poly1305.NewX(publicToken)
	publicNonce := make([]byte, aead.NonceSize())
	rand.Read(publicNonce)
	publicEncryptedDEK := aead.Seal(nil, publicNonce, dek, nil)

	payload := map[string]string{
		"file_id":              fileID,
		"public_encrypted_dek": base64.StdEncoding.EncodeToString(publicEncryptedDEK),
		"public_dek_nonce":     base64.StdEncoding.EncodeToString(publicNonce),
	}
	jsonData, _ := json.Marshal(payload)

	reqLink, _ := http.NewRequest("POST", "http://localhost:8080/api/public-links", bytes.NewBuffer(jsonData))
	reqLink.Header.Set("Content-Type", "application/json")
	reqLink.Header.Set("Authorization", "Bearer "+token)

	respLink, err := client.Do(reqLink)
	if err != nil {
		return
	}
	defer respLink.Body.Close()

	if auth.HandleSessionExpiration(respLink.StatusCode) {
		return
	}

	if respLink.StatusCode != http.StatusOK && respLink.StatusCode != http.StatusCreated {
		serverMessage, _ := io.ReadAll(respLink.Body)

		fmt.Printf("The server refused the request (Status %d):\n", respLink.StatusCode)
		fmt.Printf("Message: %s\n", string(serverMessage))
		return
	}

	var linkResp struct {
		PublicLinkID string `json:"public_link_id"`
	}

	if err := json.NewDecoder(respLink.Body).Decode(&linkResp); err != nil {
		fmt.Printf("Error reading server response: %v\n", err)
		return
	}

	tokenBase64 := base64.URLEncoding.EncodeToString(publicToken)
	finalLink := fmt.Sprintf("omazon://public/%s#%s", linkResp.PublicLinkID, tokenBase64)

	fmt.Printf("\nGenerated Link:\n%s\n\n", finalLink)
}

func DownloadPublicLink(fullLink string) {

	prefix := "omazon://public/"
	if !strings.HasPrefix(fullLink, prefix) {
		fmt.Println("Invalid format")
		return
	}

	pathAndFragment := strings.TrimPrefix(fullLink, prefix)
	parts := strings.Split(pathAndFragment, "#")
	if len(parts) != 2 {
		fmt.Println("Corrupted link!")
		return
	}

	publicLinkID := parts[0]
	tokenBase64 := parts[1]

	fmt.Printf("\nDownloading %s", publicLinkID)

	publicToken, err := base64.URLEncoding.DecodeString(tokenBase64)
	if err != nil || len(publicToken) != 32 {
		fmt.Println("Secret Key invalid")
		return
	}

	client := &http.Client{}
	url := fmt.Sprintf("http://localhost:8080/api/public-links/%s", publicLinkID)
	req, _ := http.NewRequest("GET", url, nil)

	resp, err := client.Do(req)
	if err != nil {
		fmt.Printf("Network Error: %v\n", err)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		serverMessage, _ := io.ReadAll(resp.Body)

		fmt.Printf("The server refused the request (Status %d):\n", resp.StatusCode)
		fmt.Printf("Message: %s\n", string(serverMessage))
		return
	}

	var dlResp DownloadResponse
	json.NewDecoder(resp.Body).Decode(&dlResp)

	dekEncBytes, _ := base64.StdEncoding.DecodeString(dlResp.FileKey)
	dekNonceBytes, _ := base64.StdEncoding.DecodeString(dlResp.FileKeyNonce)

	aead, _ := chacha20poly1305.NewX(publicToken)
	dek, err := aead.Open(nil, dekNonceBytes, dekEncBytes, nil)
	if err != nil {
		fmt.Println("Error decrypting file")
		return
	}

	savePath, err := dialog.File().Title("Save file as...").Save()
	if err != nil {
		fmt.Println("Download Cancelled.")
		return
	}

	outFile, err := os.Create(savePath)
	if err != nil {
		fmt.Printf(" Error creating file: %v\n", err)
		return
	}
	defer outFile.Close()

	fmt.Println("Decrypting and saving file...")

	type validBlock struct {
		index uint32
		data  []byte
	}
	var fileBlocks []validBlock

	for i, chunkData := range dlResp.Chunks {
		chunkEncBytes, _ := base64.StdEncoding.DecodeString(chunkData.EncryptedChunkData)
		chunkNonceBytes, _ := base64.StdEncoding.DecodeString(chunkData.Nonce)

		decryptedChunk, err := crypto.DecryptFileContent(chunkEncBytes, chunkNonceBytes, dek)
		if err != nil {
			fmt.Printf("Chunk Error %d \n", i+1)
			return
		}

		if decryptedChunk[4] == 1 {
			continue
		}

		chunkIndex := binary.BigEndian.Uint32(decryptedChunk[0:4])

		paddingSize := binary.BigEndian.Uint32(decryptedChunk[len(decryptedChunk)-4:])

		endOfDataIndex := len(decryptedChunk) - 4 - int(paddingSize)
		realData := decryptedChunk[5:endOfDataIndex]

		fileBlocks = append(fileBlocks, validBlock{
			index: chunkIndex,
			data:  realData,
		})

		fmt.Printf("\rProcessed Chunk %d/%d", i+1, len(dlResp.Chunks))
	}

	for i := 0; i < len(fileBlocks)-1; i++ {
		for j := i + 1; j < len(fileBlocks); j++ {
			if fileBlocks[i].index > fileBlocks[j].index {
				fileBlocks[i], fileBlocks[j] = fileBlocks[j], fileBlocks[i]
			}
		}
	}

	for _, block := range fileBlocks {
		outFile.Write(block.data)
	}

	fmt.Println("\nFile transferred and decrypted with success!")
}
