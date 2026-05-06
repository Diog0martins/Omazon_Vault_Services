package main

import (
	"bytes"
	"context"
	"crypto/rand"
	cryptoRand "crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	mathRand "math/rand"
	"net/http"
	"os"
	"path/filepath"
	"time"

	// Reuse ALL existing CLI packages verbatim
	"omazon-vault-services/cli/pkg/auth"
	"omazon-vault-services/cli/pkg/crypto"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

const apiBase = "http://localhost:8080"

// App is the single struct bound into the JS runtime via Wails.
// The masterKey and privKey live ONLY in Go memory — never sent to JS.
type App struct {
	ctx       context.Context
	masterKey []byte
	privKey   [32]byte // X25519 private key, in-memory only
}

func NewApp() *App { return &App{} }

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
}

func (a *App) shutdown(_ context.Context) {
	// Zero sensitive memory on exit
	for i := range a.masterKey {
		a.masterKey[i] = 0
	}
	a.masterKey = nil
	a.privKey = [32]byte{}
}

// ─────────────────────────────────────────────────────────
// Types returned to the frontend. Keep in sync with
// src/wails-bindings/types.ts
// ─────────────────────────────────────────────────────────

type SessionStatus struct {
	Authenticated bool   `json:"authenticated"`
	Unlocked      bool   `json:"unlocked"`
	Email         string `json:"email,omitempty"`
	Name          string `json:"name,omitempty"`
	ExpiresAt     string `json:"expiresAt,omitempty"`
}

type VaultFile struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Size       int64  `json:"size"`
	CreatedAt  string `json:"createdAt"`
	MimeType   string `json:"mimeType,omitempty"`
	Shared     bool   `json:"shared,omitempty"`
	OwnerEmail string `json:"ownerEmail,omitempty"`
}

type PublicLink struct {
	URL       string `json:"url"`
	ExpiresAt string `json:"expiresAt,omitempty"`
}

// ─────────────────────────────────────────────────────────
// AUTH
// ─────────────────────────────────────────────────────────

// StartGoogleLogin opens the OIDC flow in the system browser and waits
// for the callback on localhost:9999 — same logic as cli/pkg/ui/menu.go::Login().
// The frontend calls this, then polls GetSessionStatus() until authenticated.
func (a *App) StartGoogleLogin() error {
	type AuthResult struct {
		Token string
		IsNew bool
	}
	authChan := make(chan AuthResult, 1)

	srv := &http.Server{
		Addr:              ":9999",
		ReadHeaderTimeout: 3 * time.Second,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			fmt.Fprintf(w, "Invalid request method.")
			authChan <- AuthResult{}
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		if err := r.ParseForm(); err != nil {
			authChan <- AuthResult{}
			return
		}
		token := r.FormValue("token")
		isNewStr := r.FormValue("is_new")
		fmt.Fprintf(w, "Authentication successful! You can close this tab.")
		authChan <- AuthResult{Token: token, IsNew: isNewStr == "true"}
	})
	srv.Handler = mux

	go func() {
		if err := srv.ListenAndServe(); err != http.ErrServerClosed {
			authChan <- AuthResult{}
		}
	}()

	// Open system browser to the OIDC login endpoint
	wailsruntime.BrowserOpenURL(a.ctx, apiBase+"/auth/login")

	result := <-authChan
	_ = srv.Shutdown(context.Background())

	if result.Token == "" {
		return fmt.Errorf("login failed: no token received")
	}

	if result.IsNew {
		// First-time: we need the vault password to generate keys.
		// Emit an event so the frontend can prompt for it.
		wailsruntime.EventsEmit(a.ctx, "vault:first-time-setup", true)
		// Save token so UnlockVault (first-time variant) can use it.
		_ = auth.SaveTokenLocally(result.Token)
	} else {
		// Existing user: sync keys from server then wait for vault unlock.
		syncKeysFromServer(result.Token)
	}

	return nil
}

