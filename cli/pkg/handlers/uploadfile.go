package handlers

import (
	"bufio"
	"crypto/rand"
	cryptoRand "crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"math/big"
	mathRand "math/rand"
	"net/http"
	"omazon-vault-services/cli/pkg/api"
	"omazon-vault-services/cli/pkg/auth"
	"omazon-vault-services/cli/pkg/crypto"
	"os"
	"strings"
	"time"

	"github.com/sqweek/dialog"
)

type FileMetadata struct {
	FileID      string   `json:"file_id"`
	FileName    string   `json:"file_name"`
	Owner       string   `json:"owner"`
	SharedWith  []string `json:"shared_with"`
	Version     int      `json:"version"`
	Permissions string   `json:"permissions"`
	Timestamp   int64    `json:"timestamp"`
	FileSize    int64    `json:"file_size"`
}

type apiFileInfo struct {
	ID                string  `json:"id"`
	ParentID          *string `json:"parent_id"`
	Version           int     `json:"version"`
	EncryptedMetadata string  `json:"encrypted_metadata"`
	MetadataNonce     string  `json:"metadata_nonce"`
	FileKey           string  `json:"file_key"`
	FileKeyNonce      string  `json:"file_key_nonce"`
}

func UploadFile() {
	fmt.Println("\n--- UPLOAD FILE ---")

	filePath, err := dialog.File().Title("Omazon Vault: Choose a file").Load()
	if err != nil {
		fmt.Println(" No file selected.")
		return
	}

	// #nosec G304
	file, err := os.Open(filePath)
	if err != nil {
		fmt.Printf("Error opening the file: %v\n", err)
		return
	}
	defer file.Close()

	token := auth.GetSessionToken()
	if token == "" {
		fmt.Println("First you need to login!")
		return
	}

	fileInfo, err := file.Stat()
	if err != nil {
		fmt.Println(" Error reading file info.")
		return
	}

	targetFileName := fileInfo.Name()
	var finalParentID *string
	finalVersion := 1

	fmt.Println("\n Checking vault for existing versions...")
	req, _ := http.NewRequest("GET", "http://localhost:8080/api/files", nil)
	req.Header.Set("Authorization", "Bearer "+token)

	client := &http.Client{}
	resp, err := client.Do(req)

	if auth.HandleSessionExpiration(resp.StatusCode) {
		return
	}

	if err == nil && resp.StatusCode == http.StatusOK {
		var vaultFiles map[string]apiFileInfo
		if err := json.NewDecoder(resp.Body).Decode(&vaultFiles); err == nil && len(vaultFiles) > 0 {

			password := auth.ReadPasswordSecurely("Enter your Vault Password to check for collisions: ")
			creds, err := auth.LoadLocalCredentials()
			if err == nil {
				saltBytes, _ := base64.StdEncoding.DecodeString(creds.Salt)
				masterKey := crypto.DeriveMasterKey(password, saltBytes)
				encPrivBytes, _ := base64.StdEncoding.DecodeString(creds.EncryptedPrivKey)
				privKey, err := crypto.DecryptPrivateKey(encPrivBytes, masterKey)

				if err == nil {
					highestVersion := 0
					var matchingParentID string

					for id, f := range vaultFiles {
						dekEncBytes, _ := base64.StdEncoding.DecodeString(f.FileKey)
						dekNonceBytes, _ := base64.StdEncoding.DecodeString(f.FileKeyNonce)

						dek, err := crypto.DecryptDEKWithPrivateKey(dekEncBytes, dekNonceBytes, privKey)
						if err != nil {
							continue
						}

						metaEncBytes, _ := base64.StdEncoding.DecodeString(f.EncryptedMetadata)
						metaNonceBytes, _ := base64.StdEncoding.DecodeString(f.MetadataNonce)

						decMetaBytes, err := crypto.DecryptFileContent(metaEncBytes, metaNonceBytes, dek)
						if err != nil {
							continue
						}

						var meta FileMetadata
						if err := json.Unmarshal(decMetaBytes, &meta); err == nil {
							if meta.FileName == targetFileName {
								currentVersion := f.Version
								if currentVersion == 0 {
									currentVersion = 1
								}

								if currentVersion > highestVersion {
									highestVersion = currentVersion
									if f.ParentID != nil && *f.ParentID != "" {
										matchingParentID = *f.ParentID
									} else {
										matchingParentID = id
									}
								}
							}
						}
					}

					if highestVersion > 0 {
						fmt.Printf("\n[!] File '%s' already exists in your vault (Highest Version: %d).\n", targetFileName, highestVersion)
						fmt.Print("Do you want to upload this as a new version? (y/n): ")

						reader := bufio.NewReader(os.Stdin)
						response, _ := reader.ReadString('\n')
						response = strings.TrimSpace(strings.ToLower(response))

						if response == "y" || response == "yes" {
							finalVersion = highestVersion + 1
							finalParentID = &matchingParentID
							fmt.Printf(" Proceeding to upload Version %d...\n", finalVersion)
						} else {
							fmt.Println(" Upload cancelled.")
							return
						}
					} else {
						fmt.Println(" No collisions found. Proceeding as Version 1...")
					}
				} else {
					fmt.Println(" Error: Wrong password! Upload aborted for safety.")
					return
				}
			}
		}
	}
	if resp != nil {
		resp.Body.Close()
	}

	dek, _ := crypto.GenerateDEK()
	myPubKey := auth.GetMyPublicKey()
	protectedDEK, keyNonce, _ := crypto.EncryptDEKWithPublicKey(dek, myPubKey)

	metadata := FileMetadata{
		FileID:      "",
		FileName:    targetFileName,
		Owner:       "me",
		SharedWith:  []string{},
		Version:     finalVersion,
		Permissions: "owner",
		Timestamp:   time.Now().Unix(),
		FileSize:    fileInfo.Size(),
	}

	metadataBytes, _ := json.Marshal(metadata)
	encryptedMetadata, metaNonce, _ := crypto.EncryptFileContent(metadataBytes, dek)

	dekBase64 := base64.StdEncoding.EncodeToString(protectedDEK)
	keyNonceBase64 := base64.StdEncoding.EncodeToString(keyNonce)
	metaBase64 := base64.StdEncoding.EncodeToString(encryptedMetadata)
	metaNonceBase64 := base64.StdEncoding.EncodeToString(metaNonce)

	const maxBlockSize = 1024 * 1024
	const headerSize = 5
	const footerSize = 4
	const dataSize = maxBlockSize - headerSize - footerSize

	buffer := make([]byte, dataSize)
	chunkIndex := uint32(0)

	fmt.Printf("\n Uploading '%s' in chunks...\n", targetFileName)

	var allChunks []map[string]interface{}

	for {
		bytesRead, err := file.Read(buffer)

		if bytesRead == 0 && err == io.EOF && chunkIndex > 0 {
			break
		}

		block := make([]byte, maxBlockSize)
		binary.BigEndian.PutUint32(block[0:4], chunkIndex)
		block[4] = 0
		copy(block[5:5+bytesRead], buffer[:bytesRead])

		paddingUsed := dataSize - bytesRead

		if paddingUsed < 0 || int64(paddingUsed) > math.MaxUint32 {
			fmt.Println("padding size out of bounds")
			return
		}

		if paddingUsed > 0 {
			cryptoRand.Read(block[5+bytesRead : maxBlockSize-4])
		}

		binary.BigEndian.PutUint32(block[maxBlockSize-4:], uint32(paddingUsed))

		encryptedChunk, chunkNonce, _ := crypto.EncryptFileContent(block, dek)

		chunkObject := map[string]interface{}{
			"encrypted_chunk_data": base64.StdEncoding.EncodeToString(encryptedChunk),
			"nonce":                base64.StdEncoding.EncodeToString(chunkNonce),
			"chunk_metadata":       base64.StdEncoding.EncodeToString([]byte("{}")),
		}
		allChunks = append(allChunks, chunkObject)

		if err == io.EOF {
			break
		}
		chunkIndex++
	}

	n, err := rand.Int(rand.Reader, big.NewInt(4))
	if err != nil {
		fmt.Printf("failed to generate random number: %v", err)
		return
	}

	numDummies := int(n.Int64()) + 2
	for i := 0; i < numDummies; i++ {
		block := make([]byte, maxBlockSize)
		cryptoRand.Read(block)
		binary.BigEndian.PutUint32(block[0:4], 999999)
		block[4] = 1
		encryptedChunk, chunkNonce, _ := crypto.EncryptFileContent(block, dek)
		chunkObject := map[string]interface{}{
			"encrypted_chunk_data": base64.StdEncoding.EncodeToString(encryptedChunk),
			"nonce":                base64.StdEncoding.EncodeToString(chunkNonce),
			"chunk_metadata":       base64.StdEncoding.EncodeToString([]byte("{}")),
		}
		allChunks = append(allChunks, chunkObject)
	}

	mathRand.Shuffle(len(allChunks), func(i, j int) {
		allChunks[i], allChunks[j] = allChunks[j], allChunks[i]
	})

	payload := map[string]interface{}{
		"parent_id":          finalParentID,
		"version":            finalVersion,
		"encrypted_metadata": metaBase64,
		"metadata_nonce":     metaNonceBase64,
		"file_key":           dekBase64,
		"file_key_nonce":     keyNonceBase64,
		"file_data":          allChunks,
	}

	success := api.SendChunkToAPI(payload, token)
	if !success {
		fmt.Println("Error uploading the file")
		return
	}

	fmt.Printf("File transferred successfully as Version %d!\n", finalVersion)
}
