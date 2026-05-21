package main

import (
	"bytes"
	"context"
	cryptoRand "crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"omazon-vault-services/cli/pkg/auth"
	"omazon-vault-services/cli/pkg/crypto"
	"os"
	"sort"
	"strings"
	"time"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
	"golang.org/x/crypto/chacha20poly1305"
)

var apiBase = func() string {
	if v := os.Getenv("VAULT_API_URL"); v != "" {
		return strings.TrimRight(v, "/")
	}
	//return "https://culprit-drainage-preacher.ngrok-free.dev"
	return "http://localhost:8080"
}()

// App is the single struct bound into the JS runtime via Wails.
// The masterKey and privKey live ONLY in Go memory — never sent to JS.
type App struct {
	ctx       context.Context
	masterKey []byte
	privKey   [32]byte // X25519 private key, in-memory only
	email     string   // parsed from JWT claims, display only
	role      string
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
	Role          string `json:"role,omitempty"`
}

type VaultFile struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Size       int64  `json:"size"`
	CreatedAt  string `json:"createdAt"`
	MimeType   string `json:"mimeType,omitempty"`
	Shared     bool   `json:"shared,omitempty"`
	OwnerEmail string `json:"ownerEmail,omitempty"`
	Version    int    `json:"version,omitempty"`
}

type FileVersion struct {
	ID        string `json:"id"`
	Version   int    `json:"version"`
	CreatedAt string `json:"createdAt"`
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
	// Generate CSRF state
	stateBytes := make([]byte, 16)

	if _, err := cryptoRand.Read(stateBytes); err != nil {
		return fmt.Errorf("failed to generate CSRF state: %w", err)
	}
	cliState := base64.URLEncoding.EncodeToString(stateBytes)

	type AuthResult struct {
		Token string
		IsNew bool
		Role  string
	}
	authChan := make(chan AuthResult, 1)

	// Dynamic port — same approach as the CLI
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("failed to bind callback port: %w", err)
	}
	dynamicPort := listener.Addr().(*net.TCPAddr).Port

	srv := &http.Server{ReadHeaderTimeout: 10 * time.Second}
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			authChan <- AuthResult{}
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		if err := r.ParseForm(); err != nil {
			http.Error(w, "Bad request", http.StatusBadRequest)
			authChan <- AuthResult{}
			return
		}

		// CSRF validation — matches CLI behaviour
		receivedState := r.FormValue("state")
		if receivedState != cliState {
			http.Error(w, "SECURITY ALERT: State mismatch. Possible CSRF attack blocked.", http.StatusForbidden)
			authChan <- AuthResult{}
			return
		}

		token := r.FormValue("token")
		isNewStr := r.FormValue("is_new")
		role := r.FormValue("role")
		if role == "" {
			role = "user"
		}

		if token == "" {
			http.Error(w, "No token received", http.StatusBadRequest)
			authChan <- AuthResult{}
			return
		}

		fmt.Fprintf(w, "Login successful! Return to the application.")
		authChan <- AuthResult{Token: token, IsNew: isNewStr == "true", Role: role}
	})
	srv.Handler = mux

	go func() {
		if err := srv.Serve(listener); err != http.ErrServerClosed {
			authChan <- AuthResult{}
		}
	}()

	// Pass dynamic port AND state to the server
	loginURL := fmt.Sprintf("%s/auth/login?cli_port=%d&cli_state=%s",
		apiBase, dynamicPort, url.QueryEscape(cliState))
	wailsruntime.BrowserOpenURL(a.ctx, loginURL)

	result := <-authChan
	_ = srv.Shutdown(context.Background())

	if result.Token == "" {
		return fmt.Errorf("login failed or blocked by security policy")
	}

	if result.IsNew {
		// Signal the frontend to prompt for vault password
		wailsruntime.EventsEmit(a.ctx, "vault:first-time-setup", true)
		// Save token + role so UnlockVaultFirstTime can use them
		_ = auth.SaveSession(auth.Credentials{
			Token: result.Token,
			IsNew: true,
			Role:  result.Role,
		})
	} else {
		// Sync keys from server and save to OS keyring
		if err := syncKeysFromServer(a, result.Token, result.Role); err != nil {
			return fmt.Errorf("failed to sync keys: %w", err)
		}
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

	masterKey := crypto.DeriveMasterKey(vaultPassword, saltBytes)

	encPrivBytes, err := base64.StdEncoding.DecodeString(creds.EncryptedPrivKey)
	if err != nil {
		return SessionStatus{}, fmt.Errorf("corrupt encrypted private key")
	}

	privKey, err := crypto.DecryptPrivateKey(encPrivBytes, masterKey)
	if err != nil {
		for i := range masterKey {
			masterKey[i] = 0
		}
		return SessionStatus{}, fmt.Errorf("incorrect vault password")
	}

	a.masterKey = masterKey
	a.privKey = privKey
	a.role = creds.Role

	// Parse email from JWT claims (Google OIDC JWTs are standard base64url JSON)
	email := parseEmailFromJWT(creds.Token)

	expiresAt := parseExpiryFromJWT(creds.Token)

	return SessionStatus{
		Authenticated: true,
		Unlocked:      true,
		Email:         email,
		ExpiresAt:     expiresAt,
		Role:          a.role,
	}, nil
}