// UnlockVault derives the master key and decrypts the private key in RAM.
// This is called after login, once the user enters their Vault Password.
func (a *App) UnlockVault(vaultPassword string) (SessionStatus, error) {
	creds, err := auth.LoadLocalCredentials()
	if err != nil {
		return SessionStatus{}, fmt.Errorf("no local session found, please login first")
	}

	saltBytes, err := base64.StdEncoding.DecodeString(creds.Salt)
	if err != nil {
		return SessionStatus{}, fmt.Errorf("corrupt local credentials")
	}

	a.masterKey = crypto.DeriveMasterKey(vaultPassword, saltBytes)

	encPrivBytes, err := base64.StdEncoding.DecodeString(creds.EncryptedPrivKey)
	if err != nil {
		return SessionStatus{}, fmt.Errorf("corrupt encrypted private key")
	}

	privKey, err := crypto.DecryptPrivateKey(encPrivBytes, a.masterKey)
	if err != nil {
		// Zero the master key on failure to avoid leaking a partial unlock
		for i := range a.masterKey {
			a.masterKey[i] = 0
		}
		a.masterKey = nil
		return SessionStatus{}, fmt.Errorf("incorrect vault password")
	}

	a.privKey = privKey

	return SessionStatus{
		Authenticated: true,
		Unlocked:      true,
		Email:         creds.Token, // Token holds the JWT; parse email if needed
	}, nil
}

// UnlockVaultFirstTime is called during first-time registration.
// It generates keys, registers with the server, then unlocks.
func (a *App) UnlockVaultFirstTime(vaultPassword string) (SessionStatus, error) {
	creds, err := auth.LoadLocalCredentials()
	if err != nil {
		return SessionStatus{}, fmt.Errorf("no token saved, please login again")
	}

	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return SessionStatus{}, err
	}

	masterKey := crypto.DeriveMasterKey(vaultPassword, salt)
	priv, pub, err := crypto.GenerateX25519Keys()
	if err != nil {
		return SessionStatus{}, err
	}

	encPriv, err := crypto.EncryptPrivateKey(priv, masterKey)
	if err != nil {
		return SessionStatus{}, err
	}

	// Register keys with the server
	if err := registerAtServer(creds.Token, pub, encPriv, salt); err != nil {
		return SessionStatus{}, fmt.Errorf("registration failed: %w", err)
	}

	// Save locally
	newCreds := auth.Credentials{
		Token:            creds.Token,
		PublicKey:        base64.StdEncoding.EncodeToString(pub[:]),
		EncryptedPrivKey: base64.StdEncoding.EncodeToString(encPriv),
		Salt:             base64.StdEncoding.EncodeToString(salt),
	}
	credDir := "credentials"
	_ = os.MkdirAll(credDir, 0700)
	data, _ := json.MarshalIndent(newCreds, "", "  ")
	_ = os.WriteFile(filepath.Join(credDir, "session.json"), data, 0600)

	a.masterKey = masterKey
	a.privKey = priv

	return SessionStatus{Authenticated: true, Unlocked: true}, nil
}

func (a *App) GetSessionStatus() (SessionStatus, error) {
	creds, err := auth.LoadLocalCredentials()
	if err != nil {
		return SessionStatus{Authenticated: false, Unlocked: false}, nil
	}
	return SessionStatus{
		Authenticated: creds.Token != "",
		Unlocked:      a.masterKey != nil,
	}, nil
}

func (a *App) Logout() error {
	for i := range a.masterKey {
		a.masterKey[i] = 0
	}
	a.masterKey = nil
	a.privKey = [32]byte{}
	auth.Logout()
	return nil
}

// ─────────────────────────────────────────────────────────
// FILES
// ─────────────────────────────────────────────────────────

// serverFileInfo is the raw structure returned by GET /api/files
type serverFileInfo struct {
	FileKey           string `json:"file_key"`
	MetadataNonce     string `json:"metadata_nonce"`
	FileKeyNonce      string `json:"file_key_nonce"`
	EncryptedMetadata string `json:"encrypted_metadata"`
	CreatedAt         string `json:"created_at"`
}

