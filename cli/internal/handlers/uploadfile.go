package handlers

import (
	cryptoRand "crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	mathRand "math/rand"
	"omazon-vault-services/cli/internal/api"
	"omazon-vault-services/cli/internal/auth"
	"omazon-vault-services/cli/internal/crypto"
	"os"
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

func UploadFile() {
	fmt.Println("\nUPLOAD File")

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

	dek, _ := crypto.GenerateDEK()
	myPubKey := auth.GetMyPublicKey()
	protectedDEK, keyNonce, _ := crypto.EncryptDEKWithPublicKey(dek, myPubKey)

	fileInfo, err := file.Stat()
	if err != nil {
		fmt.Println(" Error reading file info.")
		return
	}

	metadata := FileMetadata{
		FileID:      "",
		FileName:    fileInfo.Name(),
		Owner:       "me",
		SharedWith:  []string{},
		Version:     1,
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

	// Incorporate chunk headers and footers
	// for extra information
	const maxBlockSize = 1024 * 1024
	const headerSize = 5
	const footerSize = 4
	const dataSize = maxBlockSize - headerSize - footerSize

	buffer := make([]byte, dataSize)
	chunkIndex := uint32(0)

	fmt.Printf(" Uploading '%s' in chunks...\n", fileInfo.Name())

	var allChunks []map[string]interface{}

	// Generate the real chunks
	for {
		bytesRead, err := file.Read(buffer)

		if bytesRead == 0 && err == io.EOF && chunkIndex > 0 {
			break
		}

		block := make([]byte, maxBlockSize)

		// Header: [chunk_index] [is_dummy = 0]
		binary.BigEndian.PutUint32(block[0:4], chunkIndex)
		block[4] = 0

		// Copy file data
		copy(block[5:5+bytesRead], buffer[:bytesRead])

		// Footer: [padding_length]
		paddingUsed := dataSize - bytesRead
		if paddingUsed > 0 {
			// Fill with random padding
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

	//  Generate dummy chunks
	numDummies := mathRand.Intn(4) + 2
	for i := 0; i < numDummies; i++ {
		block := make([]byte, maxBlockSize)
		cryptoRand.Read(block)

		binary.BigEndian.PutUint32(block[0:4], 999999) // Índice irrealista
		block[4] = 1

		encryptedChunk, chunkNonce, _ := crypto.EncryptFileContent(block, dek)

		chunkObject := map[string]interface{}{
			"encrypted_chunk_data": base64.StdEncoding.EncodeToString(encryptedChunk),
			"nonce":                base64.StdEncoding.EncodeToString(chunkNonce),
			"chunk_metadata":       base64.StdEncoding.EncodeToString([]byte("{}")),
		}
		allChunks = append(allChunks, chunkObject)
	}

	// Shuffle chunks
	mathRand.Shuffle(len(allChunks), func(i, j int) {
		allChunks[i], allChunks[j] = allChunks[j], allChunks[i]
	})

	fmt.Printf("\nSending %d chunks\n", len(allChunks))
	payload := map[string]interface{}{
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

	fmt.Println("File transferred successfuly!")
}