// UnlockVaultFirstTime is called during first-time registration.
// It generates keys, registers with the server, then unlocks.
func (a *App) UnlockVaultFirstTime(vaultPassword string) (SessionStatus, error) {

	if len(vaultPassword) < 12 {
		return SessionStatus{}, fmt.Errorf("vault password must be at least 12 characters")
	}

	creds, err := auth.LoadLocalCredentials()
	if err != nil {
		return SessionStatus{}, fmt.Errorf("no token saved, please login again")
	}

	salt := make([]byte, 16)
	if _, err := cryptoRand.Read(salt); err != nil {
		return SessionStatus{}, fmt.Errorf("salt generation failed: %w", err)
	}

	masterKey := crypto.DeriveMasterKey(vaultPassword, salt)
	priv, pub, err := crypto.GenerateX25519Keys()
	if err != nil {
		return SessionStatus{}, fmt.Errorf("key generation failed: %w", err)
	}

	encPriv, err := crypto.EncryptPrivateKey(priv, masterKey)
	if err != nil {
		return SessionStatus{}, fmt.Errorf("private key encryption failed: %w", err)
	}

	if err := registerAtServer(creds.Token, pub, encPriv, salt); err != nil {
		return SessionStatus{}, fmt.Errorf("registration failed: %w", err)
	}

	// Save to OS keyring — NOT to a file
	newCreds := auth.Credentials{
		Token:            creds.Token,
		Role:             creds.Role,
		PublicKey:        base64.StdEncoding.EncodeToString(pub[:]),
		EncryptedPrivKey: base64.StdEncoding.EncodeToString(encPriv),
		Salt:             base64.StdEncoding.EncodeToString(salt),
	}
	if err := auth.SaveSession(newCreds); err != nil {
		return SessionStatus{}, fmt.Errorf("failed to save session: %w", err)
	}

	a.masterKey = masterKey
	a.privKey = priv
	email := parseEmailFromJWT(creds.Token)
	expiresAt := parseExpiryFromJWT(creds.Token)

	return SessionStatus{
		Authenticated: true,
		Unlocked:      true,
		Email:         email,
		ExpiresAt:     expiresAt,
		Role:          a.role,
	}, nil
}