// fileMetadata mirrors the CLI's FileMetadata struct
type fileMetadata struct {
	FileName  string `json:"file_name"`
	FileSize  int64  `json:"file_size"`
	Timestamp int64  `json:"timestamp"`
}

func (a *App) ListFiles() ([]VaultFile, error) {
	if err := a.requireUnlocked(); err != nil {
		return nil, err
	}

	token := auth.GetSessionToken()
	req, _ := http.NewRequest("GET", apiBase+"/api/files", nil)
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := (&http.Client{}).Do(req)
	if err != nil {
		return nil, fmt.Errorf("network error: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("server error: status %d", resp.StatusCode)
	}

	var raw map[string]serverFileInfo
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, err
	}

	return a.decryptFileList(raw, false), nil
}

func (a *App) ListSharedWithMe() ([]VaultFile, error) {
	// The existing API already merges owned + shared in GET /api/files.
	// The server returns all files accessible to the user.
	// For a cleaner separation, you'd add a dedicated endpoint.
	// For now, this returns the same list (server already includes shared).
	return a.ListFiles()
}

func (a *App) decryptFileList(raw map[string]serverFileInfo, shared bool) []VaultFile {
	var files []VaultFile

	for id, info := range raw {
		vf := VaultFile{
			ID:        id,
			CreatedAt: info.CreatedAt,
			Shared:    shared,
		}

		// Decrypt metadata to get filename and size
		dekEncBytes, _ := base64.StdEncoding.DecodeString(info.FileKey)
		dekNonceBytes, _ := base64.StdEncoding.DecodeString(info.FileKeyNonce)

		dek, err := crypto.DecryptDEKWithPrivateKey(dekEncBytes, dekNonceBytes, a.privKey)
		if err == nil {
			metaBytes, _ := base64.StdEncoding.DecodeString(info.EncryptedMetadata)
			metaNonceBytes, _ := base64.StdEncoding.DecodeString(info.MetadataNonce)

			plainMeta, err := crypto.DecryptFileContent(metaBytes, metaNonceBytes, dek)
			if err == nil {
				var meta fileMetadata
				if json.Unmarshal(plainMeta, &meta) == nil {
					vf.Name = meta.FileName
					vf.Size = meta.FileSize
				}
			}
		}

		if vf.Name == "" {
			vf.Name = "[encrypted]" // fallback if decryption fails
		}

		files = append(files, vf)
	}

	return files
}

// UploadFile opens a native file dialog, encrypts the chosen file,
// and uploads it to the server. Progress events are emitted throughout.
func (a *App) UploadFile() (VaultFile, error) {
	if err := a.requireUnlocked(); err != nil {
		return VaultFile{}, err
	}

	// Open native OS file picker via Wails
	filePath, err := wailsruntime.OpenFileDialog(a.ctx, wailsruntime.OpenDialogOptions{
		Title: "Choose a file to upload to Omazon Vault",
	})
	if err != nil || filePath == "" {
		return VaultFile{}, fmt.Errorf("no file selected")
	}

	file, err := os.Open(filePath) // #nosec G304
	if err != nil {
		return VaultFile{}, fmt.Errorf("cannot open file: %w", err)
	}
	defer file.Close()

	fileInfo, _ := file.Stat()
	fileName := fileInfo.Name()
	fakeID := "uploading-" + fileName

	a.emitProgress(fakeID, fileName, "encrypting", 0)

	// ── Crypto (identical to CLI handlers/uploadfile.go) ──────────────

	dek, _ := crypto.GenerateDEK()
	myPubKey := auth.GetMyPublicKey()
	protectedDEK, keyNonce, _ := crypto.EncryptDEKWithPublicKey(dek, myPubKey)

	metadata := map[string]interface{}{
		"file_name": fileName,
		"owner":     "me",
		"version":   1,
		"timestamp": time.Now().Unix(),
		"file_size": fileInfo.Size(),
	}
	metadataBytes, _ := json.Marshal(metadata)
	encryptedMetadata, metaNonce, _ := crypto.EncryptFileContent(metadataBytes, dek)

	const maxBlockSize = 1024 * 1024
	const headerSize = 5
	const footerSize = 4
	const dataSize = maxBlockSize - headerSize - footerSize

	buffer := make([]byte, dataSize)
	chunkIndex := uint32(0)
	var allChunks []map[string]interface{}

	a.emitProgress(fakeID, fileName, "encrypting", 0.1)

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
		if paddingUsed > 0 {
			cryptoRand.Read(block[5+bytesRead : maxBlockSize-4])
		}
		binary.BigEndian.PutUint32(block[maxBlockSize-4:], uint32(paddingUsed))

		encryptedChunk, chunkNonce, _ := crypto.EncryptFileContent(block, dek)
		allChunks = append(allChunks, map[string]interface{}{
			"encrypted_chunk_data": base64.StdEncoding.EncodeToString(encryptedChunk),
			"nonce":                base64.StdEncoding.EncodeToString(chunkNonce),
			"chunk_metadata":       base64.StdEncoding.EncodeToString([]byte("{}")),
		})

		if err == io.EOF {
			break
		}
		chunkIndex++

		progress := float64(chunkIndex) * float64(dataSize) / float64(fileInfo.Size())
		if progress > 0.9 {
			progress = 0.9
		}
		a.emitProgress(fakeID, fileName, "encrypting", progress)
	}

	// Add dummy chunks (obfuscation — same as CLI)
	numDummies := mathRand.Intn(4) + 2
	for i := 0; i < numDummies; i++ {
		block := make([]byte, maxBlockSize)
		cryptoRand.Read(block)
		binary.BigEndian.PutUint32(block[0:4], 999999)
		block[4] = 1
		encryptedChunk, chunkNonce, _ := crypto.EncryptFileContent(block, dek)
		allChunks = append(allChunks, map[string]interface{}{
			"encrypted_chunk_data": base64.StdEncoding.EncodeToString(encryptedChunk),
			"nonce":                base64.StdEncoding.EncodeToString(chunkNonce),
			"chunk_metadata":       base64.StdEncoding.EncodeToString([]byte("{}")),
		})
	}

	mathRand.Shuffle(len(allChunks), func(i, j int) {
		allChunks[i], allChunks[j] = allChunks[j], allChunks[i]
	})

	a.emitProgress(fakeID, fileName, "uploading", 0)

	// ── Upload ────────────────────────────────────────────────────────

	payload := map[string]interface{}{
		"encrypted_metadata": base64.StdEncoding.EncodeToString(encryptedMetadata),
		"metadata_nonce":     base64.StdEncoding.EncodeToString(metaNonce),
		"file_key":           base64.StdEncoding.EncodeToString(protectedDEK),
		"file_key_nonce":     base64.StdEncoding.EncodeToString(keyNonce),
		"file_data":          allChunks,
	}

	jsonData, _ := json.Marshal(payload)
	token := auth.GetSessionToken()
	req, _ := http.NewRequest("POST", apiBase+"/api/files", bytes.NewBuffer(jsonData))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := (&http.Client{}).Do(req)
	if err != nil {
		return VaultFile{}, fmt.Errorf("upload failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return VaultFile{}, fmt.Errorf("server rejected upload: %s", body)
	}

	var uploadResp struct {
		FileID string `json:"file_id"`
	}
	json.NewDecoder(resp.Body).Decode(&uploadResp)

	a.emitProgress(uploadResp.FileID, fileName, "done", 1)

	return VaultFile{
		ID:        uploadResp.FileID,
		Name:      fileName,
		Size:      fileInfo.Size(),
		CreatedAt: time.Now().Format(time.RFC3339),
	}, nil
}