func (a *App) GetSessionStatus() (SessionStatus, error) {
	creds, err := auth.LoadLocalCredentials()
	if err != nil {
		return SessionStatus{Authenticated: false, Unlocked: false}, nil
	}
	email := parseEmailFromJWT(creds.Token)
	expiresAt := parseExpiryFromJWT(creds.Token)

	return SessionStatus{
		Authenticated: creds.Token != "",
		Unlocked:      a.masterKey != nil,
		Email:         email,
		ExpiresAt:     expiresAt,
		Role:          creds.Role,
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
	ID                string `json:"id"`
	Version           int    `json:"version"`
	FileKey           []byte `json:"file_key"`
	MetadataNonce     []byte `json:"metadata_nonce"`
	FileKeyNonce      []byte `json:"file_key_nonce"`
	EncryptedMetadata []byte `json:"encrypted_metadata"`
	CreatedAt         string `json:"created_at"`
	OwnerEmail        string `json:"owner_email"`
}

// fileMetadata mirrors the CLI's FileMetadata struct
type fileMetadata struct {
	FileName  string `json:"file_name"`
	FileSize  int64  `json:"file_size"`
	Timestamp int64  `json:"timestamp"`
}

func (a *App) ListFiles(offset, limit int) ([]VaultFile, error) {
	if err := a.requireUnlocked(); err != nil {
		return nil, err
	}

	if limit <= 0 || limit > 500 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}

	token := auth.GetSessionToken()
	reqURL := fmt.Sprintf("%s/api/files?limit=%d&offset=%d", apiBase, limit, offset)
	req, err := http.NewRequest("GET", reqURL, nil)
	if err != nil {
		return nil, fmt.Errorf("request build error: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := (&http.Client{}).Do(req)
	if err != nil {
		return nil, fmt.Errorf("network error: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		if err := a.checkResponseAuth(resp.StatusCode); err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("server error: status %d", resp.StatusCode)
	}

	var raw map[string]serverFileInfo
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, fmt.Errorf("failed to parse server response: %w", err)
	}

	return a.decryptFileList(raw, false), nil
}

func (a *App) ListSharedWithMe() ([]VaultFile, error) {
	if err := a.requireUnlocked(); err != nil {
		return nil, err
	}

	token := auth.GetSessionToken()
	req, err := http.NewRequest("GET", apiBase+"/api/files/shared", nil)
	if err != nil {
		return nil, fmt.Errorf("request build error: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := (&http.Client{}).Do(req)
	if err != nil {
		return nil, fmt.Errorf("network error: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized {
		return nil, fmt.Errorf("session expired, please login again")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("server error: status %d", resp.StatusCode)
	}

	// Shared files endpoint returns a different shape: the file_key and
	// file_key_nonce are the ones re-encrypted for this user by the owner.
	var raw map[string]serverFileInfo
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, fmt.Errorf("failed to parse server response: %w", err)
	}

	return a.decryptFileList(raw, true), nil
}

func (a *App) decryptFileList(raw map[string]serverFileInfo, shared bool) []VaultFile {
	var files []VaultFile

	for id, info := range raw {
		vf := VaultFile{
			ID:         id,
			CreatedAt:  info.CreatedAt,
			Shared:     shared,
			Version:    info.Version,
			OwnerEmail: info.OwnerEmail,
		}

		dek, err := crypto.DecryptDEKWithPrivateKey(info.FileKey, info.FileKeyNonce, a.privKey)

		if err == nil {
			plainMeta, err := crypto.DecryptFileContent(info.EncryptedMetadata, info.MetadataNonce, dek)

			if err == nil {
				var meta fileMetadata
				if json.Unmarshal(plainMeta, &meta) == nil {
					vf.Name = meta.FileName
					vf.Size = meta.FileSize
				}
			}
		}

		if vf.Name == "" {
			vf.Name = "[encrypted]"
		}

		files = append(files, vf)
	}

	return files
}

// UploadFile opens a native file dialog, encrypts the chosen file, and uploads.
func (a *App) UploadFile() (VaultFile, error) {
	if err := a.requireUnlocked(); err != nil {
		return VaultFile{}, err
	}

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

	fileInfo, err := file.Stat()
	if err != nil {
		return VaultFile{}, fmt.Errorf("cannot stat file: %w", err)
	}

	const maxUploadSize = 2 * 1024 * 1024 * 1024 // 2 GB
	if fileInfo.Size() > maxUploadSize {
		return VaultFile{}, fmt.Errorf("file too large (max 2 GB); split it first")
	}
	fileName := fileInfo.Name()
	fakeID := "uploading-" + fileName

	a.emitProgress(fakeID, fileName, "encrypting", 0)

	// ── Crypto (identical to CLI handlers/uploadfile.go) ──────────────

	dek, err := crypto.GenerateDEK()
	if err != nil {
		return VaultFile{}, fmt.Errorf("DEK generation failed: %w", err)
	}
	myPubKey := auth.GetMyPublicKey()
	protectedDEK, keyNonce, err := crypto.EncryptDEKWithPublicKey(dek, myPubKey)
	if err != nil {
		return VaultFile{}, fmt.Errorf("DEK encryption failed: %w", err)
	}
	metadata := map[string]interface{}{
		"file_name": fileName,
		"owner":     a.email,
		"version":   1,
		"timestamp": time.Now().Unix(),
		"file_size": fileInfo.Size(),
	}
	metadataBytes, err := json.Marshal(metadata)
	if err != nil {
		return VaultFile{}, fmt.Errorf("metadata serialization failed: %w", err)
	}

	encryptedMetadata, metaNonce, err := crypto.EncryptFileContent(metadataBytes, dek)
	if err != nil {
		return VaultFile{}, fmt.Errorf("metadata encryption failed: %w", err)
	}

	const maxBlockSize = 1024 * 1024
	const headerSize = 5
	const footerSize = 4
	const dataSize = maxBlockSize - headerSize - footerSize

	buffer := make([]byte, dataSize)
	chunkIndex := uint32(0)
	var allChunks []map[string]interface{}

	a.emitProgress(fakeID, fileName, "encrypting", 0.1)

	for {
		bytesRead, readErr := file.Read(buffer)
		if bytesRead == 0 && readErr == io.EOF && chunkIndex > 0 {
			break
		}

		block := make([]byte, maxBlockSize)
		binary.BigEndian.PutUint32(block[0:4], chunkIndex)
		block[4] = 0
		copy(block[5:5+bytesRead], buffer[:bytesRead])

		paddingUsed := dataSize - bytesRead

		if paddingUsed < 0 || int64(paddingUsed) > math.MaxUint32 {
			return VaultFile{}, fmt.Errorf("padding size out of bounds")
		}

		if paddingUsed > 0 {
			if _, err := cryptoRand.Read(block[5+bytesRead : maxBlockSize-4]); err != nil {
				return VaultFile{}, fmt.Errorf("padding generation failed: %w", err)
			}
		}
		binary.BigEndian.PutUint32(block[maxBlockSize-4:], uint32(paddingUsed))

		encryptedChunk, chunkNonce, err := crypto.EncryptFileContent(block, dek)
		if err != nil {
			return VaultFile{}, fmt.Errorf("chunk %d encryption failed: %w", chunkIndex, err)
		}
		allChunks = append(allChunks, map[string]interface{}{
			"encrypted_chunk_data": encryptedChunk,
			"nonce":                chunkNonce,
			"chunk_metadata":       []byte("{}"),
		})

		if readErr == io.EOF {
			break
		}
		chunkIndex++

		progress := float64(chunkIndex) * float64(dataSize) / float64(fileInfo.Size())
		if progress > 0.9 {
			progress = 0.9
		}
		a.emitProgress(fakeID, fileName, "encrypting", progress)
	}

	numDummiesBytes := make([]byte, 1)
	cryptoRand.Read(numDummiesBytes)
	numDummies := int(numDummiesBytes[0]%4) + 2
	for i := 0; i < numDummies; i++ {
		block := make([]byte, maxBlockSize)
		cryptoRand.Read(block)
		binary.BigEndian.PutUint32(block[0:4], 999999)
		block[4] = 1
		encryptedChunk, chunkNonce, err := crypto.EncryptFileContent(block, dek)
		if err != nil {
			return VaultFile{}, fmt.Errorf("dummy chunk encryption failed: %w", err)
		}
		allChunks = append(allChunks, map[string]interface{}{
			"encrypted_chunk_data": encryptedChunk,
			"nonce":                chunkNonce,
			"chunk_metadata":       []byte("{}"),
		})
	}

	for i := len(allChunks) - 1; i > 0; i-- {
		jBytes := make([]byte, 1)
		cryptoRand.Read(jBytes)
		j := int(jBytes[0]) % (i + 1)
		allChunks[i], allChunks[j] = allChunks[j], allChunks[i]
	}

	a.emitProgress(fakeID, fileName, "uploading", 0)

	// ── Upload ────────────────────────────────────────────────────────

	payload := map[string]interface{}{
		"encrypted_metadata": encryptedMetadata,
		"metadata_nonce":     metaNonce,
		"file_key":           protectedDEK,
		"file_key_nonce":     keyNonce,
		"file_data":          allChunks,
	}

	jsonData, err := json.Marshal(payload)
	if err != nil {
		return VaultFile{}, fmt.Errorf("payload serialization failed: %w", err)
	}
	token := auth.GetSessionToken()
	req, err := http.NewRequest("POST", apiBase+"/api/files", bytes.NewBuffer(jsonData))
	if err != nil {
		return VaultFile{}, fmt.Errorf("request build error: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := (&http.Client{}).Do(req)
	if err != nil {
		return VaultFile{}, fmt.Errorf("upload failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		if err := a.checkResponseAuth(resp.StatusCode); err != nil {
			return VaultFile{}, err
		}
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
		if err := a.checkResponseAuth(resp.StatusCode); err != nil {
			return "", err
		}
		return "", fmt.Errorf("server error: status %d", resp.StatusCode)
	}

	var dlResp struct {
		FileKey           []byte `json:"file_key"`
		FileKeyNonce      []byte `json:"file_key_nonce"`
		EncryptedMetadata []byte `json:"encrypted_metadata"`
		MetadataNonce     []byte `json:"metadata_nonce"`
		Chunks            []struct {
			EncryptedChunkData []byte `json:"encrypted_chunk_data"`
			Nonce              []byte `json:"nonce"`
		} `json:"file_data"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&dlResp); err != nil {
		return "", fmt.Errorf("failed to parse server response: %w", err)
	}

	// Decrypt the DEK
	dek, err := crypto.DecryptDEKWithPrivateKey(dlResp.FileKey, dlResp.FileKeyNonce, a.privKey)
	if err != nil {
		return "", fmt.Errorf("decryption failed (wrong vault password?)")
	}

	// Decrypt metadata to get original filename
	fileName := fileID
	if plainMeta, err := crypto.DecryptFileContent(dlResp.EncryptedMetadata, dlResp.MetadataNonce, dek); err == nil {
		var meta fileMetadata
		if json.Unmarshal(plainMeta, &meta) == nil && meta.FileName != "" {
			fileName = meta.FileName
		}
	}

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

	const maxBlockSize = 1024 * 1024
	const headerSize = 5
	const footerSize = 4
	const dataSize = maxBlockSize - headerSize - footerSize

	realChunkCount := 0
	for _, chunk := range dlResp.Chunks {
		decrypted, err := crypto.DecryptFileContent(chunk.EncryptedChunkData, chunk.Nonce, dek)
		if err != nil || len(decrypted) < maxBlockSize {
			continue
		}
		if decrypted[4] == 1 { // isDummy
			continue
		}
		realChunkCount++
	}

	realIndex := 0
	for _, chunk := range dlResp.Chunks {
		decrypted, err := crypto.DecryptFileContent(chunk.EncryptedChunkData, chunk.Nonce, dek)
		if err != nil || len(decrypted) < maxBlockSize {
			continue
		}

		blockIndex := binary.BigEndian.Uint32(decrypted[0:4])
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
		offset := int64(blockIndex) * int64(dataSize)
		if _, err := outFile.WriteAt(realData, offset); err != nil {
			return "", fmt.Errorf("write failed: %w", err)
		}

		realIndex++
		progress := float64(realIndex) / float64(max(realChunkCount, 1))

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
		if err := a.checkResponseAuth(resp.StatusCode); err != nil {
			return err
		}
		return fmt.Errorf("delete failed: status %d", resp.StatusCode)
	}
	return nil
}

func (a *App) ListFileVersions(fileID string) ([]FileVersion, error) {
	if err := a.requireUnlocked(); err != nil {
		return nil, err
	}

	token := auth.GetSessionToken()
	req, _ := http.NewRequest("GET", apiBase+"/api/files/"+fileID+"/versions", nil)
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := (&http.Client{}).Do(req)
	if err != nil {
		return nil, fmt.Errorf("network error: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("server error: status %d", resp.StatusCode)
	}

	// Server returns map[fileID]{ version, created_at, ... }
	var raw map[string]struct {
		Version   int    `json:"version"`
		CreatedAt string `json:"created_at"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, fmt.Errorf("failed to parse versions: %w", err)
	}

	var versions []FileVersion
	for id, v := range raw {
		versions = append(versions, FileVersion{
			ID:        id,
			Version:   v.Version,
			CreatedAt: v.CreatedAt,
		})
	}
	return versions, nil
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

	safeEmail := url.PathEscape(recipientEmail)
	req, _ := http.NewRequest("GET", apiBase+"/api/users/"+safeEmail+"/public-key", nil)
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("network error getting public key")
	}

	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		if err := a.checkResponseAuth(resp.StatusCode); err != nil {
			return err
		}
		return fmt.Errorf("user %s not found in the vault", recipientEmail)
	}

	var pkResp struct {
		PublicKey string `json:"public_key"`
	}
	json.NewDecoder(resp.Body).Decode(&pkResp)
	targetPubKeyBytes, err := base64.StdEncoding.DecodeString(pkResp.PublicKey)
	if err != nil || len(targetPubKeyBytes) != 32 {
		return fmt.Errorf("invalid public key received for %s", recipientEmail)
	}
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

	var keyFields struct {
		FileKey      []byte `json:"file_key"`
		FileKeyNonce []byte `json:"file_key_nonce"`
	}
	json.NewDecoder(resp2.Body).Decode(&keyFields)

	dek, err := crypto.DecryptDEKWithPrivateKey(keyFields.FileKey, keyFields.FileKeyNonce, a.privKey)
	if err != nil {
		return fmt.Errorf("decryption error: are you the file owner?")
	}

	// Re-encrypt DEK with the target's public key
	newEncryptedDEK, newNonce, err := crypto.EncryptDEKWithPublicKey(dek, targetPubKey)
	if err != nil {
		return fmt.Errorf("re-encryption failed: %w", err)
	}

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

	var keyFields struct {
		FileKey      []byte `json:"file_key"`
		FileKeyNonce []byte `json:"file_key_nonce"`
	}
	json.NewDecoder(resp.Body).Decode(&keyFields)

	dek, err := crypto.DecryptDEKWithPrivateKey(keyFields.FileKey, keyFields.FileKeyNonce, a.privKey)

	if err != nil {
		return PublicLink{}, fmt.Errorf("decryption error")
	}

	// Generate a random symmetric key for the public link
	// (same approach as CLI's sharefile_anonymous.go)
	publicToken := make([]byte, 32)
	if _, err := cryptoRand.Read(publicToken); err != nil {
		return PublicLink{}, fmt.Errorf("token generation failed: %w", err)
	}

	aead, err := chacha20poly1305.NewX(publicToken)
	if err != nil {
		return PublicLink{}, fmt.Errorf("cipher init failed: %w", err)
	}
	publicNonce := make([]byte, aead.NonceSize())
	if _, err := cryptoRand.Read(publicNonce); err != nil {
		return PublicLink{}, fmt.Errorf("nonce generation failed: %w", err)
	}
	publicEncryptedDEK := aead.Seal(nil, publicNonce, dek, nil)

	payload := map[string]string{
		"file_id":              fileID,
		"public_encrypted_dek": base64.StdEncoding.EncodeToString(publicEncryptedDEK),
		"public_dek_nonce":     base64.StdEncoding.EncodeToString(publicNonce),
	}
	jsonData, _ := json.Marshal(payload)

	req2, _ := http.NewRequest("POST", apiBase+"/api/public-links", bytes.NewBuffer(jsonData))
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("Authorization", "Bearer "+token)
	resp2, err := client.Do(req2)
	if err != nil {
		return PublicLink{}, fmt.Errorf("link creation request failed")
	}
	defer resp2.Body.Close()

	if resp2.StatusCode != http.StatusCreated && resp2.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp2.Body)
		return PublicLink{}, fmt.Errorf("server error creating link: %s", body)
	}

	var linkResp struct {
		PublicLinkID string `json:"public_link_id"`
	}
	json.NewDecoder(resp2.Body).Decode(&linkResp)

	tokenBase64 := base64.URLEncoding.EncodeToString(publicToken)
	linkURL := fmt.Sprintf("omazon://public/%s#%s", linkResp.PublicLinkID, tokenBase64)
	return PublicLink{URL: linkURL}, nil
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

func parseEmailFromJWT(tokenStr string) string {
	parts := strings.Split(tokenStr, ".")
	if len(parts) != 3 {
		return ""
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return ""
	}
	var claims struct {
		Email string `json:"email"`
		Name  string `json:"name"`
	}
	if json.Unmarshal(payload, &claims) != nil {
		return ""
	}
	return claims.Email
}

func parseExpiryFromJWT(tokenStr string) string {
	parts := strings.Split(tokenStr, ".")
	if len(parts) != 3 {
		return ""
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return ""
	}
	var claims struct {
		Exp int64 `json:"exp"`
	}
	if json.Unmarshal(payload, &claims) != nil || claims.Exp == 0 {
		return ""
	}
	return time.Unix(claims.Exp, 0).UTC().Format(time.RFC3339)
}

// registerAtServer sends the user's crypto keys to the server during
// first-time registration. Equivalent to cli/pkg/api.RegisterAtServer().
func registerAtServer(token string, pub [32]byte, encPriv []byte, salt []byte) error {
	payload := map[string]string{
		"public_key":            base64.StdEncoding.EncodeToString(pub[:]),
		"encrypted_private_key": base64.StdEncoding.EncodeToString(encPriv),
		"salt":                  base64.StdEncoding.EncodeToString(salt),
	}
	jsonData, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("payload serialization failed: %w", err)
	}
	req, _ := http.NewRequest("POST", apiBase+"/api/register", bytes.NewBuffer(jsonData))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := (&http.Client{}).Do(req)
	if err != nil {
		return fmt.Errorf("network error: %w", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		return fmt.Errorf("server rejected registration: status %d", resp.StatusCode)
	}
	return nil
}

// syncKeysFromServer fetches and saves keys for an existing user into the OS keyring.
func syncKeysFromServer(a *App, token, role string) error {
	req, err := http.NewRequest("GET", apiBase+"/api/user/keys", nil)
	if err != nil {
		return fmt.Errorf("request creation failed: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := (&http.Client{}).Do(req)
	if err != nil {
		return fmt.Errorf("network error syncing keys: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		if err := a.checkResponseAuth(resp.StatusCode); err != nil {
			return err
		}
		return fmt.Errorf("server returned %d when syncing keys", resp.StatusCode)
	}

	var keys struct {
		PublicKey           string `json:"public_key"`
		EncryptedPrivateKey string `json:"encrypted_private_key"`
		Salt                string `json:"salt"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&keys); err != nil {
		return fmt.Errorf("failed to parse keys from server: %w", err)
	}

	creds := auth.Credentials{
		Token:            token,
		Role:             role,
		PublicKey:        keys.PublicKey,
		EncryptedPrivKey: keys.EncryptedPrivateKey,
		Salt:             keys.Salt,
	}
	return auth.SaveSession(creds)
}

// --- Token expiring logic ---

// checkResponseAuth checks if a 401 Unauthorized was returned.
// If so, it logs the user out locally and tells the React frontend to redirect.
func (a *App) checkResponseAuth(statusCode int) error {
	if statusCode == http.StatusUnauthorized {
		a.Logout() // Zeros out memory and clears OS Keyring
		wailsruntime.EventsEmit(a.ctx, "vault:session-expired", true)
		return fmt.Errorf("session expired — please log in again")
	}
	return nil
}

// DownloadPublicLink parses an anonymous link, fetches the public file, and decrypts it.
func (a *App) DownloadPublicLink(linkURL string) (string, error) {
	if err := a.requireUnlocked(); err != nil {
		return "", err
	}

	prefix := "omazon://public/"
	if !strings.HasPrefix(linkURL, prefix) {
		return "", fmt.Errorf("invalid public link format")
	}

	pathAndFragment := strings.TrimPrefix(linkURL, prefix)
	parts := strings.Split(pathAndFragment, "#")
	if len(parts) != 2 {
		return "", fmt.Errorf("corrupted link")
	}

	publicLinkID := parts[0]
	tokenBase64 := parts[1]

	publicToken, err := base64.URLEncoding.DecodeString(tokenBase64)
	if err != nil || len(publicToken) != 32 {
		return "", fmt.Errorf("secret key invalid")
	}

	a.emitProgress(publicLinkID, publicLinkID, "downloading", 0)

	// Fetch from the public endpoint
	req, _ := http.NewRequest("GET", apiBase+"/api/public-links/"+publicLinkID, nil)
	resp, err := (&http.Client{}).Do(req)
	if err != nil {
		return "", fmt.Errorf("network error: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("server error: status %d", resp.StatusCode)
	}

	// Using the struct mapping that matches your new CLI implementation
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
	if err := json.NewDecoder(resp.Body).Decode(&dlResp); err != nil {
		return "", fmt.Errorf("failed to parse server response: %w", err)
	}

	dekEncBytes, _ := base64.StdEncoding.DecodeString(dlResp.FileKey)
	dekNonceBytes, _ := base64.StdEncoding.DecodeString(dlResp.FileKeyNonce)

	aead, err := chacha20poly1305.NewX(publicToken)
	if err != nil {
		return "", fmt.Errorf("failed to initialize cipher: %w", err)
	}

	dek, err := aead.Open(nil, dekNonceBytes, dekEncBytes, nil)
	if err != nil {
		return "", fmt.Errorf("error decrypting file key")
	}

	// Decrypt metadata to get filename
	fileName := "shared_file_" + publicLinkID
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
		Title:           "Save decrypted public file as...",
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

	a.emitProgress(publicLinkID, fileName, "decrypting", 0)

	// Block processing logic matching CLI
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
			return "", fmt.Errorf("chunk error %d", i+1)
		}

		if decryptedChunk[4] == 1 { // Dummy chunk
			continue
		}

		chunkIndex := binary.BigEndian.Uint32(decryptedChunk[0:4])
		paddingSize := binary.BigEndian.Uint32(decryptedChunk[len(decryptedChunk)-4:])

		endOfDataIndex := len(decryptedChunk) - 4 - int(paddingSize)
		if endOfDataIndex < 5 || endOfDataIndex > len(decryptedChunk) {
			return "", fmt.Errorf("corrupt chunk padding at index %d", i+1)
		}

		realData := decryptedChunk[5:endOfDataIndex]

		fileBlocks = append(fileBlocks, validBlock{
			index: chunkIndex,
			data:  realData,
		})

		progress := float64(i+1) / float64(len(dlResp.Chunks))
		a.emitProgress(publicLinkID, fileName, "decrypting", progress)
	}

	// Sort blocks (Better alternative to CLI's Bubble Sort)
	sort.Slice(fileBlocks, func(i, j int) bool {
		return fileBlocks[i].index < fileBlocks[j].index
	})

	// Write sequentially
	for _, block := range fileBlocks {
		if _, err := outFile.Write(block.data); err != nil {
			return "", fmt.Errorf("error writing file: %w", err)
		}
	}

	a.emitProgress(publicLinkID, fileName, "done", 1)
	return savePath, nil
}

// GetPublicLinkMetadata gets and decyphers public file metadata
func (a *App) GetPublicLinkMetadata(linkURL string) (VaultFile, error) {
	if err := a.requireUnlocked(); err != nil {
		return VaultFile{}, err
	}

	prefix := "omazon://public/"
	if !strings.HasPrefix(linkURL, prefix) {
		return VaultFile{}, fmt.Errorf("invalid link format")
	}
	parts := strings.Split(strings.TrimPrefix(linkURL, prefix), "#")
	if len(parts) != 2 {
		return VaultFile{}, fmt.Errorf("corrupted link")
	}

	publicLinkID := parts[0]
	tokenBase64 := parts[1]
	publicToken, err := base64.URLEncoding.DecodeString(tokenBase64)
	if err != nil || len(publicToken) != 32 {
		return VaultFile{}, fmt.Errorf("invalid link token")
	}

	resp, err := (&http.Client{}).Get(apiBase + "/api/public-links/" + publicLinkID + "/metadata")
	if err != nil {
		return VaultFile{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return VaultFile{}, fmt.Errorf("server error (Status %d): %s", resp.StatusCode, string(bodyBytes))
	}

	var metaResp struct {
		FileKey           string `json:"file_key"`
		FileKeyNonce      string `json:"file_key_nonce"`
		EncryptedMetadata string `json:"encrypted_metadata"`
		MetadataNonce     string `json:"metadata_nonce"`
		OwnerEmail        string `json:"owner_email"`
	}
	json.NewDecoder(resp.Body).Decode(&metaResp)

	encDEK, err1 := base64.StdEncoding.DecodeString(metaResp.FileKey)
	dekNonce, err2 := base64.StdEncoding.DecodeString(metaResp.FileKeyNonce)
	if err1 != nil || err2 != nil || len(dekNonce) != 24 {
		return VaultFile{}, fmt.Errorf("server returned invalid nonce or key")
	}

	// 3. Decifrar a DEK
	aead, err := chacha20poly1305.NewX(publicToken)
	if err != nil {
		return VaultFile{}, fmt.Errorf("failed to initialize cipher: %w", err)
	}
	dek, err := aead.Open(nil, dekNonce, encDEK, nil)
	if err != nil {
		return VaultFile{}, fmt.Errorf("failed to decrypt key")
	}

	var vf VaultFile
	vf.ID = publicLinkID
	vf.OwnerEmail = metaResp.OwnerEmail
	vf.CreatedAt = time.Now().Format(time.RFC3339)

	metaBytes, _ := base64.StdEncoding.DecodeString(metaResp.EncryptedMetadata)
	metaNonceBytes, _ := base64.StdEncoding.DecodeString(metaResp.MetadataNonce)

	if plainMeta, err := crypto.DecryptFileContent(metaBytes, metaNonceBytes, dek); err == nil {
		var meta fileMetadata
		if json.Unmarshal(plainMeta, &meta) == nil {
			vf.Name = meta.FileName
			vf.Size = meta.FileSize
		}
	} else {
		vf.Name = "[metadados encriptados]"

	}

	return vf, nil
}