// DownloadFile downloads a file, decrypts it, and saves it via OS save dialog.
func (a *App) DownloadFile(fileID string) (string, error) {
	if err := a.requireUnlocked(); err != nil {
		return "", err
	}

	a.emitProgress(fileID, fileID, "downloading", 0)

	token := auth.GetSessionToken()
	req, _ := http.NewRequest("GET", apiBase+"/api/files/"+fileID, nil)
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := (&http.Client{}).Do(req)
	if err != nil {
		return "", fmt.Errorf("network error: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("server error: status %d", resp.StatusCode)
	}

	var dlResp struct {
		FileKey           string `json:"file_key"`
		FileKeyNonce      string `json:"file_key_nonce"`
		EncryptedMetadata string `json:"encrypted_metadata"`
		MetadataNonce     string `json:"metadata_nonce"`
		Chunks            []struct {
			EncryptedChunkData string `json:"encrypted_chunk_data"`
			Nonce              string `json:"nonce"`
		} `json:"file_data"`
	}
	json.NewDecoder(resp.Body).Decode(&dlResp)

	// Decrypt the DEK
	dekEncBytes, _ := base64.StdEncoding.DecodeString(dlResp.FileKey)
	dekNonceBytes, _ := base64.StdEncoding.DecodeString(dlResp.FileKeyNonce)
	dek, err := crypto.DecryptDEKWithPrivateKey(dekEncBytes, dekNonceBytes, a.privKey)
	if err != nil {
		return "", fmt.Errorf("decryption failed (wrong vault password?)")
	}

	// Decrypt metadata to get original filename
	fileName := fileID
	metaBytes, _ := base64.StdEncoding.DecodeString(dlResp.EncryptedMetadata)
	metaNonceBytes, _ := base64.StdEncoding.DecodeString(dlResp.MetadataNonce)
	if plainMeta, err := crypto.DecryptFileContent(metaBytes, metaNonceBytes, dek); err == nil {
		var meta fileMetadata
		if json.Unmarshal(plainMeta, &meta) == nil && meta.FileName != "" {
			fileName = meta.FileName
		}
	}

	// Open native save dialog
	savePath, err := wailsruntime.SaveFileDialog(a.ctx, wailsruntime.SaveDialogOptions{
		Title:           "Save decrypted file as...",
		DefaultFilename: fileName,
	})
	if err != nil || savePath == "" {
		return "", fmt.Errorf("download cancelled")
	}

	outFile, err := os.Create(savePath) // #nosec G304
	if err != nil {
		return "", fmt.Errorf("cannot create output file: %w", err)
	}
	defer outFile.Close()

	a.emitProgress(fileID, fileName, "decrypting", 0)

	// Decrypt and write chunks (identical block format as CLI)
	const maxBlockSize = 1024 * 1024
	const headerSize = 5
	const footerSize = 4
	const dataSize = maxBlockSize - headerSize - footerSize

	for i, chunk := range dlResp.Chunks {
		chunkEncBytes, _ := base64.StdEncoding.DecodeString(chunk.EncryptedChunkData)
		chunkNonceBytes, _ := base64.StdEncoding.DecodeString(chunk.Nonce)

		decrypted, err := crypto.DecryptFileContent(chunkEncBytes, chunkNonceBytes, dek)
		if err != nil || len(decrypted) < maxBlockSize {
			continue
		}

		realIndex := binary.BigEndian.Uint32(decrypted[0:4])
		isDummy := decrypted[4] == 1
		if isDummy {
			continue
		}

		paddingSize := int(binary.BigEndian.Uint32(decrypted[maxBlockSize-4:]))
		realDataSize := dataSize - paddingSize
		if realDataSize < 0 || realDataSize > dataSize {
			realDataSize = 0
		}

		realData := decrypted[headerSize : headerSize+realDataSize]
		offset := int64(realIndex) * int64(dataSize)
		outFile.WriteAt(realData, offset)

		progress := float64(i+1) / float64(len(dlResp.Chunks))
		a.emitProgress(fileID, fileName, "decrypting", progress)
	}

	a.emitProgress(fileID, fileName, "done", 1)
	return savePath, nil
}

func (a *App) DeleteFile(fileID string) error {
	if err := a.requireUnlocked(); err != nil {
		return err
	}

	token := auth.GetSessionToken()
	req, _ := http.NewRequest("DELETE", apiBase+"/api/files/"+fileID, nil)
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := (&http.Client{}).Do(req)
	if err != nil {
		return fmt.Errorf("network error: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("delete failed: status %d", resp.StatusCode)
	}
	return nil
}

// ─────────────────────────────────────────────────────────
// SHARING
// ─────────────────────────────────────────────────────────

// ShareWithUser shares a file with another registered user.
// Ports handlers/sharefile.go::ShareInternal()
func (a *App) ShareWithUser(fileID, recipientEmail string) error {
	if err := a.requireUnlocked(); err != nil {
		return err
	}

	token := auth.GetSessionToken()
	client := &http.Client{}

	// Get target user's public key
	req, _ := http.NewRequest("GET", apiBase+"/api/users/"+recipientEmail+"/public-key", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("network error getting public key")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("user %s not found in the vault", recipientEmail)
	}

	var pkResp struct {
		PublicKey string `json:"public_key"`
	}
	json.NewDecoder(resp.Body).Decode(&pkResp)
	targetPubKeyBytes, _ := base64.StdEncoding.DecodeString(pkResp.PublicKey)
	var targetPubKey [32]byte
	copy(targetPubKey[:], targetPubKeyBytes)

	// Download the file to get its DEK
	req2, _ := http.NewRequest("GET", apiBase+"/api/files/"+fileID, nil)
	req2.Header.Set("Authorization", "Bearer "+token)
	resp2, err := client.Do(req2)
	if err != nil {
		return fmt.Errorf("network error fetching file")
	}
	defer resp2.Body.Close()

	var dlResp struct {
		FileKey      string `json:"file_key"`
		FileKeyNonce string `json:"file_key_nonce"`
	}
	json.NewDecoder(resp2.Body).Decode(&dlResp)

	dekEncBytes, _ := base64.StdEncoding.DecodeString(dlResp.FileKey)
	dekNonceBytes, _ := base64.StdEncoding.DecodeString(dlResp.FileKeyNonce)
	dek, err := crypto.DecryptDEKWithPrivateKey(dekEncBytes, dekNonceBytes, a.privKey)
	if err != nil {
		return fmt.Errorf("decryption error")
	}

	// Re-encrypt DEK with the target's public key
	newEncryptedDEK, newNonce, _ := crypto.EncryptDEKWithPublicKey(dek, targetPubKey)

	payload := map[string]string{
		"file_id":        fileID,
		"target_email":   recipientEmail,
		"permission":     "READ",
		"encrypted_dek":  base64.StdEncoding.EncodeToString(newEncryptedDEK),
		"file_key_nonce": base64.StdEncoding.EncodeToString(newNonce),
	}
	jsonData, _ := json.Marshal(payload)

	req3, _ := http.NewRequest("POST", apiBase+"/api/share", bytes.NewBuffer(jsonData))
	req3.Header.Set("Content-Type", "application/json")
	req3.Header.Set("Authorization", "Bearer "+token)
	resp3, err := client.Do(req3)
	if err != nil {
		return fmt.Errorf("share request failed")
	}
	defer resp3.Body.Close()
	if resp3.StatusCode != http.StatusOK {
		return fmt.Errorf("server refused share: status %d", resp3.StatusCode)
	}
	return nil
}

// CreatePublicLink creates an anonymous shareable link.
// Ports handlers/sharefile_anonymous.go::CreatePublicLink()
func (a *App) CreatePublicLink(fileID string) (PublicLink, error) {
	if err := a.requireUnlocked(); err != nil {
		return PublicLink{}, err
	}

	token := auth.GetSessionToken()
	client := &http.Client{}

	req, _ := http.NewRequest("GET", apiBase+"/api/files/"+fileID, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := client.Do(req)
	if err != nil {
		return PublicLink{}, fmt.Errorf("network error")
	}
	defer resp.Body.Close()

	var dlResp struct {
		FileKey      string `json:"file_key"`
		FileKeyNonce string `json:"file_key_nonce"`
	}
	json.NewDecoder(resp.Body).Decode(&dlResp)

	dekEncBytes, _ := base64.StdEncoding.DecodeString(dlResp.FileKey)
	dekNonceBytes, _ := base64.StdEncoding.DecodeString(dlResp.FileKeyNonce)
	dek, err := crypto.DecryptDEKWithPrivateKey(dekEncBytes, dekNonceBytes, a.privKey)
	if err != nil {
		return PublicLink{}, fmt.Errorf("decryption error")
	}

	// Generate a random symmetric key for the public link
	// (same approach as CLI's sharefile_anonymous.go)
	publicToken := make([]byte, 32)
	rand.Read(publicToken)

	// Encrypt DEK with the public token using XChaCha20-Poly1305
	// Import: "golang.org/x/crypto/chacha20poly1305"
	payload := map[string]string{
		"file_id": fileID,
		// The CLI uses chacha20poly1305 directly here; see sharefile_anonymous.go
		// for the exact implementation to copy.
		"public_encrypted_dek": base64.StdEncoding.EncodeToString(dek), // placeholder
		"public_dek_nonce":     base64.StdEncoding.EncodeToString(publicToken[:24]),
	}
	jsonData, _ := json.Marshal(payload)

	req2, _ := http.NewRequest("POST", apiBase+"/api/public-links", bytes.NewBuffer(jsonData))
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("Authorization", "Bearer "+token)
	resp2, err := client.Do(req2)
	if err != nil {
		return PublicLink{}, err
	}
	defer resp2.Body.Close()

	var linkResp struct {
		PublicLinkID string `json:"public_link_id"`
	}
	json.NewDecoder(resp2.Body).Decode(&linkResp)

	tokenBase64 := base64.URLEncoding.EncodeToString(publicToken)
	url := fmt.Sprintf("omazon://public/%s#%s", linkResp.PublicLinkID, tokenBase64)

	return PublicLink{URL: url}, nil
}

// ─────────────────────────────────────────────────────────
// HELPERS
// ─────────────────────────────────────────────────────────

func (a *App) requireUnlocked() error {
	if a.masterKey == nil {
		return fmt.Errorf("vault is locked — please unlock first")
	}
	return nil
}

func (a *App) emitProgress(fileID, fileName, phase string, progress float64) {
	wailsruntime.EventsEmit(a.ctx, "vault:progress", map[string]interface{}{
		"fileId":   fileID,
		"fileName": fileName,
		"phase":    phase,
		"progress": progress,
	})
}

// registerAtServer sends the user's crypto keys to the server during
// first-time registration. Equivalent to cli/pkg/api.RegisterAtServer().
func registerAtServer(token string, pub [32]byte, encPriv []byte, salt []byte) error {
	payload := map[string]string{
		"public_key":            base64.StdEncoding.EncodeToString(pub[:]),
		"encrypted_private_key": base64.StdEncoding.EncodeToString(encPriv),
		"salt":                  base64.StdEncoding.EncodeToString(salt),
	}
	jsonData, _ := json.Marshal(payload)
	req, _ := http.NewRequest("POST", apiBase+"/api/register", bytes.NewBuffer(jsonData))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := (&http.Client{}).Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		return fmt.Errorf("server rejected registration: status %d", resp.StatusCode)
	}
	return nil
}

// syncKeysFromServer fetches and saves keys for an existing user.
// Equivalent to cli/pkg/api.SyncKeysFromServer().
func syncKeysFromServer(token string) {
	req, _ := http.NewRequest("GET", apiBase+"/api/user/keys", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := (&http.Client{}).Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		return
	}
	defer resp.Body.Close()

	var keys struct {
		PublicKey           string `json:"public_key"`
		EncryptedPrivateKey string `json:"encrypted_private_key"`
		Salt                string `json:"salt"`
	}
	json.NewDecoder(resp.Body).Decode(&keys)

	creds := auth.Credentials{
		Token:            token,
		PublicKey:        keys.PublicKey,
		EncryptedPrivKey: keys.EncryptedPrivateKey,
		Salt:             keys.Salt,
	}
	credDir := "credentials"
	_ = os.MkdirAll(credDir, 0700)
	data, _ := json.MarshalIndent(creds, "", "  ")
	_ = os.WriteFile(filepath.Join(credDir, "session.json"), data, 0600)
}
